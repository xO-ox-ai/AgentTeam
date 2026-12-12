package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestLocalRegistrationIsolationAndRestart(t *testing.T) {
	cfg := Config{DataDir: filepath.Join(t.TempDir(), "state"), PublicURL: "http://127.0.0.1"}
	start := func() (*Server, *httptest.Server) {
		app, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return app, httptest.NewServer(app)
	}
	app, hs := start()
	makeBrowser := func() *testBrowser { return &testBrowser{t: t, base: hs.URL, client: hs.Client()} }
	alice := makeBrowser()
	cred := map[string]any{"username": "alice", "password": "long-pass-for-test", "auto_login": true}
	req := httptest.NewRequest("POST", "/api/register", nil)
	req.Header.Set("Origin", "https://elsewhere.example")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code == 200 {
		t.Fatal("cross-origin registration accepted")
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	alice.call("POST", "/api/register", cred, 200, &session)
	alice.call("POST", "/api/register", cred, 409, nil)
	alice.call("POST", "/api/login", map[string]string{"username": "alice", "password": "incorrect"}, 401, nil)
	var remembered string
	app.store.mu.Lock()
	for hash := range app.store.data.Sessions {
		remembered = hash
	}
	app.store.mu.Unlock()
	hs.Close()
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	app, hs = start()
	defer app.Close()
	defer hs.Close()
	if _, ok := app.sessions[remembered]; !ok {
		t.Fatal("remembered session missing after restart")
	}
	alice = makeBrowser()
	alice.call("POST", "/api/login", cred, http.StatusOK, &session)
	a := browser(t, hs.URL, "role-owner")
	b := browser(t, hs.URL, "role-reader")
	var template roleTemplate
	a.call("POST", "/api/collaboration/roles", map[string]string{"name": "Private template", "role": "writer", "prompt": "private prompt"}, 200, &template)
	var catalog map[string]json.RawMessage
	b.call("GET", "/api/collaboration/roles", nil, 200, &catalog)
	if _, ok := catalog[template.ID]; !ok {
		t.Fatal("published role missing from reader catalog")
	}
}

func TestPublishedRoleVersionsFromDifferentCreators(t *testing.T) {
	app, server := testServerWithoutMaintenance(t)
	const api = "/api/collaboration/roles"
	alice := browser(t, server.URL, "alice-roles")
	bob := browser(t, server.URL, "bob-roles")
	reader := browser(t, server.URL, "reader-roles")
	for _, owner := range []*testBrowser{alice, bob} {
		owner.call("PATCH", api+"/writer", map[string]any{"revision": 1, "name": "个人写作", "prompt": "写作提示"}, 200, nil)
	}
	var catalog map[string]roleCatalogEntry
	reader.call("GET", api, nil, 200, &catalog)
	system := catalog["writer"]
	if system.Creator != "系统" || !system.Versions[0].CreatedAt.IsZero() {
		t.Fatal("incorrect system attribution")
	}
	seen := map[string]bool{}
	for id, role := range catalog {
		if role.Role != "writer" || role.Builtin {
			continue
		}
		if role.Mine || role.CreatedAt.IsZero() || len(role.Versions) != 1 || role.Versions[0].Version != 2 {
			t.Fatal(role)
		}
		seen[role.Creator] = true
		profile, err := app.store.roleVersion("reader", id, roleReference{id, 2})
		if err != nil || profile.Author != role.Creator {
			t.Fatal("wrong shared version", err)
		}
	}
	if !seen["alice-roles"] || !seen["bob-roles"] {
		t.Fatal("missing shared versions", seen)
	}
}
