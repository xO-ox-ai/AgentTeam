package web

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func windowsPowerShell() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

func writeWorkerFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, append([]byte{0xef, 0xbb, 0xbf}, data...), 0600); err != nil {
		t.Fatal(err)
	}
}

// Exercise real Windows shortcuts, but only inside a disposable directory.
func TestWorkerShortcutsUpdateInPlace(t *testing.T) {
	root := t.TempDir()
	source, _ := filepath.Abs("Reconnect-Worker.ps1")
	script := `param($source,$directory)
$ErrorActionPreference='Stop'
$tokens=$null;$errors=$null
$ast=[Management.Automation.Language.Parser]::ParseInput((Get-Content -LiteralPath $source -Raw -Encoding UTF8),[ref]$tokens,[ref]$errors)
if($errors.Count){throw $errors[0]}
$names=@('Quote-Argument','Get-ResumeArguments','Get-ShortcutFolders','Test-ShortcutPath','Set-SharedShortcuts','Restore-SharedShortcuts')
foreach($f in $ast.FindAll({param($n) $n -is [Management.Automation.Language.FunctionDefinitionAst]},$false)){
 if($f.Name -in $names){. ([scriptblock]::Create($f.Extent.Text))}
}
$desktop=Join-Path $directory 'desktop';New-Item -ItemType Directory $desktop | Out-Null
function Get-ShortcutFolders {param([switch]$Primary) $desktop}
$workerFile=Join-Path $directory 'worker.ps1';$runName='AgentTeam-test'
$payload=@{codex=(Join-Path $directory 'app\resources\codex.exe')}
New-Item -ItemType Directory -Path (Join-Path $directory 'app') | Out-Null
New-Item -ItemType File -Path (Join-Path $directory 'app\ChatGPT.exe') | Out-Null
$shell=New-Object -ComObject WScript.Shell
$file=Join-Path $desktop 'Codex.lnk'
$link=$shell.CreateShortcut($file);$link.TargetPath=Join-Path $directory 'app\ChatGPT.exe';$link.Save()
$original=[Convert]::ToBase64String([IO.File]::ReadAllBytes($file))
$powershell=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
$arguments='-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -File '+(Quote-Argument $workerFile)+' -Resume -OpenDesktop'
$orphan=Join-Path $desktop ('.agentteam-'+[Guid]::NewGuid().ToString('N')+'.lnk')
$link=$shell.CreateShortcut($orphan);$link.TargetPath=$powershell;$link.Arguments=$arguments;$link.Description='Codex with AgentTeam automatic connection';$link.Save()
# Unrelated files must survive cleanup.
$other=Join-Path $desktop '.agentteam-unrelated.lnk'
$link=$shell.CreateShortcut($other);$link.TargetPath=$powershell;$link.Save()
Set-SharedShortcuts
Set-SharedShortcuts
if(Test-Path -LiteralPath $orphan){throw 'Old temporary shortcut survived'}
if(@(Get-ChildItem $desktop -Filter '*.lnk').Count -ne 2){throw 'Duplicate shortcut created'}
$link=$shell.CreateShortcut($file)
if($link.TargetPath -ne (Join-Path $env:SystemRoot 'System32\wscript.exe') -or $link.Arguments -ne (Get-ResumeArguments)){throw 'Existing entry not updated'}
# Execute the real shortcut against a worker that only reports its launch arguments.
Copy-Item -LiteralPath (Join-Path (Split-Path $source) 'Start-Hidden.js') -Destination (Join-Path $directory 'launch.js')
$fixture='
param([switch]$Resume,[switch]$OpenDesktop)
if($Resume -and $OpenDesktop -and [Environment]::CommandLine.Contains($PSCommandPath)){
 [IO.File]::WriteAllText((Join-Path $PSScriptRoot ''ready''),''ok'')
}
'
[IO.File]::WriteAllText($workerFile,$fixture)
$null=$shell.Run((Quote-Argument $file),0,$true)
$deadline=[DateTime]::UtcNow.AddSeconds(10)
while(-not (Test-Path (Join-Path $directory 'ready'))){
 if([DateTime]::UtcNow -ge $deadline){throw 'Shortcut failed to resume worker with its absolute path'}
 Start-Sleep -Milliseconds 100
}
Restore-SharedShortcuts
if([Convert]::ToBase64String([IO.File]::ReadAllBytes($file)) -ne $original){throw 'Original shortcut not restored'}
if(-not (Test-Path -LiteralPath $other)){throw 'Unrelated shortcut removed'}
`
	file := filepath.Join(root, "test.ps1")
	writeWorkerFixture(t, file, []byte(script))
	if out, err := exec.Command(windowsPowerShell(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file, source, root).CombinedOutput(); err != nil {
		t.Fatalf("shortcut regression: %v\n%s", err, out)
	}
}

// Run the complete supervisor against a local fixture, then close its desktop.
// No real Codex installation, credentials, startup entry or user shortcut is used.
func TestWorkerExitsWithDesktop(t *testing.T)      { exerciseWorker(t, true) }
func TestWorkerRunsWithNativeCLIOnly(t *testing.T) { exerciseWorker(t, false) }

func exerciseWorker(t *testing.T, withDesktop bool) {
	root := t.TempDir()
	resources := filepath.Join(root, "app", "resources")
	if err := os.MkdirAll(resources, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(resources, "codex.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/fakecodex.go").CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v %s", err, out)
	}
	binary, _ := os.ReadFile(exe)
	if withDesktop {
		if err := os.WriteFile(filepath.Join(root, "app", "ChatGPT.exe"), binary, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Reconnect-Worker.ps1", "Start-SharedDesktop.ps1"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// Keep the disable path entirely inside the disposable home.
		if name == "Reconnect-Worker.ps1" {
			data = bytes.Replace(data, []byte("if($Disable){"), []byte("if($Disable){\n $runKey=Join-Path $directory 'unused.run'\n $shortcutFile=Join-Path $directory 'unused.lnk'"), 1)
		}
		dest := "worker.ps1"
		if name == "Start-SharedDesktop.ps1" {
			dest = "shared-desktop.ps1"
		}
		writeWorkerFixture(t, filepath.Join(root, dest), bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	}
	owner := filepath.Join(root, "AgentTeam")
	if err := os.MkdirAll(owner, 0700); err != nil {
		t.Fatal(err)
	}
	writeWorkerFixture(t, filepath.Join(owner, "active-connection.json"), []byte(`{"directory":`+strconv.Quote(root)+`,"device":"fixture","server":"https://unused.invalid"}`))
	payload, _ := json.Marshal(map[string]any{"codex": exe, "directory": root, "device": "fixture", "server": "https://unused.invalid", "token": "test-secret", "auto_reconnect": false})
	cmd := exec.Command(windowsPowerShell(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(root, "worker.ps1"))
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+root, "AGENTTEAM_FIXTURE_VERSION=0.200.0")
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(append(payload, '\n'))
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var state struct {
		Phase       string `json:"phase"`
		ExecutorPID int    `json:"executor_pid"`
	}
	var shared struct {
		CLIOnly    bool `json:"cli_only"`
		DesktopPID int  `json:"desktop_pid"`
		RuntimePID int  `json:"app_server_pid"`
	}
	fixtureProcess := func(script string) error {
		check := exec.Command(windowsPowerShell(), "-NoProfile", "-NonInteractive", "-Command",
			`$owned=@(Get-Process -Name codex,ChatGPT -ErrorAction SilentlyContinue | Where-Object { $_.Path -in @($env:FIXTURE_CLI,$env:FIXTURE_DESKTOP) }); `+script)
		check.Env = append(os.Environ(), "FIXTURE_CLI="+exe, "FIXTURE_DESKTOP="+filepath.Join(root, "app", "ChatGPT.exe"))
		return check.Run()
	}
	t.Cleanup(func() {
		_ = fixtureProcess(`foreach($live in $owned){$live.Kill();$null=$live.WaitForExit(5000)}`)
	})
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(filepath.Join(root, "process.json"))
		_ = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &state)
		data, _ = os.ReadFile(filepath.Join(owner, "app-server.json"))
		_ = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &shared)
		if state.Phase == "running" {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("worker exited before ready: %v %s", err, output.String())
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if state.Phase != "running" || (shared.DesktopPID != 0) != withDesktop || shared.CLIOnly == withDesktop || shared.RuntimePID == 0 || state.ExecutorPID == 0 {
		t.Fatalf("fixture did not reach running state: %+v; %s", state, output.String())
	}
	if !withDesktop {
		// A CLI installation has no desktop to reopen after app-server disappears.
		// Restart only its runtime, then verify explicit disable leaves no children.
		oldRuntime, oldExecutor := shared.RuntimePID, state.ExecutorPID
		if err := fixtureProcess(`$target=$owned | Where-Object Id -eq ` + strconv.Itoa(oldRuntime) + `; if(-not $target){exit 1};$target.Kill()`); err != nil {
			t.Fatal(err)
		}
		deadline = time.Now().Add(45 * time.Second)
		for time.Now().Before(deadline) {
			data, _ := os.ReadFile(filepath.Join(root, "process.json"))
			_ = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &state)
			data, _ = os.ReadFile(filepath.Join(owner, "app-server.json"))
			_ = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &shared)
			if state.Phase == "running" && shared.RuntimePID != oldRuntime && state.ExecutorPID != oldExecutor {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if state.Phase != "running" || !shared.CLIOnly || shared.RuntimePID == oldRuntime || state.ExecutorPID == oldExecutor || state.ExecutorPID == 0 {
			t.Fatalf("standalone runtime did not recover: %+v, %+v", state, shared)
		}
		disable := exec.Command(windowsPowerShell(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(root, "worker.ps1"), "-Disable")
		disable.Env = cmd.Env
		if msg, err := disable.CombinedOutput(); err != nil {
			t.Fatalf("disable: %v %s", err, msg)
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("worker remained alive after disable")
		}
		if err := fixtureProcess(`if($owned.Count){exit 1}`); err != nil {
			t.Error("owned process survived disabling a standalone binding")
		}
		return
	}
	desktop, _ := os.FindProcess(shared.DesktopPID)
	if err := desktop.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("worker exit: %v %s", err, output.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("worker remained alive after desktop closed")
	}
	data, _ := os.ReadFile(filepath.Join(root, "process.json"))
	if !strings.Contains(string(data), `"DESKTOP_EXITED"`) {
		t.Fatalf("missing stopped state: %s", data)
	}
	if err := fixtureProcess(`if($owned.Count){exit 1}`); err != nil {
		t.Error("owned process survived closing the desktop")
	}
}
