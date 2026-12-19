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
  direct?: NetPathInfo
  p2p?: NetPathInfo
  relay?: NetPathInfo
  links?: NetLink[] | null
}

export interface Machine {
  id: string
  userId: string
  name: string
  hardwareId?: string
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

export interface QuotaWindow {
  limitMicro: number
  usedMicro: number
  remainingMicro: number
  resetsAt: string | null
}

export interface SubscriptionPlan {
  id: string
  name: string
  description: string
  quota5hMicro: number
  quota7dMicro: number
  cycleDays: number
  listed: boolean
  sortOrder?: number
}

export interface SubscriptionStatus {
  active: boolean
  plan?: SubscriptionPlan | null
  expiresAt?: string | null
  window5h?: QuotaWindow | null
  window7d?: QuotaWindow | null
  expired?: boolean
}

export interface CatalogModel {
  id: string
  displayName: string
  protocol: "openai-v1" | "openai-responses" | "anthropic" | string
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
  availableModels?: string[]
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
  platformAssets?: Record<string, string>
  platformSha256?: Record<string, string>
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
