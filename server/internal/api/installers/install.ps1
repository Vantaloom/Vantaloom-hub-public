# Vantaloom 1.0.0 Zero-Node.js Portable Windows Installer (GPL-3.0)
# Usage:
#   irm https://hub.example.org/install.ps1 | iex
#   .\install.ps1 [-InstallDir "D:\Vantaloom"] [-Version "1.0.0"] [-SeedUrl "https://.../seed.zip"] [-LocalSeedArchive "C:\path\seed.zip"] [-NoStart]

param(
  [string]$InstallDir = "",
  [string]$Version = "1.0.0",
  [string]$LocalSeedArchive = "",
  [string]$SeedUrl = "",
  [string]$ExpectedSha256 = "",
  [switch]$NoStart,
  [switch]$SkipPath
)

$ErrorActionPreference = "Stop"

function Resolve-DefaultInstallDir {
  if ($InstallDir -ne "") {
    return [System.IO.Path]::GetFullPath($InstallDir)
  }
  if (Test-Path "D:\") {
    return "D:\Vantaloom"
  }
  if ($env:LOCALAPPDATA) {
    return (Join-Path $env:LOCALAPPDATA "Vantaloom")
  }
  return (Join-Path $HOME "Vantaloom")
}

function Test-IsLegacyVantaloomRoot([string]$Dir) {
  if (-not (Test-Path $Dir)) { return $false }
  # New v1.0.0 portable layout has `runtime\plugins` or `vantaloom.exe` at root without legacy `bin\vantaloom-api.exe`.
  $legacyApi = Join-Path $Dir "bin\vantaloom-api.exe"
  $legacyAgent = Join-Path $Dir "bin\vantaloom-agent.exe"
  $legacyMarker = Join-Path $Dir "data\conversation-storage-v1"
  return ((Test-Path $legacyApi) -or (Test-Path $legacyAgent) -or (Test-Path $legacyMarker))
}

function Stop-ProcessesUnderDir([string]$Dir) {
  $cleanPrefix = ([System.IO.Path]::GetFullPath($Dir)).TrimEnd('\') + '\'
  Get-Process -ErrorAction SilentlyContinue | ForEach-Object {
    try {
      $pPath = $_.Path
      if ($pPath -and $pPath.StartsWith($cleanPrefix, [System.StringComparison]::OrdinalIgnoreCase)) {
        Write-Host "[Vantaloom] Stopping running process $($_.ProcessName) (PID $($_.Id)) under $Dir..."
        Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
      }
    } catch {}
  }
  Start-Sleep -Milliseconds 400
}

function Migrate-LegacyInstallation([string]$TargetDir) {
  if (-not (Test-IsLegacyVantaloomRoot $TargetDir)) {
    return
  }
  $legacyDir = "$TargetDir-legacy"
  if (Test-Path $legacyDir) {
    $stamp = Get-Date -Format "yyyyMMdd-HHmmss"
    $legacyDir = "$TargetDir-legacy-$stamp"
  }
  Write-Host "[Vantaloom] Detected legacy installation at $TargetDir -> preserving as $legacyDir..."
  Stop-ProcessesUnderDir $TargetDir
  Move-Item -Path $TargetDir -Destination $legacyDir -Force

  # Rewrite autostart.vbs inside legacy directory if present so any old paths point to $legacyDir
  $vbsPath = Join-Path $legacyDir "autostart.vbs"
  if (Test-Path $vbsPath) {
    $raw = Get-Content -Path $vbsPath -Raw
    $updated = $raw.Replace($TargetDir, $legacyDir)
    Set-Content -Path $vbsPath -Value $updated -Encoding Unicode
  }

  # Create VANTALOOM_HOME-isolated legacy launcher so running old Vantaloom never pollutes new $TargetDir
  $wrapperCmd = Join-Path $legacyDir "Vantaloom-legacy.cmd"
  $cmdBody = @"
@echo off
setlocal
set "VANTALOOM_HOME=%~dp0."
set "VANTALOOM_DATA_DIR=%~dp0data"
if exist "%~dp0Vantaloom.exe" (
  start "" "%~dp0Vantaloom.exe" %*
) else if exist "%~dp0bin\vantaloom-api.exe" (
  start "" "%~dp0bin\vantaloom-api.exe" %*
)
"@
  Set-Content -Path $wrapperCmd -Value $cmdBody -Encoding ASCII
  Write-Host "[Vantaloom] Legacy installation isolated at $legacyDir (launcher: Vantaloom-legacy.cmd)."
}

$TargetRoot = Resolve-DefaultInstallDir
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "x64" }
$goArch = if ($arch -eq "arm64") { "arm64" } else { "amd64" }

$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("vtl-install-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $tempDir | Out-Null

try {
  $archivePath = ""
  if ($LocalSeedArchive -ne "") {
    if (-not (Test-Path $LocalSeedArchive)) {
      throw "LocalSeedArchive not found: $LocalSeedArchive"
    }
    $archivePath = (Resolve-Path $LocalSeedArchive).Path
    if (!$ExpectedSha256) {
      $ExpectedSha256 = ((Get-Content -LiteralPath "$archivePath.sha256" -Raw) -split '\s+')[0]
    }
  } elseif ($SeedUrl -ne "") {
    $ext = if ($SeedUrl.EndsWith(".tgz") -or $SeedUrl.EndsWith(".tar.gz")) { ".tgz" } else { ".zip" }
    $cand = Join-Path $tempDir ("seed" + $ext)
    Write-Host "[Vantaloom] Downloading seed from $SeedUrl ..."
    Invoke-WebRequest -Uri $SeedUrl -OutFile $cand -UseBasicParsing -TimeoutSec 60
    if ((Get-Item $cand).Length -le 1024) {
      throw "Explicit -SeedUrl returned empty/invalid archive: $SeedUrl"
    }
    $archivePath = $cand
    if (!$ExpectedSha256) {
      $ExpectedSha256 = ((Invoke-RestMethod -Uri "$SeedUrl.sha256" -TimeoutSec 30) -split '\s+')[0]
    }
  } else {
    $mirrors = @(
      "https://github.com/Vantaloom/Vantaloom-releases/releases/download/v$Version/vantaloom-seed-windows-$goArch.zip",
      "https://registry.npmmirror.com/@vantaloom/seed-win32-$arch/-/seed-win32-$arch-$Version.tgz",
      "https://registry.npmjs.org/@vantaloom/seed-win32-$arch/-/seed-win32-$arch-$Version.tgz"
    )
    $jobs = @()
    try {
      foreach ($url in $mirrors) {
        $cand = Join-Path $tempDir ("seed-$($jobs.Count)" + [IO.Path]::GetExtension($url))
        $digestUrl = "$url.sha256"
        $backupDigestUrl = ""
        if ($url.EndsWith(".tgz")) {
          $digestUrl = "https://github.com/Vantaloom/Vantaloom-releases/releases/download/v$Version/seed-win32-$arch-$Version.tgz.sha256"
        }
        $jobs += Start-Job -ArgumentList $url,$cand,$digestUrl,$ExpectedSha256,$backupDigestUrl -ScriptBlock {
          param($source,$destination,$digestUrl,$digest,$backupDigestUrl)
          $ErrorActionPreference = "Stop"
          $ProgressPreference = "SilentlyContinue"
          Invoke-WebRequest -Uri $source -OutFile $destination -UseBasicParsing -TimeoutSec 60 -ErrorAction Stop
          if ((Get-Item $destination).Length -gt 1024) {
            if (!$digest) {
              try {
                $digest = ((Invoke-RestMethod -Uri $digestUrl -TimeoutSec 30) -split '\s+')[0]
              } catch {
                if (!$backupDigestUrl) { throw }
                $digest = ((Invoke-RestMethod -Uri $backupDigestUrl -TimeoutSec 30) -split '\s+')[0]
              }
            }
            if ($digest -notmatch '^[a-f0-9]{64}$' -or (Get-FileHash $destination).Hash -ne $digest) {
              throw "Invalid seed checksum"
            }
            & tar.exe -tf $destination 2>$null | Out-Null
            if ($LASTEXITCODE -eq 0) { return $destination }
          }
        }
      }
      $pending = $jobs
      while ($pending.Count -gt 0) {
        $done = Wait-Job -Job $pending -Any
        $result = Receive-Job $done -ErrorAction SilentlyContinue
        if ($result) { $archivePath = [string]$result; break }
        Write-Host "[Vantaloom] Mirror failed: $($mirrors[[array]::IndexOf($jobs, $done)])"
        $pending = @($pending | Where-Object Id -ne $done.Id)
      }
    } finally {
      if ($jobs.Count) { Remove-Job $jobs -Force }
    }
    if ($archivePath -eq "") {
      throw "All download mirrors failed for Vantaloom $Version (windows/$goArch)."
    }
  }

  if ($LocalSeedArchive -or $SeedUrl) {
    if ($ExpectedSha256 -notmatch '^[a-f0-9]{64}$') { throw "Missing seed checksum" }
    $actual = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $ExpectedSha256.ToLowerInvariant()) {
      throw "SHA256 mismatch: got $actual, expected $ExpectedSha256"
    }
  }

  $extractDir = Join-Path $tempDir "unpack"
  New-Item -ItemType Directory -Force -Path $extractDir | Out-Null
  if ($archivePath.EndsWith(".tgz") -or $archivePath.EndsWith(".tar.gz")) {
    & tar.exe -xzf $archivePath -C $extractDir
    if ($LASTEXITCODE -ne 0) { throw "Invalid seed archive" }
    $pkgDir = Join-Path $extractDir "package"
    $copySrc = if (Test-Path $pkgDir) { $pkgDir } else { $extractDir }
  } else {
    Expand-Archive -Path $archivePath -DestinationPath $extractDir -Force
    $copySrc = $extractDir
  }
  if (-not (Test-Path (Join-Path $copySrc "vantaloom.exe") -PathType Leaf)) { throw "Missing kernel in seed" }
  & (Join-Path $copySrc "vantaloom.exe") verify-seed
  if ($LASTEXITCODE -ne 0) { throw "Seed validation failed" }
  Migrate-LegacyInstallation $TargetRoot
  if (Test-Path (Join-Path $TargetRoot "vantaloom.exe")) {
    & (Join-Path $TargetRoot "vantaloom.exe") stop | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Could not stop Vantaloom" }
  }
  New-Item -ItemType Directory -Force -Path $TargetRoot | Out-Null
  Copy-Item -Path (Join-Path $copySrc "*") -Destination $TargetRoot -Recurse -Force
  $vtlExe = Join-Path $TargetRoot "vantaloom.exe"
  if (-not (Test-Path $vtlExe)) {
    throw "Unpacked seed missing vantaloom.exe at $TargetRoot"
  }

  if (-not $SkipPath) {
    $curPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = if ($curPath) { $curPath -split ";" | Where-Object { $_ -ne "" } } else { @() }
    if (-not ($parts | Where-Object { $_ -ieq $TargetRoot })) {
      $nextPath = (@($TargetRoot) + $parts) -join ";"
      [Environment]::SetEnvironmentVariable("Path", $nextPath, "User")
    }
    $kernelDir = Join-Path $TargetRoot "kernel"
    New-Item -ItemType Directory -Force -Path $kernelDir | Out-Null
    $integJson = @{
      lastKnownRoot = $TargetRoot
      autostartEnabled = $false
      pathRegistered = $true
    } | ConvertTo-Json
    $integrationPath = Join-Path $kernelDir "host-integration.json"
    if (-not (Test-Path $integrationPath)) {
      [IO.File]::WriteAllText($integrationPath, $integJson)
    }
    if (-not (($env:Path -split ";") -contains $TargetRoot)) { $env:Path = "$TargetRoot;$env:Path" }
  }

  Write-Host "[Vantaloom] Installed Vantaloom $Version to $TargetRoot"
  if (-not $NoStart) {
    & $vtlExe start --open
  }
} finally {
  Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
}
