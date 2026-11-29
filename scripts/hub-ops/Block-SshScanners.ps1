# Block-SshScanners.ps1 -- ban the IPs that keep hammering sshd without being able to log in.
#
# Why: port 22 on this host is scanned around the clock (~1000 sshd events an hour, ~100
# distinct IPs in two hours). Logins are key-only, so the scanners never get in -- but each
# one holds an unauthenticated slot, and once MaxStartups is reached sshd drops NEW
# connections at random, including the operator's (deploys kept failing at
# "Connection closed by ... port 22"). Blocking them at the Windows firewall keeps them from
# reaching sshd at all. No cloud security-group change needed.
#
# What counts as an offence: only log lines a legitimate key-based client never produces
# (invalid / not-allowed user, too many auth attempts, LoginGraceTime exceeded, protocol
# garbage). "Connected but never tried to authenticate" is NOT counted: our own connections
# dropped by MaxStartups can look like that.
# Never banned: any IP that logged in successfully within the last TrustDays, loopback and
# private ranges.
#
# Runs every 5 minutes as SYSTEM (scheduled task VantaloomSshBan; install with -Install).
# -DryRun prints the plan without touching the firewall or the state file.
# Keep this file ASCII-only: PowerShell 5.1 reads BOM-less scripts in the ANSI code page.
[CmdletBinding()]
param(
    [int]$WindowMinutes = 30,
    [int]$Threshold = 3,
    [int]$BanDays = 7,
    [int]$TrustDays = 30,
    [int]$MaxBans = 3000,
    [switch]$Install,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
$root = 'C:\Vantaloom-hub'
$stateFile = Join-Path $root 'ops\ssh-ban-state.json'
$logFile = Join-Path $root 'logs\ssh-ban.log'
$ruleName = 'Vantaloom SSH ban'
$taskName = 'VantaloomSshBan'

if ($Install) {
    $action = New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File $PSCommandPath"
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 5)
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 3) -MultipleInstances IgnoreNew -StartWhenAvailable
    Register-ScheduledTask $taskName -Action $action -Trigger $trigger -Settings $settings -User SYSTEM -RunLevel Highest -Force | Out-Null
    "installed scheduled task $taskName (every 5 minutes)"
    return
}

function Write-BanLog([string]$line) {
    if ($DryRun) { return }
    $stamp = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
    Add-Content -Path $logFile -Value "$stamp $line" -Encoding ASCII
    $item = Get-Item $logFile -ErrorAction SilentlyContinue
    if ($item -and $item.Length -gt 2MB) { Move-Item $logFile "$logFile.1" -Force }
}

function Test-PrivateIP([string]$ip) {
    return ($ip -match '^(127\.|10\.|192\.168\.|169\.254\.)' -or $ip -match '^172\.(1[6-9]|2[0-9]|3[01])\.')
}

$now = [DateTime]::UtcNow
$state = @{ bans = @{}; trusted = @{} }
if (Test-Path $stateFile) {
    $raw = Get-Content $stateFile -Raw | ConvertFrom-Json
    foreach ($p in $raw.bans.PSObject.Properties) { $state.bans[$p.Name] = [DateTime]::Parse($p.Value).ToUniversalTime() }
    foreach ($p in $raw.trusted.PSObject.Properties) { $state.trusted[$p.Name] = [DateTime]::Parse($p.Value).ToUniversalTime() }
}

$ipv4 = '(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})'
$offences = @(
    "Invalid user .* from $ipv4",
    "User \S+ from $ipv4 not allowed because",
    "(?:Disconnected from|Connection closed by) invalid user \S* ?$ipv4",
    "maximum authentication attempts exceeded for .* from $ipv4",
    "new $ipv4/32 deferred penalty of \d+ seconds for penalty: exceeded LoginGraceTime",
    "Unable to negotiate with $ipv4",
    "banner exchange: Connection from $ipv4",
    "Bad protocol version identification .* from $ipv4"
)
$counts = @{}
$events = Get-WinEvent -FilterHashtable @{ LogName = 'OpenSSH/Operational'; StartTime = (Get-Date).AddMinutes(-$WindowMinutes) } -ErrorAction SilentlyContinue
foreach ($e in $events) {
    $m = $e.Message
    if ($m -match "Accepted \S+ for \S+ from $ipv4") { $state.trusted[$matches[1]] = $now; continue }
    foreach ($pattern in $offences) {
        if ($m -match $pattern) { $counts[$matches[1]] = 1 + [int]$counts[$matches[1]]; break }
    }
}

# Forget stale trust and expired bans.
foreach ($ip in @($state.trusted.Keys)) { if ($now - $state.trusted[$ip] -gt (New-TimeSpan -Days $TrustDays)) { $state.trusted.Remove($ip) } }
$expired = @($state.bans.Keys | Where-Object { $now - $state.bans[$_] -gt (New-TimeSpan -Days $BanDays) })
foreach ($ip in $expired) { $state.bans.Remove($ip) }

$added = @()
foreach ($ip in $counts.Keys) {
    if ($counts[$ip] -lt $Threshold -or $state.bans.ContainsKey($ip)) { continue }
    if ($state.trusted.ContainsKey($ip) -or (Test-PrivateIP $ip)) { continue }
    $state.bans[$ip] = $now
    $added += "$ip($($counts[$ip]))"
}
# A trusted IP is never blocked, even if it was banned before it first logged in.
foreach ($ip in @($state.bans.Keys)) { if ($state.trusted.ContainsKey($ip)) { $state.bans.Remove($ip) } }
# Keep the newest MaxBans.
if ($state.bans.Count -gt $MaxBans) {
    $state.bans.GetEnumerator() | Sort-Object Value | Select-Object -First ($state.bans.Count - $MaxBans) | ForEach-Object { $state.bans.Remove($_.Key) }
}

$list = @($state.bans.Keys | Sort-Object)
if ($DryRun) {
    "would ban (new): $($added.Count)  total banned: $($list.Count)  expired: $($expired.Count)  trusted: $(@($state.trusted.Keys) -join ', ')"
    $added | Select-Object -First 20
    return
}

$rule = Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue
if ($list.Count -eq 0) {
    if ($rule) { Set-NetFirewallRule -DisplayName $ruleName -Enabled False }
} elseif ($rule) {
    Set-NetFirewallRule -DisplayName $ruleName -RemoteAddress $list -Enabled True
} else {
    New-NetFirewallRule -DisplayName $ruleName -Direction Inbound -Action Block -Protocol TCP -LocalPort 22 -RemoteAddress $list -Profile Any | Out-Null
}

$out = @{ bans = @{}; trusted = @{} }
foreach ($k in $state.bans.Keys) { $out.bans[$k] = $state.bans[$k].ToString('o') }
foreach ($k in $state.trusted.Keys) { $out.trusted[$k] = $state.trusted[$k].ToString('o') }
($out | ConvertTo-Json -Depth 3) | Set-Content -Path $stateFile -Encoding ASCII
if ($added.Count -gt 0 -or $expired.Count -gt 0) {
    Write-BanLog ("banned +{0} -{1} total={2} new: {3}" -f $added.Count, $expired.Count, $list.Count, ($added -join ' '))
}
