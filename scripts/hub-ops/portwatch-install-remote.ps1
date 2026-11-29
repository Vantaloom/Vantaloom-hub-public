# Runs ON the Hub host (ASCII only: PS 5.1 reads .ps1 as ANSI). Called by Install-PortWatch.ps1
# after it uploaded hub-portwatch.exe.new (and optionally ports.json) into <Root>\portwatch.
# Swaps the binary, (re)registers the SYSTEM boot task VantaloomPortWatch, starts it and checks
# http://127.0.0.1:9890/api/health. Puts a PortWatch.url shortcut on the public desktop (RDP).
param([string]$Root = 'C:\Vantaloom-hub')
$ErrorActionPreference = 'Stop'
$dir = Join-Path $Root 'portwatch'
$exe = Join-Path $dir 'hub-portwatch.exe'
$new = "$exe.new"
$task = 'VantaloomPortWatch'
if (-not (Test-Path $new)) { throw "missing $new" }

if (Get-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue) { Stop-ScheduledTask $task -ErrorAction SilentlyContinue }
Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
for ($i = 0; $i -lt 50; $i++) {
  if (-not (Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe)) { break }
  Start-Sleep -Milliseconds 200
}
Move-Item $new $exe -Force

$action = New-ScheduledTaskAction -Execute $exe -Argument ("-data `"$dir`" -addr 127.0.0.1:9890 -log `"" + (Join-Path $dir 'portwatch.log') + "`"") -WorkingDirectory $dir
$trigger = New-ScheduledTaskTrigger -AtStartup
$principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName $task -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Description 'Vantaloom port watch: http://127.0.0.1:9890/ (hub-portwatch.exe)' -Force | Out-Null
Start-ScheduledTask $task

$ok = $false
$h = $null
for ($i = 0; $i -lt 20; $i++) {
  Start-Sleep 1
  try { $h = Invoke-RestMethod http://127.0.0.1:9890/api/health -TimeoutSec 3; if ($h.ok) { $ok = $true; break } } catch {}
}
if (-not $ok) { throw 'portwatch did not answer on 127.0.0.1:9890 (see portwatch.log)' }
'portwatch ok; traffic capture running=' + $h.etw.running + ' events=' + $h.etw.events

Set-Content -Path 'C:\Users\Public\Desktop\PortWatch.url' -Value "[InternetShortcut]`r`nURL=http://127.0.0.1:9890/" -Encoding ASCII
