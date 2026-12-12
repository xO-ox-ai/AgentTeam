package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentteam/internal/noise"
	"agentteam/internal/relay"
)

type deadlineWriter struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
	broken    bool
}

func (w *deadlineWriter) SetWriteDeadline(d time.Time) error {
	w.deadlines = append(w.deadlines, d)
	return nil
}
func (w *deadlineWriter) Write(b []byte) (int, error) {
	if w.broken {
		return 0, errors.New("broken pipe")
	}
	return w.ResponseRecorder.Write(b)
}
func TestEventWriteClearsDeadlineEvenOnFailure(t *testing.T) {
	for _, broken := range []bool{false, true} {
		w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder(), broken: broken}
		err := writeEvent(w, "event: heartbeat\ndata: {}\n\n")
		if (err != nil) != broken || len(w.deadlines) != 2 || w.deadlines[0].IsZero() || !w.deadlines[1].IsZero() {
			t.Fatalf("broken=%v err=%v deadlines=%v", broken, err, w.deadlines)
		}
	}
}

func TestLogoutEndsExistingEventStream(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	req, _ := http.NewRequest("GET", server.URL+"/api/events", nil)
	response, err := b.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	initial := make([]byte, len("event: connected\ndata: {}\n\n"))
	if _, err = io.ReadFull(response.Body, initial); err != nil {
		t.Fatal(err)
	}
	b.call("POST", "/api/logout", map[string]any{}, 200, nil)
	// Publish to every subscribed account without relying on development identity encoding.
	s.mu.Lock()
	for group, channels := range s.subscribers {
		for ch := range channels {
			ch <- event{Group: group, Type: "secret"}
		}
	}
	s.mu.Unlock()
	done := make(chan []byte, 1)
	go func() { body, _ := io.ReadAll(response.Body); done <- body }()
	select {
	case body := <-done:
		if len(body) != 0 {
			t.Fatalf("event leaked after logout: %s", body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("logged out stream stayed open")
	}
}

func TestRecoveryAndRemovalRollbackWhenPersistenceFails(t *testing.T) {
	for _, operation := range []string{"recovery", "remove"} {
		t.Run(operation, func(t *testing.T) {
			s, server := testServer(t)
			b := browser(t, server.URL, "alice")
			var d struct {
				ID    string `json:"device_id"`
				Token string `json:"device_token"`
			}
			b.call("POST", "/api/devices", map[string]any{}, 201, &d)
			s.store.mu.Lock()
			device := s.store.data.Devices[d.ID]
			key := threadKey(d.ID, "thread")
			s.store.data.Threads[key] = &Thread{ID: "thread", DeviceID: d.ID, Group: device.Group, Status: "running"}
			// Make atomic-save's temporary file impossible to open, independently of platform permissions.
			if err := os.Mkdir(filepath.Join(s.store.root, "state.json.tmp"), 0700); err != nil {
				t.Fatal(err)
			}
			s.store.mu.Unlock()
			if operation == "recovery" {
				b.call("POST", "/api/devices/"+d.ID+"/recovery", map[string]any{}, 500, nil)
			} else {
				b.call("DELETE", "/api/devices/"+d.ID, nil, 500, nil)
			}
			s.store.mu.Lock()
			current := s.store.data.Devices[d.ID]
			status := s.store.data.Threads[key].Status
			s.store.mu.Unlock()
			if current == nil || current.TokenHash != hashToken(d.Token) || status != "running" {
				t.Fatalf("failed %s changed live state", operation)
			}
			_ = os.Remove(filepath.Join(s.store.root, "state.json.tmp"))
		})
	}
}

type gatedBody struct {
	reader  io.Reader
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *gatedBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered); <-b.release })
	return b.reader.Read(p)
}
func (b *gatedBody) Close() error { return nil }
func TestRotatedTokenCannotFinishDelayedRegistration(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	var d struct {
		ID    string `json:"device_id"`
		Token string `json:"device_token"`
	}
	b.call("POST", "/api/devices", map[string]any{}, 201, &d)
	identity, err := noise.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"security_profile": noise.Profile, "executor_public_key": identity.Public()})
	body := &gatedBody{reader: strings.NewReader(string(payload)), entered: make(chan struct{}), release: make(chan struct{})}
	req := httptest.NewRequest("POST", "/", body)
	req.SetPathValue("device", d.ID)
	req.Header.Set("Authorization", "Bearer "+d.Token)
	result := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.register(result, req); close(done) }()
	<-body.entered
	b.call("POST", "/api/devices/"+d.ID+"/recovery", map[string]any{}, 200, nil)
	close(body.release)
	<-done
	if result.Code != 401 {
		t.Fatalf("rotated token registered: %d", result.Code)
	}
}

func TestRemovedDeviceRejectsStaleAppSnapshot(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	var d struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]any{}, 201, &d)
	s.store.mu.Lock()
	snapshot := *s.store.data.Devices[d.ID]
	s.store.mu.Unlock()
	b.call("DELETE", "/api/devices/"+d.ID, nil, 200, nil)
	if _, err := s.getApp(context.Background(), snapshot); err == nil || !strings.Contains(err.Error(), "移除") {
		t.Fatal(err)
	}
}

func TestCurrentTurnSurvivesStaleCompletionAndAppStopCleansApprovals(t *testing.T) {
	s, _ := testServer(t)
	d := Device{ID: "device", Group: "alice"}
	a := &app{done: make(chan struct{})}
	rt := s.runtime(d.ID)
	rt.mu.Lock()
	rt.app = a
	rt.mu.Unlock()
	key := threadKey(d.ID, "thread")
	s.store.mu.Lock()
	s.store.data.Threads[key] = &Thread{ID: "thread", Group: d.Group, DeviceID: d.ID, Status: "idle"}
	s.store.mu.Unlock()
	emit := func(method, payload string) {
		s.appEvent(d, a, relay.Message{Method: method, Params: json.RawMessage(payload)})
	}
	emit("turn/started", `{"threadId":"thread","turn":{"id":"current"}}`)
	emit("turn/completed", `{"threadId":"thread","turn":{"id":"old","status":"completed"}}`)
	got, _ := s.thread(d.Group, d.ID, "thread")
	if got.Status != "running" || got.ActiveTurnID != "current" {
		t.Fatal(got)
	}
	s.mu.Lock()
	s.approvals["approval"] = approval{ID: "approval", DeviceID: d.ID, ThreadID: "thread", App: a}
	s.mu.Unlock()
	emit("agentteam/appStopped", `{}`)
	got, _ = s.thread(d.Group, d.ID, "thread")
	if got.Status != "unknown" {
		t.Fatal(got.Status)
	}
	s.mu.Lock()
	remaining := len(s.approvals)
	s.mu.Unlock()
	if remaining != 0 {
		t.Fatal("stopped app left approval")
	}
}

func TestClosedAppRejectsWritesAndApprovalBecomesUnknown(t *testing.T) {
	s, _ := testServer(t)
	a := &app{done: make(chan struct{}), peer: func() *relay.Peer { t.Error("closed app accessed transport"); return nil }}
	a.close()
	if a.write(context.Background(), relay.Message{}) == nil {
		t.Fatal("closed app accepted write")
	}
	s.store.mu.Lock()
	s.store.data.Threads["device/thread"] = &Thread{Status: "approval", ID: "thread", DeviceID: "device", Group: "alice"}
	s.store.mu.Unlock()
	s.mu.Lock()
	s.approvals["approval"] = approval{ID: "approval", DeviceID: "device", ThreadID: "thread", Group: "alice", App: a, Message: relay.Message{ID: json.RawMessage(`1`), Method: "item/commandExecution/requestApproval"}}
	s.mu.Unlock()
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"decision":"accept"}`))
	req.SetPathValue("approval", "approval")
	w := httptest.NewRecorder()
	s.replyApproval(w, req, browserSession{Group: "alice"})
	got, _ := s.thread("alice", "device", "thread")
	if w.Code != 502 || got.Status != "unknown" {
		t.Fatalf("code=%d status=%s", w.Code, got.Status)
	}
}

func TestStaleHandshakeDoesNotPoisonNewRegistration(t *testing.T) {
	s, _ := testServer(t)
	rt := s.runtime("device")
	rt.mu.Lock()
	rt.reg.ID = "new"
	rt.health.State = "registering"
	rt.mu.Unlock()
	s.executorFailure("device", "old", "handshake", "failure", errors.New("old handshake"))
	if got := s.deviceHealth("device"); got.State != "registering" || got.Code != "" {
		t.Fatal(got)
	}
}
