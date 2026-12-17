package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type wbTestTransport func(*http.Request) (*http.Response, error)

func (f wbTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func wbReply(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
func wbTestCall(t *testing.T, b *testBrowser, op string, payload map[string]string, problem string) map[string]any {
	t.Helper()
	method, path := "GET", "/api/workbuddy"
	if op != "" {
		method = "POST"
		path += "/" + op
		if payload == nil {
			payload = map[string]string{}
		}
	}
	var out map[string]any
	b.call(method, path, payload, 200, &out)
	if got, _ := out["problem"].(string); got != problem {
		t.Fatalf("%s: problem %q, want %q", op, got, problem)
	}
	encoded, _ := json.Marshal(out)
	for _, secret := range []string{"secret-fixture", "private-access", "private-refresh", "secret-code", "private-open-id", "private-attachment"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("%s disclosed credentials or attachment", op)
		}
	}
	return out
}

func TestWorkBuddyPrivateAuthorization(t *testing.T) {
	t.Setenv("AGENTTEAM_WORKBUDDY_CLIENT_ID", "")
	t.Setenv("AGENTTEAM_WORKBUDDY_CLIENT_SECRET", "")
	s, srv := testServerWithoutMaintenance(t)
	alice, bob := browser(t, srv.URL, "wb-alice"), browser(t, srv.URL, "wb-bob")
	otherSession := browser(t, srv.URL, "wb-alice")
	var calls atomic.Int32
	s.workBuddy.transport = wbTestTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.String() != wbAPI+"token" || r.Method != "POST" || r.Header.Get("Authorization") != "" ||
			r.ParseForm() != nil || r.PostForm.Get("code") != "secret-code" || r.PostForm.Get("client_id") != "my-app" ||
			r.PostForm.Get("client_secret") != "secret-fixture" || r.PostForm.Get("redirect_uri") != srv.URL+"/api/workbuddy/callback" || r.PostForm.Get("grant_type") != "authorization_code" {
			t.Error("unexpected token request")
		}
		return wbReply(`{"access_token":"private-access","refresh_token":"private-refresh","token_type":"Bearer","expires_in":3600,"open_id":"private-open-id","scope":"` + wbScopes + `"}`)
	})
	if info := wbTestCall(t, alice, "", nil, ""); info["linked"] != false || info["configured"] != false || info["secure"] != true || info["callback"] != srv.URL+"/api/workbuddy/callback" {
		t.Fatal("unexpected initial status")
	}
	wbTestCall(t, alice, "start", nil, "setup")
	noCSRF := *alice
	noCSRF.csrf = ""
	noCSRF.call("POST", "/api/workbuddy/start", map[string]string{}, 403, nil)
	wbTestCall(t, alice, "start", map[string]string{"client_id": "app"}, "invalid")
	app := map[string]string{"client_id": "my-app", "client_secret": "secret-fixture"}
	urlText := wbTestCall(t, alice, "start", app, "")["url"].(string)
	target, err := url.Parse(urlText)
	if err != nil || !strings.HasPrefix(urlText, wbAPI+"authorize?") {
		t.Fatal("invalid authorization url")
	}
	q := target.Query()
	if q.Get("scope") != wbScopes || q.Get("response_type") != "code" || len(q.Get("state")) != 64 || q.Get("prompt") != "consent" || q.Get("client_id") != "my-app" || q.Get("redirect_uri") != srv.URL+"/api/workbuddy/callback" {
		t.Fatal("invalid authorization parameters")
	}
	exchange := map[string]string{"state": q.Get("state"), "code": "secret-code"}
	wbTestCall(t, bob, "finish", exchange, "expired")
	wbTestCall(t, otherSession, "finish", exchange, "expired")
	wbTestCall(t, alice, "finish", map[string]string{"state": "wrong", "code": "secret-code"}, "expired")
	if calls.Load() != 0 {
		t.Fatal("invalid callback reached provider")
	}
	wbTestCall(t, alice, "finish", exchange, "")
	wbTestCall(t, alice, "finish", exchange, "expired")
	info := wbTestCall(t, otherSession, "", nil, "")
	if info["linked"] != true || info["configured"] != true || calls.Load() != 1 {
		t.Fatal("lost link or replayed grant")
	}
	rev := info["revision"].(string)
	if wbTestCall(t, bob, "", nil, "")["linked"] != false {
		t.Fatal("another tenant saw the link")
	}
	for _, op := range []string{"probe", "history", "unlink", "send"} {
		wbTestCall(t, bob, op, map[string]string{"revision": rev}, "changed")
	}
	reopened, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.records.db.Close()
	if len(reopened.data.WorkBuddy) != 1 {
		t.Fatal("link was not persisted")
	}
	for owner, ciphertext := range reopened.data.WorkBuddy {
		if strings.Contains(ciphertext, "private-") || strings.Contains(ciphertext, "secret-fixture") {
			t.Fatal("plaintext record")
		}
		link, err := reopened.wbLoad(owner)
		if err != nil || link.Revision != rev || link.App.Secret != "secret-fixture" || link.Refresh != "private-refresh" {
			t.Fatal("recovery failed")
		}
		reopened.data.WorkBuddy["other"] = ciphertext
		if _, err = reopened.wbLoad("other"); err == nil {
			t.Fatal("record usable for different identity")
		}
		delete(reopened.data.WorkBuddy, "other")
	}
	wbTestCall(t, alice, "unlink", map[string]string{"revision": "stale"}, "changed")
	wbTestCall(t, alice, "unlink", map[string]string{"revision": rev}, "")
	if len(s.store.data.WorkBuddy) != 0 || wbTestCall(t, alice, "", nil, "")["configured"] != false {
		t.Fatal("unlink retained credentials")
	}
}

func TestWorkBuddyCallbackPage(t *testing.T) {
	s, _ := testServerWithoutMaintenance(t)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/workbuddy/callback?code=secret-code&state=sample", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "/workbuddy-return.js") || strings.Contains(w.Body.String(), "secret-code") ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("insecure callback")
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/workbuddy", nil))
	if w.Code != 401 {
		t.Fatal("anonymous access")
	}
}

func TestWorkBuddyMessagesAndRefresh(t *testing.T) {
	t.Setenv("AGENTTEAM_WORKBUDDY_CLIENT_ID", "site-app")
	t.Setenv("AGENTTEAM_WORKBUDDY_CLIENT_SECRET", "secret-fixture")
	s, srv := testServerWithoutMaintenance(t)
	a := browser(t, srv.URL, "wb-site")
	var writes, probes, tokens atomic.Int32
	s.workBuddy.transport = wbTestTransport(func(r *http.Request) (*http.Response, error) {
		if _, ok := r.Context().Deadline(); !ok {
			t.Error("missing deadline")
		}
		if r.URL.Host != "www.workbuddy.cn" || r.URL.Scheme != "https" {
			t.Error("unexpected host")
		}
		if r.URL.Path == "/openapi/v2/token" {
			n := tokens.Add(1)
			if r.ParseForm() != nil || r.PostForm.Get("client_id") != "site-app" || r.PostForm.Get("client_secret") != "secret-fixture" {
				t.Error("bad app")
			}
			if n == 1 {
				return wbReply(`{"access_token":"expired","refresh_token":"private-refresh","expires_in":20,"token_type":"Bearer","open_id":"private-open-id","scope":"` + wbScopes + `"}`)
			}
			if r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Get("refresh_token") != "private-refresh" {
				t.Error("bad refresh")
			}
			return wbReply(`{"access_token":"private-access","expires_in":3600,"token_type":"Bearer","open_id":"private-open-id","scope":"` + wbScopes + `"}`)
		}
		if r.Header.Get("Authorization") != "Bearer private-access" {
			t.Error("missing refreshed token")
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /openapi/v2/localassistant":
			if probes.Add(1) == 1 {
				return wbReply(`{"code":0,"data":{"online":false}}`)
			}
			return wbReply(`{"code":0,"data":{"online":true}}`)
		case "GET /openapi/v2/localassistant/message?limit=20&offset=0":
			return wbReply(`{"code":0,"data":{"messages":[{"message_id":"b","role":"assistant","msg_type":"permission","created_at":"2026-01-02T01:02:03Z","content":[{"approval":"private-attachment"}]},{"message_id":"a","role":"user","msg_type":"text","created_at":"2026-01-02T01:01:03Z","content":["<img src=x>"],"attachments":["private-attachment"]}]}}`)
		case "POST /openapi/v2/localassistant/message":
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["msg_type"] != "text" || body["content"] != "hello" || len(body) != 2 {
				t.Error("invalid message")
			}
			if writes.Add(1) == 1 {
				return wbReply(`{"code":0,"data":{"message_id":"sent"}}`)
			}
			return nil, errors.New("response lost")
		}
		return nil, errors.New("unknown path")
	})
	start := wbTestCall(t, a, "start", nil, "")
	u, _ := url.Parse(start["url"].(string))
	wbTestCall(t, a, "finish", map[string]string{"code": "secret-code", "state": u.Query().Get("state")}, "")
	status := wbTestCall(t, a, "", nil, "")
	body := map[string]string{"revision": status["revision"].(string)}
	for _, ready := range []bool{false, true} {
		if wbTestCall(t, a, "probe", body, "")["online"] != ready {
			t.Fatal("bad status")
		}
	}
	history := wbTestCall(t, a, "history", body, "")["messages"].([]any)
	if history[0].(map[string]any)["message_id"] != "a" || history[1].(map[string]any)["msg_type"] != "client" {
		t.Fatal("history ordering or redaction")
	}
	body["text"] = "hello"
	body["request_id"] = status["request_id"].(string)
	receipt := wbTestCall(t, a, "send", body, "")
	if receipt["message_id"] != "sent" || receipt["request_id"] == body["request_id"] {
		t.Fatal("invalid receipt")
	}
	wbTestCall(t, a, "send", body, "")
	body["text"] = "different"
	wbTestCall(t, a, "send", body, "invalid")
	old := body["request_id"]
	body["text"] = "hello"
	body["request_id"] = receipt["request_id"].(string)
	wbTestCall(t, a, "send", body, "uncertain")
	wbTestCall(t, a, "send", body, "uncertain")
	body["request_id"] = old
	wbTestCall(t, a, "send", body, "changed")
	if writes.Load() != 2 || tokens.Load() != 2 {
		t.Fatal("unexpected resend or refresh")
	}
}

func TestWorkBuddyProviderBoundaries(t *testing.T) {
	service := workBuddyService{}
	link := wbLink{OpenID: "linked", Access: "old", Refresh: "rt"}
	for _, test := range []struct{ open, scope, problem string }{
		{"other", wbScopes, "differentAccount"}, {"linked", "user.localassistant.readable", "missingScope"},
	} {
		service.transport = wbTestTransport(func(*http.Request) (*http.Response, error) {
			return wbReply(`{"access_token":"changed","token_type":"Bearer","expires_in":30,"open_id":"` + test.open + `","scope":"` + test.scope + `"}`)
		})
		if got := service.exchange(context.Background(), wbApp{"id", "secret"}, &link, "", ""); got != test.problem || link.Access != "old" {
			t.Fatalf("incorrect validation %q", got)
		}
	}
	for _, reply := range []string{"{}", strings.Repeat(" ", 1024*1024+1), "redirect"} {
		calls := 0
		service.transport = wbTestTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if reply == "redirect" {
				return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: http.NoBody}, nil
			}
			return wbReply(reply)
		})
		if _, reason := service.call(context.Background(), &link, "probe", ""); reason != "unavailable" || calls != 1 {
			t.Fatal("invalid response or followed redirect")
		}
	}
	if !service.putAttempt("owner", wbAttempt{hash: "value", until: time.Now().Add(-time.Second)}) {
		t.Fatal("cannot seed attempt")
	}
	if _, ok := service.takeAttempt("owner", "value"); ok {
		t.Fatal("accepted expired state")
	}
}
