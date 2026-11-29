<#
.SYNOPSIS
  构建内嵌完整静态前端的跨平台 vantaloom-hub 单文件 CLI 安装包与 checksums.txt。
.PARAMETER Version
  发布版本号（例如 0.25.0）。
.PARAMETER LocalOnly
  仅编译当前宿主机平台的 vantaloom-hub 二进制（用于本地快速构建与验收）。
.PARAMETER OutDir
  产物输出目录，默认仓根 dist/。
#>
param(
    [string]$Version = "0.25.0",
    [switch]$LocalOnly,
    [switch]$SkipWebBuild,
    [string]$OutDir = ""
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$WebDir = Join-Path $RepoRoot "web"
$WebOutDir = Join-Path $WebDir "out"
$ServerDir = Join-Path $RepoRoot "server"
$EmbedDistDir = Join-Path $ServerDir "internal\webembed\dist"
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $RepoRoot "dist"
}

if (-not $SkipWebBuild) {
    Write-Host "[build-hub-cli] 正在编译前端静态产物 (web/out)..."
    Push-Location $WebDir
    try {
        pnpm install --frozen-lockfile
        if ($LASTEXITCODE -ne 0) { throw "pnpm install failed ($LASTEXITCODE)" }
        pnpm build
        if ($LASTEXITCODE -ne 0) { throw "pnpm build failed ($LASTEXITCODE)" }
    } finally {
        Pop-Location
    }
}

if (-not (Test-Path (Join-Path $WebOutDir "index.html"))) {
    throw "未找到前端构建产物 $WebOutDir\index.html"
}

Write-Host "[build-hub-cli] 正在注入前端静态资源到 server/internal/webembed/dist..."
Get-ChildItem -Path $EmbedDistDir -Force -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -ne "placeholder.txt" } |
    Remove-Item -Recurse -Force
Copy-Item -Path (Join-Path $WebOutDir "*") -Destination $EmbedDistDir -Recurse -Force

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$LdFlags = "-s -w -X github.com/vantaloom/hub/internal/updater.Version=$Version"

try {
    if ($LocalOnly) {
        $LocalBin = if ($IsWindows -or $env:OS -eq "Windows_NT") { "vantaloom-hub.exe" } else { "vantaloom-hub" }
        $OutBin = Join-Path $OutDir $LocalBin
        Write-Host "[build-hub-cli] 正在编译本机单文件可执行程序 -> $OutBin"
        Push-Location $ServerDir
        try {
            $env:CGO_ENABLED = "0"
            go build -trimpath -ldflags $LdFlags -o $OutBin .
            if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }
        } finally {
            Pop-Location
        }
        Write-Host "[build-hub-cli] 本机构建成功: $OutBin"
        return
    }

    $Targets = @(
        @{ GOOS = "linux";   GOARCH = "amd64"; Ext = "tar.gz"; Bin = "vantaloom-hub" },
        @{ GOOS = "linux";   GOARCH = "arm64"; Ext = "tar.gz"; Bin = "vantaloom-hub" },
        @{ GOOS = "darwin";  GOARCH = "arm64"; Ext = "tar.gz"; Bin = "vantaloom-hub" },
        @{ GOOS = "darwin";  GOARCH = "amd64"; Ext = "tar.gz"; Bin = "vantaloom-hub" },
        @{ GOOS = "windows"; GOARCH = "amd64"; Ext = "zip";    Bin = "vantaloom-hub.exe" }
    )

    $ChecksumLines = @()
    foreach ($t in $Targets) {
        $StageDir = Join-Path $OutDir ("stage_" + $t.GOOS + "_" + $t.GOARCH)
        Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $StageDir
        New-Item -ItemType Directory -Force -Path $StageDir | Out-Null

        $BinPath = Join-Path $StageDir $t.Bin
        Write-Host "[build-hub-cli] 编译 $($t.GOOS)/$($t.GOARCH)..."
        Push-Location $ServerDir
        try {
            $env:CGO_ENABLED = "0"
            $env:GOOS = $t.GOOS
            $env:GOARCH = $t.GOARCH
            go build -trimpath -ldflags $LdFlags -o $BinPath .
            if ($LASTEXITCODE -ne 0) { throw "go build failed for $($t.GOOS)/$($t.GOARCH)" }
        } finally {
            Remove-Item Env:GOOS -ErrorAction SilentlyContinue
            Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
            Pop-Location
        }

        Copy-Item -Path (Join-Path $RepoRoot "README.md") -Destination (Join-Path $StageDir "README.md") -Force
        $ArchiveName = "vantaloom-hub_$($t.GOOS)_$($t.GOARCH).$($t.Ext)"
        $ArchivePath = Join-Path $OutDir $ArchiveName
        Remove-Item -Force -ErrorAction SilentlyContinue $ArchivePath

        if ($t.Ext -eq "zip") {
            Compress-Archive -Path (Join-Path $StageDir "*") -DestinationPath $ArchivePath -Force
        } else {
            tar -czf $ArchivePath -C $StageDir $t.Bin README.md
            if ($LASTEXITCODE -ne 0) { throw "tar failed for $ArchiveName" }
        }
        Remove-Item -Recurse -Force $StageDir

        $Hash = (Get-FileHash -Path $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
        $ChecksumLines += "$Hash  $ArchiveName"
    }

    $ChecksumPath = Join-Path $OutDir "checksums.txt"
    ($ChecksumLines -join "`n") + "`n" | Set-Content -NoNewline -Encoding UTF8 -Path $ChecksumPath
    Write-Host "[build-hub-cli] 全平台安装包与 checksums.txt 已生成于 $OutDir"
} finally {
    Get-ChildItem -Path $EmbedDistDir -Force -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -ne "placeholder.txt" } |
        Remove-Item -Recurse -Force
}
