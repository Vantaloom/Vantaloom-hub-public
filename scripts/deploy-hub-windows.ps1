#Requires -Version 7
# PUBLIC-SAFE: the production SSH alias, expected hostname and remote root are NOT
# hardcoded. Provide them via parameters or the environment (VANTALOOM_HUB_SSH_ALIAS /
# VANTALOOM_HUB_EXPECTED_HOST / VANTALOOM_HUB_REMOTE_ROOT). VANTALOOM_HUB_EXPECTED_HOST is
# REQUIRED (your host's `hostname`): it is the "don't deploy to the wrong box" guard.
[CmdletBinding(SupportsShouldProcess)]
param(
 [switch]$SkipFrontend, [switch]$SkipBackend, [switch]$CheckOnly,
 [string]$ProjectRoot=(Split-Path $PSScriptRoot -Parent),
 [string]$SSHAlias=($env:VANTALOOM_HUB_SSH_ALIAS ?? 'vantaloom-hub'),
 [string]$ExpectedHost=($env:VANTALOOM_HUB_EXPECTED_HOST ?? ''),
 [string]$RemoteRoot=($env:VANTALOOM_HUB_REMOTE_ROOT ?? 'C:/Vantaloom-hub')
)
$ErrorActionPreference='Stop'
# The host's public port 22 is hammered by brute-force scanners (2026-11-14: ~2200 sshd events
# an hour), and sshd's MaxStartups randomly drops new connections while their half-open sessions
# pile up -- ours die at the banner exchange ("Connection closed by ... port 22" /
# "kex_exchange_identification"). ssh exits 255 when IT failed (remote exit codes pass through),
# so retry exactly that. A 255 after the session had been up for a while is a dropped live
# session, not a refused connection: never re-run that command (the install is not idempotent).
function Invoke-SSH {
 param([Parameter(Mandatory)][scriptblock]$Call,[int]$Tries=8)
 for($i=1;$i -le $Tries;$i++){
  $started=Get-Date
  $out=& $Call
  if($LASTEXITCODE -ne 255 -or ((Get-Date)-$started).TotalSeconds -gt 25 -or $i -eq $Tries){return $out}
  Write-Host "ssh connection refused/dropped before the session started (attempt $i); retrying"
  Start-Sleep -Seconds (3*$i)
 }
}
if(-not $ExpectedHost){throw 'Set VANTALOOM_HUB_EXPECTED_HOST (or -ExpectedHost) to the production host''s hostname; refusing to deploy without the identity guard.'}
$hostName="$(Invoke-SSH { & ssh -o BatchMode=yes -o ConnectTimeout=10 $SSHAlias hostname })".Trim()
if($LASTEXITCODE -ne 0){throw 'SSH to host failed; no deployment performed'}
# Identity guard: refuse to deploy unless the host matches the configured expected
# hostname. Mandatory -- an unset guard is not a pass (it is what keeps a deploy off a
# legacy / wrong box); the real hostname lives in your private ops runbook.
if($hostName -ne $ExpectedHost){throw "SSH target identity mismatch (got '$hostName', expected '$ExpectedHost'); no deployment performed"}
$health="$(Invoke-SSH { & ssh -o BatchMode=yes $SSHAlias '(Invoke-RestMethod http://127.0.0.1:6050/api/health).status' })"
if($LASTEXITCODE -ne 0 -or $health.Trim() -ne 'ok'){throw 'Preflight health failed'}
if($CheckOnly){Write-Output 'Host identity and health verified; nothing changed';return}
if(-not $PSCmdlet.ShouldProcess($hostName,'Build and deploy Hub; briefly restart only that service')){return}
if($SkipFrontend -and $SkipBackend){throw 'Nothing selected'}
$id=[DateTime]::UtcNow.ToString('yyyyMMdd-HHmmss')+'-'+[guid]::NewGuid().ToString('N').Substring(0,6)
$work=Join-Path ([IO.Path]::GetTempPath()) "vantaloom-release-$id"
$payload=Join-Path $work 'payload'
New-Item $payload -ItemType Directory -Force | Out-Null
try {
 if(-not $SkipFrontend){
  Remove-Item "$ProjectRoot/web/.next" -Recurse -Force -ErrorAction SilentlyContinue
  Push-Location "$ProjectRoot/web"
  try{pnpm install --frozen-lockfile;if($LASTEXITCODE -ne 0){throw 'Frontend install failed'};pnpm build;if($LASTEXITCODE -ne 0){throw 'Frontend build failed'}}finally{Pop-Location}
  if(-not(Test-Path "$ProjectRoot/web/out/index.html")){throw 'Static export missing'}
  Copy-Item "$ProjectRoot/web/out" "$payload/web" -Recurse
 }
 if(-not $SkipBackend){
  $dir="$ProjectRoot/server";$name='hub.exe';$target='.'
  $saved=@{};foreach($v in 'GOOS','GOARCH','CGO_ENABLED','GOWORK'){$saved[$v]=[Environment]::GetEnvironmentVariable($v,'Process')}
  Push-Location $dir
  try {
   $env:GOOS='windows';$env:GOARCH='amd64';$env:CGO_ENABLED='0';$env:GOWORK='off'
   go build -trimpath -ldflags '-s -w' -o "$payload/$name" $target
   if($LASTEXITCODE -ne 0){throw 'Go build failed'}
  } finally {Pop-Location;foreach($v in $saved.Keys){[Environment]::SetEnvironmentVariable($v,$saved[$v],'Process')}}
 }
 @{id=$id;component='Hub'} | ConvertTo-Json | Set-Content "$payload/release.json" -Encoding utf8
 $zip=Join-Path $work 'release.zip';Compress-Archive "$payload/*" $zip
 $hash=(Get-FileHash $zip).Hash
 Invoke-SSH { & ssh -o BatchMode=yes $SSHAlias "New-Item $RemoteRoot/incoming -ItemType Directory -Force | Out-Null" }
 if($LASTEXITCODE -ne 0){throw 'Remote staging failed'}
 # Re-uploading the same file is harmless, so any scp failure is retried.
 for($try=1;$try -le 8;$try++){& scp $zip "${SSHAlias}:$RemoteRoot/incoming/$id.zip";if($LASTEXITCODE -eq 0){break};Start-Sleep -Seconds (3*$try)}
 if($LASTEXITCODE -ne 0){throw 'Upload failed'}
 Invoke-SSH { & ssh -o BatchMode=yes $SSHAlias "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $RemoteRoot/ops/Install-HubRelease.ps1 -Archive $RemoteRoot/incoming/$id.zip -ExpectedHash $hash" }
 if($LASTEXITCODE -ne 0){throw 'Remote deployment failed; inspect rollback and health before retrying'}
 Write-Output 'Deployed Hub. Database and JWT were not overwritten.'
} finally {if(Test-Path $work){Remove-Item $work -Recurse -Force}}
