# Vantaloom Hub — Windows PowerShell 一键安装脚本
# 用法:
#   irm https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.ps1 | iex
# 国内网络加速:
#   $env:VANTALOOM_HUB_MIRROR="https://ghfast.top/"; irm https://ghfast.top/https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.ps1 | iex

$ErrorActionPreference = "Stop"

$Repo = "Vantaloom/Vantaloom-hub-public"
$AssetName = "vantaloom-hub_windows_amd64.zip"
$PreferredMirror = if ($env:VANTALOOM_HUB_MIRROR) { $env:VANTALOOM_HUB_MIRROR.Trim() } else { "" }

$Mirrors = @()
if ($PreferredMirror -ne "") { $Mirrors += $PreferredMirror }
$Mirrors += ""
$Mirrors += "https://ghfast.top/"
$Mirrors += "https://gh-proxy.com/"
$Mirrors = $Mirrors | Select-Object -Unique

function Write-HubInfo([string]$Msg) {
    Write-Host "[vantaloom-hub] $Msg"
}

function Invoke-MirrorDownload([string]$TargetUrl, [string]$DestFile) {
    foreach ($m in $Mirrors) {
        $url = if ($m -eq "") { $TargetUrl } else { ($m.TrimEnd("/") + "/" + $TargetUrl) }
        try {
            Invoke-WebRequest -Uri $url -OutFile $DestFile -UseBasicParsing -TimeoutSec 120
            return $m
        } catch {
            continue
        }
    }
    throw "无法从 GitHub 或镜像下载: $TargetUrl"
}

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("vantaloom-hub-install-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
    $Tag = ""
    if ($env:VANTALOOM_HUB_VERSION) {
        $v = $env:VANTALOOM_HUB_VERSION.Trim().TrimStart("v", "V")
        $Tag = "v$v"
    } else {
        Write-HubInfo "正在查询 $Repo 最新 Release 版本..."
        $JsonFile = Join-Path $TmpDir "latest.json"
        try {
            $null = Invoke-MirrorDownload "https://api.github.com/repos/$Repo/releases/latest" $JsonFile
            $Meta = Get-Content -Raw -Path $JsonFile | ConvertFrom-Json
            $Tag = [string]$Meta.tag_name
        } catch {
            $Tag = ""
        }
    }
    if ([string]::IsNullOrWhiteSpace($Tag)) {
        throw "无法获取最新版本号，请检查网络或设置 `$env:VANTALOOM_HUB_MIRROR"
    }

    Write-HubInfo "准备安装版本: $Tag"
    $BaseDl = "https://github.com/$Repo/releases/download/$Tag"
    $ChecksumsFile = Join-Path $TmpDir "checksums.txt"
    $ZipFile = Join-Path $TmpDir $AssetName

    $null = Invoke-MirrorDownload "$BaseDl/checksums.txt" $ChecksumsFile
    $UsedMirror = Invoke-MirrorDownload "$BaseDl/$AssetName" $ZipFile

    $ExpectedHash = ""
    foreach ($line in (Get-Content -Path $ChecksumsFile)) {
        $parts = ($line.Trim() -split "\s+")
        if ($parts.Count -ge 2) {
            $fileCol = $parts[$parts.Count - 1].TrimStart("*")
            if ($fileCol -eq $AssetName) {
                $ExpectedHash = $parts[0].ToLowerInvariant()
                break
            }
        }
    }
    if ($ExpectedHash.Length -ne 64) {
        throw "checksums.txt 中未找到 $AssetName 的有效 SHA-256"
    }

    $ActualHash = (Get-FileHash -Path $ZipFile -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($ActualHash -ne $ExpectedHash) {
        throw "SHA-256 校验失败（期望 $ExpectedHash，实际 $ActualHash），已拒绝安装"
    }
    Write-HubInfo "SHA-256 完整性校验通过"

    $ExtractDir = Join-Path $TmpDir "extracted"
    Expand-Archive -Path $ZipFile -DestinationPath $ExtractDir -Force
    $ExeSource = Join-Path $ExtractDir "vantaloom-hub.exe"
    if (-not (Test-Path $ExeSource)) {
        throw "安装包中未找到 vantaloom-hub.exe"
    }

    $InstallDir = if ($env:VANTALOOM_HUB_INSTALL_DIR) {
        $env:VANTALOOM_HUB_INSTALL_DIR
    } else {
        Join-Path $env:LOCALAPPDATA "Programs\VantaloomHub\bin"
    }
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

    $TargetExe = Join-Path $InstallDir "vantaloom-hub.exe"
    if (Test-Path $TargetExe) {
        $OldExe = "$TargetExe.old"
        Remove-Item -Force -ErrorAction SilentlyContinue $OldExe
        Move-Item -Force -Path $TargetExe -Destination $OldExe
    }
    Copy-Item -Force -Path $ExeSource -Destination $TargetExe

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $PathEntries = ($UserPath -split ";") | Where-Object { $_ -ne "" }
    if ($PathEntries -notcontains $InstallDir) {
        $NewUserPath = if ([string]::IsNullOrWhiteSpace($UserPath)) { $InstallDir } else { "$UserPath;$InstallDir" }
        [Environment]::SetEnvironmentVariable("Path", $NewUserPath, "User")
        $env:Path = "$env:Path;$InstallDir"
        Write-HubInfo "已将 $InstallDir 添加到当前用户 PATH"
    }

    Write-HubInfo "安装完成: $TargetExe"
    Write-Host ""
    Write-Host "下一步:"
    Write-Host "  1. 启动常驻服务:       vantaloom-hub          (或指定本机内部运维端口: vantaloom-hub --port 9800)"
    Write-Host "  2. 本机扫码初始化 2FA: 打开 http://127.0.0.1:9800"
    Write-Host "  3. 查看状态 / 自更新:  vantaloom-hub status   |   vantaloom-hub update"
} finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $TmpDir
}
