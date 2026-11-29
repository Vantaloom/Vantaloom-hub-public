# Template for start-hub.local.ps1 (gitignored). Copy this file to start-hub.local.ps1
# in the same directory as start-hub.ps1 on the Hub host and fill in the real values.
# start-hub.ps1 dot-sources it before starting and REFUSES to start while any of these
# is still a placeholder. Keep the real file out of the repository.
#
# Keep this file ASCII-only: PowerShell 5.1 reads BOM-less scripts in the ANSI code page.

# Optional: server root (default C:\Vantaloom-hub).
# $env:VANTALOOM_HUB_ROOT = 'C:\Vantaloom-hub'

# loomnet relay / STUN public coordinates (the public IP / name of this host).
$env:LOOM_RELAY_QUIC_ADDR = 'YOUR_PUBLIC_IP:7343'
$env:LOOM_RELAY_STUN_ADDR = 'YOUR_PUBLIC_IP:7344'
$env:LOOM_RELAY_WSS_URL   = 'wss://your-hub.example.com/api/loom-relay'
$env:LOOM_RELAY_TCP_ADDR  = 'YOUR_PUBLIC_IP:443'

# Optional: if UDP 7343/7344 stay closed at your firewall on purpose, stop advertising the
# QUIC relay (relay keeps running for WSS) and hand out public STUN servers instead, so
# P2P punching still works (the Hub still coordinates it over its TCP signaling). Order
# matters: clients take their NAT mapping from the FIRST entry -- pick one reachable from
# every network your machines are on.
# $env:LOOM_RELAY_QUIC_ADVERTISE = 'off'
# $env:LOOM_STUN_ADDRS = 'stun.miwifi.com:3478,stun.cloudflare.com:3478,stun.chat.bilibili.com:3478'

# Registration email codes. Only needed when hub\.smtp-pass exists (no file = no mailer).
$env:HUB_SMTP_HOST      = 'smtp.example.com'
$env:HUB_SMTP_PORT      = '465'
$env:HUB_SMTP_USER      = 'hub@example.com'
$env:HUB_MAIL_FROM_NAME = 'Vantaloom'

# Optional: Cloud Space independent origin -- a host name only (no scheme, no path),
# e.g. 'cloud.example.com'. It must be a DIFFERENT host than the console, routed by
# your tunnel / reverse proxy to the same HUB_ADDR. Unset or empty = the Cloud Space
# data plane is not served at all (launch refuses, nothing is minted).
# $env:HUB_SPACE_HOST = 'cloud.example.com'
