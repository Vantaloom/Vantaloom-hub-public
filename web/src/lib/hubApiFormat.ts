import type { Machine } from "./hubApiTypes"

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

export function microToUsd(micro: number | null | undefined): string {
  if (typeof micro !== "number" || !Number.isFinite(micro)) return "$0.00"
  const usd = micro / 1_000_000
  const abs = Math.abs(usd)
  if (abs >= 100) return `$${usd.toFixed(0)}`
  if (abs > 0 && abs < 0.01) return `$${usd.toFixed(4)}`
  return `$${usd.toFixed(2)}`
}

export function formatSafeDate(iso: string | null | undefined, locale: "en" | "zh"): string {
  if (!iso) return "—"
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "—"
  return d.toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")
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
    network: "访问网络",
    filesystem: "访问文件",
    process: "启动程序",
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
    filesystem: "File access",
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
      active: ns.direct?.active ?? 0,
      available: Boolean(ns.direct?.available),
      reason: ns.direct?.reason,
    },
    {
      key: "p2p",
      label: "P2P",
      active: ns.p2p?.active ?? 0,
      available: Boolean(ns.p2p?.available),
      reason: ns.p2p?.reason,
    },
    {
      key: "relay",
      label: locale === "zh" ? "中继" : "Relay",
      active: ns.relay?.active ?? 0,
      available: Boolean(ns.relay?.available),
      reason: ns.relay?.reason,
    },
  ]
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
