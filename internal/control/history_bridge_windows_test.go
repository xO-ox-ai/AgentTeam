package control

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsHistoryBridgeFilteringAndDigests(t *testing.T) {
	argv := windowsSocketArgv()
	length := 0
	for _, arg := range argv {
		length += len(arg) + 3
	}
	if length >= 32767 {
		t.Fatalf("Windows command line too long: %d", length)
	}
	script := `$ErrorActionPreference='Stop'
Add-Type -ReferencedAssemblies 'System.Web.Extensions' -TypeDefinition @'
` + historyBridgeSource + `
'@
function Ensure($condition,$message) { if (-not $condition) {throw $message} }
$request='{"id":100,"method":"thread/read","params":{"threadId":"thread","includeTurns":true,"agentteamKnown":{}}}'
$forwarded=[AgentTeamSocketBridge]::Transform($request,$true)
Ensure (-not $forwarded.Contains('agentteamKnown')) 'custom parameter leaked to official runtime'
$response='{"id":100,"result":{"thread":{"id":"thread","turns":[{"id":"turn","status":"completed","items":[{"id":"user","type":"userMessage","content":[{"type":"text","text":"# Files mentioned by the user:\n## picture.png: C:/private/picture.png\n## My request:\nLook here"}]},{"id":"hidden","type":"userMessage","content":[{"type":"text","text":"<environment_context>private</environment_context>"}]},{"id":"answer","type":"agentMessage","text":"Visible answer"},{"id":"tool","type":"commandExecution","command":"go test","aggregatedOutput":"private raw output"},{"id":"reasoning","type":"reasoning","text":"private reasoning"}]}]}}}'
$first=[AgentTeamSocketBridge]::Transform($response,$false)
Ensure (-not $first.Contains('private raw output') -and -not $first.Contains('private</environment_context>')) 'hidden context or raw output retained'
$parsed=$first | ConvertFrom-Json
Ensure ($parsed.result.thread.agentteamDelta -eq $true) 'delta marker missing'
Ensure ($parsed.result.thread.agentteamKeys.Count -eq 3) 'hidden item retained'
Ensure ($parsed.result.thread.turns[0].items[0].content[0].text.Contains('picture.png')) 'attachment filename lost'
$known=@{};foreach($item in $parsed.result.thread.turns[0].items){$known['turn/'+$item.id]=$item.agentteamHash}
$request=@{id=101;method='thread/read';params=@{threadId='thread';includeTurns=$true;agentteamKnown=$known}} | ConvertTo-Json -Depth 20 -Compress
$null=[AgentTeamSocketBridge]::Transform($request,$true)
$second=[AgentTeamSocketBridge]::Transform($response.Replace('100','101'),$false) | ConvertFrom-Json
Ensure ($second.result.thread.turns.Count -eq 0) 'unchanged messages retransmitted'
Ensure ($second.result.thread.agentteamKeys.Count -eq 3) 'unchanged order lost'
$request=$request.Replace('101','102');$null=[AgentTeamSocketBridge]::Transform($request,$true)
$changed=[AgentTeamSocketBridge]::Transform($response.Replace('100','102').Replace('Visible answer','Updated answer'),$false) | ConvertFrom-Json
Ensure ($changed.result.thread.turns[0].items.Count -eq 1) 'changed delta retransmitted unchanged items'
Ensure ($changed.result.thread.turns[0].items[0].text -eq 'Updated answer') 'changed text lost'
Ensure ($null -eq [AgentTeamSocketBridge]::Transform('{"method":"item/commandExecution/outputDelta","params":{"delta":"private"}}',$false)) 'live tool output leaked'
Ensure ($null -eq [AgentTeamSocketBridge]::Transform('{"method":"item/completed","params":{"item":{"type":"userMessage","content":[{"type":"text","text":"<environment_context>hidden</environment_context>"}]}}}',$false)) 'live hidden envelope leaked'
Ensure ($null -eq [AgentTeamSocketBridge]::Transform('{"method":"item/reasoning/textDelta","params":{"delta":"hidden"}}',$false)) 'live reasoning leaked'
$change='{"method":"item/completed","params":{"item":{"id":"f","type":"fileChange","status":"completed","changes":[{"path":"exports/report.txt","kind":{"type":"add"},"diff":"private-patch-contents"}]}}}'
$event=[AgentTeamSocketBridge]::Transform($change,$false)
Ensure ($event.Contains('exports/report.txt') -and $event.Contains('"add"') -and -not $event.Contains('private-patch-contents')) 'file creation metadata was lost or included patch contents'
Write-Output 'PC filtering, digest deltas, attachment wrappers and command limit passed'
`
	file := filepath.Join(t.TempDir(), "history-bridge.ps1")
	if err := os.WriteFile(file, append([]byte{0xef, 0xbb, 0xbf}, []byte(script)...), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file).CombinedOutput()
	if err != nil {
		t.Fatalf("bridge fixture: %v: %s", err, output)
	}
}
