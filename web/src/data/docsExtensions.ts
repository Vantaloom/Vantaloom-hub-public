import { BookOpen, Bot, Code2, Cpu, Puzzle, ShieldCheck, Sparkles, Terminal } from "lucide-react"
import type { DocArticle } from "./docsTypes"

export const EXTENSION_DOCS_ARTICLES: DocArticle[] = [
  /* ───────────────────────────────────────────────────────────────────────────
   * 5. 扩展（用户指南）— 安装与管理扩展
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "ext-user-install",
    category: { en: "Extensions · For Users", zh: "扩展生态 · 用户指南" },
    title: { en: "Installing & Managing Extensions", zh: "安装与管理扩展" },
    description: {
      en: "Install official plugins from the Market, load local .vtlx packages or npm modules, import existing Claude/VS Code MCP configs, and review permissions safely.",
      zh: "从插件市场一键安装官方扩展、导入本地 .vtlx 包或 npm 包、直接迁移 Claude / VS Code 的 MCP 配置，并在启用前逐项核对权限。",
    },
    readTime: { en: "4 min read", zh: "约 4 分钟阅读" },
    sections: [
      {
        id: "plugins-home",
        heading: { en: "Where extensions live in Vantaloom", zh: "在 Vantaloom 中管理你的扩展" },
        paragraphs: [
          {
            en: "Open **Settings → Agent → Plugins** (`设置 → 智能体 → 插件`). All plugin installations are scoped per-machine (`<data-dir>/plugins/<id>/`), and the top topology strip shows exactly which built-in and third-party plugins are attached to your agents and how many tools they expose.",
            zh: "打开「设置 → 智能体 → 插件」即可查看当前机器上的全部扩展。顶部的拓扑图会直观展示每个内置插件与第三方插件向智能体暴露了多少工具，下方则提供「安装插件」「插件市场」与「插件工作台」三个快捷入口。",
          },
        ],
        figures: [
          {
            src: "/docs-shots/settings-plugins.png",
            alt: { en: "Vantaloom Settings Plugins overview", zh: "Vantaloom 设置中的插件管理与拓扑图实拍" },
            badge: { en: "Real UI · Settings → Plugins", zh: "实机截图 · 设置 → 插件" },
            caption: {
              en: "Plugins page showing the live Agent-to-Plugin topology, Install / Market / Studio quick cards, built-in plugins (jev-channel, office-suite), and a local third-party plugin awaiting permission grant.",
              zh: "插件管理页实拍：顶部直观呈现智能体挂载拓扑，中部为安装/市场/工作台快捷入口，下方区分内置系统插件与手动安装的第三方插件（含「待授权 / 开发中」状态标签）。",
            },
          },
        ],
      },
      {
        id: "four-install-ways",
        heading: { en: "Four ways to install an extension", zh: "四种安装方式一览" },
        paragraphs: [
          {
            en: "Click **Plugin Market** (`插件市场`) for verified official packages (such as `desktop-use`, `lean-mode`, `codex-channel`, `nug-channel` — automatically SHA-256 verified against Hub), or click **Install Plugin** (`安装插件`) to open the 4-tab installer:",
            zh: "官方扩展可直接从「插件市场」安装（下载时自动核验 Hub 索引的 SHA-256 摘要）；如需安装社区插件、本地开发目录或 MCP 服务，点击「安装插件」即可使用 4 种来源标签页：",
          },
        ],
        figures: [
          {
            src: "/docs-shots/settings-plugin-install.png",
            alt: { en: "Install Plugin modal with 4 source tabs", zh: "安装插件弹窗（本地路径 / URL / npm / MCP 导入）实拍" },
            badge: { en: "Real UI · Install Plugin Modal", zh: "实机截图 · 安装插件弹窗" },
            caption: {
              en: "Install Plugin modal: supports Local Path (.vtlx zip or unpacked directory with Developer Mode), HTTP(S) URL, npm package name, and one-click MCP JSON import.",
              zh: "「安装插件」弹窗支持本地路径（.vtlx / .zip / 目录，可选开发者模式）、HTTP(S) 下载链接、npm 包名，以及直接粘贴 MCP JSON 配置一键导入。",
            },
          },
        ],
        steps: [
          {
            title: { en: "Local Path (.vtlx / .zip / Folder)", zh: "本地路径（.vtlx / .zip / 未打包目录）" },
            detail: {
              en: "Paste a `.vtlx` archive or an unpacked plugin folder containing `plugin.json`. If you are developing or testing locally, tick **Developer Mode** (`开发者模式`) so Vantaloom links the folder in-place without copying — edits take effect immediately when you click Reload.",
              zh: "输入 `.vtlx` 安装包或包含 `plugin.json` 的目录路径。如果你在本地调试扩展，勾选「开发者模式」后会原地软链目录，修改源码后点「重新加载」立即生效，卸载也不会误删你的源码。",
            },
          },
          {
            title: { en: "URL or npm package", zh: "URL 下载链接 或 npm 包名" },
            detail: {
              en: "Paste an `https://.../my-plugin.vtlx` URL or an npm package name (e.g. `@scope/my-vantaloom-plugin`). Vantaloom downloads the tarball, validates `plugin.json`, and stages it as «Pending Grant» (`待授权`).",
              zh: "输入 `https://.../*.vtlx` 链接或 npm 包名，运行时会自动拉取并校验 `plugin.json`，安装完成后处于「待授权」状态，不会在未经许可前执行代码。",
            },
          },
          {
            title: { en: "MCP Import (Drop-in Claude Desktop / VS Code JSON)", zh: "MCP 导入（直接粘贴 Claude Desktop / VS Code 配置）" },
            detail: {
              en: "Switch to the **MCP Import** (`MCP 导入`) tab and paste any standard `{\"mcpServers\": {...}}` or `{\"servers\": {...}}` JSON snippet. Vantaloom converts each server into a managed `runtime: \"mcp\"` plugin automatically.",
              zh: "切换到「MCP 导入」页签，直接粘贴常见的 `{\"mcpServers\": {...}}` 或 `{\"servers\": {...}}` JSON 配置，系统会自动为每个服务生成受管的 MCP 插件并接入工具目录。",
            },
          },
          {
            title: { en: "Review Permissions & Enable", zh: "核对权限范围并授权启用" },
            detail: {
              en: "Click Enable on the newly installed card to review its requested permissions (network hosts, file scopes, local process, model provider, etc.). You can grant only a subset of permissions; if a future upgrade asks for new permissions, Vantaloom pauses it for re-approval.",
              zh: "点击启用后会弹出权限审查框，明确列出该插件申请的网络域名、文件读写范围、本地子进程等权限。支持按需部分授权；若后续升级新增权限，系统会自动回到「待授权」等你复核。",
            },
          },
        ],
        callout: {
          tone: "tip",
          title: { en: "Cross-Machine Plugin Sharing", zh: "跨设备共享已装插件" },
          body: {
            en: "If a plugin declares `sharing: { shareable: true, exports: [\"tools\"] }` (for example, a Windows Desktop Control plugin or a Linux GPU tool), you can share it with your other paired LoomNet machines — execution stays safely on the owner machine while your laptop or phone invokes its tools seamlessly.",
            zh: "支持跨机共享的插件（如运行在 Windows 主机上的桌面控制工具或 Linux 节点上的专属工具）可授权给工作组内的其他设备认领使用——实际执行始终留在宿主机器上，笔记本或手机即可无缝调用。",
          },
        },
        linkCards: [
          {
            title: { en: "Browse Extensions Registry", zh: "逛一逛扩展市场" },
            desc: { en: "Explore official and community Sidecar, MCP, JS Plugin, and Canvas extensions.", zh: "查看官方与社区精选的本地 Sidecar、MCP、JS 插件与画布扩展。" },
            icon: Puzzle,
            accentBg: "#1c57e8",
            openExtensions: true,
          },
          {
            title: { en: "Next: Let Your Agent Install Extensions", zh: "下一篇：让 Agent 帮你安装扩展" },
            desc: { en: "Skip manual JSON editing — tell Vantaloom's agent what you need and approve with one click.", zh: "不用手改 JSON 配置，直接给 Agent 下指令并一键确认授权。" },
            icon: Bot,
            accentBg: "#e85d2a",
            targetDocSlug: "ext-agent-install",
          },
        ],
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 6. 扩展（用户指南）— 让 Agent 帮你安装与配置扩展
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "ext-agent-install",
    category: { en: "Extensions · For Users", zh: "扩展生态 · 用户指南" },
    title: { en: "Let Your Agent Install Extensions", zh: "让 Agent 帮你安装与配置扩展" },
    description: {
      en: "Instead of editing JSON configs by hand, ask your Vantaloom agent to install MCP servers, pull GitHub Skills, or verify tools — with mandatory in-chat approval cards.",
      zh: "不必手写配置文件：直接告诉 Vantaloom 智能体你需要什么工具，由它帮你安装 MCP 服务、拉取 GitHub 技能或排查故障，全程经由对话内确认卡把关。",
    },
    readTime: { en: "3 min read", zh: "约 3 分钟阅读" },
    sections: [
      {
        id: "how-agent-install-works",
        heading: { en: "How Agent-assisted installation stays safe", zh: "Agent 自动安装如何兼顾省心与安全" },
        paragraphs: [
          {
            en: "Vantaloom ships built-in agent capabilities designed specifically for extension onboarding — without ever bypassing your consent:",
            zh: "Vantaloom 为智能体内置了专门的扩展接入工具链，既省去繁琐手工配置，又严格遵守人类审批底线：",
          },
        ],
        table: {
          headers: [
            { en: "Built-in Capability", zh: "内置能力" },
            { en: "What It Installs", zh: "适用对象" },
            { en: "Safety Gate", zh: "安全确认机制" },
          ],
          rows: [
            [
              { en: "vantaloom_mcp_install", zh: "vantaloom_mcp_install" },
              { en: "Any stdio or Streamable HTTP MCP server", zh: "任意 stdio 或 Streamable HTTP MCP 工具服务" },
              { en: "Mandatory in-chat confirmation card (10-min TTL) showing exact command/URL & env key names (never values). Blocks until you click Authorize & Enable.", zh: "强制弹出对话内确认卡片（10 分钟有效），明示完整命令/URL 与环境变量键名（隐藏密钥值），必须由你点击「授权并启用」后才生效。" },
            ],
            [
              { en: "vantaloom_skill (pull)", zh: "vantaloom_skill（pull 模式）" },
              { en: "Community Skills (SKILL.md + scripts/references) from GitHub URLs", zh: "直接从 GitHub 仓库或链接拉取完整 Skill（含脚本与参考资料）" },
              { en: "Writes cleanly into .vantaloom/skills/ (no local git binary required); immediately discoverable via /skill:<name>.", zh: "直接拉取至 .vantaloom/skills/（无需本机安装 git），拉完即可通过 /skill:<名称> 触发。" },
            ],
            [
              { en: "In-app Help Assistant", zh: "内置主助手 / 帮助助手" },
              { en: "One-click install proposals for .vtlx URLs, npm plugins, or MCP configs", zh: "可提议 .vtlx URL、npm 插件或 MCP 导入的一键变更单" },
              { en: "Presents a structured change preview card; nothing installs until you confirm.", zh: "以结构化变更卡形式呈现，所有安装/启停动作都需你点击确认。" },
            ],
          ],
        },
        callout: {
          tone: "warn",
          title: { en: "Why arbitrary JS/Sidecar plugins aren't silently auto-installed", zh: "为什么普通 JS / Sidecar 插件不会静默自动安装" },
          body: {
            en: "By security design, coding agents cannot silently call `/v1/plugins` to install arbitrary local JS or Sidecar binaries behind your back. For third-party `.vtlx` plugins, ask the agent to prepare or inspect the package, then approve it via Help Assistant or Settings → Plugins.",
            zh: "出于安全设计，普通对话中的智能体不能绕过你静默调用 `/v1/plugins` 安装未知的 JS 或本地可执行 Sidecar。遇到第三方 `.vtlx` 包时，可以让智能体先帮你审计清单与权限，再由你在插件页或帮助助手卡片中一键授权安装。",
          },
        },
      },
      {
        id: "user-ready-prompts",
        heading: { en: "Copy & paste prompts directly to your Agent", zh: "开箱即用：直接复制发给你的 Agent" },
        paragraphs: [
          {
            en: "Click **Copy for Agent** on any card below, paste it into a Vantaloom conversation, and replace the bracketed placeholders with what you need:",
            zh: "点击下方任意卡片右上角的「复制发给 Agent」，粘贴进 Vantaloom 对话框并替换方括号里的名称，剩下的交给它：",
          },
        ],
        agentPrompts: [
          {
            badge: { en: "For Users · Install MCP", zh: "用户向 · 安装 MCP 服务" },
            title: { en: "Install & verify an MCP tool server", zh: "帮我安装并验证一个 MCP 工具服务" },
            hint: {
              en: "Triggers vantaloom_mcp_install and shows an approval card before enabling.",
              zh: "将调用 vantaloom_mcp_install，在启用前弹出确认卡让你一键授权。",
            },
            prompt: {
              en: `Please install and configure the [Playwright / GitHub / PostgreSQL] MCP server for my current workspace using vantaloom_mcp_install.
1. First check whether my machine has the required runtime (npx / uvx / node) available.
2. Propose the minimal MCP config with only the necessary arguments and environment variable placeholders (do not hardcode secrets).
3. Wait for me to click "Authorize & Enable" on the confirmation card.
4. Once enabled, list the newly available tools and run one safe read-only check to confirm it works.`,
              zh: `请使用 vantaloom_mcp_install 帮我为当前工作区安装并配置 [Playwright / GitHub / PostgreSQL] MCP 服务：
1. 先检查我本机是否已具备对应的运行环境（如 npx / uvx / node）；
2. 生成最小化的 MCP 配置参数（不要硬编码任何密钥，如需环境变量请提醒我填写），发起安装确认卡；
3. 等我点击「授权并启用」后，列出这个 MCP 新增的工具列表，并执行一次只读验证确认它已正常工作。`,
            },
          },
          {
            badge: { en: "For Users · Pull Skill", zh: "用户向 · 拉取技能包" },
            title: { en: "Pull a Skill from GitHub into this project", zh: "从 GitHub 拉取一个 Skill 技能到当前工程" },
            hint: {
              en: "Uses vantaloom_skill pull to fetch SKILL.md plus bundled scripts & references.",
              zh: "通过 vantaloom_skill pull 自动拉取 SKILL.md 及其配套脚本和参考文档。",
            },
            prompt: {
              en: `Use vantaloom_skill (mode: "pull") to install the skill from:
[https://github.com/owner/repo/tree/main/skills/my-skill]

After pulling it into .vantaloom/skills/, summarize what the skill does, what slash command triggers it (/skill:<name>), and whether it requires any extra local CLI tools.`,
              zh: `请使用 vantaloom_skill（pull 模式）帮我从这个地址拉取技能包：
[https://github.com/owner/repo/tree/main/skills/my-skill]

拉取到 .vantaloom/skills/ 后，向我简要说明：这个技能能做什么、用哪个 /skill:<名称> 指令触发，以及是否还需要安装其他本机命令行依赖。`,
            },
          },
          {
            badge: { en: "For Users · Audit & Troubleshoot", zh: "用户向 · 审计与排障" },
            title: { en: "Audit a local .vtlx plugin before I install it", zh: "安装前先帮我审计一个本地扩展包的权限与代码" },
            hint: {
              en: "Have the agent inspect plugin.json permissions and code before you grant access.",
              zh: "先让 Agent 帮你审阅 plugin.json 声明的权限与源码逻辑，确认安全再授权。",
            },
            prompt: {
              en: `Before I install the extension at [D:\\downloads\\some-plugin], please inspect its plugin.json and entry script:
1. List every permission it requests (network hosts, file scopes, process, commands, modelProvider) and explain in plain language what each allows.
2. Flag any suspicious outbound endpoints, overly broad permissions (like network: ["*"]), or hardcoded secrets.
3. Give me a clear recommendation on whether it's safe to install and which permissions I can safely grant or withhold.`,
              zh: `在我安装 [D:\\downloads\\some-plugin] 这个扩展之前，请先帮我审计它的 plugin.json 和入口代码：
1. 用通俗语言逐条列出它申请的全部权限（网络域名、文件读写范围、本地子进程、命令执行、模型渠道等）以及可能带来的风险；
2. 检查代码中是否有未声明或可疑的外联地址、过宽权限（例如 network: ["*"]）或敏感操作；
3. 给出清晰结论：是否建议安装，以及启用时建议勾选/拒绝哪些权限。`,
            },
          },
        ],
        linkCards: [
          {
            title: { en: "Want to build your own extension?", zh: "想自己写一个专属扩展？" },
            desc: { en: "Read the exact plugin.json schema, JS runtime API, and VTL view syntax.", zh: "阅读完整的 plugin.json 规范、JS/Sidecar 运行时与 VTL 视图语法。" },
            icon: Code2,
            accentBg: "#266b46",
            targetDocSlug: "ext-dev-guide",
          },
          {
            title: { en: "Delegate extension coding to an Agent", zh: "直接交给 Agent 帮你开发扩展" },
            desc: { en: "Give any coding agent the official llms.txt spec + ready-made prompt template.", zh: "把官方 llms.txt 规范入口和模板提示词交给 Agent，一次写出合规扩展。" },
            icon: Sparkles,
            accentBg: "#5b21b6",
            targetDocSlug: "ext-agent-dev",
          },
        ],
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 7. 扩展（开发者指南）— 扩展开发规范与架构
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "ext-dev-guide",
    category: { en: "Extensions · For Developers", zh: "扩展生态 · 开发者指南" },
    title: { en: "Building Extensions: Spec & Architecture", zh: "扩展开发规范与架构" },
    description: {
      en: "Complete technical reference for Vantaloom plugins: choosing a runtime (JS / MCP / Sidecar), strict plugin.json schema, permission scopes, VTL views, and hot-reload debugging in Plugin Studio.",
      zh: "Vantaloom 扩展开发完整技术手册：四种运行时选型、严格的 plugin.json 清单规范、权限模型、VTL 声明式视图、真实示例代码，以及开发者模式热重载与插件工作台调试。",
    },
    readTime: { en: "6 min read", zh: "约 6 分钟阅读" },
    sections: [
      {
        id: "choose-runtime",
        heading: { en: "1. Choose the right runtime", zh: "1. 选择合适的扩展运行时" },
        paragraphs: [
          {
            en: "Every Vantaloom plugin declares its execution model via `runtime` in `plugin.json`. Pick the lightest runtime that fits your job:",
            zh: "每个 Vantaloom 插件都在 `plugin.json` 中通过 `runtime` 字段声明运行方式。优先选择最轻量的运行时：",
          },
        ],
        table: {
          headers: [
            { en: "Runtime", zh: "运行时" },
            { en: "How It Executes", zh: "执行方式" },
            { en: "Best For", zh: "最适合的场景" },
            { en: "Process Perm", zh: "需 process 权限" },
          ],
          rows: [
            [
              { en: "js (Recommended)", zh: "js（首选推荐）" },
              { en: "Embedded pure-Go goja ES engine (cross-platform incl. Android, single bundled .js ≤ 4 MB)", zh: "内置纯 Go goja 沙盒（全平台通用含 Android，单文件 ≤ 4 MB）" },
              { en: "Tools, VTL UI views, Canvas nodes, slash/UI commands, timers, host event hooks, HTTP fetch", zh: "智能体工具、VTL 交互视图、画布节点、快捷指令、定时任务、外部 API 聚合" },
              { en: "No", zh: "不需要" },
            ],
            [
              { en: "mcp", zh: "mcp" },
              { en: "External MCP server via stdio or Streamable HTTP (protocol 2025-06-18 / 2025-03-26)", zh: "接入外部 stdio 或 Streamable HTTP MCP 服务（自动发现 tools/list）" },
              { en: "Reusing existing MCP ecosystems (Playwright, GitHub, databases, Slack)", zh: "直接复用现成 MCP 工具生态，无需重写胶水代码" },
              { en: "stdio only", zh: "仅 stdio 需要" },
            ],
            [
              { en: "sidecar-stdio", zh: "sidecar-stdio" },
              { en: "Supervised child process speaking newline-delimited JSON on stdin/stdout", zh: "宿主托管子进程，通过 stdin/stdout 换行 JSON 协议通信" },
              { en: "Python / Rust / Node native libraries, local ML inference, desktop automation", zh: "调用 Python / Rust / Node 原生库、本地模型推理、系统级自动化" },
              { en: "Yes", zh: "需要" },
            ],
            [
              { en: "sidecar-http", zh: "sidecar-http" },
              { en: "Supervised child binding 127.0.0.1 with VANTALOOM_SIDECAR_TOKEN Bearer auth", zh: "宿主托管子进程监听 127.0.0.1 并校验 Bearer Token，支持 /info 健康检查" },
              { en: "Heavy services, custom model providers, streaming backends & iframe Project Panels", zh: "重型本地服务、自定义模型渠道以及带独立前端页面的工程面板" },
              { en: "Yes", zh: "需要" },
            ],
          ],
        },
      },
      {
        id: "manifest-schema",
        heading: { en: "2. Strict plugin.json manifest schema", zh: "2. 严格的 plugin.json 清单规范" },
        paragraphs: [
          {
            en: "Vantaloom parses `plugin.json` with **`DisallowUnknownFields`** — typos or undocumented fields are rejected immediately at load time. When using newer capabilities (`requires`, `configSchema`, `canvasNodes`, `modelProviders`, `sharing`, `timers`, `botEvents`, `events`, `panels`, `commands`, `statusItems`), you **must** also declare `minHostVersion`.",
            zh: "宿主使用严格模式（`DisallowUnknownFields`）解析 `plugin.json`——任何拼写错误或未定义字段都会在加载阶段被立即拦截。凡使用了进阶能力（`requires`、`configSchema`、`canvasNodes`、`modelProviders`、`sharing`、`timers`、`botEvents`、`events`、`panels`、`commands`、`statusItems`）之一，都**必须**同时声明 `minHostVersion`。",
          },
        ],
        table: {
          headers: [
            { en: "Field / Permission", zh: "核心字段 / 权限" },
            { en: "Rule & Notes", zh: "校验规则与说明" },
          ],
          rows: [
            [
              { en: "id · version · name", zh: "id · version · name（必填）" },
              { en: "Lowercase reverse-domain id (e.g. com.acme.weather), SemVer version, display name ≤ 200 chars", zh: "小写反向域名 id（如 com.acme.weather）、SemVer 版本号、名称 ≤ 200 字符" },
            ],
            [
              { en: "runtime · entry", zh: "runtime · entry" },
              { en: "runtime: js | sidecar-stdio | sidecar-http | mcp. entry is a clean relative path required for js/sidecar.", zh: "声明运行时类型；js 与 sidecar 类型必须提供包内相对路径 entry" },
            ],
            [
              { en: "tools[]", zh: "tools[]" },
              { en: "Up to 64 tools. Names match ^[a-z][a-z0-9_]*$ (cannot start with vantaloom_). risk: safe | normal | risky.", zh: "最多 64 个工具；名称仅限小写字母/数字/下划线且禁止 vantaloom_ 前缀；支持 safe/normal/risky 风险分级" },
            ],
            [
              { en: "views[]", zh: "views[]" },
              { en: "Declarative VTL cards rendered in conversation / pane / channel surfaces. Requires permissions.emitEvents: true.", zh: "声明式 VTL 视图，支持挂载在对话流/侧边窗格/模型渠道卡，需声明 emitEvents: true" },
            ],
            [
              { en: "permissions.network / files / api", zh: "permissions.network / files / api" },
              { en: "Exact hostnames (e.g. [\"wttr.in\"]), scoped file schemes (machine/draft/temp/worktree), allow-listed /v1/... routes. /v1/plugins & /v1/hub are hard-blocked.", zh: "最小权限原则：精确域名白名单、受限文件 scheme、受限宿主路由；/v1/plugins 与 /v1/hub 永远硬拦截" },
            ],
            [
              { en: "vantaloom.storage & secrets", zh: "vantaloom.storage 与 secrets（免权）" },
              { en: "Private per-plugin KV & encrypted secret store require zero manifest permissions.", zh: "插件私有持久化 KV 与加密密钥存储默认可用，无需申请任何额外权限" },
            ],
          ],
        },
      },
      {
        id: "real-example",
        heading: { en: "3. Real working example: Weather Tool + VTL View", zh: "3. 真实可运行示例：天气查询工具 + VTL 交互视图" },
        paragraphs: [
          {
            en: "Below is an authentic excerpt directly from Vantaloom's `examples/plugins/hello-weather` plugin. Notice how `vantaloom.fetch`, `vantaloom.storage`, and `vantaloom.view` are **synchronous** inside the goja JS sandbox, while still supporting `async` handlers and interactive form/button callbacks (`vantaloom.viewAction`):",
            zh: "下面摘自本仓真实官方示例 `examples/plugins/hello-weather`。可以看到在 goja JS 沙盒内，`vantaloom.fetch`、`vantaloom.storage`、`vantaloom.view` 均为**同步直调 API**（同时兼容 `async` 回调），且通过 VTL 声明式文本即可在对话里渲染卡片、指标、折线图、表单与刷新按钮：",
          },
        ],
        code: {
          title: { en: "examples/plugins/hello-weather", zh: "真实示例：examples/plugins/hello-weather" },
          tabs: [
            {
              label: { en: "plugin.json", zh: "plugin.json" },
              code: `{
  "id": "dev.vantaloom.hello-weather",
  "version": "3.0.0",
  "name": "Weather Lookup",
  "description": "Fetch live weather from wttr.in and push an interactive VTL view.",
  "author": "vantaloom",
  "runtime": "js",
  "entry": "index.js",
  "permissions": {
    "network": ["wttr.in"],
    "emitEvents": true
  },
  "tools": [
    {
      "name": "weather_lookup",
      "description": "Look up current weather for a city (e.g. beijing, tokyo) and push an interactive card.",
      "risk": "safe",
      "parametersSchema": {
        "type": "object",
        "properties": {
          "city": { "type": "string", "description": "City name in English or pinyin" }
        },
        "required": ["city"]
      }
    }
  ],
  "views": [
    {
      "id": "weather",
      "title": "Weather",
      "surfaces": ["conversation", "pane"],
      "actions": ["refresh", "query"],
      "refresh": { "intervalSec": 900 }
    }
  ]
}`,
            },
            {
              label: { en: "index.js", zh: "index.js" },
              code: `// Safe VTL attribute & body escaping helpers
function q(v) {
  return '"' + String(v ?? "").replace(/\\\\/g, "\\\\\\\\").replace(/"/g, '\\\\"') + '"';
}
function t(v) {
  return String(v ?? "").replace(/\\[/g, "\\\\[").replace(/\\]/g, "\\\\]");
}

function renderWeatherCard(city, tempC, desc) {
  return [
    "[card tt:" + q(city + " Weather") + "]",
    "[row gap:md]",
    "[stat l:Temp tx:" + q(tempC + "°C") + " v:accent]",
    "[badge tx:" + q(desc) + " v:ok]",
    "[/row]",
    "[hr]",
    "[form sub:query]",
    "[input n:city ph:" + q("City name") + " val:" + q(city) + " req]",
    "[btn tx:Query typ:submit v:primary]",
    "[/form]",
    "[btn tx:Refresh clk:refresh]",
    "[/card]"
  ].join("\\n");
}

function queryAndPush(city) {
  const res = vantaloom.fetch("https://wttr.in/" + encodeURIComponent(city) + "?format=j1");
  if (res.status !== 200) throw new Error("HTTP " + res.status);
  const now = JSON.parse(res.body).current_condition[0];
  const desc = now.weatherDesc[0].value;
  vantaloom.storage.set("lastCity", city);
  vantaloom.view("weather", renderWeatherCard(city, now.temp_C, desc), {
    title: city + " Weather",
    instance: city.toLowerCase().replace(/[^a-z0-9]+/g, "-") || "default"
  });
  return city + ": " + desc + ", " + now.temp_C + "°C";
}

vantaloom.tool("weather_lookup", ({ city }) => queryAndPush(String(city || "beijing").trim()));

vantaloom.viewAction("weather", (action, payload) => {
  const city = String((payload && payload.city) || vantaloom.storage.get("lastCity") || "beijing");
  queryAndPush(city);
});`,
            },
            {
              label: { en: "Package .vtlx", zh: "打包 .vtlx 发布包" },
              code: `# Ensure plugin.json is at the archive root (no extra outer wrapper folder)
cd my-vantaloom-plugin

# macOS / Linux
zip -r ../my-vantaloom-plugin.vtlx plugin.json index.js

# Windows PowerShell
Compress-Archive -Path plugin.json, index.js -DestinationPath ..\\my-vantaloom-plugin.zip -Force
Move-Item ..\\my-vantaloom-plugin.zip ..\\my-vantaloom-plugin.vtlx -Force`,
            },
          ],
        },
      },
      {
        id: "dev-loop-studio",
        heading: { en: "4. Hot-reload dev loop & Plugin Studio", zh: "4. 开发者模式热重载与插件工作台调试" },
        paragraphs: [
          {
            en: "You don't need to re-zip on every edit. Load your local directory with **Developer Mode** (`开发者模式`) in Settings → Plugins, then open **Plugin Studio** (`插件工作台` / `/studio`) to inspect registered tools, preview VTL views live in the Playground (`演练场`), tail logs (`日志`), monitor sidecar processes (`进程`), and audit call ledgers (`调用账本`).",
            zh: "开发期间完全无需反复打包：在「设置 → 插件 → 安装插件 → 本地路径」中勾选「开发者模式」挂载源码目录，再打开「插件工作台」（`/studio`），即可在「总览」「配置」「演练场（VTL 实时预览）」「日志」「进程」「跨机」「调用账本」和「影响面」面板中一站式调试。",
          },
        ],
        figures: [
          {
            src: "/docs-shots/plugin-studio.png",
            alt: { en: "Vantaloom Plugin Studio developer window", zh: "Vantaloom 插件工作台（/studio）实拍" },
            badge: { en: "Real UI · Plugin Studio (/studio)", zh: "实机截图 · 插件工作台" },
            caption: {
              en: "Plugin Studio shows runtime-verified registrations (tools, views, model channels), live VTL playground, logs, sidecar process status, cross-machine sharing, and call audit ledger.",
              zh: "插件工作台实拍：展示运行期真正注册成功的工具与视图列表（如 weather_lookup 与 weather 视图动作），配合左侧 8 个开发者诊断视图快速排错。",
            },
          },
        ],
      },
    ],
  },

  /* ───────────────────────────────────────────────────────────────────────────
   * 8. 扩展（开发者指南）— 交给 Agent 开发扩展（规范与示例）
   * ─────────────────────────────────────────────────────────────────────────── */
  {
    slug: "ext-agent-dev",
    category: { en: "Extensions · For Developers", zh: "扩展生态 · 开发者指南" },
    title: { en: "Delegate Extension Dev to an Agent", zh: "交给 Agent 开发扩展（规范与示例）" },
    description: {
      en: "Point Vantaloom, Claude Code, or Codex at the official machine-readable extension docs (llms.txt / all.md) with a battle-tested prompt template so your agent writes valid, permission-safe plugins on the first try.",
      zh: "把官方机器可读规范入口（llms.txt / all.md）、关键约束与开箱即用提示词模板交给 Vantaloom、Claude Code 或 Codex，让 Agent 一次写出符合规范、可直接热重载运行的扩展。",
    },
    readTime: { en: "4 min read", zh: "约 4 分钟阅读" },
    sections: [
      {
        id: "machine-readable-docs",
        heading: { en: "1. Official machine-readable docs for Agents", zh: "1. 官方给 Agent 读的规范接口（llms.txt）" },
        paragraphs: [
          {
            en: "Vantaloom Hub serves clean, Markdown-first extension specs designed specifically for LLM context windows so your coding agent never hallucinates nonexistent APIs or manifest keys:",
            zh: "Vantaloom 官方 Hub 专门面向大语言模型上下文提供了纯净 Markdown 版扩展规范接口，让你的编程 Agent 直接读取最新真实契约，不靠猜、不编造 API：",
          },
        ],
        table: {
          headers: [
            { en: "Endpoint", zh: "规范接口" },
            { en: "When to Give It to Your Agent", zh: "推荐使用方式" },
          ],
          rows: [
            [
              { en: "https://vanta.timefiles.online/api/extension-docs/llms.txt", zh: "https://vanta.timefiles.online/api/extension-docs/llms.txt" },
              { en: "Compact index of all topic URLs — best starting link in a system prompt or task brief", zh: "精简目录索引，最适合放进提示词让 Agent 按需拉取对应章节" },
            ],
            [
              { en: "https://vanta.timefiles.online/api/extension-docs/all.md", zh: "https://vanta.timefiles.online/api/extension-docs/all.md" },
              { en: "Single-file complete reference — paste or fetch when building complex multi-capability plugins", zh: "单文件完整手册，适合构建包含多视图、画布节点或 Sidecar 的复杂扩展" },
            ],
            [
              { en: "https://vanta.timefiles.online/api/extension-docs/<slug>.md", zh: "https://vanta.timefiles.online/api/extension-docs/<slug>.md" },
              { en: "Focused topic docs: overview, quickstart, manifest, tools, views, js-api, sidecar, mcp, permissions", zh: "按专题精准拉取：manifest / tools / views / js-api / mcp / permissions / model-providers" },
            ],
            [
              { en: "https://vanta.timefiles.online/api/plugin-examples", zh: "https://vanta.timefiles.online/api/plugin-examples" },
              { en: "Live catalog of official reference examples (hello-weather, todo-demo, ui-commands, sidecars)", zh: "官方参考示例目录 API，供 Agent 对照真实目录结构与代码风格" },
            ],
          ],
        },
      },
      {
        id: "agent-guardrails",
        heading: { en: "2. Six rules every coding Agent must know up front", zh: "2. 务必提前告诉 Agent 的 6 条硬约束" },
        paragraphs: [
          {
            en: "Including these six facts in your handoff prompt eliminates 95% of first-run validation failures:",
            zh: "在交给 Agent 写代码前附上这 6 条核心约束，可以避开 95% 的常见加载报错：",
          },
        ],
        steps: [
          {
            title: { en: "Strict plugin.json (DisallowUnknownFields)", zh: "plugin.json 严格校验（禁止未知字段）" },
            detail: {
              en: "Do not invent keys like `main`, `scripts`, or `capabilities`. If declaring `requires`, `configSchema`, `commands`, `panels`, `canvasNodes`, `timers`, `events`, or `sharing`, `minHostVersion` is mandatory.",
              zh: "切勿套用 package.json 习惯写 `main` 或臆造字段；凡声明了 `requires` / `configSchema` / `commands` / `panels` / `canvasNodes` / `timers` / `events` / `sharing`，必须同时写 `minHostVersion`。",
            },
          },
          {
            title: { en: "goja JS runtime is a single bundled file — no require(), no DOM, no timers", zh: "goja JS 运行时为单文件沙盒——无 require()、无 DOM、无 setTimeout" },
            detail: {
              en: "All dependencies must be bundled into one `.js` file (`≤ 4 MB`). Never leave dangling promises or `setTimeout`; use `timers[]` + `vantaloom.timer(id, fn)` for periodic work.",
              zh: "如需第三方库须自行打包为单个 `.js`（≤ 4 MB）；不支持 `require()` / `import` / `setTimeout`，定时轮询请用清单的 `timers[]` 配合 `vantaloom.timer()`。",
            },
          },
          {
            title: { en: "Host APIs are synchronous & registrations happen at top-level", zh: "宿主 API 为同步返回，且必须在顶层同步注册" },
            detail: {
              en: "Call `vantaloom.tool(...)`, `vantaloom.viewAction(...)`, and `vantaloom.command(...)` at top-level load time. Host calls like `vantaloom.fetch(...)` and `vantaloom.storage.get(...)` return synchronously.",
              zh: "`vantaloom.tool`、`vantaloom.viewAction`、`vantaloom.command` 等必须在脚本顶层注册完毕（宿主会做清单↔代码双向对齐校验）；`vantaloom.fetch` / `vantaloom.storage` 均为同步返回。",
            },
          },
          {
            title: { en: "Always escape dynamic values in VTL views", zh: "拼接 VTL 视图时务必转义属性值与正文" },
            detail: {
              en: "Wrap attribute values with quotes (`q(val)`) and escape `[` / `]` in text bodies (`t(val)`). Declare every custom button/form action name in `views[].actions` (`$init` / `$refresh` are built-in).",
              zh: "所有 VTL 属性值必须加双引号并用 `q()` 转义，正文中的 `[` `]` 用 `t()` 转义；所有自定义按钮与表单动作名必须写入 `views[].actions`（`$init` 与 `$refresh` 为宿主内置动作无需声明）。",
            },
          },
          {
            title: { en: "Minimal permissions & no hardcoded secrets", zh: "最小权限原则与密钥安全" },
            detail: {
              en: "Declare exact `permissions.network` domains instead of `\"*\"`. Store user tokens via `configSchema` (`type: \"secret\"`, never set a `default`) or `vantaloom.secrets`.",
              zh: "外联域名精确到具体主机名（避免 `\"*\"`）；敏感密钥通过 `configSchema` 的 `type: \"secret\"`（禁止写 `default`）或 `vantaloom.secrets` 托管。",
            },
          },
          {
            title: { en: "Verify in Developer Mode + Plugin Studio", zh: "用开发者模式 + 插件工作台完成闭环自检" },
            detail: {
              en: "Have the agent write a clean folder, then mount it via Settings → Plugins → Local Path (**Developer Mode**), grant permissions, and inspect Plugin Studio (`总览` & `日志`).",
              zh: "让 Agent 生成完整目录后，在「设置 → 插件 → 本地路径（勾选开发者模式）」挂载授权，打开插件工作台核对工具注册与实时日志。",
            },
          },
        ],
      },
      {
        id: "dev-agent-prompts",
        heading: { en: "3. Copy-and-paste prompts for delegating development", zh: "3. 开发者专用：一键复制交给 Agent 的提示词模板" },
        paragraphs: [
          {
            en: "Use these battle-tested prompts with Vantaloom's own coding agent, Claude Code, or Codex:",
            zh: "直接复制下方模板发给 Vantaloom 智能体、Claude Code 或 Codex，把方括号内容替换成你的需求即可开写：",
          },
        ],
        agentPrompts: [
          {
            badge: { en: "For Developers · JS Plugin", zh: "开发者向 · 生成 JS 插件" },
            title: { en: "Master Prompt: Build a Vantaloom JS Plugin from scratch", zh: "通用模板：让 Agent 从零编写一个 Vantaloom JS 扩展" },
            hint: {
              en: "Directs the agent to read official llms.txt spec first and obey goja + strict manifest rules.",
              zh: "引导 Agent 先读取官方 llms.txt 规范并严格遵守 goja 沙盒与清单校验规则。",
            },
            prompt: {
              en: `Build a Vantaloom extension in ./my-vantaloom-plugin/ that [describe what your extension should do, e.g. queries Linear issues and displays an interactive VTL board].

Before writing any code, read Vantaloom's official extension spec:
- Index: https://vanta.timefiles.online/api/extension-docs/llms.txt
- Manifest & JS API: https://vanta.timefiles.online/api/extension-docs/manifest.md and js-api.md

Strict constraints:
1. Create plugin.json at the folder root using ONLY documented fields (strict DisallowUnknownFields parser). Set runtime: "js", entry: "index.js", a lowercase reverse-domain id, and include minHostVersion if using configSchema/commands/requires/etc.
2. Keep permissions minimal: exact hostnames in permissions.network (never "*"), emitEvents: true only if pushing VTL views, and use configSchema type "secret" (no default) for API keys.
3. index.js runs inside pure-Go goja: single self-contained file, NO require()/ESM imports, NO DOM, NO setTimeout/setInterval. Register all vantaloom.tool / vantaloom.viewAction handlers at top-level.
4. For VTL views, include q() and t() escaping helpers and declare every custom action in views[].actions.
5. After creating the files, validate JSON syntax, double-check manifest <-> code tool/view alignment, and tell me the exact local path to mount in Settings -> Plugins (Developer Mode).`,
              zh: `请在 ./my-vantaloom-plugin/ 目录中为我开发一个 Vantaloom 扩展，功能需求：[描述你想做的能力，例如：查询团队 GitHub Issue 并在对话中渲染可筛选的 VTL 卡片]。

写代码前请先阅读 Vantaloom 官方扩展开发规范：
- 索引：https://vanta.timefiles.online/api/extension-docs/llms.txt
- 清单与 JS API：https://vanta.timefiles.online/api/extension-docs/manifest.md 与 js-api.md

请严格遵守以下约束：
1. 在根目录创建 plugin.json，只使用规范中存在的字段（宿主开启 DisallowUnknownFields 严格校验）；使用 runtime: "js"、entry: "index.js"、小写反向域名 id；若用到了 configSchema / commands / requires 等进阶字段，务必填写 minHostVersion；
2. 遵循最小权限原则：permissions.network 仅写必需域名（禁止 "*"）；如需 API Key 使用 configSchema 的 type: "secret"（禁止写 default）；
3. index.js 运行在纯 Go goja 沙盒内：必须为单文件，禁止 require()/import、DOM 与 setTimeout/setInterval；所有 vantaloom.tool / vantaloom.viewAction 必须在顶层同步注册；
4. 若推送 VTL 视图，务必编写 q() / t() 转义工具函数，并在 views[].actions 中声明所有自定义动作；
5. 完成后请自检 JSON 合法性与清单↔代码工具/视图双向一致性，并告诉我如何在「设置 → 插件 → 本地路径（开发者模式）」挂载与测试。`,
            },
          },
          {
            badge: { en: "For Developers · Sidecar HTTP", zh: "开发者向 · 本地 Sidecar 服务" },
            title: { en: "Scaffold a Node.js / Python sidecar-http plugin", zh: "让 Agent 脚手架搭建一个 sidecar-http 本地服务扩展" },
            hint: {
              en: "Includes loopback-only bind, VANTALOOM_SIDECAR_PORT_FILE, Bearer token auth, and /info health contract.",
              zh: "包含 127.0.0.1 绑定、端口文件回写、Bearer Token 鉴权与 /info 健康探针契约。",
            },
            prompt: {
              en: `Scaffold a Vantaloom sidecar-http extension in ./my-sidecar-plugin/ using [Node.js / Python] that exposes [describe native tools or local model/panel].

Follow Vantaloom's sidecar-http wire contract (see https://vanta.timefiles.online/api/extension-docs/all.md):
1. plugin.json: runtime: "sidecar-http", permissions: { "process": true }, sidecar: { command, args, health: "/info" }.
2. Bind ONLY to 127.0.0.1:0, write the bound port to process.env.VANTALOOM_SIDECAR_PORT_FILE, and verify Authorization: Bearer $VANTALOOM_SIDECAR_TOKEN on every request.
3. Implement GET /info returning declared tools/views and POST /invoke handling tool arguments cleanly with structured error handling.
4. Provide a quick local smoke-test script and a packaging command to produce a .vtlx archive.`,
              zh: `请使用 [Node.js / Python] 在 ./my-sidecar-plugin/ 目录搭建一个 Vantaloom sidecar-http 扩展，提供 [描述需要调用的本地原生能力或面板]。

请遵循 Vantaloom sidecar-http 通信契约（见 https://vanta.timefiles.online/api/extension-docs/all.md）：
1. plugin.json 中声明 runtime: "sidecar-http"、permissions: { "process": true } 以及 sidecar: { command, args, health: "/info" }；
2. 进程仅监听 127.0.0.1:0，启动后将实际端口写入环境变量 VANTALOOM_SIDECAR_PORT_FILE 指定路径，并对所有请求校验 Authorization: Bearer $VANTALOOM_SIDECAR_TOKEN；
3. 实现 GET /info 返回能力声明，以及 POST /invoke 处理工具调用并返回清晰错误信息；
4. 附带一个本地冒烟测试脚本与打包为 .vtlx 的命令。`,
            },
          },
        ],
      },
      {
        id: "minimal-starter",
        heading: { en: "4. Minimal 15-line starter template (zero permissions)", zh: "4. 极简 15 行零权限起步模板（复制即跑）" },
        paragraphs: [
          {
            en: "Want to verify your local Developer Mode loop in 30 seconds? Based on `examples/plugins/ui-commands`, these two tiny files require **zero** permissions and register a command palette action with a configurable greeting:",
            zh: "想在 30 秒内先跑通本地「开发者模式」热重载闭环？基于官方示例 `examples/plugins/ui-commands`，下面这两个文件**零权限要求**，即可向命令面板注册一条带自定义配置项的快捷指令：",
          },
        ],
        code: {
          title: { en: "Zero-permission UI Command starter", zh: "零权限命令面板插件起步模板" },
          tabs: [
            {
              label: { en: "plugin.json", zh: "plugin.json" },
              code: `{
  "id": "dev.example.quick-greet",
  "version": "1.0.0",
  "name": "Quick Greet",
  "description": "Minimal zero-permission command palette plugin.",
  "minHostVersion": "0.20.0",
  "requires": ["uiCommands", "configSchema"],
  "runtime": "js",
  "entry": "index.js",
  "permissions": {},
  "configSchema": [
    {
      "key": "greeting",
      "label": "Greeting Text",
      "type": "string",
      "default": "Hello from my Vantaloom extension!"
    }
  ],
  "commands": [
    {
      "id": "greet",
      "title": "Run Quick Greet",
      "menus": ["palette"]
    }
  ]
}`,
            },
            {
              label: { en: "index.js", zh: "index.js" },
              code: `vantaloom.command("greet", function () {
  const cfg = vantaloom.config();
  const msg = String(cfg.greeting || "Hello from my Vantaloom extension!");
  vantaloom.log("info", "quick-greet triggered: " + msg);
  return { message: msg };
});`,
            },
          ],
        },
        linkCards: [
          {
            title: { en: "Open Official Agent Spec (llms.txt)", zh: "打开官方 Agent 规范入口（llms.txt）" },
            desc: { en: "Raw machine-readable extension docs index hosted on Hub.", zh: "直接查看托管在官方 Hub 上的机器可读扩展文档索引。" },
            icon: BookOpen,
            accentBg: "#141416",
            href: "https://vanta.timefiles.online/api/extension-docs/llms.txt",
          },
          {
            title: { en: "Explore Live Extensions Store", zh: "返回浏览扩展市场" },
            desc: { en: "Inspect curated Sidecar, MCP, JS Plugin, and Canvas extensions.", zh: "浏览已收录的本地 Sidecar、MCP、JS 插件与画布扩展。" },
            icon: Terminal,
            accentBg: "#1c57e8",
            openExtensions: true,
          },
        ],
      },
    ],
  },
]
