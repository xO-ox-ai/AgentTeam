package web

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreUpgradeRecovery(t *testing.T) {
	root := t.TempDir()
	source, _ := filepath.Abs("Reconnect-Worker.ps1")
	script := `param($source,$directory)
$ErrorActionPreference='Stop'
$tokens=$null;$errors=$null
$ast=[Management.Automation.Language.Parser]::ParseInput((Get-Content -LiteralPath $source -Raw -Encoding UTF8),[ref]$tokens,[ref]$errors)
if($errors.Count){throw $errors[0]}
$names=@('Quote-Argument','Get-ResumeArguments','Owns-Connection','Get-StoreHandoff','Test-StoreBinding','Get-NewStoreCodex','Wait-StoreUpgrade','Test-SharedDesktopExited')
foreach($f in $ast.FindAll({param($n) $n -is [Management.Automation.Language.FunctionDefinitionAst]},$false)){
 if($f.Name -in $names){. ([scriptblock]::Create($f.Extent.Text))}
}
$ownerRoot=$directory
$ownerFile=Join-Path $directory 'active-connection.json'
$stateFile=Join-Path $directory 'process.json'
$configFile=Join-Path $directory 'resume.json'
$workerFile=Join-Path $directory 'worker-0.3.4.ps1'
$runName='test-'+[guid]::NewGuid()
$parent=Join-Path $directory 'WindowsApps'
$family='OpenAI.Codex_2p2nqsd0c76g0'
$version=[version]'26.1212.4238.0'
$old=Join-Path $parent ('OpenAI.Codex_'+$version+'_x64__2p2nqsd0c76g0\app\resources\codex.exe')
$new=Join-Path $parent 'OpenAI.Codex_26.1212.5555.0_x64__2p2nqsd0c76g0'
New-Item -Type Directory (Join-Path $new 'app\resources') -Force | Out-Null
New-Item -Type File (Join-Path $new 'app\resources\codex.exe') | Out-Null
$package=[pscustomobject]@{InstallLocation=$new;PackageFamilyName=$family;Version='26.1212.5555.0';Status='Ok'}
function Get-AppxPackage { param($Name) if($Name -ne 'OpenAI.Codex'){throw 'package filter'};return $package }
if(-not (Get-NewStoreCodex $parent $version)){throw 'new official package not detected'}
if(Get-NewStoreCodex $parent ([version]$package.Version)){throw 'original version accepted'}
if(Get-NewStoreCodex $directory $version){throw 'foreign package location'}
$package.PackageFamilyName='unrelated'
if(Get-NewStoreCodex $parent $version){throw 'different family accepted'}
$package.PackageFamilyName=$family
$child=[pscustomobject]@{Id=42;StartTime=(Get-Date).AddSeconds(-5);ProcessName='powershell';HasExited=$false}
$child | Add-Member ScriptMethod WaitForExit {$this.HasExited=$true}
$child | Add-Member ScriptMethod Dispose {}
function Get-Process { param([int]$Id) if($Id -eq 42){return $child} }
function Start-Sleep {}
$start=$child.StartTime.ToUniversalTime().Ticks.ToString()
$stamp=[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$line="[windows-updater] Windows update attempt family=$family from=$version handoffAtMs=$stamp outcome=handoff preparation=windows source=store target=null trigger=idle"
foreach($bad in @($line.Replace('idle','click'),$line.Replace('store','msi'),$line.Replace('handoff ','accepted '),$line.Replace('4238','4239'),$line.Replace($family,'other'),($line+' trigger=idle'))){
 if(Get-StoreHandoff @($line,$bad) $version ($stamp-1) $stamp){throw 'unrelated log accepted'}
}
if(Get-StoreHandoff @($line) $version ($stamp+1) $stamp){throw 'old session log accepted'}
if(Get-StoreHandoff @($line) $version ($stamp-1) ($stamp+61000)){throw 'stale log accepted'}
$owner=@{directory=$directory;device='test';server='https://test.invalid'}
$before=@{worker_pid=$child.Id;worker_started=$start;device_id='test';server_url=$owner.server;phase='running';codex_path=$old;auto_reconnect=$true}
$desktop=@{desktop_pid=123456789;desktop_started=$start;codex_path=$old;cli_only=$false}
$state=$before.Clone()
$state.desktop_pid=$desktop.desktop_pid;$state.desktop_started=$start
if(-not (Test-StoreBinding $state $before $desktop)){throw 'valid state rejected'}
foreach($key in @('worker_pid','device_id','worker_started','server_url','codex_path','auto_reconnect','phase')){
 $other=$before.Clone();$other[$key]=$null
 if(Test-StoreBinding $state $other $desktop){throw "stale $key accepted"}
}
$desktop.cli_only=$true
if(Test-StoreBinding $state $before $desktop){throw 'CLI-only session accepted'}
$desktop.cli_only=$false
$line | Set-Content -LiteralPath (Join-Path $directory 'desktop.stdout.log') -Encoding UTF8
$before | ConvertTo-Json | Set-Content -LiteralPath $stateFile -Encoding UTF8
$owner | ConvertTo-Json | Set-Content -LiteralPath $ownerFile -Encoding UTF8
$desktop | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $directory 'app-server.json') -Encoding UTF8
'UNREADABLE TEST CREDENTIAL' | Set-Content -LiteralPath $configFile
function Write-Log([string]$message){Write-Host $message}
$script:launches=0
function Start-Process {
 param($FilePath,$ArgumentList,$WindowStyle)
 if($FilePath -ne (Join-Path $env:SystemRoot 'System32\wscript.exe') -or $ArgumentList -ne (Get-ResumeArguments) -or $WindowStyle -ne 'Hidden'){throw 'unsafe launch'}
 $script:launches++
}
Wait-StoreUpgrade
if($script:launches -ne 1){throw 'expected one launch'}
if(-not $child.HasExited){throw 'overlapping worker'}
$child.Dispose()
`
	file := filepath.Join(root, "verify.ps1")
	writeWorkerFixture(t, file, []byte(script))
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, windowsPowerShell(), "-NoProfile", "-NonInteractive", "-File", file, source, root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
