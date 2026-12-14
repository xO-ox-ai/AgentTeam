package control

import (
	"agentteam/web"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestServedWebModuleGraph(t *testing.T) {
	service, err := New(Config{DataDir: t.TempDir(), PublicURL: "http://127.0.0.1", Web: web.Handler()})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := httptest.NewServer(service)
	defer server.Close()
	todo := []string{"/app.js"}
	imports := regexp.MustCompile(`(?:from\s+|import\(\s*)["']\./([a-z0-9-]+\.js)["']`)
	seen := map[string]bool{}
	for len(todo) > 0 {
		path := todo[0]
		todo = todo[1:]
		if seen[path] {
			continue
		}
		seen[path] = true
		res, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "javascript") {
			t.Fatalf("missing web module %s (%d, %v)", path, res.StatusCode, err)
		}
		for _, match := range imports.FindAllSubmatch(body, -1) {
			todo = append(todo, "/"+string(match[1]))
		}
	}
	for _, path := range []string{"/browser.js", "/collaboration-catalog.js", "/collaboration-workflow.js", "/launcher.js"} {
		if !seen[path] {
			t.Fatalf("missing import for %s", path)
		}
	}
	for _, language := range []string{"zh-CN", "en"} {
		resp, err := http.Get(server.URL + "/" + language + "/windows-bind.json")
		if err != nil {
			t.Fatal(err)
		}
		var scripts map[string]string
		err = json.NewDecoder(resp.Body).Decode(&scripts)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"launcher", "worker", "setup", "desktop", "bootstrap"} {
			if scripts[key] == "" || strings.Contains(scripts[key], "@@binding.") || strings.Contains(scripts[key], "# Include pairing request") {
				t.Fatalf("incomplete %s bundle script %s", language, key)
			}
		}
	}
}

func TestCLIResultRequiresIntactTransportAndText(t *testing.T) {
	tests := []struct {
		name, text, code string
		broken, known    bool
	}{
		{"ok", "结果", "0", false, false},
		{"partial", "partial", "0", true, false},
		{"empty", "", "0", false, false},
		{"modelMissing", "", "126", false, true},
		{"missing", "", "127", false, true},
		{"knownFailure", "", "1", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			device := Device{AssistantCLI: "qwen", Projects: []Project{{Path: `C:\项目\Space and text`}}}
			const prompt = "中文 + text $() & | \"quoted\""
			call := func(ctx context.Context, method string, params, out any) error {
				switch method {
				case "process/start":
					p := params.(map[string]any)
					argv := p["argv"].([]string)
					if !slices.Contains(argv, "Hidden") || !slices.Contains(argv, "-EncodedCommand") || strings.Contains(strings.Join(argv, " "), prompt) || p["env"].(map[string]string)["TERMINAL_INPUT"] != prompt {
						t.Fatal("CLI did not separate the prompt from hidden PowerShell arguments")
					}
				case "process/read":
					calls++
					response := map[string]any{"exited": true}
					if calls == 1 {
						b := []byte(tc.text + "\n__TERMINAL_CLI_EXIT__" + tc.code + "\n")
						response["chunks"] = []map[string]any{{"seq": 1, "stream": "stdout", "chunk": base64.StdEncoding.EncodeToString(b)}}
						if tc.broken {
							response["failure"] = "private executor detail"
						}
					}
					raw, _ := json.Marshal(response)
					return json.Unmarshal(raw, out)
				case "process/terminate":
				default:
					t.Fatalf("unexpected call %s", method)
				}
				return nil
			}
			got, err := runTerminalCLI(context.Background(), call, device, prompt)
			if tc.name == "ok" {
				if err != nil || got != tc.text {
					t.Fatalf("%v %q", err, got)
				}
				return
			}
			var known cliExitError
			if err == nil || errors.As(err, &known) != tc.known || strings.Contains(err.Error(), "private executor detail") {
				t.Fatalf("error classification %v", err)
			}
		})
	}
}

func TestTerminalCLIAccountIsolationAndUncertainReplay(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	user, other := browser(t, server.URL, "cli-owner"), browser(t, server.URL, "cli-unrelated")
	var device struct {
		ID string `json:"device_id"`
	}
	user.call("POST", "/api/devices", map[string]string{"name": "PC", "assistant_cli": "qwen"}, 201, &device)
	endpoint := "/api/devices/" + device.ID + "/cli"
	const id = "terminal-uncertain-request"
	row := terminalCLIReply{Device: device.ID, ID: id, Prompt: "核对请求", State: "unknown"}
	s.store.mu.Lock()
	s.store.data.CLIReplies = map[string]terminalCLIReply{device.ID + "/" + id: row}
	s.store.mu.Unlock()
	request := map[string]string{"id": id, "prompt": row.Prompt}
	other.call("GET", endpoint, nil, 404, nil)
	other.call("POST", endpoint, request, 404, nil)
	var replay terminalCLIReply
	user.call("POST", endpoint, request, 200, &replay)
	if replay.ID != id || replay.State != "unknown" {
		t.Fatal("uncertain result was not replayed")
	}
	request["prompt"] = "different"
	user.call("POST", endpoint, request, 409, nil)
	for _, bad := range []string{"test\x00value", strings.Repeat("字", 2667)} {
		user.call("POST", endpoint, map[string]string{"id": "another-test", "prompt": bad}, 400, nil)
	}
}
