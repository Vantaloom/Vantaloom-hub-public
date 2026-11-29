param([string]$Root = 'C:\Vantaloom-hub')
$ErrorActionPreference = 'Stop'
$mutex = New-Object Threading.Mutex($false, 'Global\VantaloomHubBackup')
if (-not $mutex.WaitOne(0)) { exit 0 }
$stage = $null
try {
    $backups = Join-Path $Root 'backups'
    New-Item $backups -ItemType Directory -Force | Out-Null
    $id = 'hub-' + (Get-Date).ToUniversalTime().ToString('yyyyMMdd-HHmmss')
    $stage = Join-Path $backups ($id + '.staging')
    New-Item "$stage\hub" -ItemType Directory -Force | Out-Null
    & "$Root\hub-dbtool.exe" -source "$Root\hub\hub.db" -dest "$stage\hub\hub.db"
    if ($LASTEXITCODE -ne 0) { throw 'SQLite snapshot/integrity check failed' }
    foreach ($f in '.jwt-secret','.search-key','.search-url','.smtp-pass','relay-key.pem') {
        if (Test-Path "$Root\hub\$f") { Copy-Item "$Root\hub\$f" "$stage\hub\$f" }
    }
    if (Test-Path "$Root\ops") { Copy-Item "$Root\ops" "$stage\ops" -Recurse }
    Copy-Item "$Root\start-hub.ps1" "$stage\start-hub.ps1"
    @{ createdUtc = [DateTime]::UtcNow.ToString('o'); databaseConsistency = 'SQLite VACUUM INTO + integrity_check'; configConsistency = 'best effort, avoid config edits during backup'; hostName = $env:COMPUTERNAME } | ConvertTo-Json | Set-Content "$stage\manifest.json" -Encoding UTF8
    $zip = Join-Path $backups ($id + '.zip')
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::CreateFromDirectory($stage, $zip)
    $hash = (Get-FileHash $zip -Algorithm SHA256).Hash
    @{ file = [IO.Path]::GetFileName($zip); sha256 = $hash; createdUtc = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json | Set-Content "$backups\latest.json.tmp" -Encoding UTF8
    Move-Item "$backups\latest.json.tmp" "$backups\latest.json" -Force
    Get-ChildItem $backups -Filter 'hub-*.zip' | Sort-Object Name -Descending | Select-Object -Skip 28 | Remove-Item
    Remove-Item "$backups\last-error.txt" -ErrorAction SilentlyContinue
    Write-Output "Backup verified: $id SHA256=$hash"
} catch {
    $_.Exception.Message | Set-Content "$Root\backups\last-error.txt"
    Write-EventLog -LogName Application -Source VantaloomHubOps -EventId 1101 -EntryType Error -Message 'Hub backup failed; inspect restricted backups/last-error.txt' -ErrorAction SilentlyContinue
    throw
} finally {
    if ($stage -and (Test-Path $stage)) { Remove-Item $stage -Recurse -Force }
    $mutex.ReleaseMutex(); $mutex.Dispose()
}
