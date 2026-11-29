import { Fragment, useCallback, useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ArrowRight,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Cloud,
  Laptop,
  Monitor,
  Search,
  Server,
  Smartphone,
  X,
  type LucideIcon,
} from "lucide-react"

import { AdminUserDetailWorkspace } from "./AdminUserDetailWorkspace"
import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PRISM_SPRING_PRESS,
  PrismCard,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { microToUsd, type User } from "../../lib/hubApi"
import {
  fetchAdminBillingUsers,
  fetchAdminCloudAudit,
  fetchAdminCloudGrants,
  fetchAdminMachines,
  fetchAdminPlans,
  fetchAdminUsers,
  type AdminBillingUserSummary,
  type AdminMachine,
  type AdminPlan,
  type CloudSpaceAuditEntry,
  type CloudSpaceGrantItem,
} from "../../lib/adminApi"

type UserStatusFilter = "all" | "online" | "subscribed" | "cloud" | "2fa"
type UserSort = "online" | "balance" | "recent"

const PAGE_SIZE = 20

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

export function AdminUsersMachinesView({
  currentUserId,
  refreshKey,
  isMobileSplit,
  drilledUserId,
  onChangeDrilledUser,
}: {
  currentUserId: string
  refreshKey: number
  isMobileSplit: boolean
  drilledUserId: string | null
  onChangeDrilledUser: (user: User | null) => void
}) {
  const { locale, t } = useLocale()

  const [users, setUsers] = useState<User[]>([])
  const [billingMap, setBillingMap] = useState<Map<string, AdminBillingUserSummary>>(new Map())
  const [plans, setPlans] = useState<AdminPlan[]>([])
  const [machines, setMachines] = useState<AdminMachine[]>([])
  const [grants, setGrants] = useState<CloudSpaceGrantItem[]>([])
  const [cloudAudit, setCloudAudit] = useState<CloudSpaceAuditEntry[]>([])

  // Level 1 toolbar state (matches HubUsageAnalytics compact toolbar grammar!)
  const [planFilter, setPlanFilter] = useState<string>("ALL")
  const [statusFilter, setStatusFilter] = useState<UserStatusFilter>("all")
  const [sortBy, setSortBy] = useState<UserSort>("online")
  const [query, setQuery] = useState("")
  const [page, setPage] = useState(1)
  const [expandedUserId, setExpandedUserId] = useState<string | null>(null)

  const loadAll = useCallback(async () => {
    const [uList, bList, pRes, mList, gList, cAud] = await Promise.all([
      fetchAdminUsers(),
      fetchAdminBillingUsers(),
      fetchAdminPlans(),
      fetchAdminMachines(),
      fetchAdminCloudGrants(),
      fetchAdminCloudAudit(120),
    ])
    setUsers(uList)
    setBillingMap(new Map(bList.map((b) => [b.userId, b])))
    setPlans(pRes.plans)
    setMachines(mList)
    setGrants(gList)
    setCloudAudit(cAud)
  }, [])

  useEffect(() => {
    void loadAll()
  }, [loadAll, refreshKey])

  const machinesByUser = useMemo(() => {
    const map = new Map<string, AdminMachine[]>()
    for (const m of machines) {
      const arr = map.get(m.userId)
      if (arr) arr.push(m)
      else map.set(m.userId, [m])
    }
    for (const arr of map.values()) {
      arr.sort((a, b) => (a.status === b.status ? a.name.localeCompare(b.name) : a.status === "online" ? -1 : 1))
    }
    return map
  }, [machines])

  const grantByUser = useMemo(() => new Map(grants.map((g) => [g.userId, g])), [grants])
  const planById = useMemo(() => new Map(plans.map((p) => [p.id, p])), [plans])

  const drilledUser = useMemo(
    () => (drilledUserId ? users.find((u) => u.id === drilledUserId) ?? null : null),
    [users, drilledUserId],
  )

  const filteredUsers = useMemo(() => {
    const q = query.trim().toLowerCase()
    const nowMs = Date.now()
    const list = users.filter((u) => {
      const b = billingMap.get(u.id)
      const g = grantByUser.get(u.id)
      const uM = machinesByUser.get(u.id) ?? []
      const onlineCount = uM.filter((m) => m.status === "online").length
      const hasActivePlan = Boolean(b?.planId && b?.expiresAt && new Date(b.expiresAt).getTime() > nowMs)

      if (planFilter === "NONE" && hasActivePlan) return false
      if (planFilter !== "ALL" && planFilter !== "NONE" && (!hasActivePlan || b?.planId !== planFilter)) {
        return false
      }

      if (statusFilter === "online" && onlineCount === 0) return false
      if (statusFilter === "subscribed" && !hasActivePlan) return false
      if (statusFilter === "cloud" && !g?.enabled) return false
      if (statusFilter === "2fa" && !u.twoFactorEnabled) return false

      if (!q) return true
      if (
        u.name.toLowerCase().includes(q) ||
        u.email.toLowerCase().includes(q) ||
        u.id.toLowerCase().includes(q)
      ) {
        return true
      }
      return uM.some(
        (m) =>
          m.name.toLowerCase().includes(q) ||
          m.localIp.toLowerCase().includes(q) ||
          (m.publicIp ?? "").toLowerCase().includes(q),
      )
    })

    return list.sort((a, b) => {
      if (sortBy === "balance") {
        return (billingMap.get(b.id)?.balanceMicro ?? 0) - (billingMap.get(a.id)?.balanceMicro ?? 0)
      }
      if (sortBy === "online") {
        const oa = (machinesByUser.get(a.id) ?? []).filter((m) => m.status === "online").length
        const ob = (machinesByUser.get(b.id) ?? []).filter((m) => m.status === "online").length
        if (ob !== oa) return ob - oa
      }
      return new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()
    })
  }, [users, billingMap, grantByUser, machinesByUser, planFilter, statusFilter, query, sortBy])

  const totalPages = Math.max(1, Math.ceil(filteredUsers.length / PAGE_SIZE))
  const safePage = Math.min(page, totalPages)
  const pageUsers = useMemo(
    () => filteredUsers.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE),
    [filteredUsers, safePage],
  )

  useEffect(() => {
    setPage(1)
    setExpandedUserId(null)
  }, [planFilter, statusFilter, query, sortBy])

  // ── LEVEL 2: DRILLED-IN USER WORKSPACE ──
  if (drilledUser) {
    return (
      <AdminUserDetailWorkspace
        user={drilledUser}
        currentUserId={currentUserId}
        billing={billingMap.get(drilledUser.id)}
        grant={grantByUser.get(drilledUser.id)}
        plans={plans}
        machines={machinesByUser.get(drilledUser.id) ?? []}
        cloudAudit={cloudAudit.filter((c) => c.targetUser === drilledUser.id)}
        isMobileSplit={isMobileSplit}
        refreshKey={refreshKey}
        onReloadParent={loadAll}
        onDeletedUser={() => {
          onChangeDrilledUser(null)
          void loadAll()
        }}
      />
    )
  }

  // ── LEVEL 1: FULL-WIDTH COMPACT USER TABLE (Desktop & Mobile unified, click row to expand inline) ──
  const totalOnline = machines.filter((m) => m.status === "online").length
  const pageStart = filteredUsers.length === 0 ? 0 : (safePage - 1) * PAGE_SIZE + 1
  const pageEnd = Math.min(filteredUsers.length, safePage * PAGE_SIZE)

  const renderInlineExpandedDrawer = (u: User) => {
    const b = billingMap.get(u.id)
    const g = grantByUser.get(u.id)
    const uM = machinesByUser.get(u.id) ?? []
    const onlineCount = uM.filter((m) => m.status === "online").length
    const plan = b?.planId ? planById.get(b.planId) : null
    const subActive = Boolean(plan && b?.expiresAt && new Date(b.expiresAt).getTime() > Date.now())

    return (
      <div className="flex flex-col gap-3.5 bg-[#fafafa] px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-6 gap-y-2.5 text-[12px]">
          <div>
            <span className="text-[#8e8e94]">{t("User ID", "用户 ID")}</span>
            <p className="font-mono font-semibold text-[#141416]">{u.id}</p>
          </div>

          <div>
            <span className="text-[#8e8e94]">{t("Subscription", "订阅到期")}</span>
            <p className="font-semibold text-[#141416]">
              {subActive && plan
                ? `${plan.name} · ${new Date(b!.expiresAt!).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}`
                : t("No active plan", "暂无活跃套餐")}
            </p>
          </div>

          <div>
            <span className="text-[#8e8e94]">{t("Cloud Space", "云空间")}</span>
            <p className="font-semibold text-[#141416]">
              {g?.enabled
                ? t(`Enabled (${g.activeSessions}/${g.maxSessions} sessions)`, `已开通（${g.activeSessions}/${g.maxSessions} 会话）`)
                : t("Disabled", "未开通")}
            </p>
          </div>

          <div className="min-w-[180px]">
            <span className="text-[#8e8e94]">
              {t("Machines", "旗下机器")} ({onlineCount}/{uM.length})
            </span>
            <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
              {uM.length === 0 ? (
                <span className="text-[#8e8e94]">—</span>
              ) : (
                <>
                  {uM.slice(0, 3).map((m) => {
                    const OsIcon = platformIcon(m.platform)
                    return (
                      <span
                        key={m.id}
                        className="inline-flex items-center gap-1 rounded-full border border-black/[0.06] bg-white px-2 py-0.5 text-[11px] font-medium text-[#141416]"
                      >
                        <span
                          className={`h-1.5 w-1.5 rounded-full ${
                            m.status === "online" ? "bg-[#1f7a4c]" : "bg-[#a1a1aa]"
                          }`}
                        />
                        <OsIcon className="h-3 w-3 text-[#71717a]" />
                        <span className="max-w-[120px] truncate">{m.name}</span>
                      </span>
                    )
                  })}
                  {uM.length > 3 && (
                    <span className="font-mono text-[11px] text-[#8e8e94]">+{uM.length - 3}</span>
                  )}
                </>
              )}
            </div>
          </div>
        </div>

        <motion.button
          type="button"
          whileTap={{ scale: 0.96 }}
          transition={PRISM_SPRING_PRESS}
          onClick={() => onChangeDrilledUser(u)}
          className="inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#27272a]"
        >
          <span>{t("Enter User Detail", "下钻进入用户详情")}</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </motion.button>
      </div>
    )
  }

  return (
    <div className="space-y-3">
      {/* ── 筛选工具栏（与「用量与套餐」同款窄工具栏，零原生 <select>） ── */}
      <div className="space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {/* 套餐筛选 PrismSelect */}
            <PrismSelect
              value={planFilter}
              onChange={setPlanFilter}
              ariaLabel={t("Filter by plan", "按套餐筛选")}
              options={[
                { value: "ALL", label: t("All plans", "全部套餐") },
                ...plans.map((p) => ({
                  value: p.id,
                  label: p.name,
                  dotColor: p.listed ? VTL_PALETTE.violet : VTL_PALETTE.amber,
                })),
                { value: "NONE", label: t("No active plan", "无订阅套餐") },
              ]}
            />

            {/* 状态紧凑白底分段条（与 HubUsageAnalytics 一致） */}
            <div className="no-scrollbar inline-flex max-w-full items-center gap-0.5 overflow-x-auto rounded-[10px] border border-black/[0.08] bg-white p-0.5">
              {(
                [
                  { id: "all", label: t("All", "全部") },
                  { id: "online", label: t("Online Nodes", "有在线机器") },
                  { id: "subscribed", label: t("Subscribed", "活跃套餐") },
                  { id: "cloud", label: t("Cloud Space", "云空间") },
                  { id: "2fa", label: "2FA" },
                ] as const
              ).map((st) => {
                const active = statusFilter === st.id
                return (
                  <button
                    key={st.id}
                    type="button"
                    onClick={() => setStatusFilter(st.id)}
                    className={`relative shrink-0 whitespace-nowrap rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition-colors ${
                      active ? "text-[#141416]" : "text-[#71717a] hover:text-[#141416]"
                    }`}
                  >
                    {active && (
                      <motion.span
                        layoutId="admin-users-status-pill"
                        transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
                        className="absolute inset-0 rounded-[8px] bg-[#f4f4f5]"
                      />
                    )}
                    <span className="relative z-10">{st.label}</span>
                  </button>
                )
              })}
            </div>
          </div>

          <div className="flex flex-1 flex-wrap items-center justify-end gap-2 sm:flex-none">
            <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[230px] sm:flex-none">
              <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t("Search user, email, machine, IP...", "搜索用户、邮箱、机器名或 IP...")}
                className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
              />
              {query && (
                <button type="button" onClick={() => setQuery("")} className="text-[#9a9aa0]">
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </label>

            <PrismSelect
              align="right"
              value={sortBy}
              onChange={(v) => setSortBy(v as UserSort)}
              ariaLabel={t("Sort users", "排序方式")}
              options={[
                { value: "online", label: t("Online nodes", "在线机器优先") },
                { value: "balance", label: t("Balance", "余额从高到低") },
                { value: "recent", label: t("Newest", "最近注册") },
              ]}
            />
          </div>
        </div>
      </div>

      {/* ── 全屏紧凑窄行用户表格（电脑端与手机端统一：点击条目直接行内展开，点按钮下钻） ── */}
      <PrismCard className="overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.05] px-4 py-2.5 text-[12px] text-[#71717a] sm:px-5">
          <span>
            {t("Users", "全站用户")}{" "}
            <strong className="font-mono text-[#141416]">{filteredUsers.length}</strong> ·{" "}
            {t("Online nodes", "在线机器")}{" "}
            <strong className="font-mono text-[#1f7a4c]">
              {totalOnline}/{machines.length}
            </strong>
          </span>
          <span className="text-[11px] text-[#9a9aa0]">
            {t("Click a row to expand brief info and drill down", "点击任意用户行展开简略信息并下钻管理")}
          </span>
        </div>

        {/* 桌面 / 平板窄行表单（>= md） */}
        <div className="hidden overflow-x-auto md:block">
          <table className="w-full text-left text-[12px]">
            <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
              <tr>
                <th className="w-8 px-3 py-2.5" />
                <th className="px-3 py-2.5 font-medium">{t("User", "用户")}</th>
                <th className="px-3 py-2.5 font-medium">{t("Email", "邮箱")}</th>
                <th className="px-3 py-2.5 font-medium">{t("Plan", "当前套餐")}</th>
                <th className="px-3 py-2.5 text-right font-medium">{t("Nodes", "在线 / 总机器")}</th>
                <th className="px-3 py-2.5 font-medium">{t("Cloud Space", "云空间")}</th>
                <th className="px-3 py-2.5 font-medium">2FA</th>
                <th className="px-3 py-2.5 text-right font-medium">{t("Balance", "余额")}</th>
                <th className="px-4 py-2.5 text-right font-medium">{t("Joined", "注册日期")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-black/[0.05]">
              {pageUsers.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-4 py-12 text-center text-[13px] text-[#8e8e94]">
                    {t("No users match current filter.", "当前筛选条件下暂无匹配用户。")}
                  </td>
                </tr>
              ) : (
                pageUsers.map((u) => {
                  const b = billingMap.get(u.id)
                  const g = grantByUser.get(u.id)
                  const uM = machinesByUser.get(u.id) ?? []
                  const onlineCount = uM.filter((m) => m.status === "online").length
                  const plan = b?.planId ? planById.get(b.planId) : null
                  const subActive = Boolean(plan && b?.expiresAt && new Date(b.expiresAt).getTime() > Date.now())
                  const expanded = expandedUserId === u.id
                  return (
                    <Fragment key={u.id}>
                      <tr
                        onClick={() => setExpandedUserId((cur) => (cur === u.id ? null : u.id))}
                        className={`cursor-pointer transition-colors ${
                          expanded ? "bg-[#f4f5f7]/80" : "hover:bg-[#fafafa]"
                        }`}
                      >
                        <td className="px-3 py-2.5 text-center text-[#8e8e94]">
                          <ChevronDown
                            className={`inline-block h-3.5 w-3.5 transition-transform ${
                              expanded ? "rotate-180 text-[#141416]" : ""
                            }`}
                          />
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          <div className="flex items-center gap-2">
                            <span className="flex h-6.5 w-6.5 shrink-0 items-center justify-center rounded-full bg-[#141416] text-[11px] font-bold text-white">
                              {u.name.slice(0, 1).toUpperCase()}
                            </span>
                            <span className="font-semibold text-[#141416]">{u.name}</span>
                            {u.isAdmin && (
                              <span className="rounded-full bg-[#141416] px-1.5 py-0.2 font-mono text-[9.5px] font-semibold text-white">
                                ADMIN
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 font-mono text-[#52525b]">{u.email}</td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          {subActive && plan ? (
                            <span className="rounded-full bg-violet-50 px-2 py-0.5 text-[11px] font-semibold text-[#7c3aed]">
                              {plan.name}
                            </span>
                          ) : (
                            <span className="text-[#a1a1aa]">—</span>
                          )}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono">
                          <span
                            className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                              onlineCount > 0 ? "bg-emerald-50 text-[#1f7a4c]" : "bg-[#f4f5f7] text-[#8e8e94]"
                            }`}
                          >
                            {onlineCount}/{uM.length}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          {g?.enabled ? (
                            <span className="inline-flex items-center gap-1 font-mono text-[11.5px] font-semibold text-[#1c57e8]">
                              <Cloud className="h-3 w-3" />
                              {g.activeSessions}/{g.maxSessions}
                            </span>
                          ) : (
                            <span className="text-[#a1a1aa]">—</span>
                          )}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          {u.twoFactorEnabled ? (
                            <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-[#1f7a4c]">
                              <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
                              {t("On", "已开")}
                            </span>
                          ) : (
                            <span className="text-[11px] text-[#a1a1aa]">{t("Off", "未开")}</span>
                          )}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono font-bold text-[#141416]">
                          {microToUsd(b?.balanceMicro ?? 0)}
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right font-mono text-[#71717a]">
                          {new Date(u.createdAt).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}
                        </td>
                      </tr>

                      <AnimatePresence initial={false}>
                        {expanded && (
                          <tr>
                            <td colSpan={9} className="p-0">
                              <motion.div
                                initial={{ height: 0, opacity: 0 }}
                                animate={{ height: "auto", opacity: 1 }}
                                exit={{ height: 0, opacity: 0 }}
                                transition={{ duration: 0.2, ease: EASE_GALLERY }}
                                className="overflow-hidden border-t border-black/[0.05]"
                              >
                                {renderInlineExpandedDrawer(u)}
                              </motion.div>
                            </td>
                          </tr>
                        )}
                      </AnimatePresence>
                    </Fragment>
                  )
                })
              )}
            </tbody>
          </table>
        </div>

        {/* 手机窄屏紧凑行表（< md，同样是点击行内展开 + 按钮下钻，零卡片堆砌） */}
        <div className="divide-y divide-black/[0.05] md:hidden">
          {pageUsers.length === 0 ? (
            <div className="px-4 py-12 text-center text-[13px] text-[#8e8e94]">
              {t("No users match current filter.", "当前筛选条件下暂无匹配用户。")}
            </div>
          ) : (
            pageUsers.map((u) => {
              const b = billingMap.get(u.id)
              const uM = machinesByUser.get(u.id) ?? []
              const onlineCount = uM.filter((m) => m.status === "online").length
              const expanded = expandedUserId === u.id
              return (
                <div key={u.id}>
                  <button
                    type="button"
                    onClick={() => setExpandedUserId((cur) => (cur === u.id ? null : u.id))}
                    className={`flex w-full items-center justify-between gap-2.5 px-4 py-2.5 text-left transition ${
                      expanded ? "bg-[#f4f5f7]/80" : "active:bg-[#fafafa]"
                    }`}
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-2.5">
                      <ChevronDown
                        className={`h-3.5 w-3.5 shrink-0 text-[#8e8e94] transition-transform ${
                          expanded ? "rotate-180 text-[#141416]" : ""
                        }`}
                      />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5">
                          <span className="truncate text-[13px] font-semibold text-[#141416]">{u.name}</span>
                          {u.isAdmin && (
                            <span className="rounded-full bg-[#141416] px-1.5 py-0.2 font-mono text-[9px] font-semibold text-white">
                              ADMIN
                            </span>
                          )}
                        </div>
                        <p className="truncate font-mono text-[11px] text-[#71717a]">{u.email}</p>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-2 font-mono text-[11.5px]">
                      <span
                        className={`rounded-full px-2 py-0.5 font-semibold ${
                          onlineCount > 0 ? "bg-emerald-50 text-[#1f7a4c]" : "bg-[#f4f5f7] text-[#8e8e94]"
                        }`}
                      >
                        {onlineCount}/{uM.length}
                      </span>
                      <span className="min-w-[54px] text-right font-bold text-[#141416]">
                        {microToUsd(b?.balanceMicro ?? 0)}
                      </span>
                    </div>
                  </button>

                  <AnimatePresence initial={false}>
                    {expanded && (
                      <motion.div
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.2, ease: EASE_GALLERY }}
                        className="overflow-hidden border-t border-black/[0.05]"
                      >
                        {renderInlineExpandedDrawer(u)}
                      </motion.div>
                    )}
                  </AnimatePresence>
                </div>
              )
            })
          )}
        </div>

        {/* 紧凑分页底栏（与 HubUsageAnalytics 一致） */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] text-[#71717a] sm:px-5">
          <span className="font-mono">
            {t(
              `Showing ${pageStart}–${pageEnd} of ${filteredUsers.length} (${PAGE_SIZE} / page)`,
              `第 ${pageStart}–${pageEnd} 位，共 ${filteredUsers.length} 位（每页 ${PAGE_SIZE} 位）`,
            )}
          </span>
          <div className="flex items-center gap-1">
            <button
              type="button"
              disabled={safePage <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="inline-flex h-8 items-center gap-1 rounded-[9px] border border-black/[0.08] bg-white px-2.5 text-[12px] font-medium text-[#141416] transition hover:border-black/25 disabled:opacity-40"
            >
              <ChevronLeft className="h-3.5 w-3.5" />
              <span>{t("Prev", "上一页")}</span>
            </button>
            <span className="px-2 font-mono text-[11.5px]">
              {safePage} / {totalPages}
            </span>
            <button
              type="button"
              disabled={safePage >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              className="inline-flex h-8 items-center gap-1 rounded-[9px] border border-black/[0.08] bg-white px-2.5 text-[12px] font-medium text-[#141416] transition hover:border-black/25 disabled:opacity-40"
            >
              <span>{t("Next", "下一页")}</span>
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </PrismCard>
    </div>
  )
}
