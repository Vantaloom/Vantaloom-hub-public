import { useMemo, useState } from "react"
import {
  Activity,
  AlertCircle,
  Globe,
  KeyRound,
  Shield,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  Trash2,
} from "lucide-react"

import { PrismCard, PrismSwitch } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { formatRelativeTime, formatSafeDate, type User } from "../../lib/hubApi"
import type { UserSecurityLogs } from "../../lib/adminApi"

function fmtShortTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "—"
  const mo = String(d.getMonth() + 1).padStart(2, "0")
  const da = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  return `${mo}-${da} ${hh}:${mi}`
}

export function AdminUserSecurityTab({
  user,
  isSelf,
  machinesCount,
  secLogs,
  busyAction,
  onToggleUserDisabled,
  onToggleUserAdmin,
  onRequestRevokeSessions,
  onRequestResetPassword,
  onRequestDisable2FA,
  onRequestDeleteUser,
}: {
  user: User
  isSelf: boolean
  machinesCount: number
  secLogs: UserSecurityLogs | null
  busyAction: string | null
  onToggleUserDisabled: (next: boolean) => void
  onToggleUserAdmin: (next: boolean) => void
  onRequestRevokeSessions: () => void
  onRequestResetPassword: () => void
  onRequestDisable2FA: () => void
  onRequestDeleteUser: () => void
}) {
  const { locale, t } = useLocale()
  const [secFilter, setSecFilter] = useState<"all" | "failed" | "success">("all")

  const filteredSecEvents = useMemo(() => {
    const evs = secLogs?.events ?? []
    if (secFilter === "failed") return evs.filter((e) => !e.success)
    if (secFilter === "success") return evs.filter((e) => e.success)
    return evs
  }, [secLogs, secFilter])

  return (
    <div className="space-y-4">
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
          <p className={`mt-1.5 text-[18px] font-bold ${user.twoFactorEnabled ? "text-[#1f7a4c]" : "text-amber-600"}`}>
            {user.twoFactorEnabled ? t("Enabled (TOTP)", "已开启 (TOTP)") : t("Not Enabled", "未开启")}
          </p>
          <p className="mt-1 font-mono text-[11.5px] text-[#8e8e94]">
            {t("Joined", "注册于")} {formatSafeDate(user.createdAt, locale)}
          </p>
        </PrismCard>
      </div>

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
                  secFilter === tab.id ? "bg-[#f4f4f5] text-[#141416]" : "text-[#71717a] hover:text-[#141416]"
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
                  <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[#71717a]">{fmtShortTime(ev.at)}</td>
                  <td className="whitespace-nowrap px-4 py-2.5">
                    <span
                      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                        ev.success ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-100 text-rose-700"
                      }`}
                    >
                      <span className={`h-1.5 w-1.5 rounded-full ${ev.success ? "bg-[#1f7a4c]" : "bg-rose-600"}`} />
                      {ev.success ? t("Success", "成功") : t("Failed", "失败")}
                    </span>
                  </td>
                  <td className="whitespace-nowrap px-4 py-2.5">
                    <span className="font-mono font-semibold text-[#141416]">{ev.ip}</span>
                    <span className="ml-2 text-[11.5px] text-[#8e8e94]">{ev.geo}</span>
                  </td>
                  <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11.5px] text-[#52525b]">{ev.method}</td>
                  <td className="whitespace-nowrap px-4 py-2.5 text-[#52525b]">{ev.client}</td>
                  <td className="min-w-[220px] px-4 py-2.5 text-[11.5px] text-rose-700">{ev.failReason || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </PrismCard>

      <PrismCard className="divide-y divide-black/[0.05] overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <div className="flex items-center gap-3">
            <ShieldAlert className="h-4 w-4 text-amber-600" />
            <div>
              <p className="text-[13.5px] font-semibold text-[#141416]">{t("Freeze / Disable Account", "账号冻结状态")}</p>
              <p className="text-[12px] text-[#8e8e94]">
                {t("Immediately block sign-in, official gateway & evict live connections", "开启后立即阻断登录、官方网关调用并断开全部在线连接")}
              </p>
            </div>
          </div>
          <PrismSwitch
            checked={Boolean(user.disabled)}
            disabled={isSelf || busyAction === "disable-user"}
            onChange={onToggleUserDisabled}
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <div className="flex items-center gap-3">
            <Shield className="h-4 w-4 text-[#1c57e8]" />
            <div>
              <p className="text-[13.5px] font-semibold text-[#141416]">{t("Administrator Role", "管理员权限")}</p>
              <p className="text-[12px] text-[#8e8e94]">
                {isSelf
                  ? t("Cannot demote yourself in web console", "网页后台不可撤销自身管理员权限（请在内网本机运维台操作）")
                  : t("Grant or revoke Hub admin console access", "授予或回收该用户的管理后台访问权")}
              </p>
            </div>
          </div>
          <PrismSwitch
            checked={Boolean(user.isAdmin)}
            disabled={isSelf || busyAction === "role-user"}
            onChange={onToggleUserAdmin}
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <div className="flex items-center gap-3">
            <Activity className="h-4 w-4 text-[#52525b]" />
            <div>
              <p className="text-[13.5px] font-semibold text-[#141416]">{t("Revoke Active Sessions", "吊销全部活跃令牌与连接")}</p>
              <p className="text-[12px] text-[#8e8e94]">
                {t("Invalidate issued JWTs, official sessions & kick online machines immediately", "递增该账号令牌版本，令已签发 JWT 失效并踢下线所有设备")}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onRequestRevokeSessions}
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
              <p className="text-[12px] text-[#8e8e94]">{t("Overwrite password hash and revoke old tokens", "覆盖密码哈希并吊销旧会话")}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onRequestResetPassword}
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
              <p className="text-[12px] text-[#8e8e94]">{t("Clear TOTP secret & recovery codes if authenticator is lost", "清空 TOTP 密钥与恢复码")}</p>
            </div>
          </div>
          <button
            type="button"
            disabled={!user.twoFactorEnabled}
            onClick={onRequestDisable2FA}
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
                  : t(`Deletes user, API keys, ${machinesCount} bound devices & topology edges.`, `同步清理用户、密钥、${machinesCount} 台设备绑定与拓扑组网记录。`)}
              </p>
            </div>
          </div>
          {!isSelf && (
            <button
              type="button"
              onClick={onRequestDeleteUser}
              className="inline-flex h-8.5 items-center rounded-full bg-rose-50 px-3.5 text-[12px] font-semibold text-rose-600 hover:bg-rose-100"
            >
              {t("Delete Account", "删除账号")}
            </button>
          )}
        </div>
      </PrismCard>
    </div>
  )
}
