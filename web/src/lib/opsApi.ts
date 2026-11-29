// Localhost-only Internal Operations API client (`127.0.0.1:<mgmt-port>`).
// Every mutating call sends `X-Vantaloom-Ops: 1` to satisfy the loopback CSRF guard.

export interface OpsBindInterface {
  value: string
  label: string
  iface: string
}

export interface OpsListenerInfo {
  publicHost: string
  publicPort: number
  publicAddr: string
  publicRunning: boolean
  publicLastError?: string
  interfaces: OpsBindInterface[]
}

export interface OpsSMTPInfo {
  enabled: boolean
  configured: boolean
  host: string
  port: number
  username: string
  passwordSet: boolean
  from: string
  fromName: string
  tlsMode: "auto" | "tls" | "starttls" | string
  dailyMailLimit: number
  allowedDomains: string
}

export interface OpsNpmCachedPackage {
  slot: string
  canonicalName: string
  mirrorName: string
  fetchedPackage: string
  version: string
  fileName: string
  sizeBytes: number
  shasum: string
  integrity: string
  sha256: string
  syncedAt: string
}

export interface OpsNpmMirrorStatus {
  enabled: boolean
  syncing: boolean
  intervalMinutes: number
  upstreamSource: "auto" | "npmjs" | "npmmirror" | string
  platforms: string[]
  retainVersions: number
  latestVersion: string
  totalDiskBytes: number
  lastCheckAt?: string
  lastSyncAt?: string
  lastError?: string
  packages: OpsNpmCachedPackage[]
}

export interface OpsIngressInfo {
  directEnabled: boolean
  directPublicAddr: string
  directListenPort: number
  directRunning: boolean
  directBoundAddr: string
  relayWssUrl: string
  effectiveWssUrl: string
  cloudSpaceHost: string
  relayQuicAddr: string
  quicRunning: boolean
  advertiseQuic: boolean
  stunAddrs: string
  allowedOrigins: string
  relaySpki: string
  relayKeyFile: string
}

export interface OpsEdgeLaneStatus {
  lane: number
  ports: number[]
  online: boolean
  pid?: number
  uptimeSec?: number
  restarts?: number
  lastError?: string
}

export interface OpsEdgeBridgeInfo {
  mode: "off" | "probe" | "managed" | string
  jumpTarget: string
  basePort: number
  lanes: number
  knownHostLine?: string
  hasPrivateKey: boolean
  onlineLanes: number
  totalRestarts: number
  cloudflaredReady: boolean
  cloudflaredCommand: string
  checkedAt?: string
  laneItems: OpsEdgeLaneStatus[]
}

export interface OpsSearchInfo {
  endpoint: string
  hasApiKey: boolean
  keyHint: string
}

export interface OpsChannelTraffic {
  id: string
  label: string
  category: "ingress" | "relay" | string
  activeConns: number
  activeControls?: number
  totalConns: number
  rxBps: number
  txBps: number
  totalBps: number
  rxBytes: number
  txBytes: number
  totalBytes: number
  errorCount: number
}

export interface OpsTrafficSnapshot {
  capturedAt: string
  totalActiveConns: number
  totalRxBps: number
  totalTxBps: number
  totalBps: number
  totalBytes: number
  totalErrors: number
  signalingOnline: number
  cloudTunnels: number
  relayControls: number
  channels: OpsChannelTraffic[]
  edgeBridge: OpsEdgeBridgeInfo
}

export interface OpsOverview {
  version: string
  pid: number
  mgmtPort: number
  startedAt: string
  uptimeSec: number
  supervised: boolean
  restarts: number
  goroutines: number
  memAllocBytes: number
  memSysBytes: number
  dataDir: string
  dbPath: string
  dbSizeBytes: number
  walSizeBytes: number
  logFilePath: string
  listener: OpsListenerInfo
  settings: {
    publicUrl: string
    verifyEmail: boolean
    registrationOpen: boolean
    mailerConfigured: boolean
    mirrorUrl: string
  }
  ingress: OpsIngressInfo
  edgeBridge: OpsEdgeBridgeInfo
  search: OpsSearchInfo
  traffic: OpsTrafficSnapshot
  smtp: OpsSMTPInfo
  npmMirror: OpsNpmMirrorStatus
  counts: {
    totalUsers: number
    adminUsers: number
    disabledUsers: number
    totalMachines: number
    onlineMachines: number
    relayControls: number
  }
  security: {
    failedEvents24h: number
    globalTokenVersion: number
    recoveryCodesRemain: number
  }
}

export interface OpsAuthStatus {
  initialized: boolean
  authenticated: boolean
  recoveryRemaining: number
  version: string
}

export interface OpsSetupPayload {
  secret: string
  otpauthUri: string
  qrPng: string
}

export interface OpsUserItem {
  id: string
  name: string
  email: string
  isAdmin: boolean
  disabled?: boolean
  twoFactorEnabled?: boolean
  createdAt: string
  machineCount: number
}

export interface OpsSecurityEvent {
  id: string
  userId: string
  email: string
  event: string
  success: boolean
  ip: string
  userAgent: string
  detail: string
  createdAt: string
}

export interface OpsReleaseCheck {
  currentVersion: string
  latestVersion: string
  tagName: string
  hasUpdate: boolean
  assetName: string
  publishedAt?: string
  releaseNotes?: string
  mirrorUsed?: string
}

declare global {
  interface Window {
    __VANTALOOM_HUB_MODE__?: string
  }
}

const OPS_TOKEN_KEY = "vtl_hub_ops_token"

export function isLocalOpsMode(): boolean {
  if (typeof window === "undefined") return false
  if (window.__VANTALOOM_HUB_MODE__ === "ops") return true
  const seg = window.location.pathname.replace(/^\/+|\/+$/g, "").split("/")[0]?.toLowerCase()
  return seg === "ops" || window.location.hash.replace(/^#\/?/, "").toLowerCase() === "ops"
}

function getOpsToken(): string {
  try {
    return window.sessionStorage.getItem(OPS_TOKEN_KEY) ?? ""
  } catch {
    return ""
  }
}

export function setOpsToken(tok: string | null) {
  try {
    if (tok) {
      window.sessionStorage.setItem(OPS_TOKEN_KEY, tok)
    } else {
      window.sessionStorage.removeItem(OPS_TOKEN_KEY)
    }
  } catch {
    // ignore storage errors
  }
}

export class OpsApiError extends Error {
  status: number
  code?: string
  constructor(message: string, status: number, code?: string) {
    super(message)
    this.name = "OpsApiError"
    this.status = status
    this.code = code
  }
}

async function opsFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? "GET").toUpperCase()
  const headers = new Headers(init.headers)
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json")
  }
  if (method !== "GET" && method !== "HEAD") {
    headers.set("X-Vantaloom-Ops", "1")
  }
  const tok = getOpsToken()
  if (tok && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${tok}`)
  }

  const resp = await fetch(path, {
    ...init,
    method,
    headers,
    credentials: "same-origin",
  })

  const text = await resp.text()
  let parsed: Record<string, unknown> = {}
  if (text.trim()) {
    try {
      parsed = JSON.parse(text) as Record<string, unknown>
    } catch {
      parsed = { error: text }
    }
  }

  if (!resp.ok) {
    const msg = typeof parsed.error === "string" && parsed.error ? parsed.error : `HTTP ${resp.status}`
    const code = typeof parsed.code === "string" ? parsed.code : undefined
    if (resp.status === 401) {
      setOpsToken(null)
    }
    throw new OpsApiError(msg, resp.status, code)
  }
  return parsed as T
}

export async function fetchOpsAuthStatus(): Promise<OpsAuthStatus> {
  return opsFetch<OpsAuthStatus>("/api/ops/auth/status")
}

export async function startOps2FASetup(): Promise<OpsSetupPayload> {
  return opsFetch<OpsSetupPayload>("/api/ops/auth/setup", { method: "POST", body: "{}" })
}

export async function verifyOps2FASetup(code: string): Promise<{
  authenticated: boolean
  sessionToken: string
  recoveryCodes: string[]
}> {
  const res = await opsFetch<{
    authenticated: boolean
    sessionToken: string
    recoveryCodes: string[]
  }>("/api/ops/auth/verify-setup", {
    method: "POST",
    body: JSON.stringify({ code }),
  })
  if (res.sessionToken) setOpsToken(res.sessionToken)
  return res
}

export async function loginOps2FA(code: string): Promise<{
  authenticated: boolean
  sessionToken: string
  recoveryRemaining: number
}> {
  const res = await opsFetch<{
    authenticated: boolean
    sessionToken: string
    recoveryRemaining: number
  }>("/api/ops/auth/login", {
    method: "POST",
    body: JSON.stringify({ code }),
  })
  if (res.sessionToken) setOpsToken(res.sessionToken)
  return res
}

export async function logoutOps(): Promise<void> {
  try {
    await opsFetch("/api/ops/auth/logout", { method: "POST", body: "{}" })
  } finally {
    setOpsToken(null)
  }
}

export async function fetchOpsOverview(): Promise<OpsOverview> {
  return opsFetch<OpsOverview>("/api/ops/overview")
}

export async function fetchOpsTraffic(): Promise<OpsTrafficSnapshot> {
  return opsFetch<OpsTrafficSnapshot>("/api/ops/traffic")
}

export async function updateOpsIngress(input: {
  publicUrl?: string
  directEnabled: boolean
  directPublicAddr: string
  directListenPort: number
  relayWssUrl: string
  cloudSpaceHost: string
  relayQuicAddr: string
  advertiseQuic: boolean
  stunAddrs: string
  allowedOrigins: string
}): Promise<{ publicUrl: string; ingress: OpsIngressInfo }> {
  return opsFetch<{ publicUrl: string; ingress: OpsIngressInfo }>("/api/ops/ingress", {
    method: "PUT",
    body: JSON.stringify(input),
  })
}

export async function updateOpsEdgeBridge(input: {
  mode: string
  jumpTarget: string
  basePort: number
  lanes: number
  knownHostLine: string
  privateKeyPem?: string
  clearPrivateKey?: boolean
}): Promise<OpsEdgeBridgeInfo> {
  const res = await opsFetch<{ edgeBridge: OpsEdgeBridgeInfo }>("/api/ops/edge-bridge", {
    method: "PUT",
    body: JSON.stringify(input),
  })
  return res.edgeBridge
}

export async function updateOpsSearch(input: {
  endpoint: string
  apiKey?: string
  clearKey?: boolean
}): Promise<OpsSearchInfo> {
  const res = await opsFetch<{ search: OpsSearchInfo }>("/api/ops/search", {
    method: "PUT",
    body: JSON.stringify(input),
  })
  return res.search
}

export async function testOpsSearch(input: {
  endpoint?: string
  apiKey?: string
}): Promise<{ ok: boolean; count: number; latencyMs: number }> {
  return opsFetch<{ ok: boolean; count: number; latencyMs: number }>("/api/ops/search/test", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export async function updateOpsListener(publicHost: string, publicPort: number): Promise<OpsListenerInfo> {
  const res = await opsFetch<{ listener: OpsListenerInfo }>("/api/ops/listener", {
    method: "PUT",
    body: JSON.stringify({ publicHost, publicPort }),
  })
  return res.listener
}

export async function updateOpsSettings(input: {
  publicUrl?: string
  verifyEmail?: boolean
  registrationOpen?: boolean
  mirrorUrl?: string
}): Promise<void> {
  await opsFetch("/api/ops/settings", {
    method: "PUT",
    body: JSON.stringify(input),
  })
}

export async function updateOpsSMTP(input: {
  enabled: boolean
  host: string
  port: number
  username: string
  password?: string
  clearPassword?: boolean
  from: string
  fromName: string
  tlsMode: string
  dailyMailLimit: number
  allowedDomains: string
}): Promise<OpsSMTPInfo> {
  const res = await opsFetch<{ smtp: OpsSMTPInfo }>("/api/ops/smtp", {
    method: "PUT",
    body: JSON.stringify(input),
  })
  return res.smtp
}

export async function testOpsSMTP(input: {
  to: string
  host: string
  port: number
  username: string
  password?: string
  from: string
  fromName: string
  tlsMode: string
}): Promise<{ ok: boolean; to: string; latencyMs: number }> {
  return opsFetch<{ ok: boolean; to: string; latencyMs: number }>("/api/ops/smtp/test", {
    method: "POST",
    body: JSON.stringify(input),
  })
}

export async function updateOpsNpmMirror(input: {
  enabled: boolean
  intervalMinutes: number
  upstreamSource: string
  platforms: string[]
  retainVersions: number
}): Promise<OpsNpmMirrorStatus> {
  const res = await opsFetch<{ npmMirror: OpsNpmMirrorStatus }>("/api/ops/npm-mirror", {
    method: "PUT",
    body: JSON.stringify(input),
  })
  return res.npmMirror
}

export async function triggerOpsNpmMirrorSync(): Promise<OpsNpmMirrorStatus> {
  const res = await opsFetch<{ npmMirror: OpsNpmMirrorStatus }>("/api/ops/npm-mirror/sync", {
    method: "POST",
    body: "{}",
  })
  return res.npmMirror
}

export async function clearOpsNpmMirrorCache(): Promise<OpsNpmMirrorStatus> {
  const res = await opsFetch<{ npmMirror: OpsNpmMirrorStatus }>("/api/ops/npm-mirror/cache", {
    method: "DELETE",
  })
  return res.npmMirror
}

export async function fetchOpsLogs(lines = 200): Promise<{ lines: string[]; logFilePath: string }> {
  return opsFetch<{ lines: string[]; logFilePath: string }>(`/api/ops/logs?lines=${lines}`)
}

export async function fetchOpsSecurityLogs(
  onlyFailed = false,
  category: "all" | "anomaly" | "auth" = "all",
): Promise<OpsSecurityEvent[]> {
  const res = await opsFetch<{ events: OpsSecurityEvent[] }>(
    `/api/ops/security-logs?onlyFailed=${onlyFailed ? "true" : "false"}&category=${encodeURIComponent(category)}`,
  )
  return res.events ?? []
}

export async function revokeAllHubTokens(): Promise<{ globalTokenVersion: number }> {
  return opsFetch<{ globalTokenVersion: number }>("/api/ops/security/revoke-all", {
    method: "POST",
    body: "{}",
  })
}

export async function fetchOpsUsers(): Promise<OpsUserItem[]> {
  const res = await opsFetch<{ users: OpsUserItem[] }>("/api/ops/users")
  return res.users ?? []
}

export async function opsSetUserAdmin(userId: string, isAdmin: boolean): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}/admin`, {
    method: "PUT",
    body: JSON.stringify({ isAdmin }),
  })
}

export async function opsSetUserDisabled(userId: string, disabled: boolean): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}/disabled`, {
    method: "PUT",
    body: JSON.stringify({ disabled }),
  })
}

export async function opsResetUserPassword(userId: string, newPassword: string): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}/password`, {
    method: "POST",
    body: JSON.stringify({ newPassword }),
  })
}

export async function opsResetUser2FA(userId: string): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}/2fa-reset`, {
    method: "POST",
    body: "{}",
  })
}

export async function opsRevokeUserSessions(userId: string): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}/revoke-sessions`, {
    method: "POST",
    body: "{}",
  })
}

export async function opsDeleteUser(userId: string): Promise<void> {
  await opsFetch(`/api/ops/users/${encodeURIComponent(userId)}`, {
    method: "DELETE",
  })
}

export async function checkOpsUpdate(mirror = ""): Promise<OpsReleaseCheck> {
  const qs = mirror ? `?mirror=${encodeURIComponent(mirror)}` : ""
  return opsFetch<OpsReleaseCheck>(`/api/ops/update/check${qs}`)
}

export async function applyOpsUpdate(mirror = ""): Promise<{
  status: string
  targetVersion?: string
}> {
  return opsFetch<{ status: string; targetVersion?: string }>("/api/ops/update/apply", {
    method: "POST",
    body: JSON.stringify({ mirror }),
  })
}
