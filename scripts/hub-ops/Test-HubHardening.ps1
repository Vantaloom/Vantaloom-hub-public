#Requires -RunAsAdministrator
<#
.SYNOPSIS
Read-only security posture audit for the Hub production host (issue #2 checklist).
.DESCRIPTION
Re-runs the 2026-10-18 manual audit checks so drift is visible over time.
READ-ONLY: only Get-*/Test-* calls; changes nothing. Run on the host itself.
Exit code = number of FAIL findings (0 = all good or WARN only).
#>
[CmdletBinding()]
param(
  # TCP ports expected to listen. Anything else listening on 0.0.0.0/:: is flagged.
  [int[]]$ExpectedListenPorts = @(22, 443, 3389, 6050),
  # Hub install root holding hub.db and the secret dotfiles. Empty = $env:VANTALOOM_HUB_ROOT or C:\Vantaloom-hub.
  [string]$HubRoot = '',
  # Local accounts that are expected to exist and stay ENABLED.
  [string[]]$ExpectedLocalAdmins = @('Administrator'),
  # Max age in days for Defender signatures and the last installed hotfix.
  [int]$MaxSignatureAgeDays = 7,
  [int]$MaxHotfixAgeDays = 120
)
$ErrorActionPreference = 'Continue'
if (-not $HubRoot) { $HubRoot = if ($env:VANTALOOM_HUB_ROOT) { $env:VANTALOOM_HUB_ROOT } else { 'C:\Vantaloom-hub' } }
$fails = 0
function Report([string]$id, [string]$state, [string]$detail) {
  $color = @{ PASS = 'Green'; WARN = 'Yellow'; FAIL = 'Red' }[$state]
  Write-Host ("[{0}] {1} - {2}" -f $state, $id, $detail) -ForegroundColor $color
  if ($state -eq 'FAIL') { $script:fails++ }
}

# --- H2: host firewall profiles -----------------------------------------
try {
  $prof = Get-NetFirewallProfile -ErrorAction Stop
  $off = @($prof | Where-Object { -not $_.Enabled } | ForEach-Object { $_.Name })
  if ($off.Count -eq 0) { Report 'H2-firewall' 'PASS' 'all profiles enabled' }
  else { Report 'H2-firewall' 'FAIL' ("profiles OFF: " + ($off -join ', ') + ' -- exposure depends entirely on the cloud security group') }
} catch { Report 'H2-firewall' 'WARN' "Get-NetFirewallProfile failed: $_" }

# --- H1: RDP exposure ----------------------------------------------------
try {
  $rdpPort = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp' -Name PortNumber -ErrorAction Stop).PortNumber
  $nla = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp' -Name UserAuthentication -ErrorAction Stop).UserAuthentication
  $rdpEnabled = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server' -Name fDenyTSConnections -ErrorAction Stop).fDenyTSConnections -eq 0
  if (-not $rdpEnabled) { Report 'H1-rdp' 'PASS' 'RDP disabled' }
  elseif ($rdpPort -ne 3389 -and $nla -eq 1) { Report 'H1-rdp' 'WARN' "RDP on non-standard port $rdpPort, NLA on -- still expose-limited, prefer a security-group source allowlist" }
  elseif ($nla -eq 1) { Report 'H1-rdp' 'WARN' 'RDP on 3389 with NLA -- recommend security-group source IP allowlist (cannot be fixed host-side)' }
  else { Report 'H1-rdp' 'FAIL' 'RDP on 3389 WITHOUT NLA' }
} catch { Report 'H1-rdp' 'WARN' "RDP registry read failed: $_" }

# --- H3: Windows Update / patch level ------------------------------------
try {
  $wu = Get-Service wuauserv -ErrorAction Stop
  $hot = Get-HotFix -ErrorAction Stop | Sort-Object InstalledOn -Descending | Select-Object -First 1
  $age = if ($hot) { ((Get-Date) - $hot.InstalledOn).Days } else { -1 }
  # wuauserv is demand-start: a healthy, recently patched host may show it Stopped.
  # FAIL only when updates are actually disabled or patches are stale/missing.
  if ($wu.StartType -eq 'Disabled' -or $age -lt 0 -or $age -gt $MaxHotfixAgeDays) {
    Report 'H3-patches' 'FAIL' ("wuauserv=" + $wu.Status + "/" + $wu.StartType + "; last hotfix=" + $(if ($hot) { $hot.InstalledOn.ToString('yyyy-MM-dd') } else { 'none' }) + " (${age}d ago)")
  } else { Report 'H3-patches' 'PASS' ("wuauserv " + $wu.Status + "/" + $wu.StartType + "; last hotfix " + $hot.InstalledOn.ToString('yyyy-MM-dd')) }
} catch { Report 'H3-patches' 'WARN' "update check failed: $_" }

# --- M1: unexpected listeners --------------------------------------------
try {
  $listen = Get-NetTCPConnection -State Listen -ErrorAction Stop |
    Where-Object { $_.LocalAddress -in '0.0.0.0', '::' -and $_.LocalPort -notin $ExpectedListenPorts }
  $odd = @($listen | Group-Object LocalPort | ForEach-Object { $_.Name } | Sort-Object { [int]$_ })
  if ($odd.Count -eq 0) { Report 'M1-listeners' 'PASS' 'only expected ports listening' }
  else { Report 'M1-listeners' 'WARN' ("also listening: " + ($odd -join ', ') + ' -- confirm each is intentional (non-Hub services on a prod host)') }
} catch { Report 'M1-listeners' 'WARN' "listener check failed: $_" }

# --- M1b: non-Hub scheduled tasks ----------------------------------------
try {
  $tasks = Get-ScheduledTask -ErrorAction Stop |
    Where-Object { $_.State -ne 'Disabled' -and $_.TaskPath -notlike '\Microsoft\*' }
  if (@($tasks).Count -eq 0) { Report 'M1-tasks' 'PASS' 'no non-Microsoft scheduled tasks enabled' }
  else {
    Report 'M1-tasks' 'WARN' (@($tasks).Count.ToString() + ' non-Microsoft task(s) enabled: ' + (($tasks | ForEach-Object { $_.TaskName }) -join ', '))
  }
} catch { Report 'M1-tasks' 'WARN' "task check failed: $_" }

# --- M2: WinRM -------------------------------------------------------------
try {
  $winrm = Get-Service WinRM -ErrorAction Stop
  if ($winrm.Status -eq 'Running' -or $winrm.StartType -eq 'Automatic') {
    Report 'M2-winrm' 'WARN' ("WinRM " + $winrm.Status + "/" + $winrm.StartType + " -- disable if unused (ops go over SSH)")
  } else { Report 'M2-winrm' 'PASS' ("WinRM " + $winrm.Status + "/" + $winrm.StartType) }
} catch { Report 'M2-winrm' 'PASS' 'WinRM service not present' }

# --- M3: local admins ------------------------------------------------------
try {
  $admins = Get-LocalGroupMember -Group 'Administrators' -ErrorAction Stop |
    Where-Object { $_.ObjectClass -eq 'User' } | ForEach-Object { $_.Name.Split('\')[-1] }
  $extra = @($admins | Where-Object { $_ -notin $ExpectedLocalAdmins })
  $enabledExtra = @($extra | Where-Object { (Get-LocalUser $_ -ErrorAction SilentlyContinue).Enabled })
  if ($enabledExtra.Count -eq 0) { Report 'M3-admins' 'PASS' ('admins: ' + ($admins -join ', ')) }
  else { Report 'M3-admins' 'WARN' ('unexpected enabled admin account(s): ' + ($enabledExtra -join ', ')) }
} catch { Report 'M3-admins' 'WARN' "admin check failed: $_" }

# --- M4: password policy ---------------------------------------------------
try {
  $net = net accounts 2>$null
  $mLen = $net | Select-String ':\s*(\d+)\s*$' | Where-Object { $_.Line -match 'Minimum password length' }
  $mAge = $net | Select-String ':\s*(\d+)\s*$' | Where-Object { $_.Line -match 'Maximum password age' }
  if (-not $mLen -or -not $mAge) { throw 'unrecognized net accounts output (localized?)' }
  $minLen = [int]$mLen.Matches[0].Groups[1].Value
  $maxAge = [int]$mAge.Matches[0].Groups[1].Value
  if ($minLen -lt 8 -or $maxAge -eq 0 -or $maxAge -gt 90) {
    Report 'M4-pwdpolicy' 'WARN' "min length=$minLen, max age=${maxAge}d -- recommend >=8 and <=90d"
  } else { Report 'M4-pwdpolicy' 'PASS' "min length=$minLen, max age=${maxAge}d" }
} catch { Report 'M4-pwdpolicy' 'WARN' "policy read failed: $_" }

# --- Secrets ACLs ----------------------------------------------------------
$secretFiles = @("$HubRoot\hub\hub.db", "$HubRoot\hub\.jwt-secret", "$HubRoot\hub\.smtp-pass", "$HubRoot\hub\.search-key")
$badAcl = @()
foreach ($f in $secretFiles) {
  if (-not (Test-Path $f)) { continue }
  # Whitelist, not blacklist: only Allow entries for SYSTEM and Administrators
  # (SIDs, locale-proof) are acceptable; an Allow grant to any other identity is
  # a finding, while an explicit Deny tightens the ACL and is not flagged.
  $extra = @((Get-Acl $f -ErrorAction SilentlyContinue).Access | Where-Object {
    $_.AccessControlType -eq 'Allow' -and
    $_.IdentityReference.Value -notmatch '^(NT AUTHORITY\\SYSTEM|BUILTIN\\Administrators|.\\Administrators|S-1-5-32-544|S-1-5-18)$'
  })
  if ($extra.Count -gt 0) { $badAcl += ($f + ' -> ' + (($extra | ForEach-Object { $_.IdentityReference.Value }) -join '+')) }
}
if ($badAcl.Count -eq 0) { Report 'secrets-acl' 'PASS' 'hub.db + secret dotfiles ACL = Administrators/SYSTEM only' }
else { Report 'secrets-acl' 'FAIL' ('unexpected ACL grantee: ' + ($badAcl -join ', ')) }

# --- Defender ----------------------------------------------------------------
try {
  $mp = Get-MpComputerStatus -ErrorAction Stop
  $sigAge = ((Get-Date) - $mp.AntivirusSignatureLastUpdated).Days
  if (-not $mp.RealTimeProtectionEnabled) { Report 'defender' 'FAIL' 'real-time protection OFF' }
  elseif ($sigAge -gt $MaxSignatureAgeDays) { Report 'defender' 'WARN' "signatures ${sigAge}d old" }
  else { Report 'defender' 'PASS' "real-time on, signatures ${sigAge}d old" }
} catch { Report 'defender' 'WARN' "Defender status failed: $_" }

Write-Host ""
Write-Host ("Done. FAIL=$fails (exit code = FAIL count). WARN items need a decision, FAIL items need action.")
exit $fails
