$ErrorActionPreference = 'Stop'
# Keep this script ASCII-only: PowerShell 5.1 reads BOM-less scripts in the ANSI code page.
#
# PUBLIC-SAFE: production infrastructure coordinates (public IP, domain, SMTP
# account, server paths) are NOT hardcoded here. Provide the real values either as
# environment variables, or in a gitignored sibling 'start-hub.local.ps1' that this
# script dot-sources below. The placeholders only show a self-hoster what to set.
if (-not $env:VANTALOOM_HUB_ROOT) { $env:VANTALOOM_HUB_ROOT = 'C:\Vantaloom-hub' }
$root = $env:VANTALOOM_HUB_ROOT

# Real production coordinates live here (gitignored). It may set any $env:* below.
$local = Join-Path $PSScriptRoot 'start-hub.local.ps1'
if (Test-Path $local) { . $local }

Set-Location "$root\hub"
$env:HUB_ADDR = '127.0.0.1:6050'
$env:HUB_DB = "$root\hub\hub.db"
$env:HUB_WEB_DIR = "$root\hub\web"
$env:HUB_SKILLS_DIR = "$root\hub\skills"
$env:HUB_PLUGINS_DIR = "$root\hub\plugins"
$env:HUB_JWT_SECRET = (Get-Content "$root\hub\.jwt-secret" -Raw).Trim()
# loomnet relay / STUN public coordinates. Set your public IP:port here (via env or
# start-hub.local.ps1); the placeholders are intentionally not real.
if (-not $env:LOOM_RELAY_QUIC_ADDR) { $env:LOOM_RELAY_QUIC_ADDR = 'YOUR_PUBLIC_IP:7343' }
if (-not $env:LOOM_RELAY_STUN_ADDR) { $env:LOOM_RELAY_STUN_ADDR = 'YOUR_PUBLIC_IP:7344' }
if (-not $env:LOOM_RELAY_WSS_URL)   { $env:LOOM_RELAY_WSS_URL   = 'wss://your-hub.example.com/api/loom-relay' }
if (-not $env:LOOM_RELAY_TCP_ADDR)  { $env:LOOM_RELAY_TCP_ADDR  = 'YOUR_PUBLIC_IP:443' }
# Registration email codes. SMTP auth code lives in .smtp-pass; no file = no mailer
# = registration closed (except the first account). Set your SMTP account via env or
# start-hub.local.ps1; the placeholders are intentionally not real.
if (-not $env:HUB_SMTP_HOST)      { $env:HUB_SMTP_HOST = 'smtp.example.com' }
if (-not $env:HUB_SMTP_PORT)      { $env:HUB_SMTP_PORT = '465' }
if (-not $env:HUB_SMTP_USER)      { $env:HUB_SMTP_USER = 'hub@example.com' }
if (-not $env:HUB_MAIL_FROM_NAME) { $env:HUB_MAIL_FROM_NAME = 'Vantaloom' }
# Refuse to start on placeholders. Starting anyway would advertise unreachable relay /
# STUN addresses (and a fake SMTP sender) while /api/health stays green -- a silent
# outage of cross-network connectivity. Copy start-hub.local.example.ps1 to
# start-hub.local.ps1 next to this script and fill in the real values.
$placeholder = @()
foreach ($name in @('LOOM_RELAY_QUIC_ADDR','LOOM_RELAY_STUN_ADDR','LOOM_RELAY_WSS_URL','LOOM_RELAY_TCP_ADDR')) {
    if ([Environment]::GetEnvironmentVariable($name, 'Process') -match 'YOUR_PUBLIC_IP|example\.com') { $placeholder += $name }
}
if ((Test-Path "$root\hub\.smtp-pass") -and (($env:HUB_SMTP_HOST -match 'example\.com') -or ($env:HUB_SMTP_USER -match 'example\.com'))) {
    $placeholder += 'HUB_SMTP_HOST/HUB_SMTP_USER'
}
if ($placeholder.Count -gt 0) {
    throw ('start-hub: still using placeholder values for ' + ($placeholder -join ', ') + '. Set them in start-hub.local.ps1 next to this script (see start-hub.local.example.ps1) or as environment variables.')
}
foreach ($entry in @(@('.search-url','VANTALOOM_HUB_SEARCH_URL'),@('.search-key','VANTALOOM_HUB_SEARCH_KEY'),@('.smtp-pass','HUB_SMTP_PASS'))) {
    if (Test-Path "$root\hub\$($entry[0])") {
        [Environment]::SetEnvironmentVariable($entry[1], (Get-Content "$root\hub\$($entry[0])" -Raw).Trim(), 'Process')
    } else { [Environment]::SetEnvironmentVariable($entry[1], '', 'Process') }
}
& "$root\hub-logrun.exe" -exe "$root\hub\hub.exe" -dir "$root\hub" -log "$root\logs\hub.log"
exit $LASTEXITCODE
