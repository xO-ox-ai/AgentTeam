package control

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Isolated real desktop: no user preferences, auth or existing process is changed.
func testInstalledDesktop(t *testing.T, upstream, home string) {
	exe := os.Getenv("AGENTTEAM_DESKTOP_EXE")
	if exe == "" {
		t.Log("real desktop launch not requested; set AGENTTEAM_DESKTOP_EXE")
		return
	}
	initialized := make(chan bool, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Log("desktop WebSocket request", r.URL.Path)
		client, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer client.CloseNow()
		server, _, err := websocket.Dial(r.Context(), upstream, nil)
		if err != nil {
			return
		}
		defer server.CloseNow()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() {
			defer cancel()
			for {
				kind, b, e := client.Read(ctx)
				if e != nil {
					return
				}
				if server.Write(ctx, kind, b) != nil {
					return
				}
			}
		}()
		for {
			kind, b, e := server.Read(ctx)
			if e != nil {
				return
			}
			var msg struct {
				Result struct {
					UserAgent string `json:"userAgent"`
				} `json:"result"`
			}
			_ = json.Unmarshal(b, &msg)
			if msg.Result.UserAgent != "" {
				select {
				case initialized <- true:
				default:
				}
			}
			if client.Write(ctx, kind, b) != nil {
				return
			}
		}
	}))
	defer proxy.Close()
	profile := filepath.Join(t.TempDir(), "desktop-profile")
	cmd := exec.Command(exe, "--disable-gpu", "--user-data-dir="+profile)
	cmd.Env = append(os.Environ(), "CODEX_HOME="+home, "CODEX_ELECTRON_USER_DATA_PATH="+profile, "CODEX_APP_SERVER_WS_URL="+strings.Replace(proxy.URL, "http://", "ws://", 1), "CODEX_APP_SERVER_FORCE_CLI=0", "ELECTRON_RUN_AS_NODE=")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
		_ = cmd.Wait()
	}()
	select {
	case <-initialized:
		t.Log("Installed official desktop connected using CODEX_APP_SERVER_WS_URL and initialized the same official runtime")
	case <-time.After(35 * time.Second):
		_ = filepath.WalkDir(profile, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".log") {
				b, _ := os.ReadFile(path)
				if len(b) > 12000 {
					b = b[len(b)-12000:]
				}
				t.Log(path, string(b))
			}
			return nil
		})
		t.Fatal("installed desktop did not initialize shared runtime")
	}
}
