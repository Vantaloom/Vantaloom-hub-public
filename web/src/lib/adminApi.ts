// Calls real same-origin `/api/admin/*` and `/api/telemetry*` endpoints when deployed on Vantaloom Hub.
// Falls back cleanly to a type-identical interactive demo state when previewed standalone on Vite dev (`192.0.2.1:5178`).

import {
  HubApiError,
  isDemoSession,
  tryHubFetch,
  type Machine,
  type UsagePoint,
  type User,
} from "./hubApi"

// ── Domain 1: Overview, Users & Machines ────────────────────────────────────

export interface AdminStats {
  totalUsers: number
  totalMachines: number
  onlineMachines: number
  totalApiKeys: number
}

export interface AdminMachine extends Machine {
  ownerName: string
  relayConnected?: boolean
}

// ── Domain 2: Search Pricing & Channels ─────────────────────────────────────

export type SearchProviderId = "tavily" | "bocha" | "brave" | "serper"

export interface SearchChannelItem {
  id: string
  name: string
  provider: SearchProviderId | string
  providerLabel: string
  endpoint: string
  keyHint: string
  active: boolean
  builtin: boolean
  updatedAt?: string
}

export interface SearchProviderSpec {
  id: SearchProviderId | string
  label: string
  defaultEndpoint: string
}

export interface SearchChannelsPayload {
  activeId: string
  channels: SearchChannelItem[]
  providers: SearchProviderSpec[]
  createdId?: string
  test?: SearchChannelTestResult
}

export interface SearchChannelSample {
  title: string
  url: string
  content: string
}

export interface SearchChannelTestResult {
  ok: boolean
  latencyMs: number
  count: number
  query: string
  sample?: SearchChannelSample[]
  error?: string
}

// ── Domain 3: Redemption Codes & Usage Analytics ────────────────────────────

export interface RedemptionCode {
  code: string
  kind: "balance" | "plan"
  planId?: string
  valueMicro: number
  batch: string
  createdBy: string
  createdAt: string
  redeemedBy: string | null
  redeemedAt: string | null
}

export interface AdminUsageTotals {
  requests: number
  failures: number
  costMicro: number
  totalTokens: number
}

export interface AdminUsageByModel extends AdminUsageTotals {
  modelId: string
}

export interface AdminUsageByChannel extends AdminUsageTotals {
  channel: string
}

export interface AdminUsageByUser extends AdminUsageTotals {
  userId: string
  userName: string
}

export interface AdminUsageAnalytics {
  totals: AdminUsageTotals
  byModel: AdminUsageByModel[]
  byChannel: AdminUsageByChannel[]
  byUser: AdminUsageByUser[]
  daily?: UsagePoint[]
}

// ── Domain 4: Official Providers, Models & Cloud Preamble ───────────────────

export type OfficialProtocol = "openai-v1" | "openai-responses" | "anthropic"

export interface OfficialProvider {
  id: string
  name: string
  baseUrl: string
  protocol: OfficialProtocol
  apiKeySet: boolean
  enabled: boolean
  createdAt: string
  updatedAt: string
}

export interface UpstreamFetchedModel {
  id: string
  displayName?: string
  contextK?: number
}

export interface OfficialModelAdmin {
  id: string
  providerId: string
  upstreamModel: string
  displayName: string
  contextK: number
  priceInputMicro: number
  priceOutputMicro: number
  priceCacheReadMicro: number
  priceCacheWriteMicro: number
  enabled: boolean
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface OfficialModelInput {
  id?: string
  providerId: string
  upstreamModel: string
  displayName?: string
  contextK: number
  priceInput: number // USD / 1M tokens
  priceOutput: number
  priceCacheRead: number
  priceCacheWrite: number
  enabled: boolean
  sortOrder: number
}

export interface OfficialPreambleState {
  preamble: string
  default: string
  enabled: boolean
}

// ── Domain 5: Official Jev Channel ──────────────────────────────────────────

export interface OfficialJevUpstream {
  id: string
  baseUrl: string
  apiKeySet: boolean
  keyHint?: string
  enabled: boolean
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface OfficialJevConfig {
  priceInputMicro: number
  model: string
  upstreams: OfficialJevUpstream[]
}

export interface OfficialJevPayload {
  jev: OfficialJevConfig
  available: boolean
}

export interface OfficialJevTestResult {
  ok: boolean
  latencyMs?: number
  error?: string
}

// ── Domain 6: Subscription Plans ────────────────────────────────────────────

export interface AdminPlan {
  id: string
  name: string
  description: string
  quota5hMicro: number
  quota7dMicro: number
  cycleDays: number
  listed: boolean
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface AdminPlansPayload {
  plans: AdminPlan[]
  activeCounts: Record<string, number>
}

export interface AdminPlanInput {
  name: string
  description: string
  quota5h: number // USD
  quota7d: number // USD
  cycleDays: number
  listed: boolean
  sortOrder: number
}

// ── Domain 7: User Billing, Subscriptions & Audit ───────────────────────────

export interface AdminBillingUserSummary {
  userId: string
  balanceMicro: number
  planId?: string
  expiresAt?: string
}

export interface BillingAuditEntry {
  id: string
  at: string
  actorId: string
  action: string
  targetUser: string
  detail: string
}

export interface AdminQuotaWindow {
  limitMicro: number
  usedMicro: number
  remainingMicro: number
  resetsAt: string | null
}

export interface AdminUserSubscriptionDetail {
  subscription: {
    active: boolean
    plan: AdminPlan | null
    startedAt: string | null
    expiresAt: string | null
    window5h: AdminQuotaWindow | null
    window7d: AdminQuotaWindow | null
    expired: boolean
  }
  usage: {
    since: string
    currentWindow: boolean
    models: Array<{
      modelId: string
      requests: number
      failed: number
      costMicro: number
      inputTokens: number
      outputTokens: number
      cacheCreateTokens: number
      cacheReadTokens: number
    }>
    totalCostMicro: number
  }
  serverTime: string
}

// ── Domain 8: Admin Issues Board ────────────────────────────────────────────

export type AdminIssueStatus = "pending" | "preparing" | "done" | "noplan"
export type AdminIssueType = "bug" | "feature" | "billing" | "other"

export interface AdminIssueItem {
  id: string
  userId: string
  submitterName: string
  machineId?: string
  machineName?: string
  title: string
  type: AdminIssueType
  content: string
  status: AdminIssueStatus
  sortOrder: number
  createdAt: string
  updatedAt: string
  images: Array<{ id: string; filename: string; mime: string }>
  attachments: Array<{ id: string; filename: string; mime: string; size: number }>
}

// ── Domain 9: Cloud Space Grants & Audit ────────────────────────────────────

export interface CloudSpaceGrantRecord {
  userId: string
  enabled: boolean
  maxSessions: number
  expiresAt?: string
  grantedBy?: string
  grantedAt: string
  updatedAt: string
}

export interface CloudSpaceGrantItem extends CloudSpaceGrantRecord {
  userName: string
  userEmail: string
  activeSessions: number
}

export interface CloudSpaceAuditEntry {
  id: string
  at: string
  actorId: string
  action: "grant" | "revoke-grant" | "opt-in" | "opt-out" | "session-open" | "session-revoke" | string
  targetUser?: string
  targetMachine?: string
  detail?: string
}

// ── Domain 10: Diagnostics Telemetry ────────────────────────────────────────

export interface TelemetryReport {
  id: string
  deviceId: string
  appVersion: string
  os: string
  arch: string
  goVersion: string
  numCpu: number
  locale: string
  tz: string
  network: Record<string, unknown>
  providerName: string
  providerHost: string
  statusCode: number
  errorKind: string
  message: string
  fallbackPath: string
  occurredAt: string
  receivedAt: string
  clientIpCoarse?: string
}

// ── Helpers ─────────────────────────────────────────────────────────────────

export function usdToMicro(usd: number): number {
  return Math.round(usd * 1_000_000)
}

export function microToUsdNum(micro: number): number {
  return Number((micro / 1_000_000).toFixed(4))
}

function randomHex(len: number): string {
  const chars = "0123456789abcdef"
  let out = ""
  for (let i = 0; i < len; i++) {
    out += chars[Math.floor(Math.random() * chars.length)]
  }
  return out
}

function maskKey(key: string): string {
  const trimmed = key.trim()
  if (trimmed.length < 4) return trimmed ? "••••" : ""
  return `••••${trimmed.slice(-4)}`
}

// ── Interactive Demo Store (100% Real Schema Fidelity for Preview Mode) ─────

const now = Date.now()
const isoOffset = (ms: number) => new Date(now + ms).toISOString()

const DEFAULT_PREAMBLE =
  "You are running inside Vantaloom Official Channel. Follow user workspace instructions accurately, avoid leaking system credentials, and keep responses concise and verifiable."

const adminDemo = {
  users: [
    {
      id: "usr_demo_01",
      name: "demo",
      email: "demo@example.org",
      isAdmin: true,
      createdAt: "2026-08-14T09:30:00Z",
      twoFactorEnabled: true,
    },
    {
      id: "usr_lin_02",
      name: "林深",
      email: "demo@example.org",
      isAdmin: false,
      createdAt: "2026-09-02T11:15:00Z",
      twoFactorEnabled: true,
    },
    {
      id: "usr_chen_03",
      name: "陈屿",
      email: "demo@example.org",
      isAdmin: false,
      createdAt: "2026-10-08T06:40:00Z",
      twoFactorEnabled: false,
    },
    {
      id: "usr_mia_04",
      name: "Mia Zhou",
      email: "demo@example.org",
      isAdmin: false,
      createdAt: "2026-11-01T15:22:00Z",
      twoFactorEnabled: false,
    },
    {
      id: "usr_kai_05",
      name: "周凯",
      email: "demo@example.org",
      isAdmin: false,
      createdAt: "2026-11-18T08:05:00Z",
      twoFactorEnabled: true,
    },
  ] as User[],

  totalApiKeys: 19,

  machines: [
    {
      id: "mch_win_01",
      userId: "usr_demo_01",
      ownerName: "demo",
      name: "Studio-Win11-RTX",
      hardwareId: "",
      platform: "windows",
      arch: "amd64",
      publicIp: "192.0.2.201",
      localIp: "192.0.2.24",
      status: "online",
      role: "controller",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-12_000),
      createdAt: "2026-08-15T10:12:00Z",
    },
    {
      id: "mch_mac_02",
      userId: "usr_demo_01",
      ownerName: "demo",
      name: "MacBook-Pro-M4",
      hardwareId: "",
      platform: "darwin",
      arch: "arm64",
      publicIp: "192.0.2.201",
      localIp: "192.0.2.38",
      status: "online",
      role: "",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-24_000),
      createdAt: "2026-09-01T14:20:00Z",
    },
    {
      id: "mch_lin_03",
      userId: "usr_lin_02",
      ownerName: "林深",
      name: "Build-Ubuntu-HK01",
      hardwareId: "",
      platform: "linux",
      arch: "amd64",
      publicIp: "192.0.2.88",
      localIp: "192.0.2.12",
      status: "online",
      role: "",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-19_000),
      createdAt: "2026-09-05T07:00:00Z",
    },
    {
      id: "mch_chen_04",
      userId: "usr_chen_03",
      ownerName: "陈屿",
      name: "ThinkPad-X1-Arch",
      hardwareId: "",
      platform: "linux",
      arch: "amd64",
      publicIp: "192.0.2.104",
      localIp: "192.0.2.11",
      status: "online",
      role: "controller",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-38_000),
      createdAt: "2026-10-10T11:30:00Z",
    },
    {
      id: "mch_mia_05",
      userId: "usr_mia_04",
      ownerName: "Mia Zhou",
      name: "MacMini-Studio",
      hardwareId: "",
      platform: "darwin",
      arch: "arm64",
      publicIp: "192.0.2.14",
      localIp: "192.0.2.9",
      status: "offline",
      role: "",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-5 * 3600_000),
      createdAt: "2026-11-02T16:45:00Z",
    },
    {
      id: "mch_kai_06",
      userId: "usr_kai_05",
      ownerName: "周凯",
      name: "GPU-Node-4090",
      hardwareId: "",
      platform: "linux",
      arch: "amd64",
      publicIp: "192.0.2.31",
      localIp: "192.0.2.8",
      status: "online",
      role: "",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-8_000),
      createdAt: "2026-11-19T12:10:00Z",
    },
  ] as AdminMachine[],

  plans: [
    {
      id: "plan_lite_30d",
      name: "Lite 官方体验卡",
      description: "轻度日常问答与文档辅助，适合个人入门体验官方模型渠道。",
      quota5hMicro: 5_000_000,
      quota7dMicro: 40_000_000,
      cycleDays: 30,
      listed: true,
      sortOrder: 1,
      createdAt: "2026-08-01T00:00:00Z",
      updatedAt: "2026-11-10T09:00:00Z",
    },
    {
      id: "plan_pro_30d",
      name: "Pro 官方渠道月卡",
      description: "面向主力开发者的官方直连模型额度，含 5 小时滚动窗口与 7 天周窗口。",
      quota5hMicro: 15_000_000,
      quota7dMicro: 120_000_000,
      cycleDays: 30,
      listed: true,
      sortOrder: 2,
      createdAt: "2026-08-01T00:00:00Z",
      updatedAt: "2026-11-12T11:30:00Z",
    },
    {
      id: "plan_max_30d",
      name: "Max 多智能体月卡",
      description: "高频多智能体并行编排与长上下文重构专享大额度套餐。",
      quota5hMicro: 40_000_000,
      quota7dMicro: 320_000_000,
      cycleDays: 30,
      listed: true,
      sortOrder: 3,
      createdAt: "2026-09-10T00:00:00Z",
      updatedAt: "2026-11-15T14:20:00Z",
    },
    {
      id: "plan_internal_vip",
      name: "内测合作专属（未上架）",
      description: "仅限管理员后台直接发放或卡密兑换的内部高配额度套餐。",
      quota5hMicro: 60_000_000,
      quota7dMicro: 480_000_000,
      cycleDays: 90,
      listed: false,
      sortOrder: 9,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-11-01T08:00:00Z",
    },
  ] as AdminPlan[],

  billingUsers: new Map<string, AdminBillingUserSummary>([
    ["usr_demo_01", { userId: "usr_demo_01", balanceMicro: 6_840_000, planId: "plan_pro_30d", expiresAt: isoOffset(19 * 86400_000) }],
    ["usr_lin_02", { userId: "usr_lin_02", balanceMicro: 24_500_000, planId: "plan_max_30d", expiresAt: isoOffset(26 * 86400_000) }],
    ["usr_chen_03", { userId: "usr_chen_03", balanceMicro: 3_200_000, planId: "plan_lite_30d", expiresAt: isoOffset(8 * 86400_000) }],
    ["usr_mia_04", { userId: "usr_mia_04", balanceMicro: 12_000_000 }],
    ["usr_kai_05", { userId: "usr_kai_05", balanceMicro: 850_000, planId: "plan_pro_30d", expiresAt: isoOffset(14 * 86400_000) }],
  ]),

  flatSearchPriceMicro: 1500,

  searchChannels: {
    activeId: "sc_tavily_main",
    providers: [
      { id: "tavily", label: "Tavily", defaultEndpoint: "https://api.tavily.com/search" },
      { id: "bocha", label: "博查", defaultEndpoint: "https://api.bochaai.com/v1/web-search" },
      { id: "brave", label: "Brave", defaultEndpoint: "https://api.search.brave.com/res/v1/web/search" },
      { id: "serper", label: "Serper", defaultEndpoint: "https://google.serper.dev/search" },
    ] as SearchProviderSpec[],
    channels: [
      {
        id: "builtin",
        name: "内置 Grok 搜索",
        provider: "tavily",
        providerLabel: "Tavily 格式",
        endpoint: "https://search-edge.example.org/v1/search",
        keyHint: "••••9f0a",
        active: false,
        builtin: true,
      },
      {
        id: "sc_tavily_main",
        name: "Tavily 生产主力",
        provider: "tavily",
        providerLabel: "Tavily",
        endpoint: "https://api.tavily.com/search",
        keyHint: "••••48d2",
        active: true,
        builtin: false,
        updatedAt: isoOffset(-3 * 86400_000),
      },
      {
        id: "sc_bocha_cn",
        name: "博查中文加速",
        provider: "bocha",
        providerLabel: "博查",
        endpoint: "https://api.bochaai.com/v1/web-search",
        keyHint: "••••7c19",
        active: false,
        builtin: false,
        updatedAt: isoOffset(-7 * 86400_000),
      },
    ] as SearchChannelItem[],
  },

  officialProviders: [
    {
      id: "prov_anth_us",
      name: "Anthropic Direct US",
      baseUrl: "https://api.anthropic.com/v1",
      protocol: "anthropic",
      apiKeySet: true,
      enabled: true,
      createdAt: "2026-08-05T08:00:00Z",
      updatedAt: isoOffset(-2 * 86400_000),
    },
    {
      id: "prov_oai_edge",
      name: "OpenAI Responses Edge",
      baseUrl: "https://api.openai.com/v1",
      protocol: "openai-responses",
      apiKeySet: true,
      enabled: true,
      createdAt: "2026-08-08T10:00:00Z",
      updatedAt: isoOffset(-4 * 86400_000),
    },
    {
      id: "prov_gem_gw",
      name: "Gemini OpenAI Gateway",
      baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
      protocol: "openai-v1",
      apiKeySet: true,
      enabled: true,
      createdAt: "2026-09-12T12:30:00Z",
      updatedAt: isoOffset(-5 * 86400_000),
    },
  ] as OfficialProvider[],

  officialModels: [
    {
      id: "claude-sonnet-4-6",
      providerId: "prov_anth_us",
      upstreamModel: "claude-sonnet-4-6",
      displayName: "Claude Sonnet 4.6",
      contextK: 200,
      priceInputMicro: 3_000_000,
      priceOutputMicro: 15_000_000,
      priceCacheReadMicro: 300_000,
      priceCacheWriteMicro: 3_750_000,
      enabled: true,
      sortOrder: 1,
      createdAt: "2026-08-10T08:00:00Z",
      updatedAt: isoOffset(-2 * 86400_000),
    },
    {
      id: "claude-opus-4-6",
      providerId: "prov_anth_us",
      upstreamModel: "claude-opus-4-6",
      displayName: "Claude Opus 4.6",
      contextK: 200,
      priceInputMicro: 15_000_000,
      priceOutputMicro: 75_000_000,
      priceCacheReadMicro: 1_500_000,
      priceCacheWriteMicro: 18_750_000,
      enabled: true,
      sortOrder: 2,
      createdAt: "2026-08-10T08:05:00Z",
      updatedAt: isoOffset(-2 * 86400_000),
    },
    {
      id: "gpt-5.4",
      providerId: "prov_oai_edge",
      upstreamModel: "gpt-5.4",
      displayName: "GPT-5.4",
      contextK: 256,
      priceInputMicro: 2_500_000,
      priceOutputMicro: 10_000_000,
      priceCacheReadMicro: 250_000,
      priceCacheWriteMicro: 0,
      enabled: true,
      sortOrder: 3,
      createdAt: "2026-09-01T08:00:00Z",
      updatedAt: isoOffset(-3 * 86400_000),
    },
    {
      id: "gemini-2.5-pro",
      providerId: "prov_gem_gw",
      upstreamModel: "gemini-2.5-pro",
      displayName: "Gemini 2.5 Pro",
      contextK: 1000,
      priceInputMicro: 1_250_000,
      priceOutputMicro: 10_000_000,
      priceCacheReadMicro: 310_000,
      priceCacheWriteMicro: 0,
      enabled: true,
      sortOrder: 4,
      createdAt: "2026-09-15T08:00:00Z",
      updatedAt: isoOffset(-6 * 86400_000),
    },
  ] as OfficialModelAdmin[],

  preamble: {
    preamble: DEFAULT_PREAMBLE,
    default: DEFAULT_PREAMBLE,
    enabled: true,
  } as OfficialPreambleState,

  jev: {
    priceInputMicro: 1_500_000,
    model: "systemone-v2-fast",
    upstreams: [
      {
        id: "jev_up_sg",
        baseUrl: "https://sg-edge.jev.example.org/api/systemone",
        apiKeySet: true,
        keyHint: "…8b21",
        enabled: true,
        sortOrder: 0,
        createdAt: "2026-09-20T09:00:00Z",
        updatedAt: isoOffset(-86400_000),
      },
      {
        id: "jev_up_jp",
        baseUrl: "https://jp-backup.jev.example.org/api/systemone",
        apiKeySet: true,
        keyHint: "…3f9e",
        enabled: true,
        sortOrder: 1,
        createdAt: "2026-10-04T11:00:00Z",
        updatedAt: isoOffset(-5 * 86400_000),
      },
    ],
  } as OfficialJevConfig,

  redemptionCodes: [
    {
      code: "vtl_pc_8f1a92c4e7b013d56a2c",
      kind: "plan",
      planId: "plan_pro_30d",
      valueMicro: 0,
      batch: "2026-11-launch",
      createdBy: "usr_demo_01",
      createdAt: isoOffset(-2 * 86400_000),
      redeemedBy: null,
      redeemedAt: null,
    },
    {
      code: "vtl_pc_3c7e09b1a5d482f619e0",
      kind: "plan",
      planId: "plan_pro_30d",
      valueMicro: 0,
      batch: "2026-11-launch",
      createdBy: "usr_demo_01",
      createdAt: isoOffset(-2 * 86400_000),
      redeemedBy: "usr_kai_05",
      redeemedAt: isoOffset(-18 * 3600_000),
    },
    {
      code: "vtl_rc_a91d40f82c3e55b7019d",
      kind: "balance",
      valueMicro: 10_000_000,
      batch: "vip-credit-nov",
      createdBy: "usr_demo_01",
      createdAt: isoOffset(-5 * 86400_000),
      redeemedBy: null,
      redeemedAt: null,
    },
    {
      code: "vtl_rc_51b2c8e04a9f63d127ea",
      kind: "balance",
      valueMicro: 5_000_000,
      batch: "vip-credit-nov",
      createdBy: "usr_demo_01",
      createdAt: isoOffset(-5 * 86400_000),
      redeemedBy: "usr_chen_03",
      redeemedAt: isoOffset(-3 * 86400_000),
    },
  ] as RedemptionCode[],

  billingAudit: [
    {
      id: "aud_b_01",
      at: isoOffset(-45 * 60_000),
      actorId: "usr_demo_01",
      action: "plan-grant",
      targetUser: "usr_lin_02",
      detail: "plan=plan_max_30d cycles=1 note=核心内测协作续期",
    },
    {
      id: "aud_b_02",
      at: isoOffset(-4 * 3600_000),
      actorId: "usr_demo_01",
      action: "balance-adjust",
      targetUser: "usr_mia_04",
      detail: "delta=+$12.00 note=企业试用额度补发",
    },
    {
      id: "aud_b_03",
      at: isoOffset(-26 * 3600_000),
      actorId: "usr_demo_01",
      action: "jev-config",
      targetUser: "",
      detail: "price=$1.50/M upstreams=2 model=systemone-v2-fast",
    },
    {
      id: "aud_b_04",
      at: isoOffset(-3 * 86400_000),
      actorId: "usr_demo_01",
      action: "plan-update",
      targetUser: "",
      detail: "plan=plan_pro_30d 5h=$15 7d=$120 listed=true",
    },
  ] as BillingAuditEntry[],

  cloudGrants: [
    {
      userId: "usr_demo_01",
      enabled: true,
      maxSessions: 3,
      expiresAt: isoOffset(24 * 86400_000),
      grantedBy: "usr_demo_01",
      grantedAt: "2026-08-20T10:00:00Z",
      updatedAt: isoOffset(-2 * 86400_000),
      userName: "demo",
      userEmail: "demo@example.org",
      activeSessions: 1,
    },
    {
      userId: "usr_lin_02",
      enabled: true,
      maxSessions: 2,
      expiresAt: isoOffset(40 * 86400_000),
      grantedBy: "usr_demo_01",
      grantedAt: "2026-09-12T08:30:00Z",
      updatedAt: isoOffset(-5 * 86400_000),
      userName: "林深",
      userEmail: "demo@example.org",
      activeSessions: 1,
    },
    {
      userId: "usr_chen_03",
      enabled: false,
      maxSessions: 1,
      grantedBy: "usr_demo_01",
      grantedAt: "2026-10-15T09:00:00Z",
      updatedAt: isoOffset(-9 * 86400_000),
      userName: "陈屿",
      userEmail: "demo@example.org",
      activeSessions: 0,
    },
  ] as CloudSpaceGrantItem[],

  cloudAudit: [
    {
      id: "aud_c_01",
      at: isoOffset(-28 * 60_000),
      actorId: "usr_demo_01",
      action: "session-open",
      targetUser: "usr_demo_01",
      targetMachine: "mch_win_01",
      detail: "ttl=2h gateway=space.example.org",
    },
    {
      id: "aud_c_02",
      at: isoOffset(-3 * 3600_000),
      actorId: "usr_lin_02",
      action: "opt-in",
      targetUser: "usr_lin_02",
      targetMachine: "mch_lin_03",
      detail: "cloud_space_opt_in=true",
    },
    {
      id: "aud_c_03",
      at: isoOffset(-9 * 86400_000),
      actorId: "usr_demo_01",
      action: "revoke-grant",
      targetUser: "usr_chen_03",
      detail: '{"maxSessions":1,"expiresAt":""}',
    },
  ] as CloudSpaceAuditEntry[],

  issues: [
    {
      id: "iss_801",
      userId: "usr_lin_02",
      submitterName: "林深",
      machineId: "mch_lin_03",
      machineName: "Build-Ubuntu-HK01",
      title: "对称 NAT 切换服务器中继时偶发 1.5s 延迟毛刺",
      type: "bug",
      content:
        "在公司企业网环境下从 P2P 探测回退到服务器中继时，前两个 SSE chunk 会出现约 1.5 秒卡顿，随后恢复稳定。",
      status: "preparing",
      sortOrder: 1,
      createdAt: isoOffset(-14 * 3600_000),
      updatedAt: isoOffset(-2 * 3600_000),
      images: [{ id: "img_1", filename: "relay-trace.png", mime: "image/png" }],
      attachments: [{ id: "att_1", filename: "signaling-log.json", mime: "application/json", size: 18420 }],
    },
    {
      id: "iss_802",
      userId: "usr_chen_03",
      submitterName: "陈屿",
      machineId: "mch_chen_04",
      machineName: "ThinkPad-X1-Arch",
      title: "希望云空间支持自定义子域名前缀和单次访问时长选择",
      type: "feature",
      content: "远程演示给客户看项目时，希望能选 30 分钟短时会话，到期自动收回访问权限。",
      status: "pending",
      sortOrder: 2,
      createdAt: isoOffset(-2 * 86400_000),
      updatedAt: isoOffset(-2 * 86400_000),
      images: [],
      attachments: [],
    },
    {
      id: "iss_803",
      userId: "usr_mia_04",
      submitterName: "Mia Zhou",
      title: "企业发票抬头与月度账单 CSV 自动发送",
      type: "billing",
      content: "财务报销需要每月 1 号自动汇总上月所有 official 模型调用明细并导出。",
      status: "pending",
      sortOrder: 3,
      createdAt: isoOffset(-4 * 86400_000),
      updatedAt: isoOffset(-4 * 86400_000),
      images: [],
      attachments: [{ id: "att_2", filename: "invoice-template.md", mime: "text/markdown", size: 2410 }],
    },
    {
      id: "iss_804",
      userId: "usr_kai_05",
      submitterName: "周凯",
      machineId: "mch_kai_06",
      machineName: "GPU-Node-4090",
      title: "安卓端模型切换后工具审批弹窗偶发被软键盘遮挡",
      type: "bug",
      content: "已在 0.24.6 修复，底部安全区适配正常。",
      status: "done",
      sortOrder: 10,
      createdAt: isoOffset(-8 * 86400_000),
      updatedAt: isoOffset(-3 * 86400_000),
      images: [],
      attachments: [],
    },
  ] as AdminIssueItem[],

  telemetry: [
    {
      id: "tel_901",
      deviceId: "dev_win_9021a",
      appVersion: "0.24.8",
      os: "windows",
      arch: "amd64",
      goVersion: "go1.24.2",
      numCpu: 16,
      locale: "zh-CN",
      tz: "Asia/Shanghai",
      network: { dnsMs: 18, tlsMs: 84, proxyEnabled: false, activePath: "p2p" },
      providerName: "Anthropic Direct US",
      providerHost: "api.anthropic.com",
      statusCode: 429,
      errorKind: "rate_limit",
      message: "upstream 429 overloaded_error after 2 retries; switched to secondary route",
      fallbackPath: "official:claude-sonnet-4-6 -> retry-backoff",
      occurredAt: isoOffset(-22 * 60_000),
      receivedAt: isoOffset(-21 * 60_000),
      clientIpCoarse: "192.0.2.0/24",
    },
    {
      id: "tel_902",
      deviceId: "dev_lin_4412c",
      appVersion: "0.24.8",
      os: "linux",
      arch: "amd64",
      goVersion: "go1.24.2",
      numCpu: 8,
      locale: "en-US",
      tz: "Asia/Hong_Kong",
      network: { dnsMs: 11, tlsMs: 62, proxyEnabled: false, activePath: "relay" },
      providerName: "OpenAI Responses Edge",
      providerHost: "api.openai.com",
      statusCode: 502,
      errorKind: "stream_eof",
      message: "unexpected EOF while reading SSE delta frame at byte 14820",
      fallbackPath: "relay -> reconnect",
      occurredAt: isoOffset(-3 * 3600_000),
      receivedAt: isoOffset(-3 * 3600_000 + 2000),
      clientIpCoarse: "192.0.2.0/24",
    },
    {
      id: "tel_903",
      deviceId: "dev_mac_7710b",
      appVersion: "0.24.7",
      os: "darwin",
      arch: "arm64",
      goVersion: "go1.24.1",
      numCpu: 12,
      locale: "zh-CN",
      tz: "Asia/Shanghai",
      network: { dnsMs: 24, tlsMs: 145, proxyEnabled: true, activePath: "direct" },
      providerName: "Gemini OpenAI Gateway",
      providerHost: "generativelanguage.googleapis.com",
      statusCode: 504,
      errorKind: "gateway_timeout",
      message: "upstream context deadline exceeded after 90s waiting for first token",
      fallbackPath: "direct -> abort",
      occurredAt: isoOffset(-11 * 3600_000),
      receivedAt: isoOffset(-11 * 3600_000 + 3000),
      clientIpCoarse: "192.0.2.0/24",
    },
    {
      id: "tel_904",
      deviceId: "dev_and_5520f",
      appVersion: "0.24.8-android",
      os: "android",
      arch: "arm64",
      goVersion: "go1.24.2",
      numCpu: 8,
      locale: "zh-CN",
      tz: "Asia/Shanghai",
      network: { dnsMs: 42, tlsMs: 210, cellular: true, activePath: "relay" },
      providerName: "Hub Signaling",
      providerHost: "hub.example.org",
      statusCode: 0,
      errorKind: "ice_timeout",
      message: "UDP hole punch timed out under carrier symmetric NAT; seamlessly promoted to Hub relay",
      fallbackPath: "p2p -> relay",
      occurredAt: isoOffset(-29 * 3600_000),
      receivedAt: isoOffset(-29 * 3600_000 + 1500),
      clientIpCoarse: "192.0.2.0/24",
    },
  ] as TelemetryReport[],
}

// Seed realistic multi-user (36 users) & multi-machine (~96 nodes with live netStatus) fleet for preview
;(function seedRealisticDemoFleet() {
  // Enrich primary users' existing machines with real netStatus telemetry
  const primaryNetById: Record<string, AdminMachine["netStatus"]> = {
    mch_win_01: {
      direct: { available: true, active: 2 },
      p2p: { available: true, active: 1 },
      relay: { available: true, active: 0 },
      links: [
        { peer: "MacBook-Pro-M4", path: "direct", via: "192.0.2.38:44312" },
        { peer: "Pixel-9-Pro", path: "punch", via: "192.0.2.201:51820" },
      ],
    },
    mch_mac_02: {
      direct: { available: true, active: 1 },
      p2p: { available: true, active: 0 },
      relay: { available: true, active: 1 },
      links: [
        { peer: "Studio-Win11-RTX", path: "direct", via: "192.0.2.24:44310" },
        { peer: "Cloud-Space-Gateway", path: "relay", via: "hk-relay-01" },
      ],
    },
    mch_lin_03: {
      direct: { available: false, reason: "symmetric-nat", active: 0 },
      p2p: { available: true, active: 2 },
      relay: { available: true, active: 1 },
      links: [
        { peer: "Lin-MacBook-M3", path: "punch", via: "192.0.2.88:49210" },
        { peer: "Lin-DevBox-SH", path: "relay", via: "sg-relay-02" },
      ],
    },
    mch_chen_04: {
      direct: { available: true, active: 1 },
      p2p: { available: true, active: 0 },
      relay: { available: true, active: 0 },
      links: [{ peer: "Chen-iPad-Bridge", path: "direct", via: "192.0.2.19:44310" }],
    },
    mch_kai_06: {
      direct: { available: true, active: 1 },
      p2p: { available: true, active: 1 },
      relay: { available: true, active: 0 },
      links: [{ peer: "Kai-Laptop-Win", path: "punch", via: "192.0.2.31:52011" }],
    },
  }
  for (const m of adminDemo.machines) {
    if (primaryNetById[m.id]) m.netStatus = primaryNetById[m.id]
  }
  // Give 林深 2 additional realistic machines so his multi-machine workspace feels rich
  adminDemo.machines.push(
    {
      id: "mch_lin_03b",
      userId: "usr_lin_02",
      ownerName: "林深",
      name: "Lin-MacBook-M3",
      hardwareId: "",
      platform: "darwin",
      arch: "arm64",
      publicIp: "192.0.2.91",
      localIp: "192.0.2.18",
      status: "online",
      role: "controller",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-15_000),
      createdAt: "2026-09-08T09:12:00Z",
      netStatus: {
        direct: { available: true, active: 1 },
        p2p: { available: true, active: 1 },
        relay: { available: true, active: 0 },
        links: [
          { peer: "Build-Ubuntu-HK01", path: "punch", via: "192.0.2.88:49210" },
          { peer: "Lin-DevBox-SH", path: "direct", via: "192.0.2.42:44310" },
        ],
      },
    },
    {
      id: "mch_lin_03c",
      userId: "usr_lin_02",
      ownerName: "林深",
      name: "Lin-DevBox-SH",
      hardwareId: "",
      platform: "windows",
      arch: "amd64",
      publicIp: "192.0.2.91",
      localIp: "192.0.2.42",
      status: "offline",
      role: "",
      isolated: false,
      cloudSpaceOptIn: false,
      lastHeartbeat: isoOffset(-7 * 3600_000),
      createdAt: "2026-09-14T14:30:00Z",
    },
  )

  const extraPeople: Array<[string, string]> = [
    ["沈墨", "demo@example.org"],
    ["顾宁", "demo@example.org"],
    ["陆泽", "demo@example.org"],
    ["许晴", "demo@example.org"],
    ["江川", "demo@example.org"],
    ["唐越", "demo@example.org"],
    ["苏禾", "demo@example.org"],
    ["宋明远", "demo@example.org"],
    ["梁知行", "demo@example.org"],
    ["韩星", "demo@example.org"],
    ["叶澜", "demo@example.org"],
    ["程远", "demo@example.org"],
    ["温言", "demo@example.org"],
    ["杜衡", "demo@example.org"],
    ["白鹭", "demo@example.org"],
    ["赵清扬", "demo@example.org"],
    ["吴迪", "demo@example.org"],
    ["孙策", "demo@example.org"],
    ["方舟", "demo@example.org"],
    ["Alex Rivera", "demo@example.org"],
    ["Hannah Park", "demo@example.org"],
    ["Kenji Sato", "demo@example.org"],
    ["Lucas Weber", "demo@example.org"],
    ["Elena Rostova", "demo@example.org"],
    ["Marcus Vance", "demo@example.org"],
    ["Nadia Lin", "demo@example.org"],
    ["季然", "demo@example.org"],
    ["孟凡", "demo@example.org"],
    ["严峻", "demo@example.org"],
    ["秦川", "demo@example.org"],
    ["何煦", "demo@example.org"],
  ]

  const platforms: Array<["windows" | "darwin" | "linux" | "android", string, string]> = [
    ["windows", "amd64", "Workstation-Win11"],
    ["darwin", "arm64", "MacBook-Pro"],
    ["linux", "amd64", "Ubuntu-Runner"],
    ["android", "arm64", "Android-Pocket"],
  ]
  const planIds = ["plan_lite_30d", "plan_pro_30d", "plan_max_30d", ""]

  extraPeople.forEach(([name, email], idx) => {
    const uid = `usr_fleet_${String(idx + 6).padStart(2, "0")}`
    const createdDaysAgo = 5 + ((idx * 7) % 105)
    const has2fa = idx % 3 !== 0
    adminDemo.users.push({
      id: uid,
      name,
      email,
      isAdmin: false,
      createdAt: isoOffset(-createdDaysAgo * 86400_000),
      twoFactorEnabled: has2fa,
    })

    const planId = planIds[idx % planIds.length]!
    const balanceMicro = Math.round(((idx * 173 + 42) % 680) * 100_000)
    adminDemo.billingUsers.set(uid, {
      userId: uid,
      balanceMicro,
      ...(planId
        ? {
            planId,
            expiresAt: isoOffset(((idx * 5) % 28 + 3) * 86400_000),
          }
        : {}),
    })

    if (idx % 4 === 0) {
      adminDemo.cloudGrants.push({
        userId: uid,
        enabled: idx % 8 !== 0,
        maxSessions: (idx % 3) + 1,
        expiresAt: isoOffset(30 * 86400_000),
        grantedBy: "usr_demo_01",
        grantedAt: isoOffset(-20 * 86400_000),
        updatedAt: isoOffset(-3 * 86400_000),
        userName: name,
        userEmail: email,
        activeSessions: idx % 8 === 0 ? 0 : idx % 2,
      })
    }

    const machineCount = 2 + (idx % 3) // 2..4 machines each -> ~93 total
    for (let j = 0; j < machineCount; j++) {
      const [plat, arch, prefix] = platforms[(idx + j) % platforms.length]!
      const online = (idx + j) % 3 !== 2
      const mid = `mch_${uid}_${j + 1}`
      const localIp = `198.18.${10 + (idx % 40)}.${20 + j * 11}`
      const publicIp = `118.${40 + (idx % 180)}.${12 + j * 17}.${20 + (idx % 200)}`
      const activePath = j % 3 === 0 ? "direct" : j % 3 === 1 ? "punch" : "relay"
      adminDemo.machines.push({
        id: mid,
        userId: uid,
        ownerName: name,
        name: `${prefix}-${String(idx + 1).padStart(2, "0")}${j > 0 ? `-${j + 1}` : ""}`,
        hardwareId: "",
        platform: plat,
        arch,
        publicIp,
        localIp,
        status: online ? "online" : "offline",
        role: j === 0 ? "controller" : "",
        isolated: false,
        cloudSpaceOptIn: false,
        lastHeartbeat: online ? isoOffset(-(10 + ((idx * 13 + j * 7) % 50)) * 1000) : isoOffset(-((j + 2) * 3600_000)),
        createdAt: isoOffset(-(createdDaysAgo - 1) * 86400_000),
        netStatus: online
          ? {
              direct: { available: activePath === "direct", active: activePath === "direct" ? 1 : 0 },
              p2p: { available: activePath !== "relay", active: activePath === "punch" ? 1 : 0 },
              relay: { available: true, active: activePath === "relay" ? 1 : 0 },
              links: [
                {
                  peer: j === 0 ? `${prefix}-Peer` : `${prefix}-${String(idx + 1).padStart(2, "0")}`,
                  path: activePath,
                  via: activePath === "relay" ? "hk-relay-01" : `${localIp}:44310`,
                },
              ],
            }
          : null,
      })
    }
  })

  // Seed 14 additional telemetry reports across platforms & failure modes (18 total)
  const telTemplates: Array<{
    providerName: string
    providerHost: string
    statusCode: number
    errorKind: string
    message: string
    fallbackPath: string
    os: string
    arch: string
    ver: string
  }> = [
    {
      providerName: "Anthropic Direct US",
      providerHost: "api.anthropic.com",
      statusCode: 429,
      errorKind: "rate_limit",
      message: "429 overloaded_error on claude-opus-4-6; retried after 3.2s exponential backoff",
      fallbackPath: "official:claude-opus-4-6 -> backoff-retry",
      os: "darwin",
      arch: "arm64",
      ver: "0.24.8",
    },
    {
      providerName: "Gemini OpenAI Gateway",
      providerHost: "generativelanguage.googleapis.com",
      statusCode: 503,
      errorKind: "upstream_unavailable",
      message: "503 Service Unavailable returned during streaming chunk 12; re-routed cleanly",
      fallbackPath: "official:gemini-2.5-pro -> retry",
      os: "windows",
      arch: "amd64",
      ver: "0.24.8",
    },
    {
      providerName: "OpenAI Responses Edge",
      providerHost: "api.openai.com",
      statusCode: 502,
      errorKind: "stream_eof",
      message: "upstream connection reset by peer mid-response after 42.1s",
      fallbackPath: "relay -> reconnect",
      os: "linux",
      arch: "amd64",
      ver: "0.24.7",
    },
    {
      providerName: "Hub Signaling",
      providerHost: "hub.example.org",
      statusCode: 0,
      errorKind: "ice_timeout",
      message: "STUN/ICE negotiation exceeded 4500ms on corporate firewall; promoted to sg-relay-02",
      fallbackPath: "p2p -> sg-relay-02",
      os: "windows",
      arch: "amd64",
      ver: "0.24.8",
    },
    {
      providerName: "CloudBridge Tunnel",
      providerHost: "space.example.org",
      statusCode: 504,
      errorKind: "tunnel_heartbeat_lost",
      message: "host machine woke from sleep; cloudbridge tunnel re-established after 3.8s",
      fallbackPath: "cloudbridge -> re-handshake",
      os: "darwin",
      arch: "arm64",
      ver: "0.24.8",
    },
    {
      providerName: "Jev SystemOne SG",
      providerHost: "sg-edge.jev.example.org",
      statusCode: 504,
      errorKind: "gateway_timeout",
      message: "primary SG node exceeded 30s probe threshold; failed over to jp-backup node",
      fallbackPath: "jev:sg -> jev:jp",
      os: "android",
      arch: "arm64",
      ver: "0.24.8-android",
    },
  ]
  for (let i = 0; i < 14; i++) {
    const tpl = telTemplates[i % telTemplates.length]!
    const hrsAgo = 2 + i * 5
    adminDemo.telemetry.push({
      id: `tel_${905 + i}`,
      deviceId: `dev_${tpl.os.slice(0, 3)}_${(4100 + i * 137).toString(16)}`,
      appVersion: tpl.ver,
      os: tpl.os,
      arch: tpl.arch,
      goVersion: "go1.24.2",
      numCpu: tpl.os === "android" ? 8 : tpl.os === "darwin" ? 12 : 16,
      locale: i % 3 === 0 ? "en-US" : "zh-CN",
      tz: i % 3 === 0 ? "Asia/Hong_Kong" : "Asia/Shanghai",
      network: {
        dnsMs: 12 + (i * 7) % 38,
        tlsMs: 55 + (i * 19) % 140,
        proxyEnabled: i % 4 === 0,
        activePath: tpl.errorKind === "ice_timeout" ? "relay" : i % 2 === 0 ? "p2p" : "direct",
      },
      providerName: tpl.providerName,
      providerHost: tpl.providerHost,
      statusCode: tpl.statusCode,
      errorKind: tpl.errorKind,
      message: tpl.message,
      fallbackPath: tpl.fallbackPath,
      occurredAt: isoOffset(-hrsAgo * 3600_000),
      receivedAt: isoOffset(-hrsAgo * 3600_000 + 2200),
      clientIpCoarse: `${112 + (i * 11) % 70}.${30 + (i * 9) % 140}.${16 + i * 3}.0/24`,
    })
  }
})()

function pushBillingAudit(action: string, targetUser: string, detail: string) {
  adminDemo.billingAudit.unshift({
    id: `aud_b_${Date.now().toString(36)}`,
    at: new Date().toISOString(),
    actorId: "usr_demo_01",
    action,
    targetUser,
    detail,
  })
}

function pushCloudAudit(action: string, targetUser: string, detail: string) {
  adminDemo.cloudAudit.unshift({
    id: `aud_c_${Date.now().toString(36)}`,
    at: new Date().toISOString(),
    actorId: "usr_demo_01",
    action,
    targetUser,
    detail,
  })
}

function getDemoUsageAnalytics(range: "24h" | "7d" | "30d"): AdminUsageAnalytics {
  const mult = range === "24h" ? 0.18 : range === "30d" ? 3.9 : 1
  const scale = (n: number) => Math.max(1, Math.round(n * mult))

  const byModel: AdminUsageByModel[] = [
    {
      modelId: "claude-sonnet-4-6",
      requests: scale(1420),
      failures: scale(19),
      costMicro: scale(96_400_000),
      totalTokens: scale(312_000_000),
    },
    {
      modelId: "gpt-5.4",
      requests: scale(980),
      failures: scale(11),
      costMicro: scale(52_800_000),
      totalTokens: scale(198_000_000),
    },
    {
      modelId: "gemini-2.5-pro",
      requests: scale(740),
      failures: scale(8),
      costMicro: scale(24_100_000),
      totalTokens: scale(164_000_000),
    },
    {
      modelId: "claude-opus-4-6",
      requests: scale(165),
      failures: scale(4),
      costMicro: scale(48_200_000),
      totalTokens: scale(41_000_000),
    },
  ].sort((a, b) => b.costMicro - a.costMicro)

  const byChannel: AdminUsageByChannel[] = [
    {
      channel: "official:anthropic",
      requests: scale(1585),
      failures: scale(23),
      costMicro: scale(144_600_000),
      totalTokens: scale(353_000_000),
    },
    {
      channel: "official:openai-responses",
      requests: scale(980),
      failures: scale(11),
      costMicro: scale(52_800_000),
      totalTokens: scale(198_000_000),
    },
    {
      channel: "official:gemini",
      requests: scale(740),
      failures: scale(8),
      costMicro: scale(24_100_000),
      totalTokens: scale(164_000_000),
    },
    {
      channel: "search:tavily",
      requests: scale(620),
      failures: scale(3),
      costMicro: scale(930_000),
      totalTokens: 0,
    },
  ]

  const byUser: AdminUsageByUser[] = [
    {
      userId: "usr_lin_02",
      userName: "林深",
      requests: scale(1290),
      failures: scale(14),
      costMicro: scale(98_600_000),
      totalTokens: scale(302_000_000),
    },
    {
      userId: "usr_demo_01",
      userName: "demo",
      requests: scale(940),
      failures: scale(9),
      costMicro: scale(64_200_000),
      totalTokens: scale(214_000_000),
    },
    {
      userId: "usr_kai_05",
      userName: "周凯",
      requests: scale(580),
      failures: scale(11),
      costMicro: scale(37_400_000),
      totalTokens: scale(118_000_000),
    },
    {
      userId: "usr_chen_03",
      userName: "陈屿",
      requests: scale(320),
      failures: scale(5),
      costMicro: scale(15_200_000),
      totalTokens: scale(56_000_000),
    },
    {
      userId: "usr_mia_04",
      userName: "Mia Zhou",
      requests: scale(175),
      failures: scale(3),
      costMicro: scale(7_030_000),
      totalTokens: scale(25_000_000),
    },
  ]

  const totals = byChannel.reduce<AdminUsageTotals>(
    (acc, cur) => ({
      requests: acc.requests + cur.requests,
      failures: acc.failures + cur.failures,
      costMicro: acc.costMicro + cur.costMicro,
      totalTokens: acc.totalTokens + cur.totalTokens,
    }),
    { requests: 0, failures: 0, costMicro: 0, totalTokens: 0 },
  )

  const days = range === "24h" ? 2 : range === "7d" ? 7 : 14
  const daily: UsagePoint[] = Array.from({ length: days }, (_, idx) => {
    const f = 0.65 + ((idx * 7) % 5) * 0.14
    return {
      time: new Date(Date.now() - (days - 1 - idx) * 86400_000).toISOString().slice(0, 10),
      requests: Math.round((totals.requests / days) * f),
      costMicro: Math.round((totals.costMicro / days) * f),
      totalTokens: Math.round((totals.totalTokens / days) * f),
    }
  })

  return { totals, byModel, byChannel, byUser, daily }
}

// ── API Functions: Domain 1 (Overview, Users, Machines) ─────────────────────

export async function fetchAdminStats(): Promise<AdminStats> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<AdminStats>("/api/admin/stats", { method: "GET" }, true)
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  return {
    totalUsers: adminDemo.users.length,
    totalMachines: adminDemo.machines.length,
    onlineMachines: adminDemo.machines.filter((m) => m.status === "online").length,
    totalApiKeys: adminDemo.totalApiKeys,
  }
}

export async function fetchAdminUsers(): Promise<User[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<User[]>("/api/admin/users", { method: "GET" }, true)
    if (res.ok) return Array.isArray(res.data) ? res.data : []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.users)
}

export async function deleteAdminUser(userId: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/users/${encodeURIComponent(userId)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  adminDemo.users = adminDemo.users.filter((u) => u.id !== userId)
  adminDemo.machines = adminDemo.machines.filter((m) => m.userId !== userId)
  adminDemo.cloudGrants = adminDemo.cloudGrants.filter((g) => g.userId !== userId)
}

export async function resetAdminUserPassword(userId: string, newPassword: string): Promise<void> {
  if (newPassword.length < 8) throw new HubApiError("新密码至少需要 8 位字符", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch(
      `/api/admin/users/${encodeURIComponent(userId)}/password`,
      { method: "POST", body: JSON.stringify({ newPassword }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const found = adminDemo.users.find((u) => u.id === userId)
  if (!found) throw new HubApiError("user not found", 404)
}

export async function disableAdminUser2FA(userId: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(
      `/api/admin/users/${encodeURIComponent(userId)}/2fa/disable`,
      { method: "POST" },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const found = adminDemo.users.find((u) => u.id === userId)
  if (!found) throw new HubApiError("user not found", 404)
  found.twoFactorEnabled = false
}

export async function setAdminUserDisabled(userId: string, disabled: boolean): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(
      `/api/admin/users/${encodeURIComponent(userId)}/disabled`,
      { method: "PUT", body: JSON.stringify({ disabled }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const found = adminDemo.users.find((u) => u.id === userId)
  if (!found) throw new HubApiError("user not found", 404)
  found.disabled = disabled
}

export async function setAdminUserRole(userId: string, isAdmin: boolean): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(
      `/api/admin/users/${encodeURIComponent(userId)}/admin`,
      { method: "PUT", body: JSON.stringify({ isAdmin }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const found = adminDemo.users.find((u) => u.id === userId)
  if (!found) throw new HubApiError("user not found", 404)
  found.isAdmin = isAdmin
}

export async function revokeAdminUserSessions(userId: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(
      `/api/admin/users/${encodeURIComponent(userId)}/revoke-sessions`,
      { method: "POST" },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const found = adminDemo.users.find((u) => u.id === userId)
  if (!found) throw new HubApiError("user not found", 404)
}

export async function fetchAdminMachines(): Promise<AdminMachine[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<AdminMachine[]>("/api/admin/machines", { method: "GET" }, true)
    if (res.ok) return Array.isArray(res.data) ? res.data : []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.machines)
}

export async function deleteAdminMachine(machineId: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/machines/${encodeURIComponent(machineId)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  adminDemo.machines = adminDemo.machines.filter((m) => m.id !== machineId)
}

// ── API Functions: Domain 2 (Search Pricing & Channels) ─────────────────────

export async function fetchAdminSearchPrice(): Promise<number> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ flatSearchPriceMicro: number }>("/api/admin/search-price", { method: "GET" }, true)
    if (res.ok) return res.data.flatSearchPriceMicro ?? 0
    if (!res.offline) throw res.error
  }
  return adminDemo.flatSearchPriceMicro
}

export async function updateAdminSearchPrice(flatSearchPriceMicro: number): Promise<number> {
  if (flatSearchPriceMicro < 0) throw new HubApiError("单次搜索价格不能为负数", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ flatSearchPriceMicro: number }>(
      "/api/admin/search-price",
      { method: "PUT", body: JSON.stringify({ flatSearchPriceMicro }) },
      true,
    )
    if (res.ok) return res.data.flatSearchPriceMicro
    if (!res.offline) throw res.error
  }
  adminDemo.flatSearchPriceMicro = Math.round(flatSearchPriceMicro)
  return adminDemo.flatSearchPriceMicro
}

export async function fetchAdminSearchChannels(): Promise<SearchChannelsPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelsPayload>("/api/admin/search-channels", { method: "GET" }, true)
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.searchChannels)
}

export async function createAdminSearchChannel(input: {
  name?: string
  provider: SearchProviderId | string
  endpoint?: string
  apiKey?: string | null
}): Promise<SearchChannelsPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelsPayload>(
      "/api/admin/search-channels",
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const spec = adminDemo.searchChannels.providers.find((p) => p.id === input.provider)
  if (!spec) throw new HubApiError("不支持的搜索供应商类型", 400)
  const id = `sc_${randomHex(6)}`
  adminDemo.searchChannels.channels.push({
    id,
    name: input.name?.trim() || spec.label,
    provider: spec.id,
    providerLabel: spec.label,
    endpoint: input.endpoint?.trim() || spec.defaultEndpoint,
    keyHint: input.apiKey ? maskKey(input.apiKey) : "",
    active: false,
    builtin: false,
    updatedAt: new Date().toISOString(),
  })
  return { ...structuredClone(adminDemo.searchChannels), createdId: id }
}

export async function updateAdminSearchChannel(
  id: string,
  input: { name?: string; provider: SearchProviderId | string; endpoint?: string; apiKey?: string | null },
): Promise<SearchChannelsPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelsPayload>(
      `/api/admin/search-channels/${encodeURIComponent(id)}`,
      { method: "PUT", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  if (id === "builtin") throw new HubApiError("内置搜索渠道不可编辑", 400)
  const row = adminDemo.searchChannels.channels.find((c) => c.id === id)
  if (!row) throw new HubApiError("渠道不存在", 404)
  const spec = adminDemo.searchChannels.providers.find((p) => p.id === input.provider)
  row.name = input.name?.trim() || spec?.label || row.name
  row.provider = input.provider
  row.providerLabel = spec?.label ?? input.provider
  row.endpoint = input.endpoint?.trim() || spec?.defaultEndpoint || row.endpoint
  if (input.apiKey && input.apiKey.trim()) {
    row.keyHint = maskKey(input.apiKey)
  }
  row.updatedAt = new Date().toISOString()
  return structuredClone(adminDemo.searchChannels)
}

export async function deleteAdminSearchChannel(id: string): Promise<SearchChannelsPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelsPayload>(
      `/api/admin/search-channels/${encodeURIComponent(id)}`,
      { method: "DELETE" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  if (id === "builtin") throw new HubApiError("内置搜索渠道不可删除", 400)
  adminDemo.searchChannels.channels = adminDemo.searchChannels.channels.filter((c) => c.id !== id)
  if (adminDemo.searchChannels.activeId === id) {
    adminDemo.searchChannels.activeId = "builtin"
    for (const c of adminDemo.searchChannels.channels) c.active = c.id === "builtin"
  }
  return structuredClone(adminDemo.searchChannels)
}

export async function testAdminSearchChannel(input: {
  id?: string
  provider?: string
  endpoint?: string
  apiKey?: string
  query?: string
}): Promise<SearchChannelTestResult> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelTestResult>(
      "/api/admin/search-channels/test",
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const query = input.query?.trim() || "最新科技新闻"
  return {
    ok: true,
    latencyMs: 286 + Math.floor(Math.random() * 140),
    count: 5,
    query,
    sample: [
      {
        title: "Vantaloom 跨端多智能体工作区发布新版 P2P 路由",
        url: "https://example.org/docs/network-routing",
        content: "通过直连、P2P 穿透与中继三级优先级策略，显著降低多机协作与远端工具调用延迟…",
      },
      {
        title: "2026 边缘计算与本地大模型混合推理架构趋势",
        url: "https://example.org/edge-hybrid-ai",
        content: "越来越多研发团队采用本地宿主机执行工具、云端官方模型通道做推理的分层协作范式…",
      },
    ],
  }
}

export async function activateAdminSearchChannel(id: string): Promise<SearchChannelsPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<SearchChannelsPayload>(
      `/api/admin/search-channels/${encodeURIComponent(id)}/activate`,
      { method: "POST" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const found = adminDemo.searchChannels.channels.find((c) => c.id === id)
  if (!found) throw new HubApiError("搜索渠道不存在", 404)
  adminDemo.searchChannels.activeId = id
  for (const c of adminDemo.searchChannels.channels) c.active = c.id === id
  const payload: SearchChannelsPayload = structuredClone(adminDemo.searchChannels)
  if (id !== "builtin") {
    payload.test = await testAdminSearchChannel({ id })
  }
  return payload
}

// ── API Functions: Domain 3 (Redemption Codes & Usage Analytics) ────────────

export async function fetchAdminRedemptionCodes(params?: {
  batch?: string
  used?: "all" | "true" | "false"
}): Promise<RedemptionCode[]> {
  if (!isDemoSession()) {
    const qs = new URLSearchParams()
    if (params?.batch?.trim()) qs.set("batch", params.batch.trim())
    if (params?.used && params.used !== "all") qs.set("used", params.used)
    const suffix = qs.toString() ? `?${qs.toString()}` : ""
    const res = await tryHubFetch<{ codes: RedemptionCode[] }>(`/api/admin/redemption-codes${suffix}`, { method: "GET" }, true)
    if (res.ok) return res.data.codes ?? []
    if (!res.offline) throw res.error
  }
  return adminDemo.redemptionCodes.filter((c) => {
    if (params?.batch?.trim() && c.batch !== params.batch.trim()) return false
    if (params?.used === "true" && !c.redeemedBy) return false
    if (params?.used === "false" && c.redeemedBy) return false
    return true
  })
}

export async function generateAdminRedemptionCodes(input: {
  kind: "balance" | "plan"
  planId?: string
  batch?: string
  count: number
  valueMicro?: number
}): Promise<string[]> {
  if (input.count < 1 || input.count > 1000) throw new HubApiError("生成数量必须在 1 到 1000 之间", 400)
  if (input.kind === "plan" && !input.planId) throw new HubApiError("请选择要绑定的订阅套餐", 400)
  if (input.kind === "balance" && (!input.valueMicro || input.valueMicro <= 0)) {
    throw new HubApiError("余额卡面值必须大于 0", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ codes: string[] }>(
      "/api/admin/redemption-codes",
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data.codes ?? []
    if (!res.offline) throw res.error
  }
  const prefix = input.kind === "plan" ? "vtl_pc_" : "vtl_rc_"
  const created: string[] = []
  const nowIso = new Date().toISOString()
  for (let i = 0; i < input.count; i++) {
    const code = `${prefix}${randomHex(20)}`
    created.push(code)
    adminDemo.redemptionCodes.unshift({
      code,
      kind: input.kind,
      planId: input.kind === "plan" ? input.planId : undefined,
      valueMicro: input.kind === "plan" ? 0 : input.valueMicro ?? 0,
      batch: input.batch?.trim() ?? "",
      createdBy: "usr_demo_01",
      createdAt: nowIso,
      redeemedBy: null,
      redeemedAt: null,
    })
  }
  return created
}

export async function fetchAdminUsageAnalytics(range: "24h" | "7d" | "30d"): Promise<AdminUsageAnalytics> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<AdminUsageAnalytics>(
      `/api/admin/usage/analytics?range=${range}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  return getDemoUsageAnalytics(range)
}

// ── API Functions: Domain 4 (Official Providers, Models, Preamble) ──────────

export async function fetchAdminOfficialProviders(): Promise<OfficialProvider[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ providers: OfficialProvider[] }>("/api/admin/official/providers", { method: "GET" }, true)
    if (res.ok) return res.data.providers ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.officialProviders)
}

export async function saveAdminOfficialProvider(
  id: string | null,
  input: { name: string; baseUrl: string; protocol: OfficialProtocol; apiKey?: string; enabled: boolean },
): Promise<OfficialProvider> {
  if (!input.name.trim()) throw new HubApiError("供应商名称不能为空", 400)
  if (!/^https?:\/\/.+/.test(input.baseUrl.trim())) throw new HubApiError("Base URL 必须为有效 http(s) 地址", 400)
  if (!id && !input.apiKey?.trim()) throw new HubApiError("新建供应商必须填写 API Key", 400)
  if (!isDemoSession()) {
    const url = id ? `/api/admin/official/providers/${encodeURIComponent(id)}` : "/api/admin/official/providers"
    const res = await tryHubFetch<OfficialProvider>(
      url,
      { method: id ? "PUT" : "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const cleanUrl = input.baseUrl.trim().replace(/\/+$/, "")
  const ts = new Date().toISOString()
  if (id) {
    const cur = adminDemo.officialProviders.find((p) => p.id === id)
    if (!cur) throw new HubApiError("provider not found", 404)
    cur.name = input.name.trim()
    cur.baseUrl = cleanUrl
    cur.protocol = input.protocol
    cur.enabled = input.enabled
    if (input.apiKey?.trim()) cur.apiKeySet = true
    cur.updatedAt = ts
    return structuredClone(cur)
  }
  const created: OfficialProvider = {
    id: `prov_${randomHex(5)}`,
    name: input.name.trim(),
    baseUrl: cleanUrl,
    protocol: input.protocol,
    apiKeySet: true,
    enabled: input.enabled,
    createdAt: ts,
    updatedAt: ts,
  }
  adminDemo.officialProviders.push(created)
  return structuredClone(created)
}

export async function deleteAdminOfficialProvider(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/official/providers/${encodeURIComponent(id)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  adminDemo.officialProviders = adminDemo.officialProviders.filter((p) => p.id !== id)
  adminDemo.officialModels = adminDemo.officialModels.filter((m) => m.providerId !== id)
}

export async function fetchUpstreamProviderModels(input: {
  providerId?: string
  baseUrl?: string
  protocol?: OfficialProtocol
  apiKey?: string
}): Promise<UpstreamFetchedModel[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ models: UpstreamFetchedModel[] }>(
      "/api/admin/official/fetch-models",
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data.models ?? []
    if (!res.offline) throw res.error
  }
  const prov = adminDemo.officialProviders.find((p) => p.id === input.providerId)
  const proto = input.protocol ?? prov?.protocol ?? "openai-v1"
  if (proto === "anthropic") {
    return [
      { id: "claude-sonnet-4-6", displayName: "Claude Sonnet 4.6", contextK: 200 },
      { id: "claude-opus-4-6", displayName: "Claude Opus 4.6", contextK: 200 },
      { id: "claude-haiku-4-5", displayName: "Claude Haiku 4.5", contextK: 200 },
    ]
  }
  if (proto === "openai-responses") {
    return [
      { id: "gpt-5.4", displayName: "GPT-5.4", contextK: 256 },
      { id: "gpt-5.4-mini", displayName: "GPT-5.4 Mini", contextK: 256 },
      { id: "o4-mini", displayName: "o4-mini", contextK: 200 },
    ]
  }
  return [
    { id: "gemini-2.5-pro", displayName: "Gemini 2.5 Pro", contextK: 1000 },
    { id: "gemini-2.5-flash", displayName: "Gemini 2.5 Flash", contextK: 1000 },
  ]
}

export async function fetchAdminOfficialModels(): Promise<OfficialModelAdmin[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ models: OfficialModelAdmin[] }>("/api/admin/official/models", { method: "GET" }, true)
    if (res.ok) return res.data.models ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.officialModels).sort((a, b) => a.sortOrder - b.sortOrder || a.id.localeCompare(b.id))
}

export async function createAdminOfficialModels(models: OfficialModelInput[]): Promise<OfficialModelAdmin[]> {
  if (models.length === 0) throw new HubApiError("请至少添加一个模型", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ models: OfficialModelAdmin[] }>(
      "/api/admin/official/models",
      { method: "POST", body: JSON.stringify({ models }) },
      true,
    )
    if (res.ok) return res.data.models ?? []
    if (!res.offline) throw res.error
  }
  const ts = new Date().toISOString()
  const added: OfficialModelAdmin[] = []
  for (const m of models) {
    const id = (m.id?.trim() || m.upstreamModel.trim()).replace(/\s+/g, "")
    if (adminDemo.officialModels.some((x) => x.id === id)) {
      throw new HubApiError(`模型 ID "${id}" 已存在`, 409)
    }
    const row: OfficialModelAdmin = {
      id,
      providerId: m.providerId,
      upstreamModel: m.upstreamModel.trim(),
      displayName: m.displayName?.trim() || id,
      contextK: Math.max(0, Math.round(m.contextK)),
      priceInputMicro: usdToMicro(m.priceInput),
      priceOutputMicro: usdToMicro(m.priceOutput),
      priceCacheReadMicro: usdToMicro(m.priceCacheRead),
      priceCacheWriteMicro: usdToMicro(m.priceCacheWrite),
      enabled: m.enabled,
      sortOrder: m.sortOrder,
      createdAt: ts,
      updatedAt: ts,
    }
    adminDemo.officialModels.push(row)
    added.push(row)
  }
  return added
}

export async function updateAdminOfficialModel(pathId: string, input: OfficialModelInput): Promise<OfficialModelAdmin[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ models: OfficialModelAdmin[] }>(
      `/api/admin/official/models/${encodeURIComponent(pathId)}`,
      { method: "PUT", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data.models ?? []
    if (!res.offline) throw res.error
  }
  const row = adminDemo.officialModels.find((m) => m.id === pathId)
  if (!row) throw new HubApiError("model not found", 404)
  const nextId = (input.id?.trim() || pathId).replace(/\s+/g, "")
  if (nextId !== pathId && adminDemo.officialModels.some((m) => m.id === nextId)) {
    throw new HubApiError(`目标模型 ID "${nextId}" 已被占用`, 409)
  }
  row.id = nextId
  row.providerId = input.providerId
  row.upstreamModel = input.upstreamModel.trim()
  row.displayName = input.displayName?.trim() || nextId
  row.contextK = Math.max(0, Math.round(input.contextK))
  row.priceInputMicro = usdToMicro(input.priceInput)
  row.priceOutputMicro = usdToMicro(input.priceOutput)
  row.priceCacheReadMicro = usdToMicro(input.priceCacheRead)
  row.priceCacheWriteMicro = usdToMicro(input.priceCacheWrite)
  row.enabled = input.enabled
  row.sortOrder = input.sortOrder
  row.updatedAt = new Date().toISOString()
  return [structuredClone(row)]
}

export async function deleteAdminOfficialModel(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/official/models/${encodeURIComponent(id)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  adminDemo.officialModels = adminDemo.officialModels.filter((m) => m.id !== id)
}

export async function fetchAdminOfficialPreamble(): Promise<OfficialPreambleState> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialPreambleState>("/api/admin/official/preamble", { method: "GET" }, true)
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.preamble)
}

export async function updateAdminOfficialPreamble(patch: {
  preamble?: string
  enabled?: boolean
}): Promise<{ preamble: string; enabled: boolean }> {
  if (patch.preamble && [...patch.preamble].length > 4000) {
    throw new HubApiError("前缀提示词不能超过 4000 字", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ preamble: string; enabled: boolean }>(
      "/api/admin/official/preamble",
      { method: "PUT", body: JSON.stringify(patch) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  if (patch.preamble !== undefined) {
    adminDemo.preamble.preamble = patch.preamble.trim() ? patch.preamble : adminDemo.preamble.default
  }
  if (patch.enabled !== undefined) {
    adminDemo.preamble.enabled = patch.enabled
  }
  pushBillingAudit("text-set", "", `official_preamble enabled=${adminDemo.preamble.enabled}`)
  return { preamble: adminDemo.preamble.preamble, enabled: adminDemo.preamble.enabled }
}

// ── API Functions: Domain 5 (Official Jev) ──────────────────────────────────

export async function fetchAdminJev(): Promise<OfficialJevPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialJevPayload>("/api/admin/official/jev", { method: "GET" }, true)
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const available = adminDemo.jev.upstreams.some((u) => u.enabled && u.apiKeySet && Boolean(u.baseUrl))
  return { jev: structuredClone(adminDemo.jev), available }
}

export async function saveAdminJev(input: {
  priceInputUsd: number
  model: string
  upstreams: Array<{ id: string; baseUrl: string; apiKey?: string; enabled: boolean }>
}): Promise<OfficialJevPayload> {
  if (input.priceInputUsd < 0) throw new HubApiError("单价不能为负数", 400)
  for (const u of input.upstreams) {
    if (!/^https?:\/\/.+\/systemone$/i.test(u.baseUrl.trim())) {
      throw new HubApiError(`Jev 上游地址必须以 /systemone 结尾：${u.baseUrl || "(空)"}`, 400)
    }
    if (!u.id && !u.apiKey?.trim()) {
      throw new HubApiError("新增 Jev 上游必须填写 API Key", 400)
    }
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialJevPayload>(
      "/api/admin/official/jev",
      { method: "PUT", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const ts = new Date().toISOString()
  const existingMap = new Map(adminDemo.jev.upstreams.map((u) => [u.id, u]))
  adminDemo.jev.priceInputMicro = usdToMicro(input.priceInputUsd)
  adminDemo.jev.model = input.model.trim()
  adminDemo.jev.upstreams = input.upstreams.map((u, idx) => {
    const old = u.id ? existingMap.get(u.id) : undefined
    return {
      id: old?.id ?? `jev_up_${randomHex(4)}`,
      baseUrl: u.baseUrl.trim(),
      apiKeySet: true,
      keyHint: u.apiKey?.trim() ? `…${u.apiKey.trim().slice(-4)}` : old?.keyHint ?? "…key",
      enabled: u.enabled,
      sortOrder: idx,
      createdAt: old?.createdAt ?? ts,
      updatedAt: ts,
    }
  })
  pushBillingAudit("jev-config", "", `price=$${input.priceInputUsd}/M upstreams=${adminDemo.jev.upstreams.length}`)
  const available = adminDemo.jev.upstreams.some((u) => u.enabled && u.apiKeySet && Boolean(u.baseUrl))
  return { jev: structuredClone(adminDemo.jev), available }
}

export async function testAdminJevUpstream(input: {
  id?: string
  baseUrl?: string
  apiKey?: string
}): Promise<OfficialJevTestResult> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialJevTestResult>(
      "/api/admin/official/jev/test",
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const base = input.baseUrl?.trim() || adminDemo.jev.upstreams.find((u) => u.id === input.id)?.baseUrl || ""
  if (!/^https?:\/\/.+\/systemone$/i.test(base)) {
    return { ok: false, error: "URL 必须为 http(s) 且路径以 /systemone 结尾" }
  }
  return { ok: true, latencyMs: 148 + Math.floor(Math.random() * 90) }
}

// ── API Functions: Domain 6 (Subscription Plans) ────────────────────────────

export async function fetchAdminPlans(): Promise<AdminPlansPayload> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<AdminPlansPayload>("/api/admin/plans", { method: "GET" }, true)
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const activeCounts: Record<string, number> = {}
  const nowMs = Date.now()
  for (const u of adminDemo.billingUsers.values()) {
    if (u.planId && u.expiresAt && new Date(u.expiresAt).getTime() > nowMs) {
      activeCounts[u.planId] = (activeCounts[u.planId] ?? 0) + 1
    }
  }
  return {
    plans: structuredClone(adminDemo.plans).sort((a, b) => a.sortOrder - b.sortOrder),
    activeCounts,
  }
}

export async function saveAdminPlan(id: string | null, input: AdminPlanInput): Promise<AdminPlan> {
  if (!input.name.trim()) throw new HubApiError("套餐名称不能为空", 400)
  if (input.quota5h <= 0 || input.quota7d <= 0) throw new HubApiError("5h 和 7d 额度必须大于 0", 400)
  if (input.cycleDays < 1 || input.cycleDays > 3660) throw new HubApiError("周期天数需在 1-3660 之间", 400)
  if (!isDemoSession()) {
    const url = id ? `/api/admin/plans/${encodeURIComponent(id)}` : "/api/admin/plans"
    const res = await tryHubFetch<AdminPlan>(
      url,
      { method: id ? "PUT" : "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const ts = new Date().toISOString()
  if (id) {
    const cur = adminDemo.plans.find((p) => p.id === id)
    if (!cur) throw new HubApiError("plan not found", 404)
    cur.name = input.name.trim()
    cur.description = input.description.trim()
    cur.quota5hMicro = usdToMicro(input.quota5h)
    cur.quota7dMicro = usdToMicro(input.quota7d)
    cur.cycleDays = Math.round(input.cycleDays)
    cur.listed = input.listed
    cur.sortOrder = input.sortOrder
    cur.updatedAt = ts
    pushBillingAudit("plan-update", "", `plan=${cur.id} 5h=$${input.quota5h} 7d=$${input.quota7d}`)
    return structuredClone(cur)
  }
  const created: AdminPlan = {
    id: `plan_${randomHex(5)}`,
    name: input.name.trim(),
    description: input.description.trim(),
    quota5hMicro: usdToMicro(input.quota5h),
    quota7dMicro: usdToMicro(input.quota7d),
    cycleDays: Math.round(input.cycleDays),
    listed: input.listed,
    sortOrder: input.sortOrder,
    createdAt: ts,
    updatedAt: ts,
  }
  adminDemo.plans.push(created)
  pushBillingAudit("plan-create", "", `plan=${created.id} name=${created.name}`)
  return structuredClone(created)
}

export async function deleteAdminPlan(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/plans/${encodeURIComponent(id)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  const inUse = [...adminDemo.billingUsers.values()].some(
    (u) => u.planId === id && u.expiresAt && new Date(u.expiresAt).getTime() > Date.now(),
  )
  if (inUse) throw new HubApiError("该套餐仍有活跃订阅用户，请先下架等待到期后再删除", 409)
  adminDemo.plans = adminDemo.plans.filter((p) => p.id !== id)
  pushBillingAudit("plan-delete", "", `plan=${id}`)
}

export async function resetAdminPlanWeekly(id: string): Promise<{ reset: number }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ reset: number }>(
      `/api/admin/plans/${encodeURIComponent(id)}/reset-weekly`,
      { method: "POST" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const count = [...adminDemo.billingUsers.values()].filter(
    (u) => u.planId === id && u.expiresAt && new Date(u.expiresAt).getTime() > Date.now(),
  ).length
  pushBillingAudit("plan-reset-7d", "", `plan=${id} reset=${count}`)
  return { reset: count }
}

// ── API Functions: Domain 7 (User Balances, Subscriptions, Audit) ───────────

export async function fetchAdminBillingUsers(): Promise<AdminBillingUserSummary[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ users: AdminBillingUserSummary[] }>("/api/admin/billing/users", { method: "GET" }, true)
    if (res.ok) return res.data.users ?? []
    if (!res.offline) throw res.error
  }
  return adminDemo.users.map(
    (u) => adminDemo.billingUsers.get(u.id) ?? { userId: u.id, balanceMicro: 0 },
  )
}

export async function adjustAdminUserBalance(
  userId: string,
  amountUsd: number,
  note: string,
): Promise<{ balanceMicro: number }> {
  const micro = usdToMicro(amountUsd)
  if (micro === 0) throw new HubApiError("调账金额不能为 0", 400)
  if (!note.trim()) throw new HubApiError("请填写审计备注（必填）", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ balanceMicro: number }>(
      `/api/admin/users/${encodeURIComponent(userId)}/balance`,
      { method: "POST", body: JSON.stringify({ amountUsd, note: note.trim() }) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const cur = adminDemo.billingUsers.get(userId) ?? { userId, balanceMicro: 0 }
  cur.balanceMicro += micro
  adminDemo.billingUsers.set(userId, cur)
  const sign = amountUsd > 0 ? "+" : ""
  pushBillingAudit("balance-adjust", userId, `delta=${sign}$${amountUsd.toFixed(2)} note=${note.trim()}`)
  return { balanceMicro: cur.balanceMicro }
}

export async function fetchAdminBillingAudit(): Promise<BillingAuditEntry[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ entries: BillingAuditEntry[] }>("/api/admin/billing/audit", { method: "GET" }, true)
    if (res.ok) return res.data.entries ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.billingAudit)
}

export async function fetchAdminUserSubscription(userId: string): Promise<AdminUserSubscriptionDetail> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<AdminUserSubscriptionDetail>(
      `/api/admin/users/${encodeURIComponent(userId)}/subscription`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const summary = adminDemo.billingUsers.get(userId)
  const plan = summary?.planId ? adminDemo.plans.find((p) => p.id === summary.planId) ?? null : null
  const active = Boolean(plan && summary?.expiresAt && new Date(summary.expiresAt).getTime() > Date.now())
  const used5h = active && plan ? Math.round(plan.quota5hMicro * 0.28) : 0
  const used7d = active && plan ? Math.round(plan.quota7dMicro * 0.34) : 0
  return {
    subscription: {
      active,
      plan,
      startedAt: active ? isoOffset(-10 * 86400_000) : null,
      expiresAt: summary?.expiresAt ?? null,
      window5h:
        active && plan
          ? {
              limitMicro: plan.quota5hMicro,
              usedMicro: used5h,
              remainingMicro: Math.max(0, plan.quota5hMicro - used5h),
              resetsAt: isoOffset(135 * 60_000),
            }
          : null,
      window7d:
        active && plan
          ? {
              limitMicro: plan.quota7dMicro,
              usedMicro: used7d,
              remainingMicro: Math.max(0, plan.quota7dMicro - used7d),
              resetsAt: isoOffset(4 * 86400_000),
            }
          : null,
      expired: Boolean(plan && !active),
    },
    usage: {
      since: isoOffset(-7 * 86400_000),
      currentWindow: active,
      models: [
        {
          modelId: "claude-sonnet-4-6",
          requests: 148,
          failed: 2,
          costMicro: Math.round(used7d * 0.62) || 4_200_000,
          inputTokens: 1_940_000,
          outputTokens: 320_000,
          cacheCreateTokens: 180_000,
          cacheReadTokens: 6_400_000,
        },
        {
          modelId: "gpt-5.4",
          requests: 82,
          failed: 1,
          costMicro: Math.round(used7d * 0.38) || 2_100_000,
          inputTokens: 980_000,
          outputTokens: 210_000,
          cacheCreateTokens: 0,
          cacheReadTokens: 2_300_000,
        },
      ],
      totalCostMicro: used7d || 6_300_000,
    },
    serverTime: new Date().toISOString(),
  }
}

export async function grantAdminUserSubscription(
  userId: string,
  input: { planId: string; cycles: number; note?: string },
): Promise<AdminUserSubscriptionDetail["subscription"]> {
  if (!input.planId) throw new HubApiError("请选择要发放的套餐", 400)
  if (input.cycles < 1 || input.cycles > 24) throw new HubApiError("发放周期需在 1-24 之间", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ subscription: AdminUserSubscriptionDetail["subscription"] }>(
      `/api/admin/users/${encodeURIComponent(userId)}/subscription`,
      { method: "POST", body: JSON.stringify(input) },
      true,
    )
    if (res.ok) return res.data.subscription
    if (!res.offline) throw res.error
  }
  const plan = adminDemo.plans.find((p) => p.id === input.planId)
  if (!plan) throw new HubApiError("plan not found", 404)
  const cur = adminDemo.billingUsers.get(userId) ?? { userId, balanceMicro: 0 }
  const samePlanActive = cur.planId === plan.id && cur.expiresAt && new Date(cur.expiresAt).getTime() > Date.now()
  const baseMs = samePlanActive && cur.expiresAt ? new Date(cur.expiresAt).getTime() : Date.now()
  cur.planId = plan.id
  cur.expiresAt = new Date(baseMs + input.cycles * plan.cycleDays * 86400_000).toISOString()
  adminDemo.billingUsers.set(userId, cur)
  pushBillingAudit("plan-grant", userId, `plan=${plan.id} cycles=${input.cycles} ${input.note?.trim() ?? ""}`.trim())
  const detail = await fetchAdminUserSubscription(userId)
  return detail.subscription
}

// ── API Functions: Domain 8 (Issues Admin Board) ────────────────────────────

export async function fetchAdminIssues(): Promise<AdminIssueItem[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issues: AdminIssueItem[] }>("/api/admin/issues", { method: "GET" }, true)
    if (res.ok) return res.data.issues ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.issues)
}

export async function patchAdminIssue(
  id: string,
  patch: { status?: AdminIssueStatus; sortOrder?: number },
): Promise<AdminIssueItem> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issue: AdminIssueItem }>(
      `/api/admin/issues/${encodeURIComponent(id)}`,
      { method: "PATCH", body: JSON.stringify(patch) },
      true,
    )
    if (res.ok) return res.data.issue
    if (!res.offline) throw res.error
  }
  const row = adminDemo.issues.find((i) => i.id === id)
  if (!row) throw new HubApiError("issue not found", 404)
  if (patch.status) row.status = patch.status
  if (patch.sortOrder !== undefined) row.sortOrder = patch.sortOrder
  row.updatedAt = new Date().toISOString()
  return structuredClone(row)
}

export async function deleteAdminIssue(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch(`/api/admin/issues/${encodeURIComponent(id)}`, { method: "DELETE" }, true)
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  adminDemo.issues = adminDemo.issues.filter((i) => i.id !== id)
}

// ── API Functions: Domain 9 (Cloud Space Grants & Audit) ────────────────────

export async function fetchAdminCloudGrants(): Promise<CloudSpaceGrantItem[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ grants: CloudSpaceGrantItem[] }>(
      "/api/admin/cloud-space/grants",
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data.grants ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.cloudGrants)
}

export async function saveAdminCloudGrant(
  userId: string,
  input: { enabled: boolean; maxSessions: number; expiresAt?: string | null },
): Promise<CloudSpaceGrantRecord> {
  const maxSessions = Math.max(1, Math.round(input.maxSessions || 1))
  const cleanExp = input.expiresAt?.trim() || ""
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string; grant: CloudSpaceGrantRecord }>(
      `/api/admin/cloud-space/grants/${encodeURIComponent(userId)}`,
      {
        method: "PUT",
        body: JSON.stringify({ enabled: input.enabled, maxSessions, expiresAt: cleanExp }),
      },
      true,
    )
    if (res.ok) return res.data.grant
    if (!res.offline) throw res.error
  }
  const user = adminDemo.users.find((u) => u.id === userId)
  if (!user) throw new HubApiError("user not found", 404)
  const ts = new Date().toISOString()
  let row = adminDemo.cloudGrants.find((g) => g.userId === userId)
  if (row) {
    row.enabled = input.enabled
    row.maxSessions = maxSessions
    row.expiresAt = cleanExp || undefined
    row.updatedAt = ts
    if (!input.enabled) row.activeSessions = 0
  } else {
    row = {
      userId,
      enabled: input.enabled,
      maxSessions,
      expiresAt: cleanExp || undefined,
      grantedBy: "usr_demo_01",
      grantedAt: ts,
      updatedAt: ts,
      userName: user.name,
      userEmail: user.email,
      activeSessions: 0,
    }
    adminDemo.cloudGrants.unshift(row)
  }
  pushCloudAudit(
    input.enabled ? "grant" : "revoke-grant",
    userId,
    JSON.stringify({ maxSessions, expiresAt: cleanExp }),
  )
  return structuredClone(row)
}

export async function fetchAdminCloudAudit(limit = 100): Promise<CloudSpaceAuditEntry[]> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ entries: CloudSpaceAuditEntry[] }>(
      `/api/admin/cloud-space/audit?limit=${limit}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data.entries ?? []
    if (!res.offline) throw res.error
  }
  return structuredClone(adminDemo.cloudAudit).slice(0, limit)
}

// ── API Functions: Domain 10 (Diagnostics Telemetry) ────────────────────────

export async function fetchAdminTelemetry(params?: {
  deviceId?: string
  since?: string
  limit?: number
}): Promise<{ reports: TelemetryReport[]; count: number }> {
  if (!isDemoSession()) {
    const qs = new URLSearchParams()
    if (params?.deviceId?.trim()) qs.set("deviceId", params.deviceId.trim())
    if (params?.since?.trim()) qs.set("since", params.since.trim())
    if (params?.limit) qs.set("limit", String(params.limit))
    const suffix = qs.toString() ? `?${qs.toString()}` : ""
    const res = await tryHubFetch<{ reports: TelemetryReport[]; count: number }>(
      `/api/telemetry${suffix}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  const filtered = adminDemo.telemetry.filter((r) => {
    if (params?.deviceId?.trim() && !r.deviceId.toLowerCase().includes(params.deviceId.trim().toLowerCase())) {
      return false
    }
    if (params?.since) {
      if (new Date(r.receivedAt).getTime() < new Date(params.since).getTime()) return false
    }
    return true
  })
  return { reports: structuredClone(filtered), count: filtered.length }
}

export async function fetchAdminTelemetryById(id: string): Promise<TelemetryReport> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ report: TelemetryReport }>(
      `/api/telemetry/${encodeURIComponent(id)}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data.report
    if (!res.offline) throw res.error
  }
  const found = adminDemo.telemetry.find((r) => r.id === id)
  if (!found) throw new HubApiError("report not found", 404)
  return structuredClone(found)
}

// ── Domain 11: Model Channel SLA Telemetry (planned Hub endpoint: GET /api/admin/channels/sla) ──
// Aggregates real `usage_records` latency, TTFT, TPS, success rate, and 60-point health history per model channel.

export type ChannelSlaStatus = "operational" | "degraded" | "outage"
export type ChannelSlaBucketState = "ok" | "degraded" | "down" | "idle"

export interface ChannelSlaItem {
  id: string
  name: string
  protocol: string
  modelTag: string
  vendorTag: string
  status: ChannelSlaStatus
  dialogLatencyMs: number
  endpointPingMs: number
  availability7dPct: number
  updatedAt: string
  avgTps: number
  tpsBars: number[] // 10 recent buckets
  avgRequestDurationSec: number
  successRate1hPct: number
  firstTokenP50Sec: number
  samples1h: number
  samples7d?: number
  sampleWindow?: "1h" | "24h" | "7d" | "none"
  nonStreaming?: boolean
  history60: ChannelSlaBucketState[] // oldest (PAST) -> newest (NOW)
}

function buildSlaHistory(pattern: Array<[number, ChannelSlaBucketState]>): ChannelSlaBucketState[] {
  const out: ChannelSlaBucketState[] = []
  for (const [count, state] of pattern) {
    for (let i = 0; i < count; i++) out.push(state)
  }
  return out.slice(0, 60)
}

const DEMO_CHANNEL_SLA: ChannelSlaItem[] = [
  {
    id: "ch_anthropic_us",
    name: "Anthropic Direct US",
    protocol: "Anthropic",
    modelTag: "claude-opus-4-6",
    vendorTag: "Official",
    status: "outage",
    dialogLatencyMs: 1840,
    endpointPingMs: 68,
    availability7dPct: 91.42,
    updatedAt: isoOffset(-35_000),
    avgTps: 88.4,
    tpsBars: [64, 58, 72, 60, 44, 38, 52, 66, 74, 62],
    avgRequestDurationSec: 9.84,
    successRate1hPct: 93.8,
    firstTokenP50Sec: 2.64,
    samples1h: 1428,
    history60: buildSlaHistory([
      [11, "down"],
      [8, "ok"],
      [13, "down"],
      [5, "degraded"],
      [23, "ok"],
    ]),
  },
  {
    id: "ch_gemini_gw",
    name: "Gemini OpenAI Gateway",
    protocol: "OpenAI",
    modelTag: "gemini-2.5-pro",
    vendorTag: "Google",
    status: "degraded",
    dialogLatencyMs: 1210,
    endpointPingMs: 39,
    availability7dPct: 96.35,
    updatedAt: isoOffset(-24_000),
    avgTps: 168.2,
    tpsBars: [54, 72, 68, 76, 82, 86, 79, 84, 71, 65],
    avgRequestDurationSec: 6.41,
    successRate1hPct: 98.1,
    firstTokenP50Sec: 1.75,
    samples1h: 2194,
    history60: buildSlaHistory([
      [18, "ok"],
      [6, "degraded"],
      [12, "ok"],
      [4, "down"],
      [20, "ok"],
    ]),
  },
  {
    id: "ch_openai_edge",
    name: "OpenAI Responses Edge",
    protocol: "Responses",
    modelTag: "gpt-5.4",
    vendorTag: "OpenAI",
    status: "operational",
    dialogLatencyMs: 742,
    endpointPingMs: 18,
    availability7dPct: 99.68,
    updatedAt: isoOffset(-18_000),
    avgTps: 194.6,
    tpsBars: [72, 78, 84, 88, 92, 95, 91, 89, 93, 90],
    avgRequestDurationSec: 4.52,
    successRate1hPct: 99.9,
    firstTokenP50Sec: 1.08,
    samples1h: 3612,
    history60: buildSlaHistory([
      [34, "ok"],
      [2, "degraded"],
      [24, "ok"],
    ]),
  },
  {
    id: "ch_jev_systemone",
    name: "Jev SystemOne SG",
    protocol: "SystemOne",
    modelTag: "systemone-v2",
    vendorTag: "Jev",
    status: "operational",
    dialogLatencyMs: 518,
    endpointPingMs: 14,
    availability7dPct: 99.92,
    updatedAt: isoOffset(-12_000),
    avgTps: 228.7,
    tpsBars: [66, 84, 78, 86, 90, 96, 94, 98, 92, 88],
    avgRequestDurationSec: 3.18,
    successRate1hPct: 100.0,
    firstTokenP50Sec: 0.82,
    samples1h: 1890,
    history60: buildSlaHistory([[60, "ok"]]),
  },
]

export async function fetchAdminChannelSla(): Promise<{ channels: ChannelSlaItem[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ channels: ChannelSlaItem[] }>("/api/admin/channels/sla", { method: "GET" }, true)
    if (res.ok) return { channels: res.data.channels ?? [], live: true }
    if (!res.offline) throw res.error
  }
  const sorted = structuredClone(DEMO_CHANNEL_SLA).sort(
    (a, b) => a.availability7dPct - b.availability7dPct || a.successRate1hPct - b.successRate1hPct,
  )
  return { channels: sorted, live: false }
}

// ── Domain 12: Per-User Cloud Space & Relay SLA Diagnostics (planned endpoint) ──
// GET /api/admin/users/{id}/relay-cloud-analytics

export interface RelayErrorAttribution {
  code: string
  label: string
  count: number
  sharePct: number
  severity: "high" | "medium" | "low"
  suggestion: string
}

export interface RelayErrorEvent {
  id: string
  at: string
  machineName: string
  category: "cloud-space" | "relay" | "p2p-fallback"
  errorCode: string
  latencyMs: number
  detail: string
}

export interface UserRelayCloudAnalytics {
  totalRelayBytes7d: number
  cloudSpaceBytes7d: number
  realtimeBytesPerSec: number
  monthlyUsedBytes: number
  monthlyQuotaBytes: number
  activeCloudSessions: number
  totalSessions7d: number
  avgSessionMin: number
  slaAvailability7dPct: number
  p50HandshakeMs: number
  p95HandshakeMs: number
  totalAttempts7d: number
  failedAttempts7d: number
  errorRatePct: number
  dailySeries: Array<{ day: string; cloudBytes: number; relayBytes: number; errors: number }>
  history60: ChannelSlaBucketState[]
  errorAttributions: RelayErrorAttribution[]
  recentErrors: RelayErrorEvent[]
}

function hashUserId(id: string): number {
  let h = 2166136261
  for (let i = 0; i < id.length; i++) {
    h ^= id.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return Math.abs(h)
}

export async function fetchAdminUserRelayCloudAnalytics(
  userId: string,
): Promise<UserRelayCloudAnalytics> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<UserRelayCloudAnalytics>(
      `/api/admin/users/${encodeURIComponent(userId)}/relay-cloud-analytics`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }

  const seed = hashUserId(userId)
  const uMachines = adminDemo.machines.filter((m) => m.userId === userId)
  const m0 = uMachines[0]?.name ?? "Workstation-01"
  const m1 = uMachines[1]?.name ?? m0
  const grant = adminDemo.cloudGrants.find((g) => g.userId === userId)

  const gb = 1024 * 1024 * 1024
  const totalRelayBytes7d = Math.round((2.4 + (seed % 95) * 0.11) * gb)
  const cloudSpaceBytes7d = Math.round(totalRelayBytes7d * (grant?.enabled ? 0.42 : 0.08))
  const totalAttempts7d = 820 + (seed % 1400)
  const failedAttempts7d = 8 + (seed % 26)
  const errorRatePct = Number(((failedAttempts7d / totalAttempts7d) * 100).toFixed(2))
  const slaAvailability7dPct = Number((100 - errorRatePct * 0.85).toFixed(2))

  const c1 = Math.max(2, Math.round(failedAttempts7d * 0.43))
  const c2 = Math.max(1, Math.round(failedAttempts7d * 0.29))
  const c3 = Math.max(1, Math.round(failedAttempts7d * 0.18))
  const c4 = Math.max(1, failedAttempts7d - c1 - c2 - c3)
  const sumC = c1 + c2 + c3 + c4

  const days = ["D-6", "D-5", "D-4", "D-3", "D-2", "昨天", "今天"]
  const dailySeries = days.map((day, idx) => {
    const f = 0.65 + (((seed + idx * 17) % 10) / 10) * 0.8
    const rBytes = Math.round((totalRelayBytes7d / 7) * f)
    const cBytes = Math.round((cloudSpaceBytes7d / 7) * f)
    return {
      day,
      cloudBytes: cBytes,
      relayBytes: Math.max(0, rBytes - cBytes),
      errors: Math.max(0, Math.round((failedAttempts7d / 7) * f)),
    }
  })

  return {
    totalRelayBytes7d,
    cloudSpaceBytes7d,
    realtimeBytesPerSec: 120_000 + (seed % 480_000),
    monthlyUsedBytes: Math.round(totalRelayBytes7d * 2.4),
    monthlyQuotaBytes: 50 * gb,
    activeCloudSessions: grant?.enabled ? Math.max(grant.activeSessions, 1) : 0,
    totalSessions7d: grant?.enabled ? 12 + (seed % 24) : 0,
    avgSessionMin: grant?.enabled ? 24 + (seed % 38) : 0,
    slaAvailability7dPct,
    p50HandshakeMs: 42 + (seed % 58),
    p95HandshakeMs: 185 + (seed % 210),
    totalAttempts7d,
    failedAttempts7d,
    errorRatePct,
    dailySeries,
    history60: buildSlaHistory([
      [18, "ok"],
      [seed % 3 === 0 ? 3 : 2, "degraded"],
      [16, "ok"],
      [seed % 2 === 0 ? 2 : 1, "down"],
      [21, "ok"],
    ]),
    errorAttributions: [
      {
        code: "symmetric_nat_punch_timeout",
        label: "对称 NAT 穿透超时回退中继",
        count: c1,
        sharePct: Number(((c1 / sumC) * 100).toFixed(1)),
        severity: "medium",
        suggestion: "企业网或移动蜂窝对称 NAT 场景常见，建议保留服务器中继作为兜底。",
      },
      {
        code: "cloud_tunnel_heartbeat_lost",
        label: "云空间隧道心跳中断",
        count: c2,
        sharePct: Number(((c2 / sumC) * 100).toFixed(1)),
        severity: "high",
        suggestion: "宿主机休眠或短时断网导致 CloudBridge 断链，检查宿主机电源策略。",
      },
      {
        code: "relay_edge_jitter",
        label: "中继边缘节点抖动 / 重连",
        count: c3,
        sharePct: Number(((c3 / sumC) * 100).toFixed(1)),
        severity: "medium",
        suggestion: "跨运营商晚高峰丢包触发自动重连，可核查 hk-relay / sg-relay 负载。",
      },
      {
        code: "session_ticket_expired",
        label: "云空间签发令牌过期",
        count: c4,
        sharePct: Number(((c4 / sumC) * 100).toFixed(1)),
        severity: "low",
        suggestion: "单次签发 URL 超过有效窗口后被重试访问，重新打开云空间即可。",
      },
    ],
    recentErrors: [
      {
        id: `re_${userId}_1`,
        at: isoOffset(-34 * 60_000),
        machineName: m0,
        category: "cloud-space",
        errorCode: "cloud_tunnel_heartbeat_lost",
        latencyMs: 3012,
        detail: "CloudBridge keepalive missed 3 probes; tunnel recycled automatically after 4.2s.",
      },
      {
        id: `re_${userId}_2`,
        at: isoOffset(-4 * 3600_000),
        machineName: m1,
        category: "p2p-fallback",
        errorCode: "symmetric_nat_punch_timeout",
        latencyMs: 1840,
        detail: "ICE UDP hole punch timed out under carrier CGNAT; promoted session to hk-relay-01.",
      },
      {
        id: `re_${userId}_3`,
        at: isoOffset(-19 * 3600_000),
        machineName: m0,
        category: "relay",
        errorCode: "relay_edge_jitter",
        latencyMs: 920,
        detail: "Upstream WebSocket relay frame delayed >800ms; switched to secondary sg-relay-02.",
      },
    ],
  }
}

// ── Domain 13: Per-User Login & Security Audit Logs (planned endpoint) ──
// GET /api/admin/users/{id}/security-logs

export interface UserSecurityLoginEvent {
  id: string
  at: string
  success: boolean
  ip: string
  geo: string
  method: "password" | "totp" | "device-token" | "recovery-code"
  client: string
  failReason?: string
}

export interface UserSecurityLogs {
  lastSuccessLogin: UserSecurityLoginEvent | null
  failedCount7d: number
  uniqueIps7d: number
  events: UserSecurityLoginEvent[]
}

export async function fetchAdminUserSecurityLogs(userId: string): Promise<UserSecurityLogs> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<UserSecurityLogs>(
      `/api/admin/users/${encodeURIComponent(userId)}/security-logs`,
      { method: "GET" },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }

  const seed = hashUserId(userId)
  const ipBase = `${112 + (seed % 70)}.${40 + (seed % 120)}.${18 + (seed % 90)}`
  const events: UserSecurityLoginEvent[] = [
    {
      id: `sec_${userId}_1`,
      at: isoOffset(-18 * 60_000),
      success: true,
      ip: `${ipBase}.${20 + (seed % 180)}`,
      geo: "中国 · 上海",
      method: "totp",
      client: "Vantaloom Desktop 0.24.8 (Windows)",
    },
    {
      id: `sec_${userId}_2`,
      at: isoOffset(-2 * 3600_000),
      success: false,
      ip: `45.142.${12 + (seed % 80)}.${101 + (seed % 90)}`,
      geo: "荷兰 · 阿姆斯特丹",
      method: "password",
      client: "Chrome 134 / Linux",
      failReason: "密码校验失败（连续第 2 次错误，已触发 60s 限速）",
    },
    {
      id: `sec_${userId}_3`,
      at: isoOffset(-2 * 3600_000 - 42_000),
      success: false,
      ip: `45.142.${12 + (seed % 80)}.${101 + (seed % 90)}`,
      geo: "荷兰 · 阿姆斯特丹",
      method: "password",
      client: "Chrome 134 / Linux",
      failReason: "密码校验失败（invalid credentials）",
    },
    {
      id: `sec_${userId}_4`,
      at: isoOffset(-9 * 3600_000),
      success: true,
      ip: `${ipBase}.${20 + (seed % 180)}`,
      geo: "中国 · 上海",
      method: "device-token",
      client: "Vantaloom Android 0.24.8",
    },
    {
      id: `sec_${userId}_5`,
      at: isoOffset(-28 * 3600_000),
      success: false,
      ip: `${ipBase}.${24 + (seed % 150)}`,
      geo: "中国 · 上海",
      method: "totp",
      client: "Edge 134 / Windows 11",
      failReason: "2FA 6 位动态码过期或输入错误",
    },
    {
      id: `sec_${userId}_6`,
      at: isoOffset(-28 * 3600_000 + 25_000),
      success: true,
      ip: `${ipBase}.${24 + (seed % 150)}`,
      geo: "中国 · 上海",
      method: "totp",
      client: "Edge 134 / Windows 11",
    },
    {
      id: `sec_${userId}_7`,
      at: isoOffset(-64 * 3600_000),
      success: true,
      ip: `183.14.${20 + (seed % 60)}.${44 + (seed % 120)}`,
      geo: "中国 · 深圳",
      method: "password",
      client: "Vantaloom CLI 0.24.7 (macOS arm64)",
    },
  ]

  const failedCount7d = events.filter((e) => !e.success).length
  const uniqueIps7d = new Set(events.map((e) => e.ip)).size
  const lastSuccessLogin = events.find((e) => e.success) ?? null
  return { lastSuccessLogin, failedCount7d, uniqueIps7d, events }
}
