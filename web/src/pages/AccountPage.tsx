import { useCallback, useEffect, useId, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Activity,
  AlertTriangle,
  ArrowDownUp,
  ArrowLeft,
  ArrowUpRight,
  BookOpen,
  Check,
  Cloud,
  Cpu,
  CreditCard,
  Edit3,
  ExternalLink,
  Gauge,
  HardDrive,
  Laptop,
  LayoutGrid,
  MessageSquare,
  Monitor,
  Puzzle,
  RefreshCw,
  Search,
  Server,
  Settings,
  Shield,
  ShieldCheck,
  Smartphone,
  Ticket,
  Trash2,
  Users,
  Wrench,
  X,
  Zap,
  type LucideIcon,
} from "lucide-react"

import { AuthCard } from "../components/account/AuthCard"
import { HubBillingView, HubCommunityView } from "../components/account/HubBillingCommunityViews"
import { HubSettingsView } from "../components/account/HubSettingsView"
import { AdminCommerceView } from "../components/admin/AdminCommerceView"
import { AdminOfficialView } from "../components/admin/AdminOfficialView"
import { AdminOpsView } from "../components/admin/AdminOpsView"
import { AdminOverviewView } from "../components/admin/AdminOverviewView"
import { AdminUsersMachinesView } from "../components/admin/AdminUsersMachinesView"
import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import {
  CookieShapeSvg,
  PRISM_EASE_OUT_BACK,
  PRISM_EASE_STANDARD,
  PRISM_SPRING_PRESS,
  PrismCard,
  PrismNavigationDock,
  PrismNavigationSidebar,
  PrismSelect,
  VTL_PALETTE,
  type PrismModeSwitcherConfig,
  type PrismNavItem,
} from "../components/prism/PrismPrimitives"
import { useLocale } from "../i18n/LocaleContext"
import { type TelemetryReport } from "../lib/adminApi"
import {
  clearAuth,
  deleteMachine,
  fetchBillingUsage,
  fetchCloudSpace,
  fetchIssues,
  fetchMachines,
  fetchMe,
  fetchOfficialCatalog,
  fetchRelayTraffic,
  fetchShares,
  fetchTwoFactorStatus,
  fetchUserPreferences,
  formatDataVolume,
  formatRelativeTime,
  formatSpeed,
  launchCloudSpace,
  machineNetChips,
  microToUsd,
  pathLabel,
  reactivateHubConnections,
  renameMachine,
  updateConnectionPrefs,
  type CloudSpaceMachine,
  type CloudSpaceStatus,
  type ConnectionPrefs,
  type IssueItem,
  type Machine,
  type OfficialCatalog,
  type RelayTrafficStats,
  type ShareItem,
  type TwoFactorStatus,
  type UsagePoint,
  type User,
} from "../lib/hubApi"

type ConsoleTab = "dashboard" | "machines" | "cloud-space" | "billing" | "community" | "settings"
type AdminTab = "admin-overview" | "admin-users" | "admin-official" | "admin-commerce" | "admin-ops"
type AnyNavTab = ConsoleTab | AdminTab
type FoldMode = "mobile" | "medium" | "desktop"

function useViewportWidth(): number {
  const [w, setW] = useState(() => (typeof window === "undefined" ? 1280 : window.innerWidth))
  useEffect(() => {
    const onResize = () => setW(window.innerWidth)
    window.addEventListener("resize", onResize)
    return () => window.removeEventListener("resize", onResize)
  }, [])
  return w
}

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

// ── Edge-to-edge full-bleed bottom area wave (matches FlClash 图二) ─────────
function FullBleedWaveSvg({
  series,
  color,
  height = 78,
}: {
  series: number[]
  color: string
  height?: number
}) {
  const gradId = useId()
  const vals = series.length >= 2 ? series : [12, 18, 15, 42, 68, 64, 58, 52, 46]
  const max = Math.max(...vals, 1)
  const min = Math.min(...vals, 0)
  const span = Math.max(max - min, 1)
  const w = 240
  const h = 80
  const coords = vals.map((v, idx) => ({
    x: (idx / (vals.length - 1)) * w,
    y: h - 10 - ((v - min) / span) * (h - 22),
  }))

  let line = `M ${coords[0]!.x.toFixed(1)},${coords[0]!.y.toFixed(1)}`
  for (let i = 0; i < coords.length - 1; i++) {
    const p0 = coords[i]!
    const p1 = coords[i + 1]!
    const cx = ((p0.x + p1.x) / 2).toFixed(1)
    line += ` C ${cx},${p0.y.toFixed(1)} ${cx},${p1.y.toFixed(1)} ${p1.x.toFixed(1)},${p1.y.toFixed(1)}`
  }
  const area = `${line} L ${w},${h} L 0,${h} Z`

  return (
    <div
      className="pointer-events-none absolute inset-x-0 bottom-0"
      style={{ height }}
      aria-hidden="true"
    >
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className="block h-full w-full">
        <defs>
          <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity="0.22" />
            <stop offset="100%" stopColor={color} stopOpacity="0.04" />
          </linearGradient>
        </defs>
        <path d={area} fill={`url(#${gradId})`} />
        <path
          d={line}
          fill="none"
          stroke={color}
          strokeWidth="2.4"
          vectorEffect="non-scaling-stroke"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </div>
  )
}

// ── Clean SVG Pie Chart displaying remaining quota fraction ─────────────────
function RemainingPieChart({
  remainingRatio,
  color,
  size = 44,
}: {
  remainingRatio: number
  color: string
  size?: number
}) {
  const clamped = Math.max(0, Math.min(1, remainingRatio))
  const r = 10
  const circumference = 2 * Math.PI * r
  const dash = clamped * circumference

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 40 40"
      className="-rotate-90 shrink-0"
      aria-hidden="true"
    >
      <circle cx="20" cy="20" r="19" fill="#f1f2f5" />
      <motion.circle
        cx="20"
        cy="20"
        r={r}
        fill="transparent"
        stroke={color}
        strokeWidth="20"
        strokeDasharray={`${dash.toFixed(2)} ${circumference.toFixed(2)}`}
        initial={{ strokeDasharray: `0 ${circumference.toFixed(2)}` }}
        animate={{ strokeDasharray: `${dash.toFixed(2)} ${circumference.toFixed(2)}` }}
        transition={{ duration: 0.55, ease: PRISM_EASE_STANDARD }}
      />
      <circle cx="20" cy="20" r="6" fill="#ffffff" />
    </svg>
  )
}

export function AccountPage({
  onNavigate,
}: {
  onNavigate: (page: "home" | "docs" | "extensions" | "account", hash?: string) => void
}) {
  const { locale, t } = useLocale()
  const viewportWidth = useViewportWidth()

  const foldMode: FoldMode =
    viewportWidth < 640 ? "mobile" : viewportWidth < 1040 ? "medium" : "desktop"
  const isMobileSplit = viewportWidth < 768

  // Sidebar collapse & overlay state
  const [desktopSidebarExpanded, setDesktopSidebarExpanded] = useState(true)
  const [overlaySidebarOpen, setOverlaySidebarOpen] = useState(false)

  // Hub reactivation button cooldown state (backend-ready 60s cooldown)
  const [reactivating, setReactivating] = useState(false)
  const [reactivateCooldown, setReactivateCooldown] = useState(0)
  const [reactivateSpin, setReactivateSpin] = useState(0)
  const [reactivateBanner, setReactivateBanner] = useState<string | null>(null)

  // Auth & console state (ALL hooks strictly before any early return)
  const [user, setUser] = useState<User | null>(null)
  const [authChecked, setAuthChecked] = useState(false)
  const [consoleMode, setConsoleMode] = useState<"user" | "admin">("user")
  const [activeTab, setActiveTab] = useState<ConsoleTab>("dashboard")
  const [activeAdminTab, setActiveAdminTab] = useState<AdminTab>("admin-overview")
  const [drilledAdminUser, setDrilledAdminUser] = useState<User | null>(null)
  const [drilledTelemetryReport, setDrilledTelemetryReport] = useState<TelemetryReport | null>(null)
  const [adminRefreshKey, setAdminRefreshKey] = useState(0)
  const [refreshing, setRefreshing] = useState(false)

  const [machines, setMachines] = useState<Machine[]>([])
  const [machineQuery, setMachineQuery] = useState("")
  const [selectedMachineId, setSelectedMachineId] = useState<string | null>(null)
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameDraft, setRenameDraft] = useState("")
  const [machineBusy, setMachineBusy] = useState(false)

  const [relayTraffic, setRelayTraffic] = useState<RelayTrafficStats | null>(null)
  const [cloudStatus, setCloudStatus] = useState<CloudSpaceStatus | null>(null)
  const [cloudMachines, setCloudMachines] = useState<CloudSpaceMachine[]>([])
  const [launchingId, setLaunchingId] = useState<string | null>(null)
  const [launchNotice, setLaunchNotice] = useState<{ url: string; expiresAt: string; demo: boolean } | null>(null)

  const [catalog, setCatalog] = useState<OfficialCatalog | null>(null)
  const [usageRange, setUsageRange] = useState<"24h" | "7d" | "30d">("7d")
  const [usagePoints, setUsagePoints] = useState<UsagePoint[]>([])

  const [shares, setShares] = useState<ShareItem[]>([])
  const [issues, setIssues] = useState<IssueItem[]>([])

  const [prefs, setPrefs] = useState<ConnectionPrefs>({
    direct: true,
    p2p: true,
    relay: true,
    priorityOrder: ["direct", "p2p", "relay"],
    syncModels: true,
  })
  const [prefsSaving, setPrefsSaving] = useState(false)
  const [prefsWarning, setPrefsWarning] = useState<string | null>(null)

  const [twoFactor, setTwoFactor] = useState<TwoFactorStatus>({
    enabled: false,
    recoveryRemaining: 0,
    minRuntimeVersion: "0.23.12",
  })

  useEffect(() => {
    let alive = true
    void fetchMe().then((res) => {
      if (!alive) return
      if (res) setUser(res.user)
      setAuthChecked(true)
    })
    return () => {
      alive = false
    }
  }, [])

  useEffect(() => {
    if (reactivateCooldown <= 0) return
    const timer = window.setInterval(() => {
      setReactivateCooldown((prev) => (prev <= 1 ? 0 : prev - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [reactivateCooldown])

  const loadAllConsoleData = useCallback(async () => {
    setRefreshing(true)
    try {
      const [mRes, csRes, catRes, usageRes, shRes, issRes, prefRes, tfRes, relayRes] = await Promise.all([
        fetchMachines(),
        fetchCloudSpace(),
        fetchOfficialCatalog(),
        fetchBillingUsage(usageRange),
        fetchShares(),
        fetchIssues(),
        fetchUserPreferences(),
        fetchTwoFactorStatus(),
        fetchRelayTraffic(),
      ])
      setMachines(mRes.machines)
      setSelectedMachineId((cur) => {
        if (cur && mRes.machines.some((m) => m.id === cur)) return cur
        return mRes.machines[0]?.id ?? null
      })
      setCloudStatus(csRes.status)
      setCloudMachines(csRes.machines)
      setCatalog(catRes.catalog)
      setUsagePoints(usageRes.points)
      setShares(shRes.shares)
      setIssues(issRes.issues)
      setPrefs(prefRes.prefs)
      setTwoFactor(tfRes.status)
      setRelayTraffic(relayRes.data)
    } finally {
      setRefreshing(false)
    }
  }, [usageRange])

  useEffect(() => {
    if (!user) return
    window.scrollTo({ top: 0 })
    void loadAllConsoleData()
  }, [user, loadAllConsoleData])

  useEffect(() => {
    if (!user) return
    void fetchBillingUsage(usageRange).then((res) => setUsagePoints(res.points))
  }, [user, usageRange])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOverlaySidebarOpen(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const onlineMachines = useMemo(() => machines.filter((m) => m.status === "online"), [machines])

  const cloudMachineById = useMemo(() => {
    const map = new Map<string, CloudSpaceMachine>()
    for (const cm of cloudMachines) map.set(cm.id, cm)
    return map
  }, [cloudMachines])

  const filteredMachines = useMemo(() => {
    const q = machineQuery.trim().toLowerCase()
    if (!q) return machines
    return machines.filter((m) =>
      [m.name, m.platform, m.arch, m.localIp, m.publicIp ?? ""].join(" ").toLowerCase().includes(q),
    )
  }, [machines, machineQuery])

  const selectedMachine = useMemo(
    () => machines.find((m) => m.id === selectedMachineId) ?? filteredMachines[0] ?? null,
    [machines, selectedMachineId, filteredMachines],
  )

  const handleReactivateConnections = async () => {
    if (reactivating || reactivateCooldown > 0) return
    setReactivating(true)
    setReactivateSpin((c) => c + 1)
    setReactivateBanner(null)
    try {
      const res = await reactivateHubConnections()
      setReactivateCooldown(res.cooldownSeconds || 60)
      setReactivateBanner(
        t(
          `Reactivated ${res.triggeredCount} machine connections`,
          `已触发 ${res.triggeredCount} 台机器重新激活连接`,
        ),
      )
      await loadAllConsoleData()
    } finally {
      setReactivating(false)
    }
  }

  const handleUpdatePrefs = async (patch: Partial<ConnectionPrefs>) => {
    const prev = prefs
    const nextOrder = patch.priorityOrder ?? prefs.priorityOrder
    setPrefs({
      ...prefs,
      ...patch,
      priorityOrder: nextOrder,
      direct: nextOrder.includes("direct"),
      p2p: nextOrder.includes("p2p"),
      relay: nextOrder.includes("relay"),
    })
    setPrefsSaving(true)
    setPrefsWarning(null)
    try {
      const res = await updateConnectionPrefs(patch)
      setPrefs(res.prefs)
      if (!res.applied) {
        setPrefsWarning(
          t(
            "A newer preference change was written from another device; refreshed to latest state.",
            "另一台设备刚刚写入了更新的偏好设置，已同步到最新状态。",
          ),
        )
      }
    } catch (err) {
      setPrefs(prev)
      setPrefsWarning(err instanceof Error ? err.message : t("Failed to save preference", "保存偏好失败"))
    } finally {
      setPrefsSaving(false)
    }
  }

  const handleRenameMachine = async (id: string) => {
    if (!renameDraft.trim()) return
    setMachineBusy(true)
    try {
      await renameMachine(id, renameDraft)
      const res = await fetchMachines()
      setMachines(res.machines)
      setRenamingId(null)
    } finally {
      setMachineBusy(false)
    }
  }

  const handleDeleteMachine = async (id: string) => {
    setMachineBusy(true)
    try {
      await deleteMachine(id)
      const [mRes, csRes] = await Promise.all([fetchMachines(), fetchCloudSpace()])
      setMachines(mRes.machines)
      setCloudMachines(csRes.machines)
      setSelectedMachineId(mRes.machines[0]?.id ?? null)
    } finally {
      setMachineBusy(false)
    }
  }

  const handleLaunchCloudSpace = async (machineId: string) => {
    setLaunchingId(machineId)
    setLaunchNotice(null)
    try {
      const res = await launchCloudSpace(machineId)
      setLaunchNotice(res)
      const cs = await fetchCloudSpace()
      setCloudStatus(cs.status)
      // Directly open the issued Cloud Space URL in a new tab (works in both live and preview)
      window.open(res.url, "_blank", "noopener,noreferrer")
    } finally {
      setLaunchingId(null)
    }
  }

  const handleSignOut = () => {
    clearAuth()
    setUser(null)
    setConsoleMode("user")
    setActiveTab("dashboard")
    setActiveAdminTab("admin-overview")
    setDrilledAdminUser(null)
    setDrilledTelemetryReport(null)
  }

  const effectiveMode: "user" | "admin" = user?.isAdmin ? consoleMode : "user"

  const navItems: PrismNavItem<ConsoleTab>[] = [
    {
      id: "dashboard",
      label: t("Dashboard", "仪表盘"),
      shortLabel: t("Home", "仪表盘"),
      icon: LayoutGrid,
      accent: VTL_PALETTE.vermilion,
    },
    {
      id: "machines",
      label: t("Machines", "机器"),
      shortLabel: t("Nodes", "机器"),
      icon: Monitor,
      badge: `${onlineMachines.length}/${machines.length}`,
      accent: VTL_PALETTE.emerald,
    },
    {
      id: "cloud-space",
      label: t("Cloud Space", "云空间"),
      shortLabel: t("Cloud", "云空间"),
      icon: Cloud,
      accent: VTL_PALETTE.cobalt,
    },
    {
      id: "billing",
      label: t("Usage & Plans", "用量与套餐"),
      shortLabel: t("Usage", "用量"),
      icon: CreditCard,
      accent: VTL_PALETTE.violet,
    },
    {
      id: "community",
      label: t("Shares & Feedback", "分享反馈"),
      shortLabel: t("Share", "反馈"),
      icon: MessageSquare,
      accent: VTL_PALETTE.amber,
    },
    {
      id: "settings",
      label: t("Settings", "设置"),
      shortLabel: t("Settings", "设置"),
      icon: Settings,
      accent: VTL_PALETTE.obsidian,
    },
  ]

  const adminNavItems: PrismNavItem<AdminTab>[] = [
    {
      id: "admin-overview",
      label: t("Overview", "运营总览"),
      shortLabel: t("Overview", "总览"),
      icon: Gauge,
      accent: VTL_PALETTE.vermilion,
    },
    {
      id: "admin-users",
      label: t("Users", "用户管理"),
      shortLabel: t("Users", "用户"),
      icon: Users,
      accent: VTL_PALETTE.emerald,
    },
    {
      id: "admin-official",
      label: t("Official AI", "官方渠道"),
      shortLabel: t("AI", "渠道"),
      icon: Cpu,
      accent: VTL_PALETTE.cobalt,
    },
    {
      id: "admin-commerce",
      label: t("Plans & Codes", "套餐与卡密"),
      shortLabel: t("Plans", "卡密"),
      icon: Ticket,
      accent: VTL_PALETTE.violet,
    },
    {
      id: "admin-ops",
      label: t("Issues & Telemetry", "反馈与诊断"),
      shortLabel: t("Ops", "运维"),
      icon: Wrench,
      accent: VTL_PALETTE.amber,
    },
  ]

  const currentNavItems: PrismNavItem<AnyNavTab>[] =
    effectiveMode === "admin" ? adminNavItems : navItems
  const currentActiveNavId: AnyNavTab =
    effectiveMode === "admin" ? activeAdminTab : activeTab

  const handleSelectNav = (id: AnyNavTab) => {
    if (effectiveMode === "admin") {
      setActiveAdminTab(id as AdminTab)
      if (id !== "admin-users") setDrilledAdminUser(null)
      if (id !== "admin-ops") setDrilledTelemetryReport(null)
    } else {
      setActiveTab(id as ConsoleTab)
    }
  }

  const modeSwitcher: PrismModeSwitcherConfig | undefined = user?.isAdmin
    ? {
      mode: effectiveMode,
      userLabel: t("User", "个人"),
      adminLabel: t("Admin", "管理"),
      onChange: (nextMode) => {
        setConsoleMode(nextMode)
        setDrilledAdminUser(null)
        setDrilledTelemetryReport(null)
        setOverlaySidebarOpen(false)
      },
    }
    : undefined

  if (!authChecked) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#f4f4f4] pt-[80px]">
        <div className="inline-flex items-center gap-2 rounded-full bg-white px-4 py-2 text-[13px] font-medium text-[#52525b] shadow-xs">
          <RefreshCw className="h-3.5 w-3.5 animate-spin" />
          <span>{t("Checking session...", "正在核验会话...")}</span>
        </div>
      </div>
    )
  }

  if (!user) {
    return (
      <div className="min-h-screen overscroll-none bg-[#f4f4f4] pt-[64px] text-[#1a1a1a] md:pt-[74px]">
        <AuthCard onAuthenticated={(authedUser) => setUser(authedUser)} />
      </div>
    )
  }

  const sub = catalog?.subscription
  const w5h = sub?.window5h
  const w7d = sub?.window7d
  const w5hRemRatio = w5h && w5h.limitMicro > 0 ? w5h.remainingMicro / w5h.limitMicro : 0
  const w7dRemRatio = w7d && w7d.limitMicro > 0 ? w7d.remainingMicro / w7d.limitMicro : 0
  const w5hRemPct = Math.round(w5hRemRatio * 100)
  const w7dRemPct = Math.round(w7dRemRatio * 100)

  const rtSpeed = formatSpeed(relayTraffic?.currentBytesPerSec ?? 0)
  const peakSpeed = formatSpeed(relayTraffic?.peakBytesPerSec ?? 0)
  const monthVol = formatDataVolume(relayTraffic?.monthlyUsedBytes ?? 0)
  const monthQuota = formatDataVolume(relayTraffic?.monthlyQuotaBytes ?? 50 * 1024 * 1024 * 1024)
  const monthPct =
    relayTraffic && relayTraffic.monthlyQuotaBytes > 0
      ? Math.min(100, (relayTraffic.monthlyUsedBytes / relayTraffic.monthlyQuotaBytes) * 100)
      : 0

  const sidebarLeftOffset =
    foldMode === "mobile" ? 0 : foldMode === "desktop" && desktopSidebarExpanded ? 220 : 68

  // ── 1. Hub 连接状态主卡 + 主动激活连接按钮（含 60s 冷却） ──
  const renderHubStatusCard = (heightClass = "h-[206px]") => {
    const inCooldown = reactivateCooldown > 0
    return (
      <PrismCard className={`relative flex flex-col justify-between overflow-hidden p-5 sm:p-6 ${heightClass}`}>
        <motion.div
          aria-hidden="true"
          animate={{
            rotate: reactivateSpin * 30,
            scale: reactivating ? 1.12 : 1,
          }}
          transition={{ duration: 0.6, ease: PRISM_EASE_OUT_BACK }}
          className="pointer-events-none absolute -right-14 -top-16 h-[240px] w-[240px] text-[#e85d2a]/[0.095] sm:-right-16 sm:-top-20 sm:h-[275px] sm:w-[275px]"
        >
          <CookieShapeSvg lobes={12} className="h-full w-full" />
        </motion.div>

        <div className="relative flex h-full items-center justify-between gap-4">
          <div className="flex h-full min-w-0 flex-1 flex-col justify-between">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#71717a]">
                <Activity className="h-3.5 w-3.5 text-[#e85d2a]" />
                <span>{t("Hub Connection", "Hub 连接")}</span>
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-[#1f7a4c]">
                <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
                <span>
                  {onlineMachines.length > 0
                    ? t(`${onlineMachines.length} connected`, `已连接 ${onlineMachines.length} 台`)
                    : t("No machines online", "暂无在线机器")}
                </span>
              </span>
            </div>

            <div className="min-w-0">
              <h2 className="truncate text-[22px] font-semibold leading-tight tracking-[-0.025em] text-[#141416] sm:text-[26px]">
                {onlineMachines.length > 0
                  ? `${onlineMachines.length} / ${machines.length} ${t("Linked to Hub", "台已连入 Hub")}`
                  : t("Hub Standby", "Hub 待机")}
              </h2>
              <p className="mt-1 truncate text-[12px] text-[#71717a]">
                {reactivateBanner ?? `${user.name} · ${user.email}`}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-[11.5px] text-[#71717a]">
              <div>
                <span className="block text-[10.5px] text-[#9a9aa0]">{t("Active Plan", "当前方案")}</span>
                <span className="font-semibold text-[#141416]">
                  {sub?.active && sub.plan ? sub.plan.name : t("Free", "免费版")}
                </span>
              </div>
              <div>
                <span className="block text-[10.5px] text-[#9a9aa0]">{t("Balance", "账户余额")}</span>
                <span className="font-mono font-semibold text-[#1f7a4c]">
                  {microToUsd(catalog?.balanceMicro ?? 0)}
                </span>
              </div>
            </div>
          </div>

          {/* 主动从 Hub 激活各机器连接按钮（带冷却倒计时） */}
          <motion.button
            type="button"
            whileHover={inCooldown ? undefined : { scale: 1.04 }}
            whileTap={inCooldown ? undefined : { scale: 0.91 }}
            transition={PRISM_SPRING_PRESS}
            disabled={reactivating || inCooldown}
            onClick={() => void handleReactivateConnections()}
            title={
              inCooldown
                ? t(`Cooldown ${reactivateCooldown}s`, `冷却中（${reactivateCooldown}s）`)
                : t("Reactivate all machine links from Hub", "从 Hub 主动激活各机器连接")
            }
            aria-label={t("Reactivate Hub machine connections", "从 Hub 主动激活各机器连接")}
            className="relative flex h-[84px] w-[84px] shrink-0 flex-col items-center justify-center text-white disabled:cursor-not-allowed sm:h-[96px] sm:w-[96px]"
            style={{
              filter: inCooldown
                ? "drop-shadow(0 4px 10px rgba(20,20,22,0.12))"
                : "drop-shadow(0 8px 18px rgba(232,93,42,0.36))",
            }}
          >
            <motion.span
              animate={{ rotate: reactivateSpin * 30 }}
              transition={{ duration: 0.55, ease: PRISM_EASE_OUT_BACK }}
              className="absolute inset-0 transition-colors duration-300"
              style={{ color: inCooldown ? "#a1a1aa" : VTL_PALETTE.vermilion }}
            >
              <CookieShapeSvg lobes={12} className="h-full w-full" />
            </motion.span>
            {inCooldown ? (
              <span className="relative z-10 font-mono text-[15px] font-bold tracking-tight">
                {reactivateCooldown}s
              </span>
            ) : (
              <Zap
                className={`relative z-10 h-6 w-6 ${reactivating ? "animate-pulse" : ""}`}
                fill="currentColor"
                strokeWidth={1.8}
              />
            )}
          </motion.button>
        </div>
      </PrismCard>
    )
  }

  // ── 2. 经中转实时流量 & 本月已用中转流量（1:1 对标 FlClash 图二全铺波浪） ──
  const renderRelayRealtimeCard = (nested = false, heightClass = "h-[206px]") => (
    <div
      className={
        nested
          ? `relative overflow-hidden rounded-[22px] bg-[#f4f5f7] ${heightClass}`
          : `relative overflow-hidden rounded-[26px] bg-white shadow-[0_0.5px_1px_rgba(0,0,0,0.05),0_2px_6px_rgba(0,0,0,0.04),0_12px_32px_-6px_rgba(0,0,0,0.08)] sm:rounded-[28px] ${heightClass}`
      }
    >
      <div className={nested ? "relative z-10 p-3.5" : "relative z-10 p-5"}>
        <div className="flex items-center justify-between gap-2 text-[12px]">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[#141416]">
            <ArrowDownUp className="h-3.5 w-3.5 text-[#1f7a4c]" />
            <span>{t("Relay Traffic", "中转流量")}</span>
          </span>
          {!nested && (
            <span className="font-mono text-[11px] text-[#71717a]">
              {t("Peak", "峰值")} {peakSpeed.value} {peakSpeed.unit}
            </span>
          )}
        </div>

        <div className="mt-2.5 flex items-baseline gap-1.5">
          <span className="font-mono text-[26px] font-bold leading-none tracking-[-0.03em] text-[#141416] sm:text-[30px]">
            {rtSpeed.value}
          </span>
          <span className="font-mono text-[12.5px] font-semibold text-[#71717a]">{rtSpeed.unit}</span>
        </div>

        <p className="mt-1 text-[11.5px] text-[#71717a]">
          {relayTraffic?.activeRelayMachines ?? 0} {t("via relay", "台经中继")}
        </p>
      </div>

      <FullBleedWaveSvg
        series={relayTraffic?.realtimeSeries ?? []}
        color={VTL_PALETTE.emerald}
        height={nested ? 56 : 82}
      />
    </div>
  )

  const renderRelayMonthlyCard = (nested = false, heightClass = "h-[206px]") => (
    <div
      className={
        nested
          ? `relative overflow-hidden rounded-[22px] bg-[#f4f5f7] ${heightClass}`
          : `relative overflow-hidden rounded-[26px] bg-white shadow-[0_0.5px_1px_rgba(0,0,0,0.05),0_2px_6px_rgba(0,0,0,0.04),0_12px_32px_-6px_rgba(0,0,0,0.08)] sm:rounded-[28px] ${heightClass}`
      }
    >
      <div className={nested ? "relative z-10 p-3.5" : "relative z-10 p-5"}>
        <div className="flex items-center justify-between gap-2 text-[12px]">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[#141416]">
            <HardDrive className="h-3.5 w-3.5 text-[#7c3aed]" />
            <span>{t("Monthly Relay", "本月已用")}</span>
          </span>
          {!nested && (
            <span className="font-mono text-[11px] text-[#71717a]">
              {monthQuota.value} {monthQuota.unit}
            </span>
          )}
        </div>

        <div className="mt-2.5 flex items-baseline gap-1.5">
          <span className="font-mono text-[26px] font-bold leading-none tracking-[-0.03em] text-[#141416] sm:text-[30px]">
            {monthVol.value}
          </span>
          <span className="font-mono text-[12.5px] font-semibold text-[#71717a]">{monthVol.unit}</span>
        </div>

        <p className="mt-1 font-mono text-[11.5px] text-[#71717a]">
          {monthPct.toFixed(1)}% · {relayTraffic?.resetsInDays ?? 18}
          {t("d left", "天后重置")}
        </p>
      </div>

      <FullBleedWaveSvg
        series={relayTraffic?.monthlySeries ?? []}
        color={VTL_PALETTE.violet}
        height={nested ? 56 : 82}
      />
    </div>
  )

  // ── 3. 两个横条额度（5 小时 & 7 天）+ 右端剩余饼图 ──
  const renderQuotaStrip = (
    title: string,
    remainingMicro: number,
    limitMicro: number,
    resetsAt: string | undefined,
    remRatio: number,
    remPct: number,
    color: string,
  ) => (
    <PrismCard className="flex h-[82px] items-center justify-between gap-4 px-5">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <span className="text-[13px] font-semibold text-[#141416]">{title}</span>
          {resetsAt && (
            <span className="text-[11px] text-[#8e8e94]">
              {formatRelativeTime(resetsAt, locale)}
              {t(" reset", "重置")}
            </span>
          )}
        </div>
        <div className="mt-1 flex items-baseline gap-1.5 font-mono">
          <span className="text-[18px] font-bold tracking-[-0.02em] text-[#141416]">
            {microToUsd(remainingMicro)}
          </span>
          <span className="text-[11.5px] text-[#8e8e94]">/ {microToUsd(limitMicro)}</span>
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2.5">
        <div className="text-right">
          <p className="font-mono text-[14px] font-bold leading-none" style={{ color }}>
            {remPct}%
          </p>
          <p className="mt-0.5 text-[10.5px] text-[#8e8e94]">{t("left", "剩余")}</p>
        </div>
        <RemainingPieChart remainingRatio={remRatio} color={color} size={46} />
      </div>
    </PrismCard>
  )

  // ── 4. 当前在线机器列表（仅在线机器 + 核心信息 + 一键进入云空间） ──
  const renderOnlineMachinesCard = () => (
    <PrismCard className="overflow-hidden">
      <div className="flex items-center justify-between border-b border-black/[0.05] px-5 py-3.5">
        <div className="flex items-center gap-2">
          <h3 className="text-[14px] font-semibold text-[#141416]">
            {t("Online Machines", "当前在线机器")}
          </h3>
          <span className="rounded-full bg-emerald-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-[#1f7a4c]">
            {onlineMachines.length}
          </span>
        </div>
        <button
          type="button"
          onClick={() => setActiveTab("machines")}
          className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#141416] transition hover:opacity-70"
        >
          <span>{t("All", "全部")}</span>
          <ArrowUpRight className="h-3.5 w-3.5" />
        </button>
      </div>

      {onlineMachines.length === 0 ? (
        <div className="px-5 py-10 text-center text-[13px] text-[#8e8e94]">
          {t("No machines online", "暂无在线机器")}
        </div>
      ) : (
        <div className="divide-y divide-black/[0.05]">
          {onlineMachines.map((m) => {
            const OsIcon = platformIcon(m.platform)
            const activeChips = (machineNetChips(m, locale) ?? []).filter((c) => c.active > 0)
            const cm = cloudMachineById.get(m.id)
            const canLaunchCloud = Boolean(cloudStatus?.spaceReady && cm?.online && cm?.optIn && cm?.tunnelReady)
            return (
              <div
                key={m.id}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 transition hover:bg-[#fafafa]"
              >
                <button
                  type="button"
                  onClick={() => {
                    setSelectedMachineId(m.id)
                    setActiveTab("machines")
                  }}
                  className="flex min-w-0 flex-1 items-center gap-3 text-left"
                >
                  <span className="relative flex h-9.5 w-9.5 shrink-0 items-center justify-center rounded-[12px] bg-[#f4f5f7] text-[#141416]">
                    <OsIcon className="h-4.5 w-4.5" />
                    <span className="absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full bg-[#1f7a4c] ring-2 ring-white" />
                  </span>
                  <div className="min-w-0">
                    <p className="truncate text-[14px] font-semibold text-[#141416]">{m.name}</p>
                    <p className="truncate font-mono text-[11.5px] text-[#71717a]">
                      {m.platform} · {m.arch} · {m.localIp}
                    </p>
                  </div>
                </button>

                <div className="flex shrink-0 items-center gap-2">
                  {activeChips.map((c) => (
                    <span
                      key={c.key}
                      className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${c.key === "direct"
                          ? "bg-emerald-50 text-[#1f7a4c]"
                          : c.key === "p2p"
                            ? "bg-blue-50 text-[#1c57e8]"
                            : "bg-violet-50 text-[#7c3aed]"
                        }`}
                    >
                      {c.label} {c.active}
                    </span>
                  ))}

                  {canLaunchCloud && (
                    <motion.button
                      type="button"
                      whileTap={{ scale: 0.94 }}
                      disabled={launchingId === m.id}
                      onClick={() => void handleLaunchCloudSpace(m.id)}
                      className="inline-flex h-8 items-center gap-1 rounded-full bg-[#141416] px-3 text-[11.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                    >
                      <Cloud className="h-3 w-3" />
                      <span>{launchingId === m.id ? "..." : t("Cloud Space", "云空间")}</span>
                      <ExternalLink className="h-3 w-3 opacity-80" />
                    </motion.button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </PrismCard>
  )

  // ── Machine Detail Inspector Body (shared by desktop right pane & mobile full pane) ──
  const renderMachineDetailBody = (machine: Machine) => {
    const cm = cloudMachineById.get(machine.id)
    const canLaunchCloud = Boolean(cloudStatus?.spaceReady && cm?.online && cm?.optIn && cm?.tunnelReady)
    return (
      <motion.div
        key={machine.id}
        initial={{ opacity: 0, y: 6 }}
        animate={{ opacity: 1, y: 0 }}
        exit={{ opacity: 0, y: -4 }}
        transition={{ duration: 0.2, ease: EASE_GALLERY }}
        className="space-y-5"
      >
        <div className="flex flex-col gap-3 border-b border-black/[0.06] pb-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="min-w-0 flex-1">
            {renamingId === machine.id ? (
              <div className="flex items-center gap-2">
                <input
                  autoFocus
                  maxLength={64}
                  value={renameDraft}
                  onChange={(e) => setRenameDraft(e.target.value)}
                  className="h-9 flex-1 rounded-[10px] border border-[#141416] px-3 text-[14px] font-semibold outline-none"
                />
                <button
                  type="button"
                  disabled={machineBusy}
                  onClick={() => void handleRenameMachine(machine.id)}
                  className="inline-flex h-9 items-center gap-1 rounded-[10px] bg-[#141416] px-3 text-[12px] font-semibold text-white"
                >
                  <Check className="h-3.5 w-3.5" />
                  <span>{t("Save", "保存")}</span>
                </button>
                <button
                  type="button"
                  onClick={() => setRenamingId(null)}
                  className="text-[12px] text-[#71717a]"
                >
                  {t("Cancel", "取消")}
                </button>
              </div>
            ) : (
              <div className="flex items-center gap-2">
                <h2 className="truncate text-[20px] font-semibold tracking-[-0.02em] text-[#141416]">
                  {machine.name}
                </h2>
                <span
                  className={`shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${machine.status === "online"
                      ? "bg-emerald-50 text-[#1f7a4c]"
                      : "bg-black/[0.06] text-[#71717a]"
                    }`}
                >
                  {machine.status === "online" ? t("Online", "在线") : t("Offline", "离线")}
                </span>
              </div>
            )}
            <p className="mt-1 font-mono text-[12px] text-[#71717a]">
              {machine.id} · {machine.platform} / {machine.arch}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canLaunchCloud && (
              <motion.button
                type="button"
                whileTap={{ scale: 0.95 }}
                disabled={launchingId === machine.id}
                onClick={() => void handleLaunchCloudSpace(machine.id)}
                className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#1c57e8] px-3.5 text-[12px] font-semibold text-white transition hover:bg-[#1749c6] disabled:opacity-50"
              >
                <Cloud className="h-3.5 w-3.5" />
                <span>{launchingId === machine.id ? "..." : t("Cloud Space", "云空间")}</span>
                <ExternalLink className="h-3 w-3" />
              </motion.button>
            )}
            <button
              type="button"
              onClick={() => {
                setRenamingId(machine.id)
                setRenameDraft(machine.name)
              }}
              className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-medium text-[#141416] transition hover:bg-black/[0.08]"
            >
              <Edit3 className="h-3.5 w-3.5" />
              <span>{t("Rename", "重命名")}</span>
            </button>
            <button
              type="button"
              disabled={machineBusy}
              onClick={() => void handleDeleteMachine(machine.id)}
              className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-rose-50 px-3.5 text-[12px] font-medium text-rose-700 transition hover:bg-rose-100 disabled:opacity-50"
            >
              <Trash2 className="h-3.5 w-3.5" />
              <span>{t("Remove", "移除")}</span>
            </button>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="rounded-[16px] bg-[#f4f5f7] p-3">
            <p className="text-[11px] text-[#8e8e94]">{t("Local IP", "内网 IP")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {machine.localIp || "—"}
            </p>
          </div>
          <div className="rounded-[16px] bg-[#f4f5f7] p-3">
            <p className="text-[11px] text-[#8e8e94]">{t("Public IP", "外网 IP")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {machine.publicIp || "—"}
            </p>
          </div>
          <div className="rounded-[16px] bg-[#f4f5f7] p-3">
            <p className="text-[11px] text-[#8e8e94]">{t("Heartbeat", "最近心跳")}</p>
            <p className="mt-0.5 text-[13px] font-semibold text-[#141416]">
              {formatRelativeTime(machine.lastHeartbeat, locale)}
            </p>
          </div>
          <div className="rounded-[16px] bg-[#f4f5f7] p-3">
            <p className="text-[11px] text-[#8e8e94]">{t("Mode", "模式")}</p>
            <p className="mt-0.5 text-[12.5px] font-semibold text-[#141416]">
              {machine.isolated
                ? t("Isolated", "隔离机")
                : machine.cloudSpaceOptIn
                  ? t("Cloud Opt-in", "已开放云空间")
                  : t("Standard", "标准节点")}
            </p>
          </div>
        </div>

        <div>
          <h3 className="mb-2.5 text-[13px] font-semibold text-[#141416]">
            {t("LoomNet Connection Status", "LoomNet 连接能力与实时链路")}
          </h3>
          {machine.status !== "online" ? (
            <div className="rounded-[16px] bg-[#f4f5f7] p-4 text-[12.5px] text-[#71717a]">
              {t("Machine is currently offline.", "当前设备处于离线状态。")}
            </div>
          ) : !machine.netStatus ? (
            <div className="rounded-[16px] bg-[#f4f5f7] p-4 text-[12.5px] text-[#71717a]">
              {t("Runtime has not reported telemetry yet.", "该设备尚未上报连接状态。")}
            </div>
          ) : (
            <div className="space-y-3">
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
                {(machineNetChips(machine, locale) ?? []).map((chip) => (
                  <div key={chip.key} className="rounded-[16px] bg-[#f4f5f7] p-3">
                    <div className="flex items-center justify-between">
                      <span className="text-[12.5px] font-semibold text-[#141416]">{chip.label}</span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${chip.active > 0
                            ? chip.key === "direct"
                              ? "bg-emerald-50 text-[#1f7a4c]"
                              : chip.key === "p2p"
                                ? "bg-blue-50 text-[#1c57e8]"
                                : "bg-violet-50 text-[#7c3aed]"
                            : chip.available
                              ? "bg-white text-[#52525b]"
                              : "bg-amber-50 text-amber-700"
                          }`}
                      >
                        {chip.active > 0
                          ? `${chip.active} ${t("active", "活跃")}`
                          : chip.available
                            ? t("Ready", "可用")
                            : t("Unavailable", "不可用")}
                      </span>
                    </div>
                    {chip.reason && (
                      <p className="mt-1.5 text-[11px] leading-[1.45] text-[#71717a]">{chip.reason}</p>
                    )}
                  </div>
                ))}
              </div>

              {machine.netStatus.links.length > 0 && (
                <div className="overflow-hidden rounded-[16px] border border-black/[0.06]">
                  <table className="w-full border-collapse text-left text-[12px]">
                    <thead>
                      <tr className="border-b border-black/[0.05] bg-[#f4f5f7] text-[#71717a]">
                        <th className="px-3.5 py-2 font-semibold">{t("Peer", "对端设备")}</th>
                        <th className="px-3.5 py-2 font-semibold">{t("Path", "当前路径")}</th>
                        <th className="px-3.5 py-2 font-semibold">{t("Via", "通道详情")}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-black/[0.05]">
                      {machine.netStatus.links.map((lk, idx) => (
                        <tr key={`${lk.peer}-${idx}`}>
                          <td className="px-3.5 py-2.5 font-semibold text-[#141416]">{lk.peer}</td>
                          <td className="px-3.5 py-2.5">
                            <span className="rounded-full bg-[#e85d2a]/10 px-2 py-0.5 text-[11px] font-medium text-[#e85d2a]">
                              {pathLabel(lk.path, locale)}
                            </span>
                          </td>
                          <td className="px-3.5 py-2.5 font-mono text-[#52525b]">{lk.via || "—"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )}
        </div>
      </motion.div>
    )
  }

  return (
    <div className="min-h-screen overscroll-none bg-[#f4f4f4] pb-24 pt-[64px] text-[#1a1a1a] sm:pb-8 md:pt-[70px] xl:pt-[74px]">
      <PrismNavigationSidebar
        items={currentNavItems}
        activeId={currentActiveNavId}
        expanded={desktopSidebarExpanded}
        overlayMode={foldMode === "medium"}
        overlayOpen={overlaySidebarOpen}
        onSelect={handleSelectNav}
        onToggle={() => {
          if (foldMode === "medium") {
            setOverlaySidebarOpen((v) => !v)
          } else {
            setDesktopSidebarExpanded((v) => !v)
          }
        }}
        onCloseOverlay={() => setOverlaySidebarOpen(false)}
        modeSwitcher={modeSwitcher}
        topOffsetClass="top-[64px] md:top-[70px] xl:top-[74px]"
        footer={
          <div className="space-y-0.5 pb-1">
            <button
              type="button"
              onClick={() => onNavigate("docs")}
              className="flex w-full items-center justify-between rounded-[9px] px-2.5 py-2 text-[12px] font-medium text-[#52525b] transition hover:bg-black/[0.05] hover:text-[#141416]"
            >
              <span className="inline-flex items-center gap-2">
                <BookOpen className="h-3.5 w-3.5" />
                <span>{t("Docs", "扩展文档")}</span>
              </span>
              <ArrowUpRight className="h-3.5 w-3.5 opacity-55" />
            </button>
            <button
              type="button"
              onClick={() => onNavigate("extensions")}
              className="flex w-full items-center justify-between rounded-[9px] px-2.5 py-2 text-[12px] font-medium text-[#52525b] transition hover:bg-black/[0.05] hover:text-[#141416]"
            >
              <span className="inline-flex items-center gap-2">
                <Puzzle className="h-3.5 w-3.5" />
                <span>{t("Extensions", "扩展商店")}</span>
              </span>
              <ArrowUpRight className="h-3.5 w-3.5 opacity-55" />
            </button>
          </div>
        }
      />

      <PrismNavigationDock
        items={currentNavItems}
        activeId={currentActiveNavId}
        onSelect={handleSelectNav}
        modeSwitcher={modeSwitcher}
        moreLabel={t("More", "更多")}
      />

      <motion.main
        animate={{ paddingLeft: sidebarLeftOffset }}
        transition={{ duration: 0.25, ease: PRISM_EASE_STANDARD }}
        className="w-full"
      >
        <div
          className={
            foldMode === "mobile"
              ? "mx-auto w-full max-w-[560px] px-4 pt-5"
              : "w-full px-5 pt-5 md:px-7 xl:px-9"
          }
        >
          {/* 顶部页面标题栏（下钻到单用户或单条诊断遥测时直接展示高对比度「← 返回」+ 面包屑） */}
          <div className="mb-4 flex items-start justify-between gap-3 sm:items-center">
            {effectiveMode === "admin" && activeAdminTab === "admin-users" && drilledAdminUser ? (
              <div className="flex min-w-0 flex-wrap items-center gap-2.5 sm:gap-3">
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.94 }}
                  transition={PRISM_SPRING_PRESS}
                  onClick={() => setDrilledAdminUser(null)}
                  className="inline-flex h-9.5 shrink-0 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[13px] font-semibold text-white shadow-[0_8px_20px_-8px_rgba(20,20,22,0.45)] transition hover:bg-[#27272a]"
                >
                  <ArrowLeft className="h-4 w-4" />
                  <span>{t("Back to Users", "返回用户列表")}</span>
                </motion.button>

                <div className="flex min-w-0 items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setDrilledAdminUser(null)}
                    className="hidden text-[14px] font-medium text-[#71717a] transition hover:text-[#141416] sm:inline"
                  >
                    {t("Users", "用户管理")}
                  </button>
                  <span className="hidden text-[#a1a1aa] sm:inline">/</span>
                  <span className="flex h-7.5 w-7.5 shrink-0 items-center justify-center rounded-full bg-[#141416] text-[12px] font-bold text-white">
                    {drilledAdminUser.name.slice(0, 1).toUpperCase()}
                  </span>
                  <div className="min-w-0">
                    <h1 className="truncate text-[18px] font-bold leading-tight tracking-[-0.02em] text-[#141416] sm:text-[21px]">
                      {drilledAdminUser.name}
                    </h1>
                    <p className="truncate font-mono text-[11px] text-[#71717a]">{drilledAdminUser.email}</p>
                  </div>
                </div>
              </div>
            ) : effectiveMode === "admin" && activeAdminTab === "admin-ops" && drilledTelemetryReport ? (
              <div className="flex min-w-0 flex-wrap items-center gap-2.5 sm:gap-3">
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.94 }}
                  transition={PRISM_SPRING_PRESS}
                  onClick={() => setDrilledTelemetryReport(null)}
                  className="inline-flex h-9.5 shrink-0 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[13px] font-semibold text-white shadow-[0_8px_20px_-8px_rgba(20,20,22,0.45)] transition hover:bg-[#27272a]"
                >
                  <ArrowLeft className="h-4 w-4" />
                  <span>{t("Back to Diagnostics", "返回诊断列表")}</span>
                </motion.button>

                <div className="flex min-w-0 items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setDrilledTelemetryReport(null)}
                    className="hidden text-[14px] font-medium text-[#71717a] transition hover:text-[#141416] sm:inline"
                  >
                    {t("Issues & Telemetry", "反馈与诊断")}
                  </button>
                  <span className="hidden text-[#a1a1aa] sm:inline">/</span>
                  <span
                    className={`inline-flex h-7.5 shrink-0 items-center rounded-full px-2.5 font-mono text-[11px] font-bold ${
                      drilledTelemetryReport.statusCode >= 500 || drilledTelemetryReport.statusCode === 0
                        ? "bg-rose-500/12 text-rose-700"
                        : "bg-amber-500/15 text-amber-800"
                    }`}
                  >
                    {drilledTelemetryReport.statusCode > 0 ? `HTTP ${drilledTelemetryReport.statusCode}` : "NET"}
                  </span>
                  <div className="min-w-0">
                    <h1 className="truncate font-mono text-[17px] font-bold leading-tight tracking-[-0.02em] text-[#141416] sm:text-[20px]">
                      {drilledTelemetryReport.id}
                    </h1>
                    <p className="truncate font-mono text-[11px] text-[#71717a]">
                      {drilledTelemetryReport.providerName} · {drilledTelemetryReport.errorKind}
                    </p>
                  </div>
                </div>
              </div>
            ) : (
              <div className="flex min-w-0 items-center gap-2.5">
                <h1 className="truncate text-[22px] font-semibold tracking-[-0.025em] text-[#141416] md:text-[25px]">
                  {currentNavItems.find((i) => i.id === currentActiveNavId)?.label}
                </h1>
                {effectiveMode === "admin" && (
                  <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#141416] px-2.5 py-0.5 font-mono text-[10.5px] font-semibold tracking-[0.04em] text-white">
                    <Shield className="h-3 w-3 text-[#e85d2a]" />
                    <span>{t("Admin", "管理后台")}</span>
                  </span>
                )}
              </div>
            )}

            <motion.button
              type="button"
              whileTap={{ scale: 0.9 }}
              transition={PRISM_SPRING_PRESS}
              onClick={() => {
                if (effectiveMode === "admin") {
                  setAdminRefreshKey((k) => k + 1)
                } else {
                  void loadAllConsoleData()
                }
              }}
              disabled={refreshing}
              title={t("Sync status", "刷新状态")}
              aria-label={t("Sync status", "刷新状态")}
              className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-emerald-100/90 text-[#1f7a4c] shadow-xs transition hover:bg-emerald-100 disabled:opacity-50"
            >
              {refreshing ? (
                <RefreshCw className="h-4 w-4 animate-spin" />
              ) : (
                <Check className="h-4.5 w-4.5" strokeWidth={2.5} />
              )}
            </motion.button>
          </div>

          <AnimatePresence mode="wait" initial={false}>
            {/* ── 管理员控制台（5 个高内聚运维域，完整接入全部 50 个真实后端接口） ── */}
            {effectiveMode === "admin" && activeAdminTab === "admin-overview" && (
              <motion.div
                key="admin-overview"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <AdminOverviewView
                  foldMode={foldMode}
                  refreshKey={adminRefreshKey}
                  onTriggerRefresh={() => setAdminRefreshKey((k) => k + 1)}
                  onJumpTab={(nextTab) => setActiveAdminTab(nextTab)}
                />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-users" && (
              <motion.div
                key="admin-users"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <AdminUsersMachinesView
                  currentUserId={user.id}
                  refreshKey={adminRefreshKey}
                  isMobileSplit={isMobileSplit}
                  drilledUserId={drilledAdminUser?.id ?? null}
                  onChangeDrilledUser={setDrilledAdminUser}
                />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-official" && (
              <motion.div
                key="admin-official"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <AdminOfficialView refreshKey={adminRefreshKey} />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-commerce" && (
              <motion.div
                key="admin-commerce"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <AdminCommerceView refreshKey={adminRefreshKey} />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-ops" && (
              <motion.div
                key="admin-ops"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <AdminOpsView
                  refreshKey={adminRefreshKey}
                  drilledReport={drilledTelemetryReport}
                  onChangeDrilledReport={setDrilledTelemetryReport}
                />
              </motion.div>
            )}

            {/* ── 1. 精简核心仪表盘（严格只保留 4 个核心模块，3 档折叠自适应） ── */}
            {effectiveMode === "user" && activeTab === "dashboard" && (
              <motion.div
                key={`tab-dashboard-${foldMode}`}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                {foldMode === "mobile" ? (
                  <div className="space-y-4">
                    {renderHubStatusCard("h-[192px]")}

                    <PrismCard className="p-4">
                      <div className="mb-3 flex items-center gap-1.5 text-[13px] font-semibold text-[#141416]">
                        <ArrowDownUp className="h-4 w-4 text-[#1f7a4c]" />
                        <span>{t("Relay Traffic", "中转流量")}</span>
                      </div>
                      <div className="grid grid-cols-2 gap-2.5">
                        {renderRelayRealtimeCard(true, "h-[156px]")}
                        {renderRelayMonthlyCard(true, "h-[156px]")}
                      </div>
                    </PrismCard>

                    <div className="space-y-3">
                      {renderQuotaStrip(
                        t("5h Quota", "5 小时额度"),
                        w5h?.remainingMicro ?? 0,
                        w5h?.limitMicro ?? 0,
                        w5h?.resetsAt,
                        w5hRemRatio,
                        w5hRemPct,
                        VTL_PALETTE.vermilion,
                      )}
                      {renderQuotaStrip(
                        t("7d Quota", "7 天额度"),
                        w7d?.remainingMicro ?? 0,
                        w7d?.limitMicro ?? 0,
                        w7d?.resetsAt,
                        w7dRemRatio,
                        w7dRemPct,
                        VTL_PALETTE.emerald,
                      )}
                    </div>

                    {renderOnlineMachinesCard()}
                  </div>
                ) : foldMode === "medium" ? (
                  <div className="space-y-4">
                    {renderHubStatusCard("h-[196px]")}
                    <div className="grid grid-cols-2 gap-4">
                      {renderRelayRealtimeCard(false, "h-[178px]")}
                      {renderRelayMonthlyCard(false, "h-[178px]")}
                    </div>
                    <div className="grid grid-cols-2 gap-4">
                      {renderQuotaStrip(
                        t("5h Quota", "5 小时额度"),
                        w5h?.remainingMicro ?? 0,
                        w5h?.limitMicro ?? 0,
                        w5h?.resetsAt,
                        w5hRemRatio,
                        w5hRemPct,
                        VTL_PALETTE.vermilion,
                      )}
                      {renderQuotaStrip(
                        t("7d Quota", "7 天额度"),
                        w7d?.remainingMicro ?? 0,
                        w7d?.limitMicro ?? 0,
                        w7d?.resetsAt,
                        w7dRemRatio,
                        w7dRemPct,
                        VTL_PALETTE.emerald,
                      )}
                    </div>
                    {renderOnlineMachinesCard()}
                  </div>
                ) : (
                  <div className="space-y-4">
                    <div className="grid grid-cols-4 gap-4">
                      <div className="col-span-2">{renderHubStatusCard("h-[206px]")}</div>
                      <div className="col-span-1">{renderRelayRealtimeCard(false, "h-[206px]")}</div>
                      <div className="col-span-1">{renderRelayMonthlyCard(false, "h-[206px]")}</div>
                    </div>

                    <div className="grid grid-cols-2 gap-4">
                      {renderQuotaStrip(
                        t("5h Quota", "5 小时额度"),
                        w5h?.remainingMicro ?? 0,
                        w5h?.limitMicro ?? 0,
                        w5h?.resetsAt,
                        w5hRemRatio,
                        w5hRemPct,
                        VTL_PALETTE.vermilion,
                      )}
                      {renderQuotaStrip(
                        t("7d Quota", "7 天额度"),
                        w7d?.remainingMicro ?? 0,
                        w7d?.limitMicro ?? 0,
                        w7d?.resetsAt,
                        w7dRemRatio,
                        w7dRemPct,
                        VTL_PALETTE.emerald,
                      )}
                    </div>

                    {renderOnlineMachinesCard()}
                  </div>
                )}
              </motion.div>
            )}

            {/* ── 2. 机器（桌面/平板锁屏满高分栏；手机端顶部独立下拉选择机器 + 全屏展示详情） ── */}
            {effectiveMode === "user" && activeTab === "machines" && (
              <motion.div
                key="tab-machines"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                {isMobileSplit ? (
                  /* 手机端：顶部独立自定义下拉选择机器，下方空间完整留给详情卡片 */
                  <div className="flex min-h-[calc(100vh-230px)] flex-col gap-3.5">
                    <PrismSelect
                      value={selectedMachine?.id ?? ""}
                      onChange={(id) => {
                        setSelectedMachineId(id)
                        setRenamingId(null)
                      }}
                      prefixLabel={t("Machine", "当前机器")}
                      ariaLabel={t("Select machine", "选择机器")}
                      className="w-full"
                      options={machines.map((m) => ({
                        value: m.id,
                        label: m.name,
                        dotColor: m.status === "online" ? VTL_PALETTE.emerald : "#a1a1aa",
                        meta: `${m.platform} · ${m.arch}`,
                      }))}
                    />

                    <PrismCard className="flex min-h-[380px] flex-1 flex-col overflow-hidden p-5">
                      <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto">
                        <AnimatePresence mode="wait" initial={false}>
                          {selectedMachine ? (
                            renderMachineDetailBody(selectedMachine)
                          ) : (
                            <div className="flex h-full min-h-[260px] flex-col items-center justify-center text-center text-[13px] text-[#8e8e94]">
                              <Monitor className="mb-2 h-8 w-8 opacity-40" />
                              <p>{t("No machines available.", "暂无机器。")}</p>
                            </div>
                          )}
                        </AnimatePresence>
                      </div>
                    </PrismCard>
                  </div>
                ) : (
                  /* 桌面/平板端：无论多少台机器，严格占满屏幕高度且不溢出，内容超出内部滚动 */
                  <div className="grid h-[calc(100vh-166px)] min-h-[460px] grid-cols-12 gap-4">
                    <PrismCard className="col-span-5 flex h-full flex-col overflow-hidden p-3.5">
                      <label className="mb-3 flex h-10 shrink-0 items-center rounded-[14px] bg-[#f4f5f7] px-3 text-[12.5px] focus-within:bg-white focus-within:ring-1 focus-within:ring-black/15">
                        <Search className="mr-2 h-3.5 w-3.5 text-[#8e8e94]" />
                        <input
                          value={machineQuery}
                          onChange={(e) => setMachineQuery(e.target.value)}
                          placeholder={t("Filter machines by name, OS, IP...", "筛选设备名、系统或 IP...")}
                          className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                        />
                        {machineQuery && (
                          <button type="button" onClick={() => setMachineQuery("")} className="text-[#8e8e94]">
                            <X className="h-3.5 w-3.5" />
                          </button>
                        )}
                      </label>

                      <div className="no-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
                        {filteredMachines.map((m) => {
                          const selected = selectedMachine?.id === m.id
                          const OsIcon = platformIcon(m.platform)
                          const chips = machineNetChips(m, locale)
                          return (
                            <motion.button
                              key={m.id}
                              type="button"
                              whileTap={{ scale: 0.985 }}
                              onClick={() => {
                                setSelectedMachineId(m.id)
                                setRenamingId(null)
                              }}
                              className={`flex w-full items-center justify-between gap-2.5 rounded-[18px] p-3 text-left transition ${selected
                                  ? "bg-[#1f7a4c]/[0.09] ring-1 ring-[#1f7a4c]/30"
                                  : "bg-[#f4f5f7]/75 hover:bg-[#f4f5f7]"
                                }`}
                            >
                              <div className="flex min-w-0 items-center gap-2.5">
                                <span className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px] bg-white text-[#141416] shadow-xs">
                                  <OsIcon className="h-4 w-4" />
                                  <span
                                    className={`absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ring-white ${m.status === "online" ? "bg-[#1f7a4c]" : "bg-[#a1a1aa]"
                                      }`}
                                  />
                                </span>
                                <div className="min-w-0">
                                  <p className="truncate text-[13.5px] font-semibold text-[#141416]">{m.name}</p>
                                  <p className="truncate font-mono text-[11px] text-[#71717a]">
                                    {m.platform} · {m.arch} · {m.publicIp || m.localIp}
                                  </p>
                                </div>
                              </div>

                              <div className="flex shrink-0 flex-col items-end gap-1">
                                <span
                                  className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${m.status === "online"
                                      ? "bg-emerald-50 text-[#1f7a4c]"
                                      : "bg-black/[0.06] text-[#71717a]"
                                    }`}
                                >
                                  {m.status === "online" ? t("Online", "在线") : t("Offline", "离线")}
                                </span>
                                {chips && (
                                  <span className="font-mono text-[10px] text-[#8e8e94]">
                                    {chips
                                      .filter((c) => c.active > 0)
                                      .map((c) => `${c.label} ${c.active}`)
                                      .join(" · ") || t("Idle", "待机")}
                                  </span>
                                )}
                              </div>
                            </motion.button>
                          )
                        })}
                      </div>
                    </PrismCard>

                    <PrismCard className="col-span-7 flex h-full flex-col overflow-hidden p-6">
                      <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto">
                        <AnimatePresence mode="wait" initial={false}>
                          {selectedMachine ? (
                            renderMachineDetailBody(selectedMachine)
                          ) : (
                            <div className="flex h-full flex-col items-center justify-center text-center text-[13px] text-[#8e8e94]">
                              <Monitor className="mb-2 h-8 w-8 opacity-40" />
                              <p>{t("Select a machine to inspect.", "选择一台机器以查看详情。")}</p>
                            </div>
                          )}
                        </AnimatePresence>
                      </div>
                    </PrismCard>
                  </div>
                )}
              </motion.div>
            )}

            {/* ── 3. 云空间 ── */}
            {effectiveMode === "user" && activeTab === "cloud-space" && (
              <motion.div
                key="tab-cloud-space"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
                className="space-y-4"
              >
                {!cloudStatus?.enabled ? (
                  <PrismCard className="px-6 py-14 text-center">
                    <Cloud className="mx-auto h-9 w-9 text-[#a1a1aa]" />
                    <h3 className="mt-3 text-[16px] font-semibold text-[#141416]">
                      {t("Cloud Space Not Enabled", "当前账号尚未开通云空间")}
                    </h3>
                    <p className="mx-auto mt-1.5 max-w-[460px] text-[13px] leading-[1.65] text-[#71717a]">
                      {t(
                        "Contact your Hub administrator to grant browser-based Cloud Space access for your paired machines.",
                        "云空间允许你直接通过浏览器远程打开自己的已配对主机。请联系 Hub 管理员在后台为你开通授权。",
                      )}
                    </p>
                  </PrismCard>
                ) : (
                  <>
                    <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
                      <PrismCard className="p-4">
                        <p className="text-[12px] text-[#71717a]">{t("Active Sessions", "活跃会话")}</p>
                        <p className="mt-1 font-mono text-[24px] font-semibold text-[#141416]">
                          {cloudStatus.activeSessions} / {cloudStatus.maxSessions}
                        </p>
                      </PrismCard>
                      <PrismCard className="p-4">
                        <p className="text-[12px] text-[#71717a]">{t("Gateway Status", "网关状态")}</p>
                        <p className="mt-1 text-[20px] font-semibold text-[#1f7a4c]">
                          {cloudStatus.spaceReady ? t("Ready", "服务就绪") : t("Unavailable", "暂未就绪")}
                        </p>
                      </PrismCard>
                      <PrismCard className="p-4">
                        <p className="text-[12px] text-[#71717a]">{t("Grant Expiry", "授权到期")}</p>
                        <p className="mt-1 font-mono text-[18px] font-semibold text-[#141416]">
                          {cloudStatus.expiresAt
                            ? new Date(cloudStatus.expiresAt).toLocaleDateString(
                              locale === "zh" ? "zh-CN" : "en-US",
                            )
                            : t("Permanent", "长期有效")}
                        </p>
                      </PrismCard>
                    </div>

                    <div className="flex items-start gap-2.5 rounded-[20px] bg-amber-50/90 px-4 py-3 text-[12.5px] leading-[1.6] text-amber-950">
                      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
                      <span>
                        {t(
                          "Cloud Space proxies browser traffic through Hub relay on a dedicated domain. Only opt in machines you intend to access from a browser.",
                          "云空间会经由 Hub 独立域名中继转发浏览器请求；请仅在确需浏览器远程访问的主机上手动开启开放开关。",
                        )}
                      </span>
                    </div>

                    {launchNotice && (
                      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[20px] bg-emerald-50 px-4 py-3 text-[12.5px] text-emerald-950">
                        <span>
                          {t("Launched session:", "已签发云空间入口：")}{" "}
                          <code className="font-mono font-semibold">{launchNotice.url}</code>
                        </span>
                        <span className="font-mono text-[11px] opacity-80">
                          {t("Expires", "有效至")} {formatRelativeTime(launchNotice.expiresAt, locale)}
                        </span>
                      </div>
                    )}

                    <PrismCard className="divide-y divide-black/[0.05] overflow-hidden">
                      {cloudMachines.map((cm) => {
                        const canLaunch = Boolean(cloudStatus.spaceReady && cm.online && cm.optIn && cm.tunnelReady)
                        const OsIcon = platformIcon(cm.platform)
                        return (
                          <div
                            key={cm.id}
                            className="flex flex-col justify-between gap-3 px-5 py-4 sm:flex-row sm:items-center"
                          >
                            <div className="flex items-center gap-3">
                              <span className="flex h-10 w-10 items-center justify-center rounded-[12px] bg-[#f4f5f7] text-[#141416]">
                                <OsIcon className="h-4.5 w-4.5" />
                              </span>
                              <div>
                                <p className="text-[14px] font-semibold text-[#141416]">{cm.name}</p>
                                <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] font-medium">
                                  <span
                                    className={`rounded-full px-2 py-0.5 ${cm.online ? "bg-emerald-50 text-[#1f7a4c]" : "bg-[#f4f5f7] text-[#8e8e94]"
                                      }`}
                                  >
                                    {cm.online ? t("Online", "在线") : t("Offline", "离线")}
                                  </span>
                                  <span
                                    className={`rounded-full px-2 py-0.5 ${cm.optIn ? "bg-blue-50 text-[#1c57e8]" : "bg-[#f4f5f7] text-[#8e8e94]"
                                      }`}
                                  >
                                    {cm.optIn ? t("Opted in", "已开放") : t("Not opted in", "未开放")}
                                  </span>
                                  <span
                                    className={`rounded-full px-2 py-0.5 ${cm.tunnelReady ? "bg-emerald-50 text-[#1f7a4c]" : "bg-amber-50 text-amber-700"
                                      }`}
                                  >
                                    {cm.tunnelReady ? t("Tunnel ready", "通道就绪") : t("Tunnel offline", "通道未连")}
                                  </span>
                                </div>
                              </div>
                            </div>

                            <motion.button
                              type="button"
                              whileTap={{ scale: 0.95 }}
                              disabled={!canLaunch || launchingId === cm.id}
                              onClick={() => void handleLaunchCloudSpace(cm.id)}
                              className="inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:cursor-not-allowed disabled:opacity-35"
                            >
                              <span>
                                {launchingId === cm.id
                                  ? t("Launching...", "正在签发...")
                                  : t("Open Cloud Space", "打开云空间")}
                              </span>
                              <ExternalLink className="h-3.5 w-3.5" />
                            </motion.button>
                          </div>
                        )
                      })}
                    </PrismCard>
                  </>
                )}
              </motion.div>
            )}

            {/* ── 4. 用量与套餐 ── */}
            {effectiveMode === "user" && activeTab === "billing" && (
              <motion.div
                key="tab-billing"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <HubBillingView
                  catalog={catalog}
                  usageRange={usageRange}
                  usagePoints={usagePoints}
                  onChangeRange={setUsageRange}
                  onRefreshCatalog={async () => {
                    const res = await fetchOfficialCatalog()
                    setCatalog(res.catalog)
                  }}
                />
              </motion.div>
            )}

            {/* ── 5. 分享与反馈 ── */}
            {effectiveMode === "user" && activeTab === "community" && (
              <motion.div
                key="tab-community"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <HubCommunityView
                  shares={shares}
                  issues={issues}
                  onRefreshShares={async () => {
                    const res = await fetchShares()
                    setShares(res.shares)
                  }}
                  onRefreshIssues={async () => {
                    const res = await fetchIssues()
                    setIssues(res.issues)
                  }}
                />
              </motion.div>
            )}

            {/* ── 6. 设置 ── */}
            {effectiveMode === "user" && activeTab === "settings" && (
              <motion.div
                key="tab-settings"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: EASE_GALLERY }}
              >
                <HubSettingsView
                  user={user}
                  prefs={prefs}
                  prefsSaving={prefsSaving}
                  prefsWarning={prefsWarning}
                  twoFactor={twoFactor}
                  onUpdatePrefs={(patch) => void handleUpdatePrefs(patch)}
                  onRefreshTwoFactor={async () => {
                    const tf = await fetchTwoFactorStatus()
                    setTwoFactor(tf.status)
                  }}
                  onSignOut={handleSignOut}
                />
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </motion.main>
    </div>
  )
}
