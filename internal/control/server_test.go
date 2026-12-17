package control

import (
	"agentteam/internal/connect"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentteam/internal/relay"
	"agentteam/web"
)

type testBrowser struct {
	t          *testing.T
	client     *http.Client
	base, csrf string
}

func TestBrowserClientModulesThroughServer(t *testing.T) {
	s, err := New(Config{DataDir: t.TempDir(), PublicURL: "http://127.0.0.1", Web: web.Handler()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for path, kind := range map[string]string{
		"/chart-frame.html": "text/html", "/interactive.css": "text/css", "/workbuddy.css": "text/css", "/codex-viewer-notice.txt": "text/plain",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) || w.Body.Len() == 0 {
			t.Fatal(path, w.Code, w.Header())
		}
		if path == "/chart-frame.html" && !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;") {
			t.Fatalf("chart viewer isolation missing on outer server: %v", w.Header())
		}
	}
	for _, path := range []string{"/app.js", "/workbuddy.js", "/workbuddy-return.js", "/interactive.js", "/skill-picker.js", "/browser.js", "/collaboration-chat.js", "/clients.js", "/launcher.js", "/collaboration-office.js", "/collaboration-review.js", "/collaboration-desk.js", "/collaboration-board.js", "/collaboration-operations.js"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatal(path, w.Code, w.Header())
		}
	}
}

func (b *testBrowser) call(method, path string, body any, want int, out any) {
	b.t.Helper()
	var input io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		input = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, b.base+path, input)
	req.Header.Set("X-CSRF-Token", b.csrf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		b.t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, resp.StatusCode, want, data)
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		b.t.Fatalf("invalid JSON: %s", data)
	}
}
func testServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	s, httpServer := testServerWithoutMaintenance(t)
	ctx, cancel := context.WithCancel(context.Background())
	go s.Run(ctx)
	t.Cleanup(cancel)
	return s, httpServer
}

func testServerWithoutMaintenance(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	httpServer := httptest.NewUnstartedServer(nil)
	s, err := New(Config{DataDir: t.TempDir(), PublicURL: "http://" + httpServer.Listener.Addr().String(), AccessLogger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	httpServer.Config.Handler = s
	httpServer.Start()
	t.Cleanup(func() { _ = s.Close(); httpServer.Close() })
	return s, httpServer
}
func browser(t *testing.T, base, key string) *testBrowser {
	jar, _ := cookiejar.New(nil)
	b := &testBrowser{t: t, client: &http.Client{Jar: jar, Timeout: 45 * time.Second}, base: base}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	credentials := map[string]string{"username": key, "password": "test-password"}
	data, _ := json.Marshal(credentials)
	resp, err := http.Post(base+"/api/register", "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 && resp.StatusCode != 409 {
		t.Fatal(resp.Status)
	}
	b.call("POST", "/api/login", credentials, 200, &session)
	b.csrf = session.CSRF
	return b
}

func TestTenantIsolationAndDeviceRevocation(t *testing.T) {
	s, server := testServer(t)
	alice := browser(t, server.URL, "isolated-key-alice")
	bob := browser(t, server.URL, "isolated-key-bob")
	sameKey := browser(t, server.URL, "isolated-key-alice")
	alice.call("PUT", "/api/session/history-range", map[string]string{"range": "all"}, 200, nil)
	bob.call("PUT", "/api/session/history-range", map[string]string{"range": "90"}, 200, nil)
	for account, want := range map[*testBrowser]string{sameKey: "all", bob: "90"} {
		var session struct {
			HistoryRange string `json:"history_range"`
		}
		account.call("GET", "/api/session", nil, 200, &session)
		if session.HistoryRange != want {
			t.Fatalf("history range = %q, want %q", session.HistoryRange, want)
		}
	}
	reopened, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.data.HistoryRanges) != 2 {
		t.Fatalf("expected two persisted account preferences, got %d", len(reopened.data.HistoryRanges))
	}
	var device struct {
		ID    string `json:"device_id"`
		Token string `json:"device_token"`
	}
	alice.call("POST", "/api/devices", map[string]any{"name": "Alice PC", "projects": []map[string]string{{"name": "test", "path": "/tmp/project"}}}, 201, &device)
	var devices []map[string]any
	bob.call("GET", "/api/devices", nil, 200, &devices)
	if len(devices) != 0 {
		t.Fatal("cross-tenant device exposure")
	}
	sameKey.call("GET", "/api/devices", nil, 200, &devices)
	if len(devices) != 1 {
		t.Fatal("same-account enrollment not shared")
	}
	if _, ok := devices[0]["token_hash"]; ok {
		t.Fatal("token hash leaked")
	}
	bob.call("DELETE", "/api/devices/"+device.ID, nil, 404, nil)
	alice.csrf = "wrong"
	alice.call("POST", "/api/devices", map[string]any{}, 403, nil)
	alice.csrf = sameKey.csrf // Different browser cookies must not share CSRF tokens.
	alice.call("POST", "/api/devices", map[string]any{}, 403, nil)
	sameKey.call("DELETE", "/api/devices/"+device.ID, nil, 200, nil)
	req, _ := http.NewRequest("POST", server.URL+"/cloud/environment/"+device.ID+"/register", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+device.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal("revoked credential accepted")
	}
	if err = s.store.Flush(); err != nil {
		t.Fatal(err)
	}
	data, err := readStateForTest(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("test-password")) || bytes.Contains(data, []byte(device.Token)) {
		t.Fatal("raw credential persisted")
	}
}

// This opt-in test uses an UNMODIFIED official binary and temporary Codex home.
// It validates hybrid Noise interoperability and the full controller→PC→model
// path with a loopback Responses fixture. No real keys or user history are used.
func TestOfficialExecutorEndToEnd(t *testing.T) {
	exe := os.Getenv("AGENTTEAM_CODEX_EXE")
	if exe == "" {
		t.Skip("set AGENTTEAM_CODEX_EXE to run official executor interoperability")
	}
	var modelCalls, nativeCalls atomic.Int32
	var selectionSeen atomic.Bool
	var imageSeen, attachmentSeen atomic.Bool
	var steerSeen, steerImageSeen atomic.Bool
	var collaborationPlan, visualizationReply atomic.Pointer[string]
	var collaborationStart atomic.Int32
	var officeStart atomic.Int32
	var directReplySeen, officeArchiveSeen, sharedRoleSeen atomic.Bool
	var collaborationEffortSeen atomic.Bool
	steerGate, steerEntered := make(chan struct{}), make(chan struct{})
	stopEntered, stopRelease := make(chan struct{}, 1), make(chan struct{})
	const stopFixtureInput = "Keep the exact collaboration fixture round open for cancellation."

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/responses") {
			if strings.HasSuffix(r.URL.Path, "/models") {
				fmt.Fprint(w, `{"object":"list","data":[{"id":"test-model","object":"model"}]}`)
				return
			}
			http.NotFound(w, r)
			return
		}
		call := modelCalls.Add(1)
		reply := "AgentTeam integration OK"
		if os.Getenv("AGENTTEAM_LARGE_HISTORY_TEST") == "1" && call == 4 {
			reply = strings.Repeat("large-history-fixture-", 110000)
		}
		modelBody, _ := io.ReadAll(r.Body)
		if start := officeStart.Load(); start > 0 {
			switch call - start {
			case 1:
				reply = `{"assignments":[{"member_id":"writer","detail":"Ask the reviewer to check the number."}]}`
			case 2:
				reply = `{"office_ask":{"to":"reviewer","text":"Confirm the number?"}}`
			case 3:
				reply = "Checked: 42"
			case 4:
				directReplySeen.Store(bytes.Contains(modelBody, []byte("Checked: 42")))
				officeArchiveSeen.Store(bytes.Contains(modelBody, []byte("local-fixture-archived-reference")))
				reply = "Published: 42"
			case 7, 8:
				reply = "Consider the proposed date."
			case 13:
				reply = "First participant's marker: shared-office-728."
			case 14:
				sharedRoleSeen.Store(bytes.Contains(modelBody, []byte("shared-office-728")) && bytes.Contains(modelBody, []byte("Single agent")))
				reply = "Second participant."
			case 9, 10, 15, 16:
				reply = `{"choice":"yes","reason":"The date works."}`
			case 11, 17:
				reply = "Minutes: ask the owner to confirm a date."
			}
		}
		if plan := collaborationPlan.Load(); plan != nil {
			switch call - collaborationStart.Load() {
			case 1, 2, 9:
				reply = *plan
			case 3, 4, 10, 11:
				reply = "协作子任务测试结果"
			case 5, 12:
				reply = "协作汇总测试结果"
			case 6:
				if text := visualizationReply.Load(); text != nil {
					reply = *text
				}
			}
		}
		var selection struct {
			Model     string `json:"model"`
			Reasoning struct {
				Effort string `json:"effort"`
			} `json:"reasoning"`
		}
		if json.Unmarshal(modelBody, &selection) == nil && selection.Model == "test-model" && selection.Reasoning.Effort == "high" {
			selectionSeen.Store(true)
			if collaborationPlan.Load() != nil && call-collaborationStart.Load() == 1 {
				collaborationEffortSeen.Store(true)
			}
		}
		if bytes.Contains(modelBody, []byte("1-AgentTeam 测试.txt")) {
			attachmentSeen.Store(true)
		}
		if bytes.Contains(modelBody, []byte("Supplement the running task.")) {
			steerSeen.Store(true)
			if bytes.Count(modelBody, []byte("input_image")) >= 5 {
				steerImageSeen.Store(true)
			}
		}
		if bytes.Contains(modelBody, []byte("input_image")) && bytes.Contains(modelBody, []byte("data:image/png;base64,")) {
			imageSeen.Store(true)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		response := map[string]any{"id": "resp_fixture", "object": "response", "status": "in_progress", "model": "test-model", "output": []any{}}
		send := func(kind string, fields map[string]any) {
			fields["type"] = kind
			b, _ := json.Marshal(fields)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
			w.(http.Flusher).Flush()
		}
		send("response.created", map[string]any{"response": response})
		if serveNativeRoleFixture(t, modelBody, &nativeCalls, send, response) {
			return
		}
		if bytes.Contains(modelBody, []byte(stopFixtureInput)) {
			select {
			case stopEntered <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
			case <-stopRelease:
			}
			return
		}
		if call == 5 {
			close(steerEntered)
			select {
			case <-steerGate:
			case <-r.Context().Done():
				return
			}
		}
		item := map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "status": "in_progress", "content": []any{}}
		send("response.output_item.added", map[string]any{"output_index": 0, "item": item})
		send("response.content_part.added", map[string]any{"item_id": "msg_fixture", "output_index": 0, "content_index": 0, "part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}}})
		send("response.output_text.delta", map[string]any{"item_id": "msg_fixture", "output_index": 0, "content_index": 0, "delta": reply})
		item["status"] = "completed"
		item["content"] = []any{map[string]any{"type": "output_text", "text": reply, "annotations": []any{}}}
		send("response.output_item.done", map[string]any{"output_index": 0, "item": item})
		response["status"] = "completed"
		response["output"] = []any{item}
		response["usage"] = map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15, "input_tokens_details": map[string]int{"cached_tokens": 0}, "output_tokens_details": map[string]int{"reasoning_tokens": 0}}
		send("response.completed", map[string]any{"response": response})
	}))
	defer model.Close()
	defer close(stopRelease)
	defer func() {
		select {
		case <-steerGate:
		default:
			close(steerGate)
		}
	}()
	s, httpServer := testServer(t)
	b := browser(t, httpServer.URL, "integration-only-key")
	root := t.TempDir()
	home := filepath.Join(root, ".codex")
	skillDir := filepath.Join(home, "skills", "trend-fixture")
	if err := os.MkdirAll(skillDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: trend-fixture\ndescription: Plot example time samples locally.\n---\nUse the supplied sample data.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(root, "project")
	tmp := filepath.Join(root, "temp")
	for _, path := range []string{home, project, tmp} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	config := fmt.Sprintf("model = \"test-model\"\nmodel_provider = \"fixture\"\n[model_providers.fixture]\nname = \"Isolated fixture\"\nbase_url = %q\nwire_api = \"responses\"\nrequires_openai_auth = false\n[features]\nplugins = false\n", model.URL+"/v1")
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var device struct {
		ID       string    `json:"device_id"`
		Token    string    `json:"device_token"`
		Projects []Project `json:"projects"`
	}
	b.call("POST", "/api/devices", map[string]any{"codex_home": home, "projects": []Project{{Name: "fixture", Path: project}}}, 201, &device)
	registrationURL := httpServer.URL
	if os.Getenv("AGENTTEAM_HELPER_TEST") == "1" {
		registrationURL = testHelperURL(t, s, httpServer.URL)
	}
	legacy := os.Getenv("AGENTTEAM_LEGACY_TEST") == "1"
	if legacy {
		target, _ := url.Parse(httpServer.URL)
		registry := httptest.NewServer(httputil.NewSingleHostReverseProxy(target))
		defer registry.Close()
		registrationURL = registry.URL
		if runtime.GOOS == "windows" {
			registrationURL = startLegacyRegistryTest(t, httpServer.URL, device.ID, device.Token)
		}
	}
	arguments := []string{"exec-server", "--remote", registrationURL, "--environment-id", device.ID}
	if !legacy {
		arguments = append(arguments, "--registration-bearer-stdin")
	}
	cmd := exec.Command(exe, arguments...)
	cmd.WaitDelay = 2 * time.Second
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sharedURL := "ws://" + listener.Addr().String()
	_ = listener.Close()
	cmd.Dir = filepath.Dir(exe)
	installTerminalCLIFixtures(t)
	cmd.Env = append(os.Environ(), "CODEX_HOME="+home, "TEMP="+tmp, "TMP="+tmp, "RUST_LOG=warn")
	if legacy {
		cmd.Env = append(cmd.Env, "CODEX_ACCESS_TOKEN=", "CODEX_API_KEY="+device.Token)
	}
	listen := "unix://"
	var endpointFile string
	if runtime.GOOS == "windows" {
		listen = sharedURL
		localAppData := filepath.Join(root, "local-app-data")
		endpointFile = filepath.Join(localAppData, "AgentTeam", "app-server.json")
		// The Windows worker clears any inherited URL so Web uses the launcher's endpoint file.
		cmd.Env = append(cmd.Env, "LOCALAPPDATA="+localAppData, "CODEX_APP_SERVER_WS_URL=")
	}
	sharedCmd := exec.Command(exe, "app-server", "--listen", listen)
	sharedCmd.WaitDelay = 2 * time.Second
	sharedCmd.Dir = project
	sharedCmd.Env = cmd.Env
	sharedCmd.Stdout = io.Discard
	sharedCmd.Stderr = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	cmd.Stdin = strings.NewReader(device.Token + "\n")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
		} else {
			_ = cmd.Process.Kill()
		}
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
		}
	})
	deadline := time.Now().Add(20 * time.Second)
	for s.runtime(device.ID).currentPeer() == nil && time.Now().Before(deadline) {
		select {
		case err := <-exited:
			t.Fatalf("official executor exited: %v: %s", err, stderr.String())
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if s.runtime(device.ID).currentPeer() == nil {
		_ = cmd.Process.Kill()
		<-exited
		t.Fatalf("Noise connection did not become ready: %s", stderr.String())
	}
	var devices []Device
	for time.Now().Before(deadline) {
		b.call("GET", "/api/devices", nil, 200, &devices)
		if len(devices) == 1 && len(devices[0].Projects) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(devices) != 1 || len(devices[0].Projects) != 1 || !strings.EqualFold(filepath.Clean(devices[0].Projects[0].Path), filepath.Clean(project)) {
		t.Fatal("official environmentInfo did not populate the project directory")
	}
	device.Projects = devices[0].Projects
	s.store.mu.Lock()
	resolved := s.store.data.Devices[device.ID].CodexPath
	s.store.mu.Unlock()
	if !strings.EqualFold(filepath.Clean(resolved), filepath.Clean(exe)) {
		t.Fatal("Codex executable was not resolved from the install directory")
	}
	t.Log("Codex executable resolved automatically from authenticated installation directory without PATH")
	t.Log("Unmodified executor completed hybrid Noise handshake and JSON-RPC initialization")
	for _, vendor := range []string{"claude", "gemini", "muse", "qwen", "deepseek", "glm"} {
		t.Run(vendor, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			const prompt = "verify 你好 & $x"
			got, err := runTerminalCLI(ctx, s.runtime(device.ID).currentPeer().Call, Device{AssistantCLI: vendor, Projects: device.Projects}, prompt)
			if err != nil || got != prompt {
				t.Fatalf("fixture reply %q: %v", got, err)
			}
		})
	}
	var health deviceHealth
	b.call("POST", "/api/devices/"+device.ID+"/probe", map[string]any{}, 200, &health)
	if health.LastResponseAt.IsZero() || (health.State != "online" && !(health.Stage == "app_server" && health.Code == "SHARED_RUNTIME_UNAVAILABLE")) {
		t.Fatalf("official encrypted probe failed: %+v", health)
	}
	var missing struct {
		Code string `json:"code"`
	}
	b.call("POST", "/api/devices/"+device.ID+"/sync", map[string]int{"days": 7}, 409, &missing)
	if missing.Code != "SHARED_RUNTIME_UNAVAILABLE" || modelCalls.Load() != 0 {
		t.Fatalf("missing desktop endpoint spawned a private runtime: %+v", missing)
	}
	if endpointFile != "" {
		if err := os.MkdirAll(filepath.Dir(endpointFile), 0700); err != nil {
			t.Fatal(err)
		}
		endpoint := []byte(fmt.Sprintf("\ufeff{\"url\":%q}", sharedURL+"/rpc"))
		if err := os.WriteFile(endpointFile, endpoint, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := sharedCmd.Start(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		ready := time.Now().Add(10 * time.Second)
		for time.Now().Before(ready) {
			if _, err := os.Stat(filepath.Join(home, "app-server-control", "app-server-control.sock")); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	t.Cleanup(func() {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/PID", strconv.Itoa(sharedCmd.Process.Pid), "/T", "/F").Run()
		}
		_ = sharedCmd.Process.Kill()
		_ = sharedCmd.Wait()
	})
	if endpointFile != "" {
		// The local WebSocket bridge must still start if the saved project moved.
		s.store.mu.Lock()
		s.store.data.Devices[device.ID].Projects[0].Path = filepath.Join(root, "missing-project")
		s.store.mu.Unlock()
		b.call("POST", "/api/devices/"+device.ID+"/sync", map[string]int{"days": 7}, 200, nil)
		s.store.mu.Lock()
		s.store.data.Devices[device.ID].Projects[0].Path = project
		s.store.mu.Unlock()

		request, err := http.NewRequest(http.MethodPost, httpServer.URL+"/cloud/environment/"+device.ID+"/recovery-ready", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+device.Token)
		response, err := httpServer.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var readiness recoveryReadiness
		decodeErr := json.NewDecoder(response.Body).Decode(&readiness)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || decodeErr != nil || readiness.Phase != "ready" {
			t.Fatalf("recovery readiness: HTTP %d, %+v, %v", response.StatusCode, readiness, decodeErr)
		}
	}
	var thread, assigned Thread
	b.call("POST", "/api/threads", map[string]string{"device_id": device.ID, "project_id": device.Projects[0].ID}, 201, &assigned)
	b.call("POST", "/api/threads", map[string]string{"device_id": device.ID, "project_id": ""}, 201, &thread)
	if thread.ID == "" || thread.ProjectID != "" || thread.ID == assigned.ID {
		t.Fatalf("unexpected no-project session: %+v", thread)
	}
	path := "/api/threads/" + device.ID + "/" + thread.ID
	for _, fresh := range []Thread{assigned, thread} {
		s.store.mu.Lock()
		d := *s.store.data.Devices[device.ID]
		s.store.mu.Unlock()
		if err := s.loadHistory(context.Background(), d, fresh.ID); err != nil {
			t.Fatalf("fresh thread history (project=%q): %v", fresh.ProjectID, err)
		}
		var empty Thread
		b.call("GET", "/api/threads/"+device.ID+"/"+fresh.ID, nil, 200, &empty)
		if empty.HistoryError != nil || empty.LastSyncedAt.IsZero() || len(empty.Messages) != 0 || empty.External || empty.Status != "idle" {
			t.Fatalf("fresh thread did not load as an empty managed session: %+v", empty)
		}
	}
	if modelCalls.Load() != 0 {
		t.Fatal("reading empty thread history started a model turn")
	}
	t.Log("Fresh sessions with and without a project loaded before the first message without a model request")
	var skills skillChoices
	b.call("GET", "/api/devices/"+device.ID+"/skills?thread="+assigned.ID+"&project="+device.Projects[0].ID, nil, 200, &skills)
	foundSkill := false
	for _, skill := range skills.Skills {
		if skill.Name == "trend-fixture" {
			foundSkill = true
		}
	}
	if !foundSkill || modelCalls.Load() != 0 {
		t.Fatal("isolated project skill discovery failed or started a turn")
	}
	t.Log("Found the temporary skill using the official skills/list method without starting a turn")
	var catalog struct {
		Models           []json.RawMessage `json:"models"`
		CurrentSelection *modelSelection   `json:"currentSelection"`
	}
	b.call("GET", "/api/devices/"+device.ID+"/models", nil, 200, &catalog)
	if len(catalog.Models) == 0 {
		t.Fatal("official PC returned no models")
	}
	if catalog.CurrentSelection == nil || catalog.CurrentSelection.Model != "test-model" {
		t.Fatal("PC default model was not returned")
	}
	body := map[string]any{"input": "Reply with the integration confirmation.", "request_id": "fixture-request-0001", "model_selection": modelSelection{Model: "test-model", Effort: "high"}}
	body["files"] = []fileInput{{Name: "AgentTeam 测试.txt", Data: "YXR0YWNobWVudCBmaXh0dXJl"}}
	if os.Getenv("AGENTTEAM_IMAGE_TEST") == "1" {
		body["images"] = []imageInput{{DataURL: testImageURL(t, true), Name: "fixture.png"}}
	}
	var result Request
	b.call("POST", path+"/messages", body, 202, &result)
	if result.Status != "accepted" {
		t.Fatalf("turn not accepted: %+v", result)
	}
	uploaded, err := filepath.Glob(filepath.Join(home, "agentteam-attachments", "*", "1-AgentTeam 测试.txt"))
	if err != nil || len(uploaded) != 1 {
		t.Fatalf("expected one staged file, got %v (%v)", uploaded, err)
	}
	if data, err := os.ReadFile(uploaded[0]); err != nil || string(data) != "attachment fixture" {
		t.Fatalf("staged file differs from the upload: %v", err)
	}
	deadline = time.Now().Add(25 * time.Second)
	var got Thread
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if got.Status == "idle" || got.Status == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	found := false
	for _, m := range got.Messages {
		if m.Role == "assistant" && m.Text == "AgentTeam integration OK" {
			found = true
		}
	}
	mediaResponse, err := b.client.Get(b.base + path + "/files/" + hashToken("pc-file:"+uploaded[0]))
	if err != nil {
		t.Fatal(err)
	}
	mediaBody, _ := io.ReadAll(mediaResponse.Body)
	mediaResponse.Body.Close()
	if mediaResponse.StatusCode != 200 || string(mediaBody) != "attachment fixture" {
		t.Fatalf("official attachment preview failed: %d %s", mediaResponse.StatusCode, mediaBody)
	}
	if !found || got.Status != "idle" {
		t.Fatalf("did not receive official Codex output: %+v", got)
	}
	if !selectionSeen.Load() {
		t.Fatal("selected model and reasoning did not reach official model request")
	}
	b.call("POST", path+"/messages", body, 200, &result)
	body["model_selection"] = modelSelection{Model: "test-model", Effort: "low"}
	b.call("POST", path+"/messages", body, 409, nil)
	body["model_selection"] = modelSelection{Model: "test-model", Effort: "high"}
	body["input"] = "different content"
	b.call("POST", path+"/messages", body, 409, nil)
	if os.Getenv("AGENTTEAM_IMAGE_TEST") == "1" && !imageSeen.Load() {
		t.Fatal("image did not reach official runtime model request")
	}
	if !attachmentSeen.Load() {
		t.Fatal("the staged file path did not reach the model request")
	}
	if modelCalls.Load() != 1 {
		t.Fatalf("duplicate model requests: %d", modelCalls.Load())
	}
	// A physical connection loss must resume the executor session and keep the
	// already-running app-server process usable; never replay a model turn.
	rt := s.runtime(device.ID)
	oldPeer := rt.currentPeer()
	oldPeer.Close()
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if peer := rt.currentPeer(); peer != nil && peer != oldPeer {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if peer := rt.currentPeer(); peer == nil || peer == oldPeer {
		t.Fatal("executor did not reconnect")
	}
	body = map[string]any{"input": "Continue after reconnect.", "request_id": "fixture-request-0002"}
	b.call("POST", path+"/messages", body, 202, &result)
	if result.Status != "accepted" {
		t.Fatalf("turn after reconnect: %+v", result)
	}
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if got.Status == "idle" || got.Status == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Status != "idle" || modelCalls.Load() != 2 {
		t.Fatalf("reconnected session did not complete: status=%s calls=%d", got.Status, modelCalls.Load())
	}
	// Restart only the managed app-server, then resume the persisted PC thread.
	rt.mu.Lock()
	previousApp := rt.app
	rt.mu.Unlock()
	previousApp.stop()
	body = map[string]any{"input": "Continue the persisted thread in a fresh app-server.", "request_id": "fixture-request-0003"}
	b.call("POST", path+"/messages", body, 202, &result)
	if result.Status != "accepted" {
		t.Fatalf("persisted thread resume failed: %+v", result)
	}
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if got.Status == "idle" || got.Status == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Status != "idle" || modelCalls.Load() != 3 {
		t.Fatalf("persisted turn failed: status=%s calls=%d", got.Status, modelCalls.Load())
	}
	if len(got.Deliveries) != 3 {
		t.Fatalf("expected 3 delivery traces: %+v", got.Deliveries)
	}
	for _, trace := range got.Deliveries {
		if trace.ReceivedAt.IsZero() || trace.ForwardedAt.IsZero() || trace.AcceptedAt.IsZero() || trace.FirstResponseAt.IsZero() || trace.CompletedAt.IsZero() {
			t.Fatalf("incomplete delivery timestamps: %+v", trace)
		}
	}
	other := browser(t, httpServer.URL, "another-isolated-account")
	other.call("GET", path, nil, 404, nil)
	rt.mu.Lock()
	a := rt.app
	rt.mu.Unlock()
	a.stop()
	// A desktop-like second client and AgentTeam must control one official runtime.
	s.store.mu.Lock()
	d := *s.store.data.Devices[device.ID]
	s.store.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	events := make(chan relay.Message, 100)
	var desktop *app
	for ctx.Err() == nil {
		probe, done := context.WithTimeout(ctx, 3*time.Second)
		desktop, err = startAppTransport(probe, d, rt.currentPeer, func(_ *app, m relay.Message) {
			select {
			case events <- m:
			default:
			}
		}, runtime.GOOS == "windows", "")
		done()
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("shared runtime connection: %v", err)
	}
	defer desktop.stop()
	if _, err = desktop.call(ctx, "thread/resume", map[string]any{"threadId": thread.ID}); err != nil {
		t.Fatal(err)
	}
	// Remove only this fixture's local index to exercise native history import.
	s.store.mu.Lock()
	delete(s.store.data.Threads, threadKey(device.ID, thread.ID))
	s.store.dirty = true
	s.store.mu.Unlock()
	var syncResult struct {
		Synced int    `json:"synced"`
		Mode   string `json:"runtime_mode"`
	}
	for _, scope := range []any{map[string]int{"days": 7}, map[string]int{"days": 90}, map[string]bool{"all": true}} {
		b.call("POST", "/api/devices/"+device.ID+"/sync", scope, 200, &syncResult)
		if syncResult.Synced < 1 || syncResult.Mode != "shared_local" {
			t.Fatalf("shared history not detected for %v: %+v", scope, syncResult)
		}
	}
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if len(got.Messages) >= 6 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !got.External || len(got.Messages) < 6 {
		t.Fatal("native history missing")
	}
	// The next Web send must resume this same shared history automatically.
	body = map[string]any{"input": "Continue in the shared desktop runtime.", "request_id": "fixture-request-0004"}
	b.call("POST", path+"/messages", body, 202, &result)
	seen := false
	for !seen {
		select {
		case m := <-events:
			seen = m.Method == "turn/completed"
		case <-ctx.Done():
			t.Fatal("desktop-like client did not observe Web turn completion")
		}
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if got.Status == "idle" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.External || got.Status != "idle" || modelCalls.Load() != 4 {
		t.Fatalf("shared turn failed: %s calls=%d", got.Status, modelCalls.Load())
	}
	var settings executionSettings
	b.call("GET", path+"/settings", nil, 200, &settings)
	// The second native client changes the authoritative thread without starting a turn.
	if _, err := desktop.call(ctx, "thread/settings/update", map[string]any{"threadId": thread.ID, "model": "test-model", "approvalPolicy": "never", "sandboxPolicy": map[string]any{"type": "dangerFullAccess"}, "effort": "low"}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b.call("GET", path+"/settings", nil, 200, &settings)
		var selected modelSelection
		_ = json.Unmarshal(settings.ModelSelection, &selected)
		if settings.RuntimeMode == "full-access" && selected.Effort == "low" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var selected modelSelection
	_ = json.Unmarshal(settings.ModelSelection, &selected)
	if settings.RuntimeMode != "full-access" || selected.Effort != "low" {
		t.Fatalf("native settings were not observed: %+v %s", settings, settings.ModelSelection)
	}
	b.call("PATCH", path+"/settings", map[string]any{"change_id": uuid(), "expected_revision": settings.Revision, "runtime_mode": "approval-required"}, 200, &settings)
	b.call("PATCH", path+"/settings", map[string]any{"change_id": uuid(), "expected_revision": settings.Revision, "model_selection": modelSelection{Model: "test-model", Effort: "high"}}, 200, &settings)
	rawSettings, err := desktop.call(ctx, "thread/resume", map[string]any{"threadId": thread.ID, "excludeTurns": true})
	if err != nil {
		t.Fatal(err)
	}
	observed := executionSettingsFromNative(rawSettings, "")
	var observedModel modelSelection
	if observed != nil {
		_ = json.Unmarshal(observed.ModelSelection, &observedModel)
	}
	if observed == nil || observed.RuntimeMode != "approval-required" || observedModel.Effort != "high" {
		t.Fatalf("second native client did not observe Web settings: %s", rawSettings)
	}
	if modelCalls.Load() != 4 {
		t.Fatal("changing settings started an unexpected model turn")
	}
	other.call("GET", path+"/settings", nil, 404, nil)
	t.Log("Native ↔ Web model, reasoning, and permissions synchronized between two shared-runtime clients without starting a turn")
	// Simulate lost observer events after Web resume while the PC's persisted body exists.
	s.store.mu.Lock()
	live := s.store.data.Threads[threadKey(device.ID, thread.ID)]
	live.Messages = nil
	live.LastSyncedAt = time.Time{}
	delete(s.store.data.HistoryHashes, threadKey(device.ID, thread.ID))
	s.store.mu.Unlock()
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if len(got.Messages) >= 8 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.External || len(got.Messages) < 8 || got.LastSyncedAt.IsZero() || modelCalls.Load() != 4 {
		t.Fatalf("managed thread did not repair missed desktop history: messages=%d external=%v calls=%d", len(got.Messages), got.External, modelCalls.Load())
	}
	t.Log("A Web-resumed thread repaired missing desktop messages by read-only native reconciliation")
	if os.Getenv("AGENTTEAM_LARGE_HISTORY_TEST") == "1" {
		largeCtx, largeCancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer largeCancel()
		n, readErr := s.readNative(largeCtx, d, thread.ID)
		if readErr != nil {
			t.Fatalf("large native history read: %v", readErr)
		}
		expected := strings.Repeat("large-history-fixture-", 110000)
		found := false
		for _, turn := range n.Turns {
			for _, item := range turn.Items {
				if item.Type == "agentMessage" && item.Text == expected {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("large native history was truncated or dropped")
		}
		if _, readErr = s.readNative(largeCtx, d, thread.ID); readErr != nil {
			t.Fatalf("shared stream did not survive large read: %v", readErr)
		}
		t.Log("Native history larger than the executor replay window was read twice without loss")
	}
	if runtime.GOOS == "windows" {
		testInstalledDesktop(t, sharedURL, home)
	}
	other.call("GET", path, nil, 404, nil)
	rt.mu.Lock()
	sharedApp := rt.app
	rt.mu.Unlock()
	sharedApp.stop()

	// Keep an official model stream open while steering the SAME active turn.
	body = map[string]any{"input": "Begin a task that will receive a supplement.", "request_id": "fixture-request-0005"}
	b.call("POST", path+"/messages", body, 202, &result)
	initialTurn := result.TurnID
	select {
	case <-steerEntered:
	case <-time.After(15 * time.Second):
		t.Fatal("steering fixture never entered model stream")
	}
	supplement := map[string]any{"input": "Supplement the running task.", "request_id": "fixture-request-steer-0001"}
	if os.Getenv("AGENTTEAM_IMAGE_TEST") == "1" {
		images := make([]imageInput, 4)
		for i := range images {
			images[i] = imageInput{DataURL: testImageURL(t, os.Getenv("AGENTTEAM_STEER_LARGE_IMAGE_TEST") == "1"), Name: fmt.Sprintf("steer-%d.png", i)}
		}
		supplement["images"] = images
	}
	b.call("POST", path+"/messages", supplement, 202, &result)
	if result.Status != "accepted" || result.Mode != "steer" || result.TurnID != initialTurn {
		t.Fatalf("steer not accepted by official runtime: %+v", result)
	}
	b.call("POST", path+"/messages", supplement, 200, &result)
	close(steerGate)
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		got = Thread{}
		b.call("GET", path, nil, 200, &got)
		if got.Status == "idle" && steerSeen.Load() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Status != "idle" || !steerSeen.Load() || (os.Getenv("AGENTTEAM_IMAGE_TEST") == "1" && !steerImageSeen.Load()) {
		t.Fatalf("official steer was not consumed: state=%s seen=%v image=%v calls=%d", got.Status, steerSeen.Load(), steerImageSeen.Load(), modelCalls.Load())
	}
	// A stale active turn must produce a rejected supplement, not a new model turn.
	callsBefore := modelCalls.Load()
	s.store.mu.Lock()
	s.store.data.Threads[threadKey(device.ID, thread.ID)].Status = "running"
	s.store.data.Threads[threadKey(device.ID, thread.ID)].ActiveTurnID = initialTurn
	s.store.mu.Unlock()
	staleSupplement := map[string]any{"input": "Do not start a new turn for a stale supplement.", "request_id": "fixture-request-stale-steer"}
	b.call("POST", path+"/messages", staleSupplement, 202, &result)
	if result.Status != "rejected" || result.Mode != "steer" || modelCalls.Load() != callsBefore {
		t.Fatalf("stale steer changed execution: %+v calls=%d", result, modelCalls.Load())
	}
	t.Log("Official active-turn text/image steering and request-ID deduplication passed; stale steering never starts a new turn")
	t.Log("Two independent clients attached to one official app-server; native history/resume and shared turn events passed")
	t.Log("PC-hosted official Codex turn completed; model traffic stayed on the PC's configured endpoint; retries were deduplicated")
	t.Log("Executor reconnection and persisted PC thread resumption passed")

	taskSpecs := []collaborationTaskSpec{
		{ID: "implementation", Title: "实现", Detail: "交付结果", Role: "implementer", DeviceID: device.ID, ProjectID: device.Projects[0].ID},
		{ID: "review", Title: "复核", Detail: "复核实现结果", Role: "reviewer", DeviceID: device.ID, ProjectID: device.Projects[0].ID, Dependencies: []string{"implementation"}},
	}
	planBytes, err := json.Marshal(map[string]any{"tasks": taskSpecs})
	if err != nil {
		t.Fatal(err)
	}
	plan := string(planBytes)
	collaborationStart.Store(modelCalls.Load())
	collaborationPlan.Store(&plan)
	b.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: device.ID, Capacity: 2}}}, 200, nil)
	var run collaborationRun
	runInput := collaborationCreate{Title: "Official fixture", Goal: "Plan and complete two related tasks.", DeviceID: device.ID, RequestID: uuid()}
	runInput.ModelConfig = &collaborationModelConfig{
		Overall: &collaborationModelSelection{Model: "test-model", Effort: "medium"},
		Roles: map[string]*collaborationModelSelection{
			"coordinator": {Effort: "high"},
			"reviewer":    {Model: "test-model", Effort: "low"},
		},
	}
	b.call("POST", "/api/collaborations", runInput, 202, &run)
	runPath := "/api/collaborations/" + run.ID
	b.call("POST", "/api/collaborations", runInput, 200, &run)
	waitForRun := func(expected string) {
		t.Helper()
		for end := time.Now().Add(25 * time.Second); time.Now().Before(end); {
			run = collaborationRun{}
			b.call("GET", runPath, nil, 200, &run)
			if run.Status == expected {
				return
			}
			if run.Status == "unknown" || run.Status == "failed" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("expected collaboration %s, got %+v", expected, run)
	}
	waitForRun("draft")
	if !collaborationEffortSeen.Load() {
		t.Fatal("coordinator effort override did not reach the default model")
	}
	if len(run.Tasks) != 2 || run.ThreadID == "" || modelCalls.Load()-collaborationStart.Load() != 1 {
		t.Fatalf("planner did not produce a validated draft: %+v, model calls: %d", run, modelCalls.Load())
	}
	for _, task := range run.Tasks {
		want := runInput.ModelConfig.forRole(task.Role)
		if task.ModelSelection == nil || task.ModelSelection.Model != want.Model || task.ModelSelection.Effort != want.Effort {
			t.Fatalf("draft role %s used unexpected model selection: %+v", task.Role, task.ModelSelection)
		}
	}
	coordinatorID := run.ThreadID
	var coordinatorSettings executionSettings
	b.call("GET", "/api/threads/"+device.ID+"/"+coordinatorID+"/settings", nil, 200, &coordinatorSettings)
	if run.AccessMode != collaborationFullAccess || coordinatorSettings.RuntimeMode != collaborationFullAccess {
		t.Fatalf("coordinator did not use full access: run=%s thread=%s", run.AccessMode, coordinatorSettings.RuntimeMode)
	}
	b.call("GET", "/api/threads/"+device.ID+"/"+coordinatorID+"?sync=1", nil, 200, nil)
	taskSpecs[0].Title = "更新后的实现"
	revisedBytes, err := json.Marshal(map[string]any{"tasks": taskSpecs})
	if err != nil {
		t.Fatal(err)
	}
	revisedPlan := string(revisedBytes)
	collaborationPlan.Store(&revisedPlan)
	revisionID := uuid()
	revision := map[string]any{"revision": run.Revision, "request_id": revisionID, "instruction": "Change the first task title."}
	b.call("POST", runPath+"/revise", revision, 202, &run)
	b.call("POST", runPath+"/revise", revision, 200, &run)
	waitForRun("draft")
	if run.ThreadID != coordinatorID || run.DraftRequestID != revisionID || run.DraftFeedback == "" ||
		len(run.Tasks) != 2 || run.Tasks[0].Title != taskSpecs[0].Title || modelCalls.Load()-collaborationStart.Load() != 2 {
		t.Fatalf("revision did not update the original draft exactly once: %+v, model calls: %d", run, modelCalls.Load())
	}
	start := map[string]int{"revision": run.Revision}
	b.call("POST", runPath+"/start", start, 202, &run)
	b.call("POST", runPath+"/start", start, 200, &run)
	waitForRun("completed")
	if run.Summary != "协作汇总测试结果" || len(run.Tasks) != 2 ||
		run.Tasks[0].Status != "completed" || run.Tasks[1].Status != "completed" ||
		run.Tasks[0].ThreadID == run.Tasks[1].ThreadID || run.Tasks[0].ThreadID == run.ThreadID ||
		run.Tasks[0].Result != "协作子任务测试结果" || modelCalls.Load()-collaborationStart.Load() != 5 {
		t.Fatalf("unexpected collaboration result: %+v, model calls: %d", run, modelCalls.Load())
	}
	t.Log("Official executor hosted coordinator planning and revision, two dependent worker sessions and summary without replaying requests")

	artifactPath := filepath.Join(home, "visualizations", "2026", "12", "04", uuid(), "fixture.gif")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0700); err != nil {
		t.Fatal(err)
	}
	gif, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, gif, 0600); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.ToSlash(artifactPath)
	if runtime.GOOS == "windows" {
		mdPath = "/" + mdPath
	}
	wordPath := filepath.Join(project, "outputs", "三科试题与考点总结.docx")
	if err := os.MkdirAll(filepath.Dir(wordPath), 0700); err != nil {
		t.Fatal(err)
	}
	wordBytes := []byte("PK\x03\x04AgentTeam Word output fixture")
	if err := os.WriteFile(wordPath, wordBytes, 0600); err != nil {
		t.Fatal(err)
	}
	artifactMarkdown := "![像素工作区动画](<" + mdPath + ">)\n[下载 Word 文档](<" + filepath.ToSlash(wordPath) + ">)"
	pdfPath := filepath.Join(root, "Downloads", "AgentTeam_冷笑话_final.pdf")
	if err := os.MkdirAll(filepath.Dir(pdfPath), 0700); err != nil {
		t.Fatal(err)
	}
	pdfBytes := []byte("%PDF-1.4\nAgentTeam Downloads fixture\n%%EOF")
	if err := os.WriteFile(pdfPath, pdfBytes, 0600); err != nil {
		t.Fatal(err)
	}
	artifactMarkdown += "\n[下载 AgentTeam 冷笑话 PDF](" + pdfPath + ")"
	buildDir := filepath.Join(project, "dist-"+uuid())
	if err := os.MkdirAll(buildDir, 0700); err != nil {
		t.Fatal(err)
	}
	buildPath := filepath.Join(buildDir, "application.patch")
	buildBytes := []byte("patch output fixture")
	if err := os.WriteFile(buildPath, buildBytes, 0600); err != nil {
		t.Fatal(err)
	}
	artifactMarkdown += "\n程序交付：`" + filepath.ToSlash(buildPath) + "`"
	// A normal conversation can deliver an archive and checksum from a custom
	// directory using either desktop Markdown paths or project-relative links.
	archiveName := "release fixture.tar"
	customArchive := filepath.Join(buildDir, archiveName)
	if err := os.WriteFile(customArchive, buildBytes, 0600); err != nil {
		t.Fatal(err)
	}
	relativeSum := filepath.Base(buildDir) + "/release.sha256"
	if err := os.WriteFile(filepath.Join(project, relativeSum), []byte("checksum fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	markdownArchive := filepath.ToSlash(customArchive)
	if runtime.GOOS == "windows" {
		markdownArchive = "/" + markdownArchive
	}
	artifactMarkdown += "\n[下载镜像](<" + markdownArchive + ">) · [SHA256](" + relativeSum + ")"
	chartBytes := []byte(`<label>Sample <input type="range" min="0" max="2"></label>`)
	chartPath := filepath.Join(project, "outputs", "trend.html")
	if err := os.WriteFile(chartPath, chartBytes, 0600); err != nil {
		t.Fatal(err)
	}
	chartJSON, _ := json.Marshal(map[string]string{"path": chartPath, "mode": "wide"})
	artifactMarkdown += "\n" + chartContentPrefix + string(chartJSON) + chartContentSuffix
	visualizationReply.Store(&artifactMarkdown)
	artifactCtx, cancelArtifact := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancelArtifact()
	artifactResult, err := s.executeCollaborationTurn(artifactCtx, collaborationTurn{
		Group: d.Group, DeviceID: device.ID,
		ProjectID: device.Projects[0].ID, RequestID: uuid(), Input: "Return the AgentTeam fixture GIF.", ReadOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	archiveJob := collaborationJob{RunID: run.ID, Kind: "task", TaskID: "implementation", Principal: browserSession{Group: d.Group}, Turn: collaborationTurn{Group: d.Group, DeviceID: device.ID, RequestID: uuid()}}
	s.archiveCollaborationOutput(artifactCtx, archiveJob, &artifactResult)
	var archivedChart ChatFile
	for _, f := range artifactResult.ArtifactFiles {
		if f.Name == "trend.html" && f.Archive != "" {
			archivedChart = f
		}
	}
	if archivedChart.ID == "" {
		t.Fatal("Codex interactive chart was not archived")
	}
	var archived ChatFile
	for _, f := range artifactResult.ArtifactFiles {
		if f.Name == "application.patch" {
			archived = f
		}
	}
	if archived.Archive == "" {
		t.Fatalf("custom output directory missing from archive: %+v", artifactResult.ArtifactFiles)
	}
	s.store.mu.Lock()
	s.store.data.Collaborations[run.ID].SummaryArtifactFiles = append(s.store.data.Collaborations[run.ID].SummaryArtifactFiles, archived)
	s.store.data.Collaborations[run.ID].SummaryArtifactFiles = append(s.store.data.Collaborations[run.ID].SummaryArtifactFiles, archivedChart)
	s.store.mu.Unlock()
	if err := os.Remove(buildPath); err != nil {
		t.Fatal(err)
	}
	archivedResponse, err := b.client.Get(b.base + "/api/collaborations/" + archived.Archive + "?download=1")
	if err != nil {
		t.Fatal(err)
	}
	downloaded, err := io.ReadAll(archivedResponse.Body)
	archivedResponse.Body.Close()
	if err != nil || archivedResponse.StatusCode != 200 || !bytes.Equal(downloaded, buildBytes) {
		t.Fatalf("archived file missing after source removal: %d", archivedResponse.StatusCode)
	}
	artifactThreadPath := "/api/threads/" + device.ID + "/" + artifactResult.ThreadID
	for _, chartURL := range []string{artifactThreadPath + "/files/" + archivedChart.ID, "/api/collaborations/" + archivedChart.Archive} {
		resp, err := b.client.Get(b.base + chartURL + "?download=1")
		if err != nil {
			t.Fatal(err)
		}
		payload, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil || resp.StatusCode != 200 || !bytes.Equal(chartBytes, payload) || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("Expected a sandboxed interactive file download, got HTTP %d", resp.StatusCode)
		}
		if err := os.Remove(chartPath); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	t.Log("Codex interactive chart verified through thread and offline collaboration archive")
	var artifactThread Thread
	b.call("GET", artifactThreadPath, nil, 200, &artifactThread)
	var artifactID, wordID, pdfID string
	for _, message := range artifactThread.Messages {
		if message.Role == "assistant" && strings.HasPrefix(message.Text, "像素工作区动画\n下载 Word 文档\n下载 AgentTeam 冷笑话 PDF") && len(message.Attachments) >= 3 {
			artifactID = message.Attachments[0].ID
			wordID = message.Attachments[1].ID
			pdfID = message.Attachments[2].ID
		}
	}
	for name, want := range map[string][]byte{archiveName: buildBytes, "release.sha256": []byte("checksum fixture")} {
		var file ChatFile
		for _, message := range artifactThread.Messages {
			for _, candidate := range message.Attachments {
				if candidate.Name == name && candidate.OutputTurn == artifactResult.TurnID {
					file = candidate
				}
			}
		}
		if file.ID == "" {
			t.Fatalf("normal conversation missing reported output %s", name)
		}
		fileURL := b.base + artifactThreadPath + "/files/" + file.ID + "?download=1&turn="
		resp, err := b.client.Get(fileURL + file.OutputTurn)
		if err != nil {
			t.Fatal(err)
		}
		got, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || readErr != nil || !bytes.Equal(got, want) {
			t.Fatalf("reported output %s: status %d, read %v", name, resp.StatusCode, readErr)
		}
		resp, err = b.client.Get(fileURL + "other-turn")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatal("foreign turn exposed reported output")
		}
	}
	if artifactID == "" {
		t.Fatal("native assistant GIF not included in the browser projection")
	}
	for _, request := range []struct{ query, disposition string }{{"", "inline"}, {"?download=1", "attachment"}} {
		response, err := b.client.Get(b.base + artifactThreadPath + "/files/" + artifactID + request.query)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || response.Header.Get("Content-Type") != "image/gif" ||
			!strings.HasPrefix(response.Header.Get("Content-Disposition"), request.disposition) || !bytes.Equal(raw, gif) {
			t.Fatalf("native GIF %s failed: status=%d type=%s err=%v", request.disposition, response.StatusCode, response.Header.Get("Content-Type"), err)
		}
	}
	t.Log("Assistant-generated visualization GIF rendered as an inline attachment and downloaded byte-for-byte")

	// The same authorized attachment crosses the old whole-file limit.
	// A suffix request must read the tail without transferring the rest.
	const rangedSize = 16 << 20
	tail := []byte("agentteam-range-fixture")
	artifact, err := os.OpenFile(artifactPath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := artifact.WriteAt(tail, rangedSize-int64(len(tail)))
	if err := errors.Join(writeErr, artifact.Close()); err != nil {
		t.Fatal(err)
	}
	rangeReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.base+artifactThreadPath+"/files/"+artifactID+"?download=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	rangeReq.Header.Set("Range", fmt.Sprintf("bytes=-%d", len(tail)))
	rangeResponse, err := b.client.Do(rangeReq)
	if err != nil {
		t.Fatal(err)
	}
	rangeBytes, readErr := io.ReadAll(io.LimitReader(rangeResponse.Body, int64(len(tail)+1)))
	rangeResponse.Body.Close()
	wantRange := fmt.Sprintf("bytes %d-%d/%d", rangedSize-len(tail), rangedSize-1, rangedSize)
	if readErr != nil || rangeResponse.StatusCode != http.StatusPartialContent ||
		rangeResponse.Header.Get("Content-Range") != wantRange || !bytes.Equal(rangeBytes, tail) {
		t.Fatalf("native attachment range failed: status=%d range=%s err=%v", rangeResponse.StatusCode, rangeResponse.Header.Get("Content-Range"), readErr)
	}

	if wordID == "" {
		t.Fatal("project Word output was not exposed as a downloadable attachment")
	}
	wordResponse, err := b.client.Get(b.base + artifactThreadPath + "/files/" + wordID + "?download=1")
	if err != nil {
		t.Fatal(err)
	}
	downloadedWord, err := io.ReadAll(wordResponse.Body)
	wordResponse.Body.Close()
	if err != nil || wordResponse.StatusCode != 200 || !bytes.Equal(downloadedWord, wordBytes) ||
		!strings.HasPrefix(wordResponse.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("Word output download failed: status=%d err=%v", wordResponse.StatusCode, err)
	}
	pdfResp, err := b.client.Get(b.base + artifactThreadPath + "/files/" + pdfID + "?download=1")
	if err != nil {
		t.Fatal(err)
	}
	downloadedPDF, err := io.ReadAll(pdfResp.Body)
	pdfResp.Body.Close()
	if err != nil || pdfResp.StatusCode != 200 || !bytes.Equal(downloadedPDF, pdfBytes) || !strings.HasPrefix(pdfResp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("Downloads PDF failed: %d %v", pdfResp.StatusCode, err)
	}
	t.Log("Project outputs Word attachment downloaded byte-for-byte through the official executor")

	stopCtx, cancelStop := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancelStop()
	var stopRequested atomic.Bool
	type stoppedCollaboration struct {
		result collaborationTurnResult
		err    error
	}
	stopped := make(chan stoppedCollaboration, 1)
	beforeStop := modelCalls.Load()
	go func() {
		result, err := s.executeCollaborationTurn(stopCtx, collaborationTurn{
			Group: d.Group, DeviceID: device.ID, ProjectID: device.Projects[0].ID,
			RequestID: uuid(), Input: stopFixtureInput, ReadOnly: true, StopRequested: stopRequested.Load,
		})
		stopped <- stoppedCollaboration{result: result, err: err}
	}()
	select {
	case <-stopEntered:
		stopRequested.Store(true)
	case call := <-stopped:
		t.Fatalf("official task exited before stop: %+v, %v", call.result, call.err)
	case <-stopCtx.Done():
		t.Fatal("official task did not reach its model request")
	}
	select {
	case call := <-stopped:
		if call.err != nil || !call.result.Stopped || call.result.Unknown || modelCalls.Load() != beforeStop+1 {
			t.Fatalf("official task did not confirm the exact interrupted turn: %+v, %v", call.result, call.err)
		}
	case <-stopCtx.Done():
		t.Fatal("official task did not confirm its interruption")
	}
	t.Log("Official executor confirmed stopping the exact collaboration turn without replay")

	followUpPath := "/api/threads/" + device.ID + "/" + run.ThreadID
	followUp := map[string]string{"input": "Continue the completed collaboration in this conversation.", "request_id": uuid()}
	beforeFollowUp := modelCalls.Load()
	var followUpReceipt Request
	b.call("POST", followUpPath+"/messages", followUp, 202, &followUpReceipt)
	b.call("POST", followUpPath+"/messages", followUp, 200, &followUpReceipt)
	if followUpReceipt.Status != "accepted" || followUpReceipt.ThreadID != threadKey(device.ID, run.ThreadID) {
		t.Fatalf("follow-up did not reuse the coordinator conversation: %+v", followUpReceipt)
	}
	for end := time.Now().Add(10 * time.Second); modelCalls.Load() == beforeFollowUp && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	b.call("GET", runPath, nil, 200, &run)
	if run.Status != "completed" || modelCalls.Load() != beforeFollowUp+1 {
		t.Fatalf("follow-up reran or modified collaboration: %s, model calls %d", run.Status, modelCalls.Load()-beforeFollowUp)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		thread, _ := s.thread(d.Group, device.ID, run.ThreadID)
		if thread.Status == "idle" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	previous := run
	continuation := map[string]string{"request_id": uuid(), "goal": "Do another round in the same team.", "context": "Keep two independently tracked tasks."}
	var next collaborationRun
	b.call("POST", runPath+"/continue", continuation, 202, &next)
	var repeatedNext collaborationRun
	b.call("POST", runPath+"/continue", continuation, 200, &repeatedNext)
	if next.ID != previous.ID || next.ID != repeatedNext.ID || next.ThreadID != previous.ThreadID ||
		len(next.History) != 1 || next.History[0].Summary != previous.Summary || len(next.History[0].Tasks) != len(previous.Tasks) {
		t.Fatalf("continuation did not preserve the collaboration and its previous phase: %+v", next)
	}
	waitForRun("draft")
	if !run.DraftPhase || len(run.Tasks) != 2 || run.ThreadID != previous.ThreadID ||
		len(run.History) != 1 || modelCalls.Load() != beforeFollowUp+2 {
		t.Fatalf("continuation did not prepare a draft in the original session: %+v, model calls %d", run, modelCalls.Load()-beforeFollowUp)
	}
	for i, task := range run.Tasks {
		if task.ThreadID == "" || task.ThreadID != previous.Tasks[i].ThreadID {
			t.Fatalf("continuation draft did not reuse worker %s: %+v", task.ID, task)
		}
	}
	b.call("POST", runPath+"/continue", continuation, 200, &repeatedNext)
	if repeatedNext.Status != "draft" || repeatedNext.Revision != run.Revision || len(repeatedNext.History) != 1 {
		t.Fatalf("repeating continuation changed the draft or its history: %+v", repeatedNext)
	}
	b.call("POST", runPath+"/start", map[string]int{"revision": run.Revision}, 202, nil)
	waitForRun("completed")
	if run.Summary != "协作汇总测试结果" || run.DraftPhase || len(run.Tasks) != 2 ||
		len(run.History) != 1 || run.Goal != continuation["goal"] || modelCalls.Load() != beforeFollowUp+5 {
		t.Fatalf("confirmed continuation did not complete: %+v", run)
	}
	for i, task := range run.Tasks {
		if task.ThreadID != previous.Tasks[i].ThreadID {
			t.Fatalf("continuation executed worker %s in a new session: %+v", task.ID, task)
		}
	}
	// The producer file was removed above. A restricted downstream worker must
	// receive the archived bytes on its own executor before its turn starts.
	nextJob := archiveJob
	nextJob.Turn = collaborationTurn{Group: d.Group, DeviceID: device.ID, ProjectID: device.Projects[0].ID, RequestID: uuid(), ReadOnly: true, Input: "Read the attached delivery."}
	nextJob.Inputs = []collaborationInputFile{{Device: device.ID, File: archived}}
	if err := s.prepareCollaborationInputs(&nextJob); err != nil {
		t.Fatal(err)
	}
	if _, err := s.executeCollaborationTurn(t.Context(), nextJob.Turn); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(home, "agentteam-attachments", "*", "1-application.patch"))
	if err != nil || len(files) != 1 {
		t.Fatalf("missing forwarded file %v %v", files, err)
	}
	forwardedBytes, err := os.ReadFile(files[0])
	if err != nil || !bytes.Equal(forwardedBytes, buildBytes) {
		t.Fatal("forwarded patch content mismatch", err)
	}
	officeStart.Store(modelCalls.Load())
	run = collaborationRun{}
	b.call("POST", "/api/collaborations", collaborationCreate{TemplateID: officeTemplateID, Title: "Office fixture", DeviceID: device.ID, ProjectID: device.Projects[0].ID, RequestID: uuid()}, 202, &run)
	runPath = "/api/collaborations/" + run.ID
	for _, role := range []string{"writer", "reviewer"} {
		b.call("POST", runPath+"/office/members", roleReference{role, 1}, 202, nil)
	}
	library := runPath + "/office/library"
	note := officeLibraryInput{Action: "create", ID: uuid(), Title: "Test note", Kind: "guide", Scope: officeScope{DeviceID: device.ID, ProjectID: device.Projects[0].ID}, Text: "local-fixture-archived-reference"}
	var folioCatalog officeLibraryView
	b.call("POST", library, note, 200, &folioCatalog)
	b.call("POST", library, note, 200, &folioCatalog)
	if len(folioCatalog.Items) != 1 || folioCatalog.Text != "" {
		t.Fatal("archive not idempotent")
	}
	record := officeLibraryInput{Action: "read", ID: folioCatalog.Items[0].ID, Scope: note.Scope}
	b.call("POST", library, record, 200, &folioCatalog)
	if folioCatalog.Text != note.Text {
		t.Fatal("local note did not round trip")
	}
	record.Action = "pin"
	b.call("POST", library, record, 200, nil)
	input := officeInput{RequestID: uuid(), Text: "Check and publish a number."}
	b.call("POST", runPath+"/office/messages", input, 202, nil)
	b.call("POST", runPath+"/office/messages", input, 200, nil)
	waitForRun("completed")
	if len(run.Tasks) != 2 || run.Tasks[0].Result != "Published: 42" || run.Tasks[1].OfficeFrom != "writer" || !directReplySeen.Load() || modelCalls.Load()-officeStart.Load() != 4 {
		t.Fatalf("office direct reply was not delivered exactly once: %+v", run.Tasks)
	}
	if !officeArchiveSeen.Load() {
		t.Fatal("missing local archive in worker context")
	}
	record.Action = "unpin"
	b.call("POST", library, record, 200, nil)
	record.Action = "forget"
	b.call("POST", library, record, 200, nil)
	writer := run.Tasks[0]
	if writer.ThreadID == "" || writer.ThreadID == run.ThreadID || writer.ThreadID == run.Tasks[1].ThreadID {
		t.Fatal("office sessions not isolated")
	}
	b.call("POST", runPath+"/office/messages", officeInput{RequestID: uuid(), Text: "@" + writer.Title + " Please continue."}, 202, nil)
	waitForRun("completed")
	if len(run.Tasks) != 1 || run.Tasks[0].ThreadID == "" || run.Tasks[0].ThreadID == writer.ThreadID || modelCalls.Load()-officeStart.Load() != 5 {
		t.Fatal("direct mention after unpin must isolate private context and skip the assistant")
	}
	publicWriter := run.Tasks[0].ThreadID
	// A caller in another account has no connection to the enrolled executor.
	// Only approval by the lender can create a dedicated turn on that PC.
	borrower := browser(t, httpServer.URL, "office-borrower")
	var remote struct {
		ID string `json:"device_id"`
	}
	borrower.call("POST", "/api/devices", map[string]string{"name": "Borrower PC"}, 201, &remote)
	borrower.call("PUT", "/api/collaboration/pool", map[string]any{"devices": []collaborationPoolDevice{{DeviceID: remote.ID, Capacity: 1}}}, 200, nil)
	var host collaborationRun
	borrower.call("POST", "/api/collaborations", collaborationCreate{TemplateID: officeTemplateID, Title: "Receiver", DeviceID: remote.ID, RequestID: uuid()}, 202, &host)
	var receipt map[string]string
	b.call("POST", exchangePath+"/offers", map[string]string{"listing_id": host.Office.PublicID, "role_id": "writer", "device_id": device.ID,
		"project_id": device.Projects[0].ID, "request_id": uuid()}, 202, &receipt)
	link := exchangePath + "/offers/" + receipt["id"]
	borrower.call("POST", link, officeLoanAction{Action: "join"}, 200, nil)
	in := officeInput{RequestID: uuid(), Text: "@all Check the headline.", ShareWith: []string{receipt["id"]}}
	borrower.call("POST", "/api/collaborations/"+host.ID+"/office/messages", in, 202, nil)
	work := exchangeView(b).Outgoing[0]
	for range 2 {
		b.call("POST", link, officeLoanAction{Action: "start", WorkID: work.WorkID}, 200, nil)
	}
	officePath := runPath
	runPath = "/api/collaborations/" + work.PrivateID
	waitForRun("completed")
	if len(run.Tasks) != 1 || run.Tasks[0].ThreadID == writer.ThreadID || run.Tasks[0].ThreadID == "" || modelCalls.Load()-officeStart.Load() != 6 {
		t.Fatal("the loan must execute exactly once on a dedicated thread")
	}
	borrower.call("GET", runPath, nil, 404, nil)
	b.call("POST", link, officeLoanAction{Action: "publish", WorkID: work.WorkID, Text: "Approved."}, 200, nil)
	runPath = officePath
	// Run a bounded vote on the same office and real app-server. Retrying
	// the submit must not start a second meeting or generate duplicate votes.
	vote := officeInput{RequestID: uuid(), Text: "Can we schedule a review?", Meeting: &officeMeeting{Kind: "vote", Participants: []string{"writer", "reviewer"}}}
	b.call("POST", runPath+"/office/messages", vote, 202, nil)
	b.call("POST", runPath+"/office/messages", vote, 200, nil)
	waitForRun("completed")
	m := run.Office.Messages[len(run.Office.Messages)-1]
	if m.RequestID != vote.RequestID || len(run.Tasks) != 4 || run.Tasks[0].ThreadID != publicWriter || run.Tasks[2].OfficeChoice != "yes" || run.Tasks[3].OfficeChoice != "yes" ||
		run.Summary != "Minutes: ask the owner to confirm a date." || modelCalls.Load()-officeStart.Load() != 11 || len(m.Meters) != 5 {
		t.Fatalf("incomplete office vote: %d tasks, %d measured turns, %d model calls", len(run.Tasks), len(m.Meters), modelCalls.Load()-officeStart.Load())
	}
	for _, meter := range m.Meters {
		if meter.Start.IsZero() || meter.End.Before(meter.Start) || meter.Uncertain || meter.Tokens != 15 || meter.Request != "" {
			t.Fatalf("incorrect execution measurement: %+v", meter)
		}
	}
	t.Log("Official executor confirmed the local archive, two rounds, two votes, one set of minutes and five measured turns")
	// Exercise the actual office-wide cancellation endpoint, including a
	// waiting follow-up. The model fixture only unblocks on interruption.
	stop := officeInput{RequestID: uuid(), Text: "@" + writer.Title + " " + stopFixtureInput}
	b.call("POST", runPath+"/office/messages", stop, 202, nil)
	select {
	case <-stopEntered:
	case <-time.After(20 * time.Second):
		t.Fatal("office stop fixture never started")
	}
	b.call("POST", runPath+"/office/messages", officeInput{RequestID: uuid(), Text: "Follow-up must not run."}, 202, nil)
	b.call("POST", runPath+"/action", map[string]string{"action": "cancel", "office_session": stop.RequestID}, 200, nil)
	waitForRun("canceled")
	if !run.Office.Messages[len(run.Office.Messages)-1].Canceled || modelCalls.Load()-officeStart.Load() != 12 {
		t.Fatal("the emergency stop did not cancel the office queue")
	}
	t.Log("Official executor confirmed office peer messages, private lending and emergency stop without replay")

	// The first round prompt does not inject peer answers. Seeing the first
	// participant's marker during the second role proves real thread reuse.
	run = collaborationRun{}
	b.call("POST", "/api/collaborations", collaborationCreate{SingleAgent: true, TemplateID: officeTemplateID, Title: "Shared meeting", DeviceID: device.ID, ProjectID: device.Projects[0].ID, RequestID: uuid()}, 202, &run)
	runPath = "/api/collaborations/" + run.ID
	for _, role := range []string{"writer", "reviewer"} {
		b.call("POST", runPath+"/office/members", roleReference{role, 1}, 202, nil)
	}
	vote.RequestID = uuid()
	b.call("POST", runPath+"/office/messages", vote, 202, nil)
	b.call("POST", runPath+"/office/messages", vote, 200, nil)
	waitForRun("completed")
	if !sharedRoleSeen.Load() || run.ThreadID == "" || len(run.Tasks) != 4 || run.Tasks[2].OfficeChoice != "yes" || run.Tasks[3].OfficeChoice != "yes" ||
		run.Summary != "Minutes: ask the owner to confirm a date." || modelCalls.Load()-officeStart.Load() != 17 {
		t.Fatalf("shared vote lost history or repeated a turn: calls=%d seen=%t", modelCalls.Load()-officeStart.Load(), sharedRoleSeen.Load())
	}
	for _, task := range run.Tasks {
		if task.ThreadID != run.ThreadID {
			t.Fatal("shared meeting opened a separate thread")
		}
	}
	t.Log("Official executor kept four contributions and one summary in the same session")
	exerciseOfficialRoleTools(t, s, run.ID, &nativeCalls)
}

func testHelperURL(t *testing.T, s *Server, endpoint string) string {
	t.Helper()
	public, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "connect-root.pem"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := connect.Trust(public)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			local, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				remote, err := connect.Dial(ctx, endpoint, cfg)
				if err != nil {
					local.Close()
					return
				}
				connect.Forward(local, remote)
			}()
		}
	}()
	return "http://" + ln.Addr().String()
}

func TestBindingHelper(t *testing.T) {
	s, srv := testServerWithoutMaintenance(t)
	origin := testHelperURL(t, s, srv.URL)
	b := browser(t, origin, "helper-test-account")
	var options map[string]string
	b.call("GET", "/api/device-binding", nil, 200, &options)
	if options["method"] != "connected" || options["endpoint"] != origin {
		t.Fatalf("helper method: %v", options)
	}
	var reply map[string]any
	b.call("POST", "/api/devices", map[string]string{"name": "helper-test"}, 201, &reply)
	if reply["server_url"] != origin || reply["device_token"] == "" {
		t.Fatal("incorrect helper binding")
	}
	b.call("POST", "/api/devices/"+reply["device_id"].(string)+"/recovery", map[string]string{}, 200, &reply)
	if reply["server_url"] != origin {
		t.Fatal("incorrect recovery address")
	}
}

func TestBindingMethodUsesAdvertisedAddress(t *testing.T) {
	s := &Server{}
	for _, tc := range []struct{ url, method string }{
		{"https://team.example", "https"}, {"http://192.168.1.2:8080", "helper"}, {"http://localhost:8080", "loopback"}, {"http://[::1]:8080", "loopback"},
	} {
		s.cfg.ExecutorURL = tc.url
		req := httptest.NewRequest("GET", "http://inside-container:8080/api/device-binding", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		res := httptest.NewRecorder()
		s.bindingOptions(res, req, browserSession{})
		var reply map[string]string
		if err := json.Unmarshal(res.Body.Bytes(), &reply); err != nil || reply["method"] != tc.method || reply["endpoint"] != tc.url {
			t.Fatalf("recommendation for %s: %v", tc.url, reply)
		}
	}
}
