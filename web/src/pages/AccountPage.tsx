import { useCallback, useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ArrowUpRight,
  BookOpen,
  Cpu,
  CreditCard,
  Gauge,
  LayoutGrid,
  MessageSquare,
  Monitor,
  Network,
  Puzzle,
  RefreshCw,
  Settings,
  Ticket,
  Users,
  Wrench,
} from "lucide-react"

import { AccountConsoleHeader } from "../components/account/AccountConsoleHeader"
import { AuthCard } from "../components/account/AuthCard"
import { HubBillingView, HubCommunityView } from "../components/account/HubBillingCommunityViews"
import { HubDashboardOverview } from "../components/account/HubDashboardOverview"
import { HubMachinesView } from "../components/account/HubMachinesView"
import { HubSettingsView } from "../components/account/HubSettingsView"
import { AdminCommerceView } from "../components/admin/AdminCommerceView"
import { AdminOfficialView } from "../components/admin/AdminOfficialView"
import { AdminOpsView } from "../components/admin/AdminOpsView"
import { AdminOverviewView } from "../components/admin/AdminOverviewView"
import { AdminUsersMachinesView } from "../components/admin/AdminUsersMachinesView"
import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PrismNavigationDock,
  PrismNavigationSidebar,
  VTL_PALETTE,
  type PrismModeSwitcherConfig,
  type PrismNavItem,
} from "../components/prism/PrismPrimitives"
import { DirectionalTopologyWorkspace } from "../components/topology/DirectionalTopologyWorkspace"
import { useLocale } from "../i18n/LocaleContext"
import { type TelemetryReport } from "../lib/adminApi"
import {
  clearAuth,
  deleteMachine,
  fetchIssues,
  fetchMachines,
  fetchMe,
  fetchOfficialCatalog,
  fetchTwoFactorStatus,
  renameMachine,
  type IssueItem,
  type Machine,
  type OfficialCatalog,
  type TwoFactorStatus,
  type User,
} from "../lib/hubApi"

type ConsoleTab = "dashboard" | "machines" | "topology" | "billing" | "community" | "settings"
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

export function AccountPage({
  onNavigate,
}: {
  onNavigate: (page: "home" | "docs" | "extensions" | "account", hash?: string) => void
}) {
  const { t } = useLocale()
  const viewportWidth = useViewportWidth()
  const foldMode: FoldMode =
    viewportWidth < 640 ? "mobile" : viewportWidth < 1040 ? "medium" : "desktop"
  const isMobileSplit = viewportWidth < 768

  const [desktopSidebarExpanded, setDesktopSidebarExpanded] = useState(true)
  const [overlaySidebarOpen, setOverlaySidebarOpen] = useState(false)

  const [user, setUser] = useState<User | null>(null)
  const [authChecked, setAuthChecked] = useState(false)
  const [consoleMode, setConsoleMode] = useState<"user" | "admin">("user")
  const [activeTab, setActiveTab] = useState<ConsoleTab>("dashboard")
  const [activeAdminTab, setActiveAdminTab] = useState<AdminTab>("admin-overview")
  const [drilledAdminUser, setDrilledAdminUser] = useState<User | null>(null)
  const [drilledTelemetryReport, setDrilledTelemetryReport] = useState<TelemetryReport | null>(null)
  const [adminRefreshKey, setAdminRefreshKey] = useState(0)
  const [topologyRefreshKey, setTopologyRefreshKey] = useState(0)
  const [refreshing, setRefreshing] = useState(false)

  const [machines, setMachines] = useState<Machine[]>([])
  const [selectedMachineId, setSelectedMachineId] = useState<string | null>(null)
  const [machineBusy, setMachineBusy] = useState(false)
  const [catalog, setCatalog] = useState<OfficialCatalog | null>(null)
  const [issues, setIssues] = useState<IssueItem[]>([])
  const [twoFactor, setTwoFactor] = useState<TwoFactorStatus>({
    enabled: false,
    recoveryRemaining: 0,
    minRuntimeVersion: "1.0.0",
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

  const loadAllConsoleData = useCallback(async () => {
    setRefreshing(true)
    try {
      const [mRes, catRes, issRes, tfRes] = await Promise.all([
        fetchMachines(),
        fetchOfficialCatalog(),
        fetchIssues(),
        fetchTwoFactorStatus(),
      ])
      setMachines(mRes.machines)
      setSelectedMachineId((cur) =>
        cur && mRes.machines.some((m) => m.id === cur) ? cur : mRes.machines[0]?.id ?? null,
      )
      setCatalog(catRes.catalog)
      setIssues(issRes.issues)
      setTwoFactor(tfRes.status)
      setTopologyRefreshKey((k) => k + 1)
    } finally {
      setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    if (!user) return
    window.scrollTo({ top: 0 })
    void loadAllConsoleData()
  }, [user, loadAllConsoleData])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOverlaySidebarOpen(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const onlineMachines = useMemo(() => machines.filter((m) => m.status === "online"), [machines])

  const handleRenameMachine = async (id: string, name: string) => {
    if (!name.trim()) return
    setMachineBusy(true)
    try {
      await renameMachine(id, name)
      const res = await fetchMachines()
      setMachines(res.machines)
    } finally {
      setMachineBusy(false)
    }
  }

  const handleDeleteMachine = async (id: string) => {
    setMachineBusy(true)
    try {
      await deleteMachine(id)
      const mRes = await fetchMachines()
      setMachines(mRes.machines)
      setSelectedMachineId(mRes.machines[0]?.id ?? null)
      setTopologyRefreshKey((k) => k + 1)
    } finally {
      setMachineBusy(false)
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
    { id: "dashboard", label: t("Dashboard", "仪表盘"), shortLabel: t("Home", "仪表盘"), icon: LayoutGrid, accent: VTL_PALETTE.vermilion },
    { id: "machines", label: t("Machines", "机器"), shortLabel: t("Nodes", "机器"), icon: Monitor, badge: `${onlineMachines.length}/${machines.length}`, accent: VTL_PALETTE.emerald },
    { id: "topology", label: t("Topology", "设备拓扑"), shortLabel: t("Mesh", "拓扑"), icon: Network, accent: VTL_PALETTE.cobalt },
    { id: "billing", label: t("Usage & Plans", "用量与套餐"), shortLabel: t("Usage", "用量"), icon: CreditCard, accent: VTL_PALETTE.violet },
    { id: "community", label: t("Feedback", "问题反馈"), shortLabel: t("Issues", "反馈"), icon: MessageSquare, accent: VTL_PALETTE.amber },
    { id: "settings", label: t("Settings", "设置"), shortLabel: t("Settings", "设置"), icon: Settings, accent: VTL_PALETTE.obsidian },
  ]

  const adminNavItems: PrismNavItem<AdminTab>[] = [
    { id: "admin-overview", label: t("Overview", "运营总览"), shortLabel: t("Overview", "总览"), icon: Gauge, accent: VTL_PALETTE.vermilion },
    { id: "admin-users", label: t("Users & Topology", "用户与拓扑"), shortLabel: t("Users", "用户"), icon: Users, accent: VTL_PALETTE.emerald },
    { id: "admin-official", label: t("Official AI", "官方渠道"), shortLabel: t("AI", "渠道"), icon: Cpu, accent: VTL_PALETTE.cobalt },
    { id: "admin-commerce", label: t("Plans & Codes", "套餐与卡密"), shortLabel: t("Plans", "卡密"), icon: Ticket, accent: VTL_PALETTE.violet },
    { id: "admin-ops", label: t("Issues & Telemetry", "反馈与诊断"), shortLabel: t("Ops", "运维"), icon: Wrench, accent: VTL_PALETTE.amber },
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

  const sidebarLeftOffset =
    foldMode === "mobile" ? 0 : foldMode === "desktop" && desktopSidebarExpanded ? 220 : 68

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
          if (foldMode === "medium") setOverlaySidebarOpen((v) => !v)
          else setDesktopSidebarExpanded((v) => !v)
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
                <span>{t("Docs", "文档教程")}</span>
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
                <span>{t("Extensions", "插件市场")}</span>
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
          <AccountConsoleHeader
            effectiveMode={effectiveMode}
            activeTitle={currentNavItems.find((i) => i.id === currentActiveNavId)?.label}
            drilledAdminUser={
              effectiveMode === "admin" && activeAdminTab === "admin-users" ? drilledAdminUser : null
            }
            onClearDrilledUser={() => setDrilledAdminUser(null)}
            drilledTelemetryReport={
              effectiveMode === "admin" && activeAdminTab === "admin-ops" ? drilledTelemetryReport : null
            }
            onClearDrilledReport={() => setDrilledTelemetryReport(null)}
            refreshing={refreshing}
            onRefresh={() => {
              if (effectiveMode === "admin") setAdminRefreshKey((k) => k + 1)
              else void loadAllConsoleData()
            }}
          />

          <AnimatePresence mode="wait" initial={false}>
            {effectiveMode === "admin" && activeAdminTab === "admin-overview" && (
              <motion.div key="admin-overview" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <AdminOverviewView
                  foldMode={foldMode}
                  refreshKey={adminRefreshKey}
                  onTriggerRefresh={() => setAdminRefreshKey((k) => k + 1)}
                  onJumpTab={(nextTab) => setActiveAdminTab(nextTab)}
                />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-users" && (
              <motion.div key="admin-users" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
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
              <motion.div key="admin-official" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <AdminOfficialView refreshKey={adminRefreshKey} />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-commerce" && (
              <motion.div key="admin-commerce" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <AdminCommerceView refreshKey={adminRefreshKey} />
              </motion.div>
            )}

            {effectiveMode === "admin" && activeAdminTab === "admin-ops" && (
              <motion.div key="admin-ops" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <AdminOpsView
                  refreshKey={adminRefreshKey}
                  drilledReport={drilledTelemetryReport}
                  onChangeDrilledReport={setDrilledTelemetryReport}
                />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "dashboard" && (
              <motion.div key="tab-dashboard" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <HubDashboardOverview
                  user={user}
                  machines={machines}
                  onlineMachines={onlineMachines}
                  catalog={catalog}
                  onOpenMachines={() => setActiveTab("machines")}
                  onOpenTopology={() => setActiveTab("topology")}
                  onSelectMachine={setSelectedMachineId}
                />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "machines" && (
              <motion.div key="tab-machines" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <HubMachinesView
                  machines={machines}
                  selectedMachineId={selectedMachineId}
                  isMobileSplit={isMobileSplit}
                  machineBusy={machineBusy}
                  onSelectMachineId={setSelectedMachineId}
                  onRenameMachine={handleRenameMachine}
                  onDeleteMachine={handleDeleteMachine}
                  onOpenTopology={() => setActiveTab("topology")}
                />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "topology" && (
              <motion.div key="tab-topology" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <DirectionalTopologyWorkspace mode="user" refreshKey={topologyRefreshKey} />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "billing" && (
              <motion.div key="tab-billing" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <HubBillingView
                  catalog={catalog}
                  onRefreshCatalog={async () => {
                    const res = await fetchOfficialCatalog()
                    setCatalog(res.catalog)
                  }}
                />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "community" && (
              <motion.div key="tab-community" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <HubCommunityView
                  issues={issues}
                  onRefreshIssues={async () => {
                    const res = await fetchIssues()
                    setIssues(res.issues)
                  }}
                />
              </motion.div>
            )}

            {effectiveMode === "user" && activeTab === "settings" && (
              <motion.div key="tab-settings" initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: EASE_GALLERY }}>
                <HubSettingsView
                  user={user}
                  twoFactor={twoFactor}
                  onOpenTopology={() => setActiveTab("topology")}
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
