import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import { Check, ChevronRight, Copy, KeyRound, RefreshCw, ShieldCheck } from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale } from "../../i18n/LocaleContext"
import {
  disableTwoFactor,
  enableTwoFactor,
  regenerateRecoveryCodes,
  setupTwoFactor,
  type TwoFactorSetupResponse,
  type TwoFactorStatus,
} from "../../lib/hubApi"

export function HubTwoFactorSection({
  twoFactor,
  expanded,
  onToggle,
  onRefreshTwoFactor,
}: {
  twoFactor: TwoFactorStatus
  expanded: boolean
  onToggle: () => void
  onRefreshTwoFactor: () => Promise<void>
}) {
  const { t } = useLocale()
  const [tfPassword, setTfPassword] = useState("")
  const [tfSetup, setTfSetup] = useState<TwoFactorSetupResponse | null>(null)
  const [tfCode, setTfCode] = useState("")
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)
  const [tfBusy, setTfBusy] = useState(false)
  const [tfMsg, setTfMsg] = useState<{ tone: "ok" | "err"; text: string } | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore
    }
    setCopiedId(id)
    window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1600)
  }

  const handleStart2FASetup = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      const setup = await setupTwoFactor(tfPassword)
      setTfSetup(setup)
      setTfPassword("")
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Failed to start setup", "发起绑定失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleEnable2FA = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      const res = await enableTwoFactor(tfCode)
      setRecoveryCodes(res.recoveryCodes)
      setTfSetup(null)
      setTfCode("")
      await onRefreshTwoFactor()
      setTfMsg({
        tone: "ok",
        text: t("Two-factor authentication enabled. Save your 8 recovery codes below.", "双因素认证已开启，请妥善保存下方 8 个一次性恢复码。"),
      })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Verification failed", "验证码校验失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleDisable2FA = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      await disableTwoFactor(tfPassword, tfCode)
      setTfPassword("")
      setTfCode("")
      setRecoveryCodes(null)
      await onRefreshTwoFactor()
      setTfMsg({ tone: "ok", text: t("Two-factor authentication disabled.", "已关闭双因素认证。") })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Disable failed", "关闭失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleRegenRecovery = async () => {
    setTfMsg(null)
    setTfBusy(true)
    try {
      const codes = await regenerateRecoveryCodes(tfCode)
      setRecoveryCodes(codes)
      setTfCode("")
      await onRefreshTwoFactor()
      setTfMsg({ tone: "ok", text: t("Generated 8 fresh recovery codes (previous codes invalidated).", "已重新生成 8 个恢复码，旧恢复码已失效。") })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Regeneration failed", "重新生成失败") })
    } finally {
      setTfBusy(false)
    }
  }

  return (
    <div>
      <button
        type="button"
        onClick={onToggle}
        className="flex w-full items-center justify-between gap-3 px-5 py-3.5 text-left transition hover:bg-[#fafafa]"
      >
        <div className="flex items-center gap-3">
          <ShieldCheck className={`h-4 w-4 ${twoFactor.enabled ? "text-emerald-600" : "text-[#52525b]"}`} />
          <div>
            <p className="flex items-center gap-2 text-[13.5px] font-medium text-[#141416]">
              <span>{t("Two-Factor Authentication (TOTP)", "双因素认证（验证器 2FA）")}</span>
              <span
                className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  twoFactor.enabled ? "bg-emerald-50 text-emerald-700" : "bg-[#f4f4f5] text-[#71717a]"
                }`}
              >
                {twoFactor.enabled ? t("Enabled", "已开启") : t("Off", "未开启")}
              </span>
            </p>
            <p className="text-[12px] text-[#8e8e94]">
              {twoFactor.enabled
                ? t(`${twoFactor.recoveryRemaining} recovery codes remaining`, `剩余 ${twoFactor.recoveryRemaining} 个恢复码`)
                : t("Protect Hub login with 6-digit TOTP + 8 recovery codes.", "使用验证器 6 位动态码与 8 个恢复码保护登录。")}
            </p>
          </div>
        </div>
        <motion.span animate={{ rotate: expanded ? 90 : 0 }} transition={{ duration: 0.2, ease: EASE_GALLERY }}>
          <ChevronRight className="h-4 w-4 text-[#8e8e94]" />
        </motion.span>
      </button>

      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.24, ease: EASE_GALLERY }}
            className="overflow-hidden border-t border-black/[0.05] bg-[#fafafa]"
          >
            <div className="space-y-4 px-5 py-4">
              {tfMsg && (
                <div
                  className={`rounded-[11px] border px-3.5 py-2.5 text-[12px] ${
                    tfMsg.tone === "ok"
                      ? "border-emerald-200 bg-emerald-50 text-emerald-900"
                      : "border-red-200 bg-red-50 text-red-800"
                  }`}
                >
                  {tfMsg.text}
                </div>
              )}

              {recoveryCodes && (
                <div className="rounded-[14px] border border-amber-200 bg-white p-4">
                  <div className="mb-2.5 flex items-center justify-between gap-2">
                    <span className="text-[12.5px] font-semibold text-[#141416]">
                      {t("One-Time Recovery Codes (shown once)", "一次性恢复码（仅展示这一次）")}
                    </span>
                    <button
                      type="button"
                      onClick={() => void copyText("recovery", recoveryCodes.join("\n"))}
                      className="inline-flex items-center gap-1 rounded-full border border-black/[0.1] bg-[#fafafa] px-2.5 py-1 text-[11px] font-medium text-[#141416] hover:border-black/25"
                    >
                      {copiedId === "recovery" ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                      <span>{copiedId === "recovery" ? t("Copied", "已复制") : t("Copy all", "全部复制")}</span>
                    </button>
                  </div>
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                    {recoveryCodes.map((c) => (
                      <code
                        key={c}
                        className="rounded-[8px] border border-black/[0.06] bg-[#fafafa] px-2.5 py-1.5 text-center font-mono text-[12px] font-semibold text-[#141416]"
                      >
                        {c}
                      </code>
                    ))}
                  </div>
                </div>
              )}

              {!twoFactor.enabled ? (
                !tfSetup ? (
                  <form onSubmit={handleStart2FASetup} className="flex flex-wrap items-center gap-2.5">
                    <input
                      type="password"
                      required
                      value={tfPassword}
                      onChange={(e) => setTfPassword(e.target.value)}
                      placeholder={t("Confirm current password to begin setup", "输入当前密码以开始绑定")}
                      className="h-10 min-w-[240px] flex-1 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                    />
                    <button
                      type="submit"
                      disabled={tfBusy}
                      className="inline-flex h-10 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                    >
                      <KeyRound className="h-3.5 w-3.5" />
                      <span>{t("Start 2FA Setup", "生成验证器密钥")}</span>
                    </button>
                  </form>
                ) : (
                  <div className="flex flex-col gap-4 rounded-[14px] border border-black/[0.07] bg-white p-4 sm:flex-row sm:items-start">
                    {tfSetup.qrPng && (
                      <img
                        src={tfSetup.qrPng}
                        alt="TOTP QR Code"
                        className="h-36 w-36 shrink-0 self-center rounded-[14px] border border-black/[0.08] bg-white p-2 sm:self-start"
                      />
                    )}
                    <div className="min-w-0 flex-1 space-y-3">
                      <div className="flex items-center justify-between gap-2 rounded-[10px] border border-black/[0.08] bg-[#fafafa] px-3 py-2 font-mono text-[12px] text-[#141416]">
                        <span className="truncate">{tfSetup.secret}</span>
                        <button
                          type="button"
                          onClick={() => void copyText("totp-secret", tfSetup.secret)}
                          className="inline-flex shrink-0 items-center gap-1 rounded-md bg-white px-2 py-1 text-[11px] font-medium shadow-xs"
                        >
                          {copiedId === "totp-secret" ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                          <span>{copiedId === "totp-secret" ? t("Copied", "已复制") : t("Copy Key", "复制密钥")}</span>
                        </button>
                      </div>
                      <form onSubmit={handleEnable2FA} className="flex flex-wrap items-center gap-2.5">
                        <input
                          type="text"
                          inputMode="numeric"
                          maxLength={6}
                          required
                          value={tfCode}
                          onChange={(e) => setTfCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                          placeholder={t("6-digit authenticator code", "输入 6 位动态验证码")}
                          className="h-10 w-[196px] rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 font-mono text-[13.5px] tracking-[0.14em] outline-none focus:border-[#141416] focus:bg-white"
                        />
                        <button
                          type="submit"
                          disabled={tfBusy}
                          className="inline-flex h-10 items-center rounded-full bg-emerald-600 px-4 text-[12.5px] font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-50"
                        >
                          {t("Verify & Enable 2FA", "验证并开启 2FA")}
                        </button>
                      </form>
                    </div>
                  </div>
                )
              ) : (
                <form onSubmit={handleDisable2FA} className="space-y-3 rounded-[14px] border border-black/[0.07] bg-white p-4">
                  <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                    <input
                      type="password"
                      value={tfPassword}
                      onChange={(e) => setTfPassword(e.target.value)}
                      placeholder={t("Current password (for disabling)", "当前密码（关闭 2FA 时必填）")}
                      className="h-10 rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                    />
                    <input
                      type="text"
                      value={tfCode}
                      onChange={(e) => setTfCode(e.target.value)}
                      placeholder={t("6-digit TOTP code (or recovery code)", "6 位动态码（关闭时可填恢复码）")}
                      className="h-10 rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                    />
                  </div>
                  <div className="flex flex-wrap items-center gap-2.5">
                    <button
                      type="button"
                      disabled={tfBusy}
                      onClick={() => void handleRegenRecovery()}
                      className="inline-flex h-9 items-center gap-1.5 rounded-full border border-black/[0.12] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 disabled:opacity-50"
                    >
                      <RefreshCw className="h-3.5 w-3.5" />
                      <span>{t("Regenerate Recovery Codes", "重新生成 8 个恢复码")}</span>
                    </button>
                    <button
                      type="submit"
                      disabled={tfBusy}
                      className="inline-flex h-9 items-center rounded-full border border-red-200 bg-red-50 px-3.5 text-[12px] font-semibold text-red-700 transition hover:bg-red-100 disabled:opacity-50"
                    >
                      {t("Disable 2FA", "关闭 2FA")}
                    </button>
                  </div>
                </form>
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
