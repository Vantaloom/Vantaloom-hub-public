# hub-portwatch — Hub 机器上的端口管家

一个常驻的小程序（Windows，SYSTEM 计划任务 `VantaloomPortWatch`），网页界面只听 `127.0.0.1:9890`：

- **端口**：每个在监听的 TCP / UDP 端口绑在哪（所有网卡 / 仅本机 / 某个网卡）、归哪个进程、哪个 Windows 服务、
  哪个计划任务（正在跑的任务的进程，往下按父子关系认领）、是干什么的（`ports.json`）。`ports.json` 里标了
  `expected` 的端口没在监听时会单独提示。
- **流量**：ETW 实时会话订阅 `Microsoft-Windows-Kernel-Network`（资源监视器的网络页同源），TCP 与 UDP 的每次
  收发都有字节数、本机 / 对端地址端口、进程号。按监听端口记账（总量、今日、每分钟曲线、对端），本机连出去的
  按「进程 + 对端」记。连接（TCP）/ 会话（UDP，按对端、闲 2 分钟算结束）结束时写进 `logs/YYYY-MM-DD.jsonl`。
- **开关**：Windows 防火墙的入站拦截规则（组「Vantaloom PortWatch」）。防火墙原来是关的话，「启用端口开关」
  先把默认动作设成放行再打开防火墙；之后关一个端口 = 加一条只拦它的规则。管理通道（`lifeline`）关之前要输入
  「关闭」确认，且不许把最后一条开着的管理通道也关掉。

## 文件

| 文件 | 内容 |
|---|---|
| `model.go` | 与平台无关：端口说明（`ports.json`）、ETW 载荷解析、流量记账。有单测 |
| `etw_windows.go` | ETW 实时会话（advapi32，结构体按 SDK 的 x64 布局手写，`init` 里核对大小） |
| `inventory_windows.go` | TCP / UDP 表、进程、服务、计划任务 |
| `firewall_windows.go` | 防火墙状态与规则（PowerShell NetSecurity） |
| `main_windows.go` | 组装、HTTP 接口、日志；`-probe 15s` 调试模式（打印各端口流量与原始事件后退出） |
| `ui.html` | 界面（内嵌，不依赖外部资源） |

ETW 载荷的方向是**实测**出来的：TCP 事件不管收发，`daddr/dport` 都是对端；UDP 的「收到」反过来
（`daddr` 是本机）。改解析之前先在目标机器上 `-probe` 看一眼原始事件。

## 安全

- 界面能开关防火墙，所以只许听回环地址（启动时检查），`Host` 只认 `127.0.0.1` / `localhost` / `::1`（挡 DNS 重绑定），
  写操作要带 `X-PortWatch: 1` 头（挡别的网页跨站提交）。
- 远程用 ssh 端口转发打开：`scripts/hub-ops/Open-PortWatch.ps1`。

## 装 / 更新

```powershell
.\scripts\hub-ops\Install-PortWatch.ps1 -PortsFile <机器自己的 ports.json>   # 例子：scripts/hub-ops/portwatch-ports.example.json
.\scripts\hub-ops\Open-PortWatch.ps1
```
