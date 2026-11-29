# Vantaloom Hub

Vantaloom 多机协同与中继控制中心服务端，内置完整的用户/机器鉴权目录、WebSocket 信令、QUIC/WSS 加密中继、云空间桥接、官方模型计费网关与响应式 Web 控制台。

`vantaloom-hub` 以零外部依赖的跨平台单文件 CLI 分发，内置常驻看门狗守护进程、本机无密码 2FA 运维台与 GitHub Release 在线自更新。

---

## 一行命令安装

### Linux / macOS

```bash
curl -fsSL https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.sh | sh
```

国内服务器加速安装（自动校验官方 `checksums.txt` SHA-256 签名）：

```bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.sh | VANTALOOM_HUB_MIRROR=https://ghfast.top/ sh
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.ps1 | iex
```

国内网络加速安装：

```powershell
$env:VANTALOOM_HUB_MIRROR="https://ghfast.top/"; irm https://ghfast.top/https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.ps1 | iex
```

---

## 快速启动与首次初始化

### 1. 启动常驻守护服务

直接执行命令（不带端口参数时默认使用 `9800` 作为**仅限本机访问的内部运维 WebUI 端口**）：

```bash
vantaloom-hub
# 或显式指定内部运维端口：
vantaloom-hub --port 9850
```

端口冲突自动处理规则：
- 若目标端口已被 **Vantaloom Hub** 自身常驻进程占用，直接附着并输出当前运行状态（执行 `vantaloom-hub restart` 则平滑接管重启）。
- 若目标端口被**其他非 Hub 程序**占用，自动向后顺延避退至空闲本机回环端口并给出提示。
- 服务启动后由后台常驻看门狗守护：进程异常退出自动按指数退避拉起，无响应死锁自动回收，日志按 `10 MiB × 5` 自动轮转。

### 2. 打开本机内部运维 WebUI 完成 2FA 绑定

在服务器本机浏览器打开启动提示中的地址（默认 `http://127.0.0.1:9800`）。

- 若部署在无桌面的远程云服务器上，在本地电脑执行一条 SSH 本地端口转发即可安全打开：
  ```bash
  ssh -L 9800:127.0.0.1:9800 root@203.0.113.10
  ```
- **无密码 2FA 认证**：首次进入页面会展示二维码，使用手机身份验证器（Microsoft / Google Authenticator、1Password、Bitwarden 等）扫码并输入 6 位动态码即可完成初始化，同时生成 8 个一次性恢复码。后续访问仅需输入 6 位动态码解锁。

### 3. 配置对外端口、内置 SMTP 发信与更新包镜像（即时热生效）

进入本机内部运维台后，在 **「监听与设置」** 面板可直接修改并热生效：
- **绑定网卡 / IP 与对外端口**：默认 `0.0.0.0:6050`（监听所有 IPv4 网卡对外提供服务），也可切换为双栈 `::`、指定物理网卡 IP，或仅 `127.0.0.1`（配合 Nginx / Cloudflare Tunnel 反代），点击 **「立即生效」** 后无需重启进程即可完成热切换。
- **内置 SMTP 发信服务**：直接在页面填写 SMTP 服务器（如 `smtp.qq.com` / `smtp.163.com` / 企业邮 / Resend）、端口与发信授权码（AES-GCM 加密入库，不落明文配置），支持一键发送连通性测试邮件及自定义注册邮箱后缀白名单，配置后无需任何外部环境变量即刻生效。
- **Vantaloom 本体 npm 更新包镜像缓存（默认关闭）**：开启后按设定周期定时检测 npm 官方源的 Vantaloom 最新运行时包（`win32-x64` / `darwin-arm64` / `linux-x64` 与 CLI），经 SHA-512 完整性强校验后预拉取至本地，并通过 `/api/npm-mirror` 对外提供标准兼容的断点续传镜像源，方便客户端在其他源较慢时直接经由 Hub 高速更新。

随后即可通过对外端口（或反向代理域名）注册第一个账号——全站首个注册账号将自动获得日常管理后台权限。

---

## CLI 常用命令

```bash
vantaloom-hub                        # 启动常驻守护服务（默认本机运维端口 9800）
vantaloom-hub start --port 9850      # 指定本机内部运维端口启动
vantaloom-hub status                 # 查看看门狗、工作进程、内部端口与对外监听状态
vantaloom-hub logs -n 100 -f         # 实时查看轮转运行日志
vantaloom-hub restart                # 平滑重启常驻服务
vantaloom-hub stop                   # 安全停止常驻服务
vantaloom-hub update                 # 从 GitHub Release 在线自更新并自动重启（内置国内镜像回退）
vantaloom-hub update --mirror https://ghfast.top/   # 指定优先加速镜像更新
vantaloom-hub service install        # 注册系统级开机自启 (Linux systemd / macOS launchd / Windows 计划任务)
vantaloom-hub service uninstall      # 移除开机自启服务
vantaloom-hub reset-2fa              # 手机验证器与恢复码均遗失时，在服务器终端重置内部运维 2FA
```

默认数据与日志目录位于 `~/.vantaloom-hub`（可通过环境变量 `VANTALOOM_HUB_HOME` 或 `--data-dir` 参数自定义）。

---

## 安全与应急响应

内部运维台（`127.0.0.1:<port>`）具备严格的回环源校验、DNS Rebinding 防护与防跨站请求头保护，专用于初始配置与高危应急处置：

1. **管理员账号被盗应急接管**：在内部运维台 **「应急账号接管」** 页可无条件强制撤销任意管理员权限、禁用账号、强制重置密码、清除用户 2FA 或彻底删除账号，所有处置均会立即作废目标账号已签发的全部令牌并断开在线设备。
2. **全站令牌一键吊销**：在 **「健康、安全与日志」** 页点击 **「全站吊销」**，可在不破坏已绑定 2FA 密钥的前提下，瞬间使全站所有存量登录会话与长连接失效。

---

## 从源码构建（开发者）

仓库目录结构：
- `server/`：Go 后端、常驻看门狗守护进程、内部运维端与 CLI（`github.com/vantaloom/hub`）
- `web/`：品牌主页、扩展文档/商店、个人与管理双模控制台及本机内部运维前端（产出 `web/out/`）
- `scripts/`：单文件跨平台打包脚本（`build-hub-cli.ps1`）、一键安装脚本（`install.sh` / `install.ps1`）与部署工具
- `contracts/`：跨仓共享 JSON 契约金样（修改契约须与客户端主仓同步验证，且勿改动 `server/internal/relay` 包路径）

本地编译与测试：

```powershell
# 运行全量后端单元测试
cd server
go test ./...

# 构建内嵌完整前端的本机单文件 CLI (产出至 dist/vantaloom-hub[.exe])
pwsh ./scripts/build-hub-cli.ps1 -LocalOnly

# 构建全平台 Release 归档包与 checksums.txt
pwsh ./scripts/build-hub-cli.ps1 -Version 0.25.0
```
