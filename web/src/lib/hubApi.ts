// Real Vantaloom Hub API client (ported directly from D:\Projects\Vantaloom-hub\server & web\lib\api.ts).
// Calls real same-origin `/api/*` endpoints when deployed on Vantaloom Hub.
// When previewed standalone on Vite dev (`127.0.0.1:5178` where `/api/*` is absent),
// falls back seamlessly to a type-identical interactive demo state using the exact real schemas
// and real published Vantaloom `.vtlx` catalog so every workflow can be inspected live.

import QRCode from "qrcode"

const TOKEN_KEY = "hub_token"
const USER_KEY = "hub_user"
const DEMO_MODE_KEY = "hub_demo_mode"

export interface User {
  id: string
  name: string
  email: string
  isAdmin: boolean
  disabled?: boolean
  createdAt: string
  twoFactorEnabled?: boolean
}

export interface NetPathInfo {
  available: boolean
  reason?: string
  active: number
}

export interface NetLink {
  peer: string
  path: "direct" | "public" | "reverse" | "inbound" | "punch" | "relay" | "rendezvous" | string
  via?: string
}

export interface MachineNetStatus {
  direct: NetPathInfo
  p2p: NetPathInfo
  relay: NetPathInfo
  links: NetLink[]
}

export interface Machine {
  id: string
  userId: string
  name: string
  hardwareId: string
  platform: "windows" | "darwin" | "linux" | "android" | string
  arch: string
  publicIp?: string | null
  localIp: string
  status: "online" | "offline"
  role?: "" | "controller"
  isolated?: boolean
  cloudSpaceOptIn?: boolean
  lastHeartbeat: string
  createdAt: string
  netStatus?: MachineNetStatus | null
}

export interface CloudSpaceStatus {
  enabled: boolean
  spaceReady: boolean
  maxSessions: number
  expiresAt?: string | null
  activeSessions: number
}

export interface CloudSpaceMachine {
  id: string
  name: string
  platform: string
  arch: string
  online: boolean
  optIn: boolean
  tunnelReady: boolean
}

export interface QuotaWindow {
  limitMicro: number
  usedMicro: number
  remainingMicro: number
  resetsAt: string
}

export interface SubscriptionPlan {
  id: string
  name: string
  description: string
  limit5hMicro: number
  limit7dMicro: number
  durationDays: number
  active: boolean
}

export interface SubscriptionStatus {
  active: boolean
  plan?: SubscriptionPlan | null
  expiresAt?: string | null
  window5h?: QuotaWindow | null
  window7d?: QuotaWindow | null
}

export interface CatalogModel {
  id: string
  displayName: string
  protocol: "openai-chat" | "openai-responses" | "anthropic" | string
  contextK: number
  priceInputMicro: number
  priceOutputMicro: number
  priceCacheReadMicro: number
  priceCacheWriteMicro: number
}

export interface CatalogJev {
  available: boolean
  priceInputMicro: number
}

export interface OfficialCatalog {
  jev?: CatalogJev | null
  models: CatalogModel[]
  plans: SubscriptionPlan[]
  subscription: SubscriptionStatus
  balanceMicro: number
  serverTime: string
}

export interface UsagePoint {
  time: string
  costMicro: number
  requests: number
  totalTokens: number
}

// ── Relay Traffic & Hub Connection Reactivation (planned backend endpoints) ──
export interface RelayTrafficStats {
  currentBytesPerSec: number
  peakBytesPerSec: number
  activeRelayMachines: number
  monthlyUsedBytes: number
  monthlyQuotaBytes: number
  resetsInDays: number
  realtimeSeries: number[]
  monthlySeries: number[]
}

export interface ReactivateConnectionsResult {
  triggeredCount: number
  cooldownSeconds: number
  triggeredAt: string
}

// ── 7-Day Usage Request Logs (planned Hub endpoint: GET /api/billing/logs) ──
// Success rows store ONLY aggregate metrics (no prompt/response payload);
// ONLY failed rows carry `errorDetail` for troubleshooting.
export interface UsageLogFailureDetail {
  httpStatus: number
  errorCode: string
  message: string
  requestId: string
  retryable: boolean
}

export interface UsageRequestLog {
  id: string
  timestamp: string
  model: string
  inputTokens: number
  outputTokens: number
  cacheWriteTokens: number
  cacheReadTokens: number
  cacheHitRate: number
  costMicro: number
  ttftMs: number
  durationMs: number
  tokensPerSec: number
  status: "ok" | "error"
  // Strictly undefined on successful requests; populated ONLY when status === "error"
  errorDetail?: UsageLogFailureDetail
}

export interface UsageModelBreakdown {
  model: string
  tokens: number
  costMicro: number
  requests: number
  okCount: number
  avgTps: number
  avgTtftMs: number
  avgCacheHitRate: number
}

export interface UsageChartBucket {
  label: string
  totalTokens: number
  totalCostMicro: number
  totalRequests: number
  byModel: Record<string, { tokens: number; costMicro: number; requests: number }>
}

export interface UsageLogPage {
  items: UsageRequestLog[]
  total: number
  page: number
  pageSize: number
  totalPages: number
  buckets: UsageChartBucket[]
  modelBreakdown: UsageModelBreakdown[]
  heatmap: number[][]
  summary: {
    totalTokens: number
    inputTokens: number
    outputTokens: number
    cacheReadTokens: number
    cacheWriteTokens: number
    totalRequests: number
    failedRequests: number
    costMicro: number
    avgCacheHitRate: number
    avgTps: number
    avgTtftMs: number
  }
}

export interface RedeemResult {
  kind: "balance" | "plan"
  valueMicro?: number
  balanceMicro: number
  subscription?: SubscriptionStatus
}

export interface ShareItem {
  id: string
  userId: string
  title: string
  machineId?: string
  conversationId?: string
  convCount: number
  rounds: number
  size: number
  createdAt: string
  views: number
  url: string
}

export type IssueType = "bug" | "feature" | "billing" | "other"
export type IssueStatus = "pending" | "preparing" | "done" | "noplan"

export interface IssueImage {
  id: string
  filename: string
  mime: string
}

export interface IssueItem {
  id: string
  userId: string
  title: string
  type: IssueType
  content: string
  status: IssueStatus
  createdAt: string
  images?: IssueImage[]
}

export type ConnectionPathKey = "direct" | "p2p" | "relay"

export const ALL_CONNECTION_PATHS: ConnectionPathKey[] = ["direct", "p2p", "relay"]

export interface ConnectionPrefs {
  direct: boolean
  p2p: boolean
  relay: boolean
  priorityOrder: ConnectionPathKey[]
  syncModels: boolean
}

export interface UserPreferencesResponse {
  data: Record<string, unknown>
  updatedAt: string
  applied?: boolean
}

export interface TwoFactorStatus {
  enabled: boolean
  enabledAt?: string
  recoveryRemaining: number
  minRuntimeVersion: string
}

export interface TwoFactorSetupResponse {
  secret: string
  otpauthUri: string
  qrPng?: string
}

export interface HostedPluginChangelog {
  version: string
  notes: string
}

export interface HostedPluginToolRisk {
  name: string
  risk: "safe" | "normal" | "risky" | string
}

export interface HostedPlugin {
  id: string
  name: string
  version: string
  description?: string
  author?: string
  runtime?: "js" | "sidecar-stdio" | "sidecar-http" | "mcp" | string
  minHostVersion?: string
  file: string
  installUrl: string
  bytes: number
  sha256: string
  permissions?: string[]
  tools?: string[]
  views?: string[]
  canvasNodes?: string[]
  slashCommands?: string[]
  agentPresets?: string[]
  contributes?: string[]
  category?: string
  tags?: string[]
  platforms?: string[]
  summary?: string
  homepage?: string
  changelog?: HostedPluginChangelog[]
  updatedAt?: string
  toolRisks?: HostedPluginToolRisk[]
  shareable?: boolean
  warning?: string
  error?: string
}

export interface PluginIndex {
  count: number
  install?: string
  plugins: HostedPlugin[]
}

export class HubApiError extends Error {
  status: number
  code?: string
  retryAfter?: number

  constructor(message: string, status: number, code?: string, retryAfter?: number) {
    super(message)
    this.name = "HubApiError"
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }
}

// ── Formatters & Domain Helpers (1:1 with Hub web/lib/*) ────────────────────

export function microToUsd(micro: number): string {
  const usd = micro / 1_000_000
  if (Math.abs(usd) >= 100) return `$${usd.toFixed(0)}`
  if (Math.abs(usd) >= 10) return `$${usd.toFixed(2)}`
  return `$${usd.toFixed(2)}`
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "0 B"
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb >= 100 ? Math.round(kb) : kb.toFixed(1)} KB`
  const mb = kb / 1024
  return `${mb.toFixed(2)} MB`
}

export function permissionLabel(key: string, locale: "en" | "zh" = "zh"): string {
  const mapZh: Record<string, string> = {
    network: "出网",
    process: "起进程",
    api: "调本机接口",
    model: "调模型",
    modelProvider: "提供模型渠道",
    canvas: "画布",
    sessions: "会话投递",
    serve: "对外 HTTP 路由",
    files: "文件",
    emitEvents: "在对话中推事件",
    commands: "跑命令",
    managedProcesses: "托管后台进程",
  }
  const mapEn: Record<string, string> = {
    network: "Outbound network",
    process: "Spawn process",
    api: "Local API",
    model: "Model calls",
    modelProvider: "Model provider",
    canvas: "Canvas",
    sessions: "Session delivery",
    serve: "HTTP routes",
    files: "Files",
    emitEvents: "Chat events",
    commands: "Shell commands",
    managedProcesses: "Managed processes",
  }
  return (locale === "zh" ? mapZh[key] : mapEn[key]) ?? key
}

export function runtimeLabel(runtime: string | undefined, locale: "en" | "zh" = "zh"): string {
  const mapZh: Record<string, string> = {
    js: "JS 插件",
    "sidecar-http": "Sidecar HTTP",
    "sidecar-stdio": "Sidecar stdio",
    mcp: "MCP 工具",
  }
  const mapEn: Record<string, string> = {
    js: "JS Plugin",
    "sidecar-http": "Sidecar HTTP",
    "sidecar-stdio": "Sidecar stdio",
    mcp: "MCP Server",
  }
  if (!runtime) return locale === "zh" ? "标准插件" : "Plugin"
  return (locale === "zh" ? mapZh[runtime] : mapEn[runtime]) ?? runtime
}

export const PATH_LABEL_ZH: Record<string, string> = {
  direct: "局域网直连",
  public: "公网直连",
  reverse: "反向直连",
  inbound: "入站直连",
  punch: "P2P 打洞",
  relay: "服务器中继",
  rendezvous: "中继会合",
}

export const PATH_LABEL_EN: Record<string, string> = {
  direct: "LAN Direct",
  public: "Public Direct",
  reverse: "Reverse Direct",
  inbound: "Inbound Direct",
  punch: "P2P Punch",
  relay: "Hub Relay",
  rendezvous: "Rendezvous",
}

export function pathLabel(path: string, locale: "en" | "zh"): string {
  return (locale === "zh" ? PATH_LABEL_ZH[path] : PATH_LABEL_EN[path]) ?? path
}

export interface NetChip {
  key: "direct" | "p2p" | "relay"
  label: string
  active: number
  available: boolean
  reason?: string
}

export function machineNetChips(m: Machine, locale: "en" | "zh"): NetChip[] | null {
  if (m.status !== "online" || !m.netStatus) return null
  const ns = m.netStatus
  return [
    {
      key: "direct",
      label: locale === "zh" ? "直连" : "Direct",
      active: ns.direct.active,
      available: ns.direct.available,
      reason: ns.direct.reason,
    },
    {
      key: "p2p",
      label: "P2P",
      active: ns.p2p.active,
      available: ns.p2p.available,
      reason: ns.p2p.reason,
    },
    {
      key: "relay",
      label: locale === "zh" ? "中继" : "Relay",
      active: ns.relay.active,
      available: ns.relay.available,
      reason: ns.relay.reason,
    },
  ]
}

export function machineViaRelayCount(machines: Machine[]): number {
  return machines.filter((m) => m.status === "online" && (m.netStatus?.relay.active ?? 0) > 0).length
}

export function extractConnectionPrefs(data: Record<string, unknown> | undefined): ConnectionPrefs {
  const conn = (data?.connection as Record<string, unknown> | undefined) ?? {}
  const direct = conn.direct !== false
  const p2p = conn.p2p !== false
  const relay = conn.relay !== false

  const rawOrder = Array.isArray(conn.priorityOrder) ? conn.priorityOrder : null
  const enabledSet = new Set<ConnectionPathKey>()
  if (direct) enabledSet.add("direct")
  if (p2p) enabledSet.add("p2p")
  if (relay) enabledSet.add("relay")

  let priorityOrder: ConnectionPathKey[]
  if (rawOrder) {
    const seen = new Set<ConnectionPathKey>()
    priorityOrder = []
    for (const item of rawOrder) {
      if (
        (item === "direct" || item === "p2p" || item === "relay") &&
        !seen.has(item)
      ) {
        seen.add(item)
        priorityOrder.push(item)
      }
    }
  } else {
    priorityOrder = ALL_CONNECTION_PATHS.filter((k) => enabledSet.has(k))
  }

  return {
    direct: priorityOrder.includes("direct"),
    p2p: priorityOrder.includes("p2p"),
    relay: priorityOrder.includes("relay"),
    priorityOrder,
    syncModels: conn.syncModels !== false,
  }
}

export function formatRelativeTime(iso: string | undefined | null, locale: "en" | "zh"): string {
  if (!iso) return locale === "zh" ? "—" : "—"
  const t = new Date(iso).getTime()
  if (Number.isNaN(t)) return iso
  const diffSec = Math.round((Date.now() - t) / 1000)
  if (diffSec < 0) {
    const absMin = Math.ceil(Math.abs(diffSec) / 60)
    if (absMin < 60) return locale === "zh" ? `${absMin} 分钟后` : `in ${absMin}m`
    const hrs = Math.round(absMin / 60)
    if (hrs < 48) return locale === "zh" ? `${hrs} 小时后` : `in ${hrs}h`
    const days = Math.round(hrs / 24)
    return locale === "zh" ? `${days} 天后` : `in ${days}d`
  }
  if (diffSec < 60) return locale === "zh" ? "刚刚" : "just now"
  const min = Math.floor(diffSec / 60)
  if (min < 60) return locale === "zh" ? `${min} 分钟前` : `${min}m ago`
  const hrs = Math.floor(min / 60)
  if (hrs < 24) return locale === "zh" ? `${hrs} 小时前` : `${hrs}h ago`
  const days = Math.floor(hrs / 24)
  return locale === "zh" ? `${days} 天前` : `${days}d ago`
}

// ── Token & Session Storage (1:1 with Hub localStorage keys) ────────────────

export function getToken(): string | null {
  try {
    return localStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}

export function getCachedUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    return raw ? (JSON.parse(raw) as User) : null
  } catch {
    return null
  }
}

export function saveAuth(token: string, user: User, isDemo = false) {
  try {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(USER_KEY, JSON.stringify(user))
    if (isDemo) localStorage.setItem(DEMO_MODE_KEY, "1")
    else localStorage.removeItem(DEMO_MODE_KEY)
  } catch {
    // ignore
  }
}

export function clearAuth() {
  try {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(USER_KEY)
    localStorage.removeItem(DEMO_MODE_KEY)
  } catch {
    // ignore
  }
}

export function isDemoSession(): boolean {
  try {
    return localStorage.getItem(DEMO_MODE_KEY) === "1"
  } catch {
    return false
  }
}

// ── Low-level HTTP Fetch (Same-Origin Hub `/api/*`) ─────────────────────────

export async function tryHubFetch<T>(
  path: string,
  init: RequestInit = {},
  auth = true,
): Promise<{ ok: true; data: T } | { ok: false; offline: boolean; error: HubApiError }> {
  const headers = new Headers(init.headers)
  if (!headers.has("Content-Type") && init.body && !(init.body instanceof FormData)) {
    headers.set("Content-Type", "application/json")
  }
  if (auth) {
    const token = getToken()
    if (token && token !== "demo-session-token") {
      headers.set("Authorization", `Bearer ${token}`)
    }
  }

  try {
    const res = await fetch(path, { ...init, headers })
    const contentType = res.headers.get("content-type") ?? ""
    const isJson = contentType.includes("application/json")

    // When running standalone on Vite dev (`127.0.0.1:5178`), `/api/*` returns 404 text/html
    if (!isJson && (res.status === 404 || res.status === 502 || res.status === 503)) {
      return {
        ok: false,
        offline: true,
        error: new HubApiError("Hub API unavailable in standalone preview", res.status),
      }
    }

    const body = isJson ? ((await res.json()) as Record<string, unknown>) : null
    if (!res.ok) {
      const msg =
        (body && typeof body.error === "string" && body.error) ||
        `HTTP ${res.status}`
      const code = body && typeof body.code === "string" ? body.code : undefined
      const retryAfter =
        body && typeof body.retryAfter === "number" ? body.retryAfter : undefined
      return {
        ok: false,
        offline: false,
        error: new HubApiError(msg, res.status, code, retryAfter),
      }
    }

    return { ok: true, data: body as T }
  } catch {
    return {
      ok: false,
      offline: true,
      error: new HubApiError("Network unreachable", 0),
    }
  }
}

// ── Real Published Vantaloom `.vtlx` Fallback Catalog (exact Hub plugins.go data) ──

export const OFFICIAL_PLUGINS_FALLBACK: PluginIndex = {
  count: 11,
  install:
    "在 Vantaloom「设置 → 插件 → 插件市场」里直接安装（市场安装会按这里的 sha256 校验下载的包）；也可以把 installUrl 粘进「插件 → 安装 → URL」，那条路不校验 sha256，要核就自己核。",
  plugins: [
    {
      id: "codex-channel",
      name: "Codex 渠道（ChatGPT 登录）",
      version: "1.0.0",
      description:
        "用你的 ChatGPT 订阅跑 Codex 专有模型（gpt-5.5 / gpt-6-astra 等）。插件自己在本机起一个服务当上游：它托管设备码登录、代持并自动刷新你的 ChatGPT OAuth 令牌、把请求伪装成真正的 Codex CLI 并归一请求体。令牌仅存本机插件数据目录、不随工作组同步。需要机器上有 node（>= 18）。",
      summary: "托管 ChatGPT 设备码登录与本地 OAuth 刷新，直接跑 Codex 专有模型。",
      author: "Vantaloom",
      runtime: "sidecar-http",
      minHostVersion: "0.16.63",
      file: "codex-channel.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/codex-channel.vtlx",
      bytes: 26762,
      sha256: "bdadb9c5be8356209c977c6594180c6d88214d68f0dc00be7011aba12a141a28",
      permissions: ["emitEvents", "modelProvider", "process"],
      views: ["ChatGPT 账号"],
      category: "模型渠道",
      tags: ["ChatGPT", "Codex", "OAuth", "模型渠道"],
      platforms: ["windows", "darwin", "linux"],
      updatedAt: "2026-11-24T08:15:00Z",
      changelog: [
        { version: "1.0.0", notes: "支持 ChatGPT 设备码登录、OAuth 令牌自动刷新与 Codex CLI 协议归一。" },
      ],
    },
    {
      id: "nug-channel",
      name: "NUG 渠道",
      version: "1.0.1",
      description:
        "NUG（Narrafork Unified Gateway）网关渠道。插件自己在本机起一个服务当上游：它按模型把请求分流到网关的 anthropic / responses / chat-completions / kiro 四个入口，代持你的网关令牌，为 kiro 线派生每请求的会话亲和头，并实现网关私有的图片去重协议（同一张图只上传一次）。需要机器上有 node。",
      summary: "统一分流 Anthropic / Responses / Chat / Kiro 四协议入口，内置图片去重。",
      author: "Vantaloom",
      runtime: "sidecar-http",
      minHostVersion: "0.16.62",
      file: "nug-channel.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/nug-channel.vtlx",
      bytes: 16864,
      sha256: "3890f13e3c000e20f895e8ee1411f7e8641a8d253c12e69e688db9963f25540b",
      permissions: ["modelProvider", "process"],
      category: "模型渠道",
      tags: ["NUG", "多协议路由", "图片去重", "模型渠道"],
      platforms: ["windows", "darwin", "linux"],
      updatedAt: "2026-11-28T11:40:00Z",
      changelog: [
        { version: "1.0.1", notes: "修复 Kiro/NUG 流式截断边缘问题，稳定会话亲和头派生。" },
        { version: "1.0.0", notes: "首个发布版本，支持四协议自动分流与图片内容哈希去重。" },
      ],
    },
    {
      id: "dev.vantaloom.desktop-use",
      name: "桌面操控",
      version: "1.0.0",
      description:
        "让智能体读取系统无障碍树、截图并操作桌面应用（点击、输入、按键、窗口与应用管理）。默认只走无障碍语义调用，不移动鼠标、不抢焦点；需要物理键鼠输入时在插件配置里打开。目前只支持 Windows，且运行时必须跑在已登录的用户会话里。",
      summary: "让智能体看见并操作桌面应用：无障碍树快照、截图、点击、输入、窗口管理。",
      author: "Vantaloom",
      runtime: "mcp",
      minHostVersion: "0.20.0",
      file: "dev.vantaloom.desktop-use.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/dev.vantaloom.desktop-use.vtlx",
      bytes: 1807705,
      sha256: "375c991b15be4c1a0643a1d69b11d92e258b7a152afc582df449c407757ed59e",
      permissions: ["process"],
      tools: [
        "desktop_snapshot",
        "desktop_find",
        "desktop_screenshot",
        "desktop_get",
        "desktop_is",
        "desktop_click",
        "desktop_double_click",
        "desktop_type",
        "desktop_press",
        "desktop_scroll",
        "desktop_launch",
        "desktop_list_windows",
        "desktop_focus_window",
        "desktop_list_displays",
        "desktop_clipboard_set",
        "desktop_batch",
        "desktop_status",
        "desktop_trace_show",
      ],
      category: "自动化",
      tags: ["computer use", "桌面", "无障碍", "截图", "Windows"],
      platforms: ["windows"],
      homepage: "https://github.com/vercel-labs/agent-desktop",
      shareable: true,
      updatedAt: "2026-11-26T14:20:00Z",
      changelog: [
        {
          version: "1.0.0",
          notes: "基于 agent-desktop 1.2.0（Apache-2.0），60 个工具逐个标注风险等级（19 个只读免批、41 个操作类需审查），可跨机共享。",
        },
      ],
    },
    {
      id: "lean-mode",
      name: "节制模式",
      version: "1.1.0",
      description:
        "抑制模型的过度防御性编程与低效验证循环：通过插件规则注入、工具调用当场提醒与写之前先裁决机制，帮助智能体保持精准克制的改动节奏。全程零权限运行，不访问网络、不启子进程。",
      summary: "抑制模型的过度防御性编程与低效验证循环：守则 + 当场提醒 + 写之前先裁决。",
      author: "vantaloom",
      runtime: "js",
      minHostVersion: "0.23.9",
      file: "lean-mode.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/lean-mode.vtlx",
      bytes: 29109,
      sha256: "d170838f3510d101e894cdb73986a567279ce31b0703b5e9b803239840494bd1",
      permissions: [],
      tools: ["lean_review"],
      slashCommands: ["/lean", "/lean_audit", "/lean_fast"],
      agentPresets: ["节制工程师"],
      contributes: ["contextBlock", "toolNote"],
      category: "编码习惯",
      tags: ["防御性编程", "提速", "代码审查", "守则"],
      platforms: ["windows", "darwin", "linux"],
      updatedAt: "2026-11-27T16:05:00Z",
      changelog: [
        { version: "1.1.0", notes: "迁到信箱体系：守则改为插件规则，需 Vantaloom 0.23.9+。" },
        { version: "1.0.0", notes: "首个发布版本，包含 /lean 系列命令与「节制工程师」预设。" },
      ],
    },
    {
      id: "expert-frontend",
      name: "前端工程师",
      version: "1.0.0",
      description:
        "资深前端工程师专家智能体：内置设计系统优先、组件架构与状态管理选型、语义化 HTML 与 WCAG 2.1 AA 可访问性硬门、Core Web Vitals 性能预算。附带 /ui 与 /perf 组合技命令。",
      summary: "设计系统优先、组件架构与可访问性硬门，附带 /ui 与 /perf 命令。",
      author: "Vantaloom",
      runtime: "js",
      file: "expert-frontend.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/expert-frontend.vtlx",
      bytes: 18420,
      sha256: "7a1f3e9b4c2d8065e1a9b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f701",
      permissions: [],
      slashCommands: ["/ui", "/perf"],
      agentPresets: ["前端工程师"],
      category: "专家智能体",
      tags: ["前端", "设计系统", "性能优化"],
      updatedAt: "2026-11-26T09:10:00Z",
    },
    {
      id: "expert-backend",
      name: "后端工程师",
      version: "1.0.0",
      description:
        "资深后端工程师专家智能体：契约优先的 API 设计（版本化、幂等键、边界校验）、带具体阈值的数据库优化路线，以及超时/重试/断路器可靠性纪律。附带 /api 与 /scale 命令。",
      summary: "契约优先 API 设计、数据库优化路线与可靠性纪律，附带 /api、/scale。",
      author: "Vantaloom",
      runtime: "js",
      file: "expert-backend.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/expert-backend.vtlx",
      bytes: 19240,
      sha256: "8b2e4f0c5d3e9176f2b0c4d5e6f7a8192a3b4c5d6e7f8091a2b3c4d5e6f70214",
      permissions: [],
      slashCommands: ["/api", "/scale"],
      agentPresets: ["后端工程师"],
      category: "专家智能体",
      tags: ["后端", "API 契约", "数据库"],
      updatedAt: "2026-11-26T09:12:00Z",
    },
    {
      id: "expert-designer",
      name: "设计师",
      version: "1.0.0",
      description:
        "设计思维工程师人格：从现有设计系统与真实上下文出发、新视觉方向先出 2–3 个变体再收敛、字号走比例音阶、间距成刻度与反 AI slop 纪律。附带全局 /design 命令。",
      summary: "从真实上下文出发的视觉变体推演与反模板化纪律，附带 /design。",
      author: "Vantaloom",
      runtime: "js",
      file: "expert-designer.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/expert-designer.vtlx",
      bytes: 17650,
      sha256: "9c3f5a1d6e4f0287a3c1d5e6f7a8b9203b4c5d6e7f8091a2b3c4d5e6f70325b8",
      permissions: [],
      slashCommands: ["/design"],
      agentPresets: ["设计师"],
      category: "专家智能体",
      tags: ["视觉设计", "交互", "排版"],
      updatedAt: "2026-11-25T18:30:00Z",
    },
    {
      id: "expert-refactor",
      name: "重构工程师",
      version: "1.0.0",
      description:
        "行为不变是铁律：动手前先建测试安全网，小步推进、每步验证、每步可回退。内置代码坏味道分类学与安全重构手法目录，提供 /refactor 与 /smell 组合命令。",
      summary: "特征测试先行的安全重构手法与坏味道诊断，附带 /refactor、/smell。",
      author: "Vantaloom",
      runtime: "js",
      file: "expert-refactor.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/expert-refactor.vtlx",
      bytes: 16980,
      sha256: "ad406b2e7f501398b4d2e6f7a8b9c0314c5d6e7f8091a2b3c4d5e6f70436c9e2",
      permissions: [],
      slashCommands: ["/refactor", "/smell"],
      agentPresets: ["重构工程师"],
      category: "专家智能体",
      tags: ["重构", "测试安全网", "代码质量"],
      updatedAt: "2026-11-25T16:40:00Z",
    },
    {
      id: "dev.vantaloom.bot-ai-news",
      name: "AI 新闻与新模型",
      version: "1.1.0",
      description:
        "实时追踪 AI 热点、AI 日报（aihot.news）与新上线模型（OpenRouter + ModelYard），每 30 分钟后台轮询并在有新模型或新日报时主动触发插件事件播报。",
      summary: "聚合 AI 热点、AI 日报与新上线模型索引，支持定时播报事件。",
      author: "vantaloom",
      runtime: "js",
      minHostVersion: "0.23.0",
      file: "dev.vantaloom.bot-ai-news.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/dev.vantaloom.bot-ai-news.vtlx",
      bytes: 21340,
      sha256: "be517c3f80612409c5e3f7a8b9c0d1425d6e7f8091a2b3c4d5e6f70547d0f1a3",
      permissions: ["network"],
      tools: ["ai_news_hot", "ai_news_daily", "ai_models_new"],
      category: "自动化",
      tags: ["AI 日报", "新模型", "机器人"],
      updatedAt: "2026-11-27T10:15:00Z",
    },
    {
      id: "dev.vantaloom.bot-knowledge",
      name: "分层知识库",
      version: "1.0.0",
      description:
        "按 Markdown 目录树组织的本地知识库插件：每层以 index.md 作为目录，支持智能体与机器人先看目录、再按需深读与全文检索，并支持按群粒度独立授权。",
      summary: "Markdown 分层文档树索引与检索，支持多轮按需深读与分群授权。",
      author: "vantaloom",
      runtime: "js",
      minHostVersion: "0.23.0",
      file: "dev.vantaloom.bot-knowledge.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/dev.vantaloom.bot-knowledge.vtlx",
      bytes: 15890,
      sha256: "cf628d409172351ad6f408b9c0d1e2536e7f8091a2b3c4d5e6f70658e102b4c5",
      permissions: ["serve"],
      tools: ["kb_index", "kb_read", "kb_search"],
      category: "自动化",
      tags: ["知识库", "Markdown", "检索"],
      updatedAt: "2026-11-24T13:50:00Z",
    },
    {
      id: "dev.vantaloom.bot-codex-resets",
      name: "Codex 重置雷达",
      version: "1.1.0",
      description:
        "实时监测 Codex 额度重置状态与预告，后台每 10 分钟安静检查公开状态接口，有新动静时自动推送播报事件与卡片正文。",
      summary: "追踪 Codex 额度重置状态、预告与历史记录，有动静即时触发事件。",
      author: "vantaloom",
      runtime: "js",
      minHostVersion: "0.23.0",
      file: "dev.vantaloom.bot-codex-resets.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugins/dev.vantaloom.bot-codex-resets.vtlx",
      bytes: 14120,
      sha256: "d0739e51a283462be70519c0d1e2f3647f8091a2b3c4d5e6f70769f213c5d6e7",
      permissions: ["network"],
      tools: ["codex_resets_brief", "codex_resets_card"],
      category: "自动化",
      tags: ["Codex", "监控", "机器人"],
      updatedAt: "2026-11-27T08:40:00Z",
    },
  ],
}

export const EXAMPLE_PLUGINS_FALLBACK: PluginIndex = {
  count: 5,
  plugins: [
    {
      id: "dev.vantaloom.hello-weather",
      name: "天气查询",
      version: "3.0.0",
      description: "官方最小 JS 工具 + 对话视图示例：请求 wttr.in 并在对话流中推送自定义视图卡片。",
      author: "Vantaloom",
      runtime: "js",
      file: "dev.vantaloom.hello-weather.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugin-examples/dev.vantaloom.hello-weather.vtlx",
      bytes: 5654,
      sha256: "4e80ca47b2109e2f8a3c4b7d91e204f18c7d1a5e6b3f209c8a4d1e2b3f3516d5",
      permissions: ["emitEvents", "network"],
      tools: ["weather_lookup"],
      views: ["天气"],
      category: "开发示例",
    },
    {
      id: "dev.vantaloom.local-imagegen",
      name: "本地生图（画布节点示例）",
      version: "1.0.0",
      description: "注册自定义画布节点连接本机 ComfyUI / SD 接口，展示 canvasNodes 与本机回环网络白名单写法。",
      author: "Vantaloom",
      runtime: "js",
      minHostVersion: "0.16.2",
      file: "dev.vantaloom.local-imagegen.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugin-examples/dev.vantaloom.local-imagegen.vtlx",
      bytes: 19010,
      sha256: "387bdcdba92f1e4c6b8d012a4f5e9c7b3a1d2e8f4c6a9b0e1d3f5a7c8ea52129",
      permissions: ["canvas", "network"],
      canvasNodes: ["本地生图", "探一下服务"],
      category: "开发示例",
    },
    {
      id: "dev.vantaloom.server-console",
      name: "服务器控制台",
      version: "1.0.0",
      description: "演示 managedProcesses 托管后台进程权限与静态工程面板（console）集成。",
      author: "Vantaloom",
      runtime: "js",
      minHostVersion: "0.23.10",
      file: "dev.vantaloom.server-console.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugin-examples/dev.vantaloom.server-console.vtlx",
      bytes: 7027,
      sha256: "41487e80f3c2a1b4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d3e4f868146b",
      permissions: ["managedProcesses"],
      views: ["console"],
      category: "开发示例",
    },
    {
      id: "dev.vantaloom.todo-demo",
      name: "待办清单",
      version: "2.0.0",
      description: "演示插件 KV 持久化存储、工具注册（todo_add / todo_list）与对话内实时视图。",
      author: "Vantaloom",
      runtime: "js",
      file: "dev.vantaloom.todo-demo.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugin-examples/dev.vantaloom.todo-demo.vtlx",
      bytes: 4356,
      sha256: "58c19f7ba1b2c3d4e5f60718293a4b5c6d7e8f90123456789abcdef012c85576",
      permissions: ["emitEvents"],
      tools: ["todo_add", "todo_list"],
      views: ["待办清单"],
      category: "开发示例",
    },
    {
      id: "dev.vantaloom.vtl-gallery",
      name: "VTL 标签画廊",
      version: "1.0.0",
      description: "展示 Vantaloom 内置全部 VTL 视图组件标签的交互式画廊参考插件。",
      author: "Vantaloom",
      runtime: "js",
      file: "dev.vantaloom.vtl-gallery.vtlx",
      installUrl: "https://hub.vantaloom.dev/api/plugin-examples/dev.vantaloom.vtl-gallery.vtlx",
      bytes: 7997,
      sha256: "f745ea23c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c57fac81",
      permissions: ["emitEvents"],
      tools: ["show_gallery"],
      views: ["VTL 标签画廊"],
      category: "开发示例",
    },
  ],
}

// ── Interactive Standalone Demo Store (mirrors real Hub schemas 1:1) ────────

const now = Date.now()

const demoStore = {
  user: {
    id: "usr_allay_01",
    name: "Allay",
    email: "allay@qq.com",
    isAdmin: true,
    createdAt: "2026-08-14T09:30:00Z",
    twoFactorEnabled: false,
  } as User,
  twoFactor: {
    enabled: false,
    recoveryRemaining: 0,
    minRuntimeVersion: "0.23.12",
  } as TwoFactorStatus,
  prefsUpdatedAt: new Date(now - 3600_000).toISOString(),
  prefsData: {
    connection: {
      direct: true,
      p2p: true,
      relay: true,
      priorityOrder: ["direct", "p2p", "relay"],
      syncModels: true,
    },
  } as Record<string, unknown>,
  machines: [
    {
      id: "mch_win_01",
      userId: "usr_allay_01",
      name: "Studio-Win11-RTX",
      hardwareId: "hw-win-9021",
      platform: "windows",
      arch: "amd64",
      publicIp: "112.96.48.201",
      localIp: "198.18.1.24",
      status: "online",
      role: "controller",
      isolated: false,
      cloudSpaceOptIn: true,
      lastHeartbeat: new Date(now - 12_000).toISOString(),
      createdAt: "2026-08-15T10:12:00Z",
      netStatus: {
        direct: { available: true, active: 1 },
        p2p: { available: true, active: 1 },
        relay: { available: true, active: 0 },
        links: [
          { peer: "MacBook-Pro-M4", path: "direct", via: "198.18.1.108:47890" },
          { peer: "Ubuntu-GPU-Rig", path: "punch", via: "udp-holepunch" },
        ],
      },
    },
    {
      id: "mch_mac_02",
      userId: "usr_allay_01",
      name: "MacBook-Pro-M4",
      hardwareId: "hw-mac-4410",
      platform: "darwin",
      arch: "arm64",
      publicIp: "112.96.48.201",
      localIp: "198.18.1.108",
      status: "online",
      isolated: false,
      cloudSpaceOptIn: true,
      lastHeartbeat: new Date(now - 18_000).toISOString(),
      createdAt: "2026-09-02T14:40:00Z",
      netStatus: {
        direct: { available: true, active: 1 },
        p2p: { available: true, active: 0 },
        relay: { available: true, active: 1 },
        links: [
          { peer: "Studio-Win11-RTX", path: "direct", via: "198.18.1.24:47890" },
          { peer: "Pixel-9-Pro", path: "relay", via: "hub-sh-01" },
        ],
      },
    },
    {
      id: "mch_lnx_03",
      userId: "usr_allay_01",
      name: "Ubuntu-GPU-Rig",
      hardwareId: "hw-lnx-7731",
      platform: "linux",
      arch: "amd64",
      publicIp: "47.108.192.64",
      localIp: "198.18.4.12",
      status: "online",
      isolated: true,
      cloudSpaceOptIn: false,
      lastHeartbeat: new Date(now - 29_000).toISOString(),
      createdAt: "2026-10-10T06:22:00Z",
      netStatus: {
        direct: { available: false, reason: "对称 NAT，未开放直连端口", active: 0 },
        p2p: { available: true, active: 1 },
        relay: { available: true, active: 0 },
        links: [{ peer: "Studio-Win11-RTX", path: "punch", via: "stun-udp" }],
      },
    },
    {
      id: "mch_and_04",
      userId: "usr_allay_01",
      name: "Pixel-9-Pro",
      hardwareId: "hw-and-3302",
      platform: "android",
      arch: "arm64",
      publicIp: "223.104.212.19",
      localIp: "198.18.8.4",
      status: "offline",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: new Date(now - 74 * 60_000).toISOString(),
      createdAt: "2026-11-04T19:00:00Z",
      netStatus: null,
    },
  ] as Machine[],
  cloudSpaceStatus: {
    enabled: true,
    spaceReady: true,
    maxSessions: 3,
    expiresAt: new Date(now + 24 * 86400_000).toISOString(),
    activeSessions: 1,
  } as CloudSpaceStatus,
  catalog: {
    jev: { available: true, priceInputMicro: 1_500_000 },
    balanceMicro: 6_840_000,
    serverTime: new Date(now).toISOString(),
    subscription: {
      active: true,
      plan: {
        id: "plan_pro_30d",
        name: "Pro 官方渠道月卡",
        description: "面向个人主力开发者的官方直连模型额度，含 5 小时滚动窗口与 7 天周窗口。",
        limit5hMicro: 15_000_000,
        limit7dMicro: 120_000_000,
        durationDays: 30,
        active: true,
      },
      expiresAt: new Date(now + 19 * 86400_000).toISOString(),
      window5h: {
        limitMicro: 15_000_000,
        usedMicro: 4_350_000,
        remainingMicro: 10_650_000,
        resetsAt: new Date(now + 142 * 60_000).toISOString(),
      },
      window7d: {
        limitMicro: 120_000_000,
        usedMicro: 38_420_000,
        remainingMicro: 81_580_000,
        resetsAt: new Date(now + 4 * 86400_000).toISOString(),
      },
    },
    plans: [
      {
        id: "plan_starter_30d",
        name: "Lite 官方体验卡",
        description: "轻度日常问答与文档辅助，适合个人入门体验 VMH 官方模型渠道。",
        limit5hMicro: 5_000_000,
        limit7dMicro: 40_000_000,
        durationDays: 30,
        active: true,
      },
      {
        id: "plan_pro_30d",
        name: "Pro 官方渠道月卡",
        description: "面向个人主力开发者的官方直连模型额度，含 5 小时滚动窗口与 7 天周窗口。",
        limit5hMicro: 15_000_000,
        limit7dMicro: 120_000_000,
        durationDays: 30,
        active: true,
      },
      {
        id: "plan_max_30d",
        name: "Max 多智能体月卡",
        description: "高频多智能体并行编排与长上下文重构专享大额度套餐。",
        limit5hMicro: 40_000_000,
        limit7dMicro: 320_000_000,
        durationDays: 30,
        active: true,
      },
    ],
    models: [
      {
        id: "claude-sonnet-4-6",
        displayName: "Claude Sonnet 4.6",
        protocol: "anthropic",
        contextK: 200,
        priceInputMicro: 3_000_000,
        priceCacheReadMicro: 300_000,
        priceCacheWriteMicro: 3_750_000,
        priceOutputMicro: 15_000_000,
      },
      {
        id: "claude-opus-4-6",
        displayName: "Claude Opus 4.6",
        protocol: "anthropic",
        contextK: 200,
        priceInputMicro: 15_000_000,
        priceCacheReadMicro: 1_500_000,
        priceCacheWriteMicro: 18_750_000,
        priceOutputMicro: 75_000_000,
      },
      {
        id: "gpt-5.4",
        displayName: "GPT-5.4",
        protocol: "openai-responses",
        contextK: 272,
        priceInputMicro: 2_500_000,
        priceCacheReadMicro: 250_000,
        priceCacheWriteMicro: 0,
        priceOutputMicro: 10_000_000,
      },
      {
        id: "gemini-2.5-pro",
        displayName: "Gemini 2.5 Pro",
        protocol: "openai-chat",
        contextK: 1000,
        priceInputMicro: 1_250_000,
        priceCacheReadMicro: 312_500,
        priceCacheWriteMicro: 0,
        priceOutputMicro: 10_000_000,
      },
    ],
  } as OfficialCatalog,
  usageByRange: {
    "24h": [
      { time: "00:00", costMicro: 420_000, requests: 14, totalTokens: 162_000 },
      { time: "04:00", costMicro: 180_000, requests: 6, totalTokens: 71_000 },
      { time: "08:00", costMicro: 910_000, requests: 31, totalTokens: 348_000 },
      { time: "12:00", costMicro: 1_240_000, requests: 44, totalTokens: 512_000 },
      { time: "16:00", costMicro: 1_580_000, requests: 52, totalTokens: 639_000 },
      { time: "20:00", costMicro: 860_000, requests: 29, totalTokens: 314_000 },
    ],
    "7d": [
      { time: "11-23", costMicro: 4_800_000, requests: 142, totalTokens: 1_840_000 },
      { time: "11-24", costMicro: 6_250_000, requests: 189, totalTokens: 2_410_000 },
      { time: "11-25", costMicro: 5_110_000, requests: 161, totalTokens: 1_960_000 },
      { time: "11-26", costMicro: 7_420_000, requests: 224, totalTokens: 2_890_000 },
      { time: "11-27", costMicro: 4_390_000, requests: 138, totalTokens: 1_710_000 },
      { time: "11-28", costMicro: 6_100_000, requests: 194, totalTokens: 2_380_000 },
      { time: "11-29", costMicro: 4_350_000, requests: 148, totalTokens: 1_690_000 },
    ],
    "30d": [
      { time: "W1", costMicro: 24_200_000, requests: 760, totalTokens: 9_120_000 },
      { time: "W2", costMicro: 31_400_000, requests: 982, totalTokens: 12_040_000 },
      { time: "W3", costMicro: 28_900_000, requests: 894, totalTokens: 10_880_000 },
      { time: "W4", costMicro: 38_420_000, requests: 1_196, totalTokens: 14_880_000 },
    ],
  } as Record<"24h" | "7d" | "30d", UsagePoint[]>,
  shares: [
    {
      id: "shr_8f2a9c",
      userId: "usr_allay_01",
      title: "LoomNet 局域网发现与回退链路排障记录",
      convCount: 1,
      rounds: 18,
      size: 64_820,
      createdAt: new Date(now - 5 * 3600_000).toISOString(),
      views: 42,
      url: "https://hub.vantaloom.dev/share/shr_8f2a9c",
    },
    {
      id: "shr_3d1b7e",
      userId: "usr_allay_01",
      title: "desktop-use MCP 权限分级与 Windows 无障碍树实测",
      convCount: 2,
      rounds: 31,
      size: 142_300,
      createdAt: new Date(now - 3 * 86400_000).toISOString(),
      views: 119,
      url: "https://hub.vantaloom.dev/share/shr_3d1b7e",
    },
  ] as ShareItem[],
  issues: [
    {
      id: "iss_104",
      userId: "usr_allay_01",
      title: "云空间在移动端竖屏切换终端标签时建议保留底部安全区",
      type: "feature",
      content: "在 Android 手机浏览器打开云空间后，底部快捷输入栏紧贴手势条，增加 safe-area-inset-bottom 会顺手很多。",
      status: "preparing",
      createdAt: new Date(now - 2 * 86400_000).toISOString(),
    },
    {
      id: "iss_098",
      userId: "usr_allay_01",
      title: "对称 NAT 环境下 P2P 打洞失败后中继切换速度很快",
      type: "other",
      content: "升级 0.23.12 后，从公司内网切回家里台式机能在 1 秒内自动走中继接管，体验顺滑。",
      status: "done",
      createdAt: new Date(now - 6 * 86400_000).toISOString(),
    },
  ] as IssueItem[],
}

// ── Public Catalog APIs ─────────────────────────────────────────────────────

export async function fetchPluginIndex(): Promise<{ data: PluginIndex; live: boolean }> {
  const res = await tryHubFetch<PluginIndex>("/api/plugins", { method: "GET" }, false)
  if (res.ok && res.data && Array.isArray(res.data.plugins)) {
    return { data: res.data, live: true }
  }
  return { data: OFFICIAL_PLUGINS_FALLBACK, live: false }
}

export async function fetchPluginExamples(): Promise<{ data: PluginIndex; live: boolean }> {
  const res = await tryHubFetch<PluginIndex>("/api/plugin-examples", { method: "GET" }, false)
  if (res.ok && res.data && Array.isArray(res.data.plugins)) {
    return { data: res.data, live: true }
  }
  return { data: EXAMPLE_PLUGINS_FALLBACK, live: false }
}

// ── Auth APIs (1:1 with Hub server/internal/api/auth_*.go & twofactor.go) ───

export async function sendRegisterCode(email: string): Promise<{
  status: "sent" | "not_required"
  resendAfter?: number
  expiresIn?: number
  demo?: boolean
}> {
  const clean = email.trim().toLowerCase()
  if (!clean || !clean.includes("@")) {
    throw new HubApiError("请输入有效的邮箱地址", 400, "invalid_email")
  }
  if (clean.split("@")[0]?.includes("+")) {
    throw new HubApiError("邮箱地址里不能带「+」别名，请使用邮箱的原始地址", 400, "email_alias_not_allowed")
  }

  const res = await tryHubFetch<{
    status: "sent" | "not_required"
    resendAfter?: number
    expiresIn?: number
  }>(
    "/api/auth/register/code",
    { method: "POST", body: JSON.stringify({ email: clean }) },
    false,
  )
  if (res.ok) return res.data
  if (!res.offline) throw res.error
  return { status: "sent", resendAfter: 60, expiresIn: 600, demo: true }
}

export async function loginHub(payload: {
  email: string
  password: string
  totpCode?: string
}): Promise<{ token: string; user: User; demo: boolean }> {
  const res = await tryHubFetch<{ token: string; user: User }>(
    "/api/auth/login",
    {
      method: "POST",
      body: JSON.stringify({
        email: payload.email.trim(),
        password: payload.password,
        twoFactor: true,
        ...(payload.totpCode ? { totpCode: payload.totpCode.trim() } : {}),
      }),
    },
    false,
  )
  if (res.ok) {
    saveAuth(res.data.token, res.data.user, false)
    return { ...res.data, demo: false }
  }
  if (!res.offline) throw res.error

  // Standalone demo behavior: supports simulating 2FA prompt when email contains "2fa"
  const email = payload.email.trim().toLowerCase()
  if (email.includes("2fa") && !payload.totpCode?.trim()) {
    throw new HubApiError(
      "请输入验证器里的 6 位验证码（或一个恢复码）",
      401,
      "two_factor_required",
    )
  }
  const user: User = {
    ...demoStore.user,
    email: email || demoStore.user.email,
    name: email ? email.split("@")[0]!.slice(0, 24) : demoStore.user.name,
    twoFactorEnabled: email.includes("2fa") ? true : demoStore.twoFactor.enabled,
  }
  demoStore.user = user
  saveAuth("demo-session-token", user, true)
  return { token: "demo-session-token", user, demo: true }
}

export async function registerHub(payload: {
  name: string
  email: string
  password: string
  code: string
}): Promise<{ token: string; user: User; demo: boolean }> {
  const res = await tryHubFetch<{ token: string; user: User }>(
    "/api/auth/register",
    {
      method: "POST",
      body: JSON.stringify({
        name: payload.name.trim(),
        email: payload.email.trim(),
        password: payload.password,
        code: payload.code.trim(),
      }),
    },
    false,
  )
  if (res.ok) {
    saveAuth(res.data.token, res.data.user, false)
    return { ...res.data, demo: false }
  }
  if (!res.offline) throw res.error

  const user: User = {
    id: `usr_${Date.now()}`,
    name: payload.name.trim() || "Allay",
    email: payload.email.trim().toLowerCase(),
    isAdmin: false,
    createdAt: new Date().toISOString(),
    twoFactorEnabled: false,
  }
  demoStore.user = user
  saveAuth("demo-session-token", user, true)
  return { token: "demo-session-token", user, demo: true }
}

export function enterDemoSession(): User {
  saveAuth("demo-session-token", demoStore.user, true)
  return demoStore.user
}

export async function fetchMe(): Promise<{ user: User; demo: boolean } | null> {
  const token = getToken()
  if (!token) return null
  if (isDemoSession()) {
    const u = { ...(getCachedUser() ?? demoStore.user), isAdmin: true }
    saveAuth("demo-session-token", u, true)
    return { user: u, demo: true }
  }
  const res = await tryHubFetch<User>("/api/auth/me", { method: "GET" }, true)
  if (res.ok) {
    saveAuth(token, res.data, false)
    return { user: res.data, demo: false }
  }
  if (!res.offline && (res.error.status === 401 || res.error.status === 403 || res.error.status === 404)) {
    clearAuth()
    return null
  }
  const cached = getCachedUser()
  return cached ? { user: cached, demo: true } : null
}

// ── User Console APIs ───────────────────────────────────────────────────────

export async function fetchMachines(): Promise<{ machines: Machine[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<Machine[]>("/api/machines", { method: "GET" }, true)
    if (res.ok) return { machines: Array.isArray(res.data) ? res.data : [], live: true }
    if (!res.offline) throw res.error
  }
  return { machines: [...demoStore.machines], live: false }
}

export async function renameMachine(id: string, name: string): Promise<void> {
  const clean = name.trim().slice(0, 64)
  if (!clean) throw new HubApiError("设备名不能为空", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      `/api/machines/${encodeURIComponent(id)}`,
      { method: "PUT", body: JSON.stringify({ name: clean }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.machines = demoStore.machines.map((m) => (m.id === id ? { ...m, name: clean } : m))
}

export async function deleteMachine(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      `/api/machines/${encodeURIComponent(id)}`,
      { method: "DELETE" },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.machines = demoStore.machines.filter((m) => m.id !== id)
}

export async function fetchCloudSpace(): Promise<{
  status: CloudSpaceStatus
  machines: CloudSpaceMachine[]
  live: boolean
}> {
  if (!isDemoSession()) {
    const [st, mc] = await Promise.all([
      tryHubFetch<CloudSpaceStatus>("/api/cloud-space/status", { method: "GET" }, true),
      tryHubFetch<{ machines: CloudSpaceMachine[] }>("/api/cloud-space/machines", { method: "GET" }, true),
    ])
    if (st.ok && mc.ok) {
      return { status: st.data, machines: mc.data.machines ?? [], live: true }
    }
    if (!st.ok && !st.offline) throw st.error
    if (!mc.ok && !mc.offline) throw mc.error
  }
  const machines: CloudSpaceMachine[] = demoStore.machines.map((m) => ({
    id: m.id,
    name: m.name,
    platform: m.platform,
    arch: m.arch,
    online: m.status === "online",
    optIn: Boolean(m.cloudSpaceOptIn),
    tunnelReady: m.status === "online" && Boolean(m.cloudSpaceOptIn),
  }))
  return { status: { ...demoStore.cloudSpaceStatus }, machines, live: false }
}

export async function launchCloudSpace(machineId: string): Promise<{ url: string; expiresAt: string; demo: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ url: string; expiresAt: string }>(
      "/api/cloud-space/launch",
      { method: "POST", body: JSON.stringify({ machineId }) },
      true,
    )
    if (res.ok) return { ...res.data, demo: false }
    if (!res.offline) throw res.error
  }
  demoStore.cloudSpaceStatus.activeSessions = Math.min(
    demoStore.cloudSpaceStatus.maxSessions,
    demoStore.cloudSpaceStatus.activeSessions + 1,
  )
  return {
    url: `https://space.vantaloom.dev/session/${machineId}`,
    expiresAt: new Date(Date.now() + 2 * 3600_000).toISOString(),
    demo: true,
  }
}

export async function fetchOfficialCatalog(): Promise<{ catalog: OfficialCatalog; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialCatalog>("/api/official/catalog", { method: "GET" }, true)
    if (res.ok) return { catalog: res.data, live: true }
    if (!res.offline) throw res.error
  }
  return { catalog: structuredClone(demoStore.catalog), live: false }
}

export async function fetchBillingUsage(range: "24h" | "7d" | "30d"): Promise<{ points: UsagePoint[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ points: UsagePoint[] }>(
      `/api/billing/usage?range=${range}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return { points: res.data.points ?? [], live: true }
    if (!res.offline) throw res.error
  }
  return { points: [...demoStore.usageByRange[range]], live: false }
}

export function formatSpeed(bytesPerSec: number): { value: string; unit: string } {
  if (bytesPerSec >= 1024 * 1024) {
    return { value: (bytesPerSec / (1024 * 1024)).toFixed(2), unit: "MB/s" }
  }
  if (bytesPerSec >= 1024) {
    return { value: (bytesPerSec / 1024).toFixed(1), unit: "KB/s" }
  }
  return { value: `${Math.round(bytesPerSec)}`, unit: "B/s" }
}

export function formatDataVolume(bytes: number): { value: string; unit: string } {
  const gb = bytes / (1024 * 1024 * 1024)
  if (gb >= 1) return { value: gb >= 10 ? gb.toFixed(1) : gb.toFixed(2), unit: "GB" }
  const mb = bytes / (1024 * 1024)
  if (mb >= 1) return { value: mb >= 100 ? Math.round(mb).toString() : mb.toFixed(1), unit: "MB" }
  return { value: Math.max(0, Math.round(bytes / 1024)).toString(), unit: "KB" }
}

export async function fetchRelayTraffic(): Promise<{ data: RelayTrafficStats; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<RelayTrafficStats>("/api/relay/traffic", { method: "GET" }, true)
    if (res.ok) return { data: res.data, live: true }
    if (!res.offline && res.error.status !== 404) throw res.error
  }
  return {
    live: false,
    data: {
      currentBytesPerSec: 428_600,
      peakBytesPerSec: 2_516_582,
      activeRelayMachines: machineViaRelayCount(demoStore.machines),
      monthlyUsedBytes: Math.round(6.42 * 1024 * 1024 * 1024),
      monthlyQuotaBytes: 50 * 1024 * 1024 * 1024,
      resetsInDays: 18,
      realtimeSeries: [18, 22, 16, 48, 84, 88, 92, 79, 71, 66, 61, 53],
      monthlySeries: [12, 19, 24, 31, 38, 44, 52, 58, 63, 70, 76, 82],
    },
  }
}

export async function reactivateHubConnections(): Promise<ReactivateConnectionsResult> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<ReactivateConnectionsResult>(
      "/api/machines/reactivate",
      { method: "POST" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline && res.error.status !== 404) throw res.error
  }
  const onlineCount = demoStore.machines.filter((m) => m.status === "online").length
  return {
    triggeredCount: onlineCount,
    cooldownSeconds: 60,
    triggeredAt: new Date().toISOString(),
  }
}

// Deterministic 7-day request log dataset (185 entries -> 4 pages of 50)
// Used only when Hub backend has not yet implemented GET /api/billing/logs or in preview mode.
const DEMO_USAGE_MODELS = [
  { id: "claude-sonnet-4-6", inPrice: 3.0, outPrice: 15.0, cacheReadPrice: 0.3, baseTps: 156, baseTtft: 1350 },
  { id: "gpt-5.4", inPrice: 2.5, outPrice: 10.0, cacheReadPrice: 0.25, baseTps: 142, baseTtft: 1180 },
  { id: "gemini-2.5-pro", inPrice: 1.25, outPrice: 10.0, cacheReadPrice: 0.31, baseTps: 178, baseTtft: 980 },
  { id: "claude-opus-4-6", inPrice: 15.0, outPrice: 75.0, cacheReadPrice: 1.5, baseTps: 94, baseTtft: 2150 },
] as const

const DEMO_FAILURE_CATALOG: UsageLogFailureDetail[] = [
  {
    httpStatus: 429,
    errorCode: "upstream_rate_limited",
    message: "上游模型通道瞬时限流，已建议退避重试（未扣除本轮输出费用）。",
    requestId: "req_err_429_8a2f",
    retryable: true,
  },
  {
    httpStatus: 502,
    errorCode: "upstream_stream_cut",
    message: "上游流式响应在首字返回前意外断开连接（EOF）。",
    requestId: "req_err_502_1c9e",
    retryable: true,
  },
  {
    httpStatus: 400,
    errorCode: "context_length_exceeded",
    message: "请求上下文超过该模型上限（200K tokens），请先压缩会话或切换更大窗口模型。",
    requestId: "req_err_400_6d3b",
    retryable: false,
  },
  {
    httpStatus: 504,
    errorCode: "gateway_timeout",
    message: "上游响应超过 90 秒网关等待阈值，本次请求已中止。",
    requestId: "req_err_504_4f7a",
    retryable: true,
  },
]

let cachedDemoLogs: UsageRequestLog[] | null = null

function getDemoUsageLogs(): UsageRequestLog[] {
  if (cachedDemoLogs) return cachedDemoLogs
  const list: UsageRequestLog[] = []
  const totalCount = 185
  const baseTs = Date.now()

  // Simple deterministic LCG so pagination & sorting stay stable across renders
  let seed = 20261129
  const rand = () => {
    seed = (seed * 1664525 + 1013904223) >>> 0
    return seed / 4294967296
  }

  for (let i = 0; i < totalCount; i++) {
    // Spread across the last 7 days, weighted denser in the last 24h
    const ageHours = i < 64 ? (i / 64) * 23.5 : 24 + ((i - 64) / (totalCount - 64)) * (6 * 24 - 1)
    const ts = new Date(baseTs - ageHours * 3600_000 - Math.floor(rand() * 180_000))
    const rModel = rand()
    const modelSpec =
      rModel < 0.44
        ? DEMO_USAGE_MODELS[0]!
        : rModel < 0.74
          ? DEMO_USAGE_MODELS[1]!
          : rModel < 0.91
            ? DEMO_USAGE_MODELS[2]!
            : DEMO_USAGE_MODELS[3]!

    const isError = i % 19 === 4 || i % 37 === 11
    const inputTokens = Math.round(1400 + rand() * 9800)
    const cacheReadTokens = isError ? 0 : Math.round((80 + rand() * 310) * 1000)
    const cacheWriteTokens = !isError && rand() > 0.78 ? Math.round((12 + rand() * 48) * 1000) : 0
    const outputTokens = isError ? 0 : Math.round(320 + rand() * 3400)
    const totalIn = inputTokens + cacheReadTokens + cacheWriteTokens
    const cacheHitRate = totalIn > 0 ? Math.round((cacheReadTokens / totalIn) * 10000) / 100 : 0
    const ttftMs = Math.round(modelSpec.baseTtft * (0.65 + rand() * 0.95))
    const tps = isError ? 0 : Math.round(modelSpec.baseTps * (0.78 + rand() * 0.46))
    const durationMs = isError ? ttftMs + Math.round(rand() * 3200) : ttftMs + Math.round((outputTokens / Math.max(tps, 1)) * 1000)
    const costUsd = isError
      ? 0
      : (inputTokens * modelSpec.inPrice +
          outputTokens * modelSpec.outPrice +
          cacheReadTokens * modelSpec.cacheReadPrice +
          cacheWriteTokens * modelSpec.inPrice * 1.25) /
        1_000_000

    const failTpl = DEMO_FAILURE_CATALOG[i % DEMO_FAILURE_CATALOG.length]!

    list.push({
      id: `log_${String(totalCount - i).padStart(4, "0")}`,
      timestamp: ts.toISOString(),
      model: modelSpec.id,
      inputTokens,
      outputTokens,
      cacheWriteTokens,
      cacheReadTokens,
      cacheHitRate,
      costMicro: Math.round(costUsd * 1_000_000),
      ttftMs,
      durationMs,
      tokensPerSec: tps,
      status: isError ? "error" : "ok",
      ...(isError
        ? {
            errorDetail: {
              ...failTpl,
              requestId: `${failTpl.requestId}_${String(i).padStart(3, "0")}`,
            },
          }
        : {}),
    })
  }

  cachedDemoLogs = list
  return list
}

export async function fetchUsageLogs(params: {
  range: "today" | "24h" | "7d"
  page: number
  pageSize?: number
  model?: string
  status?: "all" | "ok" | "error"
  q?: string
  adminUserId?: string
}): Promise<{ data: UsageLogPage; live: boolean }> {
  const pageSize = Math.min(50, Math.max(1, params.pageSize ?? 50))
  const page = Math.max(1, params.page)

  if (!isDemoSession()) {
    const qs = new URLSearchParams({
      range: params.range,
      page: String(page),
      pageSize: String(pageSize),
      ...(params.model && params.model !== "ALL" ? { model: params.model } : {}),
      ...(params.status && params.status !== "all" ? { status: params.status } : {}),
      ...(params.q?.trim() ? { q: params.q.trim() } : {}),
    })
    const endpoint = params.adminUserId
      ? `/api/admin/users/${encodeURIComponent(params.adminUserId)}/usage-logs?${qs.toString()}`
      : `/api/billing/logs?${qs.toString()}`
    const res = await tryHubFetch<UsageLogPage>(endpoint, { method: "GET" }, true)
    if (res.ok) {
      if (res.data && Array.isArray(res.data.items)) {
        return { data: res.data, live: true }
      }
    } else if (!res.offline && res.error.status !== 404) {
      throw res.error
    }
  }

  const all = getDemoUsageLogs()
  const nowMs = Date.now()
  const startOfToday = new Date()
  startOfToday.setHours(0, 0, 0, 0)
  const cutoffMs =
    params.range === "today"
      ? startOfToday.getTime()
      : params.range === "24h"
        ? nowMs - 24 * 3600_000
        : nowMs - 7 * 86400_000

  const q = params.q?.trim().toLowerCase() ?? ""
  const filtered = all.filter((row) => {
    const t = new Date(row.timestamp).getTime()
    if (t < cutoffMs) return false
    if (params.model && params.model !== "ALL" && row.model !== params.model) return false
    if (params.status && params.status !== "all" && row.status !== params.status) return false
    if (q) {
      const hay = [
        row.model,
        row.id,
        row.errorDetail?.errorCode ?? "",
        row.errorDetail?.message ?? "",
      ]
        .join(" ")
        .toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })

  const total = filtered.length
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const safePage = Math.min(page, totalPages)
  const start = (safePage - 1) * pageSize
  const items = filtered.slice(start, start + pageSize)

  let inputTokens = 0
  let outputTokens = 0
  let cacheReadTokens = 0
  let cacheWriteTokens = 0
  let costMicro = 0
  let failedRequests = 0
  let tpsSum = 0
  let tpsCount = 0
  let ttftSum = 0
  let hitSum = 0
  let okCount = 0

  const bucketCount = params.range === "7d" ? 7 : 12
  const spanMs = params.range === "7d" ? 7 * 86400_000 : 24 * 3600_000
  const bucketWidthMs = spanMs / bucketCount
  const buckets: UsageChartBucket[] = Array.from({ length: bucketCount }, (_, idx) => {
    const bucketEnd = new Date(nowMs - (bucketCount - 1 - idx) * bucketWidthMs)
    const label =
      params.range === "7d"
        ? `${String(bucketEnd.getMonth() + 1).padStart(2, "0")}-${String(bucketEnd.getDate()).padStart(2, "0")}`
        : `${String(bucketEnd.getHours()).padStart(2, "0")}:00`
    return { label, totalTokens: 0, totalCostMicro: 0, totalRequests: 0, byModel: {} }
  })

  const modelAgg = new Map<
    string,
    { tokens: number; costMicro: number; requests: number; okCount: number; tpsSum: number; ttftSum: number; hitSum: number }
  >()
  const heatmap: number[][] = Array.from({ length: 7 }, () => Array.from({ length: 24 }, () => 0))

  for (const r of filtered) {
    const rowTokens = r.inputTokens + r.outputTokens + r.cacheReadTokens + r.cacheWriteTokens
    inputTokens += r.inputTokens
    outputTokens += r.outputTokens
    cacheReadTokens += r.cacheReadTokens
    cacheWriteTokens += r.cacheWriteTokens
    costMicro += r.costMicro
    ttftSum += r.ttftMs
    if (r.status === "error") {
      failedRequests += 1
    } else {
      okCount += 1
      hitSum += r.cacheHitRate
      if (r.tokensPerSec > 0) {
        tpsSum += r.tokensPerSec
        tpsCount += 1
      }
    }

    const mRec = modelAgg.get(r.model) ?? {
      tokens: 0,
      costMicro: 0,
      requests: 0,
      okCount: 0,
      tpsSum: 0,
      ttftSum: 0,
      hitSum: 0,
    }
    mRec.tokens += rowTokens
    mRec.costMicro += r.costMicro
    mRec.requests += 1
    mRec.ttftSum += r.ttftMs
    if (r.status === "ok") {
      mRec.okCount += 1
      mRec.tpsSum += r.tokensPerSec
      mRec.hitSum += r.cacheHitRate
    }
    modelAgg.set(r.model, mRec)

    const tsMs = new Date(r.timestamp).getTime()
    const ageMs = Math.max(0, nowMs - tsMs)
    const bIdx = Math.max(0, Math.min(bucketCount - 1, bucketCount - 1 - Math.floor(ageMs / bucketWidthMs)))
    const b = buckets[bIdx]!
    b.totalTokens += rowTokens
    b.totalCostMicro += r.costMicro
    b.totalRequests += 1
    const bm = b.byModel[r.model] ?? { tokens: 0, costMicro: 0, requests: 0 }
    bm.tokens += rowTokens
    bm.costMicro += r.costMicro
    bm.requests += 1
    b.byModel[r.model] = bm

    const dayIdx = Math.max(0, Math.min(6, 6 - Math.floor(ageMs / 86400_000)))
    const hour = new Date(r.timestamp).getHours()
    heatmap[dayIdx]![hour] = (heatmap[dayIdx]![hour] ?? 0) + 1
  }

  const modelBreakdown: UsageModelBreakdown[] = Array.from(modelAgg.entries())
    .map(([model, v]) => ({
      model,
      tokens: v.tokens,
      costMicro: v.costMicro,
      requests: v.requests,
      okCount: v.okCount,
      avgTps: v.okCount > 0 ? Math.round(v.tpsSum / v.okCount) : 0,
      avgTtftMs: v.requests > 0 ? Math.round(v.ttftSum / v.requests) : 0,
      avgCacheHitRate: v.okCount > 0 ? Math.round((v.hitSum / v.okCount) * 10) / 10 : 0,
    }))
    .sort((a, b) => b.tokens - a.tokens)

  return {
    live: false,
    data: {
      items,
      total,
      page: safePage,
      pageSize,
      totalPages,
      buckets,
      modelBreakdown,
      heatmap,
      summary: {
        totalTokens: inputTokens + outputTokens + cacheReadTokens + cacheWriteTokens,
        inputTokens,
        outputTokens,
        cacheReadTokens,
        cacheWriteTokens,
        totalRequests: total,
        failedRequests,
        costMicro,
        avgCacheHitRate: okCount > 0 ? Math.round((hitSum / okCount) * 100) / 100 : 0,
        avgTps: tpsCount > 0 ? Math.round(tpsSum / tpsCount) : 0,
        avgTtftMs: total > 0 ? Math.round(ttftSum / total) : 0,
      },
    },
  }
}

export async function redeemCode(code: string): Promise<RedeemResult> {
  const clean = code.trim()
  if (!clean) throw new HubApiError("请输入兑换码", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<RedeemResult>(
      "/api/billing/redeem",
      { method: "POST", body: JSON.stringify({ code: clean }) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  // Demo redemption: codes starting with PLAN activate Max plan, others top up $5.00
  if (clean.toUpperCase().startsWith("PLAN")) {
    const maxPlan = demoStore.catalog.plans[2]!
    demoStore.catalog.subscription = {
      active: true,
      plan: maxPlan,
      expiresAt: new Date(Date.now() + 30 * 86400_000).toISOString(),
      window5h: {
        limitMicro: maxPlan.limit5hMicro,
        usedMicro: 0,
        remainingMicro: maxPlan.limit5hMicro,
        resetsAt: new Date(Date.now() + 5 * 3600_000).toISOString(),
      },
      window7d: {
        limitMicro: maxPlan.limit7dMicro,
        usedMicro: 0,
        remainingMicro: maxPlan.limit7dMicro,
        resetsAt: new Date(Date.now() + 7 * 86400_000).toISOString(),
      },
    }
    return {
      kind: "plan",
      balanceMicro: demoStore.catalog.balanceMicro,
      subscription: demoStore.catalog.subscription,
    }
  }
  demoStore.catalog.balanceMicro += 5_000_000
  return {
    kind: "balance",
    valueMicro: 5_000_000,
    balanceMicro: demoStore.catalog.balanceMicro,
  }
}

export async function fetchShares(): Promise<{ shares: ShareItem[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ shares: ShareItem[] }>("/api/share", { method: "GET" }, true)
    if (res.ok) return { shares: res.data.shares ?? [], live: true }
    if (!res.offline) throw res.error
  }
  return { shares: [...demoStore.shares], live: false }
}

export async function deleteShare(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      `/api/share/${encodeURIComponent(id)}`,
      { method: "DELETE" },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.shares = demoStore.shares.filter((s) => s.id !== id)
}

export async function fetchIssues(): Promise<{ issues: IssueItem[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issues: IssueItem[] }>("/api/issues", { method: "GET" }, true)
    if (res.ok) return { issues: res.data.issues ?? [], live: true }
    if (!res.offline) throw res.error
  }
  return { issues: [...demoStore.issues], live: false }
}

export async function createIssue(payload: {
  title: string
  type: IssueType
  content: string
  files?: File[]
}): Promise<IssueItem> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issue: IssueItem }>(
      "/api/issues",
      {
        method: "POST",
        body: JSON.stringify({
          title: payload.title.trim(),
          type: payload.type,
          content: payload.content.trim(),
        }),
      },
      true,
    )
    if (res.ok) {
      const created = res.data.issue
      if (payload.files && payload.files.length > 0) {
        for (const file of payload.files.slice(0, 10)) {
          const fd = new FormData()
          fd.append("image", file)
          await tryHubFetch(`/api/issues/${encodeURIComponent(created.id)}/images`, { method: "POST", body: fd }, true)
        }
      }
      return created
    }
    if (!res.offline) throw res.error
  }
  const item: IssueItem = {
    id: `iss_${Math.floor(200 + Math.random() * 800)}`,
    userId: demoStore.user.id,
    title: payload.title.trim(),
    type: payload.type,
    content: payload.content.trim(),
    status: "pending",
    createdAt: new Date().toISOString(),
    images: payload.files?.map((f, idx) => ({
      id: `img_${idx}`,
      filename: f.name,
      mime: f.type || "image/png",
    })),
  }
  demoStore.issues = [item, ...demoStore.issues]
  return item
}

export async function fetchUserPreferences(): Promise<{ prefs: ConnectionPrefs; rawData: Record<string, unknown>; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<UserPreferencesResponse>("/api/user/preferences", { method: "GET" }, true)
    if (res.ok) {
      const raw = res.data?.data ?? {}
      return { prefs: extractConnectionPrefs(raw), rawData: raw, live: true }
    }
    if (!res.offline) throw res.error
  }
  return {
    prefs: extractConnectionPrefs(demoStore.prefsData),
    rawData: structuredClone(demoStore.prefsData),
    live: false,
  }
}

function mergeConnectionPrefs(base: ConnectionPrefs, patch: Partial<ConnectionPrefs>): ConnectionPrefs {
  let priorityOrder = patch.priorityOrder ? [...patch.priorityOrder] : [...base.priorityOrder]
  if (!patch.priorityOrder) {
    for (const k of ALL_CONNECTION_PATHS) {
      if (patch[k] === false) {
        priorityOrder = priorityOrder.filter((x) => x !== k)
      } else if (patch[k] === true && !priorityOrder.includes(k)) {
        priorityOrder.push(k)
      }
    }
  }
  return {
    direct: priorityOrder.includes("direct"),
    p2p: priorityOrder.includes("p2p"),
    relay: priorityOrder.includes("relay"),
    priorityOrder,
    syncModels: patch.syncModels ?? base.syncModels,
  }
}

export async function updateConnectionPrefs(
  patch: Partial<ConnectionPrefs>,
): Promise<{ prefs: ConnectionPrefs; applied: boolean }> {
  if (!isDemoSession()) {
    // Strict read-modify-write LWW pattern from ConnectionPrefsSection
    const latest = await tryHubFetch<UserPreferencesResponse>("/api/user/preferences", { method: "GET" }, true)
    if (latest.ok) {
      const baseData = { ...(latest.data?.data ?? {}) }
      const nextConn = mergeConnectionPrefs(extractConnectionPrefs(baseData), patch)
      baseData.connection = nextConn
      const putRes = await tryHubFetch<UserPreferencesResponse>(
        "/api/user/preferences",
        {
          method: "PUT",
          body: JSON.stringify({ data: baseData, updatedAt: new Date().toISOString() }),
        },
        true,
      )
      if (putRes.ok) {
        const applied = putRes.data.applied !== false
        return {
          prefs: extractConnectionPrefs(putRes.data.data ?? baseData),
          applied,
        }
      }
      if (!putRes.offline) throw putRes.error
    } else if (!latest.offline) {
      throw latest.error
    }
  }
  const next = mergeConnectionPrefs(extractConnectionPrefs(demoStore.prefsData), patch)
  demoStore.prefsData = { ...demoStore.prefsData, connection: next }
  demoStore.prefsUpdatedAt = new Date().toISOString()
  return { prefs: next, applied: true }
}

export async function changePassword(currentPassword: string, newPassword: string): Promise<void> {
  if (newPassword.length < 8) {
    throw new HubApiError("新密码至少需要 8 位字符", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      "/api/auth/password",
      { method: "POST", body: JSON.stringify({ currentPassword, newPassword }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
}

export async function fetchTwoFactorStatus(): Promise<{ status: TwoFactorStatus; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<TwoFactorStatus>("/api/auth/2fa", { method: "GET" }, true)
    if (res.ok) return { status: res.data, live: true }
    if (!res.offline) throw res.error
  }
  return { status: { ...demoStore.twoFactor }, live: false }
}

export async function renderTotpQrDataUrl(otpauthUri: string): Promise<string> {
  try {
    return await QRCode.toDataURL(otpauthUri, {
      width: 240,
      margin: 1,
      errorCorrectionLevel: "M",
      color: { dark: "#141416", light: "#ffffff" },
    })
  } catch {
    return ""
  }
}

export async function setupTwoFactor(password: string): Promise<TwoFactorSetupResponse> {
  if (!password) throw new HubApiError("请先输入当前登录密码", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<TwoFactorSetupResponse>(
      "/api/auth/2fa/setup",
      { method: "POST", body: JSON.stringify({ password }) },
      true,
    )
    if (res.ok) {
      const qrPng = res.data.qrPng || (await renderTotpQrDataUrl(res.data.otpauthUri))
      return { ...res.data, qrPng }
    }
    if (!res.offline) throw res.error
  }
  const secret = "JBSWY3DPEHPK3PXP7VTL4K2M"
  const otpauthUri = `otpauth://totp/Vantaloom:${encodeURIComponent(demoStore.user.email)}?secret=${secret}&issuer=Vantaloom`
  const qrPng = await renderTotpQrDataUrl(otpauthUri)
  return {
    secret,
    otpauthUri,
    qrPng,
  }
}

export async function enableTwoFactor(code: string): Promise<{ recoveryCodes: string[] }> {
  if (!/^\d{6}$/.test(code.trim())) {
    throw new HubApiError("请输入验证器里的 6 位数字验证码", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ enabled: boolean; recoveryCodes: string[] }>(
      "/api/auth/2fa/enable",
      { method: "POST", body: JSON.stringify({ code: code.trim() }) },
      true,
    )
    if (res.ok) return { recoveryCodes: res.data.recoveryCodes }
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor = {
    enabled: true,
    enabledAt: new Date().toISOString(),
    recoveryRemaining: 8,
    minRuntimeVersion: "0.23.12",
  }
  demoStore.user.twoFactorEnabled = true
  saveAuth("demo-session-token", demoStore.user, true)
  return {
    recoveryCodes: [
      "VTL8-4K9P",
      "M2QR-7X3N",
      "H9WT-6B5C",
      "D4ZF-2Y8J",
      "K7LP-5V1R",
      "C3NX-9M6W",
      "T5GB-8H4Q",
      "R1JD-3S7F",
    ],
  }
}

export async function disableTwoFactor(password: string, code: string): Promise<void> {
  if (!password || !code.trim()) {
    throw new HubApiError("请填写当前密码与 6 位验证码（或恢复码）", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ enabled: boolean }>(
      "/api/auth/2fa/disable",
      { method: "POST", body: JSON.stringify({ password, code: code.trim() }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor = {
    enabled: false,
    recoveryRemaining: 0,
    minRuntimeVersion: "0.23.12",
  }
  demoStore.user.twoFactorEnabled = false
  saveAuth("demo-session-token", demoStore.user, true)
}

export async function regenerateRecoveryCodes(code: string): Promise<string[]> {
  if (!/^\d{6}$/.test(code.trim())) {
    throw new HubApiError("请输入验证器里的 6 位动态验证码", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ recoveryCodes: string[] }>(
      "/api/auth/2fa/recovery-codes",
      { method: "POST", body: JSON.stringify({ code: code.trim() }) },
      true,
    )
    if (res.ok) return res.data.recoveryCodes
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor.recoveryRemaining = 8
  return [
    "N6PK-2W8T",
    "Q4XM-9R1B",
    "F8JL-3C5V",
    "Y2DH-7N4G",
    "W9SV-6K2M",
    "B3RT-1P8X",
    "L5CQ-4Z9J",
    "G7MF-8D3H",
  ]
}
