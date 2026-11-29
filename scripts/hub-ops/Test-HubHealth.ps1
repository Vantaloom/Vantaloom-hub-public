param([string]$Root = 'C:\Vantaloom-hub', [switch]$CheckOnly)
$ErrorActionPreference = 'Stop'
$mutex = New-Object Threading.Mutex($false, 'Global\VantaloomHubHealth')
if (-not $mutex.WaitOne(0)) { exit 0 }
try {
    $statusPath = "$Root\ops\health-status.json"
    $state = @{}
    if (Test-Path $statusPath) { try { $old=Get-Content $statusPath -Raw | ConvertFrom-Json; foreach($p in $old.components.PSObject.Properties){$state[$p.Name]=$p.Value} } catch {} }
    $maintenance = (Test-Path "$Root\ops\maintenance.flag") -and ((Get-Item "$Root\ops\maintenance.flag").LastWriteTimeUtc -gt [DateTime]::UtcNow.AddMinutes(-30))
    $results = @{}
    # CPA 于 0.16.63 随转卖模型 API 一起下线，Hub 是现在唯一被探活的组件。
    foreach ($name in 'Hub') {
        $healthy = $false
        try {
            $r=Invoke-RestMethod http://127.0.0.1:6050/api/health -TimeoutSec 5; $healthy=($r.status -eq 'ok' -and $r.service -eq 'vantaloom-hub')
        } catch {}
        $prev = $state[$name]
        $fails = 0; if(-not $healthy){$fails=1;if($prev){$fails=1+[int]$prev.failures}}
        $lastRestart = ''
        if($prev -and $prev.lastRestartUtc){
            if($prev.lastRestartUtc -is [DateTime]){$lastRestart=$prev.lastRestartUtc.ToUniversalTime().ToString('o')}
            else{$lastRestart=[string]$prev.lastRestartUtc}
        }
        $cooldown = $false; if($lastRestart){$cooldown=([DateTime]::Parse($lastRestart).ToUniversalTime() -gt [DateTime]::UtcNow.AddMinutes(-10))}
        if($fails -ge 3 -and -not $cooldown -and -not $maintenance -and -not $CheckOnly) {
            $task = 'VantaloomHub2'; $exe = "$Root\hub\hub.exe"
            if((Get-ScheduledTask $task).Settings.Enabled) {
                Stop-ScheduledTask $task
                Get-CimInstance Win32_Process | Where-Object ExecutablePath -EQ $exe | ForEach-Object {Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue}
                Start-ScheduledTask $task
                $lastRestart=[DateTime]::UtcNow.ToString('o')
                Write-EventLog -LogName Application -Source VantaloomHubOps -EventId 1001 -EntryType Warning -Message "$name restarted after three failed local health probes."
            }
        }
        $results[$name]=@{healthy=$healthy;failures=$fails;lastRestartUtc=$lastRestart}
    }
    foreach($svcName in 'cloudflared','sshd') {
        $svc=Get-Service $svcName -ErrorAction SilentlyContinue
        if($svc -and $svc.Status -eq 'Stopped' -and -not $maintenance -and -not $CheckOnly){Start-Service $svcName -ErrorAction Continue}
        $results[$svcName]=@{healthy=($svc -and (Get-Service $svcName).Status -eq 'Running')}
    }
    $free=(Get-PSDrive C).Free
    $lastBackup=Get-Item "$Root\backups\latest.json" -ErrorAction SilentlyContinue
    $backupFresh=($lastBackup -and $lastBackup.LastWriteTimeUtc -gt [DateTime]::UtcNow.AddHours(-8))
    $report=@{checkedUtc=[DateTime]::UtcNow.ToString('o');maintenance=[bool]$maintenance;components=$results;diskFreeBytes=$free;diskHealthy=($free -gt 5GB);backupFresh=[bool]$backupFresh}
    $report | ConvertTo-Json -Depth 6 | Set-Content "$statusPath.tmp" -Encoding UTF8
    Move-Item "$statusPath.tmp" $statusPath -Force
    if(($free -lt 5GB -or -not $backupFresh) -and (Get-Date).Minute -eq 0){Write-EventLog -LogName Application -Source VantaloomHubOps -EventId 1002 -EntryType Warning -Message 'Hub disk space low or backup older than 8h; inspect health-status.json.'}
    $report | ConvertTo-Json -Depth 6
} finally { $mutex.ReleaseMutex(); $mutex.Dispose() }
