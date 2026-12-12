// A disposable executor used only to test background process ownership and token redaction.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func main() {
	if strings.EqualFold(filepath.Base(os.Args[0]), "ChatGPT.exe") || strings.EqualFold(filepath.Base(os.Args[0]), "DesktopFixture.exe") {
		endpoint := os.Getenv("CODEX_APP_SERVER_WS_URL")
		connected := false
		if endpoint != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ws, _, err := websocket.Dial(ctx, endpoint, nil)
			if err == nil {
				_ = ws.Write(ctx, websocket.MessageText, []byte(`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"fixture","version":"1"}}}`))
				_, response, err := ws.Read(ctx)
				connected = err == nil && strings.Contains(string(response), "userAgent")
				_ = ws.CloseNow()
			}
		}
		if file := os.Getenv("AGENTTEAM_FIXTURE_DESKTOP_LOG"); file != "" {
			data, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "endpoint": endpoint, "initialized": connected})
			_ = os.WriteFile(file, data, 0600)
		}
		for {
			time.Sleep(time.Second)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		version := os.Getenv("AGENTTEAM_FIXTURE_VERSION")
		if version == "" {
			version = "0.0.0-fixture"
		}
		fmt.Println("codex-cli " + version)
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "app-server" && os.Args[2] == "--help" {
		fmt.Println("--listen")
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "exec-server" && os.Args[2] == "--help" {
		if version := os.Getenv("AGENTTEAM_FIXTURE_VERSION"); version != "" && version != "0.200.0" {
			fmt.Println("--remote --environment-id")
		} else {
			fmt.Println("--remote --environment-id --registration-bearer-stdin")
		}
		return
	}
	if len(os.Args) > 3 && os.Args[1] == "app-server" && os.Args[2] == "--listen" {
		endpoint, _ := url.Parse(os.Args[3])
		err := http.ListenAndServe(endpoint.Host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			for {
				_, raw, err := ws.Read(r.Context())
				if err != nil {
					return
				}
				var msg struct {
					ID json.RawMessage `json:"id"`
				}
				_ = json.Unmarshal(raw, &msg)
				response, _ := json.Marshal(map[string]any{"id": msg.ID, "result": map[string]any{"userAgent": "codex-cli-fixture"}})
				if ws.Write(r.Context(), websocket.MessageText, response) != nil {
					return
				}
			}
		}))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if os.Getenv("AGENTTEAM_FIXTURE_DESKTOP_LOG") != "" && os.Getenv("CODEX_APP_SERVER_WS_URL") != "" {
		fmt.Fprintln(os.Stderr, "executor inherited a stale shared endpoint")
		os.Exit(2)
	}
	if os.Getenv("AGENTTEAM_FIXTURE_VERSION") == "0.159.2" {
		joined := strings.Join(os.Args, " ")
		if strings.Contains(joined, "--registration-bearer-stdin") || !strings.Contains(joined, "http://127.0.0.1:") || os.Getenv("CODEX_API_KEY") == "" || os.Getenv("CODEX_ACCESS_TOKEN") != "" {
			fmt.Fprintln(os.Stderr, "invalid legacy child setup")
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "secret echo: "+os.Getenv("CODEX_API_KEY"))
		for {
			time.Sleep(time.Second)
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	fmt.Fprintln(os.Stderr, "secret echo: "+scanner.Text())
	for {
		time.Sleep(time.Second)
	}
}
