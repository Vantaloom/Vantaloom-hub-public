import { Bot, Layers, Network, Puzzle, Server, Terminal } from "lucide-react"
import type { DocArticle } from "./docsTypes"

export const CORE_DOCS_ARTICLES: DocArticle[] = [
  /* ───────────────────────────────────────────────────────────────────────────
   * 1. 快速开始 / Quickstart
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "quickstart",
    category: { en: "Getting Started", zh: "快速上手" },
    title: { en: "Quickstart", zh: "快速开始" },
    description: {
      en: "Download Vantaloom Desktop or install @vantaloom/cli, connect your first model route, and open your local workspace on 127.0.0.1:8780 in under two minutes.",
      zh: "下载 Vantaloom 桌面客户端或通过 @vantaloom/cli 安装本地运行时，接入首个模型渠道，两分钟内打开 127.0.0.1:8780 本地工作台。",
    },
    readTime: { en: "3 min read", zh: "约 3 分钟阅读" },
    sections: [
      {
        id: "download-install",
        heading: { en: "1. Download or install the local runtime", zh: "1. 下载客户端或安装本地运行时" },
        paragraphs: [
          {
            en: "Vantaloom runs as a single local Go binary (`vantaloom-api`) on your own hardware. It serves the web workspace, native ConPTY/PTY terminals, Git workspace, and plugin host directly on `127.0.0.1:8780` with zero cloud lock-in.",
            zh: "Vantaloom 以单一本地 Go 进程（`vantaloom-api`）运行在你自己的硬件上，直接在 `127.0.0.1:8780` 托管 Web 工作台、原生 ConPTY/PTY 终端、Git 工作区与插件宿主，零云端锁定。",
          },
          {
            en: "Pick your platform below to download the installer directly, or install via `@vantaloom/cli` on npm:",
            zh: "在下方选择你的操作系统直接下载安装包，或通过 npm CLI 一行安装：",
          },
        ],
        platformDownloadWidget: true,
        figures: [
          {
            src: "/docs-shots/workspace-conversation.png",
            alt: { en: "Vantaloom local workspace conversation view", zh: "Vantaloom 本地工作台对话界面实拍" },
            badge: { en: "Real UI · Light Mode", zh: "实机截图 · 亮色工作台" },
            caption: {
              en: "Vantaloom local workspace: Projects & Agents sidebar on the left, structured Markdown/code delivery in the center, and target machine + workspace + model composer at the bottom.",
              zh: "Vantaloom 本地工作台：左侧在「工程」与「智能体」视图间切换，中间呈现代码与富文本交付，底部编排器可直接选定执行机器、工作目录与模型路由。",
            },
          },
        ],
      },
      {
        id: "connect-model",
        heading: { en: "2. Connect your first model route", zh: "2. 接入你的首个模型路由" },
        paragraphs: [
          {
            en: "Open the bottom-left account menu → **Settings** → **Model Routes** (`模型路由`). Follow the complete four-step chain below from picking a provider protocol to sending your first verified prompt:",
            zh: "点击左下角菜单进入「设置 → 模型 → 模型路由」。下面按完整链路走完从选择协议、填写密钥、配置容灾聚合组到在工作台发出首条任务的全部 4 个环节：",
          },
        ],
        figures: [
          {
            src: "/docs-shots/settings-model-routes.png",
            alt: { en: "Settings Model Routes screen", zh: "设置中的模型路由配置界面" },
            badge: { en: "Settings → Model Routes", zh: "设置 → 模型路由" },
            caption: {
              en: "Manage plugin-provided channels and your own API routes. Use «Smart Paste from Clipboard» to parse base URL + API key automatically, or combine multiple routes into a failover Model Group.",
              zh: "同一页面管理插件渠道与自定义模型路由。支持「从剪贴板智能添加」自动识别地址与密钥，并可在「聚合模型」中把多条渠道编排为自动容灾组。",
            },
          },
        ],
        subSections: [
          {
            id: "model-protocol",
            heading: { en: "2.1 Pick protocol & prepare endpoint", zh: "2.1 选择协议与准备端点" },
            paragraphs: [
              {
                en: "Vantaloom natively speaks four chat protocols plus plugin channels (`plugin:<id>:<provider>`). Pick the protocol that matches your upstream provider:",
                zh: "Vantaloom 原生内置 4 种对话协议并支持插件自定义渠道（`plugin:<id>:<provider>`），按你的上游供应商对应选择即可：",
              },
            ],
            table: {
              headers: [
                { en: "Protocol", zh: "协议类型" },
                { en: "Typical Providers", zh: "常见厂商 / 网关" },
                { en: "Example Base URL", zh: "典型 Base URL" },
              ],
              rows: [
                [
                  { en: "openai-v1", zh: "openai-v1" },
                  { en: "OpenAI, DeepSeek, OpenRouter, local Ollama / vLLM", zh: "OpenAI、DeepSeek、OpenRouter、本地 Ollama / vLLM" },
                  { en: "https://api.openai.com/v1 or http://127.0.0.1:11434/v1", zh: "https://api.openai.com/v1 或 http://127.0.0.1:11434/v1" },
                ],
                [
                  { en: "anthropic", zh: "anthropic" },
                  { en: "Anthropic Claude official API & compatible proxies", zh: "Anthropic Claude 官方接口及兼容代理" },
                  { en: "https://api.anthropic.com", zh: "https://api.anthropic.com" },
                ],
                [
                  { en: "openai-responses", zh: "openai-responses" },
                  { en: "OpenAI Responses API (including WebSocket streaming)", zh: "OpenAI Responses 协议（支持 WebSocket 流式）" },
                  { en: "https://api.openai.com/v1", zh: "https://api.openai.com/v1" },
                ],
                [
                  { en: "codex", zh: "codex" },
                  { en: "Codex-compatible coding gateways & official channel plugins", zh: "Codex 兼容代码网关与官方渠道插件" },
                  { en: "Provided by gateway or codex-channel plugin", zh: "由网关或 codex-channel 插件提供" },
                ],
              ],
            },
          },
          {
            id: "model-add-verify",
            heading: { en: "2.2 Add route & fetch model catalog", zh: "2.2 添加路由、拉取模型并测试连通" },
            paragraphs: [
              {
                en: "Click **Smart Paste from Clipboard** (`从剪贴板智能添加`) after copying your Base URL + API Key, or click **+ Add Model Route** (`+ 添加模型路由`) to fill them manually. Click **Fetch Models** to auto-discover available model IDs, tick the ones you want exposed in the composer, and toggle the route switch ON.",
                zh: "复制厂商提供的 Base URL 与 API Key 后直接点「从剪贴板智能添加」，或点「+ 添加模型路由」手动填入。接着点「拉取模型列表」自动发现可用模型并勾选常用型号（如需单独走代理，可在该路由高级项配置单路代理与指纹模拟），最后打开路由开关即可生效。",
              },
            ],
            callout: {
              tone: "tip",
              title: { en: "Local Ollama needs zero API key", zh: "本地 Ollama 无需填写 API 密钥" },
              body: {
                en: "Select `openai-v1`, set Base URL to `http://127.0.0.1:11434/v1`, leave the API key blank (or `ollama`), and click Fetch Models to list your pulled local weights immediately.",
                zh: "接入本机 Ollama 时协议选 `openai-v1`、Base URL 填 `http://127.0.0.1:11434/v1`、密钥留空或填 `ollama`，点击拉取即可直接列出本机模型。",
              },
            },
          },
          {
            id: "model-groups-failover",
            heading: { en: "2.3 Optional: Aggregate routes into a failover Model Group", zh: "2.3 可选：编排「聚合模型」实现多渠道自动容灾" },
            paragraphs: [
              {
                en: "In **Settings → Model → Model Groups** (`聚合模型`), combine two or more routes (for example, primary Anthropic + backup OpenRouter) under one virtual model name. If the primary route hits a 429 rate limit or 5xx timeout, Vantaloom fails over automatically without interrupting the agent turn.",
                zh: "在「设置 → 模型 → 聚合模型」中，可以把两条及以上渠道（如主用官方直连 + 备用聚合网关）绑定为同一个虚拟模型名。遇到 429 限流或 5xx 抖动时，运行时会自动切换下一条路由继续执行，不打断智能体当前轮次。",
              },
            ],
          },
          {
            id: "model-first-prompt",
            heading: { en: "2.4 Select the model in Composer & send your first task", zh: "2.4 回到工作台编排器选用模型并运行首条任务" },
            paragraphs: [
              {
                en: "Close Settings to return to the main workspace. At the bottom-right of the Composer, pick your newly enabled model (or Model Group) and reasoning effort level, choose a local folder or Project on the left, and press Enter — your agent now has live file, Git, and terminal tools directly on your hardware.",
                zh: "关闭设置回到主工作台，在底部输入框右下角选择刚启用的模型（或聚合模型）与思考强度，在左侧选好「本机」与目标目录，发送第一条任务——智能体即可直接基于你的本机文件系统、Git 与原生终端开始干活。",
              },
            ],
          },
        ],
        callout: {
          tone: "info",
          title: { en: "Local-first credential boundary", zh: "本地优先的凭证安全边界" },
          body: {
            en: "Your API keys, terminal buffers, and source code stay encrypted on your local disk (`<data-dir>`). Requests go straight from your machine to the model endpoint you configured.",
            zh: "你的模型 API 密钥、终端输出与项目源码均只保存在本地数据目录中，模型请求由本机直连你配置的端点，绝不经由第三方云端中转。",
          },
        },
      },
      {
        id: "cli-reference",
        heading: { en: "3. Essential @vantaloom/cli commands", zh: "3. 常用 @vantaloom/cli 命令速查" },
        paragraphs: [
          {
            en: "Whether you use the desktop shell or run Vantaloom on a headless Linux workstation, `@vantaloom/cli` gives you full lifecycle control:",
            zh: "无论你使用桌面端还是在无界面 Linux 服务器上部署，都可以用 `@vantaloom/cli` 完整管理本机运行时：",
          },
        ],
        table: {
          headers: [
            { en: "Command", zh: "命令" },
            { en: "Purpose", zh: "用途" },
          ],
          rows: [
            [
              { en: "vantaloom install", zh: "vantaloom install" },
              { en: "Download verified platform runtime, set up autostart, and launch API + Web", zh: "校验并安装当前平台运行时、配置自启并启动本地服务" },
            ],
            [
              { en: "vantaloom status / ports", zh: "vantaloom status / ports" },
              { en: "Inspect running components, PIDs, and bound local HTTP/agent ports", zh: "查看各组件健康状态、进程号与实际监听端口" },
            ],
            [
              { en: "vantaloom update", zh: "vantaloom update" },
              { en: "Upgrade local runtime binary to latest verified npm release", zh: "平滑升级本地运行时到最新已校验版本" },
            ],
            [
              { en: "vantaloom login / logout", zh: "vantaloom login / logout" },
              { en: "Link or unlink this machine with a LoomNet Hub account", zh: "绑定或解绑当前机器的 LoomNet Hub 账号" },
            ],
            [
              { en: "vantaloom enroll-code / join --code", zh: "vantaloom enroll-code / join --code" },
              { en: "Issue a short-lived code to attach a headless machine in isolated mode", zh: "签发一次性注册码，让无界面主机以隔离模式一键入网" },
            ],
            [
              { en: "vantaloom mcp install", zh: "vantaloom mcp install" },
              { en: "Register Vantaloom's fleet MCP bridge into Claude Code, Cursor, or Codex", zh: "将 Vantaloom 跨机调度 MCP 服务注册进 Claude Code / Cursor / Codex" },
            ],
          ],
        },
        linkCards: [
          {
            title: { en: "Explore Workspace Modes & Projects", zh: "了解工作区模式与多智能体工程" },
            desc: { en: "Code, Work, Persistent Terminal, and multi-agent project overview.", zh: "掌握代码、主助手、常驻终端与多智能体工程协作。" },
            icon: Layers,
            accentBg: "#1c1d21",
            targetDocSlug: "workspace-modes",
          },
          {
            title: { en: "Install Your First Extension", zh: "安装你的第一个扩展" },
            desc: { en: "Add MCP servers, JS plugins, or let your Agent install them for you.", zh: "安装官方插件、导入 MCP，或直接让 Agent 帮你装好。" },
            icon: Puzzle,
            accentBg: "#1c57e8",
            targetDocSlug: "ext-user-install",
          },
        ],
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 2. 工作区模式与多智能体工程 / Workspace Modes & Projects
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "workspace-modes",
    category: { en: "Workspace & Projects", zh: "工作台与工程" },
    title: { en: "Workspace Modes & Multi-Agent Projects", zh: "工作区模式与多智能体工程" },
    description: {
      en: "Switch effortlessly between Code, Work, Persistent Terminal, and Design Canvas — and coordinate multiple specialized agents inside a single local Project.",
      zh: "在代码工作区、主助手、常驻终端与设计画布间自由切换，并将多位专职智能体收束进同一个本地工程中协同交付。",
    },
    readTime: { en: "4 min read", zh: "约 4 分钟阅读" },
    sections: [
      {
        id: "three-modes",
        heading: { en: "Three top-level workspace modes", zh: "顶栏三大核心工作模式" },
        paragraphs: [
          {
            en: "The segmented switcher at the top-left of Vantaloom lets you flip between three dedicated environments backed by the same local Go runtime and LoomNet fleet:",
            zh: "工作台左上角提供三个核心模式切换入口，底层共享同一套本地 Go 运行时与 LoomNet 设备集群：",
          },
        ],
        table: {
          headers: [
            { en: "Mode", zh: "模式" },
            { en: "Designed For", zh: "适用场景" },
            { en: "Key Capabilities", zh: "核心能力" },
          ],
          rows: [
            [
              { en: "Code", zh: "代码（Code）" },
              { en: "Multi-agent software engineering", zh: "多智能体工程研发与代码审查" },
              { en: "Projects + Agents sidebar, Card / Split / standalone IDE (/ide), Git diff & rollback, LSP diagnostics, approval cards", zh: "工程/智能体双视图、卡片/分屏/独立 IDE 窗（/ide）、Git 差异回滚、LSP 诊断与审批卡" },
            ],
            [
              { en: "Work", zh: "主助手（Work）" },
              { en: "Daily research, writing & personal automation", zh: "日常调研、文档整理与跨机轻量任务" },
              { en: "Dedicated assistant stream (/assistant), scheduled routines, cross-machine mail & summaries", zh: "独立主助手流（/assistant）、日常任务编排、跨机汇总与记忆沉淀" },
            ],
            [
              { en: "Terminal", zh: "常驻终端（Terminal）" },
              { en: "Long-running builds, shells & TUI agents", zh: "长时构建、原生 Shell 与终端型 CLI 代理" },
              { en: "Real Windows ConPTY / Unix PTY that survives closing the UI or switching devices, SSH & app launchers", zh: "真实 ConPTY / PTY 常驻进程，关窗口或换设备不中断，支持直接拉起应用与 SSH" },
            ],
          ],
        },
        figures: [
          {
            src: "/docs-shots/terminal-station.png",
            alt: { en: "Vantaloom persistent terminal station", zh: "Vantaloom 常驻终端工作站实拍" },
            badge: { en: "Real UI · Persistent Terminal", zh: "实机截图 · 常驻终端" },
            caption: {
              en: "Persistent Terminal Station: shells started here keep running in the local runtime even after you close the window or switch to your phone.",
              zh: "常驻终端站：在这里开启的终端或 CLI 工具会持久运行在本地运行时中，关掉页面或换到手机端依然可以无缝续接输出。",
            },
          },
        ],
      },
      {
        id: "project-overview",
        heading: { en: "Inside a Multi-Agent Project", zh: "深入「工程」：多智能体协同中枢" },
        paragraphs: [
          {
            en: "A **Project** binds a real workspace folder (or isolated git worktrees), shared memories & skills, companion agent conversations, token/cache telemetry, and project-scoped plugin panels into one clear overview.",
            zh: "在 Vantaloom 中，一个「工程」将真实本地目录（或隔离的 Git Worktree）、共享记忆与技能图谱、多位并发代理会话、缓存命中与 Token 用量统计，以及工程级插件面板整合在同一个总览视图里。",
          },
          {
            en: "A primary agent can dispatch subagents or peer agents to investigate files, write code, and run tests in parallel — while every handoff and result is tracked in the Project Overview's live communication stream.",
            zh: "主代理可随时派出子代理或同伴会话并行调研代码、改写模块并跑回归测试；所有派发记录、完成回执与异常重试状态都会在工程概览中一目了然。",
          },
        ],
        figures: [
          {
            src: "/docs-shots/project-overview.png",
            alt: { en: "Vantaloom Multi-Agent Project Overview", zh: "Vantaloom 多智能体工程概览界面实拍" },
            badge: { en: "Real UI · Project Overview", zh: "实机截图 · 工程概览" },
            caption: {
              en: "Project Overview showing 6 parallel agent conversations, 75% prompt-cache hit telemetry, live subagent/peer communication log, Git status, and the shared Memory & Skills graph.",
              zh: "工程概览实拍：聚合展示 6 个并发代理会话、75% 提示词缓存命中与用量条、子代理/同伴通信回执流、Git 状态以及共享「记忆与技能」知识图谱。",
            },
          },
        ],
        callout: {
          tone: "info",
          title: { en: "Human-in-the-loop safety guardrails", zh: "可控的人工审批与安全护栏" },
          body: {
            en: "In Settings → Agent → Agent Safety (`智能体安全`), choose between interactive approval, smart auto mode with an AI Judge, or strict command guardrails. High-risk operations always pause for your explicit confirmation on desktop or mobile.",
            zh: "在「设置 → 智能体 → 智能体安全」中可按需选择逐项审批、自动模式或启用 AI 裁判与高危护栏。涉及高危命令或外部敏感操作时，系统始终暂停等待你在桌面端或手机端确认。",
          },
        },
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 3. LoomNet 五级连接阶梯 / 5-Tier Connection Ladder
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "connection-ladder",
    category: { en: "LoomNet", zh: "LoomNet 织网" },
    title: { en: "5-Tier Connection Ladder", zh: "五级连接阶梯与设备互联" },
    description: {
      en: "How Vantaloom's in-process pure-Go QUIC overlay links your desktop, Linux build rig, and phone with zero VPN, zero TUN driver, and zero admin privileges.",
      zh: "了解 Vantaloom 内置纯 Go QUIC 织网如何免 VPN、免虚拟网卡、免管理员提权，在桌面端、Linux 工作站与手机之间自动择优建立加密直连。",
    },
    readTime: { en: "4 min read", zh: "约 4 分钟阅读" },
    sections: [
      {
        id: "dial-ladder",
        heading: { en: "Automatic 5-tier dial ladder", zh: "自动五级择优建连阶梯" },
        paragraphs: [
          {
            en: "LoomNet runs directly inside `vantaloom-api` on a single shared UDP socket (`quic-go` QUIC v1, TLS 1.3, ALPN `loom/1`). There is no virtual network interface, no UAC/sudo prompt, and no Android VpnService.",
            zh: "LoomNet 直接编译在 `vantaloom-api` 进程内部，复用单一 UDP 套接字承载 QUIC v1（TLS 1.3，ALPN `loom/1`）。不创建虚拟网卡、不弹 UAC/sudo 提权窗口，在 Android 上也无需占用系统 VPN 槽位。",
          },
          {
            en: "Whenever you open a remote project, terminal, or file tree on another machine, `DialLadder` probes registered tiers strictly in priority order and surfaces explicit per-tier diagnostics if unreachable:",
            zh: "当你跨机访问另一台设备的工程、终端或文件系统时，`DialLadder` 会严格按优先级依次探测五级路径，并在直连条件满足时优先直连：",
          },
        ],
        table: {
          headers: [
            { en: "Tier", zh: "优先级与层级" },
            { en: "Transport Mechanism", zh: "传输机制" },
            { en: "Budget", zh: "探测预算" },
            { en: "Hub Involvement", zh: "Hub 参与度" },
          ],
          rows: [
            [
              { en: "10 · LAN Direct", zh: "10 · 局域网直连" },
              { en: "Parallel QUIC handshakes to peer LAN IPs & UDP port", zh: "并行向对端局域网地址与 UDP 端口发起 QUIC 握手" },
              { en: "3 s", zh: "3 秒" },
              { en: "Address discovery only", zh: "仅交换局域网地址" },
            ],
            [
              { en: "20 · Public Direct", zh: "20 · 公网直连" },
              { en: "Direct QUIC to user-configured public host:port (overlay.json)", zh: "直连用户配置的公网 IP / 域名与固定 UDP 端口" },
              { en: "4 s", zh: "4 秒" },
              { en: "Signaling / probe only", zh: "仅可选公网探测" },
            ],
            [
              { en: "30 · Reverse Direct", zh: "30 · 反向公网直连" },
              { en: "Signals peer B via Hub to dial back into A's public port, reusing inbound QUIC", zh: "对端无公网时通知对端反连本机公网端口，双向复用入站连接" },
              { en: "9 s", zh: "9 秒" },
              { en: "One-shot reverse signal", zh: "仅发送一次反连信令" },
            ],
            [
              { en: "35 · UDP Hole Punch", zh: "35 · P2P 打洞" },
              { en: "STUN NAT detection + Hub offer/answer coordinated UDP punch on shared QUIC socket", zh: "结合 STUN 探测 NAT 类型并通过信令协调双方同时 UDP 打洞" },
              { en: "12 s", zh: "12 秒" },
              { en: "Offer / Answer signaling", zh: "仅信令协调" },
            ],
            [
              { en: "40 · Encrypted Relay", zh: "40 · 端到端加密中继" },
              { en: "Byte-stream splice over WSS/QUIC relay carrying end-to-end mTLS + yamux inside", zh: "经 WSS/QUIC 中继拼接字节流，内部仍由双端直接做 mTLS + yamux" },
              { en: "15 s", zh: "15 秒" },
              { en: "Ciphertext relay only", zh: "中继仅见密文" },
            ],
          ],
        },
        figures: [
          {
            src: "/docs-shots/settings-devices.png",
            alt: { en: "Settings Devices and Network screen", zh: "设置中的设备与连接拓扑界面" },
            badge: { en: "Settings → Devices & Network", zh: "设置 → 设备和连接" },
            caption: {
              en: "Devices & Network view: inspect all online machines in your fleet, live connection topology, running remote commands, and one-click runtime version updates.",
              zh: "「设备和连接」面板：实时查看工作组内全部在线机器、连接拓扑、正在运行的远程命令，并可在此统一检查与更新各节点运行时版本。",
            },
          },
        ],
      },
      {
        id: "mtls-security",
        heading: { en: "Zero-trust Ed25519 mTLS identity", zh: "零信任 Ed25519 双向认证" },
        paragraphs: [
          {
            en: "On first boot, each machine generates an Ed25519 keypair stored at `<data-dir>/loomnet/identity.key` (`0600`) that never leaves the device. Both outbound and inbound QUIC/relay handshakes enforce strict **SPKI fingerprint pinning** bound to the machine's `CN`.",
            zh: "每台设备首次启动都会在本地生成 Ed25519 密钥对（`<data-dir>/loomnet/identity.key`，权限 `0600`），私钥永不离开本机。无论出站还是入站连接，都会严格校验对端证书 `CN` 与 Hub 注册的 SPKI 指纹一一对应。",
          },
        ],
        callout: {
          tone: "info",
          title: { en: "Even the relay server cannot read your traffic", zh: "即使走到中继层级，服务器也无法解密内容" },
          body: {
            en: "When NAT traversal falls back to Tier 40 Relay, the relay only splices raw bytes; your two machines still perform end-to-end mTLS + yamux directly inside the tunnel.",
            zh: "即便双方处于对称 NAT 环境回落至第 40 级中继，中继服务器也只转发加密字节流；你的两台机器在隧道内仍直接完成端到端 mTLS 握手与 yamux 多路复用。",
          },
        },
      },
      {
        id: "headless-enroll",
        heading: { en: "Attach a second machine or headless Linux server", zh: "接入第二台设备或无界面 Linux 服务器" },
        paragraphs: [
          {
            en: "Choose desktop account login for personal machines you fully trust, or one-time isolated enrollment codes for shared build rigs and cloud GPU servers:",
            zh: "个人主力设备可直接登录同一 Hub 账号全量互通；公用编译机或云端 GPU 主机推荐使用一次性注册码以**隔离模式**加入：",
          },
        ],
        subSections: [
          {
            id: "pair-desktop-mobile",
            heading: { en: "Pair personal desktop & phone", zh: "个人桌面端与手机互联" },
            paragraphs: [
              {
                en: "Sign in to the same Hub account on both devices (`Settings → Account` or `vantaloom login`). Both nodes exchange Ed25519 SPKI fingerprints automatically over `/api/ws/signal` and appear inside **Settings → Devices & Network** within seconds.",
                zh: "在两台设备上登录同一 Hub 账号（界面「设置 → 账号与协同」或执行 `vantaloom login`）。双方会在数秒内通过信令自动交换 Ed25519 公钥指纹并出现在「设备和连接」拓扑中。",
              },
            ],
          },
          {
            id: "pair-isolated-linux",
            heading: { en: "Join a Linux build rig in isolated mode", zh: "无界面 Linux 主机隔离接入" },
            paragraphs: [
              {
                en: "Isolated machines can receive builds, terminals, and file inspection from your main devices, while being blocked from browsing or initiating connections back to your personal fleet.",
                zh: "隔离节点可接受你的主力设备远程派发编译、终端和代码检查，但无法看到或主动反向连接你的其他私人设备，也不会同步账号级模型密钥。",
              },
            ],
          },
        ],
        steps: [
          {
            title: { en: "Generate a one-time enrollment code on your primary machine", zh: "在已登录的主力电脑上签发一次性注册码" },
            detail: { en: "Valid for 1–60 minutes; expires immediately after one machine joins.", zh: "有效期可设 1–60 分钟，单次使用后自动失效。" },
            code: "vantaloom enroll-code --ttl-minutes 15",
          },
          {
            title: { en: "Bootstrap or join on the remote Linux server", zh: "在远程 Linux 服务器上无人值守安装并接入" },
            detail: { en: "Installs the runtime, waits for health ready, and binds the machine-scoped isolated credential.", zh: "自动完成运行时安装、健康检查就绪，并绑定单机隔离凭证。" },
            code: "npx --yes @vantaloom/cli@latest bootstrap --code <YOUR_CODE> --name linux-build-rig",
          },
        ],
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 4. 私有 Hub 与企业部署 / Team Hub & Self-Hosting
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "self-hosting",
    category: { en: "LoomNet", zh: "LoomNet 织网" },
    title: { en: "Team Private Hub & Enterprise", zh: "私有 Hub 搭建与企业定制" },
    description: {
      en: "Personal use is free forever. Teams can deploy their own private signaling Hub & relay inside a corporate VPC, and Enterprises can customize the Vantaloom core.",
      zh: "个人开发者永久免费；团队可选付费方案协助搭建专属私有信令 Hub 与中继，企业版支持深度定制 Vantaloom 本体内核。",
    },
    readTime: { en: "3 min read", zh: "约 3 分钟阅读" },
    sections: [
      {
        id: "hub-role",
        heading: { en: "What the Hub does (and what it never touches)", zh: "Hub 负责什么（以及它绝不触碰什么）" },
        paragraphs: [
          {
            en: "The official Hub (`https://vanta.timefiles.online`) — or your team's self-hosted Hub — acts purely as a lightweight coordinator: account auth, WebSocket liveness (`/api/ws/signal`), Ed25519 peer fingerprint directory, optional P2P signaling, and ciphertext-only WSS relay (`/api/loom-relay`).",
            zh: "官方 Hub（`https://vanta.timefiles.online`）或团队自建私有 Hub 仅承担轻量协调职责：账号认证、WebSocket 在线心跳（`/api/ws/signal`）、设备 Ed25519 公钥指纹目录、P2P 打洞信令交换，以及只转发密文的 WSS 中继（`/api/loom-relay`）。",
          },
          {
            en: "It never hosts your git repos, never stores your model API keys, and never terminates end-to-end peer mTLS.",
            zh: "Hub 不托管你的代码仓库、不存储你的模型 API 密钥，也不会终结设备间的端到端 mTLS 加密。",
          },
        ],
        code: {
          title: { en: "Point any Vantaloom machine to your team's Private Hub", zh: "将任意节点接入团队自建私有 Hub" },
          content: `# Interactive login to a private Hub\nvantaloom login --hub https://hub.team.example.com\n\n# Or unattended bootstrap for CI / build nodes\nvantaloom bootstrap --hub https://hub.team.example.com --code <ENROLL_CODE> --name ci-node-01`,
        },
      },
      {
        id: "plans-overview",
        heading: { en: "Personal, Team Hub, and Enterprise plans", zh: "个人版、团队私有 Hub 与企业定制对比" },
        paragraphs: [
          {
            en: "Choose the deployment model that matches your security and governance requirements:",
            zh: "按你的团队规模与安全合规要求选择合适的部署方式：",
          },
        ],
        table: {
          headers: [
            { en: "Tier", zh: "方案" },
            { en: "Included Scope", zh: "包含能力" },
            { en: "Target Audience", zh: "适用对象" },
          ],
          rows: [
            [
              { en: "Personal · Free", zh: "个人版 · 免费" },
              { en: "Full local Go runtime, multi-agent Projects, extensions, LAN/Public/P2P mesh via official Hub", zh: "完整本地 Go 运行时、多智能体工程、扩展系统及官方 Hub 互联" },
              { en: "Individual developers & multi-device workflows", zh: "个人开发者与多设备协同" },
            ],
            [
              { en: "Team · Pro (Paid)", zh: "团队版 · 付费私有 Hub" },
              { en: "Guided deployment of your own Private Hub, dedicated encrypted relay, member access control & internal plugin catalog", zh: "协助搭建团队专属私有 Hub、独立中继集群、成员权限管控与内网插件源" },
              { en: "Engineering teams & security-conscious studios", zh: "研发团队与重视数据边界的工作室" },
            ],
            [
              { en: "Enterprise · Custom", zh: "企业版 · 另议定制" },
              { en: "Custom Vantaloom core builds, SSO/OIDC, audit trails, air-gapped gateways & dedicated SLA", zh: "按需定制 Vantaloom 本体、SSO/OIDC 集成、审计日志、离线网关与专属 SLA" },
              { en: "Large organizations & regulated industries", zh: "中大型企业与高合规要求组织" },
            ],
          ],
        },
        linkCards: [
          {
            title: { en: "Install & Manage Extensions (User Guide)", zh: "扩展安装与使用指南（用户向）" },
            desc: { en: "Learn how to install plugins, import MCP servers, or let your Agent do it.", zh: "查看图形界面安装、MCP 一键导入与让 Agent 自动配置扩展。" },
            icon: Puzzle,
            accentBg: "#e85d2a",
            targetDocSlug: "ext-user-install",
          },
          {
            title: { en: "Build Extensions & Agent Spec (Dev Guide)", zh: "扩展开发规范与交给 Agent 开发" },
            desc: { en: "Full plugin.json schema, goja JS API, VTL views, and llms.txt workflow.", zh: "完整 plugin.json 规范、JS/Sidecar API、VTL 视图与 Agent 开发模板。" },
            icon: Bot,
            accentBg: "#266b46",
            targetDocSlug: "ext-dev-guide",
          },
        ],
      },
    ],
  },
]
