param($agentteamConfig,$agentteamBundle)
$ErrorActionPreference='Stop'

function Quote-AgentTeamArgument([string]$value){return '"'+[regex]::Replace([regex]::Replace($value,'(\\*)"','$1$1\"'),'(\\+)$','$1$1')+'"'}
function Invoke-AgentTeamProbe([string]$file,[string[]]$probeArguments){
 $process=$null
 try{
  $start=New-Object Diagnostics.ProcessStartInfo
  $start.FileName=$file;$start.Arguments=($probeArguments | ForEach-Object{Quote-AgentTeamArgument $_}) -join ' '
  if([IO.Path]::GetExtension($file) -in @('.cmd','.bat')){$start.FileName=$env:ComSpec;$start.Arguments='/d /s /c "'+(Quote-AgentTeamArgument $file)+' '+$start.Arguments+'"'}
  elseif([IO.Path]::GetExtension($file) -eq '.ps1'){$start.FileName=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe';$start.Arguments='-NoProfile -NonInteractive -ExecutionPolicy Bypass -File '+(Quote-AgentTeamArgument $file)+' '+$start.Arguments}
  $start.WorkingDirectory=Split-Path $file -Parent;$start.UseShellExecute=$false;$start.CreateNoWindow=$true;$start.RedirectStandardOutput=$true;$start.RedirectStandardError=$true
  $process=New-Object Diagnostics.Process;$process.StartInfo=$start
  if(-not $process.Start()){throw '@@binding.bf2e8f3c4a@@'}
  $stdout=$process.StandardOutput.ReadToEndAsync();$stderr=$process.StandardError.ReadToEndAsync()
  if(-not $process.WaitForExit(10000)){if(-not $process.HasExited){$process.Kill()};throw '@@binding.3bb0658714@@'}
  $output=$stdout.GetAwaiter().GetResult()
  $text=$output+[Environment]::NewLine+$stderr.GetAwaiter().GetResult()
  return @{ok=($process.ExitCode -eq 0);text=$text;stdout=$output;code=$process.ExitCode;reason=('@@binding.0a67f363af@@ '+$process.ExitCode)}
 }catch{
  $errorObject=$_.Exception;while($errorObject.InnerException){$errorObject=$errorObject.InnerException}
  $reason='@@binding.e33f099527@@'
  if($errorObject -is [ComponentModel.Win32Exception]){
   if($errorObject.NativeErrorCode -eq 5){$reason='Windows @@binding.9b78dc4623@@ 5）；@@binding.9a49bfb756@@'}
   elseif($errorObject.NativeErrorCode -eq 193){$reason='@@binding.88aecfb6fe@@ 193），@@binding.4b9e5ebddc@@'}
   else{$reason='Windows @@binding.ceea371cc9@@ '+$errorObject.NativeErrorCode+'。'}
  }elseif($errorObject.Message -like '*10 @@app.9dcdc2b289@@*'){$reason=$errorObject.Message}
  return @{ok=$false;text='';reason=$reason;win32_code=$errorObject.NativeErrorCode}
 }finally{if($process){$process.Dispose()}}
}
# Run once in the caller's session, before crossing the package boundary.
if($agentteamConfig.preflight -is [scriptblock]){
 $preflight=$agentteamConfig.preflight
 $agentteamConfig.Remove('preflight')
 & $preflight
}
function Invoke-AgentTeamPackageQuery([string]$command){
 $windowsPowerShell=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
 $result=Invoke-AgentTeamProbe $windowsPowerShell @('-NoProfile','-NonInteractive','-Command',$command)
 if($result.ok){return $result.stdout}
 return ''
}
function Get-AgentTeamFileSddl([string]$file){
 try { return (Get-Acl -LiteralPath $file -ErrorAction Stop).Sddl } catch {}
 try {
  $windowsPowerShell=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
  $escaped=$file.Replace("'","''")
  $aclCommand=[string]::Concat('(Get-Acl -LiteralPath ',[char]39,$escaped,[char]39,' -ErrorAction Stop).Sddl')
  $result=Invoke-AgentTeamProbe $windowsPowerShell @('-NoProfile','-NonInteractive','-Command',$aclCommand)
  if($result.ok){return $result.stdout.Trim()}
 } catch {}
 return $null
}
function Get-AgentTeamRequiredPackage([string]$file){
 try{
  $sddl=Get-AgentTeamFileSddl $file
  if($sddl -notmatch 'WIN://SYSAPPID Contains "OPENAI.CODEX_2P2NQSD0C76G0"'){return $null}
  $json=Invoke-AgentTeamPackageQuery 'Get-AppxPackage -Name OpenAI.Codex | Select-Object InstallLocation,PackageFamilyName | ConvertTo-Json -Compress'
  if(-not $json){return $null}
  foreach($package in @((($json -join [Environment]::NewLine) | ConvertFrom-Json))){
   if($package.PackageFamilyName -ieq 'OpenAI.Codex_2p2nqsd0c76g0' -and $file.StartsWith(([string]$package.InstallLocation+'\'),[StringComparison]::OrdinalIgnoreCase)){return [string]$package.PackageFamilyName}
  }
 }catch{}
 return $null
}

# Include pairing request
function Confirm-AgentTeamRecovery([string]$server,[string]$device,[string]$token,[string]$version,[string]$log){
  $uri=$server+'/cloud/environment/'+$device+'/recovery-ready'
  $deadline=[Diagnostics.Stopwatch]::StartNew()
  $reason='AgentTeam @@binding.9b4a81a041@@'
  while($deadline.Elapsed.TotalSeconds -lt 45){
    $timeout=[Math]::Min(24,[Math]::Max(1,[int][Math]::Ceiling(45-$deadline.Elapsed.TotalSeconds)))
    $response=$null
    $status=0
    try {
      $result=Invoke-AgentTeamPairingRequest $uri 'Post' $token $timeout $agentteamConfig.caFile
      $status=$result.status
      $response=$result.body
    } catch { $status=0 }
    if($status -ne 200){
      if($status -eq 401){throw '@@binding.89429fcfdc@@'}
      if($status -in 404,405){throw '@@binding.b35a864b23@@'}
      if($status -ne 429){$reason='AgentTeam @@binding.9b4a81a041@@'}
    }
    if($response){
      switch([string]$response.phase){
        'ready' { Write-Host '@@binding.9784e6c534@@';return }
        'executor_offline' { $reason='@@binding.df630124d2@@EXEC_DISCONNECTED）' }
        'app_unavailable' { $reason='@@binding.a4fcf083b8@@SHARED_RUNTIME_UNAVAILABLE）' }
        default { throw 'AgentTeam @@binding.70508535b1@@' }
      }
    }
    Start-Sleep -Seconds 1
  }
  throw ($reason+'。@@binding.919d1e1670@@ '+$version+'。@@launcher.2707bfd203@@ '+$log)
}

function Get-AgentTeamStoreInstallations {
  $locations=Invoke-AgentTeamPackageQuery 'Get-AppxPackage -Name OpenAI.Codex | Where-Object PackageFamilyName -EQ OpenAI.Codex_2p2nqsd0c76g0 | Sort-Object Version -Descending | ForEach-Object InstallLocation'
  foreach($location in ($locations -split '\r?\n')){
    if($location.Trim()){ $location.Trim() }
  }
}

$agentteamCandidates=New-Object 'System.Collections.Generic.List[string]'
if($agentteamConfig.location){
$agentteamRequested = [string]$agentteamConfig.location
$agentteamPackageLocation=$agentteamRequested.Replace('/','\').TrimEnd('\')
if($agentteamConfig.recovery -eq $true -and $agentteamPackageLocation -match '^(?<parent>.+)\\OpenAI\.Codex_(?:\d+\.){3}\d+_(?:x64|x86|arm64|neutral)__2p2nqsd0c76g0(?:\\app(?:\\resources(?:\\codex\.exe)?)?)?$'){
  $agentteamPackageParent=$Matches.parent
  foreach($agentteamInstall in @(Get-AgentTeamStoreInstallations)){
    if((Split-Path $agentteamInstall -Parent) -ne $agentteamPackageParent){continue}
    $agentteamCandidate=Join-Path $agentteamInstall 'app\resources\codex.exe'
    if(Test-Path -LiteralPath $agentteamCandidate -PathType Leaf){$agentteamCandidates.Add((Get-Item -LiteralPath $agentteamCandidate).FullName)}
  }
}
if (Test-Path -LiteralPath $agentteamRequested -PathType Leaf) {
  $agentteamCandidates.Add((Get-Item -LiteralPath $agentteamRequested).FullName)
} elseif (Test-Path -LiteralPath $agentteamRequested -PathType Container) {
  foreach ($agentteamRelative in @('codex.exe', 'app\resources\codex.exe', 'resources\codex.exe', 'codex.cmd', 'codex.ps1')) {
    $agentteamCandidate=Join-Path $agentteamRequested $agentteamRelative
    if(Test-Path -LiteralPath $agentteamCandidate -PathType Leaf){$agentteamCandidates.Add((Get-Item -LiteralPath $agentteamCandidate).FullName)}
  }
}
if(-not $agentteamCandidates.Count){throw '@@binding.6cac432122@@ Codex；@@binding.b9a1d19153@@'}
}else{

# Prefer the running desktop's own installation; never require a PATH alias.
foreach($agentteamDesktop in @(Get-CimInstance Win32_Process -Filter "Name='ChatGPT.exe' OR Name='Codex.exe'" -ErrorAction SilentlyContinue)){
 if(-not $agentteamDesktop.ExecutablePath){continue}
 $agentteamDesktopDirectory=Split-Path $agentteamDesktop.ExecutablePath -Parent
 foreach($agentteamRelative in @('resources\codex.exe','app\resources\codex.exe','codex.exe')){
  $agentteamCandidate=Join-Path $agentteamDesktopDirectory $agentteamRelative
  if(Test-Path -LiteralPath $agentteamCandidate -PathType Leaf){$agentteamCandidates.Add((Get-Item -LiteralPath $agentteamCandidate).FullName)}
 }
}
try{
 foreach($agentteamInstall in @(Get-AgentTeamStoreInstallations)){
  $agentteamCandidate=Join-Path $agentteamInstall 'app\resources\codex.exe'
  if(Test-Path -LiteralPath $agentteamCandidate -PathType Leaf){$agentteamCandidates.Add((Get-Item -LiteralPath $agentteamCandidate).FullName)}
 }
}catch{}
foreach($agentteamCommand in @(Get-Command codex.exe,codex -All -CommandType Application,ExternalScript -ErrorAction SilentlyContinue)){
 if($agentteamCommand.Path){$agentteamCandidates.Add($agentteamCommand.Path)}
}
if(-not $agentteamCandidates.Count){throw '@@binding.72672d4fcd@@ Codex，@@binding.827708d763@@'}
}
$agentteamAuthMode='stdin';$agentteamCodex=$null;$agentteamVersion='';$agentteamFailure=''
foreach($agentteamCandidate in @($agentteamCandidates | Select-Object -Unique)){

 if(-not $agentteamConfig.location -and $agentteamCandidate.StartsWith(([IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')+'\'),[StringComparison]::OrdinalIgnoreCase)){
  $agentteamFailure='@@binding.4b8eec3c93@@ Codex。@@binding.eca6af2e1a@@'

  continue
 }
 # app-server must own its listening socket. Use the native program behind npm shims.
 if([IO.Path]::GetExtension($agentteamCandidate) -ne '.exe'){
  $shim=Split-Path $agentteamCandidate -Parent
  $arch=if($env:PROCESSOR_ARCHITEW6432 -eq 'ARM64' -or $env:PROCESSOR_ARCHITECTURE -eq 'ARM64'){'arm64'}else{'x64'}
  $triple=if($arch -eq 'arm64'){'aarch64-pc-windows-msvc'}else{'x86_64-pc-windows-msvc'}
  $native=$null
  if([IO.Path]::GetFileNameWithoutExtension($agentteamCandidate) -eq 'codex'){
   foreach($package in @("node_modules\@openai\codex\node_modules\@openai\codex-win32-$arch","node_modules\@openai\codex-win32-$arch","node_modules\@openai\codex")){
    $path=Join-Path $shim "$package\vendor\$triple\codex\codex.exe"
    if(Test-Path -LiteralPath $path -PathType Leaf){$native=(Get-Item -LiteralPath $path).FullName;break}
   }
  }
  if(-not $native){$agentteamFailure='@@binding.nativeRequired@@';continue}
  $agentteamCandidate=$native
 }
 $agentteamProbe=Invoke-AgentTeamProbe $agentteamCandidate @('--version')
 if(-not $agentteamProbe.ok){
  if($agentteamProbe.win32_code -eq 5){
   $agentteamPackage=Get-AgentTeamRequiredPackage $agentteamCandidate
   if($agentteamPackage){$required=New-Object InvalidOperationException('AGENTTEAM_PACKAGE_IDENTITY_REQUIRED');$required.Data['AgentTeam.PackageFamily']=$agentteamPackage;throw $required}
  }
  $agentteamFailure=$agentteamProbe.reason
 }
 elseif($agentteamProbe.text -notmatch '(?m)^codex-cli (?!0\.0\.0\b)\d+\.\d+\.\d+(?:-[a-z0-9.]+)?\s*$'){$agentteamFailure='@@binding.01ecd7ac40@@ Codex CLI。'}
 else{
  $agentteamVersion=$agentteamProbe.text.Trim()
  $agentteamProbe=Invoke-AgentTeamProbe $agentteamCandidate @('exec-server','--help')
  $agentteamAuthMode='stdin'
  $agentteamLegacy=$agentteamProbe.ok -and $agentteamProbe.text -match '--remote' -and $agentteamProbe.text -match '--environment-id' -and $agentteamVersion -match '^codex-cli (?:0\.159\.2|0\.161\.0)(?:\s|$)'
  if($agentteamLegacy -and $agentteamProbe.text -notmatch '--registration-bearer-stdin'){$agentteamAuthMode='legacy-loopback'}
  if(-not $agentteamProbe.ok -or $agentteamProbe.text -notmatch '--remote' -or $agentteamProbe.text -notmatch '--environment-id' -or ($agentteamProbe.text -notmatch '--registration-bearer-stdin' -and -not $agentteamLegacy)){$agentteamFailure='@@binding.9a6eca3b88@@'+$agentteamVersion}
  else{
   $agentteamProbe=Invoke-AgentTeamProbe $agentteamCandidate @('app-server','--help')
   if(-not $agentteamProbe.ok -or $agentteamProbe.text -notmatch '--listen'){$agentteamFailure='@@binding.f1537e9065@@ app-server --listen。@@binding.f10e6edad5@@'+$agentteamVersion}
   else{
    $agentteamCodex=$agentteamCandidate;break
   }
  }
 }

}
if(-not $agentteamCodex){throw ($agentteamFailure+' @@binding.182602f468@@'+$agentteamCandidate+'。@@binding.480d83f2f8@@')}

$agentteamServer = [string]$agentteamConfig.server
$agentteamDevice = [string]$agentteamConfig.device
$agentteamHash = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($agentteamServer))).Replace('-','').Substring(0,16)
$agentteamRoot = $env:LOCALAPPDATA
if (-not $agentteamRoot) { $agentteamRoot = [Environment]::GetFolderPath('LocalApplicationData') }
$agentteamDirectory = Join-Path $agentteamRoot ('AgentTeam\exec-server\' + $agentteamHash + '\' + $agentteamDevice)
New-Item -ItemType Directory -Path $agentteamDirectory -Force | Out-Null
$agentteamOwnerRoot = Join-Path $agentteamRoot 'AgentTeam'
$agentteamOwnerFile = Join-Path $agentteamOwnerRoot 'active-connection.json'
$agentteamOwnerHash = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($agentteamOwnerRoot.ToLowerInvariant()))).Replace('-','').Substring(0,16)
$agentteamMutex = New-Object Threading.Mutex($false, ('Local\AgentTeam-Enrollment-' + $agentteamOwnerHash))
$agentteamLocked = $false
$agentteamBootstrapMap=$null
try {
  try { $agentteamLocked = $agentteamMutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $agentteamLocked = $true }
  if (-not $agentteamLocked) { throw '@@binding.54e085a76d@@' }
  function Stop-AgentTeamBinding([string]$bindingDirectory) {
    $statePath=Join-Path $bindingDirectory 'process.json'
    if(Test-Path -LiteralPath $statePath){$old=Get-Content -LiteralPath $statePath -Raw | ConvertFrom-Json}
    elseif($bindingDirectory -eq $agentteamDirectory){$old=@{device_id=$agentteamDevice;server_url=$agentteamServer}}
    else{return}
    # Stop and wait for the supervisor before taking the executor snapshot.
    if($old.worker_pid -and $old.worker_started){
      $live=Get-Process -Id ([int]$old.worker_pid) -ErrorAction SilentlyContinue
      if($live -and $live.StartTime.ToUniversalTime().Ticks.ToString() -eq $old.worker_started){
        $entry=Get-CimInstance Win32_Process -Filter ('ProcessId='+$live.Id) -ErrorAction Stop
        if($live.ProcessName -ne 'powershell' -or $entry.CommandLine.IndexOf($bindingDirectory,[StringComparison]::OrdinalIgnoreCase) -lt 0){throw '@@binding.a2bae356eb@@'}
        Stop-Process -Id $live.Id -ErrorAction Stop
        if(-not $live.WaitForExit(5000)){throw '@@binding.519928d004@@'}
      }
    }
    if(-not $old.device_id -or -not $old.server_url){return}
    $idPattern='"?--environment-id"?(?:=|\s+)"?'+[regex]::Escape([string]$old.device_id)+'(?=["\s]|$)'
    # Match direct registration and the saved legacy loopback endpoint.
    $remotePatterns=@([string]$old.server_url)
    if($old.registration_url -and $old.registration_url -ne $old.server_url){$remotePatterns+=[string]$old.registration_url}
    # Includes a child created just before its supervisor was stopped and old foreground executors.
    $entries=@(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
      $processCommand=$_.CommandLine
      $processCommand -match '(?:^|\s)"?exec-server"?(?=\s|$)' -and $processCommand -match $idPattern -and @($remotePatterns | Where-Object {
        $remote=$_
        $remote -and $processCommand -match ('"?--remote"?(?:=|\s+)"?'+[regex]::Escape($remote)+'(?=["\s]|$)')
      }).Count -gt 0
    })
    foreach($entry in $entries){
      $live=Get-Process -Id $entry.ProcessId -ErrorAction SilentlyContinue
      if($live -and [Math]::Abs(($live.StartTime.ToUniversalTime()-$entry.CreationDate.ToUniversalTime()).TotalSeconds) -lt 1){
        Stop-Process -Id $live.Id -ErrorAction Stop
        if(-not $live.WaitForExit(5000)){throw '@@binding.4c5ea5f95f@@'}
      }
    }
    if($bindingDirectory -ne $agentteamDirectory){
      # Restore original Codex entries before a different binding installs its launcher.
      if(Test-Path -LiteralPath (Join-Path $bindingDirectory 'shortcuts.json')){
        $oldWorker=Get-ChildItem -LiteralPath $bindingDirectory -Filter 'worker-*.ps1' -File | Sort-Object LastWriteTime -Descending | Select-Object -First 1
        if(-not $oldWorker){throw '@@binding.f5d67fa2e0@@'}
        $restore=New-Object Diagnostics.ProcessStartInfo
        $restore.FileName=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
        $restore.Arguments='-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "'+$oldWorker.FullName+'" -RestoreShortcuts'
        $restore.UseShellExecute=$false;$restore.CreateNoWindow=$true
        $restoreProcess=[Diagnostics.Process]::Start($restore)
        try{$restoreProcess.WaitForExit();if($restoreProcess.ExitCode -ne 0){throw '@@binding.7bb9301f7a@@'}}
        finally{$restoreProcess.Dispose()}
      }
      $oldRun='AgentTeam-'+[BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($bindingDirectory.ToLowerInvariant()))).Replace('-','').Substring(0,16)
      Remove-ItemProperty -LiteralPath 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name $oldRun -ErrorAction SilentlyContinue
      Remove-Item -LiteralPath (Join-Path $bindingDirectory 'resume.json') -Force -ErrorAction SilentlyContinue
      Remove-Item -LiteralPath (Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) ($oldRun+'.lnk')) -Force -ErrorAction SilentlyContinue
    }
  }
  foreach($recordFile in @(Get-ChildItem -LiteralPath (Join-Path $agentteamOwnerRoot 'exec-server') -Filter 'process.json' -Recurse -File -ErrorAction SilentlyContinue)){
    Stop-AgentTeamBinding $recordFile.DirectoryName
  }
  Stop-AgentTeamBinding $agentteamDirectory
  # Always include a BOM: Windows PowerShell 5.1 reads the background files.
  $agentteamUTF8 = New-Object Text.UTF8Encoding($true)
  [IO.File]::WriteAllText(($agentteamOwnerFile+'.tmp'), (@{directory=$agentteamDirectory;device=$agentteamDevice;server=$agentteamServer} | ConvertTo-Json -Compress), $agentteamUTF8)
  Move-Item -LiteralPath ($agentteamOwnerFile+'.tmp') -Destination $agentteamOwnerFile -Force
  $agentteamStateFile = Join-Path $agentteamDirectory 'process.json'
  $agentteamStart = New-Object Diagnostics.ProcessStartInfo
  # Static code only. Using -File avoids Windows' command-line length limit.
  [IO.File]::WriteAllText((Join-Path $agentteamDirectory 'launch.js'), [string]$agentteamBundle.launcher, [Text.Encoding]::ASCII)
  $agentteamWorkerFile = Join-Path $agentteamDirectory 'worker-0.3.4.ps1'
  [IO.File]::WriteAllText($agentteamWorkerFile, [string]$agentteamBundle.worker, $agentteamUTF8)
  [IO.File]::WriteAllText((Join-Path $agentteamDirectory 'shared-desktop.ps1'), [string]$agentteamBundle.desktop, $agentteamUTF8)
  $agentteamStart.FileName = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
  $agentteamStart.Arguments = '-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + $agentteamWorkerFile + '"'
  $agentteamCA = ''
  if($agentteamConfig.caFile){$agentteamCA=(Get-Item -LiteralPath $agentteamConfig.caFile -ErrorAction Stop).FullName}
  $agentteamPayload = @{ca_file=$agentteamCA;registration_mode=$agentteamAuthMode;codex=$agentteamCodex;home=[string]$agentteamConfig.codexHome;server=$agentteamServer;device=$agentteamDevice;directory=$agentteamDirectory;auto_reconnect=[bool]$agentteamConfig.autoReconnect;token=[string]$agentteamConfig.token} | ConvertTo-Json -Compress
  # PowerShell can pass on the caller's output pipes even with redirected
  # child streams. Detach and pass an encrypted, memory-only payload.
  if ([Console]::IsOutputRedirected -or [Console]::IsErrorRedirected) {
    Add-Type -AssemblyName System.Security
    $mapName='Local\AgentTeam-bind-'+[Guid]::NewGuid().ToString('N')
    $bytes=[Text.Encoding]::UTF8.GetBytes($agentteamPayload)
    try {
      $cipher=[Security.Cryptography.ProtectedData]::Protect($bytes,$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
    } finally { [Array]::Clear($bytes,0,$bytes.Length) }
    $agentteamBootstrapMap=[IO.MemoryMappedFiles.MemoryMappedFile]::CreateNew($mapName,4+$cipher.Length)
    $writer=[IO.BinaryWriter]::new($agentteamBootstrapMap.CreateViewStream())
    try { $writer.Write([int]$cipher.Length);$writer.Write([byte[]]$cipher) } finally { $writer.Dispose() }
    $arguments='-WindowStyle Hidden '+$agentteamStart.Arguments+' -BootstrapMap '+$mapName
    $agentteamBackground=Start-Process -FilePath $agentteamStart.FileName -ArgumentList $arguments -WindowStyle Hidden -PassThru -ErrorAction Stop
  } else {
    $agentteamStart.UseShellExecute = $false
    $agentteamStart.CreateNoWindow = $true
    $agentteamStart.RedirectStandardInput = $true
    $agentteamStart.RedirectStandardOutput = $true
    $agentteamStart.RedirectStandardError = $true
    $agentteamBackground = New-Object Diagnostics.Process
    $agentteamBackground.StartInfo = $agentteamStart
    if (-not $agentteamBackground.Start()) { throw '@@binding.96754c7386@@' }
    $agentteamBackground.StandardInput.WriteLine($agentteamPayload)
    $agentteamBackground.StandardInput.Close()
  }
  $agentteamReady = $null

  for ($agentteamTry=0; $agentteamTry -lt 450; $agentteamTry++) {
    Start-Sleep -Milliseconds 100
    if (Test-Path -LiteralPath $agentteamStateFile) {
      try { $agentteamCurrent = Get-Content -LiteralPath $agentteamStateFile -Raw | ConvertFrom-Json } catch { continue }
      if ($agentteamCurrent.worker_pid -eq $agentteamBackground.Id) {
        $agentteamReady = $agentteamCurrent
        if ($agentteamCurrent.phase -in @('running','failed','revoked')) { break }
      }
    }
    if ($agentteamBackground.HasExited) { break }
  }
  if (-not $agentteamReady -or $agentteamReady.phase -ne 'running') {
    $agentteamFailure = '@@binding.386948eccb@@'
    switch ($agentteamReady.code) {
      'SERVER_UNREACHABLE' { $agentteamFailure = '@@binding.d329d25382@@ AgentTeam。@@binding.4cf0fe8b16@@' }
      'CODEX_INSTALLATION_UNAVAILABLE' { $agentteamFailure = '@@binding.f211fb08df@@' }
      'DESKTOP_RESTART_REQUIRES_SHARED_LAUNCH' { $agentteamFailure = 'Codex @@binding.fb0547b31e@@' }
      'DEVICE_REVOKED' { $agentteamFailure = '@@binding.ec9c8bec0b@@' }
    }
    if ($agentteamReady.error) { $agentteamFailure += ' ' + $agentteamReady.error }
    elseif (-not $agentteamBootstrapMap -and $agentteamBackground.HasExited) {
      $agentteamWorkerError = $agentteamBackground.StandardError.ReadToEnd().Replace([string]$agentteamConfig.token, '[REDACTED]').Trim()
      if ($agentteamWorkerError.Length -gt 2000) { $agentteamWorkerError = $agentteamWorkerError.Substring(0,2000) }
      if ($agentteamWorkerError) { $agentteamFailure += ' ' + $agentteamWorkerError }
    }
    $agentteamBackground.Dispose()
    throw ($agentteamFailure + ' @@binding.e7a80b8f6b@@ ' + (Join-Path $agentteamDirectory 'executor.log'))
  }
  $agentteamBackground.Dispose()
} finally {
  if ($agentteamBootstrapMap) { $agentteamBootstrapMap.Dispose() }
  if ($agentteamLocked) { $agentteamMutex.ReleaseMutex() }
  $agentteamMutex.Dispose()
}

if($agentteamConfig.recovery -eq $true){
  Confirm-AgentTeamRecovery $agentteamServer $agentteamDevice ([string]$agentteamConfig.token) $agentteamVersion (Join-Path $agentteamDirectory 'executor.log')
}
