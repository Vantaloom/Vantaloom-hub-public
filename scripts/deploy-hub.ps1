#Requires -Version 7
<#
.SYNOPSIS
Deploy the Windows Hub to its production host over SSH.
.DESCRIPTION
Compatibility entry point. Preserves the database and server-side JWT; only deploys
selected code/static files. PUBLIC-SAFE: the production host alias, remote directory
and public URL are NOT hardcoded -- provide them via parameters or the environment
(VANTALOOM_HUB_SSH_ALIAS / VANTALOOM_HUB_REMOTE_DIR / VANTALOOM_HUB_URL). Keep the
real values in your private ops runbook, not in this repo.
#>
[CmdletBinding(SupportsShouldProcess)]
param(
 [switch]$SkipFrontend, [switch]$SkipBackend, [switch]$CheckOnly,
 [string]$ProjectRoot=(Split-Path $PSScriptRoot -Parent),
 [string]$SSHAlias=($env:VANTALOOM_HUB_SSH_ALIAS ?? 'vantaloom-hub'),
 [string]$JWTSecret='',
 [string]$RemoteDir=($env:VANTALOOM_HUB_REMOTE_DIR ?? 'C:/Vantaloom-hub/hub'),
 [string]$ListenAddr='127.0.0.1:6050',
 [string]$PublicUrl=($env:VANTALOOM_HUB_URL ?? 'https://your-hub.example.com')
)
$ErrorActionPreference='Stop'
# The server-side JWT must never be overridden by a deploy -- it is read from the
# file on the host. A different secret would 401 every existing token.
if($JWTSecret){throw 'Do not override production JWT. It is read from the server file.'}
# The Hub must bind loopback only; the public edge terminates TLS and forwards.
if($ListenAddr -ne '127.0.0.1:6050'){throw 'Hub must bind 127.0.0.1:6050 (loopback only).'}
& "$PSScriptRoot/deploy-hub-windows.ps1" -ProjectRoot $ProjectRoot -SSHAlias $SSHAlias -SkipFrontend:$SkipFrontend -SkipBackend:$SkipBackend -CheckOnly:$CheckOnly -WhatIf:$WhatIfPreference
