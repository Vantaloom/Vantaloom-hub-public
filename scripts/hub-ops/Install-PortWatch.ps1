#Requires -Version 7
# 装 / 更新 Hub 机器上的端口管家（hub-portwatch，server/cmd/hub-portwatch）。在开发机上跑：
#   .\scripts\hub-ops\Install-PortWatch.ps1 -PortsFile docs\private\portwatch-ports.prod.json
# 编出 Windows 版 → 传到 <RemoteRoot>\portwatch → 远端换二进制、注册 SYSTEM 开机任务 VantaloomPortWatch、
# 起来并核 127.0.0.1:9890/api/health。界面只听那台机器的回环地址，用 Open-PortWatch.ps1 经 ssh 隧道打开。
#
# PUBLIC-SAFE：ssh 别名 / 期望主机名来自参数或环境变量（与 deploy-hub.ps1 同一套），这里不写死。
[CmdletBinding()]
param(
 [string]$SSHAlias = ($env:VANTALOOM_HUB_SSH_ALIAS ?? 'vantaloom-hub'),
 [string]$ExpectedHost = ($env:VANTALOOM_HUB_EXPECTED_HOST ?? ''),
 [string]$RemoteRoot = ($env:VANTALOOM_HUB_REMOTE_ROOT ?? 'C:/Vantaloom-hub'),
 # 机器自己的端口说明（不传就沿用远端已有的 ports.json）。
 [string]$PortsFile = ''
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
if (-not $ExpectedHost) { throw 'Set VANTALOOM_HUB_EXPECTED_HOST (or -ExpectedHost): refusing to install without the identity guard.' }

# 公网 22 口被扫描器挤着，ssh 在握手阶段常被丢：退出码 255（ssh 自己没连上）且很快失败的才重试。
function Invoke-SSH([scriptblock]$Call, [int]$Tries = 8) {
 for ($i = 1; $i -le $Tries; $i++) {
  $started = Get-Date
  $out = & $Call
  if ($LASTEXITCODE -ne 255 -or ((Get-Date) - $started).TotalSeconds -gt 25 -or $i -eq $Tries) { return $out }
  Start-Sleep -Seconds (3 * $i)
 }
}
function Send-File([string]$Local, [string]$Remote) {
 for ($i = 1; $i -le 8; $i++) {
  & scp -q $Local "${SSHAlias}:$Remote"
  if ($LASTEXITCODE -eq 0) { return }
  Start-Sleep -Seconds (3 * $i)
 }
 throw "upload failed: $Local"
}

$hostName = "$(Invoke-SSH { & ssh -o BatchMode=yes -o ConnectTimeout=20 $SSHAlias hostname })".Trim()
if ($hostName -ne $ExpectedHost) { throw "SSH target identity mismatch (got '$hostName', expected '$ExpectedHost')" }

$work = Join-Path ([IO.Path]::GetTempPath()) ('portwatch-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
New-Item $work -ItemType Directory | Out-Null
try {
 $saved = @{}; foreach ($v in 'GOOS', 'GOARCH', 'CGO_ENABLED', 'GOWORK') { $saved[$v] = [Environment]::GetEnvironmentVariable($v, 'Process') }
 Push-Location (Join-Path $repo 'server')
 try {
  $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'; $env:GOWORK = 'off'
  go build -trimpath -ldflags '-s -w' -o (Join-Path $work 'hub-portwatch.exe') ./cmd/hub-portwatch
  if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
 } finally { Pop-Location; foreach ($v in $saved.Keys) { [Environment]::SetEnvironmentVariable($v, $saved[$v], 'Process') } }

 $remoteDir = "$RemoteRoot/portwatch"
 Invoke-SSH { & ssh -o BatchMode=yes $SSHAlias "New-Item -ItemType Directory -Force '$remoteDir' | Out-Null" } | Out-Null
 if ($LASTEXITCODE -ne 0) { throw 'remote mkdir failed' }
 Send-File (Join-Path $work 'hub-portwatch.exe') "$remoteDir/hub-portwatch.exe.new"
 Send-File (Join-Path $PSScriptRoot 'portwatch-install-remote.ps1') "$remoteDir/portwatch-install-remote.ps1"
 if ($PortsFile) {
  $null = Get-Content $PortsFile -Raw | ConvertFrom-Json   # 先在本机验一遍 JSON
  Send-File (Resolve-Path $PortsFile) "$remoteDir/ports.json"
 }
 Invoke-SSH { & ssh -o BatchMode=yes $SSHAlias "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $remoteDir/portwatch-install-remote.ps1 -Root $RemoteRoot" }
 if ($LASTEXITCODE -ne 0) { throw 'remote install failed' }
 Write-Output "Installed. Open it with: .\scripts\hub-ops\Open-PortWatch.ps1"
} finally { Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue }
