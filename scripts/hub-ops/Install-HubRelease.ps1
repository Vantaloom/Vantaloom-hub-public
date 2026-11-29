param([Parameter(Mandatory)][string]$Archive,[Parameter(Mandatory)][string]$ExpectedHash,[string]$Root='C:\Vantaloom-hub')
$ErrorActionPreference='Stop'

# Move-HubPath moves a file/dir with a short retry.
#
# Windows releases a terminated process's file handles asynchronously, and AV /
# indexers hold brief locks of their own. A bare Move-Item on hub.exe therefore
# fails intermittently with 'being used by another process' — and it fails AFTER
# the task has been stopped, so the installer rolls back and reports 'remote
# deployment failed' as if the new build were bad. 2026-09-16 hit exactly that:
# nothing had been swapped, the rollback dir was empty, and the old binary was
# still live. Retry rather than assume the stop was synchronous.
function Move-HubPath([string]$From,[string]$To){
 for($i=0;$i -lt 25;$i++){
  try{Move-Item $From $To -Force;return}catch{Start-Sleep -Milliseconds 200}
 }
 Move-Item $From $To -Force  # last attempt: let the real error surface
}

if((Get-FileHash $Archive).Hash -ne $ExpectedHash){throw 'Archive hash mismatch'}
$mutex=New-Object Threading.Mutex($false,'Global\VantaloomHubDeploy')
if(-not $mutex.WaitOne(0)){throw 'Deployment already running'}
$swapped=@();$stopped=$false;$task=$null;$live=$null;$rollback=$null
try {
 $id=[IO.Path]::GetFileNameWithoutExtension($Archive)
 if($id -notmatch '^[0-9]{8}-[0-9]{6}-[a-f0-9]{6}$'){throw 'Invalid release id'}
 $stage="$Root\incoming\$id"
 if(Test-Path $stage){throw 'Stage exists; inspect previous deployment'}
 # Reject traversal and unexpected paths before extraction.
 Add-Type -AssemblyName System.IO.Compression.FileSystem
 $z=[IO.Compression.ZipFile]::OpenRead($Archive)
 try {foreach($entry in $z.Entries){$n=$entry.FullName.Replace('\','/');if($n -match '(^/|(^|/)\.\.(/|$)|:)' -or $n -notmatch '^(release\.json|hub\.exe|web(/.*)?)$'){throw 'Unexpected archive entry'}}} finally {$z.Dispose()}
 Expand-Archive $Archive $stage
 $meta=Get-Content "$stage/release.json" -Raw | ConvertFrom-Json
 if($meta.id -ne $id -or $meta.component -ne 'Hub'){throw 'Release metadata mismatch'}
 $task='VantaloomHub2';$live="$Root\hub";$exe="$live\hub.exe";$names=@('hub.exe','web')
 if(-not @($names|Where-Object {Test-Path "$stage/$_"}).Count){throw 'No deployable files'}
 if(Test-Path "$stage/web"){if(-not(Test-Path "$stage/web/index.html")){throw 'Missing frontend index'}}
 foreach($bin in 'hub.exe'){if(Test-Path "$stage/$bin"){$s=[IO.File]::OpenRead("$stage/$bin");try{if($s.ReadByte() -ne 77 -or $s.ReadByte() -ne 90){throw 'Not a Windows executable'}}finally{$s.Dispose()}}}
 & "$Root\ops\Backup-Hub.ps1" -Root $Root
 $rollback="$Root\releases\$id";New-Item $rollback -ItemType Directory -Force | Out-Null
 Set-Content "$Root\ops\maintenance.flag" ([DateTime]::UtcNow.ToString('o'))
 Disable-ScheduledTask $task | Out-Null;Stop-ScheduledTask $task;$stopped=$true
 Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe | ForEach-Object {Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue}
 # Stop-ScheduledTask and Stop-Process both return before Windows has actually
 # torn the process down. Wait for it to be gone before touching its binary —
 # swapping a still-locked hub.exe is the failure described on Move-HubPath.
 for($i=0;$i -lt 50;$i++){
  if(-not(Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe)){break}
  Start-Sleep -Milliseconds 200
 }
 if(Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe){throw 'Old hub process still running after 10s; refusing to swap a locked binary'}
 foreach($name in $names){if(Test-Path "$stage/$name"){
  if(Test-Path "$live/$name"){Move-HubPath "$live/$name" "$rollback/$name"}
  $swapped+=$name;Move-HubPath "$stage/$name" "$live/$name"
 }}
 Enable-ScheduledTask $task | Out-Null;Start-ScheduledTask $task
 $ok=$false
 for($i=0;$i -lt 10;$i++){Start-Sleep 2;try{
  $ok=((Invoke-RestMethod http://127.0.0.1:6050/api/health -TimeoutSec 3).status -eq 'ok')
 }catch{};if($ok){break}}
 if(-not $ok){throw 'New release failed local health check'}
 'Release health verified: '+$id
} catch {
 if($stopped){
  Disable-ScheduledTask $task | Out-Null;Stop-ScheduledTask $task
  Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe | ForEach-Object {Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue}
  foreach($name in $swapped){if(Test-Path "$live/$name"){Remove-Item "$live/$name" -Recurse -Force};if(Test-Path "$rollback/$name"){Move-Item "$rollback/$name" "$live/$name"}}
  Enable-ScheduledTask $task | Out-Null;Start-ScheduledTask $task
 }
 throw
} finally {
 if($stopped){Enable-ScheduledTask $task | Out-Null}
 Remove-Item "$Root\ops\maintenance.flag" -ErrorAction SilentlyContinue
 $mutex.ReleaseMutex();$mutex.Dispose()
}
