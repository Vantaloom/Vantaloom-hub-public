#Requires -Version 7
# 打开 Hub 机器上的端口管家：起一条 ssh 隧道（本机 127.0.0.1:9890 → 那台机器的 127.0.0.1:9890），再用浏览器打开。
# 隧道在后台挂着（隐藏窗口的 ssh.exe），再跑一次本脚本会直接复用；不用了就 -Close。
#   .\scripts\hub-ops\Open-PortWatch.ps1
#   .\scripts\hub-ops\Open-PortWatch.ps1 -Close
[CmdletBinding()]
param(
 [string]$SSHAlias = ($env:VANTALOOM_HUB_SSH_ALIAS ?? 'vantaloom-hub'),
 [int]$LocalPort = 9890,
 [switch]$Close
)
$ErrorActionPreference = 'Stop'

function Get-Tunnel {
 Get-CimInstance Win32_Process -Filter "Name='ssh.exe'" |
  Where-Object { $_.CommandLine -match [regex]::Escape("127.0.0.1:${LocalPort}:127.0.0.1:9890") }
}
function Test-Listening { [bool](Get-NetTCPConnection -LocalPort $LocalPort -State Listen -ErrorAction SilentlyContinue) }

if ($Close) {
 Get-Tunnel | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
 Write-Output 'tunnel closed'
 return
}

if (-not (Get-Tunnel) -or -not (Test-Listening)) {
 Get-Tunnel | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
 # 公网 22 口被扫描器挤着，ssh 在握手阶段常被丢：多试几次。
 for ($try = 1; $try -le 8; $try++) {
  $p = Start-Process ssh -WindowStyle Hidden -PassThru -ArgumentList @(
   '-N', '-o', 'ExitOnForwardFailure=yes', '-o', 'ServerAliveInterval=30', '-o', 'ServerAliveCountMax=3',
   '-L', "127.0.0.1:${LocalPort}:127.0.0.1:9890", $SSHAlias)
  for ($i = 0; $i -lt 40 -and -not $p.HasExited -and -not (Test-Listening); $i++) { Start-Sleep -Milliseconds 250 }
  if (-not $p.HasExited -and (Test-Listening)) { break }
  if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force }
  if ($try -eq 8) { throw "ssh tunnel to $SSHAlias failed" }
  Start-Sleep -Seconds (2 * $try)
 }
}
Start-Process "http://127.0.0.1:${LocalPort}/"
Write-Output "PortWatch: http://127.0.0.1:${LocalPort}/  (close the tunnel with -Close)"
