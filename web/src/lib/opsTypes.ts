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
  effectiveWssUrl: string
  stunAddrs: string
  allowedOrigins: string
  directSpki: string
  directKeyFile: string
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
