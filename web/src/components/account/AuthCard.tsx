import { useEffect, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertCircle,
  ArrowRight,
  Check,
  Eye,
  EyeOff,
  KeyRound,
  Layers,
  Lock,
  Mail,
  Network,
  ShieldCheck,
  Terminal,
  User as UserIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale } from "../../i18n/LocaleContext"
import {
  HubApiError,
  enterDemoSession,
  loginHub,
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

export function AuthCard({
  onAuthenticated,
}: {
  onAuthenticated: (user: User, demo: boolean) => void
}) {
  const { locale, t } = useLocale()
  const [mode, setMode] = useState<"login" | "register">("login")

  // Login fields (POST /api/auth/login)
  const [loginEmail, setLoginEmail] = useState("")
  const [loginPassword, setLoginPassword] = useState("")
  const [showLoginPw, setShowLoginPw] = useState(false)
  const [needs2FA, setNeeds2FA] = useState(false)
  const [totpCode, setTotpCode] = useState("")

  // Register fields (POST /api/auth/register/code + POST /api/auth/register)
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
  const [errorMsg, setErrorMsg] = useState<string | null>(null)

  useEffect(() => {
    if (resendCooldown <= 0) return
    const timer = window.setInterval(() => {
      setResendCooldown((prev) => (prev <= 1 ? 0 : prev - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [resendCooldown])

  const switchMode = (next: "login" | "register") => {
    setMode(next)
    setErrorMsg(null)
    setNeeds2FA(false)
    setTotpCode("")
  }

  const handleSendCode = async () => {
    setErrorMsg(null)
    setCodeSentHint(null)
    if (!regEmail.trim()) {
      setErrorMsg(t("Please enter your email first.", "请先填写邮箱地址。"))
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
        setCodeSentHint(
          t(
            "Verification code sent (valid for 10 minutes).",
            "验证码已发出，10 分钟内有效，请查收邮箱。",
          ),
        )
      }
    } catch (err) {
      if (err instanceof HubApiError && err.retryAfter) {
        setResendCooldown(err.retryAfter)
      }
      setErrorMsg(err instanceof Error ? err.message : t("Failed to send code", "发送验证码失败"))
    } finally {
      setSendingCode(false)
    }
  }

  const handleLoginSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setErrorMsg(null)
    if (!loginEmail.trim() || !loginPassword) {
      setErrorMsg(t("Please enter email and password.", "请输入邮箱和密码。"))
      return
    }
    setSubmitting(true)
    try {
      const res = await loginHub({
        email: loginEmail,
        password: loginPassword,
        totpCode: needs2FA ? totpCode : undefined,
      })
      onAuthenticated(res.user, res.demo)
    } catch (err) {
      if (err instanceof HubApiError && err.code === "two_factor_required") {
        setNeeds2FA(true)
        setErrorMsg(null)
      } else {
        setErrorMsg(err instanceof Error ? err.message : t("Sign in failed", "登录失败"))
      }
    } finally {
      setSubmitting(false)
    }
  }

  const handleRegisterSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setErrorMsg(null)
    if (!regName.trim()) {
      setErrorMsg(t("Please enter a username.", "请填写用户名。"))
      return
    }
    if (regPassword.length < 8 || regPassword.length > 72) {
      setErrorMsg(t("Password must be 8 to 72 characters.", "密码长度需在 8 到 72 位之间。"))
      return
    }
    if (!codeNotRequired && !regCode.trim()) {
      setErrorMsg(t("Please enter the 6-digit verification code.", "请填写 6 位邮箱验证码。"))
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
      setErrorMsg(err instanceof Error ? err.message : t("Registration failed", "注册失败"))
    } finally {
      setSubmitting(false)
    }
  }

  const pwStrength = evaluatePasswordStrength(regPassword)

  return (
    <div className="relative flex min-h-[calc(100vh-100px)] w-full flex-col items-center justify-center overflow-hidden px-5 py-10">
      {/* 呼应首页画廊语言的极简悬浮色块（仅桌面端远景装饰，克制不喧宾夺主） */}
      <motion.div
        aria-hidden="true"
        animate={{ y: [0, -8, 0], rotate: [-8, -6, -8] }}
        transition={{ duration: 7.5, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none absolute left-[8%] top-[22%] hidden h-16 w-16 items-center justify-center rounded-[18px] bg-[#e85d2a] text-white shadow-[0_20px_38px_-14px_rgba(232,93,42,0.5)] xl:flex"
      >
        <Terminal className="h-7 w-7" strokeWidth={1.8} />
      </motion.div>

      <motion.div
        aria-hidden="true"
        animate={{ y: [0, 9, 0], rotate: [10, 7, 10] }}
        transition={{ duration: 8.2, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none absolute right-[9%] top-[26%] hidden h-15 w-15 items-center justify-center rounded-[18px] bg-[#1c57e8] text-white shadow-[0_20px_38px_-14px_rgba(28,87,232,0.48)] xl:flex"
      >
        <Network className="h-6.5 w-6.5" strokeWidth={1.8} />
      </motion.div>

      <motion.div
        aria-hidden="true"
        animate={{ y: [0, -6, 0], rotate: [7, 10, 7] }}
        transition={{ duration: 9, repeat: Infinity, ease: "easeInOut" }}
        className="pointer-events-none absolute bottom-[20%] left-[12%] hidden h-14 w-14 items-center justify-center rounded-[16px] bg-[#266b46] text-white shadow-[0_18px_34px_-14px_rgba(38,107,70,0.48)] xl:flex"
      >
        <Layers className="h-6 w-6" strokeWidth={1.8} />
      </motion.div>

      {/* 中央纯白画廊浮卡 */}
      <motion.div
        layout
        transition={{ duration: 0.3, ease: EASE_GALLERY }}
        className="relative z-10 w-full max-w-[448px] rounded-[28px] bg-white p-7 shadow-[0_26px_70px_-28px_rgba(20,20,22,0.16),0_2px_10px_-2px_rgba(20,20,22,0.04)] sm:p-9"
      >
        {/* 顶部居中标题与滑动模式切换 */}
        <div className="mb-6 text-center">
          <div
            role="tablist"
            aria-label={t("Authentication mode", "认证方式")}
            className="mx-auto mb-5 inline-grid grid-cols-2 rounded-full bg-[#f4f4f5] p-1"
          >
            {(["login", "register"] as const).map((tab) => {
              const active = mode === tab
              return (
                <button
                  key={tab}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => switchMode(tab)}
                  className={`relative rounded-full px-5 py-1.5 text-[12.5px] font-semibold transition-colors ${
                    active ? "text-[#141416]" : "text-[#71717a] hover:text-[#141416]"
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId="auth-mode-pill"
                      transition={{ type: "spring", stiffness: 440, damping: 32 }}
                      className="absolute inset-0 rounded-full bg-white shadow-xs"
                    />
                  )}
                  <span className="relative z-10">
                    {tab === "login" ? t("Sign In", "登录") : t("Sign Up", "注册")}
                  </span>
                </button>
              )
            })}
          </div>

          <AnimatePresence mode="wait" initial={false}>
            <motion.div
              key={mode}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -6 }}
              transition={{ duration: 0.2, ease: EASE_GALLERY }}
            >
              <h1 className="text-[24px] font-semibold tracking-[-0.03em] text-[#141416]">
                {mode === "login"
                  ? t("Welcome back", "欢迎回到 Vantaloom")
                  : t("Create your account", "创建 Vantaloom 账号")}
              </h1>
              <p className="mt-1.5 text-[13px] text-[#71717a]">
                {mode === "login"
                  ? t("Sign in to manage your devices, Cloud Space & quotas.", "管理已配对设备、云空间与官方模型额度。")
                  : t("One account connects all your local runtimes.", "一个账号串联你的全部本地设备与云空间。")}
              </p>
            </motion.div>
          </AnimatePresence>
        </div>

        {/* 错误提示 */}
        <AnimatePresence initial={false}>
          {errorMsg && (
            <motion.div
              key="auth-error"
              initial={{ opacity: 0, height: 0 }}
              animate={{ opacity: 1, height: "auto" }}
              exit={{ opacity: 0, height: 0 }}
              transition={{ duration: 0.2, ease: EASE_GALLERY }}
              className="mb-4 overflow-hidden"
            >
              <div className="flex items-start gap-2 rounded-[14px] bg-red-50 px-3.5 py-2.5 text-[12.5px] text-red-700">
                <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
                <span>{errorMsg}</span>
              </div>
            </motion.div>
          )}
        </AnimatePresence>

        {/* 表单主体 */}
        <AnimatePresence mode="wait" initial={false}>
          {mode === "login" ? (
            <motion.form
              key="login-form"
              initial={{ opacity: 0, x: -10 }}
              animate={{ opacity: 1, x: 0 }}
              exit={{ opacity: 0, x: 10 }}
              transition={{ duration: 0.22, ease: EASE_GALLERY }}
              onSubmit={handleLoginSubmit}
              className="space-y-3.5"
            >
              <div className="relative flex items-center">
                <Mail className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
                <input
                  type="email"
                  autoComplete="email"
                  value={loginEmail}
                  onChange={(e) => setLoginEmail(e.target.value)}
                  placeholder={t("Email address", "邮箱地址")}
                  className="h-12 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-4 text-[13.5px] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
                />
              </div>

              <div className="relative flex items-center">
                <Lock className="pointer-events-none absolute left-4 h-4 w-4 text-[#9a9aa0]" />
                <input
                  type={showLoginPw ? "text" : "password"}
                  autoComplete="current-password"
                  value={loginPassword}
                  onChange={(e) => setLoginPassword(e.target.value)}
                  placeholder={t("Password", "密码")}
                  className="h-12 w-full rounded-[14px] bg-[#f4f4f5] pl-11 pr-11 text-[13.5px] text-[#141416] outline-none ring-1 ring-transparent transition placeholder:text-[#9a9aa0] focus:bg-white focus:ring-[#141416]/20"
                />
                <button
                  type="button"
                  onClick={() => setShowLoginPw((v) => !v)}
                  aria-label={t("Toggle password visibility", "显示或隐藏密码")}
                  className="absolute right-3.5 inline-flex h-7 w-7 items-center justify-center rounded-full text-[#8e8e94] transition hover:bg-black/[0.05] hover:text-[#141416]"
                >
                  {showLoginPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>

              {/* 触发 2FA 时丝滑展开 */}
              <AnimatePresence initial={false}>
                {needs2FA && (
                  <motion.div
                    key="totp-field"
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: "auto" }}
                    exit={{ opacity: 0, height: 0 }}
                    transition={{ duration: 0.24, ease: EASE_GALLERY }}
                    className="overflow-hidden"
                  >
                    <div className="rounded-[16px] bg-blue-50/75 p-3">
                      <p className="mb-2 flex items-center gap-1.5 text-[11.5px] font-semibold text-[#1c57e8]">
                        <ShieldCheck className="h-3.5 w-3.5" />
                        <span>{t("Two-Factor Verification", "两步验证")}</span>
                      </p>
                      <input
                        type="text"
                        autoFocus
                        value={totpCode}
                        onChange={(e) => setTotpCode(e.target.value)}
                        placeholder={t("6-digit code or recovery code", "验证器 6 位数字或恢复码")}
                        className="h-10 w-full rounded-[10px] bg-white px-3.5 font-mono text-[13.5px] text-[#141416] outline-none ring-1 ring-blue-200 focus:ring-[#1c57e8]"
                      />
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>

              <motion.button
                type="submit"
                whileTap={{ scale: 0.985 }}
                disabled={submitting}
                className="mt-1 inline-flex h-12 w-full items-center justify-center gap-2 rounded-full bg-[#141416] text-[13.5px] font-semibold text-white shadow-[0_14px_28px_-14px_rgba(20,20,22,0.55)] transition hover:bg-[#27272a] disabled:opacity-60"
              >
                <span>
                  {submitting
                    ? t("Signing in...", "正在登录...")
                    : needs2FA
                      ? t("Verify & Continue", "验证并继续")
                      : t("Continue", "登录")}
                </span>
                <ArrowRight className="h-4 w-4" />
              </motion.button>

              <p className="pt-1 text-center text-[11.5px] text-[#9a9aa0]">
                {t("Forgot password? Ask your Hub admin to reset it.", "忘记密码？请联系 Hub 管理员协助重置。")}
              </p>
            </motion.form>
          ) : (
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

              <div>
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
          )}
        </AnimatePresence>
      </motion.div>

      {/* 卡片下方极简控制台预览入口（不占据卡片内部视觉重心） */}
      <button
        type="button"
        onClick={() => {
          const demoUser = enterDemoSession()
          onAuthenticated(demoUser, true)
        }}
        className="relative z-10 mt-5 inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] font-medium text-[#71717a] transition hover:bg-black/[0.05] hover:text-[#141416]"
      >
        <span>{t("Open Console Preview", "进入控制台预览")}</span>
        <ArrowRight className="h-3.5 w-3.5" />
      </button>
    </div>
  )
}
