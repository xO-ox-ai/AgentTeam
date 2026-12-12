package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryIsolationDeletionAndLiveTurnProtection(t *testing.T) {
	s, server := testServer(t)
	alice := browser(t, server.URL, "alice")
	bob := browser(t, server.URL, "bob")
	var result struct {
		ID string `json:"device_id"`
	}
	alice.call("POST", "/api/devices", map[string]any{"codex_path": "codex"}, 201, &result)
	s.store.mu.Lock()
	device := *s.store.data.Devices[result.ID]
	s.store.mu.Unlock()
	n := nativeThread{ID: "native-history", Name: "PC history", CWD: "C:/Projects/Original", UpdatedAt: time.Now().Unix()}
	if !s.importNative(device, n, false) {
		t.Fatal("native history not imported")
	}
	path := "/api/threads/" + device.ID + "/" + n.ID
	bob.call("GET", path, nil, 404, nil)
	bob.call("DELETE", path, nil, 404, nil)
	alice.call("POST", path+"/messages", map[string]any{"input": "test", "request_id": "do-not-submit-history"}, 503, nil)
	alice.call("DELETE", path, nil, 200, nil)
	if s.importNative(device, n, false) {
		t.Fatal("deleted history re-imported")
	}
	restored, err := OpenStore(s.store.root)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.data.HiddenThreads[device.Group+"/"+threadKey(device.ID, n.ID)] {
		t.Fatal("deletion not persisted")
	}
	n.ID = "live-owned"
	s.importNative(device, n, false)
	s.store.mu.Lock()
	live := s.store.data.Threads[threadKey(device.ID, n.ID)]
	live.External = false
	live.Status = "running"
	live.ActiveTurnID = "active-turn"
	s.store.mu.Unlock()
	if s.importNative(device, n, true) {
		t.Fatal("disk snapshot replaced owned live turn")
	}
	alice.call("DELETE", "/api/threads/"+device.ID+"/"+n.ID, nil, 409, nil)
}
func TestHistoryDeletionRollsBackOnSaveFailure(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	var result struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]any{}, 201, &result)
	s.store.mu.Lock()
	d := *s.store.data.Devices[result.ID]
	s.store.mu.Unlock()
	s.importNative(d, nativeThread{ID: "rollback", UpdatedAt: time.Now().Unix()}, false)
	failure := filepath.Join(s.store.root, "state.json.tmp")
	if err := os.Mkdir(failure, 0700); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(failure)
	path := "/api/threads/" + d.ID + "/rollback"
	b.call("DELETE", path, nil, 500, nil)
	b.call("GET", path, nil, 200, nil)
}
func TestNativeHistoryMessagesRetainOriginalTimes(t *testing.T) {
	var n nativeThread
	if err := json.Unmarshal([]byte(`{"turns":[{"id":"turn","status":"completed","startedAt":1700000000,"completedAt":1700000002,"items":[{"id":"user","type":"userMessage","content":[{"type":"text","text":"original question"}]},{"id":"agent","type":"agentMessage","text":"original answer","startedAtMs":1700000001500,"completedAtMs":1700000002000}]}]}`), &n); err != nil {
		t.Fatal(err)
	}
	messages := nativeMessages(n)
	if len(messages) != 2 || messages[0].Text != "original question" || messages[1].Role != "assistant" || messages[1].CreatedAt.UnixMilli() != 1700000001500 {
		t.Fatal(messages)
	}
}
func TestHistoryReadIsNotRuntimeAttachment(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	var result struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]any{}, 201, &result)
	s.store.mu.Lock()
	d := *s.store.data.Devices[result.ID]
	s.store.mu.Unlock()
	s.importNative(d, nativeThread{ID: "history-only", UpdatedAt: time.Now().Unix()}, false)
	b.call("GET", "/api/threads/"+d.ID+"/history-only", nil, 200, nil)
	if s.runtime(d.ID).app != nil {
		t.Fatal("offline history opened a runtime")
	}
	_, _, err := s.syncDeviceHistory(context.Background(), d, 7)
	if err == nil {
		t.Fatal("offline device appeared synchronized")
	}
}

func TestOfflineHistoryFailureIsExplicitAndRetainsCache(t *testing.T) {
	s, server := testServer(t)
	b := browser(t, server.URL, "alice")
	var result struct {
		ID string `json:"device_id"`
	}
	b.call("POST", "/api/devices", map[string]any{}, 201, &result)
	var d Device
	s.store.mu.Lock()
	d = *s.store.data.Devices[result.ID]
	s.store.mu.Unlock()
	s.importNative(d, nativeThread{ID: "cached-body", UpdatedAt: time.Now().Unix()}, false)
	s.store.mu.Lock()
	live := s.store.data.Threads[threadKey(d.ID, "cached-body")]
	live.Messages = []ChatMessage{{ID: "existing", Role: "assistant", Text: "cached body"}}
	s.store.mu.Unlock()
	var got Thread
	b.call("GET", "/api/threads/"+d.ID+"/cached-body", nil, 200, &got)
	if got.HistoryError == nil || got.HistoryError.Code != "EXEC_DISCONNECTED" {
		t.Fatal("offline body read reported success")
	}
	if len(got.Messages) != 1 || got.Messages[0].Text != "cached body" {
		t.Fatal("cached body was discarded")
	}
	if !got.External || !got.LastSyncedAt.IsZero() {
		t.Fatal("failed history was marked loaded or resumed")
	}
}

func TestManagedNativeSnapshotReconciliationAndConcurrentEventFence(t *testing.T) {
	s, _ := testServer(t)
	d := Device{ID: "pc", Group: "alice", TokenHash: "credential"}
	original := Thread{ID: "chat", DeviceID: d.ID, Group: d.Group, Status: "idle", UpdatedAt: time.Now().UTC(), Messages: []ChatMessage{{ID: "old", Role: "assistant", Text: "old"}}}
	s.store.mu.Lock()
	s.store.data.Devices[d.ID] = &d
	s.store.data.Threads[threadKey(d.ID, original.ID)] = &original
	s.store.mu.Unlock()
	var snapshot nativeThread
	if err := json.Unmarshal([]byte(`{"id":"chat","name":"PC updated","status":{"type":"idle"},"turns":[{"id":"pc-turn","status":"completed","items":[{"id":"new","type":"agentMessage","text":"desktop update"}]}]}`), &snapshot); err != nil {
		t.Fatal(err)
	}
	before, _ := s.thread(d.Group, d.ID, original.ID)
	if !s.importNativeSnapshot(d, snapshot, true, &before) {
		t.Fatal("managed snapshot rejected")
	}
	got, _ := s.thread(d.Group, d.ID, original.ID)
	if got.External || len(got.Messages) != 1 || got.Messages[0].Text != "desktop update" || got.LastSyncedAt.IsZero() {
		t.Fatal("managed thread not refreshed")
	}
	// A read that began before a new send/event cannot overwrite it.
	before = got
	s.store.mu.Lock()
	original.Status = "running"
	original.ActiveTurnID = "newer-turn"
	original.UpdatedAt = time.Now().UTC()
	original.Messages[0].Text = "newer stream"
	s.store.mu.Unlock()
	if !s.importNativeSnapshot(d, snapshot, true, &before) {
		t.Fatal("superseded read should be harmless")
	}
	got, _ = s.thread(d.Group, d.ID, original.ID)
	if got.Status != "running" || got.ActiveTurnID != "newer-turn" || got.Messages[0].Text != "newer stream" {
		t.Fatal("late snapshot overwrote active event")
	}
	for _, status := range []string{"running", "submitting", "unknown", "approval"} {
		s.store.mu.Lock()
		original.Status = status
		s.store.mu.Unlock()
		before, _ = s.thread(d.Group, d.ID, original.ID)
		s.importNativeSnapshot(d, snapshot, true, &before)
		got, _ = s.thread(d.Group, d.ID, original.ID)
		if got.Status != status || got.Messages[0].Text != "newer stream" {
			t.Fatalf("uncertain/live state overwritten: %s", status)
		}
	}
	// Old credentials and deleted devices cannot reintroduce body caches.
	stale := d
	stale.TokenHash = "revoked"
	if s.importNativeSnapshot(stale, snapshot, true, &got) {
		t.Fatal("revoked credential imported")
	}
	s.store.mu.Lock()
	delete(s.store.data.Devices, d.ID)
	s.store.mu.Unlock()
	if s.importNativeSnapshot(d, snapshot, true, &got) {
		t.Fatal("deleted device imported")
	}
}
