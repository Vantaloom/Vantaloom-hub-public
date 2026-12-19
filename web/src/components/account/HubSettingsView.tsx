import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ArrowRight,
  ChevronRight,
  Globe,
  Lock,
  LogOut,
  Network,
  User as UserIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale } from "../../i18n/LocaleContext"
import {
  changePassword,
  formatSafeDate,
  type TwoFactorStatus,
  type User,
} from "../../lib/hubApi"
import { HubTwoFactorSection } from "./HubTwoFactorSection"

export function HubSettingsView({
  user,
  twoFactor,
  onOpenTopology,
  onRefreshTwoFactor,
  onSignOut,
}: {
  user: User
  twoFactor: TwoFactorStatus
  onOpenTopology: () => void
  onRefreshTwoFactor: () => Promise<void>
  onSignOut: () => void
}) {
  const { locale, toggleLocale, t } = useLocale()
  const [expandedPanel, setExpandedPanel] = useState<"password" | "2fa" | null>(null)
  const [curPw, setCurPw] = useState("")
  const [newPw, setNewPw] = useState("")
  const [confirmPw, setConfirmPw] = useState("")
  const [pwBusy, setPwBusy] = useState(false)
  const [pwMsg, setPwMsg] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  const handlePasswordSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setPwMsg(null)
    if (newPw.length < 8) {
      setPwMsg({ tone: "err", text: t("New password must be at least 8 characters.", "新密码至少 8 位。") })
      return
    }
    if (newPw !== confirmPw) {
      setPwMsg({ tone: "err", text: t("Passwords do not match.", "两次输入的新密码不一致。") })
      return
    }
    setPwBusy(true)
    try {
      await changePassword(curPw, newPw)
      setCurPw("")
      setNewPw("")
      setConfirmPw("")
      setPwMsg({ tone: "ok", text: t("Password updated successfully.", "登录密码已更新。") })
    } catch (err) {
      setPwMsg({ tone: "err", text: err instanceof Error ? err.message : t("Failed to update password", "修改失败") })
    } finally {
      setPwBusy(false)
    }
  }

  return (
    <div className="space-y-6">
      <section>
        <h3 className="mb-2.5 px-1 text-[12px] font-semibold tracking-[0.04em] text-[#71717a]">
          {t("Account", "账号信息")}
        </h3>
        <div className="divide-y divide-black/[0.05] overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
            <div className="flex items-center gap-3">
              <span className="flex h-9 w-9 items-center justify-center rounded-full bg-[#141416] text-[13px] font-semibold text-white">
                {user.name.slice(0, 1).toUpperCase()}
              </span>
              <div>
                <p className="text-[14px] font-semibold text-[#141416]">{user.name}</p>
                <p className="text-[12px] text-[#71717a]">{user.email}</p>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <span className="rounded-full bg-[#f4f4f5] px-2.5 py-0.5 text-[11px] font-medium text-[#52525b]">
                {user.isAdmin ? t("Administrator", "管理员") : t("Standard Member", "普通用户")}
              </span>
              <span className="font-mono text-[11px] text-[#8e8e94]">
                {t("Joined", "注册于")} {formatSafeDate(user.createdAt, locale)}
              </span>
            </div>
          </div>

          <div className="flex items-center justify-between gap-4 px-5 py-3.5">
            <div className="flex items-center gap-3">
              <Network className="h-4 w-4 text-[#1f7a4c]" />
              <div>
                <p className="text-[13.5px] font-medium text-[#141416]">
                  {t("Directional Mesh Topology", "多设备单向访问与跳板组网")}
                </p>
                <p className="text-[12px] text-[#8e8e94]">
                  {t(
                    "Manage unidirectional access edges and jump-host routing in the Topology view",
                    "默认每台设备独立隔离，可在设备拓扑页拖拽建立或撤销单向访问关系",
                  )}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={onOpenTopology}
              className="inline-flex items-center gap-1.5 rounded-full border border-black/[0.1] bg-[#fafafa] px-3.5 py-1.5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 hover:bg-white"
            >
              <span>{t("Open Topology", "打开设备拓扑")}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>

          <div className="flex items-center justify-between gap-4 px-5 py-3.5">
            <div className="flex items-center gap-3">
              <Globe className="h-4 w-4 text-[#71717a]" />
              <div>
                <p className="text-[13.5px] font-medium text-[#141416]">{t("Interface Language", "界面语言")}</p>
                <p className="text-[12px] text-[#8e8e94]">
                  {t("Switch Hub & docs display language", "实时切换 Hub 与文档中英文显示")}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={toggleLocale}
              className="inline-flex items-center gap-1.5 rounded-full border border-black/[0.1] bg-[#fafafa] px-3.5 py-1.5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 hover:bg-white"
            >
              <span>{locale === "zh" ? "简体中文" : "English"}</span>
              <ArrowRight className="h-3 w-3 text-[#71717a]" />
              <span>{locale === "zh" ? "English" : "简体中文"}</span>
            </button>
          </div>
        </div>
      </section>

      <section>
        <h3 className="mb-2.5 px-1 text-[12px] font-semibold tracking-[0.04em] text-[#71717a]">
          {t("Security", "账号安全")}
        </h3>

        <div className="divide-y divide-black/[0.05] overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <div>
            <button
              type="button"
              onClick={() => setExpandedPanel((cur) => (cur === "password" ? null : "password"))}
              className="flex w-full items-center justify-between gap-3 px-5 py-3.5 text-left transition hover:bg-[#fafafa]"
            >
              <div className="flex items-center gap-3">
                <Lock className="h-4 w-4 text-[#52525b]" />
                <div>
                  <p className="text-[13.5px] font-medium text-[#141416]">{t("Change Password", "修改登录密码")}</p>
                  <p className="text-[12px] text-[#8e8e94]">
                    {t("Minimum 8 characters, encrypted before storage", "最少 8 位字符，修改后即刻生效")}
                  </p>
                </div>
              </div>
              <motion.span animate={{ rotate: expandedPanel === "password" ? 90 : 0 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
                <ChevronRight className="h-4 w-4 text-[#8e8e94]" />
              </motion.span>
            </button>

            <AnimatePresence initial={false}>
              {expandedPanel === "password" && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  transition={{ duration: 0.24, ease: EASE_GALLERY }}
                  className="overflow-hidden border-t border-black/[0.05] bg-[#fafafa]"
                >
                  <form onSubmit={handlePasswordSubmit} className="space-y-3 px-5 py-4">
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                      <input
                        type="password"
                        required
                        value={curPw}
                        onChange={(e) => setCurPw(e.target.value)}
                        placeholder={t("Current password", "当前密码")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                      <input
                        type="password"
                        required
                        minLength={8}
                        value={newPw}
                        onChange={(e) => setNewPw(e.target.value)}
                        placeholder={t("New password (>= 8 chars)", "新密码（至少 8 位）")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                      <input
                        type="password"
                        required
                        minLength={8}
                        value={confirmPw}
                        onChange={(e) => setConfirmPw(e.target.value)}
                        placeholder={t("Confirm new password", "再次输入新密码")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      {pwMsg ? (
                        <span className={`text-[12px] font-medium ${pwMsg.tone === "ok" ? "text-emerald-700" : "text-red-600"}`}>
                          {pwMsg.text}
                        </span>
                      ) : (
                        <span />
                      )}
                      <button
                        type="submit"
                        disabled={pwBusy}
                        className="inline-flex h-9 items-center rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                      >
                        {pwBusy ? t("Updating...", "正在更新...") : t("Save Password", "保存新密码")}
                      </button>
                    </div>
                  </form>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          <HubTwoFactorSection
            twoFactor={twoFactor}
            expanded={expandedPanel === "2fa"}
            onToggle={() => setExpandedPanel((cur) => (cur === "2fa" ? null : "2fa"))}
            onRefreshTwoFactor={onRefreshTwoFactor}
          />
        </div>
      </section>

      <section>
        <div className="overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <button
            type="button"
            onClick={onSignOut}
            className="flex w-full items-center justify-between px-5 py-3.5 text-left text-[13.5px] font-semibold text-red-600 transition hover:bg-red-50/50"
          >
            <span className="inline-flex items-center gap-2.5">
              <LogOut className="h-4 w-4" />
              <span>{t("Sign Out of Hub", "退出当前 Hub 会话")}</span>
            </span>
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-normal text-[#8e8e94]">
              <UserIcon className="h-3.5 w-3.5" />
              <span>{user.email}</span>
            </span>
          </button>
        </div>
      </section>
    </div>
  )
}
