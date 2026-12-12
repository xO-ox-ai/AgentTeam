package control

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Explicit read-only opt-in. It never resumes a thread, submits a model request,
// restarts a desktop, or copies conversation content into the test's logs.
func TestOfficialExistingHistoryRead(t *testing.T) {
	id, endpoint, exe := os.Getenv("AGENTTEAM_READ_EXISTING_THREAD"), os.Getenv("AGENTTEAM_SHARED_URL"), os.Getenv("AGENTTEAM_CODEX_EXE")
	if id == "" || endpoint == "" || exe == "" {
		t.Skip("set existing thread, shared URL and official binary for read-only history test")
	}
	s, server := testServer(t)
	b := browser(t, server.URL, "history-read-fixture")
	root := t.TempDir()
	var result struct {
		ID    string `json:"device_id"`
		Token string `json:"device_token"`
	}
	b.call("POST", "/api/devices", map[string]any{"codex_path": exe, "projects": []Project{{ID: "fixture", Name: "fixture", Path: root}}}, 201, &result)
	cmd := exec.Command(exe, "exec-server", "--remote", server.URL, "--environment-id", result.ID, "--registration-bearer-stdin")
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(os.Environ(), "CODEX_HOME="+root, "CODEX_APP_SERVER_WS_URL="+endpoint, "RUST_LOG=off")
	cmd.Stdin = strings.NewReader(result.Token + "\n")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
		} else {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()
	deadline := time.Now().Add(20 * time.Second)
	for s.runtime(result.ID).currentPeer() == nil && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if s.runtime(result.ID).currentPeer() == nil {
		t.Fatal("fixture executor not connected")
	}
	s.store.mu.Lock()
	d := *s.store.data.Devices[result.ID]
	s.store.mu.Unlock()
	defer func() {
		rt := s.runtime(result.ID)
		rt.mu.Lock()
		a := rt.app
		rt.mu.Unlock()
		if a != nil {
			a.stop()
		}
	}()
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		started := time.Now()
		n, err := s.readNative(ctx, d, id)
		cancel()
		if err != nil {
			t.Fatalf("existing history read %d: %v; health=%+v", i+1, err, s.deviceHealth(d.ID))
		}
		raw, _ := json.Marshal(n)
		t.Logf("Read-only existing history: attempt=%d turns=%d displayed_messages=%d decoded_bytes=%d duration=%s", i+1, len(n.Turns), len(nativeMessages(n)), len(raw), time.Since(started).Round(time.Millisecond))
		if i == 0 {
			s.importNative(d, n, false)
			s.importNative(d, n, true)
		} else if !n.Delta || len(n.Turns) != 0 {
			t.Fatalf("expected unchanged PC history delta, got turns=%d delta=%v", len(n.Turns), n.Delta)
		}

	}
}
