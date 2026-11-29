import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Activity,
  AlertCircle,
  AlertTriangle,
  ArrowDownUp,
  Check,
  Cloud,
  CreditCard,
  Globe,
  HardDrive,
  KeyRound,
  Laptop,
  Monitor,
  Network,
  Plus,
  Search,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  SlidersHorizontal,
  Smartphone,
  Trash2,
  Wallet,
  X,
  type LucideIcon,
} from "lucide-react"

import { HubUsageAnalytics } from "../account/HubUsageAnalytics"
import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismConfirmDialog,
  PrismModal,
  PrismSelect,
  PrismSwitch,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import {
  formatDataVolume,
  formatRelativeTime,
  formatSpeed,
  machineNetChips,
  microToUsd,
  pathLabel,
  type User,
} from "../../lib/hubApi"
import {
  adjustAdminUserBalance,
  deleteAdminMachine,
  deleteAdminUser,
  disableAdminUser2FA,
  fetchAdminUserRelayCloudAnalytics,
  fetchAdminUserSecurityLogs,
  fetchAdminUserSubscription,
  grantAdminUserSubscription,
  resetAdminUserPassword,
  revokeAdminUserSessions,
  saveAdminCloudGrant,
  setAdminUserDisabled,
  setAdminUserRole,
  type AdminBillingUserSummary,
  type AdminMachine,
  type AdminPlan,
  type AdminUserSubscriptionDetail,
  type CloudSpaceAuditEntry,
  type CloudSpaceGrantItem,
  type UserRelayCloudAnalytics,
  type UserSecurityLogs,
} from "../../lib/adminApi"

export type UserDetailTab = "machines" | "usage" | "cloud-relay" | "security"

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

function fmtShortTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "—"
  const mo = String(d.getMonth() + 1).padStart(2, "0")
  const da = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  return `${mo}-${da} ${hh}:${mi}`
}

function ProgressMeter({ used, limit, color }: { used: number; limit: number; color: string }) {
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-black/[0.06]">
      <motion.div
        initial={{ width: 0 }}
        animate={{ width: `${pct}%` }}
        transition={{ duration: 0.4, ease: EASE_GALLERY }}
        className="h-full rounded-full"
        style={{ backgroundColor: color }}
      />
    </div>
  )
}

export function AdminUserDetailWorkspace({
  user,
  currentUserId,
  billing,
  grant,
  plans,
  machines,
  cloudAudit,
  isMobileSplit,
  refreshKey,
  onReloadParent,
  onDeletedUser,
}: {
  user: User
  currentUserId: string
  billing: AdminBillingUserSummary | undefined
  grant: CloudSpaceGrantItem | undefined
  plans: AdminPlan[]
  machines: AdminMachine[]
  cloudAudit: CloudSpaceAuditEntry[]
  isMobileSplit: boolean
  refreshKey: number
  onReloadParent: () => Promise<void>
  onDeletedUser: () => void
}) {
  const { locale, t } = useLocale()
  const [activeTab, setActiveTab] = useState<UserDetailTab>("machines")
  const [feedback, setFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  // Tab 1 (Machines — 1:1 with personal Machines page)
  const [machineQuery, setMachineQuery] = useState("")
  const [selectedMachineId, setSelectedMachineId] = useState<string | null>(machines[0]?.id ?? null)

  // Tab 2 (Usage & Plans — 1:1 with HubBillingView + HubUsageAnalytics)
  const [billingSubTab, setBillingSubTab] = useState<"usage" | "plans">("usage")
  const [subDetail, setSubDetail] = useState<AdminUserSubscriptionDetail | null>(null)

  // Tab 3 (Cloud Space & Relay SLA)
  const [relayAnalytics, setRelayAnalytics] = useState<UserRelayCloudAnalytics | null>(null)

  // Tab 4 (Security & Login Audit)
  const [secLogs, setSecLogs] = useState<UserSecurityLogs | null>(null)
  const [secFilter, setSecFilter] = useState<"all" | "failed" | "success">("all")

  // Custom Modals & Confirmations (ZERO browser-native confirm/alert!)
  const [confirmUnbindMachine, setConfirmUnbindMachine] = useState<AdminMachine | null>(null)
  const [confirmDisable2FA, setConfirmDisable2FA] = useState(false)
  const [confirmDeleteUser, setConfirmDeleteUser] = useState(false)
  const [confirmRevokeSessions, setConfirmRevokeSessions] = useState(false)

  const [grantModalOpen, setGrantModalOpen] = useState(false)
  const [grantPlanId, setGrantPlanId] = useState(plans[0]?.id ?? "")
  const [grantCycles, setGrantCycles] = useState(1)
  const [grantNote, setGrantNote] = useState("")

  const [balanceModalDir, setBalanceModalDir] = useState<null | 1 | -1>(null)
  const [balAmount, setBalAmount] = useState("")
  const [balNote, setBalNote] = useState("")

  const [cloudModalOpen, setCloudModalOpen] = useState(false)
  const [csMaxSessions, setCsMaxSessions] = useState(String(grant?.maxSessions ?? 2))
  const [csExpiresAt, setCsExpiresAt] = useState(grant?.expiresAt ? grant.expiresAt.slice(0, 10) : "")

  const [pwModalOpen, setPwModalOpen] = useState(false)
  const [newPassword, setNewPassword] = useState("")

  const [busyAction, setBusyAction] = useState<string | null>(null)

  const loadUserDetails = useCallback(async () => {
    const [subRes, relayRes, secRes] = await Promise.all([
      fetchAdminUserSubscription(user.id),
      fetchAdminUserRelayCloudAnalytics(user.id),
      fetchAdminUserSecurityLogs(user.id),
    ])
    setSubDetail(subRes)
    setRelayAnalytics(relayRes)
    setSecLogs(secRes)
  }, [user.id])

  useEffect(() => {
    void loadUserDetails()
  }, [loadUserDetails, refreshKey])

  useEffect(() => {
    setSelectedMachineId((prev) =>
      prev && machines.some((m) => m.id === prev) ? prev : machines[0]?.id ?? null,
    )
  }, [machines])

  useEffect(() => {
    if (!grantPlanId && plans[0]) setGrantPlanId(plans[0].id)
  }, [plans, grantPlanId])

  useEffect(() => {
    setCsMaxSessions(String(grant?.maxSessions ?? 2))
    setCsExpiresAt(grant?.expiresAt ? grant.expiresAt.slice(0, 10) : "")
  }, [grant])

  const onlineMachines = useMemo(() => machines.filter((m) => m.status === "online"), [machines])
  const filteredMachines = useMemo(() => {
    const q = machineQuery.trim().toLowerCase()
    if (!q) return machines
    return machines.filter(
      (m) =>
        m.name.toLowerCase().includes(q) ||
        m.platform.toLowerCase().includes(q) ||
        m.localIp.toLowerCase().includes(q) ||
        (m.publicIp ?? "").toLowerCase().includes(q),
    )
  }, [machines, machineQuery])

  const selectedMachine =
    filteredMachines.find((m) => m.id === selectedMachineId) ?? filteredMachines[0] ?? null

  const filteredSecEvents = useMemo(() => {
    const evs = secLogs?.events ?? []
    if (secFilter === "failed") return evs.filter((e) => !e.success)
    if (secFilter === "success") return evs.filter((e) => e.success)
    return evs
  }, [secLogs, secFilter])

  const notify = (tone: "ok" | "err", text: string) => setFeedback({ tone, text })
  const isSelf = user.id === currentUserId

  // ── Mutation Handlers ──
  const handleConfirmUnbindMachine = async () => {
    if (!confirmUnbindMachine) return
    setBusyAction("unbind-m")
    try {
      await deleteAdminMachine(confirmUnbindMachine.id)
      const name = confirmUnbindMachine.name
      setConfirmUnbindMachine(null)
      await onReloadParent()
      notify("ok", t(`Disconnected and unbound "${name}".`, `已强制下线并解绑「${name}」。`))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Unbind failed", "解绑失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleGrantPlan = async (e: FormEvent) => {
    e.preventDefault()
    if (!grantPlanId) return
    setBusyAction("grant-plan")
    try {
      await grantAdminUserSubscription(user.id, {
        planId: grantPlanId,
        cycles: grantCycles,
        note: grantNote.trim() || undefined,
      })
      setGrantModalOpen(false)
      setGrantNote("")
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify("ok", t("Plan granted & synced to online devices.", "套餐已发放并推送至该用户在线设备。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Grant failed", "发放失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleBalanceSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (!balanceModalDir) return
    const raw = Math.abs(Number(balAmount))
    if (!Number.isFinite(raw) || raw <= 0) {
      notify("err", t("Enter a positive amount.", "请输入大于 0 的美元金额。"))
      return
    }
    setBusyAction("balance")
    try {
      await adjustAdminUserBalance(user.id, raw * balanceModalDir, balNote)
      setBalanceModalDir(null)
      setBalAmount("")
      setBalNote("")
      await onReloadParent()
      notify(
        "ok",
        balanceModalDir > 0
          ? t(`Credited $${raw.toFixed(2)}.`, `已加款 $${raw.toFixed(2)} 并写入计费审计。`)
          : t(`Debited $${raw.toFixed(2)}.`, `已扣款 $${raw.toFixed(2)} 并写入计费审计。`),
      )
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Adjust failed", "调账失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleToggleCloudGrant = async (enabled: boolean) => {
    setBusyAction("cloud-toggle")
    try {
      await saveAdminCloudGrant(user.id, {
        enabled,
        maxSessions: grant?.maxSessions ?? 2,
        expiresAt: grant?.expiresAt ?? "",
      })
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify(
        "ok",
        enabled
          ? t("Cloud Space access enabled.", "已开通该用户的云空间权限。")
          : t("Cloud Space revoked and active tunnels closed.", "已关闭云空间并断开全部活跃会话通道。"),
      )
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Update failed", "更新失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleSaveCloudLimits = async (e: FormEvent) => {
    e.preventDefault()
    setBusyAction("cloud-save")
    try {
      await saveAdminCloudGrant(user.id, {
        enabled: grant?.enabled ?? true,
        maxSessions: Math.max(1, Number(csMaxSessions) || 1),
        expiresAt: csExpiresAt.trim() ? `${csExpiresAt.trim()}T23:59:59Z` : "",
      })
      setCloudModalOpen(false)
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify("ok", t("Cloud Space limits updated.", "云空间并发上限与到期时间已保存。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleResetPassword = async (e: FormEvent) => {
    e.preventDefault()
    setBusyAction("pw")
    try {
      await resetAdminUserPassword(user.id, newPassword)
      setPwModalOpen(false)
      setNewPassword("")
      notify("ok", t("Password updated.", "已强制重置该用户登录密码。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Reset failed", "重置失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleConfirmDisable2FA = async () => {
    setBusyAction("2fa")
    try {
      await disableAdminUser2FA(user.id)
      setConfirmDisable2FA(false)
      await onReloadParent()
      notify("ok", t("2FA disabled.", "已强制解除该用户的双因素认证。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Failed", "操作失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleConfirmDeleteUser = async () => {
    if (isSelf) return
    setBusyAction("del-user")
    try {
      await deleteAdminUser(user.id)
      setConfirmDeleteUser(false)
      onDeletedUser()
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Delete failed", "删除失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleToggleUserDisabled = async (nextDisabled: boolean) => {
    if (isSelf && nextDisabled) return
    setBusyAction("disable-user")
    try {
      await setAdminUserDisabled(user.id, nextDisabled)
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify(
        "ok",
        nextDisabled
          ? t("Account frozen and active sessions evicted.", "已冻结该账号并立即踢下线。")
          : t("Account re-enabled.", "已解除该账号的冻结状态。"),
      )
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Operation failed", "操作失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleToggleUserAdmin = async (nextAdmin: boolean) => {
    if (isSelf && !nextAdmin) return
    setBusyAction("role-user")
    try {
      await setAdminUserRole(user.id, nextAdmin)
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify(
        "ok",
        nextAdmin
          ? t("Granted admin privileges.", "已授予该账号管理员权限。")
          : t("Revoked admin privileges.", "已撤销该账号管理员权限。"),
      )
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Operation failed", "操作失败"))
    } finally {
      setBusyAction(null)
    }
  }

  const handleConfirmRevokeSessions = async () => {
    setBusyAction("revoke-sess")
    try {
      await revokeAdminUserSessions(user.id)
      setConfirmRevokeSessions(false)
      await Promise.all([onReloadParent(), loadUserDetails()])
      notify("ok", t("All tokens & live tunnels revoked.", "已吊销该账号全部登录令牌并断开在线连接。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Revoke failed", "吊销失败"))
    } finally {
      setBusyAction(null)
    }
  }

  // ── 1:1 Machine Detail Inspector Body (mirrors AccountPage.tsx renderMachineDetailBody) ──
  const renderMachineDetailBody = (machine: AdminMachine) => (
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
          <div className="flex items-center gap-2">
            <h2 className="truncate text-[20px] font-semibold tracking-[-0.02em] text-[#141416]">
              {machine.name}
            </h2>
            <span
              className={`shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                machine.status === "online"
                  ? "bg-emerald-50 text-[#1f7a4c]"
                  : "bg-black/[0.06] text-[#71717a]"
              }`}
            >
              {machine.status === "online" ? t("Online", "在线") : t("Offline", "离线")}
            </span>
          </div>
          <p className="mt-1 font-mono text-[12px] text-[#71717a]">
            {machine.id} · {machine.platform} / {machine.arch}
          </p>
        </div>

        <button
          type="button"
          onClick={() => setConfirmUnbindMachine(machine)}
          className="inline-flex h-8.5 shrink-0 items-center gap-1.5 rounded-full bg-rose-50 px-3.5 text-[12px] font-semibold text-rose-600 transition hover:bg-rose-100"
        >
          <Trash2 className="h-3.5 w-3.5" />
          <span>{t("Force Unbind", "强制下线解绑")}</span>
        </button>
      </div>

      {/* 4 格基础网络元数据（与个人机器页一致） */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div className="rounded-[16px] bg-[#fafafa] p-3.5">
          <p className="text-[11px] text-[#8e8e94]">{t("Local IP", "局域网 IP")}</p>
          <p className="mt-1 font-mono text-[13px] font-semibold text-[#141416]">
            {machine.localIp || "—"}
          </p>
        </div>
        <div className="rounded-[16px] bg-[#fafafa] p-3.5">
          <p className="text-[11px] text-[#8e8e94]">{t("Public IP", "公网出口 IP")}</p>
          <p className="mt-1 font-mono text-[13px] font-semibold text-[#141416]">
            {machine.publicIp || "—"}
          </p>
        </div>
        <div className="rounded-[16px] bg-[#fafafa] p-3.5">
          <p className="text-[11px] text-[#8e8e94]">{t("Heartbeat", "最近心跳")}</p>
          <p className="mt-1 text-[13px] font-semibold text-[#141416]">
            {formatRelativeTime(machine.lastHeartbeat, locale)}
          </p>
        </div>
        <div className="rounded-[16px] bg-[#fafafa] p-3.5">
          <p className="text-[11px] text-[#8e8e94]">{t("Role", "主机角色")}</p>
          <p className="mt-1 text-[13px] font-semibold text-[#141416]">
            {machine.role === "controller" ? t("Controller", "主控节点") : t("Standard Node", "普通节点")}
          </p>
        </div>
      </div>

      {/* 实时通道与对端连接明细（1:1 复刻个人机器页） */}
      <div>
        <h3 className="text-[13.5px] font-semibold text-[#141416]">
          {t("Network Transport & Peer Links", "网络传输与对端连接明细")}
        </h3>
        {!machine.netStatus ? (
          <p className="mt-2 rounded-[16px] bg-[#fafafa] px-4 py-3 text-[12.5px] text-[#8e8e94]">
            {t(
              "No live netStatus reported (offline or older runtime).",
              "该节点当前未上报实时网络状态（离线或旧版本客户端）。",
            )}
          </p>
        ) : (
          <div className="mt-3 space-y-3">
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
              {(machineNetChips(machine, locale) ?? []).map((chip) => (
                <div
                  key={chip.key}
                  className="flex items-center justify-between rounded-[14px] bg-[#fafafa] px-3.5 py-2.5"
                >
                  <div>
                    <p className="text-[12.5px] font-semibold text-[#141416]">{chip.label}</p>
                    <p className="text-[11px] text-[#8e8e94]">
                      {chip.available
                        ? t("Available", "通道可用")
                        : chip.reason || t("Unavailable", "不可用")}
                    </p>
                  </div>
                  <span
                    className={`rounded-full px-2.5 py-0.5 font-mono text-[11px] font-semibold ${
                      chip.active > 0
                        ? chip.key === "direct"
                          ? "bg-emerald-50 text-[#1f7a4c]"
                          : chip.key === "p2p"
                            ? "bg-blue-50 text-[#1c57e8]"
                            : "bg-violet-50 text-[#7c3aed]"
                        : "bg-black/[0.05] text-[#71717a]"
                    }`}
                  >
                    {chip.active} {t("active", "活跃")}
                  </span>
                </div>
              ))}
            </div>

            {machine.netStatus.links.length > 0 && (
              <div className="overflow-x-auto rounded-[16px] border border-black/[0.06]">
                <table className="w-full text-left text-[12px]">
                  <thead className="bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-3.5 py-2 font-medium">{t("Peer", "对端节点")}</th>
                      <th className="px-3.5 py-2 font-medium">{t("Path", "连接方式")}</th>
                      <th className="px-3.5 py-2 font-medium">{t("Via", "经由端点")}</th>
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

  const sub = subDetail?.subscription
  const plan = sub?.plan ?? null

  return (
    <div className="space-y-4">
      {/* 4 个完整深度子页签栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="no-scrollbar inline-flex max-w-full overflow-x-auto rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              {
                id: "machines",
                label: t("Machines & Links", "旗下机器与连接"),
                icon: Network,
                badge: `${onlineMachines.length}/${machines.length}`,
              },
              {
                id: "usage",
                label: t("Usage & Plans", "用量与套餐"),
                icon: CreditCard,
              },
              {
                id: "cloud-relay",
                label: t("Cloud Space & Relay", "云空间与中继连接"),
                icon: Cloud,
              },
              {
                id: "security",
                label: t("Security & Account", "安全与账号"),
                icon: Shield,
                badge: secLogs && secLogs.failedCount7d > 0 ? `${secLogs.failedCount7d}` : undefined,
              },
            ] as Array<{ id: UserDetailTab; label: string; icon: LucideIcon; badge?: string }>
          ).map(({ id, label, icon: Icon, badge }) => {
            const active = activeTab === id
            return (
              <button
                key={id}
                type="button"
                onClick={() => {
                  setActiveTab(id)
                  setFeedback(null)
                }}
                className={`relative inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3.5 py-1.5 text-[12.5px] font-semibold transition ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="admin-user-workspace-tab"
                    transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
                    className="absolute inset-0 rounded-full bg-[#141416]"
                  />
                )}
                <Icon className="relative z-10 h-3.5 w-3.5" />
                <span className="relative z-10">{label}</span>
                {badge && (
                  <span
                    className={`relative z-10 rounded-full px-1.5 font-mono text-[10.5px] ${
                      active ? "bg-white/20 text-white" : "bg-black/[0.06] text-[#71717a]"
                    }`}
                  >
                    {badge}
                  </span>
                )}
              </button>
            )
          })}
        </div>

        {/* 右侧简明只读身份胶囊 */}
        <div className="flex flex-wrap items-center gap-2 text-[12px]">
          <span className="rounded-full bg-white px-3 py-1 font-mono font-bold text-[#141416] ring-1 ring-black/[0.06]">
            {microToUsd(billing?.balanceMicro ?? 0)}
          </span>
          <span
            className={`rounded-full px-3 py-1 font-semibold ${
              sub?.active ? "bg-violet-50 text-[#7c3aed]" : "bg-black/[0.05] text-[#71717a]"
            }`}
          >
            {sub?.active && plan ? plan.name : t("No Plan", "无套餐")}
          </span>
          {user.twoFactorEnabled && (
            <span className="rounded-full bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-[#1f7a4c]">
              2FA
            </span>
          )}
        </div>
      </div>

      {feedback && (
        <div
          className={`flex items-center justify-between gap-2 rounded-[14px] px-4 py-2.5 text-[12.5px] font-medium ${
            feedback.tone === "ok" ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-50 text-rose-700"
          }`}
        >
          <span className="inline-flex items-center gap-2">
            {feedback.tone === "ok" ? <Check className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
            <span>{feedback.text}</span>
          </span>
          <button type="button" onClick={() => setFeedback(null)}>
            <X className="h-3.5 w-3.5 opacity-60" />
          </button>
        </div>
      )}

      <AnimatePresence mode="wait">
        {/* ══════════════════════════════════════════════════════════════════
            TAB 1: 旗下机器与连接（1:1 复刻个人机器页：桌面锁高双栏 + 手机顶栏下拉）
           ══════════════════════════════════════════════════════════════════ */}
        {activeTab === "machines" && (
          <motion.div
            key="u-machines"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
          >
            {isMobileSplit ? (
              <div className="space-y-3.5">
                <PrismCard className="p-3.5">
                  <div className="flex items-center justify-between gap-2 pb-2">
                    <span className="text-[11.5px] font-semibold text-[#71717a]">
                      {t("Select Machine", "选择查看的机器")}
                    </span>
                    <span className="font-mono text-[11px] text-[#8e8e94]">
                      {onlineMachines.length}/{machines.length} {t("online", "在线")}
                    </span>
                  </div>
                  {machines.length === 0 ? (
                    <p className="py-2 text-[12.5px] text-[#8e8e94]">
                      {t("No bound machines.", "该用户暂未绑定任何机器。")}
                    </p>
                  ) : (
                    <PrismSelect
                      fullWidth
                      value={selectedMachine?.id ?? ""}
                      onChange={setSelectedMachineId}
                      ariaLabel={t("Select machine", "选择机器")}
                      options={machines.map((m) => ({
                        value: m.id,
                        label: m.name,
                        meta: `${m.platform} · ${m.status === "online" ? t("Online", "在线") : t("Offline", "离线")}`,
                        dotColor: m.status === "online" ? VTL_PALETTE.emerald : "#a1a1aa",
                      }))}
                    />
                  )}
                </PrismCard>

                <PrismCard className="p-5">
                  {selectedMachine ? (
                    renderMachineDetailBody(selectedMachine)
                  ) : (
                    <div className="flex flex-col items-center justify-center py-12 text-center text-[#8e8e94]">
                      <HardDrive className="h-7 w-7 opacity-40" />
                      <p className="mt-2 text-[13px]">{t("No bound machines", "暂无已绑定机器")}</p>
                    </div>
                  )}
                </PrismCard>
              </div>
            ) : (
              <div className="grid h-[calc(100vh-222px)] min-h-[500px] grid-cols-[minmax(270px,330px)_minmax(0,1fr)] gap-4 overflow-hidden">
                <PrismCard className="flex h-full min-h-0 flex-col overflow-hidden p-3">
                  <label className="relative mb-2.5 block shrink-0">
                    <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[#8e8e94]" />
                    <input
                      value={machineQuery}
                      onChange={(e) => setMachineQuery(e.target.value)}
                      placeholder={t("Filter machines or IP...", "筛选机器名或 IP...")}
                      className="h-9.5 w-full rounded-[12px] bg-[#f4f5f7] pl-8.5 pr-3 text-[12.5px] text-[#141416] outline-none transition focus:bg-white focus:ring-2 focus:ring-black/[0.08]"
                    />
                  </label>

                  <div className="no-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
                    {filteredMachines.length === 0 ? (
                      <div className="px-3 py-10 text-center text-[12.5px] text-[#8e8e94]">
                        {t("No matching machines", "没有匹配的机器")}
                      </div>
                    ) : (
                      filteredMachines.map((m) => {
                        const active = m.id === selectedMachine?.id
                        const OsIcon = platformIcon(m.platform)
                        const chips = machineNetChips(m, locale)
                        return (
                          <button
                            key={m.id}
                            type="button"
                            onClick={() => setSelectedMachineId(m.id)}
                            className={`flex w-full items-center gap-3 rounded-[16px] px-3 py-2.5 text-left transition ${
                              active
                                ? "bg-[#141416] text-white shadow-xs"
                                : "bg-[#fafafa] text-[#141416] hover:bg-black/[0.04]"
                            }`}
                          >
                            <span
                              className={`relative flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px] ${
                                active ? "bg-white/15 text-white" : "bg-white text-[#141416] shadow-2xs"
                              }`}
                            >
                              <OsIcon className="h-4 w-4" />
                              <span
                                className={`absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ${
                                  active ? "ring-[#141416]" : "ring-white"
                                } ${m.status === "online" ? "bg-[#1f7a4c]" : "bg-[#a1a1aa]"}`}
                              />
                            </span>
                            <div className="min-w-0 flex-1">
                              <p className="truncate text-[13px] font-semibold">{m.name}</p>
                              <p
                                className={`truncate font-mono text-[11px] ${
                                  active ? "text-white/65" : "text-[#8e8e94]"
                                }`}
                              >
                                {m.platform}/{m.arch} · {m.localIp}
                              </p>
                              {chips && chips.some((c) => c.active > 0) && (
                                <div className="mt-1 flex flex-wrap gap-1">
                                  {chips
                                    .filter((c) => c.active > 0)
                                    .map((c) => (
                                      <span
                                        key={c.key}
                                        className={`rounded-full px-1.5 py-0.2 text-[9.5px] font-semibold ${
                                          active
                                            ? "bg-white/18 text-white"
                                            : "bg-emerald-50 text-[#1f7a4c]"
                                        }`}
                                      >
                                        {c.label} {c.active}
                                      </span>
                                    ))}
                                </div>
                              )}
                            </div>
                          </button>
                        )
                      })
                    )}
                  </div>
                </PrismCard>

                <PrismCard className="no-scrollbar h-full min-h-0 overflow-y-auto p-6">
                  {selectedMachine ? (
                    renderMachineDetailBody(selectedMachine)
                  ) : (
                    <div className="flex h-full flex-col items-center justify-center text-center text-[#8e8e94]">
                      <HardDrive className="h-8 w-8 opacity-35" />
                      <p className="mt-2.5 text-[13px]">{t("Select a machine", "暂无已绑定机器")}</p>
                    </div>
                  )}
                </PrismCard>
              </div>
            )}
          </motion.div>
        )}

        {/* ══════════════════════════════════════════════════════════════════
            TAB 2: 用量与套餐（1:1 复刻个人用量与套餐 + 管理员发放套餐与余额调账弹窗）
           ══════════════════════════════════════════════════════════════════ */}
        {activeTab === "usage" && (
          <motion.div
            key="u-usage"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-4"
          >
            {/* 与个人用量与套餐一致的顶部分段切换 + 管理员发放/调账操作钮 */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="inline-flex items-center gap-1 rounded-full bg-white p-1 shadow-[0_4px_14px_-8px_rgba(24,24,27,0.12)] ring-1 ring-black/[0.06]">
                {(
                  [
                    { id: "usage", label: t("Usage & Logs (7d)", "用量明细（近 7 天）") },
                    { id: "plans", label: t("Plans & Balance", "套餐额度与调账") },
                  ] as const
                ).map((tab) => {
                  const active = billingSubTab === tab.id
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setBillingSubTab(tab.id)}
                      className={`relative rounded-full px-4 py-1.5 text-[12.5px] font-semibold transition-colors ${
                        active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                      }`}
                    >
                      {active && (
                        <motion.span
                          layoutId="admin-user-billing-mode"
                          transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
                          className="absolute inset-0 rounded-full bg-[#141416]"
                        />
                      )}
                      <span className="relative z-10">{tab.label}</span>
                    </button>
                  )
                })}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setGrantModalOpen(true)}
                  className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#141416] px-3.5 text-[12px] font-semibold text-white hover:bg-[#27272a]"
                >
                  <Plus className="h-3.5 w-3.5" />
                  <span>{t("Grant / Renew Plan", "发放 / 续期套餐")}</span>
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setBalAmount("")
                    setBalNote("")
                    setBalanceModalDir(1)
                  }}
                  className="inline-flex h-8.5 items-center gap-1 rounded-full bg-emerald-50 px-3.5 text-[12px] font-semibold text-[#1f7a4c] hover:bg-emerald-100"
                >
                  <Wallet className="h-3.5 w-3.5" />
                  <span>{t("Credit", "加款")}</span>
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setBalAmount("")
                    setBalNote("")
                    setBalanceModalDir(-1)
                  }}
                  className="inline-flex h-8.5 items-center gap-1 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#52525b] hover:bg-black/[0.08] hover:text-[#141416]"
                >
                  <span>{t("Debit", "扣款")}</span>
                </button>
              </div>
            </div>

            {billingSubTab === "usage" ? (
              /* 100% 复用完整个人版 HubUsageAnalytics（5 格 KPI + 7 天堆叠柱/折线图 + 速度排行 + 7x24 热力图 + 50/页按需分页失败展开表） */
              <HubUsageAnalytics adminUserId={user.id} />
            ) : (
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
                  <PrismCard className="p-5 lg:col-span-2">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div>
                        <p className="text-[11.5px] font-semibold uppercase tracking-[0.06em] text-[#8e8e94]">
                          {t("Active Subscription", "当前订阅套餐")}
                        </p>
                        <h3 className="mt-1 text-[20px] font-bold text-[#141416]">
                          {sub?.active && plan ? plan.name : t("No active subscription", "暂无有效订阅")}
                        </h3>
                        {sub?.expiresAt && (
                          <p className="mt-0.5 font-mono text-[12px] text-[#71717a]">
                            {t("Expires", "到期时间")}{" "}
                            {new Date(sub.expiresAt).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}
                          </p>
                        )}
                      </div>
                      <span
                        className={`rounded-full px-3 py-1 text-[11.5px] font-semibold ${
                          sub?.active ? "bg-emerald-50 text-[#1f7a4c]" : "bg-[#f4f5f7] text-[#71717a]"
                        }`}
                      >
                        {sub?.active ? t("Active", "生效中") : t("Inactive", "未激活")}
                      </span>
                    </div>

                    {sub?.active && (sub.window5h || sub.window7d) && (
                      <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
                        {sub.window5h && (
                          <div className="rounded-[16px] bg-[#fafafa] p-4">
                            <div className="flex items-center justify-between text-[12px]">
                              <span className="font-semibold text-[#52525b]">{t("5h Rolling Window", "5 小时滚动窗口")}</span>
                              <span className="font-mono font-bold text-[#141416]">
                                {microToUsd(sub.window5h.usedMicro)} / {microToUsd(sub.window5h.limitMicro)}
                              </span>
                            </div>
                            <div className="mt-2.5">
                              <ProgressMeter
                                used={sub.window5h.usedMicro}
                                limit={sub.window5h.limitMicro}
                                color={VTL_PALETTE.vermilion}
                              />
                            </div>
                          </div>
                        )}
                        {sub.window7d && (
                          <div className="rounded-[16px] bg-[#fafafa] p-4">
                            <div className="flex items-center justify-between text-[12px]">
                              <span className="font-semibold text-[#52525b]">{t("7d Weekly Window", "7 天周窗口")}</span>
                              <span className="font-mono font-bold text-[#141416]">
                                {microToUsd(sub.window7d.usedMicro)} / {microToUsd(sub.window7d.limitMicro)}
                              </span>
                            </div>
                            <div className="mt-2.5">
                              <ProgressMeter
                                used={sub.window7d.usedMicro}
                                limit={sub.window7d.limitMicro}
                                color={VTL_PALETTE.emerald}
                              />
                            </div>
                          </div>
                        )}
                      </div>
                    )}
                  </PrismCard>

                  <PrismCard className="flex flex-col justify-between p-5">
                    <div>
                      <p className="text-[11.5px] font-semibold uppercase tracking-[0.06em] text-[#8e8e94]">
                        {t("Account Balance", "账户余额")}
                      </p>
                      <p className="mt-2 font-mono text-[32px] font-bold leading-none text-[#141416]">
                        {microToUsd(billing?.balanceMicro ?? 0)}
                      </p>
                      <p className="mt-2 text-[12px] text-[#71717a]">
                        {t("Used for overflow or pay-as-you-go official calls.", "套餐额度用尽后自动无缝抵扣官方模型与联网搜索费用。")}
                      </p>
                    </div>
                    <div className="mt-4 flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          setBalAmount("")
                          setBalNote("")
                          setBalanceModalDir(1)
                        }}
                        className="h-9 flex-1 rounded-full bg-[#1f7a4c] text-[12.5px] font-semibold text-white hover:brightness-95"
                      >
                        {t("Credit Balance", "余额加款")}
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setBalAmount("")
                          setBalNote("")
                          setBalanceModalDir(-1)
                        }}
                        className="h-9 flex-1 rounded-full bg-[#f4f5f7] text-[12.5px] font-semibold text-[#141416] hover:bg-black/[0.08]"
                      >
                        {t("Debit", "余额扣款")}
                      </button>
                    </div>
                  </PrismCard>
                </div>

                {/* 官方窗口内分模型统计表 */}
                <PrismCard className="overflow-hidden">
                  <div className="border-b border-black/[0.05] px-5 py-3.5">
                    <h4 className="text-[13.5px] font-semibold text-[#141416]">
                      {t("Current Window Model Breakdown", "当前订阅周期官方模型消耗")}
                    </h4>
                  </div>
                  <div className="overflow-x-auto">
                    <table className="w-full text-left text-[12px]">
                      <thead className="bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                        <tr>
                          <th className="px-4 py-2.5 font-medium">{t("Model", "模型")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Requests", "请求")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Failed", "失败")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Input", "输入")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Output", "输出")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Cache Read", "缓存命中")}</th>
                          <th className="px-4 py-2.5 text-right font-medium">{t("Cost", "费用")}</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-black/[0.05] font-mono">
                        {(subDetail?.usage.models ?? []).map((um) => (
                          <tr key={um.modelId} className="hover:bg-[#fafafa]">
                            <td className="px-4 py-2.5 font-sans font-semibold text-[#141416]">{um.modelId}</td>
                            <td className="px-4 py-2.5 text-right">{um.requests}</td>
                            <td className="px-4 py-2.5 text-right text-rose-600">{um.failed}</td>
                            <td className="px-4 py-2.5 text-right">{um.inputTokens.toLocaleString()}</td>
                            <td className="px-4 py-2.5 text-right">{um.outputTokens.toLocaleString()}</td>
                            <td className="px-4 py-2.5 text-right text-[#1c57e8]">{um.cacheReadTokens.toLocaleString()}</td>
                            <td className="px-4 py-2.5 text-right font-bold text-[#1f7a4c]">{microToUsd(um.costMicro)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </PrismCard>
              </div>
            )}
          </motion.div>
        )}

        {/* ══════════════════════════════════════════════════════════════════
            TAB 3: 云空间与中继连接（专业流量分析 + SLA + 错误占比与根因归因 + 权限控制）
           ══════════════════════════════════════════════════════════════════ */}
        {activeTab === "cloud-relay" && (
          <motion.div
            key="u-cloud-relay"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-4"
          >
            {/* 1. 顶部 4 格核心 SLA 与流量 KPI */}
            {relayAnalytics && (() => {
              const vol7d = formatDataVolume(relayAnalytics.totalRelayBytes7d)
              const cloudVol = formatDataVolume(relayAnalytics.cloudSpaceBytes7d)
              const rt = formatSpeed(relayAnalytics.realtimeBytesPerSec)
              const monthUsed = formatDataVolume(relayAnalytics.monthlyUsedBytes)
              const monthQuota = formatDataVolume(relayAnalytics.monthlyQuotaBytes)
              const maxDayBytes = Math.max(
                ...relayAnalytics.dailySeries.map((d) => d.cloudBytes + d.relayBytes),
                1,
              )

              return (
                <>
                  <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
                    <PrismCard className="p-4">
                      <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                        <ArrowDownUp className="h-3.5 w-3.5 text-[#1f7a4c]" />
                        <span>{t("7d Relay Traffic", "7 天中继流量")}</span>
                      </p>
                      <p className="mt-1.5 font-mono text-[24px] font-bold leading-none text-[#141416]">
                        {vol7d.value}
                        <span className="ml-1 text-[12px] font-semibold text-[#71717a]">{vol7d.unit}</span>
                      </p>
                      <p className="mt-1.5 font-mono text-[11px] text-[#8e8e94]">
                        {t("Now", "实时")} {rt.value} {rt.unit} · {monthUsed.value}/{monthQuota.value}{monthQuota.unit}
                      </p>
                    </PrismCard>

                    <PrismCard className="p-4">
                      <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                        <Cloud className="h-3.5 w-3.5 text-[#1c57e8]" />
                        <span>{t("Cloud Space Usage", "云空间使用")}</span>
                      </p>
                      <p className="mt-1.5 font-mono text-[24px] font-bold leading-none text-[#141416]">
                        {relayAnalytics.activeCloudSessions}
                        <span className="text-[14px] font-semibold text-[#8e8e94]">
                          {" "}/ {grant?.maxSessions ?? 0}
                        </span>
                      </p>
                      <p className="mt-1.5 font-mono text-[11px] text-[#8e8e94]">
                        7d {relayAnalytics.totalSessions7d} {t("sessions", "次会话")} · {cloudVol.value}{cloudVol.unit}
                      </p>
                    </PrismCard>

                    <PrismCard className="p-4">
                      <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                        <Activity className="h-3.5 w-3.5 text-[#7c3aed]" />
                        <span>{t("Connection SLA (7d)", "连接 SLA (7d)")}</span>
                      </p>
                      <p
                        className={`mt-1.5 font-mono text-[24px] font-bold leading-none ${
                          relayAnalytics.slaAvailability7dPct >= 99
                            ? "text-[#1f7a4c]"
                            : relayAnalytics.slaAvailability7dPct >= 97
                              ? "text-amber-600"
                              : "text-rose-600"
                        }`}
                      >
                        {relayAnalytics.slaAvailability7dPct.toFixed(2)}%
                      </p>
                      <p className="mt-1.5 font-mono text-[11px] text-[#8e8e94]">
                        P50 {relayAnalytics.p50HandshakeMs}ms · P95 {relayAnalytics.p95HandshakeMs}ms
                      </p>
                    </PrismCard>

                    <PrismCard className="p-4">
                      <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                        <ShieldAlert className="h-3.5 w-3.5 text-rose-600" />
                        <span>{t("Error Share (7d)", "异常错误占比")}</span>
                      </p>
                      <p
                        className={`mt-1.5 font-mono text-[24px] font-bold leading-none ${
                          relayAnalytics.errorRatePct >= 2 ? "text-rose-600" : "text-[#141416]"
                        }`}
                      >
                        {relayAnalytics.errorRatePct.toFixed(2)}%
                      </p>
                      <p className="mt-1.5 font-mono text-[11px] text-[#8e8e94]">
                        {relayAnalytics.failedAttempts7d} / {relayAnalytics.totalAttempts7d} {t("connections", "次连接")}
                      </p>
                    </PrismCard>
                  </div>

                  {/* 2. 双栏专业诊断：左「7 天流量堆叠 + 60 点 SLA」 / 右「错误原因归因」 */}
                  <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
                    <PrismCard className="flex flex-col justify-between p-5 lg:col-span-6">
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <h3 className="text-[14px] font-semibold text-[#141416]">
                            {t("7-Day Relay vs Cloud Space Traffic", "近 7 天中继与云空间流量构成")}
                          </h3>
                          <div className="flex items-center gap-3 text-[11px] text-[#71717a]">
                            <span className="inline-flex items-center gap-1">
                              <span className="h-2 w-2 rounded-full bg-[#1c57e8]" />
                              {t("Cloud Space", "云空间")}
                            </span>
                            <span className="inline-flex items-center gap-1">
                              <span className="h-2 w-2 rounded-full bg-[#1f7a4c]" />
                              {t("Hub Relay", "普通中继")}
                            </span>
                          </div>
                        </div>

                        <div className="mt-5 flex h-[156px] items-end gap-2.5">
                          {relayAnalytics.dailySeries.map((d) => {
                            const total = d.cloudBytes + d.relayBytes
                            const totalPct = Math.max(10, Math.round((total / maxDayBytes) * 100))
                            const cloudShare = total > 0 ? Math.round((d.cloudBytes / total) * 100) : 0
                            const vol = formatDataVolume(total)
                            return (
                              <div key={d.day} className="flex h-full flex-1 flex-col items-center justify-end gap-1.5">
                                <span className="font-mono text-[10px] text-[#8e8e94]">
                                  {vol.value}{vol.unit}
                                </span>
                                <div
                                  style={{ height: `${totalPct}%` }}
                                  className="flex w-full max-w-[38px] flex-col justify-end overflow-hidden rounded-[8px] bg-[#1f7a4c]"
                                >
                                  <div
                                    style={{ height: `${cloudShare}%` }}
                                    className="w-full bg-[#1c57e8]"
                                  />
                                </div>
                                <span className="font-mono text-[10.5px] text-[#71717a]">{d.day}</span>
                              </div>
                            )
                          })}
                        </div>
                      </div>

                      <div className="mt-5 border-t border-black/[0.05] pt-3.5">
                        <div className="mb-1.5 flex items-center justify-between text-[11px] font-semibold text-[#8e8e94]">
                          <span>{t("TUNNEL SLA TIMELINE (60 PTS)", "通道 SLA 历史状态（60 点）")}</span>
                          <span className="font-mono text-[#1f7a4c]">
                            {relayAnalytics.slaAvailability7dPct.toFixed(2)}%
                          </span>
                        </div>
                        <div className="flex h-[22px] items-end gap-[2px]">
                          {relayAnalytics.history60.map((st, idx) => (
                            <span
                              key={idx}
                              className={`flex-1 rounded-full ${
                                st === "ok"
                                  ? "h-full bg-[#10b981]"
                                  : st === "degraded"
                                    ? "h-[60%] bg-[#f59e0b]"
                                    : "h-[35%] bg-[#ef4444]"
                              }`}
                            />
                          ))}
                        </div>
                        <div className="mt-1 flex justify-between font-mono text-[10px] text-[#a1a1aa]">
                          <span>PAST</span>
                          <span>NOW</span>
                        </div>
                      </div>
                    </PrismCard>

                    {/* 右侧：错误占比与根因归因 */}
                    <PrismCard className="p-5 lg:col-span-6">
                      <div className="flex items-center justify-between gap-2">
                        <h3 className="text-[14px] font-semibold text-[#141416]">
                          {t("Error Root-Cause Attribution", "错误占比与原因归因")}
                        </h3>
                        <span className="rounded-full bg-rose-50 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-rose-600">
                          {relayAnalytics.failedAttempts7d} {t("errors", "次异常")}
                        </span>
                      </div>

                      <div className="mt-4 space-y-3">
                        {relayAnalytics.errorAttributions.map((attr) => {
                          const barColor =
                            attr.severity === "high"
                              ? VTL_PALETTE.rose
                              : attr.severity === "medium"
                                ? VTL_PALETTE.amber
                                : VTL_PALETTE.cobalt
                          return (
                            <div key={attr.code} className="rounded-[14px] bg-[#fafafa] p-3">
                              <div className="flex items-center justify-between gap-2">
                                <span className="text-[12.5px] font-semibold text-[#141416]">{attr.label}</span>
                                <span className="shrink-0 font-mono text-[12px] font-bold text-[#141416]">
                                  {attr.count} {t("hits", "次")} ({attr.sharePct}%)
                                </span>
                              </div>
                              <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-black/[0.06]">
                                <div
                                  className="h-full rounded-full"
                                  style={{ width: `${attr.sharePct}%`, backgroundColor: barColor }}
                                />
                              </div>
                              <p className="mt-1.5 text-[11.5px] leading-[1.45] text-[#71717a]">
                                {attr.suggestion}
                              </p>
                            </div>
                          )
                        })}
                      </div>
                    </PrismCard>
                  </div>

                  {/* 3. 最近中继/云空间异常明细窄表 */}
                  <PrismCard className="overflow-hidden">
                    <div className="border-b border-black/[0.05] px-5 py-3">
                      <h3 className="text-[13.5px] font-semibold text-[#141416]">
                        {t("Recent Tunnel & Relay Errors", "近期连接异常明细")}
                      </h3>
                    </div>
                    <div className="overflow-x-auto">
                      <table className="w-full text-left text-[12px]">
                        <thead className="bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                          <tr>
                            <th className="px-4 py-2 font-medium">{t("Time", "时间")}</th>
                            <th className="px-4 py-2 font-medium">{t("Machine", "设备")}</th>
                            <th className="px-4 py-2 font-medium">{t("Category", "类型")}</th>
                            <th className="px-4 py-2 font-medium">{t("Error Code", "错误码")}</th>
                            <th className="px-4 py-2 text-right font-medium">{t("Latency", "耗时")}</th>
                            <th className="px-4 py-2 font-medium">{t("Root Detail", "排查信息")}</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-black/[0.05]">
                          {relayAnalytics.recentErrors.map((ev) => (
                            <tr key={ev.id} className="hover:bg-[#fafafa]">
                              <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[#71717a]">
                                {fmtShortTime(ev.at)}
                              </td>
                              <td className="whitespace-nowrap px-4 py-2.5 font-semibold text-[#141416]">
                                {ev.machineName}
                              </td>
                              <td className="whitespace-nowrap px-4 py-2.5">
                                <span className="rounded-full bg-[#f4f5f7] px-2 py-0.5 font-mono text-[10.5px] text-[#52525b]">
                                  {ev.category}
                                </span>
                              </td>
                              <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11.5px] text-rose-600">
                                {ev.errorCode}
                              </td>
                              <td className="whitespace-nowrap px-4 py-2.5 text-right font-mono text-[#52525b]">
                                {ev.latencyMs}ms
                              </td>
                              <td className="min-w-[260px] px-4 py-2.5 text-[#52525b]">{ev.detail}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </PrismCard>
                </>
              )
            })()}

            {/* 4. 云空间访问权限控制 + 该用户云空间审计表 */}
            <PrismCard className="overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-black/[0.05] px-5 py-4">
                <div className="flex items-center gap-3">
                  <span className="flex h-9.5 w-9.5 items-center justify-center rounded-[12px] bg-blue-50 text-[#1c57e8]">
                    <Cloud className="h-4.5 w-4.5" />
                  </span>
                  <div>
                    <h3 className="text-[14px] font-semibold text-[#141416]">
                      {t("Cloud Space Access Permissions", "云空间访问权限控制")}
                    </h3>
                    <p className="text-[12px] text-[#71717a]">
                      {grant?.enabled
                        ? `${t("Max sessions", "最大并发")} ${grant.maxSessions} · ${
                            grant.expiresAt
                              ? `${t("Expires", "到期")} ${new Date(grant.expiresAt).toLocaleDateString(
                                  locale === "zh" ? "zh-CN" : "en-US",
                                )}`
                              : t("Permanent", "长期有效")
                          }`
                        : t("Disabled (enabling grants browser proxy access to opted-in hosts)", "未开通（开启后允许该用户经云空间代理访问已开放的主机）")}
                    </p>
                  </div>
                </div>

                <div className="flex items-center gap-2.5">
                  <button
                    type="button"
                    onClick={() => setCloudModalOpen(true)}
                    className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
                  >
                    <SlidersHorizontal className="h-3.5 w-3.5" />
                    <span>{t("Edit Limits & Expiry", "修改并发与到期")}</span>
                  </button>
                  <PrismSwitch
                    checked={Boolean(grant?.enabled)}
                    disabled={busyAction === "cloud-toggle"}
                    color={VTL_PALETTE.cobalt}
                    ariaLabel="Toggle Cloud Space permission"
                    onChange={(next) => void handleToggleCloudGrant(next)}
                  />
                </div>
              </div>

              {cloudAudit.length > 0 && (
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-[12px]">
                    <thead className="bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                      <tr>
                        <th className="px-4 py-2 font-medium">{t("Time", "时间")}</th>
                        <th className="px-4 py-2 font-medium">{t("Action", "事件")}</th>
                        <th className="px-4 py-2 font-medium">{t("Machine", "目标设备")}</th>
                        <th className="px-4 py-2 font-medium">{t("Detail", "详情")}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-black/[0.05] font-mono">
                      {cloudAudit.slice(0, 8).map((ev) => (
                        <tr key={ev.id}>
                          <td className="whitespace-nowrap px-4 py-2 text-[#71717a]">{fmtShortTime(ev.at)}</td>
                          <td className="whitespace-nowrap px-4 py-2">
                            <span
                              className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                                ev.action.includes("revoke")
                                  ? "bg-rose-50 text-rose-600"
                                  : "bg-blue-50 text-[#1c57e8]"
                              }`}
                            >
                              {ev.action}
                            </span>
                          </td>
                          <td className="whitespace-nowrap px-4 py-2 text-[#141416]">{ev.targetMachine || "—"}</td>
                          <td className="px-4 py-2 text-[#71717a]">{ev.detail || "—"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </PrismCard>
          </motion.div>
        )}

        {/* ══════════════════════════════════════════════════════════════════
            TAB 4: 安全与账号（最近登录 IP + 失败尝试审计表 + 安全处置）
           ══════════════════════════════════════════════════════════════════ */}
        {activeTab === "security" && (
          <motion.div
            key="u-security"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-4"
          >
            {/* 1. 顶部安全态势摘要条 */}
            <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
              <PrismCard className="p-4">
                <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                  <Globe className="h-3.5 w-3.5 text-[#1c57e8]" />
                  <span>{t("Last Successful Login", "最近成功登录 IP")}</span>
                </p>
                <p className="mt-1.5 font-mono text-[16px] font-bold text-[#141416]">
                  {secLogs?.lastSuccessLogin?.ip ?? "—"}
                </p>
                <p className="mt-1 truncate text-[11.5px] text-[#8e8e94]">
                  {secLogs?.lastSuccessLogin
                    ? `${secLogs.lastSuccessLogin.geo} · ${formatRelativeTime(secLogs.lastSuccessLogin.at, locale)}`
                    : "—"}
                </p>
              </PrismCard>

              <PrismCard className="p-4">
                <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                  <AlertCircle className="h-3.5 w-3.5 text-rose-600" />
                  <span>{t("Failed Login Attempts (7d)", "近 7 天失败登录尝试")}</span>
                </p>
                <p
                  className={`mt-1.5 font-mono text-[22px] font-bold leading-none ${
                    (secLogs?.failedCount7d ?? 0) >= 3 ? "text-rose-600" : "text-[#141416]"
                  }`}
                >
                  {secLogs?.failedCount7d ?? 0}
                  <span className="ml-1.5 text-[12px] font-medium text-[#8e8e94]">
                    {t("attempts", "次失败")}
                  </span>
                </p>
                <p className="mt-1.5 text-[11.5px] text-[#8e8e94]">
                  {t("Distinct source IPs:", "来源 IP 数：")} {secLogs?.uniqueIps7d ?? 0}
                </p>
              </PrismCard>

              <PrismCard className="p-4">
                <p className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#71717a]">
                  <ShieldCheck className="h-3.5 w-3.5 text-[#1f7a4c]" />
                  <span>{t("2FA Protection", "双因素认证状态")}</span>
                </p>
                <p
                  className={`mt-1.5 text-[18px] font-bold ${
                    user.twoFactorEnabled ? "text-[#1f7a4c]" : "text-amber-600"
                  }`}
                >
                  {user.twoFactorEnabled ? t("Enabled (TOTP)", "已开启 (TOTP)") : t("Not Enabled", "未开启")}
                </p>
                <p className="mt-1 font-mono text-[11.5px] text-[#8e8e94]">
                  {t("Joined", "注册于")}{" "}
                  {new Date(user.createdAt).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}
                </p>
              </PrismCard>
            </div>

            {/* 2. 最近登录与错误尝试窄行审计表 */}
            <PrismCard className="overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-black/[0.05] px-5 py-3">
                <h3 className="text-[13.5px] font-semibold text-[#141416]">
                  {t("Login History & Failed Attempts", "最近登录与错误尝试记录")}
                </h3>
                <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
                  {(
                    [
                      { id: "all", label: t("All", "全部") },
                      { id: "failed", label: t("Failed Only", "仅失败尝试") },
                      { id: "success", label: t("Success", "仅成功") },
                    ] as const
                  ).map((tab) => (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setSecFilter(tab.id)}
                      className={`rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition ${
                        secFilter === tab.id
                          ? "bg-[#f4f4f5] text-[#141416]"
                          : "text-[#71717a] hover:text-[#141416]"
                      }`}
                    >
                      {tab.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="overflow-x-auto">
                <table className="w-full text-left text-[12px]">
                  <thead className="bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2 font-medium">{t("Time", "时间")}</th>
                      <th className="px-4 py-2 font-medium">{t("Result", "结果")}</th>
                      <th className="px-4 py-2 font-medium">{t("Source IP & Geo", "来源 IP 与归属地")}</th>
                      <th className="px-4 py-2 font-medium">{t("Method", "认证方式")}</th>
                      <th className="px-4 py-2 font-medium">{t("Client", "客户端")}</th>
                      <th className="px-4 py-2 font-medium">{t("Failure Reason", "异常原因")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {filteredSecEvents.map((ev) => (
                      <tr key={ev.id} className={ev.success ? "hover:bg-[#fafafa]" : "bg-rose-50/35 hover:bg-rose-50/60"}>
                        <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[#71717a]">
                          {fmtShortTime(ev.at)}
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5">
                          <span
                            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                              ev.success ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-100 text-rose-700"
                            }`}
                          >
                            <span
                              className={`h-1.5 w-1.5 rounded-full ${
                                ev.success ? "bg-[#1f7a4c]" : "bg-rose-600"
                              }`}
                            />
                            {ev.success ? t("Success", "成功") : t("Failed", "失败")}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5">
                          <span className="font-mono font-semibold text-[#141416]">{ev.ip}</span>
                          <span className="ml-2 text-[11.5px] text-[#8e8e94]">{ev.geo}</span>
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11.5px] text-[#52525b]">
                          {ev.method}
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-[#52525b]">{ev.client}</td>
                        <td className="min-w-[220px] px-4 py-2.5 text-[11.5px] text-rose-700">
                          {ev.failReason || "—"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </PrismCard>

            {/* 3. 管理员账号处置行（全部采用自定义弹窗确认，绝不用浏览器原生弹窗） */}
            <PrismCard className="divide-y divide-black/[0.05] overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <ShieldAlert className="h-4 w-4 text-amber-600" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-[#141416]">
                      {t("Freeze / Disable Account", "账号冻结状态")}
                    </p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {t(
                        "Immediately block sign-in, official gateway & evict all live connections",
                        "开启后立即阻断登录、官方网关调用并断开全部在线连接",
                      )}
                    </p>
                  </div>
                </div>
                <PrismSwitch
                  checked={Boolean(user.disabled)}
                  disabled={isSelf || busyAction === "disable-user"}
                  onChange={(val) => void handleToggleUserDisabled(val)}
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <Shield className="h-4 w-4 text-[#1c57e8]" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-[#141416]">
                      {t("Administrator Role", "管理员权限")}
                    </p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {isSelf
                        ? t(
                            "Cannot demote yourself in web console (use localhost Ops UI for emergency recovery)",
                            "网页后台不可撤销自身管理员权限（盗号应急请走本机 127.0.0.1 运维台）",
                          )
                        : t("Grant or revoke Hub admin console access", "授予或回收该用户的管理后台访问权")}
                    </p>
                  </div>
                </div>
                <PrismSwitch
                  checked={Boolean(user.isAdmin)}
                  disabled={isSelf || busyAction === "role-user"}
                  onChange={(val) => void handleToggleUserAdmin(val)}
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <Activity className="h-4 w-4 text-[#52525b]" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-[#141416]">
                      {t("Revoke Active Sessions", "吊销全部活跃令牌与连接")}
                    </p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {t(
                        "Invalidate issued JWTs, official sessions & kick online machines immediately",
                        "递增该账号令牌版本，令已签发 JWT 失效并踢下线所有设备",
                      )}
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setConfirmRevokeSessions(true)}
                  className="inline-flex h-8.5 items-center rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
                >
                  {t("Revoke Sessions", "踢下线")}
                </button>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <KeyRound className="h-4 w-4 text-[#52525b]" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-[#141416]">{t("Reset Login Password", "强制重置登录密码")}</p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {t("Directly overwrite bcrypt password hash without old password", "直接覆盖密码哈希，用于用户忘记密码或账号被盗应急处置")}
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setNewPassword("")
                    setPwModalOpen(true)
                  }}
                  className="inline-flex h-8.5 items-center rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
                >
                  {t("Reset Password", "重置密码")}
                </button>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <ShieldOff className="h-4 w-4 text-amber-600" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-[#141416]">{t("Force Disable 2FA", "强制解除双因素认证")}</p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {t("Clear TOTP secret & recovery codes if authenticator is lost", "清空 TOTP 密钥与恢复码，便于用户重新登录绑定")}
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  disabled={!user.twoFactorEnabled}
                  onClick={() => setConfirmDisable2FA(true)}
                  className="inline-flex h-8.5 items-center rounded-full bg-amber-50 px-3.5 text-[12px] font-semibold text-amber-800 hover:bg-amber-100 disabled:opacity-35"
                >
                  {t("Disable 2FA", "解除 2FA")}
                </button>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <Trash2 className="h-4 w-4 text-rose-600" />
                  <div>
                    <p className="text-[13.5px] font-semibold text-rose-700">{t("Delete User Account", "永久删除该用户")}</p>
                    <p className="text-[12px] text-[#8e8e94]">
                      {isSelf
                        ? t("Protected: cannot delete currently signed-in admin.", "安全保护：不可删除当前登录管理员自身。")
                        : t("Deletes user, API keys, devices & active cloud sessions.", "同步清理用户、密钥、设备绑定与活跃云空间会话。")}
                    </p>
                  </div>
                </div>
                {!isSelf && (
                  <button
                    type="button"
                    onClick={() => setConfirmDeleteUser(true)}
                    className="inline-flex h-8.5 items-center rounded-full bg-rose-50 px-3.5 text-[12px] font-semibold text-rose-600 hover:bg-rose-100"
                  >
                    {t("Delete Account", "删除账号")}
                  </button>
                )}
              </div>
            </PrismCard>
          </motion.div>
        )}
      </AnimatePresence>

      {/* ══════════════════════════════════════════════════════════════════
          ALL CUSTOM MODALS & CONFIRMATION DIALOGS (ZERO browser native confirm)
         ══════════════════════════════════════════════════════════════════ */}
      <PrismConfirmDialog
        open={Boolean(confirmUnbindMachine)}
        title={t("Force Disconnect & Unbind Machine", "强制下线并解绑机器")}
        description={
          confirmUnbindMachine
            ? t(
                `Disconnect "${confirmUnbindMachine.name}" (${confirmUnbindMachine.localIp}) immediately? Signaling WebSocket and Cloud Space tunnel will close, and hardware ID lock will be released.`,
                `确定强制下线并解绑「${confirmUnbindMachine.name}」（${confirmUnbindMachine.localIp}）？信令连接与云空间隧道将立即中断，设备硬件锁也会被释放。`,
              )
            : ""
        }
        confirmLabel={t("Confirm Unbind", "确认强制解绑")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
        busy={busyAction === "unbind-m"}
        onConfirm={handleConfirmUnbindMachine}
        onCancel={() => setConfirmUnbindMachine(null)}
      />

      <PrismConfirmDialog
        open={confirmDisable2FA}
        title={t("Force Disable 2FA", "确认强制解除 2FA")}
        description={t(
          `Clear TOTP secret and all recovery codes for "${user.name}" (${user.email})? They will be able to sign in with password only until re-enabling 2FA.`,
          `确定清空「${user.name}」（${user.email}）的双因素认证密钥与恢复码？解除后该账号仅需密码即可登录。`,
        )}
        confirmLabel={t("Disable 2FA", "确认解除")}
        cancelLabel={t("Cancel", "取消")}
        tone="warning"
        busy={busyAction === "2fa"}
        onConfirm={handleConfirmDisable2FA}
        onCancel={() => setConfirmDisable2FA(false)}
      />

      <PrismConfirmDialog
        open={confirmRevokeSessions}
        title={t("Revoke Active Sessions", "确认吊销全部活跃会话")}
        description={t(
          `Invalidate all JWT tokens, official gateway tickets, and live signaling/relay connections for "${user.name}" (${user.email}) immediately?`,
          `确定立即吊销「${user.name}」（${user.email}）所有已签发的登录令牌，并强制断开其全部在线设备连接？`,
        )}
        confirmLabel={t("Confirm Revoke", "确认吊销")}
        cancelLabel={t("Cancel", "取消")}
        tone="warning"
        busy={busyAction === "revoke-sess"}
        onConfirm={handleConfirmRevokeSessions}
        onCancel={() => setConfirmRevokeSessions(false)}
      />

      <PrismConfirmDialog
        open={confirmDeleteUser}
        title={t("Permanently Delete User", "确认永久删除用户")}
        description={t(
          `Permanently delete "${user.name}" (${user.email})? This removes their account, API keys, ${machines.length} bound machine(s), and revokes all active JWT and Cloud Space sessions. This action cannot be undone.`,
          `确定永久删除用户「${user.name}」（${user.email}）？将同时删除其账号、API 密钥、名下 ${machines.length} 台设备并立即失效全部登录与云空间会话，且不可撤销。`,
        )}
        confirmLabel={t("Delete Permanently", "确认永久删除")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
        busy={busyAction === "del-user"}
        onConfirm={handleConfirmDeleteUser}
        onCancel={() => setConfirmDeleteUser(false)}
      />

      {/* 发放 / 续期套餐弹窗 */}
      <PrismModal
        open={grantModalOpen}
        title={t("Grant / Renew Subscription Plan", "发放 / 续期订阅套餐")}
        subtitle={`${user.name} · ${user.email}`}
        onClose={() => setGrantModalOpen(false)}
      >
        <form onSubmit={handleGrantPlan} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Select Plan", "选择套餐")}
            </label>
            <PrismSelect
              fullWidth
              value={grantPlanId}
              onChange={setGrantPlanId}
              options={plans.map((p) => ({
                value: p.id,
                label: p.listed ? p.name : `${p.name} (${t("Unlisted", "未上架")})`,
                meta: `${p.cycleDays}d`,
                dotColor: p.listed ? VTL_PALETTE.emerald : VTL_PALETTE.amber,
              }))}
            />
          </div>
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Cycles", "周期数量")}
            </label>
            <div className="grid grid-cols-5 gap-1.5">
              {[1, 2, 3, 6, 12].map((n) => (
                <button
                  key={n}
                  type="button"
                  onClick={() => setGrantCycles(n)}
                  className={`h-9 rounded-[10px] font-mono text-[12.5px] font-semibold transition ${
                    grantCycles === n
                      ? "bg-[#141416] text-white"
                      : "border border-black/[0.08] bg-[#fafafa] text-[#52525b] hover:text-[#141416]"
                  }`}
                >
                  {n}
                </button>
              ))}
            </div>
          </div>
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Audit Note (optional)", "审计备注（可选）")}
            </label>
            <input
              type="text"
              value={grantNote}
              onChange={(e) => setGrantNote(e.target.value)}
              placeholder={t("e.g. Internal beta grant", "例如：核心内测续期")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setGrantModalOpen(false)}
              className="h-9 rounded-full border border-black/[0.08] px-4 text-[12.5px] font-semibold text-[#52525b]"
            >
              {t("Cancel", "取消")}
            </button>
            <button
              type="submit"
              disabled={busyAction === "grant-plan"}
              className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white hover:bg-[#27272a] disabled:opacity-45"
            >
              {busyAction === "grant-plan" ? "..." : t("Confirm Grant", "确认发放")}
            </button>
          </div>
        </form>
      </PrismModal>

      {/* 余额加款 / 扣款弹窗 */}
      <PrismModal
        open={balanceModalDir !== null}
        title={balanceModalDir === 1 ? t("Credit User Balance", "账户余额加款") : t("Debit User Balance", "账户余额扣款")}
        subtitle={`${user.name} · ${t("Current", "当前余额")} ${microToUsd(billing?.balanceMicro ?? 0)}`}
        onClose={() => setBalanceModalDir(null)}
      >
        <form onSubmit={handleBalanceSubmit} className="space-y-4">
          <div className="flex flex-wrap gap-1.5">
            {[5, 10, 20, 50, 100].map((v) => (
              <button
                key={v}
                type="button"
                onClick={() => setBalAmount(String(v))}
                className={`rounded-full px-3 py-1 font-mono text-[12px] font-semibold transition ${
                  balAmount === String(v)
                    ? "bg-[#141416] text-white"
                    : "border border-black/[0.08] bg-[#fafafa] text-[#141416] hover:border-black/25"
                }`}
              >
                {balanceModalDir === 1 ? `+$${v}` : `-$${v}`}
              </button>
            ))}
          </div>
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Amount (USD)", "金额（美元）")}
            </label>
            <input
              type="number"
              step="0.01"
              min="0.01"
              required
              autoFocus
              value={balAmount}
              onChange={(e) => setBalAmount(e.target.value)}
              placeholder="10.00"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Audit Reason (required)", "调账原因（必填，写入计费审计）")}
            </label>
            <input
              type="text"
              required
              value={balNote}
              onChange={(e) => setBalNote(e.target.value)}
              placeholder={t("e.g. Refund for upstream outage", "例如：故障补偿 / 线下转账入账")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setBalanceModalDir(null)}
              className="h-9 rounded-full border border-black/[0.08] px-4 text-[12.5px] font-semibold text-[#52525b]"
            >
              {t("Cancel", "取消")}
            </button>
            <button
              type="submit"
              disabled={busyAction === "balance"}
              className={`h-9 rounded-full px-5 text-[12.5px] font-semibold text-white disabled:opacity-45 ${
                balanceModalDir === 1 ? "bg-[#1f7a4c]" : "bg-[#141416]"
              }`}
            >
              {busyAction === "balance"
                ? "..."
                : balanceModalDir === 1
                  ? t("Confirm Credit", "确认加款")
                  : t("Confirm Debit", "确认扣款")}
            </button>
          </div>
        </form>
      </PrismModal>

      {/* 云空间并发与到期设置弹窗 */}
      <PrismModal
        open={cloudModalOpen}
        title={t("Cloud Space Limits & Expiry", "修改云空间并发与到期时间")}
        subtitle={`${user.name} · ${user.email}`}
        onClose={() => setCloudModalOpen(false)}
      >
        <form onSubmit={handleSaveCloudLimits} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Max Concurrent Sessions", "最大并发会话数")}
            </label>
            <input
              type="number"
              min={1}
              max={20}
              required
              value={csMaxSessions}
              onChange={(e) => setCsMaxSessions(e.target.value)}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Expiry Date (blank = permanent)", "到期日期（留空为长期有效）")}
            </label>
            <input
              type="date"
              value={csExpiresAt}
              onChange={(e) => setCsExpiresAt(e.target.value)}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setCloudModalOpen(false)}
              className="h-9 rounded-full border border-black/[0.08] px-4 text-[12.5px] font-semibold text-[#52525b]"
            >
              {t("Cancel", "取消")}
            </button>
            <button
              type="submit"
              disabled={busyAction === "cloud-save"}
              className="h-9 rounded-full bg-[#1c57e8] px-5 text-[12.5px] font-semibold text-white hover:brightness-95 disabled:opacity-45"
            >
              {busyAction === "cloud-save" ? "..." : t("Save Limits", "保存设置")}
            </button>
          </div>
        </form>
      </PrismModal>

      {/* 强制重置密码弹窗 */}
      <PrismModal
        open={pwModalOpen}
        title={t("Force Reset User Password", "强制重置用户登录密码")}
        subtitle={`${user.name} · ${user.email}`}
        onClose={() => setPwModalOpen(false)}
      >
        <form onSubmit={handleResetPassword} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("New Password (min 8 chars)", "新密码（至少 8 位字符）")}
            </label>
            <input
              type="password"
              minLength={8}
              required
              autoFocus
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              placeholder={t("Enter new password...", "输入新密码...")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setPwModalOpen(false)}
              className="h-9 rounded-full border border-black/[0.08] px-4 text-[12.5px] font-semibold text-[#52525b]"
            >
              {t("Cancel", "取消")}
            </button>
            <button
              type="submit"
              disabled={busyAction === "pw" || newPassword.length < 8}
              className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white hover:bg-[#27272a] disabled:opacity-40"
            >
              {busyAction === "pw" ? "..." : t("Confirm Reset", "确认重置")}
            </button>
          </div>
        </form>
      </PrismModal>
    </div>
  )
}
