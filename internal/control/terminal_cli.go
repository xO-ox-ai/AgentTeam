package control

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

type cliExitError struct{ message string }

func (e cliExitError) Error() string { return e.message }

var terminalCLIs = map[string]string{"claude": "Claude Code", "gemini": "Gemini CLI", "muse": "Muse Code", "qwen": "Qwen3", "deepseek": "DeepSeek-R1", "glm": "GLM-4"}

var ollamaModels = map[string]string{"qwen": "qwen3:8b", "deepseek": "deepseek-r1:8b", "glm": "glm4:9b"}

type terminalCLIReply struct {
	Device  string    `json:"device"`
	ID      string    `json:"id"`
	Prompt  string    `json:"prompt"`
	Text    string    `json:"text,omitempty"`
	State   string    `json:"state"`
	Created time.Time `json:"created"`
}

func (s *Server) terminalCLI(w http.ResponseWriter, r *http.Request, session browserSession) {
	d, ok := s.device(session.Group, r.PathValue("device"))
	if !ok || terminalCLIs[d.AssistantCLI] == "" {
		fail(w, 404, "Terminal unavailable / 终端不可用")
		return
	}
	if r.Method == "GET" {
		s.store.mu.Lock()
		var rows []terminalCLIReply
		for _, row := range s.store.data.CLIReplies {
			if row.Device == d.ID {
				rows = append(rows, row)
			}
		}
		s.store.mu.Unlock()
		sort.Slice(rows, func(i, j int) bool { return rows[i].Created.After(rows[j].Created) })
		if len(rows) > 20 {
			rows = rows[:20]
		}
		writeJSON(w, 200, rows)
		return
	}
	var body struct {
		ID     string `json:"id"`
		Prompt string `json:"prompt"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Prompt = strings.TrimSpace(body.Prompt)
	if !collaborationIDPattern.MatchString(body.ID) || len(body.ID) < 8 || body.Prompt == "" || strings.ContainsRune(body.Prompt, 0) || len(body.Prompt) > 8000 {
		fail(w, 400, "Invalid request / 消息无效")
		return
	}
	key := d.ID + "/" + body.ID
	s.store.mu.Lock()
	if old, exists := s.store.data.CLIReplies[key]; exists {
		s.store.mu.Unlock()
		if old.Prompt != body.Prompt {
			fail(w, 409, "Request ID conflict / 请求编号冲突")
			return
		}
		writeJSON(w, 200, old)
		return
	}
	if device := s.store.data.Devices[d.ID]; device == nil || device.Group != session.Group || device.Revoked || device.AssistantCLI != d.AssistantCLI {
		s.store.mu.Unlock()
		fail(w, 404, "Device unavailable / 设备不可用")
		return
	}
	peer := s.runtime(d.ID).currentPeer()
	if peer == nil || len(d.Projects) == 0 {
		s.store.mu.Unlock()
		fail(w, 409, "Reconnect the device and select a local project / 请连接终端并配置本机项目")
		return
	}
	for _, row := range s.store.data.CLIReplies {
		if row.Device == d.ID && row.State == "running" {
			s.store.mu.Unlock()
			fail(w, 409, "A request is running / 当前请求仍在执行")
			return
		}
	}
	row := terminalCLIReply{Device: d.ID, ID: body.ID, Prompt: body.Prompt, State: "running", Created: time.Now().UTC()}
	if s.store.data.CLIReplies == nil {
		s.store.data.CLIReplies = map[string]terminalCLIReply{}
	}
	s.store.data.CLIReplies[key] = row
	if err := s.store.saveLocked(); err != nil {
		delete(s.store.data.CLIReplies, key)
		s.store.mu.Unlock()
		fail(w, 500, "Could not save request / 请求保存失败")
		return
	}
	s.store.mu.Unlock()
	go func(row terminalCLIReply) {
		ctx, cancel := context.WithTimeout(s.lifetime, 3*time.Minute)
		defer cancel()
		reply, err := runTerminalCLI(ctx, peer.Call, d, row.Prompt)
		row.State, row.Text = "completed", reply
		if err != nil {
			row.State = "unknown"
			var exit cliExitError
			if errors.As(err, &exit) {
				row.State = "failed"
			}
			row.Text = err.Error()
		}
		s.store.mu.Lock()
		defer s.store.mu.Unlock()
		s.store.data.CLIReplies[key] = row
		if err := s.store.saveLocked(); err != nil {
			s.store.dirty = true
		}
	}(row)
	writeJSON(w, 202, row)
}

// The wrappers and executable names come only from the server. User text travels
// as data, including on Windows where the installed CLI may be a .cmd launcher.
func runTerminalCLI(ctx context.Context, call codexMediaCall, d Device, prompt string) (string, error) {
	name := d.AssistantCLI
	if terminalCLIs[name] == "" || len(d.Projects) == 0 {
		return "", errors.New("Invalid CLI or project / CLI 或项目无效")
	}
	executable := name
	model := ollamaModels[name]
	if model != "" {
		executable = "ollama"
	}
	cwd := d.Projects[0].Path
	windows := strings.HasPrefix(cwd, `\\`) || len(cwd) > 2 && cwd[1] == ':'
	const marker = "__TERMINAL_CLI_EXIT__"
	unix := `command -v "$TERMINAL_CLI" >/dev/null 2>&1 || { printf '\n__TERMINAL_CLI_EXIT__127\n'; exit; }
case "$TERMINAL_CLI" in
 ollama) ollama show "$TERMINAL_MODEL" >/dev/null 2>&1 || { printf '\n__TERMINAL_CLI_EXIT__126\n'; exit; }; printf '%s' "$TERMINAL_INPUT" | ollama run "$TERMINAL_MODEL" ;;
 claude) printf '%s' "$TERMINAL_INPUT" | claude -p --output-format text --permission-mode plan ;;
 gemini) printf '%s' "$TERMINAL_INPUT" | gemini -p 'Answer the prompt on stdin.' --output-format text --approval-mode plan ;;
 muse) f=$(mktemp) || exit 1; trap 'rm -f "$f"' EXIT; printf '%s' "$TERMINAL_INPUT" > "$f" && muse exec --prompt-file "$f" ;;
esac
printf '\n__TERMINAL_CLI_EXIT__%s\n' "$?"
`
	win := `$ErrorActionPreference='Stop'
[Console]::OutputEncoding=$OutputEncoding=New-Object Text.UTF8Encoding($false)
$tool=Get-Command $env:TERMINAL_CLI -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
$code=127
if($tool){try {
 switch($env:TERMINAL_CLI){
 'ollama' {
    & $tool.Source show $env:TERMINAL_MODEL *> $null
    if ($LASTEXITCODE -ne 0) { [Console]::Out.WriteLine('__TERMINAL_CLI_EXIT__126'); exit }
    $env:TERMINAL_INPUT | & $tool.Source run $env:TERMINAL_MODEL
 }
 'claude' {$env:TERMINAL_INPUT | & $tool.Source -p --output-format text --permission-mode plan}
 'gemini' {$env:TERMINAL_INPUT | & $tool.Source -p 'Answer the prompt on stdin.' --output-format text --approval-mode plan}
 'muse' {$f=[IO.Path]::GetTempFileName();try{[IO.File]::WriteAllText($f,$env:TERMINAL_INPUT); & $tool.Source exec --prompt-file $f}finally{[IO.File]::Delete($f)}}
 }
 $code=$LASTEXITCODE
}catch{$code=1}}
[Console]::Out.WriteLine(("\n__TERMINAL_CLI_EXIT__"+$code).Replace('\n',[Environment]::NewLine))
`
	args := []string{"/bin/sh", "-c", unix}
	if windows {
		args = backgroundPowerShell(win)
	}
	id := "vendor-" + uuid()
	params := map[string]any{"processId": id, "argv": args, "cwd": fileURI(cwd), "tty": false, "pipeStdin": false, "env": map[string]string{"TERMINAL_CLI": executable, "TERMINAL_MODEL": model, "TERMINAL_INPUT": prompt}, "envPolicy": map[string]any{"inherit": "all", "ignoreDefaultExcludes": false, "exclude": []string{"CODEX_ACCESS_TOKEN", "CODEX_API_KEY"}, "includeOnly": []string{}, "set": map[string]string{}}}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = call(stop, "process/terminate", map[string]string{"processId": id}, nil)
	}()
	if err := call(ctx, "process/start", params, nil); err != nil {
		return "", errors.New("Could not confirm CLI startup. Check the local terminal / 无法确认进程启动，请在终端核对")
	}
	var buf strings.Builder
	var after uint64
	for {
		var result struct {
			Chunks         []processChunk `json:"chunks"`
			Closed, Exited bool
			Failure        *string
		}
		if err := call(ctx, "process/read", map[string]any{"processId": id, "afterSeq": after, "maxBytes": 262144, "waitMs": 1000}, &result); err != nil {
			return "", errors.New("Timed out or disconnected. Check the terminal before sending again / 超时或连接中断，请先检查终端执行状态")
		}
		for _, c := range result.Chunks {
			if c.Seq != after+1 {
				return "", errors.New("Incomplete CLI output / CLI 输出不完整")
			}
			after = c.Seq
			if c.Stream == "stdout" {
				if buf.Len()+len(c.Chunk) > 256*1024 {
					return "", errors.New("CLI output exceeds 256 KiB / CLI 输出超限")
				}
				buf.Write(c.Chunk)
			}
		}
		if result.Failure != nil {
			return "", errors.New("CLI transport interrupted. Check the terminal before sending again / CLI 通信中断，请先核对本机执行结果")
		}
		if (result.Exited || result.Closed) && len(result.Chunks) == 0 {
			break
		}
	}
	output := strings.TrimSpace(buf.String())
	p := strings.LastIndex(output, marker)
	if p < 0 {
		return "", errors.New("CLI exited without a result / CLI 未返回完整结果")
	}
	code := strings.TrimSpace(output[p+len(marker):])
	switch code {
	case "0":
		answer := strings.TrimSpace(output[:p])
		if answer == "" {
			return "", errors.New("The CLI returned no text. Check local output / CLI 未返回文字，请核对本机执行结果")
		}
		return answer, nil
	case "126":
		if model != "" {
			return "", cliExitError{fmt.Sprintf("Start Ollama and run ollama pull %s / 请启动 Ollama 并运行 ollama pull %s", model, model)}
		}
		return "", cliExitError{fmt.Sprintf("Cannot execute %s / 无法运行 %s", executable, executable)}
	case "127":
		return "", cliExitError{fmt.Sprintf("Install %s and check PATH / 请安装 %s 并检查 PATH", executable, executable)}
	default:
		return "", cliExitError{fmt.Sprintf("%s failed. Check local login, quota, network and CLI version / 请检查本机登录、额度、网络和 CLI 版本", name)}
	}
}
