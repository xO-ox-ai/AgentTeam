package control

import (
	_ "embed"
	"encoding/base64"
	"unicode/utf16"
)

// This opt-in adapter reads a PC-local endpoint selected by the desktop launcher.
// Raw bytes (including the WebSocket handshake) stay inside the executor's Noise channel.
//
//go:embed HistoryBridge.cs
var historyBridgeSource string

func windowsSocketArgv() []string {
	script := `
$ErrorActionPreference='Stop'
$value=$env:CODEX_APP_SERVER_WS_URL
if (-not $value) {
  $file=Join-Path $env:LOCALAPPDATA 'AgentTeam\app-server.json'
  if (Test-Path -LiteralPath $file) { $value=(Get-Content -LiteralPath $file -Raw | ConvertFrom-Json).url }
}
if (-not $value) { throw 'Shared desktop endpoint is not configured' }
$url=[Uri]$value
if ($url.Scheme -ne 'ws' -or $url.Host -notin @('127.0.0.1','localhost','[::1]','::1') -or $url.UserInfo -or $url.Query -or $url.Fragment -or $url.AbsolutePath -notin @('/','/rpc')) { throw 'Shared endpoint must be a loopback WebSocket' }
$client=New-Object Net.Sockets.TcpClient
Add-Type -ReferencedAssemblies 'System.Web.Extensions' -TypeDefinition $env:AGENTTEAM_HISTORY_BRIDGE_SOURCE
try {
  $client.Connect($url.DnsSafeHost,$url.Port)
  $stream=$client.GetStream()
  [AgentTeamSocketBridge]::Run($stream)
} finally { $client.Dispose() }
`
	return backgroundPowerShell(script)
}

func backgroundPowerShell(script string) []string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return []string{"powershell.exe", "-WindowStyle", "Hidden", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b)}
}
