import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Activity,
  AlertTriangle,
  ArrowDownLeft,
  ArrowUpRight,
  Check,
  ChevronDown,
  Copy,
  Database,
  DownloadCloud,
  FileText,
  Globe,
  KeyRound,
  Lock,
  LogOut,
  Mail,
  Network,
  Package,
  Radio,
  RefreshCw,
  Route,
  Search,
  Send,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  SlidersHorizontal,
  Trash2,
  UserCheck,
  UserX,
  Zap,
} from "lucide-react"

import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismConfirmDialog,
  PrismModal,
  PrismSelect,
  PrismSwitch,
  VTL_PALETTE,
} from "../components/prism/PrismPrimitives"
import { formatDataVolume, renderTotpQrDataUrl } from "../lib/hubApi"
import {
  applyOpsUpdate,
  checkOpsUpdate,
  clearOpsNpmMirrorCache,
  fetchOpsAuthStatus,
  fetchOpsLogs,
  fetchOpsOverview,
  fetchOpsSecurityLogs,
  fetchOpsTraffic,
  fetchOpsUsers,
  loginOps2FA,
  logoutOps,
  opsDeleteUser,
  opsResetUser2FA,
  opsResetUserPassword,
  opsRevokeUserSessions,
  opsSetUserAdmin,
  opsSetUserDisabled,
  revokeAllHubTokens,
  startOps2FASetup,
  testOpsSearch,
  testOpsSMTP,
  triggerOpsNpmMirrorSync,
  updateOpsEdgeBridge,
  updateOpsIngress,
  updateOpsListener,
  updateOpsNpmMirror,
  updateOpsSearch,
  updateOpsSettings,
  updateOpsSMTP,
  verifyOps2FASetup,
  type OpsOverview,
  type OpsReleaseCheck,
  type OpsSecurityEvent,
  type OpsSetupPayload,
  type OpsTrafficSnapshot,
  type OpsUserItem,
} from "../lib/opsApi"

type OpsTab = "ingress" | "monitor" | "services" | "rescue"
type AuditCategory = "all" | "anomaly" | "auth"

function formatUptime(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d}天 ${h}小时 ${m}分`
  if (h > 0) return `${h}小时 ${m}分`
  return `${m}分 ${s % 60}秒`
}

function formatBytesText(bytes: number): string {
  const v = formatDataVolume(bytes)
  return `${v.value} ${v.unit}`
}

function formatRateText(bps: number): string {
  const n = Math.max(0, Number(bps) || 0)
  if (n < 1024) return `${Math.round(n)} B/s`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB/s`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(2)} MB/s`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB/s`
}

function formatTimeShort(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso || "—"
  const mo = String(d.getMonth() + 1).padStart(2, "0")
  const da = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  const ss = String(d.getSeconds()).padStart(2, "0")
  return `${mo}-${da} ${hh}:${mi}:${ss}`
}

const AUDIT_EVENT_LABELS: Record<string, string> = {
  net_relay_invalid_token: "中继无效令牌拦截",
  net_relay_missing_token: "中继缺失令牌拦截",
  net_relay_unauthorized_machine: "中继冒用机器拦截",
  net_relay_token_mismatch: "机器令牌身份不符",
  net_relay_isolated_blocked: "隔离机器跨连阻断",
  net_relay_capacity: "中继并发触顶拒绝",
  net_relay_accept_timeout: "中继电路配对超时",
  net_edge_lane_down: "香港边缘车道中断",
  net_edge_ssh_exit: "边缘 SSH 车道退避重连",
  net_edge_ssh_start_failed: "边缘 SSH 进程启动失败",
  net_cloudspace_csrf_blocked: "云空间跨站请求拦截",
  net_official_upstream_error: "官方模型上游异常",
  login_ok: "账号密码登录",
  login_failed: "登录凭据错误",
  login_locked: "登录风控锁定",
  ops_2fa_initialized: "初始化本机 2FA",
  ops_login_ok: "解锁本机运维台",
  ops_login_failed: "运维台 2FA 错误",
  ops_listener_rebound: "热切换对外监听",
  ops_ingress_updated: "更新多源连入配置",
  ops_edge_bridge_updated: "更新香港边缘隧道",
  ops_search_updated: "更新搜索网关上游",
  ops_smtp_updated: "更新内置 SMTP",
  ops_smtp_test: "发送测试邮件",
  ops_npm_mirror_updated: "更新 npm 镜像设置",
  ops_global_revoke: "全站会话应急吊销",
  ops_user_admin_changed: "变更管理员权限",
  ops_user_disabled_changed: "变更账号封禁状态",
  ops_user_password_reset: "强制重置账号密码",
  ops_user_2fa_reset: "强制清除账号 2FA",
  ops_user_revoked: "踢出账号全部会话",
  ops_user_deleted: "永久删除账号",
}

function formatAuditEventLabel(code: string): string {
  return AUDIT_EVENT_LABELS[code] || code
}

const MIRROR_OPTIONS = [
  { value: "", label: "自动（GitHub 直连优先 + 国内镜像回退）" },
  { value: "https://ghfast.top/", label: "国内加速镜像 A (ghfast.top)" },
  { value: "https://gh-proxy.com/", label: "国内加速镜像 B (gh-proxy.com)" },
]

const SMTP_TLS_OPTIONS = [
  { value: "auto", label: "自动识别 (465 直连 TLS / 其余 STARTTLS)" },
  { value: "tls", label: "强制隐式 TLS (推荐 465 端口)" },
  { value: "starttls", label: "强制 STARTTLS (推荐 587 端口)" },
]

const NPM_INTERVAL_OPTIONS = [
  { value: "15", label: "每 15 分钟检查" },
  { value: "30", label: "每 30 分钟检查（默认推荐）" },
  { value: "60", label: "每 1 小时检查" },
  { value: "360", label: "每 6 小时检查" },
  { value: "1440", label: "每 24 小时检查" },
]

const NPM_SOURCE_OPTIONS = [
  { value: "auto", label: "智能加速（npmjs 强校验 + 国内镜像拉取）" },
  { value: "npmjs", label: "仅 npmjs.org 官方源" },
  { value: "npmmirror", label: "仅 npmmirror 国内镜像" },
]

const NPM_PLATFORM_ITEMS = [
  { id: "win32-x64", label: "Windows x64" },
  { id: "darwin-arm64", label: "macOS Apple Silicon" },
  { id: "linux-x64", label: "Linux x64" },
] as const

const EDGE_MODE_ITEMS = [
  { id: "off", label: "关闭" },
  { id: "probe", label: "外部隧道探活监控" },
  { id: "managed", label: "Hub 内置多车道守护" },
] as const

export function LocalOpsPage() {
  const [bootLoading, setBootLoading] = useState(true)
  const [initialized, setInitialized] = useState(false)
  const [authenticated, setAuthenticated] = useState(false)
  const [version, setVersion] = useState("0.25.0")

  // 2FA Setup / Login state
  const [setupData, setSetupData] = useState<OpsSetupPayload | null>(null)
  const [qrImgSrc, setQrImgSrc] = useState("")
  const [codeInput, setCodeInput] = useState("")
  const [authBusy, setAuthBusy] = useState(false)
  const [authErr, setAuthErr] = useState<string | null>(null)
  const [copiedSecret, setCopiedSecret] = useState(false)
  const [recoveryModalCodes, setRecoveryModalCodes] = useState<string[] | null>(null)
  const [copiedRecovery, setCopiedRecovery] = useState(false)

  // Authenticated Ops Console state
  const [activeTab, setActiveTab] = useState<OpsTab>("ingress")
  const [overview, setOverview] = useState<OpsOverview | null>(null)
  const [trafficLive, setTrafficLive] = useState<OpsTrafficSnapshot | null>(null)
  const [toast, setToast] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  // Tab 1: Listener, Multi-Origin Ingress & Hong Kong Edge Bridge
  const [hostDraft, setHostDraft] = useState("0.0.0.0")
  const [portDraft, setPortDraft] = useState("6050")
  const [rebindBusy, setRebindBusy] = useState(false)

  const [publicUrlDraft, setPublicUrlDraft] = useState("")
  const [directEnabled, setDirectEnabled] = useState(false)
  const [directPublicAddr, setDirectPublicAddr] = useState("")
  const [directListenPort, setDirectListenPort] = useState("")
  const [relayWssUrl, setRelayWssUrl] = useState("")
  const [cloudSpaceHost, setCloudSpaceHost] = useState("")
  const [relayQuicAddr, setRelayQuicAddr] = useState("")
  const [advertiseQuic, setAdvertiseQuic] = useState(false)
  const [stunAddrs, setStunAddrs] = useState(
    "stun.miwifi.com:3478, stun.cloudflare.com:3478, stun.chat.bilibili.com:3478",
  )
  const [allowedOrigins, setAllowedOrigins] = useState("")
  const [ingressAdvancedOpen, setIngressAdvancedOpen] = useState(false)
  const [ingressBusy, setIngressBusy] = useState(false)
  const [copiedSpki, setCopiedSpki] = useState(false)

  const [edgeMode, setEdgeMode] = useState<"off" | "probe" | "managed">("off")
  const [edgeJumpTarget, setEdgeJumpTarget] = useState("")
  const [edgeBasePort, setEdgeBasePort] = useState("17850")
  const [edgeLanes, setEdgeLanes] = useState("4")
  const [edgeKnownHost, setEdgeKnownHost] = useState("")
  const [edgePrivateKey, setEdgePrivateKey] = useState("")
  const [edgeBusy, setEdgeBusy] = useState(false)
  const [copiedCfCmd, setCopiedCfCmd] = useState(false)

  // Tab 2: Live Channel Traffic Monitor & Audit Logs
  const [logMode, setLogMode] = useState<"security" | "runtime">("security")
  const [secCategory, setSecCategory] = useState<AuditCategory>("anomaly")
  const [onlyFailedSec, setOnlyFailedSec] = useState(false)
  const [secEvents, setSecEvents] = useState<OpsSecurityEvent[]>([])
  const [runtimeLines, setRuntimeLines] = useState<string[]>([])
  const [logsBusy, setLogsBusy] = useState(false)
  const [confirmGlobalRevoke, setConfirmGlobalRevoke] = useState(false)
  const [globalRevokeBusy, setGlobalRevokeBusy] = useState(false)

  // Tab 3: Registration, SMTP, Search Gateway, npm Mirror & Self-Update
  const [regOpenDraft, setRegOpenDraft] = useState(true)
  const [verifyEmailDraft, setVerifyEmailDraft] = useState(false)
  const [mirrorDraft, setMirrorDraft] = useState("")
  const [settingsBusy, setSettingsBusy] = useState(false)

  const [smtpEnabled, setSmtpEnabled] = useState(false)
  const [smtpExpanded, setSmtpExpanded] = useState(false)
  const [smtpAdvancedOpen, setSmtpAdvancedOpen] = useState(false)
  const [smtpHost, setSmtpHost] = useState("")
  const [smtpPort, setSmtpPort] = useState("465")
  const [smtpTlsMode, setSmtpTlsMode] = useState("auto")
  const [smtpUsername, setSmtpUsername] = useState("")
  const [smtpPassword, setSmtpPassword] = useState("")
  const [smtpFrom, setSmtpFrom] = useState("")
  const [smtpFromName, setSmtpFromName] = useState("Vantaloom")
  const [smtpDailyLimit, setSmtpDailyLimit] = useState("300")
  const [smtpAllowedDomains, setSmtpAllowedDomains] = useState("")
  const [smtpSaveBusy, setSmtpSaveBusy] = useState(false)
  const [smtpTestModalOpen, setSmtpTestModalOpen] = useState(false)
  const [smtpTestTo, setSmtpTestTo] = useState("")
  const [smtpTestBusy, setSmtpTestBusy] = useState(false)

  const [searchEndpoint, setSearchEndpoint] = useState("https://grok.2capi.com/v1/search")
  const [searchApiKey, setSearchApiKey] = useState("")
  const [searchSaveBusy, setSearchSaveBusy] = useState(false)
  const [searchTestBusy, setSearchTestBusy] = useState(false)

  const [npmEnabled, setNpmEnabled] = useState(false)
  const [npmInterval, setNpmInterval] = useState("30")
  const [npmSource, setNpmSource] = useState("auto")
  const [npmPlatforms, setNpmPlatforms] = useState<string[]>([
    "win32-x64",
    "darwin-arm64",
    "linux-x64",
  ])
  const [npmSaveBusy, setNpmSaveBusy] = useState(false)
  const [npmSyncTriggerBusy, setNpmSyncTriggerBusy] = useState(false)
  const [confirmClearNpmCache, setConfirmClearNpmCache] = useState(false)
  const [npmClearBusy, setNpmClearBusy] = useState(false)

  const [releaseCheck, setReleaseCheck] = useState<OpsReleaseCheck | null>(null)
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [applyingUpdate, setApplyingUpdate] = useState(false)

  // Tab 4: Emergency Account Rescue
  const [users, setUsers] = useState<OpsUserItem[]>([])
  const [userSearch, setUserSearch] = useState("")
  const [userFilter, setUserFilter] = useState<"all" | "admin" | "disabled">("all")
  const [expandedUserId, setExpandedUserId] = useState<string | null>(null)
  const [userActionBusy, setUserActionBusy] = useState<string | null>(null)

  const [pwTargetUser, setPwTargetUser] = useState<OpsUserItem | null>(null)
  const [newPasswordInput, setNewPasswordInput] = useState("")
  const [confirmDeleteTarget, setConfirmDeleteTarget] = useState<OpsUserItem | null>(null)
  const [confirmReset2FATarget, setConfirmReset2FATarget] = useState<OpsUserItem | null>(null)
  const [confirmRevokeTarget, setConfirmRevokeTarget] = useState<OpsUserItem | null>(null)
  const [confirmAdminToggle, setConfirmAdminToggle] = useState<{
    user: OpsUserItem
    nextAdmin: boolean
  } | null>(null)

  const showToast = useCallback((tone: "ok" | "err", text: string) => {
    setToast({ tone, text })
  }, [])

  useEffect(() => {
    if (!toast) return
    const timer = window.setTimeout(() => setToast(null), 4200)
    return () => window.clearTimeout(timer)
  }, [toast])

  const hydrateDraftsFromOverview = useCallback((ov: OpsOverview) => {
    setHostDraft(ov.listener.publicHost || "0.0.0.0")
    setPortDraft(String(ov.listener.publicPort || 6050))
    setRegOpenDraft(ov.settings.registrationOpen)
    setVerifyEmailDraft(ov.settings.verifyEmail)
    setPublicUrlDraft(ov.settings.publicUrl || "")
    setMirrorDraft(ov.settings.mirrorUrl || "")

    if (ov.ingress) {
      setDirectEnabled(Boolean(ov.ingress.directEnabled))
      setDirectPublicAddr(ov.ingress.directPublicAddr || "")
      setDirectListenPort(ov.ingress.directListenPort > 0 ? String(ov.ingress.directListenPort) : "")
      setRelayWssUrl(ov.ingress.relayWssUrl || "")
      setCloudSpaceHost(ov.ingress.cloudSpaceHost || "")
      setRelayQuicAddr(ov.ingress.relayQuicAddr || "")
      setAdvertiseQuic(Boolean(ov.ingress.advertiseQuic))
      setStunAddrs(
        ov.ingress.stunAddrs ||
          "stun.miwifi.com:3478, stun.cloudflare.com:3478, stun.chat.bilibili.com:3478",
      )
      setAllowedOrigins(ov.ingress.allowedOrigins || "")
    }

    if (ov.edgeBridge) {
      const m = ov.edgeBridge.mode
      setEdgeMode(m === "probe" || m === "managed" ? m : "off")
      setEdgeJumpTarget(ov.edgeBridge.jumpTarget || "")
      setEdgeBasePort(String(ov.edgeBridge.basePort || 17850))
      setEdgeLanes(String(ov.edgeBridge.lanes || 4))
      setEdgeKnownHost(ov.edgeBridge.knownHostLine || "")
      setEdgePrivateKey("")
    }

    if (ov.search) {
      setSearchEndpoint(ov.search.endpoint || "https://grok.2capi.com/v1/search")
      setSearchApiKey("")
    }

    if (ov.smtp) {
      setSmtpEnabled(ov.smtp.enabled)
      setSmtpExpanded(ov.smtp.enabled || Boolean(ov.smtp.host))
      setSmtpHost(ov.smtp.host || "")
      setSmtpPort(String(ov.smtp.port || 465))
      setSmtpTlsMode(ov.smtp.tlsMode || "auto")
      setSmtpUsername(ov.smtp.username || "")
      setSmtpPassword("")
      setSmtpFrom(ov.smtp.from || "")
      setSmtpFromName(ov.smtp.fromName || "Vantaloom")
      setSmtpDailyLimit(String(ov.smtp.dailyMailLimit || 300))
      setSmtpAllowedDomains(ov.smtp.allowedDomains || "")
    }

    if (ov.npmMirror) {
      setNpmEnabled(ov.npmMirror.enabled)
      setNpmInterval(String(ov.npmMirror.intervalMinutes || 30))
      setNpmSource(ov.npmMirror.upstreamSource || "auto")
      setNpmPlatforms(
        ov.npmMirror.platforms?.length
          ? ov.npmMirror.platforms
          : ["win32-x64", "darwin-arm64", "linux-x64"],
      )
    }
  }, [])

  const loadConsoleData = useCallback(
    async (hydrateForm = false) => {
      const [ov, usr, sec, runLogs] = await Promise.all([
        fetchOpsOverview(),
        fetchOpsUsers(),
        fetchOpsSecurityLogs(false, "anomaly"),
        fetchOpsLogs(200),
      ])
      setOverview(ov)
      if (ov.traffic) setTrafficLive(ov.traffic)
      setUsers(usr)
      setSecEvents(sec)
      setRuntimeLines(runLogs.lines)
      if (hydrateForm) {
        hydrateDraftsFromOverview(ov)
      }
    },
    [hydrateDraftsFromOverview],
  )

  const bootstrap = useCallback(async () => {
    setBootLoading(true)
    setAuthErr(null)
    try {
      const st = await fetchOpsAuthStatus()
      setInitialized(st.initialized)
      setAuthenticated(st.authenticated)
      if (st.version) setVersion(st.version)

      if (!st.initialized) {
        const s = await startOps2FASetup()
        setSetupData(s)
        if (s.qrPng) {
          setQrImgSrc(s.qrPng)
        } else if (s.otpauthUri) {
          setQrImgSrc(await renderTotpQrDataUrl(s.otpauthUri))
        }
      } else if (st.authenticated) {
        await loadConsoleData(true)
      }
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "连接本机运维服务失败")
    } finally {
      setBootLoading(false)
    }
  }, [loadConsoleData])

  useEffect(() => {
    void bootstrap()
  }, [bootstrap])

  // npm 镜像拉取进度轮询
  useEffect(() => {
    if (!authenticated || !overview?.npmMirror?.syncing) return
    const timer = window.setInterval(() => {
      void fetchOpsOverview()
        .then((ov) => {
          setOverview(ov)
          if (ov.traffic) setTrafficLive(ov.traffic)
        })
        .catch(() => {})
    }, 2200)
    return () => window.clearInterval(timer)
  }, [authenticated, overview?.npmMirror?.syncing])

  const refreshMonitorAndLogs = useCallback(
    async (silent = false) => {
      if (!silent) setLogsBusy(true)
      try {
        const [tr, sec, runLogs] = await Promise.all([
          fetchOpsTraffic(),
          fetchOpsSecurityLogs(onlyFailedSec, secCategory),
          logMode === "runtime" ? fetchOpsLogs(200) : Promise.resolve(null),
        ])
        setTrafficLive(tr)
        setSecEvents(sec)
        if (runLogs) setRuntimeLines(runLogs.lines)
      } catch (err) {
        if (!silent) {
          showToast("err", err instanceof Error ? err.message : "刷新监控与审计数据失败")
        }
      } finally {
        if (!silent) setLogsBusy(false)
      }
    },
    [onlyFailedSec, secCategory, logMode, showToast],
  )

  // 停留在「渠道流量与审计」标签时每 2.5s 平滑刷新实时速率与异常条目
  useEffect(() => {
    if (!authenticated || activeTab !== "monitor") return
    void refreshMonitorAndLogs(false)
    const timer = window.setInterval(() => {
      void refreshMonitorAndLogs(true)
    }, 2500)
    return () => window.clearInterval(timer)
  }, [authenticated, activeTab, refreshMonitorAndLogs])

  // 停留在「监听与多源接入」且开启了边缘隧道探活/守护时，每 4s 刷新车道状态
  useEffect(() => {
    if (!authenticated || activeTab !== "ingress" || edgeMode === "off") return
    const timer = window.setInterval(() => {
      void fetchOpsOverview()
        .then((ov) => {
          setOverview(ov)
          if (ov.traffic) setTrafficLive(ov.traffic)
        })
        .catch(() => {})
    }, 4000)
    return () => window.clearInterval(timer)
  }, [authenticated, activeTab, edgeMode])

  useEffect(() => {
    if (!authenticated || activeTab !== "rescue") return
    void Promise.all([fetchOpsUsers(), fetchOpsOverview()])
      .then(([usr, ov]) => {
        setUsers(usr)
        setOverview(ov)
      })
      .catch(() => {})
  }, [authenticated, activeTab])

  // ── 2FA Setup & Login Handlers ──
  const handleVerifySetup = async (e: FormEvent) => {
    e.preventDefault()
    if (!codeInput.trim()) return
    setAuthBusy(true)
    setAuthErr(null)
    try {
      const res = await verifyOps2FASetup(codeInput.trim())
      setInitialized(true)
      setAuthenticated(true)
      setCodeInput("")
      setRecoveryModalCodes(res.recoveryCodes)
      await loadConsoleData(true)
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "验证码校验失败")
    } finally {
      setAuthBusy(false)
    }
  }

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault()
    if (!codeInput.trim()) return
    setAuthBusy(true)
    setAuthErr(null)
    try {
      await loginOps2FA(codeInput.trim())
      setAuthenticated(true)
      setCodeInput("")
      await loadConsoleData(true)
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "2FA 验证失败")
    } finally {
      setAuthBusy(false)
    }
  }

  const handleLogout = async () => {
    await logoutOps()
    setAuthenticated(false)
    setOverview(null)
    setTrafficLive(null)
    setCodeInput("")
  }

  // ── Tab 1: Listener, Ingress & Edge Bridge Handlers ──
  const handleApplyListener = async (e: FormEvent) => {
    e.preventDefault()
    const parsedPort = Number.parseInt(portDraft.trim(), 10)
    if (!Number.isFinite(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
      showToast("err", "请输入 1 到 65535 之间的有效端口号")
      return
    }
    setRebindBusy(true)
    try {
      const snap = await updateOpsListener(hostDraft, parsedPort)
      const ov = await fetchOpsOverview()
      setOverview(ov)
      setHostDraft(snap.publicHost)
      setPortDraft(String(snap.publicPort))
      showToast("ok", `对外监听已立即切换至 ${snap.publicAddr}`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "切换监听端口失败")
    } finally {
      setRebindBusy(false)
    }
  }

  const handleSaveIngress = async (e: FormEvent) => {
    e.preventDefault()
    const listenPortNum = Number.parseInt(directListenPort.trim(), 10) || 0
    setIngressBusy(true)
    try {
      await updateOpsIngress({
        publicUrl: publicUrlDraft.trim(),
        directEnabled,
        directPublicAddr: directPublicAddr.trim(),
        directListenPort: listenPortNum,
        relayWssUrl: relayWssUrl.trim(),
        cloudSpaceHost: cloudSpaceHost.trim(),
        relayQuicAddr: relayQuicAddr.trim(),
        advertiseQuic,
        stunAddrs: stunAddrs.trim(),
        allowedOrigins: allowedOrigins.trim(),
      })
      const ov = await fetchOpsOverview()
      setOverview(ov)
      if (ov.traffic) setTrafficLive(ov.traffic)
      showToast("ok", "多源连入与中继网络配置已保存并热生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存多源连入配置失败")
    } finally {
      setIngressBusy(false)
    }
  }

  const handleSaveEdgeBridge = async (e?: FormEvent, nextModeOverride?: "off" | "probe" | "managed") => {
    e?.preventDefault()
    const targetMode = nextModeOverride ?? edgeMode
    const baseNum = Number.parseInt(edgeBasePort.trim(), 10) || 17850
    const lanesNum = Number.parseInt(edgeLanes.trim(), 10) || 4
    setEdgeBusy(true)
    try {
      await updateOpsEdgeBridge({
        mode: targetMode,
        jumpTarget: edgeJumpTarget.trim(),
        basePort: baseNum,
        lanes: lanesNum,
        knownHostLine: edgeKnownHost.trim(),
        privateKeyPem: edgePrivateKey.trim() || undefined,
      })
      setEdgeMode(targetMode)
      setEdgePrivateKey("")
      const ov = await fetchOpsOverview()
      setOverview(ov)
      if (ov.traffic) setTrafficLive(ov.traffic)
      showToast(
        "ok",
        targetMode === "off"
          ? "已关闭边缘隧道监控与守护"
          : targetMode === "probe"
            ? "已切换至外部香港边缘隧道探活监控"
            : "已启动 Hub 内置多车道 SSH 边缘守护",
      )
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存边缘隧道配置失败")
    } finally {
      setEdgeBusy(false)
    }
  }

  // ── Tab 3: Registration, SMTP, Search, npm Mirror & Update Handlers ──
  const handleSaveSettings = async (e: FormEvent) => {
    e.preventDefault()
    setSettingsBusy(true)
    try {
      await updateOpsSettings({
        registrationOpen: regOpenDraft,
        verifyEmail: verifyEmailDraft,
        mirrorUrl: mirrorDraft,
      })
      const ov = await fetchOpsOverview()
      setOverview(ov)
      showToast("ok", "账号注册策略已保存并生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存设置失败")
    } finally {
      setSettingsBusy(false)
    }
  }

  const handleSaveSMTP = async (e?: FormEvent, nextEnabledOverride?: boolean) => {
    e?.preventDefault()
    const targetEnabled = nextEnabledOverride ?? smtpEnabled
    const portNum = Number.parseInt(smtpPort.trim(), 10) || 465
    const dailyNum = Number.parseInt(smtpDailyLimit.trim(), 10) || 300
    setSmtpSaveBusy(true)
    try {
      await updateOpsSMTP({
        enabled: targetEnabled,
        host: smtpHost.trim(),
        port: portNum,
        username: smtpUsername.trim(),
        password: smtpPassword.trim() || undefined,
        from: smtpFrom.trim(),
        fromName: smtpFromName.trim() || "Vantaloom",
        tlsMode: smtpTlsMode,
        dailyMailLimit: dailyNum,
        allowedDomains: smtpAllowedDomains.trim(),
      })
      setSmtpPassword("")
      const ov = await fetchOpsOverview()
      setOverview(ov)
      setSmtpEnabled(ov.smtp.enabled)
      showToast("ok", ov.smtp.enabled ? "内置 SMTP 发信服务已保存并立即生效" : "已关闭内置 SMTP 发信")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存 SMTP 配置失败")
    } finally {
      setSmtpSaveBusy(false)
    }
  }

  const handleSendTestMail = async (e: FormEvent) => {
    e.preventDefault()
    if (!smtpTestTo.trim()) return
    const portNum = Number.parseInt(smtpPort.trim(), 10) || 465
    setSmtpTestBusy(true)
    try {
      const res = await testOpsSMTP({
        to: smtpTestTo.trim(),
        host: smtpHost.trim(),
        port: portNum,
        username: smtpUsername.trim(),
        password: smtpPassword.trim() || undefined,
        from: smtpFrom.trim(),
        fromName: smtpFromName.trim() || "Vantaloom",
        tlsMode: smtpTlsMode,
      })
      setSmtpTestModalOpen(false)
      showToast("ok", `测试邮件已成功投递至 ${res.to}（耗时 ${res.latencyMs}ms）`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "测试发信失败")
    } finally {
      setSmtpTestBusy(false)
    }
  }

  const handleSaveSearch = async (e: FormEvent) => {
    e.preventDefault()
    setSearchSaveBusy(true)
    try {
      await updateOpsSearch({
        endpoint: searchEndpoint.trim(),
        apiKey: searchApiKey.trim() || undefined,
      })
      setSearchApiKey("")
      const ov = await fetchOpsOverview()
      setOverview(ov)
      showToast("ok", "计量搜索网关上游与密钥已保存并热生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存搜索网关失败")
    } finally {
      setSearchSaveBusy(false)
    }
  }

  const handleProbeSearch = async () => {
    setSearchTestBusy(true)
    try {
      const res = await testOpsSearch({
        endpoint: searchEndpoint.trim(),
        apiKey: searchApiKey.trim() || undefined,
      })
      showToast("ok", `搜索网关连通正常：返回 ${res.count} 条结果（耗时 ${res.latencyMs}ms）`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "搜索连通性测试失败")
    } finally {
      setSearchTestBusy(false)
    }
  }

  const saveNpmMirrorConfig = async (nextEnabled: boolean) => {
    const intervalNum = Number.parseInt(npmInterval, 10) || 30
    const platforms = npmPlatforms.length > 0 ? npmPlatforms : ["win32-x64", "darwin-arm64", "linux-x64"]
    setNpmSaveBusy(true)
    try {
      await updateOpsNpmMirror({
        enabled: nextEnabled,
        intervalMinutes: intervalNum,
        upstreamSource: npmSource,
        platforms,
        retainVersions: 1,
      })
      setNpmEnabled(nextEnabled)
      const ov = await fetchOpsOverview()
      setOverview(ov)
      showToast(
        "ok",
        nextEnabled
          ? "已开启 Vantaloom 更新包定时镜像（后台将自动检测并拉取最新版）"
          : "已关闭 Vantaloom 更新包镜像分发",
      )
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存镜像配置失败")
    } finally {
      setNpmSaveBusy(false)
    }
  }

  const handleTriggerNpmSync = async () => {
    setNpmSyncTriggerBusy(true)
    try {
      await triggerOpsNpmMirrorSync()
      const ov = await fetchOpsOverview()
      setOverview(ov)
      showToast("ok", "已在后台触发 Vantaloom npm 更新包检测与拉取")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "触发拉取失败")
    } finally {
      setNpmSyncTriggerBusy(false)
    }
  }

  const handleConfirmClearNpm = async () => {
    setNpmClearBusy(true)
    try {
      await clearOpsNpmMirrorCache()
      setConfirmClearNpmCache(false)
      const ov = await fetchOpsOverview()
      setOverview(ov)
      showToast("ok", "已清空本地缓存的 Vantaloom npm 安装包")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "清理缓存失败")
    } finally {
      setNpmClearBusy(false)
    }
  }

  const toggleNpmPlatform = (id: string) => {
    setNpmPlatforms((prev) => {
      if (prev.includes(id)) {
        return prev.length > 1 ? prev.filter((p) => p !== id) : prev
      }
      return [...prev, id]
    })
  }

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true)
    try {
      const res = await checkOpsUpdate(mirrorDraft)
      setReleaseCheck(res)
      if (!res.hasUpdate) {
        showToast("ok", `当前已是最新版本 v${res.currentVersion}`)
      }
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "检查更新失败")
    } finally {
      setCheckingUpdate(false)
    }
  }

  const handleApplyUpdate = async () => {
    setApplyingUpdate(true)
    try {
      const res = await applyOpsUpdate(mirrorDraft)
      if (res.status === "already_latest") {
        showToast("ok", "当前已是最新版本")
      } else {
        showToast("ok", `已校验并替换至 v${res.targetVersion ?? ""}，服务正在自动重启…`)
        window.setTimeout(() => window.location.reload(), 2600)
      }
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "执行更新失败")
    } finally {
      setApplyingUpdate(false)
    }
  }

  // ── Global Revoke & Account Rescue Handlers ──
  const handleGlobalRevoke = async () => {
    setGlobalRevokeBusy(true)
    try {
      const res = await revokeAllHubTokens()
      setConfirmGlobalRevoke(false)
      await loadConsoleData(false)
      showToast("ok", `已吊销全站所有会话与设备连接（令牌代际 v${res.globalTokenVersion}）`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "全站吊销失败")
    } finally {
      setGlobalRevokeBusy(false)
    }
  }

  const reloadUsersAndOverview = async () => {
    const [usr, ov] = await Promise.all([fetchOpsUsers(), fetchOpsOverview()])
    setUsers(usr)
    setOverview(ov)
  }

  const handleToggleUserDisabled = async (u: OpsUserItem) => {
    const nextDisabled = !u.disabled
    setUserActionBusy(`dis-${u.id}`)
    try {
      await opsSetUserDisabled(u.id, nextDisabled)
      await reloadUsersAndOverview()
      showToast("ok", nextDisabled ? `已禁用「${u.name}」并踢下线` : `已解禁「${u.name}」`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "操作失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmAdminRole = async () => {
    if (!confirmAdminToggle) return
    const { user: u, nextAdmin } = confirmAdminToggle
    setUserActionBusy(`adm-${u.id}`)
    try {
      await opsSetUserAdmin(u.id, nextAdmin)
      setConfirmAdminToggle(null)
      await reloadUsersAndOverview()
      showToast(
        "ok",
        nextAdmin
          ? `已授予「${u.name}」管理员权限`
          : `已强制撤销「${u.name}」的管理员权限并断开其活跃会话`,
      )
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "修改管理员权限失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmPasswordReset = async (e: FormEvent) => {
    e.preventDefault()
    if (!pwTargetUser) return
    if (newPasswordInput.length < 8) {
      showToast("err", "新密码至少需要 8 位字符")
      return
    }
    setUserActionBusy(`pw-${pwTargetUser.id}`)
    try {
      await opsResetUserPassword(pwTargetUser.id, newPasswordInput)
      const name = pwTargetUser.name
      setPwTargetUser(null)
      setNewPasswordInput("")
      await reloadUsersAndOverview()
      showToast("ok", `已重置「${name}」密码并强制下线其旧会话`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "重置密码失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmReset2FA = async () => {
    if (!confirmReset2FATarget) return
    const u = confirmReset2FATarget
    setUserActionBusy(`2fa-${u.id}`)
    try {
      await opsResetUser2FA(u.id)
      setConfirmReset2FATarget(null)
      await reloadUsersAndOverview()
      showToast("ok", `已清除「${u.name}」的 2FA 绑定并吊销其旧会话`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "清除 2FA 失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmRevokeUser = async () => {
    if (!confirmRevokeTarget) return
    const u = confirmRevokeTarget
    setUserActionBusy(`rev-${u.id}`)
    try {
      await opsRevokeUserSessions(u.id)
      setConfirmRevokeTarget(null)
      showToast("ok", `已强制下线「${u.name}」的所有登录态与在线机器`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "踢出失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmDeleteUser = async () => {
    if (!confirmDeleteTarget) return
    const u = confirmDeleteTarget
    setUserActionBusy(`del-${u.id}`)
    try {
      await opsDeleteUser(u.id)
      setConfirmDeleteTarget(null)
      setExpandedUserId(null)
      await reloadUsersAndOverview()
      showToast("ok", `已彻底删除账号「${u.name}」(${u.email})`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "删除账号失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const publicPanelHref = useMemo(() => {
    if (!overview) return ""
    if (overview.settings.publicUrl) return overview.settings.publicUrl
    return `http://127.0.0.1:${overview.listener.publicPort}`
  }, [overview])

  const nicOptions = useMemo(() => {
    const raw = overview?.listener.interfaces ?? [
      { value: "0.0.0.0", label: "所有 IPv4 网卡 (0.0.0.0 · 默认对外)", iface: "all-ipv4" },
      { value: "::", label: "所有 IPv4 / IPv6 双栈网卡 (::)", iface: "all-dual" },
      { value: "127.0.0.1", label: "仅本机回环 (127.0.0.1 · 仅反代或隧道转发)", iface: "loopback" },
    ]
    return raw.map((item) => ({
      value: item.value,
      label: item.label,
      dotColor: item.value === "127.0.0.1" ? VTL_PALETTE.amber : VTL_PALETTE.emerald,
    }))
  }, [overview])

  const filteredUsers = useMemo(() => {
    const q = userSearch.trim().toLowerCase()
    return users.filter((u) => {
      if (userFilter === "admin" && !u.isAdmin) return false
      if (userFilter === "disabled" && !u.disabled) return false
      if (!q) return true
      return (
        u.name.toLowerCase().includes(q) ||
        u.email.toLowerCase().includes(q) ||
        u.id.toLowerCase().includes(q)
      )
    })
  }, [users, userSearch, userFilter])

  const activeTraffic = trafficLive ?? overview?.traffic ?? null
  const activeEdge = activeTraffic?.edgeBridge ?? overview?.edgeBridge ?? null

  const maxChannelBytes = useMemo(() => {
    const list = activeTraffic?.channels ?? []
    let m = 1
    for (const c of list) {
      if (c.totalBytes > m) m = c.totalBytes
    }
    return m
  }, [activeTraffic])

  return (
    <div className="min-h-screen bg-[#f4f5f7] text-[#141416] selection:bg-[#141416] selection:text-white">
      {/* Top Bar */}
      <header className="sticky top-0 z-30 border-b border-black/[0.06] bg-white/88 backdrop-blur-xl">
        <div className="mx-auto flex h-14 max-w-[980px] items-center justify-between gap-3 px-4 sm:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px] bg-[#141416] text-white">
              <Shield className="h-4 w-4 text-[#e85d2a]" strokeWidth={2.3} />
            </span>
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="truncate text-[14px] font-bold tracking-[-0.02em] text-[#141416]">
                  Vantaloom Hub
                </span>
                <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#141416]/[0.06] px-2 py-0.5 text-[11px] font-semibold text-[#141416]">
                  <Lock className="h-3 w-3 text-[#1f7a4c]" />
                  本机运维 · 127.0.0.1
                </span>
                <span className="hidden rounded-full border border-black/[0.08] px-2 py-0.5 font-mono text-[11px] text-[#71717a] sm:inline-block">
                  v{overview?.version ?? version}
                </span>
              </div>
            </div>
          </div>

          {authenticated && (
            <div className="flex shrink-0 items-center gap-2">
              {publicPanelHref && (
                <a
                  href={publicPanelHref}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex h-8 items-center gap-1 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                >
                  <span className="hidden sm:inline">打开对外面板</span>
                  <span className="sm:hidden">对外面板</span>
                  <ArrowUpRight className="h-3.5 w-3.5 text-[#71717a]" />
                </a>
              )}
              <button
                type="button"
                onClick={() => void handleLogout()}
                className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#52525b] transition hover:bg-[#f4f5f7] hover:text-[#141416]"
              >
                <LogOut className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">锁定离开</span>
              </button>
            </div>
          )}
        </div>
      </header>

      {/* Toast Notification */}
      <AnimatePresence>
        {toast && (
          <motion.div
            initial={{ opacity: 0, y: -12 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -12 }}
            className="fixed left-1/2 top-16 z-50 w-[calc(100%-2rem)] max-w-[480px] -translate-x-1/2"
          >
            <div
              className={`flex items-center gap-2.5 rounded-[16px] border px-4 py-2.5 text-[12.5px] font-semibold shadow-[0_16px_38px_-12px_rgba(20,20,22,0.22)] ${
                toast.tone === "ok"
                  ? "border-emerald-200 bg-emerald-50/95 text-emerald-900"
                  : "border-rose-200 bg-rose-50/95 text-rose-900"
              }`}
            >
              {toast.tone === "ok" ? (
                <Check className="h-4 w-4 shrink-0 text-emerald-600" />
              ) : (
                <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
              )}
              <span className="min-w-0 flex-1">{toast.text}</span>
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* Main Content */}
      <main className="mx-auto max-w-[980px] px-4 py-6 sm:px-6 sm:py-8">
        {bootLoading ? (
          <div className="flex min-h-[55vh] items-center justify-center">
            <div className="flex items-center gap-2.5 text-[13px] font-medium text-[#71717a]">
              <RefreshCw className="h-4 w-4 animate-spin text-[#141416]" />
              正在连接本机内部运维服务…
            </div>
          </div>
        ) : !initialized ? (
          /* ── State 1: First-Time Passwordless 2FA Setup ── */
          <div className="mx-auto mt-2 max-w-[500px]">
            <PrismCard className="p-6 sm:p-7">
              <div className="flex items-center gap-2.5">
                <span className="flex h-9 w-9 items-center justify-center rounded-[12px] bg-[#1f7a4c]/10 text-[#1f7a4c]">
                  <ShieldCheck className="h-5 w-5" />
                </span>
                <div>
                  <h1 className="text-[17px] font-bold tracking-[-0.02em] text-[#141416]">
                    初始化本机 2FA 运维认证
                  </h1>
                  <p className="text-[12px] text-[#71717a]">
                    内部运维台不设密码，仅凭手机验证器 6 位动态码在本机解锁。
                  </p>
                </div>
              </div>

              <div className="mt-5 flex flex-col items-center gap-4 rounded-[20px] border border-black/[0.06] bg-[#f8f9fb] p-4 sm:flex-row sm:items-center">
                <div className="flex h-[156px] w-[156px] shrink-0 items-center justify-center overflow-hidden rounded-[16px] border border-black/[0.08] bg-white p-2">
                  {qrImgSrc ? (
                    <img
                      src={qrImgSrc}
                      alt="Vantaloom Hub Ops 2FA QR"
                      className="h-full w-full object-contain"
                    />
                  ) : (
                    <span className="text-[12px] text-[#8e8e94]">二维码生成中</span>
                  )}
                </div>

                <div className="min-w-0 flex-1 space-y-2.5 text-center sm:text-left">
                  <div className="text-[12.5px] leading-[1.6] text-[#52525b]">
                    请使用 Microsoft / Google Authenticator、1Password 或 Bitwarden 扫描左侧二维码。
                  </div>
                  {setupData?.secret && (
                    <div>
                      <div className="text-[11px] font-semibold uppercase tracking-wider text-[#8e8e94]">
                        无法扫码可手动输入密钥
                      </div>
                      <div className="mt-1 flex items-center justify-center gap-1.5 sm:justify-start">
                        <code className="min-w-0 flex-1 truncate rounded-[8px] border border-black/[0.08] bg-white px-2.5 py-1 font-mono text-[12px] font-semibold text-[#141416]">
                          {setupData.secret}
                        </code>
                        <button
                          type="button"
                          onClick={() => {
                            void navigator.clipboard?.writeText(setupData.secret)
                            setCopiedSecret(true)
                            window.setTimeout(() => setCopiedSecret(false), 1800)
                          }}
                          className="inline-flex h-7 shrink-0 items-center gap-1 whitespace-nowrap rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-semibold text-[#141416] hover:bg-[#f4f5f7]"
                        >
                          {copiedSecret ? (
                            <Check className="h-3.5 w-3.5 shrink-0 text-emerald-600" />
                          ) : (
                            <Copy className="h-3.5 w-3.5 shrink-0" />
                          )}
                          {copiedSecret ? "已复制" : "复制"}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              </div>

              <form onSubmit={(e) => void handleVerifySetup(e)} className="mt-5 space-y-3.5">
                <div>
                  <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
                    输入验证器显示的 6 位动态码完成激活
                  </label>
                  <input
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    autoFocus
                    maxLength={8}
                    value={codeInput}
                    onChange={(e) => setCodeInput(e.target.value.replace(/\s+/g, ""))}
                    placeholder="000000"
                    className="h-11 w-full rounded-[14px] border border-black/[0.1] bg-white px-4 text-center font-mono text-[18px] font-bold tracking-[0.28em] text-[#141416] outline-none transition focus:border-[#141416]"
                  />
                </div>

                {authErr && (
                  <div className="rounded-[12px] border border-rose-200 bg-rose-50 px-3 py-2 text-[12px] font-medium text-rose-700">
                    {authErr}
                  </div>
                )}

                <button
                  type="submit"
                  disabled={authBusy || codeInput.trim().length < 6}
                  className="h-10 w-full rounded-full bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                >
                  {authBusy ? "校验绑定中…" : "验证并进入本机运维台"}
                </button>
              </form>
            </PrismCard>
          </div>
        ) : !authenticated ? (
          /* ── State 2: Subsequent Passwordless 2FA Login ── */
          <div className="mx-auto mt-6 max-w-[420px]">
            <PrismCard className="p-6 sm:p-7">
              <div className="flex items-center gap-2.5">
                <span className="flex h-9 w-9 items-center justify-center rounded-[12px] bg-[#141416] text-white">
                  <KeyRound className="h-4.5 w-4.5 text-[#e85d2a]" />
                </span>
                <div>
                  <h1 className="text-[17px] font-bold tracking-[-0.02em] text-[#141416]">
                    本机 2FA 运维认证
                  </h1>
                  <p className="text-[12px] text-[#71717a]">请输入手机验证器 6 位动态码或一次性恢复码</p>
                </div>
              </div>

              <form onSubmit={(e) => void handleLogin(e)} className="mt-5 space-y-3.5">
                <input
                  type="text"
                  autoComplete="one-time-code"
                  autoFocus
                  maxLength={12}
                  value={codeInput}
                  onChange={(e) => setCodeInput(e.target.value.trim())}
                  placeholder="6 位动态码 / 恢复码"
                  className="h-11 w-full rounded-[14px] border border-black/[0.1] bg-white px-4 text-center font-mono text-[17px] font-bold tracking-[0.2em] text-[#141416] outline-none transition focus:border-[#141416]"
                />

                {authErr && (
                  <div className="rounded-[12px] border border-rose-200 bg-rose-50 px-3 py-2 text-[12px] font-medium text-rose-700">
                    {authErr}
                  </div>
                )}

                <button
                  type="submit"
                  disabled={authBusy || codeInput.trim().length < 6}
                  className="h-10 w-full rounded-full bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                >
                  {authBusy ? "验证中…" : "解锁运维台"}
                </button>
              </form>

              <p className="mt-4 text-center text-[11.5px] text-[#8e8e94]">
                若手机验证器与恢复码均遗失，可在服务器终端执行{" "}
                <code className="rounded bg-black/[0.05] px-1.5 py-0.5 font-mono text-[#52525b]">
                  vantaloom-hub reset-2fa
                </code>
              </p>
            </PrismCard>
          </div>
        ) : (
          /* ── State 3: Authenticated Ops Console ── */
          <div className="space-y-5">
            {/* Compact 4-Tab Navigation */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="inline-flex w-full rounded-full border border-black/[0.07] bg-white p-1 shadow-[0_2px_8px_rgba(0,0,0,0.03)] sm:w-auto">
                {(
                  [
                    { id: "ingress", label: "监听与多源接入", mobileLabel: "监听接入", icon: Network },
                    { id: "monitor", label: "渠道流量与审计", mobileLabel: "流量审计", icon: Activity },
                    { id: "services", label: "发信、搜索与镜像", mobileLabel: "服务镜像", icon: SlidersHorizontal },
                    { id: "rescue", label: "应急账号接管", mobileLabel: "账号接管", icon: ShieldAlert },
                  ] as const
                ).map((tab) => {
                  const Icon = tab.icon
                  const active = activeTab === tab.id
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setActiveTab(tab.id)}
                      className={`relative flex min-w-0 flex-1 items-center justify-center gap-1 rounded-full px-2 py-2 text-[11.5px] font-semibold transition sm:flex-initial sm:gap-1.5 sm:px-3.5 sm:text-[12.5px] ${
                        active ? "bg-[#141416] text-white shadow-sm" : "text-[#52525b] hover:text-[#141416]"
                      }`}
                    >
                      <Icon className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate sm:hidden">{tab.mobileLabel}</span>
                      <span className="hidden truncate sm:inline">{tab.label}</span>
                    </button>
                  )
                })}
              </div>

              {overview && (
                <div className="flex flex-wrap items-center gap-2 text-[12px]">
                  <span
                    className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 font-semibold ${
                      overview.listener.publicRunning
                        ? "bg-emerald-50 text-emerald-700"
                        : "bg-rose-50 text-rose-700"
                    }`}
                  >
                    <span
                      className={`h-2 w-2 rounded-full ${
                        overview.listener.publicRunning ? "bg-emerald-500" : "bg-rose-500"
                      }`}
                    />
                    HTTP {overview.listener.publicRunning ? overview.listener.publicAddr : "异常"}
                  </span>
                  {overview.ingress?.directRunning && (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-[#1c57e8]/10 px-3 py-1 font-semibold text-[#1c57e8]">
                      <Zap className="h-3 w-3" />
                      直连 {overview.ingress.directPublicAddr}
                    </span>
                  )}
                </div>
              )}
            </div>

            {/* ── TAB 1: Public Listener, Multi-Origin Ingress & HK Edge Bridge ── */}
            {activeTab === "ingress" && overview && (
              <div className="space-y-4">
                {/* 1A. Public HTTP Listener Hot-Rebind */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                        <Network className="h-4 w-4 text-[#1c57e8]" />
                        对外 HTTP 监听与网卡（保存即刻热生效）
                      </h2>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        配置常规 HTTP / Cloudflare Tunnel 回源监听地址；内部运维端口固定保持在{" "}
                        <code className="font-mono text-[#141416]">127.0.0.1:{overview.mgmtPort}</code>。
                      </p>
                    </div>
                  </div>

                  {overview.listener.publicLastError && (
                    <div className="mt-3 rounded-[12px] border border-rose-200 bg-rose-50 px-3.5 py-2 text-[12px] text-rose-700">
                      上次绑定异常：{overview.listener.publicLastError}
                    </div>
                  )}

                  <form
                    onSubmit={(e) => void handleApplyListener(e)}
                    className="mt-4 grid grid-cols-1 gap-3.5 sm:grid-cols-12 sm:items-end"
                  >
                    <div className="sm:col-span-7">
                      <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
                        绑定网卡 / IP（经隧道回源推荐 127.0.0.1，裸公网默认 0.0.0.0）
                      </label>
                      <PrismSelect
                        value={hostDraft}
                        options={nicOptions}
                        onChange={(v) => setHostDraft(v)}
                        fullWidth
                        ariaLabel="选择监听网卡"
                      />
                    </div>
                    <div className="sm:col-span-3">
                      <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
                        对外 HTTP 端口
                      </label>
                      <input
                        type="number"
                        min={1}
                        max={65535}
                        value={portDraft}
                        onChange={(e) => setPortDraft(e.target.value)}
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[13px] font-semibold text-[#141416] outline-none transition focus:border-[#141416]"
                      />
                    </div>
                    <div className="sm:col-span-2">
                      <button
                        type="submit"
                        disabled={rebindBusy}
                        className="h-8.5 w-full rounded-[10px] bg-[#141416] px-3 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                      >
                        {rebindBusy ? "切换中…" : "立即生效"}
                      </button>
                    </div>
                  </form>
                </PrismCard>

                {/* 1B. Multi-Origin Ingress (CF + Direct 443 + CloudSpace + STUN) */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                          <Globe className="h-4 w-4 text-[#1f7a4c]" />
                          多源连入与中继网络（CF 反代 · 公网直连 · 打洞坐标）
                        </h2>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                            overview.ingress?.directRunning
                              ? "bg-emerald-50 text-emerald-700"
                              : "bg-black/[0.05] text-[#71717a]"
                          }`}
                        >
                          {overview.ingress?.directRunning
                            ? `直连监听中 (${overview.ingress.directBoundAddr})`
                            : "直连入口未开启"}
                        </span>
                      </div>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        统一管理 Cloudflare / 反代主域名、免经 CF 的公网 TLS 443 直连加速入口、云空间独立子域名与 P2P STUN 打洞坐标。
                      </p>
                    </div>
                  </div>

                  <form onSubmit={(e) => void handleSaveIngress(e)} className="mt-4 space-y-4">
                    {/* CF / Domain Origin Row */}
                    <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-12">
                      <div className="sm:col-span-6">
                        <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                          主站对外域名 URL（CF / Nginx 入口）
                        </label>
                        <input
                          type="url"
                          value={publicUrlDraft}
                          onChange={(e) => setPublicUrlDraft(e.target.value)}
                          placeholder="https://vanta.example.com"
                          className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                        />
                      </div>
                      <div className="sm:col-span-6">
                        <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                          云空间独立源域名（同源隔离，不带协议）
                        </label>
                        <input
                          type="text"
                          value={cloudSpaceHost}
                          onChange={(e) => setCloudSpaceHost(e.target.value)}
                          placeholder="cloud.example.com"
                          className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                        />
                      </div>
                    </div>

                    {/* Direct TLS 443 Entrance Box */}
                    <div className="rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] p-4">
                      <div className="flex items-center justify-between gap-4">
                        <div>
                          <div className="text-[13px] font-bold text-[#141416]">
                            启用公网 TLS 直连加速入口（免经 Cloudflare）
                          </div>
                          <div className="mt-0.5 text-[12px] text-[#71717a]">
                            直接在本机公网 TCP 端口（推荐 443）承载直连 WSS 中继、官方模型网关、云空间机器隧道及全量兜底 API，将国内 RTT 从数百毫秒压回几十毫秒。
                          </div>
                        </div>
                        <PrismSwitch
                          checked={directEnabled}
                          onChange={setDirectEnabled}
                          color={VTL_PALETTE.emerald}
                          ariaLabel="启用公网直连加速入口"
                        />
                      </div>

                      {directEnabled && (
                        <div className="mt-3.5 grid grid-cols-1 gap-3 sm:grid-cols-12">
                          <div className="sm:col-span-8">
                            <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                              公网直连坐标（客户端拨号用的 IP或域名:端口）
                            </label>
                            <input
                              type="text"
                              required={directEnabled}
                              value={directPublicAddr}
                              onChange={(e) => setDirectPublicAddr(e.target.value)}
                              placeholder="例如 203.0.113.10:443"
                              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                            />
                          </div>
                          <div className="sm:col-span-4">
                            <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                              本机监听端口（留空同上）
                            </label>
                            <input
                              type="number"
                              min={1}
                              max={65535}
                              value={directListenPort}
                              onChange={(e) => setDirectListenPort(e.target.value)}
                              placeholder="默认自动提取"
                              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                            />
                          </div>
                        </div>
                      )}

                      {overview.ingress?.relaySpki && (
                        <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-white px-3 py-2 text-[11.5px]">
                          <div className="min-w-0 flex-1">
                            <span className="font-semibold text-[#52525b]">中继证书钉扎指纹 (Relay SPKI)：</span>
                            <code className="ml-1 break-all font-mono text-[#141416]">
                              {overview.ingress.relaySpki}
                            </code>
                          </div>
                          <button
                            type="button"
                            onClick={() => {
                              void navigator.clipboard?.writeText(overview.ingress.relaySpki)
                              setCopiedSpki(true)
                              window.setTimeout(() => setCopiedSpki(false), 1800)
                            }}
                            className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#f8f9fb] px-2.5 text-[11px] font-semibold text-[#141416] hover:bg-black/[0.05]"
                          >
                            {copiedSpki ? (
                              <Check className="h-3 w-3 text-emerald-600" />
                            ) : (
                              <Copy className="h-3 w-3" />
                            )}
                            {copiedSpki ? "已复制" : "复制指纹"}
                          </button>
                        </div>
                      )}
                    </div>

                    {/* STUN & Optional Advanced Relay Coordinates */}
                    <div>
                      <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                        公共 STUN 打洞观测服务器（逗号分隔，首项用于取公网映射，第二项辅助判别 NAT 类型）
                      </label>
                      <input
                        type="text"
                        value={stunAddrs}
                        onChange={(e) => setStunAddrs(e.target.value)}
                        placeholder="stun.miwifi.com:3478, stun.cloudflare.com:3478, stun.chat.bilibili.com:3478"
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>

                    <div>
                      <button
                        type="button"
                        onClick={() => setIngressAdvancedOpen((v) => !v)}
                        className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#52525b] hover:text-[#141416]"
                      >
                        <ChevronDown
                          className={`h-3.5 w-3.5 transition-transform ${
                            ingressAdvancedOpen ? "rotate-180" : ""
                          }`}
                        />
                        反代 WSS 覆盖、UDP QUIC 坐标与跨域白名单（高级可选）
                      </button>

                      {ingressAdvancedOpen && (
                        <div className="mt-3 space-y-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5">
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                            <div className="sm:col-span-6">
                              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                显式反代 WSS 地址（留空随主域名自动推导）
                              </label>
                              <input
                                type="text"
                                value={relayWssUrl}
                                onChange={(e) => setRelayWssUrl(e.target.value)}
                                placeholder={
                                  overview.ingress?.effectiveWssUrl ||
                                  "wss://vanta.example.com/api/loom-relay"
                                }
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                            <div className="sm:col-span-6">
                              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                内置 UDP QUIC 中继坐标（重启生效，可选）
                              </label>
                              <input
                                type="text"
                                value={relayQuicAddr}
                                onChange={(e) => setRelayQuicAddr(e.target.value)}
                                placeholder="例如 203.0.113.10:7343"
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                          </div>

                          <div className="flex items-center justify-between gap-4 border-t border-black/[0.05] pt-2.5">
                            <div>
                              <div className="text-[12.5px] font-semibold text-[#141416]">
                                向客户端下发 UDP QUIC 中继坐标
                              </div>
                              <div className="text-[11.5px] text-[#71717a]">
                                若云安全组未开放 UDP 端口请保持关闭，避免客户端每次建连先等待 UDP 超时。
                              </div>
                            </div>
                            <PrismSwitch
                              checked={advertiseQuic}
                              onChange={setAdvertiseQuic}
                              color={VTL_PALETTE.cobalt}
                              ariaLabel="向客户端下发 UDP QUIC 坐标"
                            />
                          </div>

                          <div>
                            <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                              额外允许的浏览器 WSS Origin（逗号分隔，默认留空即可）
                            </label>
                            <input
                              type="text"
                              value={allowedOrigins}
                              onChange={(e) => setAllowedOrigins(e.target.value)}
                              placeholder="https://console.example.com"
                              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                            />
                          </div>
                        </div>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                      <span className="text-[11.5px] text-[#71717a]">
                        当前生效反代 WSS：
                        <code className="ml-1 font-mono text-[#141416]">
                          {overview.ingress?.effectiveWssUrl || "未配置域名"}
                        </code>
                      </span>
                      <button
                        type="submit"
                        disabled={ingressBusy}
                        className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                      >
                        {ingressBusy ? "应用中…" : "保存并热应用"}
                      </button>
                    </div>
                  </form>
                </PrismCard>

                {/* 1C. Hong Kong / Overseas 4-Lane Cloudflare Edge Bridge */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                          <Route className="h-4 w-4 text-[#7c3aed]" />
                          香港 / 境外边缘隧道桥（Cloudflare 多车道加速）
                        </h2>
                        {edgeMode !== "off" && activeEdge && (
                          <span
                            className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                              activeEdge.onlineLanes === activeEdge.lanes && activeEdge.lanes > 0
                                ? "bg-emerald-50 text-emerald-700"
                                : activeEdge.onlineLanes > 0
                                  ? "bg-amber-50 text-amber-700"
                                  : "bg-rose-50 text-rose-700"
                            }`}
                          >
                            车道在线 {activeEdge.onlineLanes}/{activeEdge.lanes}
                            {activeEdge.cloudflaredReady ? " · cloudflared 就绪" : ""}
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        通过多条独立 SSH 车道将本机边缘端口转发至 Cloudflare 边缘，消除国内服务器直连 CF 丢包与单连接断线导致的 502/1033。
                      </p>
                    </div>

                    <div className="inline-flex flex-wrap rounded-full border border-black/[0.08] bg-[#f8f9fb] p-0.5">
                      {EDGE_MODE_ITEMS.map((m) => {
                        const active = edgeMode === m.id
                        return (
                          <button
                            key={m.id}
                            type="button"
                            disabled={edgeBusy}
                            onClick={() => {
                              setEdgeMode(m.id)
                              if (m.id === "off" || m.id === "probe") {
                                void handleSaveEdgeBridge(undefined, m.id)
                              }
                            }}
                            className={`rounded-full px-3 py-1 text-[11.5px] font-semibold transition ${
                              active ? "bg-[#141416] text-white shadow-2xs" : "text-[#52525b] hover:text-[#141416]"
                            }`}
                          >
                            {m.label}
                          </button>
                        )
                      })}
                    </div>
                  </div>

                  <AnimatePresence initial={false}>
                    {edgeMode !== "off" && (
                      <motion.form
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
                        onSubmit={(e) => void handleSaveEdgeBridge(e)}
                        className="overflow-hidden"
                      >
                        <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
                          {/* Live Lane Status Badges */}
                          {(activeEdge?.laneItems?.length ?? 0) > 0 && (
                            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                              {activeEdge!.laneItems.map((ln) => (
                                <div
                                  key={ln.lane}
                                  className="rounded-[12px] border border-black/[0.06] bg-[#f8f9fb] px-3 py-2 text-[11.5px]"
                                >
                                  <div className="flex items-center justify-between font-semibold">
                                    <span className="text-[#141416]">车道 #{ln.lane}</span>
                                    <span
                                      className={`inline-flex items-center gap-1 text-[11px] ${
                                        ln.online ? "text-emerald-700" : "text-rose-600"
                                      }`}
                                    >
                                      <span
                                        className={`h-1.5 w-1.5 rounded-full ${
                                          ln.online ? "bg-emerald-500" : "bg-rose-500"
                                        }`}
                                      />
                                      {ln.online ? "连通" : "未通"}
                                    </span>
                                  </div>
                                  <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">
                                    :{ln.ports.join(" / :")}
                                  </div>
                                  {ln.lastError && (
                                    <div className="mt-1 truncate text-[10.5px] text-rose-600" title={ln.lastError}>
                                      {ln.lastError}
                                    </div>
                                  )}
                                </div>
                              ))}
                            </div>
                          )}

                          {edgeMode === "managed" && (
                            <div className="space-y-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5">
                              <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                                <div className="sm:col-span-6">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    香港/境外 SSH 跳板机（user@host:port）
                                  </label>
                                  <input
                                    type="text"
                                    required
                                    value={edgeJumpTarget}
                                    onChange={(e) => setEdgeJumpTarget(e.target.value)}
                                    placeholder="relay@hk-edge.example.com:22"
                                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                                  />
                                </div>
                                <div className="sm:col-span-3">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    起始本地端口
                                  </label>
                                  <input
                                    type="number"
                                    min={1024}
                                    max={65000}
                                    value={edgeBasePort}
                                    onChange={(e) => setEdgeBasePort(e.target.value)}
                                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                                  />
                                </div>
                                <div className="sm:col-span-3">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    独立车道数 (1-8)
                                  </label>
                                  <input
                                    type="number"
                                    min={1}
                                    max={8}
                                    value={edgeLanes}
                                    onChange={(e) => setEdgeLanes(e.target.value)}
                                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                                  />
                                </div>
                              </div>

                              <div>
                                <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                  专用 SSH 私钥 PEM（AES-GCM 密封入库，{activeEdge?.hasPrivateKey ? "已加密保存，留空保持不变" : "首次必填"}）
                                </label>
                                <textarea
                                  rows={3}
                                  value={edgePrivateKey}
                                  onChange={(e) => setEdgePrivateKey(e.target.value)}
                                  placeholder={
                                    activeEdge?.hasPrivateKey
                                      ? "私钥已加密保存，如需轮换请粘贴新私钥…"
                                      : "粘贴专用 OpenSSH / PKCS#8 PEM 格式私钥…"
                                  }
                                  className="w-full rounded-[10px] border border-black/[0.08] bg-white p-2.5 font-mono text-[11.5px] text-[#141416] outline-none focus:border-[#141416]"
                                />
                              </div>

                              <div>
                                <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                  固定跳板机 Host 公钥行（可选，留空首次连接自动钉扎）
                                </label>
                                <input
                                  type="text"
                                  value={edgeKnownHost}
                                  onChange={(e) => setEdgeKnownHost(e.target.value)}
                                  placeholder="hk-edge.example.com ssh-ed25519 AAAA..."
                                  className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[11.5px] text-[#141416] outline-none focus:border-[#141416]"
                                />
                              </div>
                            </div>
                          )}

                          {activeEdge?.cloudflaredCommand && (
                            <div className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-[#f8f9fb] px-3 py-2 text-[11.5px]">
                              <code className="min-w-0 flex-1 truncate font-mono text-[#52525b]">
                                {activeEdge.cloudflaredCommand}
                              </code>
                              <button
                                type="button"
                                onClick={() => {
                                  void navigator.clipboard?.writeText(activeEdge.cloudflaredCommand)
                                  setCopiedCfCmd(true)
                                  window.setTimeout(() => setCopiedCfCmd(false), 1800)
                                }}
                                className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11px] font-semibold text-[#141416] hover:bg-[#f4f5f7]"
                              >
                                {copiedCfCmd ? (
                                  <Check className="h-3 w-3 text-emerald-600" />
                                ) : (
                                  <Copy className="h-3 w-3" />
                                )}
                                {copiedCfCmd ? "已复制" : "复制 cloudflared 参数"}
                              </button>
                            </div>
                          )}

                          {edgeMode === "managed" && (
                            <div className="flex justify-end">
                              <button
                                type="submit"
                                disabled={edgeBusy}
                                className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                              >
                                {edgeBusy ? "启动中…" : "保存并启动多车道守护"}
                              </button>
                            </div>
                          )}
                        </div>
                      </motion.form>
                    )}
                  </AnimatePresence>
                </PrismCard>
              </div>
            )}

            {/* ── TAB 2: Live Multi-Channel Traffic Monitor & Audit Logs ── */}
            {activeTab === "monitor" && overview && (
              <div className="space-y-4">
                {/* 2A. Top Real-Time Totals */}
                <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
                  <PrismCard className="flex h-[114px] flex-col justify-between p-4">
                    <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
                      <span>当前活跃总连接</span>
                      <Radio className="h-4 w-4 text-[#1f7a4c]" />
                    </div>
                    <div className="text-[20px] font-bold tracking-tight text-[#141416]">
                      {activeTraffic?.totalActiveConns ?? 0} 条连接
                    </div>
                    <div className="truncate text-[11.5px] text-[#71717a]">
                      信令 {activeTraffic?.signalingOnline ?? overview.counts.onlineMachines} · 中继控制{" "}
                      {activeTraffic?.relayControls ?? overview.counts.relayControls} · 云空间{" "}
                      {activeTraffic?.cloudTunnels ?? 0}
                    </div>
                  </PrismCard>

                  <PrismCard className="flex h-[114px] flex-col justify-between p-4">
                    <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
                      <span>实时总吞吐速率</span>
                      <Activity className="h-4 w-4 text-[#1c57e8]" />
                    </div>
                    <div className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
                      {formatRateText(activeTraffic?.totalBps ?? 0)}
                    </div>
                    <div className="flex items-center gap-2.5 truncate font-mono text-[11px] text-[#71717a]">
                      <span className="inline-flex items-center gap-0.5">
                        <ArrowDownLeft className="h-3 w-3 text-[#1f7a4c]" />
                        {formatRateText(activeTraffic?.totalRxBps ?? 0)}
                      </span>
                      <span className="inline-flex items-center gap-0.5">
                        <ArrowUpRight className="h-3 w-3 text-[#1c57e8]" />
                        {formatRateText(activeTraffic?.totalTxBps ?? 0)}
                      </span>
                    </div>
                  </PrismCard>

                  <PrismCard className="flex h-[114px] flex-col justify-between p-4">
                    <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
                      <span>累计转发与运行</span>
                      <Database className="h-4 w-4 text-[#7c3aed]" />
                    </div>
                    <div className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
                      {formatBytesText(activeTraffic?.totalBytes ?? 0)}
                    </div>
                    <div className="truncate text-[11.5px] text-[#71717a]">
                      在线 {formatUptime(overview.uptimeSec)} · 库 {formatBytesText(overview.dbSizeBytes)}
                    </div>
                  </PrismCard>

                  <PrismCard className="flex h-[114px] flex-col justify-between p-4">
                    <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
                      <span>渠道与鉴权异常</span>
                      <ShieldAlert className="h-4 w-4 text-[#e85d2a]" />
                    </div>
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
                        {(activeTraffic?.totalErrors ?? 0) + overview.security.failedEvents24h} 次
                      </span>
                      <button
                        type="button"
                        onClick={() => setConfirmGlobalRevoke(true)}
                        className="rounded-full bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-600 transition hover:bg-rose-100"
                      >
                        全站吊销
                      </button>
                    </div>
                    <div className="truncate text-[11.5px] text-[#71717a]">
                      渠道拦截 {activeTraffic?.totalErrors ?? 0} · 24h 登录失败 {overview.security.failedEvents24h}
                    </div>
                  </PrismCard>
                </div>

                {/* 2B. Per-Channel Live Connections, Speed & Cumulative Breakdown */}
                <PrismCard className="p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.06] pb-3.5">
                    <div>
                      <h2 className="flex items-center gap-2 text-[14.5px] font-bold text-[#141416]">
                        <Server className="h-4 w-4 text-[#1c57e8]" />
                        分渠道实时连接、速率与累计统计
                      </h2>
                      <p className="mt-0.5 text-[11.5px] text-[#71717a]">
                        每 2.5 秒自动采样更新；入口层含全部 HTTP/WS 字节，中继层单独拆分直连 WSS、CF 反代 WSS 与 QUIC 电路流量。
                      </p>
                    </div>
                  </div>

                  <div className="mt-2 divide-y divide-black/[0.05]">
                    {(activeTraffic?.channels ?? []).map((ch) => {
                      const ratio = Math.min(100, Math.round((ch.totalBytes / maxChannelBytes) * 100))
                      const isRelay = ch.category === "relay"
                      return (
                        <div key={ch.id} className="py-3">
                          <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                            <div className="min-w-0">
                              <div className="flex flex-wrap items-center gap-2">
                                <span
                                  className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${
                                    isRelay
                                      ? "bg-[#7c3aed]/10 text-[#7c3aed]"
                                      : "bg-[#1c57e8]/10 text-[#1c57e8]"
                                  }`}
                                >
                                  {isRelay ? "中继电路" : "接入入口"}
                                </span>
                                <span className="text-[13px] font-bold text-[#141416]">{ch.label}</span>
                                {ch.errorCount > 0 && (
                                  <span className="rounded-full bg-rose-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-rose-600">
                                    异常 {ch.errorCount}
                                  </span>
                                )}
                              </div>
                              <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[#71717a]">
                                <span>
                                  {isRelay ? "活跃配对电路" : "当前活跃连接"}：
                                  <strong className="ml-0.5 font-mono text-[#141416]">{ch.activeConns}</strong>
                                </span>
                                {isRelay && (
                                  <span>
                                    在线控制流：
                                    <strong className="ml-0.5 font-mono text-[#141416]">
                                      {ch.activeControls ?? 0}
                                    </strong>
                                  </span>
                                )}
                                <span>
                                  累计建连：
                                  <strong className="ml-0.5 font-mono text-[#52525b]">{ch.totalConns}</strong>
                                </span>
                              </div>
                            </div>

                            <div className="flex shrink-0 flex-wrap items-center gap-4 sm:text-right">
                              <div>
                                <div className="font-mono text-[13.5px] font-bold text-[#141416]">
                                  {formatRateText(ch.totalBps)}
                                </div>
                                <div className="font-mono text-[10.5px] text-[#8e8e94]">
                                  ↓ {formatRateText(ch.rxBps)} · ↑ {formatRateText(ch.txBps)}
                                </div>
                              </div>
                              <div className="min-w-[82px]">
                                <div className="font-mono text-[13px] font-semibold text-[#141416]">
                                  {formatBytesText(ch.totalBytes)}
                                </div>
                                <div className="text-[10.5px] text-[#8e8e94]">累计总计</div>
                              </div>
                            </div>
                          </div>

                          {ch.totalBytes > 0 && (
                            <div className="mt-2 h-1 w-full overflow-hidden rounded-full bg-black/[0.05]">
                              <div
                                className={`h-full rounded-full transition-all duration-300 ${
                                  isRelay ? "bg-[#7c3aed]" : "bg-[#1c57e8]"
                                }`}
                                style={{ width: `${Math.max(3, ratio)}%` }}
                              />
                            </div>
                          )}
                        </div>
                      )
                    })}

                    {/* Edge Bridge Summary Row if enabled */}
                    {activeEdge && activeEdge.mode !== "off" && (
                      <div className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:justify-between">
                        <div>
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-bold text-emerald-700">
                              边缘跳板
                            </span>
                            <span className="text-[13px] font-bold text-[#141416]">
                              香港 / 境外 CF 边缘隧道 ({activeEdge.mode === "managed" ? "内置守护" : "外部探活"})
                            </span>
                          </div>
                          <div className="mt-1 text-[11.5px] text-[#71717a]">
                            连通车道{" "}
                            <strong className="font-mono text-[#141416]">
                              {activeEdge.onlineLanes}/{activeEdge.lanes}
                            </strong>
                            {" · "}
                            cloudflared {activeEdge.cloudflaredReady ? "已就绪" : "未探测到就绪端口"}
                            {activeEdge.totalRestarts > 0 && ` · 累计重连 ${activeEdge.totalRestarts} 次`}
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                </PrismCard>

                {/* 2C. Anomaly & Security Audit Log Stream + Runtime hub.log */}
                <PrismCard className="p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-black/[0.06] pb-3.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <div className="inline-flex rounded-full bg-[#f4f5f7] p-0.5">
                        <button
                          type="button"
                          onClick={() => setLogMode("security")}
                          className={`rounded-full px-3 py-1 text-[12px] font-semibold transition ${
                            logMode === "security" ? "bg-white text-[#141416] shadow-xs" : "text-[#71717a]"
                          }`}
                        >
                          异常与安全审计
                        </button>
                        <button
                          type="button"
                          onClick={() => setLogMode("runtime")}
                          className={`rounded-full px-3 py-1 text-[12px] font-semibold transition ${
                            logMode === "runtime" ? "bg-white text-[#141416] shadow-xs" : "text-[#71717a]"
                          }`}
                        >
                          运行日志 (hub.log)
                        </button>
                      </div>

                      {logMode === "security" && (
                        <div className="inline-flex rounded-full border border-black/[0.06] bg-white p-0.5">
                          {(
                            [
                              { id: "anomaly", label: "渠道与异常告警" },
                              { id: "all", label: "全部审计" },
                              { id: "auth", label: "登录与操作" },
                            ] as const
                          ).map((item) => (
                            <button
                              key={item.id}
                              type="button"
                              onClick={() => setSecCategory(item.id)}
                              className={`rounded-full px-2.5 py-0.5 text-[11.5px] font-semibold transition ${
                                secCategory === item.id
                                  ? "bg-[#141416] text-white"
                                  : "text-[#52525b] hover:text-[#141416]"
                              }`}
                            >
                              {item.label}
                            </button>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="flex items-center gap-2">
                      {logMode === "security" && secCategory !== "anomaly" && (
                        <button
                          type="button"
                          onClick={() => setOnlyFailedSec((v) => !v)}
                          className={`h-8 rounded-full border px-3 text-[12px] font-semibold transition ${
                            onlyFailedSec
                              ? "border-rose-200 bg-rose-50 text-rose-700"
                              : "border-black/[0.08] bg-white text-[#52525b]"
                          }`}
                        >
                          仅看异常/拦截
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={logsBusy}
                        onClick={() => void refreshMonitorAndLogs(false)}
                        className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                      >
                        <RefreshCw className={`h-3.5 w-3.5 ${logsBusy ? "animate-spin" : ""}`} />
                        刷新
                      </button>
                    </div>
                  </div>

                  {logMode === "security" ? (
                    <div className="mt-3 max-h-[420px] overflow-y-auto">
                      {secEvents.length === 0 ? (
                        <div className="py-12 text-center text-[12.5px] text-[#8e8e94]">
                          当前暂无符合筛选条件的异常或安全审计条目
                        </div>
                      ) : (
                        <div className="divide-y divide-black/[0.05]">
                          {secEvents.map((ev) => {
                            const isNetAnomaly = ev.event.startsWith("net_")
                            return (
                              <div
                                key={ev.id}
                                className="flex flex-col gap-1 py-2.5 text-[12px] sm:flex-row sm:items-center sm:justify-between sm:gap-3"
                              >
                                <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                                  <span
                                    className={`inline-flex shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold ${
                                      isNetAnomaly
                                        ? "bg-amber-50 text-amber-800"
                                        : ev.success
                                          ? "bg-emerald-50 text-emerald-700"
                                          : "bg-rose-50 text-rose-700"
                                    }`}
                                  >
                                    {isNetAnomaly ? "渠道异常" : ev.success ? "操作通过" : "安全拦截"}
                                  </span>
                                  <span className="font-semibold text-[#141416]">
                                    {formatAuditEventLabel(ev.event)}
                                  </span>
                                  <code className="rounded bg-black/[0.04] px-1.5 py-0.5 font-mono text-[10.5px] text-[#71717a]">
                                    {ev.event}
                                  </code>
                                  {(ev.email || ev.userId) && (
                                    <span className="truncate text-[#52525b]">{ev.email || ev.userId}</span>
                                  )}
                                  {ev.detail && <span className="break-all text-[#71717a]">· {ev.detail}</span>}
                                </div>
                                <div className="flex shrink-0 items-center gap-3 font-mono text-[11px] text-[#8e8e94]">
                                  <span>{ev.ip || "—"}</span>
                                  <span>{formatTimeShort(ev.createdAt)}</span>
                                </div>
                              </div>
                            )
                          })}
                        </div>
                      )}
                    </div>
                  ) : (
                    <div className="mt-3">
                      <div className="max-h-[420px] overflow-auto rounded-[14px] bg-[#141416] p-3.5 font-mono text-[11.5px] leading-[1.65] text-[#e4e4e7]">
                        {runtimeLines.length === 0 ? (
                          <div className="text-[#71717a]">暂无运行日志输出</div>
                        ) : (
                          runtimeLines.map((ln, idx) => (
                            <div key={idx} className="whitespace-pre-wrap break-all">
                              {ln}
                            </div>
                          ))
                        )}
                      </div>
                      {overview.logFilePath && (
                        <div className="mt-2 flex items-center gap-1.5 text-[11px] text-[#8e8e94]">
                          <FileText className="h-3.5 w-3.5" />
                          <span className="truncate font-mono">{overview.logFilePath}</span>
                        </div>
                      )}
                    </div>
                  )}
                </PrismCard>
              </div>
            )}

            {/* ── TAB 3: Registration, Built-in SMTP, Search Gateway, npm Mirror & Self-Update ── */}
            {activeTab === "services" && overview && (
              <div className="space-y-4">
                {/* 3A. Basic Registration Policy */}
                <PrismCard className="p-5 sm:p-6">
                  <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                    <SlidersHorizontal className="h-4 w-4 text-[#e85d2a]" />
                    账号注册策略
                  </h2>

                  <form onSubmit={(e) => void handleSaveSettings(e)} className="mt-4 space-y-4">
                    <div className="flex items-center justify-between gap-4 border-b border-black/[0.05] pb-3.5">
                      <div>
                        <div className="text-[13px] font-semibold text-[#141416]">允许新用户注册</div>
                        <div className="text-[12px] text-[#71717a]">
                          关闭后仅已有账号可登录（若数据库尚无任何用户，首个管理员引导注册不受限）。
                        </div>
                      </div>
                      <PrismSwitch
                        checked={regOpenDraft}
                        onChange={setRegOpenDraft}
                        color={VTL_PALETTE.emerald}
                        ariaLabel="允许新用户注册"
                      />
                    </div>

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-[13px] font-semibold text-[#141416]">
                          注册要求邮箱验证码
                          <span
                            className={`ml-2 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                              overview.settings.mailerConfigured
                                ? "bg-emerald-50 text-emerald-700"
                                : "bg-amber-50 text-amber-700"
                            }`}
                          >
                            {overview.settings.mailerConfigured ? "发信通道已就绪" : "未启用 SMTP"}
                          </span>
                        </div>
                        <div className="text-[12px] text-[#71717a]">
                          开启前请先在下方启用并测通内置 SMTP 发信服务。
                        </div>
                      </div>
                      <PrismSwitch
                        checked={verifyEmailDraft}
                        onChange={setVerifyEmailDraft}
                        color={VTL_PALETTE.cobalt}
                        ariaLabel="注册要求邮箱验证码"
                      />
                    </div>

                    <div className="flex justify-end pt-1">
                      <button
                        type="submit"
                        disabled={settingsBusy}
                        className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                      >
                        {settingsBusy ? "保存中…" : "保存注册策略"}
                      </button>
                    </div>
                  </form>
                </PrismCard>

                {/* 3B. Built-in Configurable SMTP Mailer */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex items-start justify-between gap-4">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                          <Mail className="h-4 w-4 text-[#1c57e8]" />
                          内置 SMTP 发信服务
                        </h2>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                            overview.smtp?.configured
                              ? "bg-emerald-50 text-emerald-700"
                              : "bg-black/[0.05] text-[#71717a]"
                          }`}
                        >
                          {overview.smtp?.configured
                            ? `运行中 · ${overview.smtp.host}:${overview.smtp.port}`
                            : "未启用"}
                        </span>
                        {overview.smtp?.passwordSet && (
                          <span className="rounded-full bg-[#1c57e8]/10 px-2 py-0.5 text-[10.5px] font-semibold text-[#1c57e8]">
                            授权码已加密存储
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        用于发送注册验证码等事务邮件（支持 QQ、163、企业邮、Cloudflare/Resend 等标准 SMTP，授权码 AES-GCM 加密入库，修改即刻热生效）。
                      </p>
                    </div>

                    <div className="flex shrink-0 items-center gap-2.5">
                      {!smtpEnabled && !smtpExpanded && (
                        <button
                          type="button"
                          onClick={() => setSmtpExpanded(true)}
                          className="h-8 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#52525b] hover:bg-[#f4f5f7]"
                        >
                          填写参数
                        </button>
                      )}
                      <PrismSwitch
                        checked={smtpEnabled}
                        onChange={(next) => {
                          setSmtpEnabled(next)
                          if (next) {
                            setSmtpExpanded(true)
                          } else if (overview.smtp?.enabled) {
                            void handleSaveSMTP(undefined, false)
                          }
                        }}
                        color={VTL_PALETTE.cobalt}
                        ariaLabel="启用内置 SMTP 发信"
                      />
                    </div>
                  </div>

                  <AnimatePresence initial={false}>
                    {(smtpEnabled || smtpExpanded) && (
                      <motion.form
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
                        onSubmit={(e) => void handleSaveSMTP(e)}
                        className="overflow-hidden"
                      >
                        <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                            <div className="sm:col-span-5">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                SMTP 服务器地址
                              </label>
                              <input
                                type="text"
                                value={smtpHost}
                                onChange={(e) => setSmtpHost(e.target.value)}
                                placeholder="例如 smtp.qq.com / smtp.163.com"
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                            <div className="sm:col-span-2">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                端口
                              </label>
                              <input
                                type="number"
                                min={1}
                                max={65535}
                                value={smtpPort}
                                onChange={(e) => setSmtpPort(e.target.value)}
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                            <div className="sm:col-span-5">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                加密传输方式
                              </label>
                              <PrismSelect
                                value={smtpTlsMode}
                                options={SMTP_TLS_OPTIONS}
                                onChange={setSmtpTlsMode}
                                fullWidth
                                ariaLabel="选择 SMTP 加密模式"
                              />
                            </div>
                          </div>

                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                            <div className="sm:col-span-6">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                登录账号（一般为发件邮箱地址）
                              </label>
                              <input
                                type="text"
                                value={smtpUsername}
                                onChange={(e) => setSmtpUsername(e.target.value)}
                                placeholder="noreply@example.com"
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                            <div className="sm:col-span-6">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                SMTP 授权码 / 密码
                              </label>
                              <input
                                type="password"
                                autoComplete="new-password"
                                value={smtpPassword}
                                onChange={(e) => setSmtpPassword(e.target.value)}
                                placeholder={
                                  overview.smtp?.passwordSet ? "已加密保存，留空表示不修改" : "输入邮箱客户端授权码"
                                }
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                              />
                            </div>
                          </div>

                          <div>
                            <button
                              type="button"
                              onClick={() => setSmtpAdvancedOpen((v) => !v)}
                              className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#52525b] hover:text-[#141416]"
                            >
                              <ChevronDown
                                className={`h-3.5 w-3.5 transition-transform ${
                                  smtpAdvancedOpen ? "rotate-180" : ""
                                }`}
                              />
                              发件人名称、每日限额与允许邮箱后缀（可选）
                            </button>

                            {smtpAdvancedOpen && (
                              <div className="mt-2.5 grid grid-cols-1 gap-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5 sm:grid-cols-12">
                                <div className="sm:col-span-4">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    发件人名称
                                  </label>
                                  <input
                                    type="text"
                                    value={smtpFromName}
                                    onChange={(e) => setSmtpFromName(e.target.value)}
                                    placeholder="Vantaloom"
                                    className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                                  />
                                </div>
                                <div className="sm:col-span-5">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    指定 From 邮箱（留空同登录账号）
                                  </label>
                                  <input
                                    type="email"
                                    value={smtpFrom}
                                    onChange={(e) => setSmtpFrom(e.target.value)}
                                    placeholder="默认同登录账号"
                                    className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                                  />
                                </div>
                                <div className="sm:col-span-3">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    每日发信上限
                                  </label>
                                  <input
                                    type="number"
                                    min={1}
                                    max={100000}
                                    value={smtpDailyLimit}
                                    onChange={(e) => setSmtpDailyLimit(e.target.value)}
                                    className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 font-mono text-[12px] outline-none focus:border-[#141416]"
                                  />
                                </div>
                                <div className="sm:col-span-12">
                                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                                    允许注册的邮箱后缀（留空使用内置主流白名单，填 * 允许任意域名）
                                  </label>
                                  <input
                                    type="text"
                                    value={smtpAllowedDomains}
                                    onChange={(e) => setSmtpAllowedDomains(e.target.value)}
                                    placeholder="留空默认 qq.com / 163.com / gmail.com / outlook.com 等主流邮箱；自建内部团队可填 company.com 或 *"
                                    className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                                  />
                                </div>
                              </div>
                            )}
                          </div>

                          <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
                            <button
                              type="button"
                              onClick={() => setSmtpTestModalOpen(true)}
                              className="inline-flex h-8.5 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                            >
                              <Send className="h-3.5 w-3.5 text-[#1c57e8]" />
                              发送测试邮件
                            </button>
                            <button
                              type="submit"
                              disabled={smtpSaveBusy}
                              className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                            >
                              {smtpSaveBusy ? "保存中…" : "保存并生效"}
                            </button>
                          </div>
                        </div>
                      </motion.form>
                    )}
                  </AnimatePresence>
                </PrismCard>

                {/* 3C. Metered Search Gateway Upstream */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                      <Search className="h-4 w-4 text-[#1f7a4c]" />
                      内置计量搜索网关（POST /api/search）
                    </h2>
                    {overview.search?.hasApiKey && (
                      <span className="rounded-full bg-[#1f7a4c]/10 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#1f7a4c]">
                        密钥已密封 ({overview.search.keyHint || "已配置"})
                      </span>
                    )}
                  </div>
                  <p className="mt-0.5 text-[12px] text-[#71717a]">
                    配置内置默认 Tavily 兼容搜索上游与 API 密钥（AES-GCM 加密入库，保存后无需重启立即生效）。
                  </p>

                  <form
                    onSubmit={(e) => void handleSaveSearch(e)}
                    className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-12 sm:items-end"
                  >
                    <div className="sm:col-span-6">
                      <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                        搜索接口地址
                      </label>
                      <input
                        type="url"
                        required
                        value={searchEndpoint}
                        onChange={(e) => setSearchEndpoint(e.target.value)}
                        placeholder="https://grok.2capi.com/v1/search"
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="sm:col-span-6">
                      <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                        上游 API Key
                      </label>
                      <input
                        type="password"
                        autoComplete="new-password"
                        value={searchApiKey}
                        onChange={(e) => setSearchApiKey(e.target.value)}
                        placeholder={
                          overview.search?.hasApiKey ? "已加密保存，留空保持不变" : "输入上游 Bearer / Tavily Key"
                        }
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="flex flex-wrap justify-end gap-2 sm:col-span-12">
                      <button
                        type="button"
                        disabled={searchTestBusy}
                        onClick={() => void handleProbeSearch()}
                        className="inline-flex h-8.5 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] disabled:opacity-45"
                      >
                        <RefreshCw className={`h-3.5 w-3.5 ${searchTestBusy ? "animate-spin" : ""}`} />
                        {searchTestBusy ? "探测中…" : "测试搜索连通性"}
                      </button>
                      <button
                        type="submit"
                        disabled={searchSaveBusy}
                        className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                      >
                        {searchSaveBusy ? "保存中…" : "保存搜索配置"}
                      </button>
                    </div>
                  </form>
                </PrismCard>

                {/* 3D. Vantaloom Runtime npm Update Package Mirror */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex items-start justify-between gap-4">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                          <Package className="h-4 w-4 text-[#7c3aed]" />
                          Vantaloom 本体 npm 更新包镜像（默认关闭）
                        </h2>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                            npmEnabled ? "bg-emerald-50 text-emerald-700" : "bg-black/[0.05] text-[#71717a]"
                          }`}
                        >
                          {npmEnabled
                            ? overview.npmMirror?.syncing
                              ? "正在拉取更新包…"
                              : overview.npmMirror?.latestVersion
                                ? `已缓存 v${overview.npmMirror.latestVersion}`
                                : "已开启待拉取"
                            : "默认已关闭"}
                        </span>
                      </div>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        开启后定时检测并预拉取 Vantaloom 最新 npm 运行时包（强校验官方 SHA-512 摘要）；客户端外部源较慢时可走{" "}
                        <code className="rounded bg-black/[0.05] px-1.5 py-0.5 font-mono text-[11.5px] text-[#141416]">
                          /api/npm-mirror
                        </code>{" "}
                        高速更新。
                      </p>
                    </div>

                    <PrismSwitch
                      checked={npmEnabled}
                      disabled={npmSaveBusy}
                      onChange={(next) => void saveNpmMirrorConfig(next)}
                      color={VTL_PALETTE.violet}
                      ariaLabel="开启 Vantaloom npm 更新包镜像"
                    />
                  </div>

                  <AnimatePresence initial={false}>
                    {npmEnabled && (
                      <motion.div
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
                        className="overflow-hidden"
                      >
                        <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12 sm:items-end">
                            <div className="sm:col-span-5">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                定时检测间隔
                              </label>
                              <PrismSelect
                                value={npmInterval}
                                options={NPM_INTERVAL_OPTIONS}
                                onChange={setNpmInterval}
                                fullWidth
                                ariaLabel="选择 npm 检测间隔"
                              />
                            </div>
                            <div className="sm:col-span-5">
                              <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                                上游拉取源
                              </label>
                              <PrismSelect
                                value={npmSource}
                                options={NPM_SOURCE_OPTIONS}
                                onChange={setNpmSource}
                                fullWidth
                                ariaLabel="选择 npm 上游源"
                              />
                            </div>
                            <div className="sm:col-span-2">
                              <button
                                type="button"
                                disabled={npmSaveBusy}
                                onClick={() => void saveNpmMirrorConfig(true)}
                                className="h-8.5 w-full rounded-[10px] border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#141416] hover:bg-[#f4f5f7] disabled:opacity-45"
                              >
                                保存参数
                              </button>
                            </div>
                          </div>

                          <div className="flex flex-wrap items-center justify-between gap-2.5">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="mr-1 text-[12px] font-semibold text-[#52525b]">预缓存平台：</span>
                              {NPM_PLATFORM_ITEMS.map((plat) => {
                                const active = npmPlatforms.includes(plat.id)
                                return (
                                  <button
                                    key={plat.id}
                                    type="button"
                                    onClick={() => toggleNpmPlatform(plat.id)}
                                    className={`h-7 rounded-full border px-2.5 text-[11.5px] font-semibold transition ${
                                      active
                                        ? "border-[#141416] bg-[#141416] text-white"
                                        : "border-black/[0.08] bg-white text-[#71717a]"
                                    }`}
                                  >
                                    {plat.label}
                                  </button>
                                )
                              })}
                            </div>

                            <div className="flex items-center gap-2">
                              {(overview.npmMirror?.totalDiskBytes ?? 0) > 0 && (
                                <button
                                  type="button"
                                  onClick={() => setConfirmClearNpmCache(true)}
                                  className="inline-flex h-8 items-center gap-1 rounded-full border border-rose-200 bg-rose-50 px-3 text-[11.5px] font-semibold text-rose-600 hover:bg-rose-100"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                  清空缓存
                                </button>
                              )}
                              <button
                                type="button"
                                disabled={npmSyncTriggerBusy || overview.npmMirror?.syncing}
                                onClick={() => void handleTriggerNpmSync()}
                                className="inline-flex h-8 items-center gap-1.5 rounded-full bg-[#141416] px-3.5 text-[11.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                              >
                                <RefreshCw
                                  className={`h-3.5 w-3.5 ${
                                    overview.npmMirror?.syncing || npmSyncTriggerBusy ? "animate-spin" : ""
                                  }`}
                                />
                                {overview.npmMirror?.syncing ? "正在拉取校验…" : "立即检测拉取"}
                              </button>
                            </div>
                          </div>

                          <div className="rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] px-3.5 py-3 text-[12px]">
                            <div className="flex flex-wrap items-center justify-between gap-2 text-[#52525b]">
                              <span>
                                本地占用：
                                <strong className="ml-1 font-mono text-[#141416]">
                                  {formatBytesText(overview.npmMirror?.totalDiskBytes ?? 0)}
                                </strong>
                                {overview.npmMirror?.latestVersion && (
                                  <span className="ml-3">
                                    最新缓存版本：
                                    <strong className="ml-1 font-mono text-[#1f7a4c]">
                                      v{overview.npmMirror.latestVersion}
                                    </strong>
                                  </span>
                                )}
                              </span>
                              <span className="font-mono text-[11px] text-[#8e8e94]">
                                最近检测：
                                {overview.npmMirror?.lastCheckAt
                                  ? formatTimeShort(overview.npmMirror.lastCheckAt)
                                  : "尚未执行"}
                              </span>
                            </div>

                            {overview.npmMirror?.lastError && (
                              <div className="mt-2 rounded-[8px] border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11.5px] text-rose-700">
                                上次同步提示：{overview.npmMirror.lastError}
                              </div>
                            )}

                            {(overview.npmMirror?.packages?.length ?? 0) > 0 && (
                              <div className="mt-2.5 flex flex-wrap gap-1.5">
                                {overview.npmMirror.packages.map((pkg) => (
                                  <span
                                    key={pkg.slot}
                                    className="inline-flex items-center gap-1.5 rounded-full border border-black/[0.07] bg-white px-2.5 py-1 font-mono text-[11px] text-[#141416]"
                                  >
                                    <span className="font-bold">{pkg.slot}</span>
                                    <span className="text-[#1f7a4c]">v{pkg.version}</span>
                                    <span className="text-[#8e8e94]">{formatBytesText(pkg.sizeBytes)}</span>
                                  </span>
                                ))}
                              </div>
                            )}
                          </div>
                        </div>
                      </motion.div>
                    )}
                  </AnimatePresence>
                </PrismCard>

                {/* 3E. Hub Self-Update (GitHub Release) */}
                <PrismCard className="p-5 sm:p-6">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div>
                      <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                        <DownloadCloud className="h-4 w-4 text-[#1f7a4c]" />
                        Hub 版本与在线自更新
                      </h2>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        当前版本 <code className="font-mono font-semibold text-[#141416]">v{overview.version}</code>
                        {" · "}
                        {overview.supervised ? "常驻看门狗守护中（更新后自动无缝拉起）" : "单进程模式"}
                      </p>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <PrismSelect
                        value={mirrorDraft}
                        options={MIRROR_OPTIONS}
                        onChange={(v) => setMirrorDraft(v)}
                        ariaLabel="选择 GitHub 更新源"
                      />
                      <button
                        type="button"
                        disabled={checkingUpdate}
                        onClick={() => void handleCheckUpdate()}
                        className="inline-flex h-8.5 items-center gap-1.5 rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] disabled:opacity-45"
                      >
                        <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? "animate-spin" : ""}`} />
                        检查更新
                      </button>
                    </div>
                  </div>

                  {releaseCheck && (
                    <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] px-4 py-3">
                      <div className="text-[12.5px]">
                        <span className="font-semibold text-[#141416]">远端最新：v{releaseCheck.latestVersion}</span>
                        <span className="ml-2 text-[#71717a]">
                          {releaseCheck.hasUpdate ? "发现可升级新版本（强制校验 SHA-256）" : "已是最新版本"}
                        </span>
                      </div>
                      {releaseCheck.hasUpdate && (
                        <button
                          type="button"
                          disabled={applyingUpdate}
                          onClick={() => void handleApplyUpdate()}
                          className="h-8.5 rounded-full bg-[#1f7a4c] px-4 text-[12px] font-semibold text-white transition hover:opacity-90 disabled:opacity-45"
                        >
                          {applyingUpdate ? "正在下载校验…" : `立即升级至 v${releaseCheck.latestVersion}`}
                        </button>
                      )}
                    </div>
                  )}
                </PrismCard>
              </div>
            )}

            {/* ── TAB 4: Emergency Account Rescue (Compromised Admin Recovery) ── */}
            {activeTab === "rescue" && (
              <div className="space-y-4">
                <PrismCard className="p-5">
                  <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                    <div>
                      <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                        <ShieldAlert className="h-4 w-4 text-[#e85d2a]" />
                        应急账号接管与权限重置
                      </h2>
                      <p className="mt-0.5 text-[12px] text-[#71717a]">
                        专用于管理员账号被盗、2FA 遗失或高危账号封停。撤销权限、改密与禁用均会立即作废该账号存量会话。
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => void reloadUsersAndOverview()}
                      className="inline-flex h-8 shrink-0 items-center gap-1.5 self-start rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] sm:self-auto"
                    >
                      <RefreshCw className="h-3.5 w-3.5" />
                      刷新列表
                    </button>
                  </div>

                  <div className="mt-4 flex flex-col gap-2.5 sm:flex-row sm:items-center">
                    <div className="relative flex-1">
                      <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[#8e8e94]" />
                      <input
                        type="text"
                        value={userSearch}
                        onChange={(e) => setUserSearch(e.target.value)}
                        placeholder="搜索用户名、邮箱或 ID…"
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white pl-8.5 pr-3 text-[12.5px] text-[#141416] outline-none transition focus:border-[#141416]"
                      />
                    </div>
                    <PrismSelect
                      value={userFilter}
                      options={[
                        { value: "all", label: `全部账号 (${users.length})` },
                        {
                          value: "admin",
                          label: `管理员 (${users.filter((u) => u.isAdmin).length})`,
                          dotColor: VTL_PALETTE.vermilion,
                        },
                        {
                          value: "disabled",
                          label: `已禁用 (${users.filter((u) => u.disabled).length})`,
                          dotColor: VTL_PALETTE.rose,
                        },
                      ]}
                      onChange={(v) => setUserFilter(v)}
                      ariaLabel="筛选用户类型"
                    />
                  </div>

                  <div className="mt-3 divide-y divide-black/[0.06] rounded-[16px] border border-black/[0.06] bg-white">
                    {filteredUsers.length === 0 ? (
                      <div className="py-10 text-center text-[12.5px] text-[#8e8e94]">没有匹配的账号</div>
                    ) : (
                      filteredUsers.map((u) => {
                        const expanded = expandedUserId === u.id
                        return (
                          <div key={u.id} className="transition-colors">
                            <button
                              type="button"
                              onClick={() => setExpandedUserId(expanded ? null : u.id)}
                              className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left hover:bg-[#f8f9fb]"
                            >
                              <div className="flex min-w-0 items-center gap-3">
                                <span
                                  className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[12px] font-bold text-white ${
                                    u.disabled
                                      ? "bg-rose-500"
                                      : u.isAdmin
                                        ? "bg-[#e85d2a]"
                                        : "bg-[#141416]"
                                  }`}
                                >
                                  {(u.name || u.email || "?").slice(0, 1).toUpperCase()}
                                </span>
                                <div className="min-w-0">
                                  <div className="flex flex-wrap items-center gap-1.5">
                                    <span className="truncate text-[13px] font-bold text-[#141416]">{u.name}</span>
                                    {u.isAdmin && (
                                      <span className="rounded-full bg-[#e85d2a]/12 px-2 py-0.5 text-[10.5px] font-bold text-[#e85d2a]">
                                        管理员
                                      </span>
                                    )}
                                    {u.disabled && (
                                      <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10.5px] font-bold text-rose-700">
                                        已禁用
                                      </span>
                                    )}
                                    {u.twoFactorEnabled && (
                                      <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10.5px] font-semibold text-emerald-700">
                                        2FA
                                      </span>
                                    )}
                                  </div>
                                  <div className="truncate font-mono text-[11.5px] text-[#71717a]">
                                    {u.email} · {u.machineCount} 台设备
                                  </div>
                                </div>
                              </div>

                              <ChevronDown
                                className={`h-4 w-4 shrink-0 text-[#8e8e94] transition-transform ${
                                  expanded ? "rotate-180" : ""
                                }`}
                              />
                            </button>

                            <AnimatePresence initial={false}>
                              {expanded && (
                                <motion.div
                                  initial={{ height: 0, opacity: 0 }}
                                  animate={{ height: "auto", opacity: 1 }}
                                  exit={{ height: 0, opacity: 0 }}
                                  transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
                                  className="overflow-hidden border-t border-black/[0.05] bg-[#f8f9fb]"
                                >
                                  <div className="flex flex-wrap items-center gap-2 px-4 py-3">
                                    <button
                                      type="button"
                                      onClick={() =>
                                        setConfirmAdminToggle({ user: u, nextAdmin: !u.isAdmin })
                                      }
                                      className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                                    >
                                      {u.isAdmin ? (
                                        <>
                                          <ShieldOff className="h-3.5 w-3.5 text-[#e85d2a]" />
                                          撤销管理员
                                        </>
                                      ) : (
                                        <>
                                          <UserCheck className="h-3.5 w-3.5 text-[#1f7a4c]" />
                                          设为管理员
                                        </>
                                      )}
                                    </button>

                                    <button
                                      type="button"
                                      disabled={userActionBusy === `dis-${u.id}`}
                                      onClick={() => void handleToggleUserDisabled(u)}
                                      className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-[12px] font-semibold transition ${
                                        u.disabled
                                          ? "border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                                          : "border-amber-200 bg-amber-50 text-amber-800 hover:bg-amber-100"
                                      }`}
                                    >
                                      <UserX className="h-3.5 w-3.5" />
                                      {u.disabled ? "解禁账号" : "禁用并踢下线"}
                                    </button>

                                    <button
                                      type="button"
                                      onClick={() => {
                                        setPwTargetUser(u)
                                        setNewPasswordInput("")
                                      }}
                                      className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                                    >
                                      <KeyRound className="h-3.5 w-3.5 text-[#1c57e8]" />
                                      强制改密
                                    </button>

                                    {u.twoFactorEnabled && (
                                      <button
                                        type="button"
                                        onClick={() => setConfirmReset2FATarget(u)}
                                        className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                                      >
                                        <ShieldOff className="h-3.5 w-3.5 text-[#71717a]" />
                                        清除 2FA
                                      </button>
                                    )}

                                    <button
                                      type="button"
                                      onClick={() => setConfirmRevokeTarget(u)}
                                      className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#52525b] transition hover:bg-[#f4f5f7]"
                                    >
                                      <LogOut className="h-3.5 w-3.5" />
                                      踢出全部会话
                                    </button>

                                    <button
                                      type="button"
                                      onClick={() => setConfirmDeleteTarget(u)}
                                      className="ml-auto inline-flex h-8 items-center gap-1.5 rounded-full border border-rose-200 bg-rose-50 px-3 text-[12px] font-semibold text-rose-600 transition hover:bg-rose-100"
                                    >
                                      <Trash2 className="h-3.5 w-3.5" />
                                      删除账号
                                    </button>
                                  </div>
                                </motion.div>
                              )}
                            </AnimatePresence>
                          </div>
                        )
                      })
                    )}
                  </div>
                </PrismCard>
              </div>
            )}
          </div>
        )}
      </main>

      {/* ── SMTP Test Send Modal ── */}
      <PrismModal
        open={smtpTestModalOpen}
        title="发送 SMTP 连通性测试邮件"
        subtitle="将使用当前表单填写的 SMTP 参数（若授权码留空则使用已加密保存的授权码）发送一封测试邮件。"
        onClose={() => setSmtpTestModalOpen(false)}
        maxWidthClass="max-w-[420px]"
      >
        <form onSubmit={(e) => void handleSendTestMail(e)} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              测试收件邮箱地址
            </label>
            <input
              type="email"
              required
              autoFocus
              value={smtpTestTo}
              onChange={(e) => setSmtpTestTo(e.target.value)}
              placeholder="name@example.com"
              className="h-9.5 w-full rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setSmtpTestModalOpen(false)}
              className="h-9 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={!smtpTestTo.trim() || smtpTestBusy}
              className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white disabled:opacity-45"
            >
              <Send className="h-3.5 w-3.5" />
              {smtpTestBusy ? "正在投递…" : "立即发送"}
            </button>
          </div>
        </form>
      </PrismModal>

      {/* ── Clear npm Cache Confirmation ── */}
      <PrismConfirmDialog
        open={confirmClearNpmCache}
        title="确认清空本地缓存的 Vantaloom 更新包？"
        description="将移除磁盘上已预拉取的 Vantaloom npm 压缩包文件；若定时镜像仍处于开启状态，下次周期检测将重新拉取最新版本。"
        confirmLabel="确认清空"
        tone="warning"
        busy={npmClearBusy}
        onCancel={() => setConfirmClearNpmCache(false)}
        onConfirm={handleConfirmClearNpm}
      />

      {/* ── One-Time Recovery Codes Modal ── */}
      <PrismModal
        open={Boolean(recoveryModalCodes)}
        title="请妥善保存 8 个一次性恢复码"
        subtitle="当手机验证器遗失时，每个恢复码可替代动态码解锁一次本机运维台。"
        onClose={() => setRecoveryModalCodes(null)}
      >
        <div className="grid grid-cols-2 gap-2 rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] p-3.5 font-mono text-[13px] font-bold text-[#141416]">
          {(recoveryModalCodes ?? []).map((c) => (
            <div key={c} className="rounded-[8px] bg-white px-3 py-1.5 text-center shadow-2xs">
              {c}
            </div>
          ))}
        </div>
        <div className="mt-4 flex items-center justify-end gap-2">
          <button
            type="button"
            onClick={() => {
              void navigator.clipboard?.writeText((recoveryModalCodes ?? []).join("\n"))
              setCopiedRecovery(true)
              window.setTimeout(() => setCopiedRecovery(false), 1800)
            }}
            className="inline-flex h-9 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416] hover:bg-[#f4f5f7]"
          >
            {copiedRecovery ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
            {copiedRecovery ? "已复制全部" : "复制全部"}
          </button>
          <button
            type="button"
            onClick={() => setRecoveryModalCodes(null)}
            className="h-9 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white hover:bg-[#27272a]"
          >
            我已保存，继续
          </button>
        </div>
      </PrismModal>

      {/* ── Password Reset Modal ── */}
      <PrismModal
        open={Boolean(pwTargetUser)}
        title={pwTargetUser ? `强制重置「${pwTargetUser.name}」密码` : "重置密码"}
        subtitle="重置后该账号所有已登录会话与在线设备连接将立即失效。"
        onClose={() => setPwTargetUser(null)}
        maxWidthClass="max-w-[420px]"
      >
        <form onSubmit={(e) => void handleConfirmPasswordReset(e)} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              输入新登录密码（至少 8 位）
            </label>
            <input
              type="password"
              autoFocus
              minLength={8}
              maxLength={72}
              value={newPasswordInput}
              onChange={(e) => setNewPasswordInput(e.target.value)}
              placeholder="至少 8 位字符"
              className="h-9.5 w-full rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setPwTargetUser(null)}
              className="h-9 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={newPasswordInput.length < 8 || Boolean(userActionBusy)}
              className="h-9 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white disabled:opacity-45"
            >
              确认重置密码
            </button>
          </div>
        </form>
      </PrismModal>

      {/* ── Custom Confirmation Dialogs (Zero Native Dialogs) ── */}
      <PrismConfirmDialog
        open={confirmGlobalRevoke}
        title="确认应急吊销全站所有会话？"
        description="全站所有用户（含管理员与已绑定机器）当前持有的登录令牌将立即作废，活跃信令与中继连接将被强制断开。不会影响任何账号已绑定的 2FA 密钥。"
        confirmLabel="立即全站吊销"
        tone="danger"
        busy={globalRevokeBusy}
        onCancel={() => setConfirmGlobalRevoke(false)}
        onConfirm={handleGlobalRevoke}
      />

      <PrismConfirmDialog
        open={Boolean(confirmAdminToggle)}
        title={
          confirmAdminToggle?.nextAdmin
            ? `授予「${confirmAdminToggle.user.name}」管理员权限？`
            : `强制撤销「${confirmAdminToggle?.user.name ?? ""}」的管理员权限？`
        }
        description={
          confirmAdminToggle?.nextAdmin
            ? "该账号将可进入对外管理后台执行日常运营操作。"
            : "撤销后该账号立即降为普通用户，且其当前持有的所有令牌与活跃连接将同步作废，适用于管理员账号被盗时的紧急止损。"
        }
        confirmLabel={confirmAdminToggle?.nextAdmin ? "确认授权" : "立即撤销并踢下线"}
        tone={confirmAdminToggle?.nextAdmin ? "primary" : "warning"}
        busy={Boolean(userActionBusy)}
        onCancel={() => setConfirmAdminToggle(null)}
        onConfirm={handleConfirmAdminRole}
      />

      <PrismConfirmDialog
        open={Boolean(confirmReset2FATarget)}
        title={`清除「${confirmReset2FATarget?.name ?? ""}」的 2FA 绑定？`}
        description="清除后该账号恢复仅密码登录，并立即作废其现有登录态（建议同时配合强制改密）。"
        confirmLabel="确认清除 2FA"
        tone="warning"
        busy={Boolean(userActionBusy)}
        onCancel={() => setConfirmReset2FATarget(null)}
        onConfirm={handleConfirmReset2FA}
      />

      <PrismConfirmDialog
        open={Boolean(confirmRevokeTarget)}
        title={`踢出「${confirmRevokeTarget?.name ?? ""}」的全部会话？`}
        description="该账号已签发的所有 JWT 令牌立即失效，名下在线机器将断开重连认证。"
        confirmLabel="确认踢下线"
        tone="warning"
        busy={Boolean(userActionBusy)}
        onCancel={() => setConfirmRevokeTarget(null)}
        onConfirm={handleConfirmRevokeUser}
      />

      <PrismConfirmDialog
        open={Boolean(confirmDeleteTarget)}
        title={`彻底删除账号「${confirmDeleteTarget?.name ?? ""}」？`}
        description={`将永久删除 ${confirmDeleteTarget?.email ?? ""} 及其名下设备绑定记录，此操作不可恢复。`}
        confirmLabel="永久删除"
        tone="danger"
        busy={Boolean(userActionBusy)}
        onCancel={() => setConfirmDeleteTarget(null)}
        onConfirm={handleConfirmDeleteUser}
      />
    </div>
  )
}
