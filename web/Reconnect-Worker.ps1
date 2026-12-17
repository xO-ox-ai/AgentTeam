[CmdletBinding()]
param([switch]$Resume,[switch]$OpenDesktop,[switch]$WatchStore,[switch]$Disable,[switch]$RestoreShortcuts,[string]$BootstrapMap)
function Start-LegacyRegistry([string]$server,[string]$device,[string]$credential){
 Add-Type -AssemblyName System.Net.Http
 if(-not ('AgentTeamLegacyRegistry' -as [type])){
 Add-Type -ReferencedAssemblies 'System.Net.Http' -TypeDefinition @'
// Each accepted socket is intentionally handled independently.
#pragma warning disable 4014
using System;
using System.IO;
using System.Net;
using System.Net.Sockets;
using System.Net.Http;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
public sealed class AgentTeamLegacyRegistry : IDisposable {
 readonly TcpListener listener;
 readonly HttpClient http;
 readonly string target, path, credential;
 readonly CancellationTokenSource stopped = new CancellationTokenSource();
 readonly SemaphoreSlim capacity = new SemaphoreSlim(4);
 public string Address { get; private set; }
 public AgentTeamLegacyRegistry(string server, string device, string secret) {
  var uri=new Uri(server);
  if(uri.Scheme!="http" && uri.Scheme!="https")throw new ArgumentException("Unsupported registry URL");
  target=server.TrimEnd('/');path="/cloud/environment/"+Uri.EscapeDataString(device)+"/";credential=secret;
  http=new HttpClient(new HttpClientHandler{AllowAutoRedirect=false});http.Timeout=TimeSpan.FromSeconds(25);
  listener=new TcpListener(IPAddress.Loopback,0);listener.Start(8);
  Address="http://127.0.0.1:"+((IPEndPoint)listener.LocalEndpoint).Port;
  Task.Run((Func<Task>)Accept);
 }
 async Task Accept(){
  try {while(!stopped.IsCancellationRequested){
   await capacity.WaitAsync(stopped.Token);
   TcpClient client=null;
   try{client=await listener.AcceptTcpClientAsync();}catch{capacity.Release();throw;}
   var accepted=client;
   Task.Run(async delegate {try{await Serve(accepted);}finally{accepted.Close();capacity.Release();}});
  }}catch{}
 }
 async Task Serve(TcpClient client){
  using(client)using(var deadline=CancellationTokenSource.CreateLinkedTokenSource(stopped.Token)){
   deadline.CancelAfter(TimeSpan.FromSeconds(30));deadline.Token.Register(delegate {client.Close();});var stream=client.GetStream();
   try{
    var header=new MemoryStream();var single=new byte[1];int tail=0;
    while(header.Length<16384){
     if(await stream.ReadAsync(single,0,1,deadline.Token)==0)return;
     header.WriteByte(single[0]);tail=(tail<<8)|single[0];if(tail==0x0d0a0d0a)break;
    }
    if(tail!=0x0d0a0d0a){await Reply(stream,431,"{}",deadline.Token);return;}
    var lines=Encoding.ASCII.GetString(header.ToArray()).Split(new[]{"\r\n"},StringSplitOptions.None);
    var request=lines[0].Split(' ');string authorization="",contentType="application/json";int length=0;bool hasLength=false,invalid=false;
    foreach(var line in lines){var colon=line.IndexOf(':');if(colon<0)continue;var key=line.Substring(0,colon).ToLowerInvariant();var value=line.Substring(colon+1).Trim();
     if(key=="authorization"){if(authorization!="")invalid=true;authorization=value;}
     if(key=="content-type")contentType=value;
     if(key=="transfer-encoding")invalid=true;
     if(key=="content-length"){if(hasLength || !int.TryParse(value,out length))invalid=true;hasLength=true;}
    }
    if(invalid || length<0 || length>65536 || request.Length!=3){await Reply(stream,400,"{}",deadline.Token);return;}
    // Only registration for this bound device; never a general-purpose local proxy.
    if(authorization!="Bearer "+credential){await Reply(stream,401,"{}",deadline.Token);return;}
    var route=request[1];if((request[0]!="POST" && request[0]!="GET") || !(route==path+"register" || route==path+"validate" || route==path+"status")){
     await Reply(stream,403,"{}",deadline.Token);return;
    }
    var body=new byte[length];int offset=0;
    while(offset<length){int count=await stream.ReadAsync(body,offset,length-offset,deadline.Token);if(count==0)return;offset+=count;}
    using(var outbound=new HttpRequestMessage(new HttpMethod(request[0]),target+route)){
     outbound.Headers.TryAddWithoutValidation("Authorization","Bearer "+credential);
     if(request[0]=="POST"){outbound.Content=new ByteArrayContent(body);outbound.Content.Headers.TryAddWithoutValidation("Content-Type",contentType);}
     using(var response=await http.SendAsync(outbound,HttpCompletionOption.ResponseHeadersRead,deadline.Token)){
      // Registry JSON is small. Reject unexpectedly large responses before buffering.
      var data=new MemoryStream();var buffer=new byte[8192];
      using(var input=await response.Content.ReadAsStreamAsync()){
       int count;while((count=await input.ReadAsync(buffer,0,buffer.Length,deadline.Token))>0){if(data.Length+count>1048576)throw new IOException("Registry response too large");data.Write(buffer,0,count);}
      }
      await ReplyBytes(stream,(int)response.StatusCode,data.ToArray(),deadline.Token);
     }
    }
   }catch{try{Reply(stream,502,"{\"code\":\"LEGACY_REGISTRY_UNREACHABLE\"}",deadline.Token).GetAwaiter().GetResult();}catch{}}
  }
 }
 static Task Reply(Stream stream,int status,string body,CancellationToken cancel){return ReplyBytes(stream,status,Encoding.UTF8.GetBytes(body),cancel);}
 static async Task ReplyBytes(Stream stream,int status,byte[] body,CancellationToken cancel){
  var head=Encoding.ASCII.GetBytes("HTTP/1.1 "+status+" Registry\r\nContent-Type: application/json\r\nContent-Length: "+body.Length+"\r\nConnection: close\r\n\r\n");
  await stream.WriteAsync(head,0,head.Length,cancel);await stream.WriteAsync(body,0,body.Length,cancel);
 }
 public void Dispose(){stopped.Cancel();listener.Stop();http.Dispose();}
}
'@
 }
 return New-Object AgentTeamLegacyRegistry($server,$device,$credential)
}


$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Security
$directory=$PSScriptRoot
$configFile=Join-Path $directory 'resume.json'
$stateFile=Join-Path $directory 'process.json'
$logFile=Join-Path $directory 'executor.log'
$workerFile=$PSCommandPath
$runName='AgentTeam-'+[BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($directory.ToLowerInvariant()))).Replace('-','').Substring(0,16)
$runKey='HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$shortcutFile=Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) ($runName+'.lnk')
$legacyRegistry=$null;$child=$null;$token='';$record=@{};$payload=$null
$ownerRoot=Join-Path $env:LOCALAPPDATA 'AgentTeam';$ownerFile=Join-Path $ownerRoot 'active-connection.json'
$enrollmentHash=[BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($ownerRoot.ToLowerInvariant()))).Replace('-','').Substring(0,16)
function Write-Log([string]$line){
 if($token){$line=$line.Replace($token,'[REDACTED]')};if($line.Length -gt 16384){$line=$line.Substring(0,16384)}
 if((Test-Path -LiteralPath $logFile) -and (Get-Item -LiteralPath $logFile).Length -gt 5242880){Move-Item -LiteralPath $logFile -Destination ($logFile+'.1') -Force}
 Add-Content -LiteralPath $logFile -Value ((Get-Date -Format o)+' '+$line) -Encoding UTF8
}
function Save-State{$record | ConvertTo-Json -Compress | Set-Content -LiteralPath ($stateFile+'.tmp') -Encoding UTF8;Move-Item -LiteralPath ($stateFile+'.tmp') -Destination $stateFile -Force}
function Quote-Argument([string]$value){return '"'+[regex]::Replace([regex]::Replace($value,'(\\*)"','$1$1\"'),'(\\+)$','$1$1')+'"'}
# Include pairing request
function Invoke-Shared([bool]$reconnect,[bool]$open,[bool]$cliOnly=$false){
 $sharedArguments=@{CodexPath=$payload.codex};if($reconnect){$sharedArguments.ReconnectOnly=$true};if($open){$sharedArguments.StartIfClosed=$true}
 if($cliOnly){$sharedArguments.PrepareOnly=$true}
 & (Join-Path $directory 'shared-desktop.ps1') @sharedArguments *>&1 | ForEach-Object{Write-Log $_.ToString()}
}
function Invoke-AgentTeamProbe([string]$file,[string[]]$probeArguments){
 $process=$null
 try{
  $start=New-Object Diagnostics.ProcessStartInfo
  $start.FileName=$file;$start.Arguments=($probeArguments | ForEach-Object{Quote-Argument $_}) -join ' '
  if([IO.Path]::GetExtension($file) -in @('.cmd','.bat')){$start.FileName=$env:ComSpec;$start.Arguments='/d /s /c "'+(Quote-Argument $file)+' '+$start.Arguments+'"'}
  elseif([IO.Path]::GetExtension($file) -eq '.ps1'){$start.FileName=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe';$start.Arguments='-NoProfile -NonInteractive -ExecutionPolicy Bypass -File '+(Quote-Argument $file)+' '+$start.Arguments}
  $start.WorkingDirectory=Split-Path $file -Parent;$start.UseShellExecute=$false;$start.CreateNoWindow=$true;$start.RedirectStandardOutput=$true;$start.RedirectStandardError=$true
  $process=New-Object Diagnostics.Process;$process.StartInfo=$start
  if(-not $process.Start()){throw '@@binding.bf2e8f3c4a@@'}
  $stdout=$process.StandardOutput.ReadToEndAsync();$stderr=$process.StandardError.ReadToEndAsync()
  if(-not $process.WaitForExit(10000)){if(-not $process.HasExited){$process.Kill()};throw '@@binding.3bb0658714@@'}
  $text=$stdout.GetAwaiter().GetResult()+[Environment]::NewLine+$stderr.GetAwaiter().GetResult()
  return @{ok=($process.ExitCode -eq 0);text=$text;code=$process.ExitCode;reason=('@@binding.0a67f363af@@ '+$process.ExitCode)}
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
function Test-RegistrationMode{
 # Recheck once per resolved installation, including after a package update or login.
 $version=Invoke-AgentTeamProbe $payload.codex @('--version')
 if(-not $version.ok -or $version.text -notmatch '(?m)^codex-cli (?!0\.0\.0\b)\d+\.\d+\.\d+(?:-[a-z0-9.]+)?\s*$'){
  throw '@@binding.3bf17552b6@@'
 }
 $help=Invoke-AgentTeamProbe $payload.codex @('exec-server','--help')
 if(-not $help.ok -or $help.text -notmatch '--remote' -or $help.text -notmatch '--environment-id'){throw '@@binding.f47214d01a@@'}
 $mode='stdin'
 if($help.text -notmatch '--registration-bearer-stdin'){
  if($version.text.Trim() -notmatch '^codex-cli (?:0\.159\.2|0\.161\.0)(?:\s|$)' -or $help.text -notmatch '--environment-id'){throw '@@binding.1c6d3b86af@@'}
  $mode='legacy-loopback'
 }
 $payload | Add-Member -NotePropertyName registration_mode -NotePropertyValue $mode -Force
 $script:registrationCheckedPath=$payload.codex
}
function Resolve-SelectedCodex{
 # Older bindings omitted the family. Recover it only from the selected official package path.
 if(-not $payload.package_family -and $payload.codex -match '\\app\\resources\\codex\.exe$'){
  $installation=Split-Path (Split-Path (Split-Path $payload.codex -Parent) -Parent) -Parent
  if((Split-Path $installation -Leaf) -match '^OpenAI\.Codex_[0-9.]+_(?:x64|x86|arm64|neutral)__2p2nqsd0c76g0$'){
   $registered=Get-AppxPackage -Name 'OpenAI.Codex' | Where-Object{$_.PackageFamilyName -eq 'OpenAI.Codex_2p2nqsd0c76g0' -and (Split-Path $_.InstallLocation -Parent) -eq (Split-Path $installation -Parent)}
   if($registered){$payload | Add-Member -NotePropertyName package_family -NotePropertyValue 'OpenAI.Codex_2p2nqsd0c76g0' -Force}
  }
 }
 # Store updates can leave the old executable present while the desktop uses a new version.
 if($payload.package_family){$candidate=Get-AppxPackage | Where-Object{$_.PackageFamilyName -eq $payload.package_family} | Sort-Object {[version]$_.Version} -Descending | ForEach-Object{Join-Path $_.InstallLocation 'app\resources\codex.exe'} | Where-Object{Test-Path -LiteralPath $_ -PathType Leaf} | Select-Object -First 1;if($candidate){$payload.codex=$candidate}}
 if(Test-Path -LiteralPath $payload.codex -PathType Leaf){if($script:registrationCheckedPath -ne $payload.codex){Test-RegistrationMode};return}
 throw '@@binding.09da96bb90@@'
}
function Owns-Connection{
 try{$owner=Get-Content -LiteralPath $ownerFile -Raw | ConvertFrom-Json;return ($owner.directory -eq $directory -and $owner.device -eq $payload.device -and $owner.server -eq $payload.server)}catch{return $false}
}
function Test-DesktopIdentity{
 $shared=Join-Path $env:LOCALAPPDATA 'AgentTeam\app-server.json';if(-not (Test-Path -LiteralPath $shared)){return $false}
 try{$saved=Get-Content -LiteralPath $shared -Raw | ConvertFrom-Json
  if($saved.codex_path -ne $payload.codex){return $false}
  if($saved.cli_only){
   $runtime=Get-Process -Id $saved.app_server_pid -ErrorAction Stop
   return ($runtime.Path -eq $saved.codex_path -and $runtime.StartTime.ToUniversalTime().Ticks.ToString() -eq $saved.app_server_started)
  }
  $base=Split-Path (Split-Path $payload.codex -Parent) -Parent;$paths=@((Join-Path $base 'Codex.exe'),(Join-Path $base 'ChatGPT.exe'))
  $snapshot=@(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object{$_.ExecutablePath -and $paths -contains $_.ExecutablePath});$ids=@{};foreach($p in $snapshot){$ids[[int]$p.ProcessId]=$true}
  $roots=@($snapshot | Where-Object{-not $ids.ContainsKey([int]$_.ParentProcessId)})
  if($roots.Count -eq 0){return $false}
  if($roots.Count -ne 1 -or [int]$roots[0].ProcessId -ne [int]$saved.desktop_pid){return $false}
  $live=Get-Process -Id $saved.desktop_pid -ErrorAction Stop
  $runtime=Get-Process -Id $saved.app_server_pid -ErrorAction Stop
  return ($saved.desktop_started -and $live.StartTime.ToUniversalTime().Ticks.ToString() -eq $saved.desktop_started -and $runtime.Path -eq $saved.codex_path -and $runtime.StartTime.ToUniversalTime().Ticks.ToString() -eq $saved.app_server_started)
 }catch{return $false}
}
function Test-SharedDesktopExited{
 $file=Join-Path $ownerRoot 'app-server.json'
 if(-not (Test-Path -LiteralPath $file)){return $false}
 try{
  $saved=Get-Content -LiteralPath $file -Raw | ConvertFrom-Json
  if(-not $saved.desktop_pid -or -not $saved.desktop_started){return $false}
  $desktop=Get-Process -Id ([int]$saved.desktop_pid) -ErrorAction SilentlyContinue
  return (-not $desktop -or $desktop.StartTime.ToUniversalTime().Ticks.ToString() -ne $saved.desktop_started)
 }catch{return $false}
}
function Test-StandaloneRuntime{
 try{
  $metadata=Get-Content -LiteralPath (Join-Path $ownerRoot 'app-server.json') -Raw -ErrorAction Stop | ConvertFrom-Json
  return ($metadata.cli_only -eq $true -and $metadata.codex_path -eq $payload.codex -and -not $metadata.desktop_pid)
 }catch{return $false}
}
function Restore-StandaloneRuntime{
 # Serialize recovery with enrollment. Recheck both ownership and mode while holding the lock.
 $taken=$false
 try{
  try{$taken=$enrollmentMutex.WaitOne(0)}catch [Threading.AbandonedMutexException]{$taken=$true}
  if(-not $taken -or -not (Owns-Connection) -or -not (Test-StandaloneRuntime)){return $false}
  if(-not (Test-DesktopIdentity)){Invoke-Shared $true $false $true}
  return (Test-DesktopIdentity)
 }catch{Write-Log $_.Exception.Message;return $false}
 finally{if($taken){$enrollmentMutex.ReleaseMutex()}}
}
function Stop-StaleSharedRuntime([switch]$ReleaseCLI){
 # Share the launcher's gate; never stop a replacement runtime or a live shared desktop.
 $gate=New-Object Threading.Mutex($false,('Local\AgentTeam-Desktop-'+$enrollmentHash));$held=$false
 try{
  try{$held=$gate.WaitOne(0)}catch [Threading.AbandonedMutexException]{$held=$true}
  if(-not $held -or -not (Owns-Connection)){return}
  $file=Join-Path $ownerRoot 'app-server.json'
  if(-not (Test-Path -LiteralPath $file)){return}
  $saved=Get-Content -LiteralPath $file -Raw | ConvertFrom-Json
  if(-not $saved.app_server_pid -or -not $saved.app_server_started){return}
  if($saved.cli_only){
   if(-not $ReleaseCLI -or $saved.desktop_pid -or $saved.codex_path -ne $payload.codex){return}
  }else{
   if(-not $saved.desktop_pid -or -not $saved.desktop_started){return}
   $desktop=Get-Process -Id ([int]$saved.desktop_pid) -ErrorAction SilentlyContinue
   if($desktop -and $desktop.StartTime.ToUniversalTime().Ticks.ToString() -eq $saved.desktop_started){return}
  }
  $runtime=Get-Process -Id ([int]$saved.app_server_pid) -ErrorAction SilentlyContinue
  if(-not $runtime -or $runtime.StartTime.ToUniversalTime().Ticks.ToString() -ne $saved.app_server_started -or $runtime.Path -ne $saved.codex_path){return}
  $url=[Uri]$saved.url
  if(-not $url.IsLoopback -or $url.Scheme -ne 'ws' -or $url.Port -lt 1024){return}
  $entry=Get-CimInstance Win32_Process -Filter ('ProcessId='+$runtime.Id) -ErrorAction Stop
  $listen=$url.GetLeftPart([UriPartial]::Authority)
  if($entry.ExecutablePath -ne $saved.codex_path -or $entry.CommandLine -notmatch ('(?:^|\s)"?app-server"?\s+"?--listen"?\s+"?'+[regex]::Escape($listen)+'(?=["\s]|$)')){return}
  # Capture descendants before the parent exits; verify every PID again before stopping it.
  $snapshot=@()
  if(-not $saved.cli_only){$snapshot=@(Get-CimInstance Win32_Process -ErrorAction Stop)}
  $ids=@{};$ids[$runtime.Id]=$true
  do{
   $added=$false
   foreach($item in $snapshot){
    if($ids.ContainsKey([int]$item.ParentProcessId) -and -not $ids.ContainsKey([int]$item.ProcessId) -and
       $item.CreationDate -ge $entry.CreationDate){$ids[[int]$item.ProcessId]=$true;$added=$true}
   }
  }while($added)
  $runtime.Kill();if(-not $runtime.WaitForExit(5000)){throw '@@binding.c4f94e2638@@'}
  if($saved.cli_only){
   # A standalone binary may live next to unrelated tools. Do not stop its descendants.
   Write-Log ('Released standalone app-server; PID='+$runtime.Id)
   return
  }
  $base=Split-Path (Split-Path $saved.codex_path -Parent) -Parent
  foreach($item in $snapshot){
   if(-not $ids.ContainsKey([int]$item.ProcessId) -or -not $item.ExecutablePath -or
      -not $item.ExecutablePath.StartsWith($base+'\',[StringComparison]::OrdinalIgnoreCase)){continue}
   $live=Get-Process -Id $item.ProcessId -ErrorAction SilentlyContinue
   if($live -and $live.Path -eq $item.ExecutablePath -and
      [Math]::Abs(($live.StartTime.ToUniversalTime()-$item.CreationDate.ToUniversalTime()).TotalSeconds) -lt 1){
    $live.Kill();$null=$live.WaitForExit(5000)
   }
  }
  Write-Log ('Released stale shared app-server; PID='+$runtime.Id)
 }finally{if($held){$gate.ReleaseMutex()};$gate.Dispose()}
}
function Test-WorkerStop{
 if(Test-SharedDesktopExited){$record.phase='stopped';$record.code='DESKTOP_EXITED';return $true}
 return $false
}
function Wait-WorkerDelay([double]$seconds){
 $until=[DateTime]::UtcNow.AddSeconds($seconds)
 while([DateTime]::UtcNow -lt $until){
  if(Test-WorkerStop){return}
  Start-Sleep -Milliseconds 250
 }
}
function Secure-Directory{
 $sid=[Security.Principal.WindowsIdentity]::GetCurrent().User;$acl=New-Object Security.AccessControl.DirectorySecurity
 $acl.SetAccessRuleProtection($true,$false);$acl.SetOwner($sid)
 foreach($who in @($sid,(New-Object Security.Principal.SecurityIdentifier('S-1-5-18')))){$rule=New-Object Security.AccessControl.FileSystemAccessRule($who,'FullControl','ContainerInherit,ObjectInherit','None','Allow');$acl.AddAccessRule($rule)}
 [IO.Directory]::SetAccessControl($directory,$acl)
}
function Test-AgentTeamPackagePath([string]$file){
 try { return ((Get-Acl -LiteralPath $file -ErrorAction Stop).Sddl -match 'WIN://SYSAPPID') } catch {}
 try {
  $escaped=$file.Replace("'","''")
  $ps=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
  $aclCommand=[string]::Concat('(Get-Acl -LiteralPath ',[char]39,$escaped,[char]39,' -ErrorAction Stop).Sddl')
  $probe=Invoke-AgentTeamProbe $ps @('-NoProfile','-NonInteractive','-Command',$aclCommand)
  return ($probe.ok -and $probe.text -match 'WIN://SYSAPPID')
 } catch { return $false }
}
function Get-ShortcutFolders([switch]$Primary){
 $folders=@([Environment]::GetFolderPath('DesktopDirectory'),[Environment]::GetFolderPath('Programs'))
 if(-not $Primary){$folders+=(Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar')}
 $folders | Where-Object{$_ -and (Test-Path -LiteralPath $_ -PathType Container)}
}
function Test-ShortcutPath([string]$file){
 if([IO.Path]::GetExtension($file) -ne '.lnk'){return $false}
 $full=[IO.Path]::GetFullPath($file)
 foreach($folder in @(Get-ShortcutFolders)){if($full.StartsWith(([IO.Path]::GetFullPath($folder).TrimEnd('\')+'\'),[StringComparison]::OrdinalIgnoreCase)){return $true}}
 return $false
}
function Get-ResumeArguments {
 return '//B //NoLogo '+(Quote-Argument (Join-Path $directory 'launch.js'))+' '+[IO.Path]::GetFileName($workerFile)+' -Resume -OpenDesktop'
}
# The Store can end the entire package process group during an idle update.
# Watch only this worker's lifetime from the original, unpackaged launcher.
# This code reads redacted process metadata only, never a device credential.
function Get-StoreHandoff([string[]]$lines,[version]$version,[long]$started,[long]$now){
 $line=$lines | Where-Object{$_ -match '^\[windows-updater\] Windows update attempt '} | Select-Object -Last 1
 if(-not $line -or $line.Length -gt 4096){return}
 $fields=@{}
 foreach($part in ($line -split ' ')){
  if($part -match '^([a-zA-Z]+)=(\S+)$'){
   if($fields.ContainsKey($Matches[1])){return}
   $fields[$Matches[1]]=$Matches[2]
  }
 }
 if($fields.outcome -ne 'handoff' -or $fields.trigger -ne 'idle' -or $fields.source -ne 'store' -or
    $fields.family -ne 'OpenAI.Codex_2p2nqsd0c76g0' -or $fields.from -ne $version.ToString() -or
    $fields.handoffAtMs -notmatch '^\d{13}$'){return}
 $stamp=[long]$fields.handoffAtMs
 if($stamp -ge $started -and $stamp -le $now -and $now-$stamp -le 60000){return $stamp}
}
function Test-StoreBinding($before,$after,$desktop){
 return ($before.worker_pid -eq $after.worker_pid -and $before.worker_started -eq $after.worker_started -and
  $before.device_id -eq $after.device_id -and $before.server_url -eq $after.server_url -and
  $after.auto_reconnect -eq $true -and $after.codex_path -eq $before.codex_path -and
  ($after.phase -in @('running','connecting','reconnecting','waiting_shared_desktop') -or
   ($after.phase -eq 'stopped' -and $after.code -eq 'DESKTOP_EXITED')) -and
  $desktop.codex_path -eq $before.codex_path -and -not $desktop.cli_only -and
  $desktop.desktop_pid -eq $before.desktop_pid -and $desktop.desktop_started -eq $before.desktop_started)
}
function Get-NewStoreCodex([string]$parent,[version]$version){
 $registered=Get-AppxPackage -Name 'OpenAI.Codex' -ErrorAction Stop | Where-Object{
  $_.PackageFamilyName -eq 'OpenAI.Codex_2p2nqsd0c76g0' -and $_.Status -eq 'Ok' -and
  [version]$_.Version -gt $version -and $_.InstallLocation -and (Split-Path $_.InstallLocation -Parent) -eq $parent
 } | Sort-Object {[version]$_.Version} -Descending | Select-Object -First 1
 if($registered){
  $candidate=Join-Path $registered.InstallLocation 'app\resources\codex.exe'
  if(Test-Path -LiteralPath $candidate -PathType Leaf){return $candidate}
 }
}
function Wait-StoreUpgrade{
 if(-not (Test-Path -LiteralPath $configFile -PathType Leaf)){return}
 $owner=Get-Content -LiteralPath $ownerFile -Raw | ConvertFrom-Json
 if($owner.directory -ne $directory -or -not $owner.device -or -not $owner.server){return}
 $payload=@{device=$owner.device;server=$owner.server}
 $meta=Join-Path $ownerRoot 'app-server.json'
 $deadline=[DateTime]::UtcNow.AddSeconds(90)
 do{
  if(-not (Owns-Connection) -or -not (Test-Path -LiteralPath $configFile -PathType Leaf)){return}
  $worker=$null
  try{
   $before=Get-Content -LiteralPath $stateFile -Raw | ConvertFrom-Json
   if($before.codex_path -and $before.codex_path -notmatch '\\OpenAI\.Codex_'){return}
   if($before.auto_reconnect -and $before.device_id -eq $owner.device -and $before.server_url -eq $owner.server -and
      $before.phase -in @('running','connecting','reconnecting') -and
      $before.codex_path -match '^(?<parent>.+)\\OpenAI\.Codex_(?<version>(?:\d+\.){3}\d+)_(?:x64|x86|arm64|neutral)__2p2nqsd0c76g0\\app\\resources\\codex\.exe$'){
    $parent=$Matches.parent;$version=[version]$Matches.version
    $desktop=Get-Content -LiteralPath $meta -Raw | ConvertFrom-Json
    if($desktop.cli_only){return}
    $live=Get-Process -Id ([int]$before.worker_pid) -ErrorAction Stop
    if($live.ProcessName -eq 'powershell' -and $live.StartTime.ToUniversalTime().Ticks.ToString() -eq $before.worker_started -and
       $desktop.codex_path -eq $before.codex_path -and $desktop.desktop_pid -and $desktop.desktop_started){
     $worker=$live
    }
   }
  }catch{}
  if(-not $worker){Start-Sleep -Milliseconds 750}
 }while(-not $worker -and [DateTime]::UtcNow -lt $deadline)
 if(-not $worker){return}
 $before | Add-Member -NotePropertyName desktop_pid -NotePropertyValue $desktop.desktop_pid
 $before | Add-Member -NotePropertyName desktop_started -NotePropertyValue $desktop.desktop_started
 $gate=New-Object Threading.Mutex($false,('Local\'+$runName+'-Store-'+$before.worker_started))
 $held=$false
 try{
  try{$held=$gate.WaitOne(0)}catch [Threading.AbandonedMutexException]{$held=$true}
  if(-not $held){return}
  $worker.WaitForExit()
  if(-not (Owns-Connection) -or -not (Test-Path -LiteralPath $configFile -PathType Leaf)){return}
  $log=Join-Path $ownerRoot 'desktop.stdout.log'
  $lines=Get-Content -LiteralPath $log -Tail 40 -Encoding UTF8
  $ticks=[Math]::Max([long]$before.worker_started,[long]$before.desktop_started)
  $start=[DateTimeOffset]::new($ticks,[TimeSpan]::Zero).ToUnixTimeMilliseconds()
  $handoff=Get-StoreHandoff $lines $version $start ([DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds())
  if(-not $handoff){return}
  $until=[DateTimeOffset]::FromUnixTimeMilliseconds($handoff).AddMinutes(3)
  while([DateTimeOffset]::UtcNow -lt $until){
   Start-Sleep -Seconds 3
   if(-not (Owns-Connection) -or -not (Test-Path -LiteralPath $configFile -PathType Leaf)){return}
   $after=Get-Content -LiteralPath $stateFile -Raw | ConvertFrom-Json
   $current=Get-Content -LiteralPath $meta -Raw | ConvertFrom-Json
   if(-not (Test-StoreBinding $before $after $current)){return}
   if(-not (Test-SharedDesktopExited)){continue}
   $installed=Get-NewStoreCodex $parent $version
   if(-not $installed){continue}
   # No user-controlled shortcut target and no automatic retry. Normal launch
   # rechecks the owner and acquires the enrollment / executor locks.
   $hostPath=Join-Path $env:SystemRoot 'System32\wscript.exe'
   Write-Log 'Store idle update confirmed. Resuming the shared desktop once.'
   Start-Process -FilePath $hostPath -ArgumentList (Get-ResumeArguments) -WindowStyle Hidden -ErrorAction Stop
   return
  }
  Write-Log 'Store update timeout. Open the Codex shortcut after installation.'
 }finally{if($held){$gate.ReleaseMutex()};$gate.Dispose();$worker.Dispose()}
}
if($WatchStore){
 try{Wait-StoreUpgrade}catch{Write-Log 'Store update check unavailable. Use the Codex shortcut if needed.'}
 exit
}
function Set-SharedShortcuts{
 if((Split-Path (Split-Path $payload.codex -Parent) -Leaf) -ne 'resources'){return}
 $base=Split-Path (Split-Path $payload.codex -Parent) -Parent
 if(-not (Test-Path -LiteralPath (Join-Path $base 'ChatGPT.exe') -PathType Leaf) -and -not (Test-Path -LiteralPath (Join-Path $base 'Codex.exe') -PathType Leaf)){return}
 $shell=New-Object -ComObject WScript.Shell;$explorer=New-Object -ComObject Shell.Application
 $powershell=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
 $arguments='-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -File '+(Quote-Argument $workerFile)+' -Resume -OpenDesktop'
 $hostPath=Join-Path $env:SystemRoot 'System32\wscript.exe'
 $launchArguments=Get-ResumeArguments
 $desktopPaths=@((Join-Path $base 'ChatGPT.exe'),(Join-Path $base 'Codex.exe'))
 $appId=if($payload.package_family){$payload.package_family+'!App'}else{''}
 $manifest=Join-Path $directory 'shortcuts.json';$backups=@()
 if(Test-Path -LiteralPath $manifest){$decoded=Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json;$backups=@($decoded)}
 $files=@(foreach($folder in @(Get-ShortcutFolders)){Get-ChildItem -LiteralPath $folder -Filter '*.lnk' -File -Recurse -ErrorAction Stop})
 $selected=@(foreach($file in $files){
  $link=$shell.CreateShortcut($file.FullName)
  if($file.Name -match '^\.agentteam-[0-9a-f]{32}\.lnk$' -and $link.TargetPath -eq $powershell -and
     $link.Arguments -eq $arguments -and $link.Description -eq 'Codex with AgentTeam automatic connection'){
   Remove-Item -LiteralPath $file.FullName -Force -ErrorAction SilentlyContinue
   continue
  }
  $wasManaged=@($backups | Where-Object{$_.path -eq $file.FullName -and $_.target -eq $link.TargetPath -and $_.arguments -eq $link.Arguments}).Count -gt 0
  $matchesPackage=$false
  if($appId){$item=$explorer.Namespace($file.DirectoryName).ParseName($file.Name);$matchesPackage=(($item -and $item.ExtendedProperty('System.AppUserModel.ID') -eq $appId) -or $link.TargetPath -eq ('shell:AppsFolder\'+$appId) -or ($link.TargetPath -eq (Join-Path $env:SystemRoot 'explorer.exe') -and $link.Arguments -eq ('shell:AppsFolder\'+$appId)))}
  $untargetedCodex=$payload.package_family -ieq 'OpenAI.Codex_2p2nqsd0c76g0' -and
   -not $link.TargetPath -and -not $link.Arguments -and $file.BaseName -in @('Codex','ChatGPT')
  if($desktopPaths -contains $link.TargetPath -or $matchesPackage -or $untargetedCodex -or $wasManaged -or ($link.TargetPath -eq $powershell -and $link.Arguments -eq $arguments)){$file.FullName}
 })
 # Some packages create only an AppsFolder entry.
 foreach($folder in @(Get-ShortcutFolders -Primary)){
  if(-not $folder -or -not (Test-Path -LiteralPath $folder)){continue}
  if(@($selected | Where-Object{(Split-Path $_ -Parent) -eq $folder -and (Split-Path $_ -Leaf) -ne ($runName+'.lnk')}).Count){continue}
  $file=Join-Path $folder 'Codex.lnk'
  if(Test-Path -LiteralPath $file){continue}
  $selected+=$file
 }
 foreach($file in @($selected | Select-Object -Unique)){
  if(-not (Test-ShortcutPath $file)){continue}
  $link=$shell.CreateShortcut($file)
  if($link.TargetPath -eq $hostPath -and $link.Arguments -eq $launchArguments){continue}
  $iconLocation=$link.IconLocation
  $backup=$backups | Where-Object{$_.path -eq $file} | Select-Object -First 1
  if(-not $backup){
   $backup=@{path=$file;original=$null;target=$null;arguments=$null};$backups+=$backup
  }
  $stillManaged=$link.TargetPath -eq $backup.target -and $link.Arguments -eq $backup.arguments
  if(-not $stillManaged -and (Test-Path -LiteralPath $file)){
   $backup.original=[Convert]::ToBase64String([IO.File]::ReadAllBytes($file))
  }
  $backup.target=$hostPath;$backup.arguments=$launchArguments
  [IO.File]::WriteAllText(($manifest+'.tmp'),(ConvertTo-Json -InputObject @($backups)),(New-Object Text.UTF8Encoding($true)));Move-Item -LiteralPath ($manifest+'.tmp') -Destination $manifest -Force
  $link.TargetPath=$hostPath;$link.Arguments=$launchArguments;$link.WorkingDirectory=$directory
  $link.WindowStyle=7;$link.Description='Codex with AgentTeam automatic connection'
  if($iconLocation -and $iconLocation -ne ',0'){$link.IconLocation=$iconLocation}
  else{$icon=$desktopPaths | Where-Object{Test-Path -LiteralPath $_ -PathType Leaf} | Select-Object -First 1;if($icon){$link.IconLocation=$icon+',0'}}
  $link.Save()
 }
 foreach($backup in $backups){
  if($backup.original -or (Split-Path $backup.path -Leaf) -ine ($runName+'.lnk') -or -not (Test-ShortcutPath $backup.path) -or
     -not (Test-Path -LiteralPath $backup.path)){continue}
  $folder=Split-Path $backup.path -Parent
  if(-not @($selected | Where-Object{(Split-Path $_ -Parent) -eq $folder -and $_ -ne $backup.path}).Count){continue}
  $link=$shell.CreateShortcut($backup.path)
  if($link.TargetPath -eq $backup.target -and $link.Arguments -eq $backup.arguments){
   Remove-Item -LiteralPath $backup.path -Force -ErrorAction SilentlyContinue
  }
 }
}
function Update-SharedShortcuts{
 if($payload.auto_reconnect -eq $false -or -not (Test-Path -LiteralPath $configFile)){return}
 $now=[DateTime]::UtcNow
 if($script:lastShortcutUpdate -and ($now-$script:lastShortcutUpdate).TotalSeconds -lt 30){return}
 $script:lastShortcutUpdate=$now
 try{Set-SharedShortcuts}catch{Write-Log ('Shortcut update failed: '+$_.Exception.Message)}
}
function Restore-SharedShortcuts{
 $manifest=Join-Path $directory 'shortcuts.json'
 if(-not (Test-Path -LiteralPath $manifest)){return}
 $shell=New-Object -ComObject WScript.Shell
 foreach($backup in (Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json)){
  if(-not (Test-ShortcutPath $backup.path) -or -not (Test-Path -LiteralPath $backup.path)){continue}
  $link=$shell.CreateShortcut($backup.path)
  if($link.TargetPath -ne $backup.target -or $link.Arguments -ne $backup.arguments){continue}
  if($backup.original){[IO.File]::WriteAllBytes($backup.path,[Convert]::FromBase64String($backup.original))}else{[IO.File]::Delete($backup.path)}
 }
 Remove-Item -LiteralPath $manifest
}
function Save-Resume{
 if($payload.auto_reconnect -eq $false){return}
 Secure-Directory
 $family=[string]$payload.package_family;$matched=Get-AppxPackage -ErrorAction SilentlyContinue | Where-Object{$payload.codex.StartsWith($_.InstallLocation+'\',[StringComparison]::OrdinalIgnoreCase)} | Select-Object -First 1;if($matched){$family=$matched.PackageFamilyName}
 $payload | Add-Member -NotePropertyName package_family -NotePropertyValue $family -Force
 $secretBytes=[Text.Encoding]::UTF8.GetBytes($token)
 try{$protected=[Convert]::ToBase64String([Security.Cryptography.ProtectedData]::Protect($secretBytes,$null,[Security.Cryptography.DataProtectionScope]::CurrentUser))}finally{[Array]::Clear($secretBytes,0,$secretBytes.Length)}
 $saved=@{version=1;ca_file=$payload.ca_file;codex=$payload.codex;home=$payload.home;server=$payload.server;device=$payload.device;directory=$directory;token_dpapi=$protected;package_family=$family;auto_reconnect=$true;registration_mode=$payload.registration_mode;requires_package_context=($family -and (Test-AgentTeamPackagePath $payload.codex))}
 $saved | ConvertTo-Json -Compress | Set-Content -LiteralPath ($configFile+'.tmp') -Encoding UTF8;Move-Item -LiteralPath ($configFile+'.tmp') -Destination $configFile -Force
 $hostPath=Join-Path $env:SystemRoot 'System32\wscript.exe'
 New-Item -Path $runKey -Force | Out-Null
 Set-ItemProperty -LiteralPath $runKey -Name $runName -Value ((Quote-Argument $hostPath)+' '+(Get-ResumeArguments))
 Set-SharedShortcuts
 $record.auto_reconnect=$true
}
function Disable-Resume{
 Restore-SharedShortcuts
 Remove-ItemProperty -LiteralPath $runKey -Name $runName -ErrorAction SilentlyContinue
 Remove-Item -LiteralPath $configFile -Force -ErrorAction SilentlyContinue
 if(Test-Path -LiteralPath $shortcutFile){$link=(New-Object -ComObject WScript.Shell).CreateShortcut($shortcutFile);if($link.Arguments -eq ('-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -File '+(Quote-Argument $workerFile)+' -Resume -OpenDesktop')){Remove-Item -LiteralPath $shortcutFile -Force}}
}
if($RestoreShortcuts){Restore-SharedShortcuts;exit}
function Stop-Recorded($pidValue,$started,[string]$kind,$saved){
 if(-not $pidValue -or -not $started){return};$live=Get-Process -Id ([int]$pidValue) -ErrorAction SilentlyContinue
 if(-not $live -or $live.StartTime.ToUniversalTime().Ticks.ToString() -ne $started){return}
 $entry=Get-CimInstance Win32_Process -Filter ('ProcessId='+$live.Id) -ErrorAction Stop
 if($kind -eq 'worker'){
  if($live.ProcessName -ne 'powershell' -or $entry.CommandLine.IndexOf($directory,[StringComparison]::OrdinalIgnoreCase) -lt 0){throw '@@binding.e18ade0f1e@@'}
 }else{
  if(-not $saved.device_id -or -not $saved.server_url -or $entry.CommandLine -notmatch 'exec-server' -or $entry.CommandLine.IndexOf([string]$saved.device_id,[StringComparison]::Ordinal) -lt 0 -or $entry.CommandLine.IndexOf($(if($saved.registration_url){[string]$saved.registration_url}else{[string]$saved.server_url}),[StringComparison]::Ordinal) -lt 0){throw '@@binding.ce84842a8c@@'}
 }
 Stop-Process -Id $live.Id -ErrorAction Stop;if(-not $live.WaitForExit(5000)){throw '@@binding.69e2471332@@'}
}
if($Disable){
 $disableMutex=New-Object Threading.Mutex($false,('Local\AgentTeam-Enrollment-'+$enrollmentHash));$disableLocked=$false
 try{
  try{$disableLocked=$disableMutex.WaitOne(5000)}catch [Threading.AbandonedMutexException]{$disableLocked=$true}
  if(-not $disableLocked){throw '@@binding.2620f0d601@@'}
  Disable-Resume
  if(Test-Path -LiteralPath $stateFile){
   $old=Get-Content -LiteralPath $stateFile -Raw | ConvertFrom-Json
   Stop-Recorded $old.worker_pid $old.worker_started 'worker' $old
   $old=Get-Content -LiteralPath $stateFile -Raw | ConvertFrom-Json
   Stop-Recorded $old.executor_pid $old.executor_started 'executor' $old
   if($old.codex_path){
    $payload=@{device=$old.device_id;server=$old.server_url;codex=$old.codex_path}
    Stop-StaleSharedRuntime -ReleaseCLI
   }
  }
  Write-Host '@@binding.275517799b@@'
 }finally{if($disableLocked){$disableMutex.ReleaseMutex()};$disableMutex.Dispose()}
 exit
}
if($Resume){
 if(-not (Test-Path -LiteralPath $configFile)){exit}
 try{$payload=Get-Content -LiteralPath $configFile -Raw | ConvertFrom-Json;$secretBytes=[Security.Cryptography.ProtectedData]::Unprotect([Convert]::FromBase64String($payload.token_dpapi),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser);try{$token=[Text.Encoding]::UTF8.GetString($secretBytes)}finally{[Array]::Clear($secretBytes,0,$secretBytes.Length)}}catch{Write-Log 'Stored credential is unavailable for this Windows user; run a new binding command.';exit 1}
}elseif($BootstrapMap){
 if($BootstrapMap -cnotmatch '^Local\\AgentTeam-bind-[0-9a-f]{32}$'){throw '@@binding.c237b1b833@@'}
 $channel=[IO.MemoryMappedFiles.MemoryMappedFile]::OpenExisting($BootstrapMap)
 try{
  $reader=[IO.BinaryReader]::new($channel.CreateViewStream())
  try{
   $length=$reader.ReadInt32()
   if($length -lt 1 -or $length -gt 524288){throw '@@binding.c237b1b833@@'}
   $plain=[Security.Cryptography.ProtectedData]::Unprotect($reader.ReadBytes($length),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
   try{$payload=[Text.Encoding]::UTF8.GetString($plain) | ConvertFrom-Json;$token=[string]$payload.token}
   finally{[Array]::Clear($plain,0,$plain.Length)}
  }finally{$reader.Dispose()}
 }finally{$channel.Dispose()}
}else{$payload=[Console]::In.ReadLine() | ConvertFrom-Json;$token=[string]$payload.token}
if(-not $token -or $payload.directory -ne $directory){throw '@@binding.c237b1b833@@'}
if(-not (Owns-Connection)){Disable-Resume;exit}
if($Resume -and $payload.requires_package_context -and $env:AGENTTEAM_PACKAGE_FAMILY -ne $payload.package_family){
 # The login entry has no package identity. Relaunch via the official broker before taking locks.
 $family=[string]$payload.package_family
 if($family -ine 'OpenAI.Codex_2p2nqsd0c76g0'){throw '@@binding.457ae38ca5@@'}
 $bootstrap='$env:AGENTTEAM_PACKAGE_FAMILY='+("'"+$family.Replace("'","''")+"'")+'; & '+("'"+$workerFile.Replace("'","''")+"'")+' -Resume'
 if($OpenDesktop){$bootstrap+=' -OpenDesktop'}
 $encoded=[Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($bootstrap))
 $hostPath=Join-Path $env:SystemRoot 'System32\wscript.exe'
 $packageArguments='//B //NoLogo '+(Quote-Argument (Join-Path $directory 'launch.js'))+' -EncodedCommand '+$encoded
 Invoke-CommandInDesktopPackage -PackageFamilyName $family -AppId 'App' -Command $hostPath -Args $packageArguments -PreventBreakaway -ErrorAction Stop | Out-Null
 $token='';exit
}

$workerMutex=New-Object Threading.Mutex($false,('Local\'+$runName));$locked=$false
$enrollmentMutex=New-Object Threading.Mutex($false,('Local\AgentTeam-Enrollment-'+$enrollmentHash));$enrollmentLocked=$false
try{
 if($Resume){try{$enrollmentLocked=$enrollmentMutex.WaitOne(0)}catch [Threading.AbandonedMutexException]{$enrollmentLocked=$true};if(-not $enrollmentLocked){exit}}
 if(-not (Owns-Connection)){exit}
 try{$locked=$workerMutex.WaitOne(0)}catch [Threading.AbandonedMutexException]{$locked=$true}
 if(-not $locked -and $OpenDesktop -and (Test-SharedDesktopExited)){
  # Let the previous worker finish closing before this launch takes ownership.
  try{$locked=$workerMutex.WaitOne(15000)}catch [Threading.AbandonedMutexException]{$locked=$true}
  if(-not $locked){throw '@@binding.2a3904fc70@@'}
 }
 if(-not $locked){if($OpenDesktop){try{Stop-StaleSharedRuntime;Resolve-SelectedCodex;Invoke-Shared $true $true}catch{Write-Log $_.Exception.Message;exit 1}};exit}
 $record=@{worker_pid=$PID;worker_started=(Get-Process -Id $PID).StartTime.ToUniversalTime().Ticks.ToString();device_id=$payload.device;server_url=$payload.server;phase='starting';auto_reconnect=$Resume.IsPresent}
 Save-State
 Resolve-SelectedCodex
 if($payload.home){$env:CODEX_HOME=[string]$payload.home}
 if($Resume){Update-SharedShortcuts;Stop-StaleSharedRuntime}
 if($Resume){Invoke-Shared $true $OpenDesktop.IsPresent}else{Invoke-Shared $false $true;Save-Resume}
 if($enrollmentLocked){$enrollmentMutex.ReleaseMutex();$enrollmentLocked=$false}
 $delay=5;$firstLaunch=-not $Resume
 while($true){
  if(-not (Owns-Connection)){Disable-Resume;$record.phase='superseded';$record.code='BINDING_REPLACED';Save-State;break}
  if(Test-WorkerStop){break}
  Update-SharedShortcuts
  try{Resolve-SelectedCodex}catch{
   if($firstLaunch){throw}
   if($record.code -ne 'CODEX_INSTALLATION_UNAVAILABLE'){Write-Log $_.Exception.Message}
   $record.phase='reconnecting';$record.code='CODEX_INSTALLATION_UNAVAILABLE';Save-State
   Wait-WorkerDelay 10
   continue
  }
  if(-not (Test-DesktopIdentity)){
   if(Test-StandaloneRuntime){
    $record.phase='reconnecting';$record.code='APP_SERVER_EXITED';Save-State
    if(-not (Restore-StandaloneRuntime)){Wait-WorkerDelay 10;continue}
   }else{
    Stop-StaleSharedRuntime;$record.phase='waiting_shared_desktop';$record.code='DESKTOP_RESTART_REQUIRES_SHARED_LAUNCH'
    Save-State;Wait-WorkerDelay 10;continue
   }
  }
  $record.codex_path=$payload.codex
  $record.phase='connecting';$record.code='';Save-State
  try{
   # Revocation is checked using the same credential over HTTPS; never print headers or URLs.
   if($payload.auto_reconnect -ne $false){
    $check=Invoke-AgentTeamPairingRequest ($payload.server+'/cloud/environment/'+$payload.device+'/status') 'Get' $token 10 $payload.ca_file
    if($check.status -eq 401){Disable-Resume;$record.phase='revoked';$record.code='DEVICE_REVOKED';Save-State;break}
    if($check.status -lt 200 -or $check.status -ge 300){throw 'Status unavailable'}
   }
  }catch{
   $record.phase='reconnecting';$record.code='SERVER_UNREACHABLE';Save-State;Wait-WorkerDelay $delay;$delay=[Math]::Min(300,$delay*2);continue
  }
  if(Test-WorkerStop){break}
  if(-not $firstLaunch){
   try{$enrollmentLocked=$enrollmentMutex.WaitOne(0)}catch [Threading.AbandonedMutexException]{$enrollmentLocked=$true}
   if(-not $enrollmentLocked){Start-Sleep -Seconds 1;continue}
  }
  if(-not (Owns-Connection)){if($enrollmentLocked){$enrollmentMutex.ReleaseMutex();$enrollmentLocked=$false};break}
  $start=New-Object Diagnostics.ProcessStartInfo;$start.FileName=$payload.codex
  $registrationURL=$payload.server
  if($payload.registration_mode -eq 'legacy-loopback'){
   if(-not $legacyRegistry){$legacyRegistry=Start-LegacyRegistry $payload.server $payload.device $token}
   $registrationURL=$legacyRegistry.Address
  }
  $record.registration_url=$registrationURL;Save-State
  $arguments=@('exec-server','--remote',$registrationURL,'--environment-id',$payload.device)
  if($payload.registration_mode -ne 'legacy-loopback'){$arguments+='--registration-bearer-stdin'}
  $start.Arguments=($arguments | ForEach-Object{Quote-Argument $_}) -join ' '
  if([IO.Path]::GetExtension($payload.codex) -in @('.cmd','.bat')){$start.FileName=$env:ComSpec;$start.Arguments='/d /s /c "'+(Quote-Argument $payload.codex)+' '+$start.Arguments+'"'}
  elseif([IO.Path]::GetExtension($payload.codex) -eq '.ps1'){$start.FileName=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe';$start.Arguments='-NoProfile -NonInteractive -File '+(Quote-Argument $payload.codex)+' '+$start.Arguments}
  $start.WorkingDirectory=Split-Path $payload.codex -Parent;$start.UseShellExecute=$false;$start.CreateNoWindow=$true;$start.RedirectStandardInput=$true;$start.RedirectStandardOutput=$true;$start.RedirectStandardError=$true
  # A shared relaunch may select another port; the byte bridge must read the current record.
  $start.EnvironmentVariables.Remove('CODEX_APP_SERVER_WS_URL')
  if($payload.ca_file){$start.EnvironmentVariables['SSL_CERT_FILE']=[string]$payload.ca_file}
  if($payload.registration_mode -eq 'legacy-loopback'){$start.EnvironmentVariables['CODEX_API_KEY']=$token;$start.EnvironmentVariables.Remove('CODEX_ACCESS_TOKEN')}
  $child=New-Object Diagnostics.Process;$child.StartInfo=$start;if(-not $child.Start()){throw '@@binding.f09a5712e3@@'}
  $record.executor_pid=$child.Id;$record.executor_started=$child.StartTime.ToUniversalTime().Ticks.ToString()
  Save-State
  if($payload.registration_mode -ne 'legacy-loopback'){$child.StandardInput.WriteLine($token)};$child.StandardInput.Close()
  $firstLaunch=$false
  if($enrollmentLocked){$enrollmentMutex.ReleaseMutex();$enrollmentLocked=$false}
  Start-Sleep -Milliseconds 300
  if($child.HasExited){$record.phase='reconnecting';Save-State}else{$record.phase='running';$record.code='';Save-State}
  $lastDesktopCheck=Get-Date;$lastExitCheck=Get-Date
  $started=Get-Date;Write-Log ('exec-server started; PID='+$child.Id)
  $stdout=$child.StandardOutput.ReadLineAsync();$stderr=$child.StandardError.ReadLineAsync()
  while($null -ne $stdout -or $null -ne $stderr){
   if($null -ne $stdout -and $stdout.IsCompleted){$line=$stdout.GetAwaiter().GetResult();if($null -eq $line){$stdout=$null}else{Write-Log $line;$stdout=$child.StandardOutput.ReadLineAsync()}}
   if($null -ne $stderr -and $stderr.IsCompleted){$line=$stderr.GetAwaiter().GetResult();if($null -eq $line){$stderr=$null}else{Write-Log $line;$stderr=$child.StandardError.ReadLineAsync()}}
   if(((Get-Date)-$lastDesktopCheck).TotalSeconds -ge 10){
    $lastDesktopCheck=Get-Date
    if(-not (Owns-Connection)){
     if(-not $child.HasExited){$child.Kill()}
    }else{
     Update-SharedShortcuts
     if(-not (Test-DesktopIdentity)){
      if(Test-StandaloneRuntime){$record.phase='reconnecting';$record.code='APP_SERVER_EXITED'}
      else{$record.phase='waiting_shared_desktop';$record.code='DESKTOP_RESTART_REQUIRES_SHARED_LAUNCH';Stop-StaleSharedRuntime}
      Save-State
      if(-not $child.HasExited){$child.Kill()}
     }
    }
   }
   if(((Get-Date)-$lastExitCheck).TotalSeconds -ge 1){
    $lastExitCheck=Get-Date
    if(Test-WorkerStop){if(-not $child.HasExited){$child.Kill()};break}
   }
   Start-Sleep -Milliseconds 100
  }
  $child.WaitForExit();Write-Log ('exec-server exited; code='+$child.ExitCode);$record.executor_pid=$null;$record.executor_started=$null;if($record.phase -notin @('waiting_shared_desktop','stopped')){$record.phase='reconnecting';$record.code='EXECUTOR_EXITED'};Save-State
  if(Test-WorkerStop){break}
  if(((Get-Date)-$started).TotalSeconds -ge 60){$delay=5};Wait-WorkerDelay $delay;$delay=[Math]::Min(300,$delay*2)
 }
}catch{$record.phase='failed';$record.code='LOCAL_REPAIR_REQUIRED';$record.error=$_.Exception.Message.Replace($token,'[REDACTED]');Write-Log $record.error}
finally{if($child -and -not $child.HasExited){$child.Kill();$null=$child.WaitForExit(5000)};if($locked){try{Stop-StaleSharedRuntime -ReleaseCLI}catch{Write-Log $_.Exception.Message};$record.executor_pid=$null;$record.executor_started=$null};if($legacyRegistry){$legacyRegistry.Dispose()};if($locked){Save-State;$workerMutex.ReleaseMutex()};$workerMutex.Dispose();if($enrollmentLocked){$enrollmentMutex.ReleaseMutex()};$enrollmentMutex.Dispose();$token=''}
