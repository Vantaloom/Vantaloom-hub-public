import type { FormEvent } from "react"
import {
  PrismConfirmDialog,
  PrismModal,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { microToUsd, type User } from "../../lib/hubApi"
import type { AdminBillingUserSummary, AdminMachine, AdminPlan } from "../../lib/adminApi"

export function AdminUserModals({
  user,
  billing,
  plans,
  machinesCount,
  busyAction,
  confirmUnbindMachine,
  onCloseUnbindMachine,
  onConfirmUnbindMachine,
  confirmDisable2FA,
  onCloseDisable2FA,
  onConfirmDisable2FA,
  confirmRevokeSessions,
  onCloseRevokeSessions,
  onConfirmRevokeSessions,
  confirmDeleteUser,
  onCloseDeleteUser,
  onConfirmDeleteUser,
  grantModalOpen,
  onCloseGrantModal,
  grantPlanId,
  onChangeGrantPlanId,
  grantCycles,
  onChangeGrantCycles,
  grantNote,
  onChangeGrantNote,
  onSubmitGrantPlan,
  balanceModalDir,
  onCloseBalanceModal,
  balAmount,
  onChangeBalAmount,
  balNote,
  onChangeBalNote,
  onSubmitBalance,
  pwModalOpen,
  onClosePwModal,
  newPassword,
  onChangeNewPassword,
  onSubmitResetPassword,
}: {
  user: User
  billing: AdminBillingUserSummary | undefined
  plans: AdminPlan[]
  machinesCount: number
  busyAction: string | null
  confirmUnbindMachine: AdminMachine | null
  onCloseUnbindMachine: () => void
  onConfirmUnbindMachine: () => Promise<void>
  confirmDisable2FA: boolean
  onCloseDisable2FA: () => void
  onConfirmDisable2FA: () => Promise<void>
  confirmRevokeSessions: boolean
  onCloseRevokeSessions: () => void
  onConfirmRevokeSessions: () => Promise<void>
  confirmDeleteUser: boolean
  onCloseDeleteUser: () => void
  onConfirmDeleteUser: () => Promise<void>
  grantModalOpen: boolean
  onCloseGrantModal: () => void
  grantPlanId: string
  onChangeGrantPlanId: (v: string) => void
  grantCycles: number
  onChangeGrantCycles: (v: number) => void
  grantNote: string
  onChangeGrantNote: (v: string) => void
  onSubmitGrantPlan: (e: FormEvent) => Promise<void>
  balanceModalDir: null | 1 | -1
  onCloseBalanceModal: () => void
  balAmount: string
  onChangeBalAmount: (v: string) => void
  balNote: string
  onChangeBalNote: (v: string) => void
  onSubmitBalance: (e: FormEvent) => Promise<void>
  pwModalOpen: boolean
  onClosePwModal: () => void
  newPassword: string
  onChangeNewPassword: (v: string) => void
  onSubmitResetPassword: (e: FormEvent) => Promise<void>
}) {
  const { t } = useLocale()

  return (
    <>
      <PrismConfirmDialog
        open={Boolean(confirmUnbindMachine)}
        title={t("Force Disconnect & Unbind Machine", "强制下线并解绑机器")}
        description={
          confirmUnbindMachine
            ? t(
                `Disconnect "${confirmUnbindMachine.name}" (${confirmUnbindMachine.localIp}) immediately? Signaling WebSocket will close, topology edges will be removed, and hardware ID lock will be released.`,
                `确定强制下线并解绑「${confirmUnbindMachine.name}」（${confirmUnbindMachine.localIp}）？信令连接与组网连线将立即清除，设备硬件锁也会被释放。`,
              )
            : ""
        }
        confirmLabel={t("Confirm Unbind", "确认强制解绑")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
        busy={busyAction === "unbind-m"}
        onConfirm={onConfirmUnbindMachine}
        onCancel={onCloseUnbindMachine}
      />

      <PrismConfirmDialog
        open={confirmDisable2FA}
        title={t("Force Disable 2FA", "确认强制解除 2FA")}
        description={t(
          `Clear TOTP secret and all recovery codes for "${user.name}" (${user.email})?`,
          `确定清空「${user.name}」（${user.email}）的双因素认证密钥与恢复码？解除后该账号仅需密码即可登录。`,
        )}
        confirmLabel={t("Disable 2FA", "确认解除")}
        cancelLabel={t("Cancel", "取消")}
        tone="warning"
        busy={busyAction === "2fa"}
        onConfirm={onConfirmDisable2FA}
        onCancel={onCloseDisable2FA}
      />

      <PrismConfirmDialog
        open={confirmRevokeSessions}
        title={t("Revoke Active Sessions", "确认吊销全部活跃会话")}
        description={t(
          `Invalidate all JWT tokens, official gateway tickets, and live signaling connections for "${user.name}" (${user.email}) immediately?`,
          `确定立即吊销「${user.name}」（${user.email}）所有已签发的登录令牌，并强制断开其全部在线设备连接？`,
        )}
        confirmLabel={t("Confirm Revoke", "确认吊销")}
        cancelLabel={t("Cancel", "取消")}
        tone="warning"
        busy={busyAction === "revoke-sess"}
        onConfirm={onConfirmRevokeSessions}
        onCancel={onCloseRevokeSessions}
      />

      <PrismConfirmDialog
        open={confirmDeleteUser}
        title={t("Permanently Delete User", "确认永久删除用户")}
        description={t(
          `Permanently delete "${user.name}" (${user.email})? This removes their account, API keys, ${machinesCount} bound machine(s), and topology edges.`,
          `确定永久删除用户「${user.name}」（${user.email}）？将同时删除其账号、API 密钥、名下 ${machinesCount} 台设备与拓扑组网记录，且不可撤销。`,
        )}
        confirmLabel={t("Delete Permanently", "确认永久删除")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
        busy={busyAction === "del-user"}
        onConfirm={onConfirmDeleteUser}
        onCancel={onCloseDeleteUser}
      />

      <PrismModal
        open={grantModalOpen}
        title={t("Grant / Renew Subscription Plan", "发放 / 续期订阅套餐")}
        subtitle={`${user.name} · ${user.email}`}
        onClose={onCloseGrantModal}
      >
        <form onSubmit={onSubmitGrantPlan} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              {t("Select Plan", "选择套餐")}
            </label>
            <PrismSelect
              fullWidth
              value={grantPlanId}
              onChange={onChangeGrantPlanId}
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
                  onClick={() => onChangeGrantCycles(n)}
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
              onChange={(e) => onChangeGrantNote(e.target.value)}
              placeholder={t("e.g. Internal beta grant", "例如：核心内测续期")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onCloseGrantModal}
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

      <PrismModal
        open={balanceModalDir !== null}
        title={balanceModalDir === 1 ? t("Credit User Balance", "账户余额加款") : t("Debit User Balance", "账户余额扣款")}
        subtitle={`${user.name} · ${t("Current", "当前余额")} ${microToUsd(billing?.balanceMicro ?? 0)}`}
        onClose={onCloseBalanceModal}
      >
        <form onSubmit={onSubmitBalance} className="space-y-4">
          <div className="flex flex-wrap gap-1.5">
            {[5, 10, 20, 50, 100].map((v) => (
              <button
                key={v}
                type="button"
                onClick={() => onChangeBalAmount(String(v))}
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
              onChange={(e) => onChangeBalAmount(e.target.value)}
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
              onChange={(e) => onChangeBalNote(e.target.value)}
              placeholder={t("e.g. Refund for upstream outage", "例如：故障补偿 / 线下转账入账")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onCloseBalanceModal}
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

      <PrismModal
        open={pwModalOpen}
        title={t("Force Reset User Password", "强制重置用户登录密码")}
        subtitle={`${user.name} · ${user.email}`}
        onClose={onClosePwModal}
      >
        <form onSubmit={onSubmitResetPassword} className="space-y-4">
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
              onChange={(e) => onChangeNewPassword(e.target.value)}
              placeholder={t("Enter new password...", "输入新密码...")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onClosePwModal}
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
    </>
  )
}
