# Keep the bearer on stdin. Pin the deployment CA even before the browser PC trusts it.
function Invoke-AgentTeamPairingRequest([string]$uri,[string]$method,[string]$token,[int]$timeout,[string]$caFile){
 if(-not $caFile){
  try {
   $body=Invoke-RestMethod -UseBasicParsing -Uri $uri -Method $method -Headers @{Authorization=('Bearer '+$token)} -MaximumRedirection 0 -TimeoutSec $timeout
   return @{status=200;body=$body}
  } catch {
   if(-not $_.Exception.Response){throw}
   return @{status=[int]$_.Exception.Response.StatusCode}
  }
 }
 if($method -notin @('Get','Post') -or ([Uri]$uri).Scheme -ne 'https'){throw 'Invalid HTTPS request'}
 $start=New-Object Diagnostics.ProcessStartInfo
 $start.FileName=Join-Path $env:SystemRoot 'System32\curl.exe'
 $argsList=@('-q','--silent','--ssl-revoke-best-effort','--max-time',[string]$timeout,'--cacert',$caFile,'-X',$method.ToUpperInvariant(),'-H','@-','--write-out','\n%{http_code}','--url',$uri)
 $start.Arguments=($argsList | ForEach-Object{'"'+[regex]::Replace([regex]::Replace($_,'(\\*)"','$1$1\"'),'(\\+)$','$1$1')+'"'}) -join ' '
 $start.UseShellExecute=$false;$start.CreateNoWindow=$true
 $start.RedirectStandardInput=$true;$start.RedirectStandardOutput=$true
 $process=[Diagnostics.Process]::Start($start)
 try {
  $output=$process.StandardOutput.ReadToEndAsync()
  $process.StandardInput.WriteLine('Authorization: Bearer '+$token);$process.StandardInput.Close()
  if(-not $process.WaitForExit(($timeout+2)*1000)){if(-not $process.HasExited){$process.Kill()};throw 'HTTPS timeout'}
  if($process.ExitCode -ne 0){throw 'HTTPS request failed'}
  $raw=$output.GetAwaiter().GetResult()
  $i=$raw.LastIndexOf([char]10)
  if($i -lt 0 -or $raw.Substring($i+1) -notmatch '^\d{3}$'){throw 'Missing HTTP status'}
  $status=[int]$raw.Substring($i+1)
  $body=$null
  if($method -eq 'Post' -and $status -eq 200){$body=$raw.Substring(0,$i) | ConvertFrom-Json}
  return @{status=$status;body=$body}
 }finally{$process.Dispose()}
}
