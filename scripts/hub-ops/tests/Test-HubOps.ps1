# Isolated behavioral tests: all service/process/network operations are mocked.
param([Parameter(Mandatory)][string]$Scratch)
$ErrorActionPreference='Stop'
$ops=Split-Path $PSScriptRoot -Parent
New-Item $Scratch -ItemType Directory -Force | Out-Null
$global:VtlOpsTestRestarts=0;$global:VtlOpsTestProbeOK=$false
function Invoke-RestMethod { param($Uri,$Headers,$TimeoutSec) if(-not $global:VtlOpsTestProbeOK){throw 'simulated failed probe'}; @{status='ok';service='vantaloom-hub';data=@()} }
function Get-Service { param($Name,$ErrorAction) [pscustomobject]@{Status='Running'} }
function Get-CimInstance { param($ClassName) @() }
function Get-ScheduledTask { param($TaskName) [pscustomobject]@{Settings=[pscustomobject]@{Enabled=$true}} }
function Stop-ScheduledTask { param($TaskName) }
function Start-ScheduledTask { param($TaskName) $global:VtlOpsTestRestarts++ }
function Disable-ScheduledTask { param($TaskName) }
function Enable-ScheduledTask { param($TaskName) }
function Stop-Process { param($Id,$Force,$ErrorAction) throw 'Unexpected real process termination' }
function Start-Service { param($Name,$ErrorAction) throw 'Unexpected service start' }
function Write-EventLog { param($LogName,$Source,$EventId,$EntryType,$Message) }
function Start-Sleep { param($Seconds) }
function Assert($Condition,$Message){if(-not $Condition){throw $Message}}
$root=Join-Path $Scratch 'health'
New-Item "$root/ops","$root/hub","$root/backups" -ItemType Directory -Force | Out-Null
'{}' | Set-Content "$root/backups/latest.json"
1..2 | ForEach-Object { & "$ops/Test-HubHealth.ps1" -Root $root | Out-Null }
Assert ($global:VtlOpsTestRestarts -eq 0) 'Restarted before three failures'
& "$ops/Test-HubHealth.ps1" -Root $root | Out-Null
Assert ($global:VtlOpsTestRestarts -eq 1) 'The failed component should restart once'
& "$ops/Test-HubHealth.ps1" -Root $root | Out-Null
Assert ($global:VtlOpsTestRestarts -eq 1) 'Cooldown did not suppress duplicate restart'
Remove-Item "$root/ops/health-status.json"
New-Item "$root/ops/maintenance.flag" -ItemType File | Out-Null
1..3 | ForEach-Object { & "$ops/Test-HubHealth.ps1" -Root $root | Out-Null }
Assert ($global:VtlOpsTestRestarts -eq 1) 'Maintenance did not suppress restart'
Remove-Item "$root/ops/maintenance.flag"
& "$ops/Test-HubHealth.ps1" -Root $root -CheckOnly | Out-Null
Assert ($global:VtlOpsTestRestarts -eq 1) 'CheckOnly restarted a component'
$global:VtlOpsTestProbeOK=$true
& "$ops/Test-HubHealth.ps1" -Root $root | Out-Null
$state=Get-Content "$root/ops/health-status.json" -Raw | ConvertFrom-Json
Assert ($state.components.Hub.failures -eq 0) 'Successful probe did not reset counter'
'PASS health: thresholds/cooldown/maintenance/CheckOnly/recovery'

$root=Join-Path $Scratch 'deploy'
New-Item "$root/ops","$root/hub","$root/incoming","$root/payload" -ItemType Directory -Force | Out-Null
'param($Root)' | Set-Content "$root/ops/Backup-Hub.ps1"
'old-binary' | Set-Content "$root/hub/hub.exe"
'production-data-sentinel' | Set-Content "$root/hub/hub.db"
[IO.File]::WriteAllBytes("$root/payload/hub.exe",[byte[]](77,90,1,2,3))
$id='20990101-000001-abcdef'
@{id=$id;component='Hub'} | ConvertTo-Json | Set-Content "$root/payload/release.json"
$zip="$root/incoming/$id.zip"
Compress-Archive "$root/payload/*" $zip
$global:VtlOpsTestProbeOK=$false
$failed=$false
try { & "$ops/Install-HubRelease.ps1" -Archive $zip -ExpectedHash (Get-FileHash $zip).Hash -Root $root } catch { $failed=$true }
Assert $failed 'Unhealthy release should fail'
Assert ((Get-Content "$root/hub/hub.exe" -Raw).Trim() -eq 'old-binary') 'Rollback failed to restore old binary'
Assert ((Get-Content "$root/hub/hub.db" -Raw).Trim() -eq 'production-data-sentinel') 'Deploy touched database'
Assert (-not(Test-Path "$root/ops/maintenance.flag")) 'Maintenance leaked'
'PASS deployment: failed-health rollback and DB preservation'
$id='20990101-000002-abcdef'
@{id=$id;component='Hub'} | ConvertTo-Json | Set-Content "$root/payload/release.json"
$zip="$root/incoming/$id.zip";Compress-Archive "$root/payload/*" $zip
$global:VtlOpsTestProbeOK=$true
& "$ops/Install-HubRelease.ps1" -Archive $zip -ExpectedHash (Get-FileHash $zip).Hash -Root $root
Assert ((Get-FileHash "$root/hub/hub.exe").Hash -eq (Get-FileHash "$root/payload/hub.exe").Hash) 'Successful deployment did not install binary'
'PASS deployment: successful swap'
