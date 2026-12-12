package control

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Executes only the registry helper in an isolated PowerShell, with no desktop or startup changes.
func startLegacyRegistryTest(t *testing.T, target, device, token string) string {
	t.Helper()
	source, err := os.ReadFile("../../web/Reconnect-Worker.ps1")
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.SplitN(string(source), "\n$ErrorActionPreference='Stop'", 2)[0]
	script := prefix + `
$ErrorActionPreference='Stop'
$fixture=[Console]::In.ReadLine() | ConvertFrom-Json
$registry=Start-LegacyRegistry $fixture.server $fixture.device $fixture.token
try{[Console]::Out.WriteLine($registry.Address);[Console]::Out.Flush();$null=[Console]::In.ReadLine()}finally{$registry.Dispose()}
`
	file := filepath.Join(t.TempDir(), "registry.ps1")
	if err = os.WriteFile(file, append([]byte{0xef, 0xbb, 0xbf}, []byte(script)...), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errors bytes.Buffer
	command.Stderr = &errors
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { input.Close(); _ = command.Process.Kill(); _ = command.Wait() })
	if err = json.NewEncoder(input).Encode(map[string]string{"server": target, "device": device, "token": token}); err != nil {
		t.Fatal(err)
	}
	ready := make(chan string, 1)
	go func() {
		reader := bufio.NewScanner(output)
		for reader.Scan() {
			if strings.HasPrefix(reader.Text(), "http://127.0.0.1:") {
				ready <- reader.Text()
				return
			}
		}
		ready <- ""
	}()
	var address string
	select {
	case address = <-ready:
	case <-time.After(15 * time.Second):
		t.Fatal("legacy registry did not start")
	}
	if address == "" {
		t.Fatalf("legacy registry failed: %s", errors.String())
	}
	for _, probe := range []struct {
		route, credential string
		want              int
	}{{"/cloud/environment/other/register", token, 403}, {"/cloud/environment/" + device + "/register", "wrong", 401}, {"/api/login", token, 403}} {
		req, _ := http.NewRequest("POST", address+probe.route, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+probe.credential)
		client := &http.Client{Timeout: 5 * time.Second}
		response, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		response.Body.Close()
		if response.StatusCode != probe.want {
			t.Fatalf("legacy proxy isolation failed: %d", response.StatusCode)
		}
	}
	return address
}
