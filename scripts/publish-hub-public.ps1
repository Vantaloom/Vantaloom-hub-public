# publish-hub-public.ps1 — 把私有仓 main 的单次快照推到公开仓 Vantaloom/Vantaloom-hub-public。
#
# 用法（在私有仓根目录）：
#   pwsh ./scripts/publish-hub-public.ps1
#   pwsh ./scripts/publish-hub-public.ps1 -PublicRepo git@github.com:Vantaloom/Vantaloom-hub-public.git -CommitMessage "sync: hub main @ <sha>"
#
# 行为：
#   1) 校验当前工作区干净且在 main（或显式 -Ref）上；
#   2) git archive 出该提交的完整工作树（不携带任何历史）；
#   3) 推前闸门：扫描密钥文件、私有主机代号/内部域名、>2MB 大二进制，命中即停；
#   4) 在一个临时仓里生成**单条新提交**并 --force 推上公开仓 main——
#      公开仓永远只有同步记录，不回带私有仓历史。
#
# 注意：本脚本不部署 Hub、不触达生产机，只写公开仓。

[CmdletBinding()]
param(
  [string]$PublicRepo = 'git@github.com:Vantaloom/Vantaloom-hub-public.git',
  [string]$Ref = 'main',
  [string]$CommitMessage = '',
  [switch]$Force              # 跳过「工作区脏」检查（排障用，正常别用）
)
$ErrorActionPreference = 'Stop'

# 原生命令不吃 $ErrorActionPreference：每个可能失败的 git/tar 都要查码。
function Assert-Ok($what) {
  if ($LASTEXITCODE -ne 0) { throw "$what 失败（exit $LASTEXITCODE）" }
}

$repoRoot = (git rev-parse --show-toplevel).Trim(); Assert-Ok '定位仓库根'
Set-Location $repoRoot

# ── 1) 取要发布的提交 ────────────────────────────────────────────────────────
$dirty = git status --porcelain
Assert-Ok 'git status'
if ($dirty -and -not $Force) { throw "工作区有未提交改动，先提交或加 -Force 显式跳过。`n$dirty" }
$sha = (git rev-parse $Ref).Trim(); Assert-Ok "git rev-parse $Ref"
$short = $sha.Substring(0, 10)
if (-not $CommitMessage) { $CommitMessage = "sync: Vantaloom-hub main @$short" }
Write-Host "[hub-public] 快照源：$Ref = $sha"

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("hub-public-" + [Guid]::NewGuid().ToString('N').Substring(0,8))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  # ── 2) 解出工作树（无 .git，无历史）。走文件不走管道：PowerShell 7.0–7.3 的
  #       管道会对字节流做文本解码，vtlx 等二进制会被直接写花。 ─────────────────
  $tarPath = Join-Path $tmp 'snapshot.tar'
  git archive --format=tar -o $tarPath $sha; Assert-Ok 'git archive'
  $work = Join-Path $tmp 'work'
  New-Item -ItemType Directory -Path $work | Out-Null
  tar -xf $tarPath -C $work; Assert-Ok 'tar 解包'
  Remove-Item $tarPath
  Write-Host "[hub-public] 已解出工作树到 $work"

  # ── 3) 暂存 + 推前闸门（先 git add，闸门用 git grep --cached 扫暂存内容）────
  git -C $work init -q; Assert-Ok 'git init'
  git -C $work checkout -q -b main; Assert-Ok 'git checkout -b'
  git -C $work add -A; Assert-Ok 'git add'

  $fail = @()
  # 3a) 密钥/凭据形态文件与内容
  $secretFiles = Get-ChildItem $work -Recurse -File -Force |
    Where-Object { $_.Name -match '(?i)(\.jwt-secret|\.pem$|\.key$|id_rsa|id_ed25519|\.env($|\.)|credentials|secret)' }
  foreach ($f in $secretFiles) { $fail += "密钥形态文件：$($f.FullName.Substring($work.Length))" }
  $secretHits = git -C $work grep --cached -nIE 'BEGIN [A-Z ]*PRIVATE KEY|eyJhbGciOi[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9]{20,}|ghp_[A-Za-z0-9]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}' 2>$null
  if ($LASTEXITCODE -eq 0 -and $secretHits) { $fail += "疑似密钥内容：`n$secretHits" }
  # 3b) 私有主机代号 / 内部域名 / 内网地址（公域 vanta.timefiles.online 除外）。
  #     只排除本脚本与说明文档（自身含这些字样）；锁文件照扫——私有 registry
  #     域名/IP 恰是要拦的东西。内网地址限四段八位组（版本号三段不撞），并跳过
  #     测试夹具（*_test.go / tests/ 里的合成地址如 172.16.0.10 不是真基础设施）。
  $selfExcludes = @(':(exclude)scripts/publish-hub-public.ps1', ':(exclude)docs/publishing-hub-public.md')
  $internalHits = git -C $work grep --cached -nIE 'vantaloom-remote|lavm|36\.151\.|38\.244\.|[a-z0-9-]+\.(internal|corp|lan|intranet)\b' -- . $selfExcludes 2>$null
  if ($LASTEXITCODE -eq 0 -and $internalHits) { $fail += "私有主机/内部域名痕迹：`n$internalHits" }
  $ipExcludes = $selfExcludes + @(':(exclude)*_test.go', ':(exclude)*/tests/*')
  $ipHits = git -C $work grep --cached -nIE '\b(10\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}|172\.(1[6-9]|2[0-9]|3[01])\.[0-9]{1,3}\.[0-9]{1,3}|192\.168\.[0-9]{1,3}\.[0-9]{1,3})\b' -- . $ipExcludes 2>$null
  if ($LASTEXITCODE -eq 0 -and $ipHits) { $fail += "内网地址痕迹：`n$ipHits" }
  # 3c) 大二进制（>2MB，GitHub 单文件 100MB 硬限之前的体面线）
  $big = Get-ChildItem $work -Recurse -File -Force | Where-Object { $_.Length -gt 2MB }
  foreach ($f in $big) { $fail += "大二进制（{0:N1} MB）：{1}" -f ($f.Length/1MB), $f.FullName.Substring($work.Length) }
  if ($fail.Count) {
    Write-Host ($fail | ForEach-Object { "  $_" }) -ForegroundColor Red
    throw "推前闸门命中 $($fail.Count) 项，处理后再跑。"
  }
  Write-Host "[hub-public] 闸门通过（无密钥/内网痕迹/大二进制）"

  # ── 4) 单提交推到公开仓 ────────────────────────────────────────────────────
  git -C $work -c user.name='Vantaloom Hub Sync' -c user.email='hub-sync@vantaloom.local' commit -q -m $CommitMessage
  Assert-Ok 'git commit'
  git -C $work remote add public $PublicRepo; Assert-Ok 'git remote add'
  git -C $work push --force public main; Assert-Ok 'git push'
  Write-Host "[hub-public] 已推 $short 快照到 $PublicRepo（main，历史为单条同步提交）" -ForegroundColor Green
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
