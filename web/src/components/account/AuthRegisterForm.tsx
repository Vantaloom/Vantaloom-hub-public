import { useEffect, useState, type FormEvent } from "react"
import { motion } from "motion/react"
import {
  ArrowRight,
  Check,
  Eye,
  EyeOff,
  KeyRound,
  Lock,
  Mail,
  User as UserIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale } from "../../i18n/LocaleContext"
import {
  HubApiError,
  registerHub,
  sendRegisterCode,
  type User,
} from "../../lib/hubApi"

function evaluatePasswordStrength(pw: string): {
  level: 0 | 1 | 2 | 3 | 4
  labelZh: string
  labelEn: string
  color: string
} {
  if (!pw) return { level: 0, labelZh: "", labelEn: "", color: "bg-black/10" }
  let score = 0
  if (pw.length >= 8) score += 1
  if (pw.length >= 12) score += 1
  if (/[a-z]/.test(pw) && /[A-Z]/.test(pw)) score += 1
  if (/\d/.test(pw) && /[^A-Za-z0-9]/.test(pw)) score += 1
  const clamped = Math.min(4, Math.max(1, score)) as 1 | 2 | 3 | 4
  const meta: Record<1 | 2 | 3 | 4, { labelZh: string; labelEn: string; color: string }> = {
    1: { labelZh: "能用", labelEn: "Fair", color: "bg-amber-500" },
    2: { labelZh: "还行", labelEn: "Good", color: "bg-sky-500" },
    3: { labelZh: "不错", labelEn: "Strong", color: "bg-emerald-500" },
    4: { labelZh: "很强", labelEn: "Very strong", color: "bg-emerald-600" },
  }
  return { level: clamped, ...meta[clamped] }
}

export function AuthRegisterForm({
  onAuthenticated,
  onError,
}: {
  onAuthenticated: (user: User, demo: boolean) => void
  onError: (msg: string | null) => void
}) {
  const { locale, t } = useLocale()
  const [regName, setRegName] = useState("")
  const [regEmail, setRegEmail] = useState("")
  const [regCode, setRegCode] = useState("")
  const [regPassword, setRegPassword] = useState("")
  const [showRegPw, setShowRegPw] = useState(false)
  const [codeNotRequired, setCodeNotRequired] = useState(false)
  const [codeSentHint, setCodeSentHint] = useState<string | null>(null)
  const [resendCooldown, setResendCooldown] = useState(0)
  const [sendingCode, setSendingCode] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (resendCooldown <= 0) return
    const timer = window.setInterval(() => {
      setResendCooldown((prev) => (prev <= 1 ? 0 : prev - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [resendCooldown])

  const handleSendCode = async () => {
    onError(null)
    setCodeSentHint(null)
    if (!regEmail.trim()) {
      onError(t("Please enter your email first.", "请先填写邮箱地址。"))
      return
    }
    setSendingCode(true)
    try {
      const res = await sendRegisterCode(regEmail)
      if (res.status === "not_required") {
        setCodeNotRequired(true)
        setCodeSentHint(t("Email verification is not required right now.", "当前无需邮箱验证，可直接完成注册。"))
      } else {
        setResendCooldown(res.resendAfter ?? 60)
        setCodeSentHint(t("Verification code sent (valid for 10 minutes).", "验证码已发出，10 分钟内有效，请查收邮箱。"))
      }
    } catch (err) {
      if (err instanceof HubApiError && err.retryAfter) {
        setResendCooldown(err.retryAfter)
      }
      onError(err instanceof Error ? err.message : t("Failed to send code", "发送验证码失败"))
    } finally {
      setSendingCode(false)
    }
  }

  const handleRegisterSubmit = async (e: FormEvent) => {
    e.preventDefault()
    onError(null)
    if (!regName.trim()) {
      onError(t("Please enter a username.", "请填写用户名。"))
      return
    }
    if (regPassword.length < 8 || regPassword.length > 72) {
      onError(t("Password must be 8 to 72 characters.", "密码长度需在 8 到 72 位之间。"))
      return
    }
    if (!codeNotRequired && !regCode.trim()) {
      onError(t("Please enter the 6-digit verification code.", "请填写 6 位邮箱验证码。"))
      return
    }
    setSubmitting(true)
    try {
      const res = await registerHub({
        name: regName,
        email: regEmail,
        password: regPassword,
        code: regCode,
      })
      onAuthenticated(res.user, res.demo)
    } catch (err) {
      onError(err instanceof Error ? err.message : t("Registration failed", "注册失败"))
    } finally {
      setSubmitting(false)
    }
  }

  const pwStrength = evaluatePasswordStrength(regPassword)

  return (
    <motion.form
      key="register-form"
      initial={{ opacity: 0, x: 10 }}
      animate={{ opacity: 1, x: 0 }}
      exit={{ opacity: 0, x: -10 }}
      transition={{ duration: 0.22, ease: EASE_GALLERY }}
      onSubmit={handleRegisterSubmit}
      className="space-y-3"
    >
      <div className="relative flex items-center">
        <UserIcon className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
        <input
          type="text"
          maxLength={64}
          value={regName}
          onChange={(e) => setRegName(e.target.value)}
          placeholder={t("Display name", "用户名")}
          className="h-11.5 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-4 text-[13.5px] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
        />
      </div>

      <div className="relative flex items-center">
        <Mail className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
        <input
          type="email"
          autoComplete="email"
          value={regEmail}
          onChange={(e) => setRegEmail(e.target.value)}
          placeholder={t("Email (QQ / 163 / Gmail / Outlook / iCloud)", "邮箱（QQ / 163 / Gmail / Outlook / iCloud）")}
          className="h-11.5 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-4 text-[13.5px] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
        />
      </div>

      {!codeNotRequired && (
        <div>
          <div className="flex items-center gap-2">
            <div className="relative flex flex-1 items-center">
              <KeyRound className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
              <input
                type="text"
                inputMode="numeric"
                maxLength={6}
                value={regCode}
                onChange={(e) => setRegCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                placeholder={t("6-digit email code", "6 位邮箱验证码")}
                className="h-11.5 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-3 font-mono text-[13.5px] tracking-[0.12em] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:font-sans placeholder:tracking-normal placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
              />
            </div>
            <button
              type="button"
              onClick={() => void handleSendCode()}
              disabled={sendingCode || resendCooldown > 0}
              className="inline-flex h-11.5 shrink-0 items-center justify-center rounded-[14px] bg-[#f4f4f5] px-4 text-[12.5px] font-semibold text-[#141416] transition hover:bg-black/[0.08] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {sendingCode
                ? t("Sending...", "发送中...")
                : resendCooldown > 0
                  ? `${resendCooldown}s`
                  : t("Send Code", "获取验证码")}
            </button>
          </div>
          {codeSentHint && (
            <p className="mt-1.5 flex items-center gap-1 px-1 text-[11.5px] text-emerald-700">
              <Check className="h-3.5 w-3.5 shrink-0" />
              <span>{codeSentHint}</span>
            </p>
          )}
        </div>
      )}

      <div>
        <div className="relative flex items-center">
          <Lock className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
          <input
            type={showRegPw ? "text" : "password"}
            autoComplete="new-password"
            value={regPassword}
            onChange={(e) => setRegPassword(e.target.value)}
            placeholder={t("Password (8 to 72 chars)", "设置密码（8 到 72 位）")}
            className="h-11.5 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-11 text-[13.5px] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
          />
          <button
            type="button"
            onClick={() => setShowRegPw((v) => !v)}
            aria-label={t("Toggle password visibility", "显示或隐藏密码")}
            className="absolute right-3.5 inline-flex h-7 w-7 items-center justify-center rounded-full text-[#8e8e94] transition hover:bg-black/[0.05] hover:text-[#141416]"
          >
            {showRegPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
          </button>
        </div>
        {pwStrength.level > 0 && (
          <div className="mt-2 flex items-center gap-2 px-1">
            <div className="grid flex-1 grid-cols-4 gap-1.5">
              {[1, 2, 3, 4].map((bar) => (
                <span
                  key={bar}
                  className={`h-1 rounded-full transition-colors duration-200 ${
                    pwStrength.level >= bar ? pwStrength.color : "bg-black/[0.08]"
                  }`}
                />
              ))}
            </div>
            <span className="text-[11px] font-medium text-[#71717a]">
              {locale === "zh" ? pwStrength.labelZh : pwStrength.labelEn}
            </span>
          </div>
        )}
      </div>

      <motion.button
        type="submit"
        whileTap={{ scale: 0.985 }}
        disabled={submitting}
        className="mt-1 inline-flex h-12 w-full items-center justify-center gap-2 rounded-full bg-[#141416] text-[13.5px] font-semibold text-white shadow-[0_14px_28px_-14px_rgba(20,20,22,0.55)] transition hover:bg-[#27272a] disabled:opacity-60"
      >
        <span>{submitting ? t("Creating...", "正在创建...") : t("Create Account", "创建账号")}</span>
        <ArrowRight className="h-4 w-4" />
      </motion.button>
    </motion.form>
  )
}
