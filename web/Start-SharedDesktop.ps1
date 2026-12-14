[CmdletBinding()]
param(
  [string]$CodexPath,
  [string]$DesktopExecutable,
  [ValidateRange(1024,65535)][int]$Port=19191,
  [switch]$ReconnectOnly,
  [switch]$StartIfClosed,
  [switch]$PrepareOnly
)
$ErrorActionPreference='Stop'
if (-not $CodexPath) {
  $candidates=@()
  $candidates+=@(Get-AppxPackage -Name '*OpenAI.Codex*' -ErrorAction SilentlyContinue | Sort-Object Version -Descending | ForEach-Object { Join-Path $_.InstallLocation 'app\resources\codex.exe' })
  $candidates+=@(Get-Command codex.exe -CommandType Application -ErrorAction SilentlyContinue | ForEach-Object Source)
  $CodexPath=$candidates | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
}
if (-not $CodexPath -or -not (Test-Path -LiteralPath $CodexPath -PathType Leaf)) { throw '@@binding.c464eeed06@@' }
$CodexPath=(Resolve-Path -LiteralPath $CodexPath).Path
$appDirectory=Split-Path (Split-Path $CodexPath -Parent) -Parent
if (-not $DesktopExecutable -and (Split-Path (Split-Path $CodexPath -Parent) -Leaf) -ne 'resources') { $PrepareOnly=$true }
if ($PrepareOnly) { $desktopPaths=@() }
elseif (-not $DesktopExecutable) {
  $DesktopExecutable=Join-Path $appDirectory 'ChatGPT.exe'
  if (-not (Test-Path -LiteralPath $DesktopExecutable)) { $DesktopExecutable=Join-Path $appDirectory 'Codex.exe' }
  $desktopPaths=@((Join-Path $appDirectory 'ChatGPT.exe'),(Join-Path $appDirectory 'Codex.exe'))
} else { $desktopPaths=@($DesktopExecutable) }
# A standalone CLI can use a local app-server without starting or managing desktop shortcuts.
if (-not $DesktopExecutable -or -not (Test-Path -LiteralPath $DesktopExecutable -PathType Leaf)) { $PrepareOnly=$true }
function Invoke-DesktopProbe([string]$arguments) {
  $start=New-Object Diagnostics.ProcessStartInfo
  $start.FileName=$CodexPath
  $start.Arguments=$arguments
  $start.UseShellExecute=$false
  $start.CreateNoWindow=$true
  $start.RedirectStandardOutput=$true
  $start.RedirectStandardError=$true
  $process=[Diagnostics.Process]::Start($start)
  try {
    $stdout=$process.StandardOutput.ReadToEndAsync()
    $stderr=$process.StandardError.ReadToEndAsync()
    if (-not $process.WaitForExit(10000)) { $process.Kill();return '' }
    if ($process.ExitCode -ne 0) { return '' }
    return ($stdout.Result+[Environment]::NewLine+$stderr.Result).Trim()
  } finally { $process.Dispose() }
}
$version=Invoke-DesktopProbe '--version'
$help=Invoke-DesktopProbe 'app-server --help'
if ($version -notmatch 'codex-cli' -or $help -notmatch '\-\-listen') {
  throw '@@binding.a635f04ea4@@'
}
$root=Join-Path $env:LOCALAPPDATA 'AgentTeam'
New-Item -ItemType Directory -Path $root -Force | Out-Null
$lockKey=[BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($root.ToLowerInvariant()))).Replace('-','').Substring(0,16)
$desktopLock=New-Object Threading.Mutex($false,('Local\AgentTeam-Desktop-'+$lockKey))
$desktopLocked=$false
try {
try { $desktopLocked=$desktopLock.WaitOne(0) } catch [Threading.AbandonedMutexException] { $desktopLocked=$true }
if (-not $desktopLocked) { throw '@@binding.d5a59fb2ad@@' }
$configFile=Join-Path $root 'app-server.json'
$previous=$null
if (Test-Path -LiteralPath $configFile) { try { $previous=Get-Content -LiteralPath $configFile -Raw | ConvertFrom-Json } catch {} }
function Get-CodexPackageParent([string]$path) {
  if ($path -match '^(?<parent>.+)\\OpenAI\.Codex_(?:\d+\.){3}\d+_(?:x64|x86|arm64|neutral)__2p2nqsd0c76g0\\app\\resources\\codex\.exe$') {
    return $Matches.parent
  }
}
$repair=-not $PrepareOnly -and -not $ReconnectOnly
$selectedPackageParent=Get-CodexPackageParent $CodexPath
$previousPackageParent=Get-CodexPackageParent $previous.codex_path
$upgraded=$repair -and $previousPackageParent -and $previousPackageParent -eq $selectedPackageParent -and $previous.codex_path -ne $CodexPath
$sameInstallation=$previous -and ($previous.codex_path -eq $CodexPath -or $upgraded)
$oldURL=$null
if ($sameInstallation) {
  $parsedURL=$null
  if ([Uri]::TryCreate([string]$previous.url,[UriKind]::Absolute,[ref]$parsedURL) -and
      $parsedURL.AbsoluteUri -eq ('ws://127.0.0.1:'+$parsedURL.Port+'/rpc') -and $parsedURL.Port -ge 1024) {
    $oldURL=$parsedURL
    if (-not $PSBoundParameters.ContainsKey('Port')) { $Port=$oldURL.Port }
  }
}
function Get-LiveProcess($entry) {
  $live=Get-Process -Id $entry.ProcessId -ErrorAction SilentlyContinue
  if ($live -and $live.Path -eq $entry.ExecutablePath -and [Math]::Abs(($live.StartTime.ToUniversalTime()-$entry.CreationDate.ToUniversalTime()).TotalSeconds) -lt 1) {
    $owner=Invoke-CimMethod -InputObject $entry -MethodName GetOwnerSid -ErrorAction SilentlyContinue
    if ($owner.ReturnValue -eq 0 -and $owner.Sid -eq $userSID) { return $live }
  }
}
function Stop-VerifiedProcess($entry) {
  $live=Get-LiveProcess $entry
  if ($live) { Stop-Process -Id $live.Id -Force -ErrorAction Stop;if (-not $live.WaitForExit(5000)) { throw '@@binding.ed4a22ede3@@' } }
}
function Get-RecordedEntry($snapshot,[string]$processID,[string]$started,[string[]]$paths) {
  $id=0
  if (-not $started -or -not [int]::TryParse($processID,[ref]$id) -or $id -le 0) { return }
  $entry=$snapshot | Where-Object { $_.ProcessId -eq $id -and $paths -contains $_.ExecutablePath } | Select-Object -First 1
  if ($entry) {
    $live=Get-LiveProcess $entry
    if ($live -and $live.StartTime.ToUniversalTime().Ticks.ToString() -eq $started) { return $entry }
  }
}
$existingDesktops=@()
$openNewDesktop=$false
if($ReconnectOnly -and -not $PrepareOnly){
 $existingDesktops=@(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object { $_.ExecutablePath -and $desktopPaths -contains $_.ExecutablePath })
 if($existingDesktops.Count -gt 0){
  if(-not $previous.desktop_pid -or -not $previous.desktop_started){throw '@@binding.6ec3a29a68@@'}
  $known=Get-Process -Id $previous.desktop_pid -ErrorAction SilentlyContinue
  if(-not $known -or $known.StartTime.ToUniversalTime().Ticks.ToString() -ne $previous.desktop_started){throw '@@binding.1b3069d02e@@'}
 }else{if(-not $StartIfClosed){return};$openNewDesktop=$true}
}
$userSID=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value
if ($repair) {
  $sessionID=(Get-Process -Id $PID -ErrorAction Stop).SessionId
  $snapshot=@(Get-CimInstance Win32_Process -Filter ('SessionId='+$sessionID) -ErrorAction Stop)
  $desktopProcesses=@($snapshot | Where-Object { $_.ExecutablePath -and $desktopPaths -contains $_.ExecutablePath })
  $desktopIDs=@{};foreach ($item in $desktopProcesses) { $desktopIDs[[int]$item.ProcessId]=$true }
  $desktops=@($desktopProcesses | Where-Object { -not $desktopIDs.ContainsKey([int]$_.ParentProcessId) })
  $appDirectories=@($appDirectory)
  if ($upgraded) {
    $previousAppDirectory=Split-Path (Split-Path $previous.codex_path -Parent) -Parent
    $previousDesktopPaths=@((Join-Path $previousAppDirectory 'Codex.exe'),(Join-Path $previousAppDirectory 'ChatGPT.exe'))
    $previousDesktop=Get-RecordedEntry $snapshot $previous.desktop_pid $previous.desktop_started $previousDesktopPaths
    if ($previousDesktop) {
      $desktops+=@($previousDesktop)
      $appDirectories+=@($previousAppDirectory)
    }
  }
  $runtime=$null
  if ($oldURL) {
    $runtime=Get-RecordedEntry $snapshot $previous.app_server_pid $previous.app_server_started @($previous.codex_path)
    $oldListen=$oldURL.GetLeftPart([UriPartial]::Authority)
    $expected='(?:^|\s)"?app-server"?\s+"?--listen"?\s+"?'+[regex]::Escape($oldListen)+'(?=["\s]|$)'
    if ($runtime.CommandLine -notmatch $expected) { $runtime=$null }
    if ($runtime -and $upgraded) { $appDirectories+=@(Split-Path (Split-Path $runtime.ExecutablePath -Parent) -Parent) }
  }
  $descendants=@{}
  foreach ($item in $desktops) { $descendants[[int]$item.ProcessId]=$item.CreationDate }
  if ($runtime) { $descendants[[int]$runtime.ProcessId]=$runtime.CreationDate }
  do {
    $added=$false
    foreach ($item in $snapshot) {
      $parentStarted=$descendants[[int]$item.ParentProcessId]
      if ($parentStarted -and $item.CreationDate -ge $parentStarted -and -not $descendants.ContainsKey([int]$item.ProcessId)) {
        $descendants[[int]$item.ProcessId]=$item.CreationDate
        $added=$true
      }
    }
  } while ($added)
  foreach ($item in $desktops) {
    $live=Get-LiveProcess $item
    if ($live) { Write-Host ('@@binding.7ca6965e81@@'+$live.Id);$null=$live.CloseMainWindow();if (-not $live.WaitForExit(5000)) { Stop-VerifiedProcess $item } }
  }
  if ($runtime) { Stop-VerifiedProcess $runtime }
  foreach ($item in $snapshot) {
    if (-not $descendants.ContainsKey([int]$item.ProcessId) -or -not $item.ExecutablePath) { continue }
    foreach ($directory in $appDirectories) {
      if ($item.ExecutablePath.StartsWith($directory+'\',[StringComparison]::OrdinalIgnoreCase)) { Stop-VerifiedProcess $item;break }
    }
  }
  if (($sameInstallation -or -not $previous) -and (Test-Path -LiteralPath $configFile)) { Remove-Item -LiteralPath $configFile -Force }
}
$listen='ws://127.0.0.1:'+$Port
$url=$listen+'/rpc'
function Test-OfficialEndpoint {
  $socket=New-Object Net.WebSockets.ClientWebSocket
  $timeout=New-Object Threading.CancellationTokenSource;$timeout.CancelAfter(1500)
  try {
    $socket.ConnectAsync([Uri]$url,$timeout.Token).GetAwaiter().GetResult()
    $request='{"id":1,"method":"initialize","params":{"clientInfo":{"name":"agentteam-launcher","version":"0.2.10"},"capabilities":{"experimentalApi":true}}}'
    $bytes=[Text.Encoding]::UTF8.GetBytes($request)
    $socket.SendAsync((New-Object 'ArraySegment[byte]' -ArgumentList (,$bytes)),[Net.WebSockets.WebSocketMessageType]::Text,$true,$timeout.Token).GetAwaiter().GetResult()
    $buffer=New-Object byte[] 65536
    $result=$socket.ReceiveAsync((New-Object 'ArraySegment[byte]' -ArgumentList (,$buffer)),$timeout.Token).GetAwaiter().GetResult()
    $response=[Text.Encoding]::UTF8.GetString($buffer,0,$result.Count) | ConvertFrom-Json
    return ($response.id -eq 1 -and [bool]$response.result.userAgent)
  } catch { return $false } finally { $socket.Abort();$socket.Dispose();$timeout.Dispose() }
}
$listener=@(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)
$reuse=$false
if ($listener.Count -gt 0) {
  if (-not $repair -and $previous -and $previous.url -eq $url -and $previous.codex_path -eq $CodexPath) {
    $entries=@(foreach ($item in $listener) { Get-CimInstance Win32_Process -Filter ('ProcessId='+$item.OwningProcess) -ErrorAction Stop })
    $expected='(?:^|\s)"?app-server"?\s+"?--listen"?\s+"?'+[regex]::Escape($listen)+'(?=["\s]|$)'
    $owned=$entries.Count -gt 0 -and @($entries | Where-Object { $_.ExecutablePath -ne $CodexPath -or $_.CommandLine -notmatch $expected }).Count -eq 0
    if ($owned) {
      $known=Get-RecordedEntry $entries $previous.app_server_pid $previous.app_server_started @($CodexPath)
      if (-not $known -or [bool]$previous.cli_only -ne [bool]$PrepareOnly) { $owned=$false }
    }
    if ($owned) {
      if (Test-OfficialEndpoint) { $reuse=$true }
      elseif ($ReconnectOnly) { throw '@@binding.abf3b8fe72@@' }
    }
  }
  if (-not $reuse) {
    if($ReconnectOnly -and $existingDesktops.Count -gt 0){throw '@@binding.ef816287c6@@'}
    $free=New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback,0)
    try { $free.Start();$Port=$free.LocalEndpoint.Port } finally { $free.Stop() }
    $listen='ws://127.0.0.1:'+$Port;$url=$listen+'/rpc'
    Write-Host ('@@binding.a72618e245@@'+$Port)
  }
}
if($ReconnectOnly -and -not $reuse -and $existingDesktops.Count -gt 0){throw '@@binding.2cb75d7061@@'}
$created=$null
$desktop=$null
$previousSocketEnv=$env:CODEX_APP_SERVER_WS_URL
$previousForceCLI=$env:CODEX_APP_SERVER_FORCE_CLI
try {
if (-not $reuse) {
  $created=Start-Process -FilePath $CodexPath -ArgumentList @('app-server','--listen',$listen) -WorkingDirectory (Split-Path $CodexPath -Parent) -NoNewWindow -RedirectStandardOutput (Join-Path $root 'app-server.stdout.log') -RedirectStandardError (Join-Path $root 'app-server.stderr.log') -PassThru
  $ready=$false
  for ($attempt=0;$attempt -lt 10 -and -not $created.HasExited;$attempt++) {
    if ((Test-OfficialEndpoint) -and -not $created.HasExited) {
      $bound=@(Get-NetTCPConnection -LocalAddress '127.0.0.1' -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)
      if ($bound.OwningProcess -contains $created.Id) { $ready=$true;break }
    }
    Start-Sleep -Milliseconds 300
  }
  if (-not $ready) {
    throw ('@@binding.2e37bcb60d@@'+(Join-Path $root 'app-server.stderr.log'))
  }
}
$record=@{cli_only=[bool]$PrepareOnly;url=$url;codex_path=$CodexPath;version=$version}
if($ReconnectOnly -and -not $PrepareOnly -and $previous -and -not $openNewDesktop){$record.desktop_pid=$previous.desktop_pid;$record.desktop_started=$previous.desktop_started}
if ($created) { $record.app_server_pid=$created.Id;$record.app_server_started=$created.StartTime.ToUniversalTime().Ticks.ToString() }
elseif ($previous) { $record.app_server_pid=$previous.app_server_pid;$record.app_server_started=$previous.app_server_started }
$env:CODEX_APP_SERVER_WS_URL=$url
Remove-Item Env:CODEX_APP_SERVER_FORCE_CLI -ErrorAction SilentlyContinue
if (-not $PrepareOnly -and (-not $ReconnectOnly -or $openNewDesktop)) {
  $desktop=Start-Process -FilePath $DesktopExecutable -WorkingDirectory (Split-Path $DesktopExecutable -Parent) -NoNewWindow -RedirectStandardOutput (Join-Path $root 'desktop.stdout.log') -RedirectStandardError (Join-Path $root 'desktop.stderr.log') -PassThru
  Start-Sleep -Milliseconds 600
  if ($desktop.HasExited) { throw '@@binding.cc6d02843e@@' }
  if (-not (Test-OfficialEndpoint)) { throw '@@binding.c57555b949@@' }
  $record.desktop_pid=$desktop.Id;$record.desktop_started=$desktop.StartTime.ToUniversalTime().Ticks.ToString()
  Write-Host ('@@binding.fb5b489122@@'+$desktop.Id)
}
$record | ConvertTo-Json | Set-Content -LiteralPath ($configFile+'.tmp') -Encoding UTF8
Move-Item -LiteralPath ($configFile+'.tmp') -Destination $configFile -Force
} catch {
  $env:CODEX_APP_SERVER_WS_URL=$previousSocketEnv
  $env:CODEX_APP_SERVER_FORCE_CLI=$previousForceCLI
  foreach ($process in @($desktop,$created)) {
    if ($process -and -not $process.HasExited) {
      try { $process.Kill();$null=$process.WaitForExit(5000) } catch { Write-Warning $_.Exception.Message }
    }
  }
  Remove-Item -LiteralPath ($configFile+'.tmp') -Force -ErrorAction SilentlyContinue
  throw
}
Write-Host ('@@binding.6c7b482b78@@'+$url)
Write-Host ('@@binding.96c02f0a20@@'+$configFile)
Write-Host '@@binding.8415959a61@@'
} finally {
  if ($desktopLocked) { $desktopLock.ReleaseMutex() }
  $desktopLock.Dispose()
}
