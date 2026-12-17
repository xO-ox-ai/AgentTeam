param($agentteamConfig,$agentteamBundle)
$ErrorActionPreference='Stop'
$agentteamBindingScript=[string]$agentteamBundle.setup
try { & ([scriptblock]::Create($agentteamBindingScript)) $agentteamConfig $agentteamBundle }
catch {
 $agentteamRequired=$_.Exception
 if(-not $agentteamRequired.Data['AgentTeam.PackageFamily']){throw}
 $agentteamFamily=[string]$agentteamRequired.Data['AgentTeam.PackageFamily']
 $agentteamTemporary=Join-Path ([IO.Path]::GetTempPath()) ('AgentTeam-package-'+[Guid]::NewGuid().ToString('N'))
 New-Item -ItemType Directory -Path $agentteamTemporary -ErrorAction Stop | Out-Null
 try {
 $agentteamACL=New-Object Security.AccessControl.DirectorySecurity
 $agentteamSID=[Security.Principal.WindowsIdentity]::GetCurrent().User
 $agentteamACL.SetAccessRuleProtection($true,$false);$agentteamACL.SetOwner($agentteamSID)
 foreach($agentteamWho in @($agentteamSID,(New-Object Security.Principal.SecurityIdentifier('S-1-5-18')))){
  $agentteamRule=New-Object Security.AccessControl.FileSystemAccessRule($agentteamWho,'FullControl','ContainerInherit,ObjectInherit','None','Allow');$agentteamACL.AddAccessRule($agentteamRule)
 }
 # Avoid inheriting an incompatible Security module through PSModulePath.
 if($PSVersionTable.PSVersion.Major -ge 6){[IO.FileSystemAclExtensions]::SetAccessControl((New-Object IO.DirectoryInfo($agentteamTemporary)),$agentteamACL)}
 else{[IO.Directory]::SetAccessControl($agentteamTemporary,$agentteamACL)}
 $agentteamEncrypted=Join-Path $agentteamTemporary 'bootstrap.dpapi'
 $agentteamResult=Join-Path $agentteamTemporary 'result.json'
  Add-Type -AssemblyName System.Security
  $agentteamBytes=[Text.Encoding]::UTF8.GetBytes((@{script=$agentteamBindingScript;config=$agentteamConfig;bundle=@{launcher=$agentteamBundle.launcher;worker=$agentteamBundle.worker;desktop=$agentteamBundle.desktop};family=$agentteamFamily} | ConvertTo-Json -Compress))
  try{[IO.File]::WriteAllBytes($agentteamEncrypted,[Security.Cryptography.ProtectedData]::Protect($agentteamBytes,$null,[Security.Cryptography.DataProtectionScope]::CurrentUser))}finally{[Array]::Clear($agentteamBytes,0,$agentteamBytes.Length)}
  # The encoded command contains only a random file path and public package metadata; no bearer.
  $agentteamBootstrap=@'
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Security
$encrypted=__ENCRYPTED__
$result=__RESULT__
$data=$null
try {
 $bytes=[Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($encrypted),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
 try{$data=[Text.Encoding]::UTF8.GetString($bytes) | ConvertFrom-Json}finally{[Array]::Clear($bytes,0,$bytes.Length)}
 Remove-Item -LiteralPath $encrypted -Force
 $env:AGENTTEAM_PACKAGE_FAMILY=[string]$data.family
 & ([scriptblock]::Create([string]$data.script)) $data.config $data.bundle
 $outcome=@{ok=$true}
} catch {
 $message=$_.Exception.Message
 if($data -and $data.config.token){$message=$message.Replace([string]$data.config.token,'[REDACTED]')}
 $outcome=@{ok=$false;error=$message}
}
[IO.File]::WriteAllText(($result+'.tmp'),($outcome | ConvertTo-Json -Compress),(New-Object Text.UTF8Encoding($true)))
Move-Item -LiteralPath ($result+'.tmp') -Destination $result -Force
'@
  $agentteamBootstrap=$agentteamBootstrap.Replace('__ENCRYPTED__',("'"+$agentteamEncrypted.Replace("'","''")+"'")).Replace('__RESULT__',("'"+$agentteamResult.Replace("'","''")+"'"))
  $agentteamEncoded=[Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($agentteamBootstrap))
  $launcher=Join-Path $agentteamTemporary 'launch.js'
  [IO.File]::WriteAllText($launcher,[string]$agentteamBundle.launcher,[Text.Encoding]::ASCII)
  $hostPath=Join-Path $env:SystemRoot 'System32\wscript.exe'
  Invoke-CommandInDesktopPackage -PackageFamilyName $agentteamFamily -AppId 'App' -Command $hostPath -Args ('//B //NoLogo "'+$launcher+'" -EncodedCommand '+$agentteamEncoded) -PreventBreakaway -ErrorAction Stop | Out-Null
  $agentteamTimeout=120
  if($agentteamConfig.recovery -eq $true){$agentteamTimeout=150}
  $agentteamDeadline=(Get-Date).AddSeconds($agentteamTimeout)
  while(-not (Test-Path -LiteralPath $agentteamResult)){
   if((Get-Date) -ge $agentteamDeadline){throw ('@@binding.515100e5c5@@ '+$agentteamTimeout+' @@binding.775c3ac650@@')}
   Start-Sleep -Milliseconds 200
  }
  $agentteamOutcome=Get-Content -LiteralPath $agentteamResult -Raw | ConvertFrom-Json
  if(-not $agentteamOutcome.ok){throw ('@@binding.c824efcae8@@'+$agentteamOutcome.error)}

 } finally {
  foreach($name in @('bootstrap.dpapi','launch.js','result.json','result.json.tmp')){Remove-Item -LiteralPath (Join-Path $agentteamTemporary $name) -Force -ErrorAction SilentlyContinue}
  if(Test-Path -LiteralPath $agentteamTemporary){[IO.Directory]::Delete($agentteamTemporary,$false)}
 }
}

# An auto-reconnecting Store binding needs one watcher outside the package.
# It holds no account credentials and exits with this worker.
if($agentteamConfig.autoReconnect -eq $true -and [string]$agentteamConfig.device -match '^[A-Za-z0-9_-]{1,128}$'){
 try{
  $watchHash=[BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes([string]$agentteamConfig.server))).Replace('-','').Substring(0,16)
  $watchDirectory=Join-Path $env:LOCALAPPDATA ('AgentTeam\exec-server\'+$watchHash+'\'+$agentteamConfig.device)
  $watchState=Get-Content -LiteralPath (Join-Path $watchDirectory 'process.json') -Raw | ConvertFrom-Json
  if($watchState.codex_path -match '\\OpenAI\.Codex_' -and $watchState.device_id -eq $agentteamConfig.device -and $watchState.auto_reconnect){
   $watchArgs='//B //NoLogo "'+(Join-Path $watchDirectory 'launch.js')+'" worker-0.3.4.ps1 -WatchStore'
   Start-Process -FilePath (Join-Path $env:SystemRoot 'System32\wscript.exe') -ArgumentList $watchArgs -WindowStyle Hidden -ErrorAction Stop
  }
 }catch{Write-Warning 'Store update check unavailable. Use the Codex shortcut if needed.'}
}
