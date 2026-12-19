import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ChevronDown,
  KeyRound,
  LogOut,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldOff,
  Trash2,
  UserCheck,
  UserX,
} from "lucide-react"

import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismConfirmDialog,
  PrismModal,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import {
  fetchOpsOverview,
  fetchOpsUsers,
  opsDeleteUser,
  opsResetUser2FA,
  opsResetUserPassword,
  opsRevokeUserSessions,
  opsSetUserAdmin,
  opsSetUserDisabled,
  type OpsOverview,
  type OpsUserItem,
} from "../../lib/opsApi"
import type { OpsToastFn } from "./opsFormatters"

interface Props {
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

export function OpsRescueTab({ onOverviewUpdated, showToast }: Props) {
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

  const reloadUsersAndOverview = useCallback(async () => {
    try {
      const [usr, ov] = await Promise.all([fetchOpsUsers(), fetchOpsOverview()])
      setUsers(usr)
      onOverviewUpdated(ov)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "读取账号列表失败")
    }
  }, [onOverviewUpdated, showToast])

  useEffect(() => {
    void reloadUsersAndOverview()
  }, [reloadUsersAndOverview])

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

  const handleToggleUserDisabled = async (u: OpsUserItem) => {
    setUserActionBusy(`dis-${u.id}`)
    try {
      await opsSetUserDisabled(u.id, !u.disabled)
      await reloadUsersAndOverview()
      showToast("ok", u.disabled ? `已解禁账号 ${u.email}` : `已禁用并踢出 ${u.email}`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "变更封禁状态失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmAdminRole = async () => {
    if (!confirmAdminToggle) return
    setUserActionBusy(`adm-${confirmAdminToggle.user.id}`)
    try {
      await opsSetUserAdmin(confirmAdminToggle.user.id, confirmAdminToggle.nextAdmin)
      setConfirmAdminToggle(null)
      await reloadUsersAndOverview()
      showToast("ok", "管理员权限已变更")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "变更管理员权限失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmPasswordReset = async (e: FormEvent) => {
    e.preventDefault()
    if (!pwTargetUser) return
    setUserActionBusy(`pw-${pwTargetUser.id}`)
    try {
      await opsResetUserPassword(pwTargetUser.id, newPasswordInput)
      setPwTargetUser(null)
      setNewPasswordInput("")
      await reloadUsersAndOverview()
      showToast("ok", `已强制重置 ${pwTargetUser.email} 的密码并作废旧会话`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "重置密码失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmReset2FA = async () => {
    if (!confirmReset2FATarget) return
    setUserActionBusy(`2fa-${confirmReset2FATarget.id}`)
    try {
      await opsResetUser2FA(confirmReset2FATarget.id)
      setConfirmReset2FATarget(null)
      await reloadUsersAndOverview()
      showToast("ok", "已清除该账号的 2FA 绑定")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "清除 2FA 失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmRevokeUser = async () => {
    if (!confirmRevokeTarget) return
    setUserActionBusy(`rev-${confirmRevokeTarget.id}`)
    try {
      await opsRevokeUserSessions(confirmRevokeTarget.id)
      setConfirmRevokeTarget(null)
      await reloadUsersAndOverview()
      showToast("ok", "已踢出该账号全部活跃会话")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "踢出会话失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  const handleConfirmDeleteUser = async () => {
    if (!confirmDeleteTarget) return
    setUserActionBusy(`del-${confirmDeleteTarget.id}`)
    try {
      await opsDeleteUser(confirmDeleteTarget.id)
      setConfirmDeleteTarget(null)
      await reloadUsersAndOverview()
      showToast("ok", "账号已永久删除")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "删除账号失败")
    } finally {
      setUserActionBusy(null)
    }
  }

  return (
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
                          u.disabled ? "bg-rose-500" : u.isAdmin ? "bg-[#e85d2a]" : "bg-[#141416]"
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
                            onClick={() => setConfirmAdminToggle({ user: u, nextAdmin: !u.isAdmin })}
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
            : "撤销后该账号立即降为普通用户，且其当前持有的所有令牌与活跃连接将同步作废。"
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
        description="清除后该账号恢复仅密码登录，并立即作废其现有登录态。"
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
