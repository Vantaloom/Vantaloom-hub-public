# Hub 主机加固手册（安全体检跟进）

2026-10-18 只读体检（issue #2）发现项的逐项处置步骤。**只写步骤、不含任何生产坐标**
——真实主机名/IP/账号见私有运维手册（本机 `docs/private/`，已 gitignore）。

主机侧动手前先跑一次只读复查：`scripts/hub-ops/Test-HubHardening.ps1`（在主机上以管理员
运行，全程 Get-*/Test-* 不改任何东西，退出码 = FAIL 项数）。

## 高

### H1 · RDP 爆破噪声（首选云安全组，主机侧兜底）

1. **根治（云控制台）**：在安全组把 3389 入站来源限制到可信出口 IP 段；22/SSH 同理。
   主机侧做不了这一步。
2. 主机兜底 A——RDP 换非标准端口（立即生效，改完用新端口连接）：

   ```powershell
   Set-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp' PortNumber <新端口>
   # 防火墙放行见 H2；改完先开第二个会话验证再断当前连接
   Restart-Service TermService -Force
   ```

3. 主机兜底 B——防火墙加来源白名单（依赖 H2 先开防火墙）：

   ```powershell
   New-NetFirewallRule -DisplayName 'RDP-allowlist' -Direction Inbound -Protocol TCP `
     -LocalPort 3389 -RemoteAddress <可信IP段> -Action Allow
   New-NetFirewallRule -DisplayName 'RDP-deny-rest' -Direction Inbound -Protocol TCP `
     -LocalPort 3389 -Action Block
   ```

### H1b · SSH 扫描占满预认证名额（主机侧兜底，2026-11-25）

SSH 只允许公钥，扫描器进不来，但它们占着未认证名额（实测一个 IP 挂 7 条），`MaxStartups`
满了 sshd 就随机丢新连接——运维自己的 ssh / scp / 部署也被丢。

1. **已上线**：`scripts/hub-ops/Block-SshScanners.ps1`（计划任务 `VantaloomSshBan`，每 5 分钟）
   把 30 分钟内无效用户 / 认证超限 / 超宽限 ≥3 次的 IP 封 7 天（防火墙规则 `Vantaloom SSH ban`）。
   30 天内成功登录过的 IP 永不封。防火墙只挡新连接，已建立的要等超时自己断。
2. **已上线（2026-11-25，改 sshd_config）**：宽限缩短、总名额放大，认证失败 / 超宽限的来源惩罚
   加长（OpenSSH ≥9.8 自带，日志里的 `srclimit_penalise` 就是它）。改后连续 20 次 SSH 全通（改前 10 次丢 6 次）：

   ```
   LoginGraceTime 15
   MaxStartups 30:30:100
   PerSourcePenalties authfail:600s grace-exceeded:600s max:3600s
   ```

   ⚠️ **别在这台 Windows 上开 `PerSourceMaxStartups`**：加了 `PerSourceMaxStartups 2` 之后，同一来源的
   头两次连接成功，此后每一次都被以 `drop connection #0 ... Maxstartups` 丢掉（`#0` = 当时一条未认证
   连接都没有、22 端口也没有已建立的连接）——会话结束时这个来源的计数没扣回去，名额用完就永远进不来。
   当场把运维自己锁在门外，靠 Vantaloom 跨机命令（`/v1/remote/<machine-id>/shell/run`）删掉这一行恢复。

   改 sshd_config 的步骤：`sshd -t -f <候选>` 校验 → 挂一个 5 分钟后恢复备份并重启 sshd 的 SYSTEM 计划任务 →
   由另一个 SYSTEM 计划任务替换配置并 `Restart-Service sshd`（别在自己的 SSH 会话里重启）→
   **连续开多个**新 SSH 连接验证（只开一两个看不出上面那种计数泄漏）→ 删掉回滚任务。
   `noauth` 惩罚别调高：我们自己被丢的连接也算「连上不认证」。备份在 `C:\ProgramData\ssh\sshd_config.bak-*`。

### H2 · 主机防火墙全关（带回滚安全网开启）

风险：误断 RDP/SSH/中继。先挂一个 N 分钟后自动关回防火墙的计划任务，验证连通再拆。

```powershell
# 1) 安全网：10 分钟后自动关回（验证通过后删除）
$act = New-ScheduledTaskAction -Execute 'powershell.exe' `
  -Argument '-NoProfile -Command "Set-NetFirewallProfile -Profile Domain,Public,Private -Enabled False"'
$trg = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(10)
Register-ScheduledTask 'FirewallSafetyRollback' -Action $act -Trigger $trg -RunLevel Highest -Force

# 2) 先放通命脉端口，再开防火墙
New-NetFirewallRule -DisplayName 'SSH'  -Direction Inbound -Protocol TCP -LocalPort 22   -Action Allow
New-NetFirewallRule -DisplayName 'RDP'  -Direction Inbound -Protocol TCP -LocalPort 3389 -Action Allow
New-NetFirewallRule -DisplayName 'Relay-WSS' -Direction Inbound -Protocol TCP -LocalPort 443 -Action Allow
Set-NetFirewallProfile -Profile Domain,Public,Private -Enabled True `
  -DefaultInboundAction Block -DefaultOutboundAction Allow

# 3) 确认 SSH/RDP/中继都还通，然后：
Unregister-ScheduledTask 'FirewallSafetyRollback' -Confirm:$false
```

### H3 · 补丁停更（要排期重启）

```powershell
Set-Service wuauserv -StartupType Manual; Start-Service wuauserv
# 触发扫描（Server 2022 用 UsoClient；sconfig 里的 Windows Update 交互也行）
UsoClient StartScan; UsoClient StartDownload; UsoClient StartInstall
# 装完安排维护窗口重启；重启前先确认 Hub 是 SYSTEM 任务拉起会自恢复
```

## 中

### M1 · 非 Hub 服务迁离生产机

```powershell
Get-ScheduledTask | ? { $_.State -ne 'Disabled' -and $_.TaskPath -notlike '\Microsoft\*' }
Get-NetTCPConnection -State Listen | ? LocalAddress -in '0.0.0.0','::' | sort LocalPort -Unique
# 逐个确认属主后：Disable-ScheduledTask / Stop-Service + Set-Service -StartupType Disabled
# Hub 本体只有 6050；443 中继与 22 SSH 属必要面
```

### M2 · 停 WinRM

```powershell
Stop-Service WinRM; Set-Service WinRM -StartupType Disabled
# 运维全走 SSH；若哪天要用 winrm quickconfig 可再开
```

### M3 · 停用第二管理员账号

```powershell
Disable-LocalUser -Name <备用管理员名>
```

### M4 · 密码策略

```powershell
net accounts /minpwlen:12 /maxpwage:90 /uniquepw:5
```

## 已确认正常（无需动作）

密钥与数据库 ACL、Defender 实时保护、SMB1 禁用、SSH 仅公钥——体检已确认；
`Test-HubHardening.ps1` 把这几项也做成回归检查，往后每次体检跑一次即可。
