# Off-machine backup pull. Uses key FILE, never private key text in environment.
#
# PUBLIC-SAFE: the production SSH target, public domain and local key paths are NOT
# hardcoded. They come from parameters or the environment:
#   VANTALOOM_HUB_SSH (user@host) or VANTALOOM_HUB_SSH_ALIAS (an ssh config alias)
#   VANTALOOM_HUB_SSH_KEY_PATH   the key FILE; known_hosts defaults to its sibling
#                                known_hosts_<suffix> (or VANTALOOM_HUB_SSH_KNOWN_HOSTS)
#   VANTALOOM_HUB_URL            optional: public base URL for the HTTPS health probe
#   VANTALOOM_HUB_BACKUP_DIR     optional: local destination directory
# Anything required that is missing fails the run loudly (last-error.txt + non-zero
# exit) instead of silently trying a placeholder host.
param(
 [string]$Destination=$(if($env:VANTALOOM_HUB_BACKUP_DIR){$env:VANTALOOM_HUB_BACKUP_DIR}else{'D:\Vantaloom\backups\hub'}),
 [string]$KeyPath=$(if($env:VANTALOOM_HUB_SSH_KEY_PATH){$env:VANTALOOM_HUB_SSH_KEY_PATH}else{''}),
 [string]$KnownHosts=$(if($env:VANTALOOM_HUB_SSH_KNOWN_HOSTS){$env:VANTALOOM_HUB_SSH_KNOWN_HOSTS}else{''}),
 [string]$SshTarget=$(if($env:VANTALOOM_HUB_SSH){$env:VANTALOOM_HUB_SSH}elseif($env:VANTALOOM_HUB_SSH_ALIAS){$env:VANTALOOM_HUB_SSH_ALIAS}else{''}),
 [string]$HealthUrl=$(if($env:VANTALOOM_HUB_URL){"$($env:VANTALOOM_HUB_URL.TrimEnd('/'))/api/health"}else{''}),
 [string]$RemoteRoot='C:/Vantaloom-hub'
)
$ErrorActionPreference='Stop'
New-Item $Destination -ItemType Directory -Force | Out-Null
# known_hosts defaults to the key's sibling: id_<type>_<x> -> known_hosts_<x>.
if(-not $KnownHosts -and $KeyPath){
 $KnownHosts=Join-Path (Split-Path $KeyPath -Parent) ((Split-Path $KeyPath -Leaf) -replace '^id_[a-z0-9]+_','known_hosts_')
}
$missing=@()
if(-not $SshTarget){$missing+='VANTALOOM_HUB_SSH or VANTALOOM_HUB_SSH_ALIAS'}
if(-not $KeyPath -or -not (Test-Path $KeyPath)){$missing+='VANTALOOM_HUB_SSH_KEY_PATH (an existing key file)'}
if(-not $KnownHosts -or -not (Test-Path $KnownHosts)){$missing+='VANTALOOM_HUB_SSH_KNOWN_HOSTS (an existing known_hosts file)'}
if($missing.Count -gt 0){
 $message='Offsite backup is not configured: set '+($missing -join '; ')
 $message | Set-Content "$Destination\last-error.txt"
 throw $message
}
$mutex=New-Object Threading.Mutex($false,'Global\VantaloomHubOffsite')
if(-not $mutex.WaitOne(0)){exit 0}
try {
 $opts=@('-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o',"UserKnownHostsFile=$KnownHosts",'-o','IdentitiesOnly=yes','-o','ConnectTimeout=15','-o','ServerAliveInterval=15','-o','ServerAliveCountMax=3','-i',$KeyPath)
 $raw=& ssh @opts $SshTarget "Get-Content $RemoteRoot/backups/latest.json -Raw"
 if($LASTEXITCODE -ne 0){throw 'Could not read remote backup manifest'}
 $meta=$raw | ConvertFrom-Json
 if($meta.file -notmatch '^hub-\d{8}-\d{6}\.zip$' -or $meta.sha256 -notmatch '^[a-fA-F0-9]{64}$'){throw 'Invalid backup manifest'}
 $target=Join-Path $Destination $meta.file
 if(-not(Test-Path $target) -or (Get-FileHash $target).Hash -ne $meta.sha256){
  & scp @opts "${SshTarget}:$RemoteRoot/backups/$($meta.file)" "$target.partial"
  if($LASTEXITCODE -ne 0){throw 'Backup download failed'}
  if((Get-FileHash "$target.partial").Hash -ne $meta.sha256){throw 'Backup checksum mismatch'}
  Move-Item "$target.partial" $target -Force
 }
 # $null = not checked (no public URL configured); $false = checked and unhealthy.
 $publicOK=$null
 if($HealthUrl){
  $publicOK=$false
  try{$publicOK=((Invoke-RestMethod $HealthUrl -TimeoutSec 15).status -eq 'ok')}catch{}
 }
 @{file=$meta.file;sha256=$meta.sha256;verifiedUtc=[DateTime]::UtcNow.ToString('o');sourceCreatedUtc=$meta.createdUtc;publicHealthy=$publicOK} | ConvertTo-Json | Set-Content "$Destination\status.json" -Encoding UTF8
 Get-ChildItem $Destination -Filter 'hub-*.zip' | Sort-Object Name -Descending | Select-Object -Skip 28 | Remove-Item
 Remove-Item "$Destination\last-error.txt" -ErrorAction SilentlyContinue
 Write-Output "Offsite backup verified: $($meta.file); HTTPS healthy=$publicOK"
} catch { $_.Exception.Message | Set-Content "$Destination\last-error.txt"; throw }
finally{$mutex.ReleaseMutex();$mutex.Dispose()}
