import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertTriangle,
  Check,
  CreditCard,
  Monitor,
  Network,
  Shield,
  X,
  type LucideIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { PRISM_EASE_STANDARD } from "../prism/PrismPrimitives"
import { DirectionalTopologyWorkspace } from "../topology/DirectionalTopologyWorkspace"
import { useLocale } from "../../i18n/LocaleContext"
import { microToUsd, type User } from "../../lib/hubApi"
import {
  adjustAdminUserBalance,
  deleteAdminMachine,
  deleteAdminUser,
  disableAdminUser2FA,
  fetchAdminUserSecurityLogs,
  fetchAdminUserSubscription,
  grantAdminUserSubscription,
  resetAdminUserPassword,
  revokeAdminUserSessions,
  setAdminUserDisabled,
  setAdminUserRole,
  type AdminBillingUserSummary,
  type AdminMachine,
  type AdminPlan,
  type AdminUserSubscriptionDetail,
  type UserSecurityLogs,
} from "../../lib/adminApi"
import { AdminUserMachinesPanel, AdminUserUsagePanel } from "./AdminUserMachinesUsagePanels"
import { AdminUserModals } from "./AdminUserModals"
import { AdminUserSecurityTab } from "./AdminUserSecurityTab"

export type UserDetailTab = "topology" | "machines" | "usage" | "security"

export function AdminUserDetailWorkspace({
  user,
  currentUserId,
  billing,
  plans,
  machines,
  refreshKey,
  onReloadParent,
  onDeletedUser,
}: {
  user: User
  currentUserId: string
  billing: AdminBillingUserSummary | undefined
  plans: AdminPlan[]
  machines: AdminMachine[]
  refreshKey: number
  onReloadParent: () => Promise<void>
  onDeletedUser: () => void
}) {
  const { t } = useLocale()
  const [activeTab, setActiveTab] = useState<UserDetailTab>("topology")
  const [feedback, setFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null)
  const [subDetail, setSubDetail] = useState<AdminUserSubscriptionDetail | null>(null)
  const [secLogs, setSecLogs] = useState<UserSecurityLogs | null>(null)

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

  const [pwModalOpen, setPwModalOpen] = useState(false)
  const [newPassword, setNewPassword] = useState("")
  const [busyAction, setBusyAction] = useState<string | null>(null)

  const loadUserDetails = useCallback(async () => {
    const [subRes, secRes] = await Promise.all([
      fetchAdminUserSubscription(user.id),
      fetchAdminUserSecurityLogs(user.id),
    ])
    setSubDetail(subRes)
    setSecLogs(secRes)
  }, [user.id])

  useEffect(() => {
    void loadUserDetails()
  }, [loadUserDetails, refreshKey])

  useEffect(() => {
    if (!grantPlanId && plans[0]) setGrantPlanId(plans[0].id)
  }, [plans, grantPlanId])

  const onlineMachines = useMemo(() => machines.filter((m) => m.status === "online"), [machines])
  const notify = (tone: "ok" | "err", text: string) => setFeedback({ tone, text })
  const isSelf = user.id === currentUserId
  const sub = subDetail?.subscription
  const plan = sub?.plan ?? null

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
      notify("ok", balanceModalDir > 0 ? t(`Credited $${raw.toFixed(2)}.`, `已加款 $${raw.toFixed(2)}。`) : t(`Debited $${raw.toFixed(2)}.`, `已扣款 $${raw.toFixed(2)}。`))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Adjust failed", "调账失败"))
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
      notify("ok", nextDisabled ? t("Account frozen.", "已冻结该账号并立即踢下线。") : t("Account re-enabled.", "已解除该账号的冻结状态。"))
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
      notify("ok", nextAdmin ? t("Granted admin privileges.", "已授予管理员权限。") : t("Revoked admin privileges.", "已撤销管理员权限。"))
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
      notify("ok", t("All tokens & live sessions revoked.", "已吊销该账号全部登录令牌并断开在线连接。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Revoke failed", "吊销失败"))
    } finally {
      setBusyAction(null)
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="no-scrollbar inline-flex max-w-full overflow-x-auto rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "topology", label: t("Directional Topology", "设备拓扑"), icon: Network, badge: `${onlineMachines.length}/${machines.length}` },
              { id: "machines", label: t("Devices & Unbind", "设备与解绑"), icon: Monitor },
              { id: "usage", label: t("Usage & Plans", "用量与套餐"), icon: CreditCard },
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
                  <span className={`relative z-10 rounded-full px-1.5 font-mono text-[10.5px] ${active ? "bg-white/20 text-white" : "bg-black/[0.06] text-[#71717a]"}`}>
                    {badge}
                  </span>
                )}
              </button>
            )
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2 text-[12px]">
          <span className="rounded-full bg-white px-3 py-1 font-mono font-bold text-[#141416] ring-1 ring-black/[0.06]">
            {microToUsd(billing?.balanceMicro ?? 0)}
          </span>
          <span className={`rounded-full px-3 py-1 font-semibold ${sub?.active ? "bg-violet-50 text-[#7c3aed]" : "bg-black/[0.05] text-[#71717a]"}`}>
            {sub?.active && plan ? plan.name : t("No Plan", "无套餐")}
          </span>
        </div>
      </div>

      {feedback && (
        <div className={`flex items-center justify-between gap-2 rounded-[14px] px-4 py-2.5 text-[12.5px] font-medium ${feedback.tone === "ok" ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-50 text-rose-700"}`}>
          <span className="inline-flex items-center gap-2">
            {feedback.tone === "ok" ? <Check className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
            <span>{feedback.text}</span>
          </span>
          <button type="button" onClick={() => setFeedback(null)} aria-label={t("Dismiss", "关闭")}>
            <X className="h-3.5 w-3.5 opacity-60" />
          </button>
        </div>
      )}

      <AnimatePresence mode="wait">
        {activeTab === "topology" && (
          <motion.div key="u-topology" initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -4 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
            <DirectionalTopologyWorkspace mode="admin" userId={user.id} refreshKey={refreshKey} />
          </motion.div>
        )}

        {activeTab === "machines" && (
          <motion.div key="u-machines" initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -4 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
            <AdminUserMachinesPanel
              machines={machines}
              onRequestUnbind={(m) => setConfirmUnbindMachine(m)}
            />
          </motion.div>
        )}

        {activeTab === "usage" && (
          <motion.div key="u-usage" initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -4 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
            <AdminUserUsagePanel
              userId={user.id}
              billing={billing}
              subDetail={subDetail}
              onOpenGrantModal={() => setGrantModalOpen(true)}
              onOpenBalanceModal={(dir) => {
                setBalAmount("")
                setBalNote("")
                setBalanceModalDir(dir)
              }}
            />
          </motion.div>
        )}

        {activeTab === "security" && (
          <motion.div key="u-security" initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -4 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
            <AdminUserSecurityTab
              user={user}
              isSelf={isSelf}
              machinesCount={machines.length}
              secLogs={secLogs}
              busyAction={busyAction}
              onToggleUserDisabled={(val) => void handleToggleUserDisabled(val)}
              onToggleUserAdmin={(val) => void handleToggleUserAdmin(val)}
              onRequestRevokeSessions={() => setConfirmRevokeSessions(true)}
              onRequestResetPassword={() => {
                setNewPassword("")
                setPwModalOpen(true)
              }}
              onRequestDisable2FA={() => setConfirmDisable2FA(true)}
              onRequestDeleteUser={() => setConfirmDeleteUser(true)}
            />
          </motion.div>
        )}
      </AnimatePresence>

      <AdminUserModals
        user={user}
        billing={billing}
        plans={plans}
        machinesCount={machines.length}
        busyAction={busyAction}
        confirmUnbindMachine={confirmUnbindMachine}
        onCloseUnbindMachine={() => setConfirmUnbindMachine(null)}
        onConfirmUnbindMachine={handleConfirmUnbindMachine}
        confirmDisable2FA={confirmDisable2FA}
        onCloseDisable2FA={() => setConfirmDisable2FA(false)}
        onConfirmDisable2FA={handleConfirmDisable2FA}
        confirmRevokeSessions={confirmRevokeSessions}
        onCloseRevokeSessions={() => setConfirmRevokeSessions(false)}
        onConfirmRevokeSessions={handleConfirmRevokeSessions}
        confirmDeleteUser={confirmDeleteUser}
        onCloseDeleteUser={() => setConfirmDeleteUser(false)}
        onConfirmDeleteUser={handleConfirmDeleteUser}
        grantModalOpen={grantModalOpen}
        onCloseGrantModal={() => setGrantModalOpen(false)}
        grantPlanId={grantPlanId}
        onChangeGrantPlanId={setGrantPlanId}
        grantCycles={grantCycles}
        onChangeGrantCycles={setGrantCycles}
        grantNote={grantNote}
        onChangeGrantNote={setGrantNote}
        onSubmitGrantPlan={handleGrantPlan}
        balanceModalDir={balanceModalDir}
        onCloseBalanceModal={() => setBalanceModalDir(null)}
        balAmount={balAmount}
        onChangeBalAmount={setBalAmount}
        balNote={balNote}
        onChangeBalNote={setBalNote}
        onSubmitBalance={handleBalanceSubmit}
        pwModalOpen={pwModalOpen}
        onClosePwModal={() => setPwModalOpen(false)}
        newPassword={newPassword}
        onChangeNewPassword={setNewPassword}
        onSubmitResetPassword={handleResetPassword}
      />
    </div>
  )
}
