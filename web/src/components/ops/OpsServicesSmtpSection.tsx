import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import { ChevronDown, Mail, Send, SlidersHorizontal } from "lucide-react"

import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismModal,
  PrismSelect,
  PrismSwitch,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import {
  fetchOpsOverview,
  testOpsSMTP,
  updateOpsSettings,
  updateOpsSMTP,
  type OpsOverview,
} from "../../lib/opsApi"
import type { OpsToastFn } from "./opsFormatters"

const SMTP_TLS_OPTIONS = [
  { value: "auto", label: "自动识别 (465 直连 TLS / 其余 STARTTLS)" },
  { value: "tls", label: "强制隐式 TLS (推荐 465 端口)" },
  { value: "starttls", label: "强制 STARTTLS (推荐 587 端口)" },
]

interface Props {
  overview: OpsOverview
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

export function OpsServicesSmtpSection({ overview, onOverviewUpdated, showToast }: Props) {
  const [regOpenDraft, setRegOpenDraft] = useState(overview.settings.registrationOpen)
  const [verifyEmailDraft, setVerifyEmailDraft] = useState(overview.settings.verifyEmail)
  const [settingsBusy, setSettingsBusy] = useState(false)

  const [smtpEnabled, setSmtpEnabled] = useState(Boolean(overview.smtp?.enabled))
  const [smtpExpanded, setSmtpExpanded] = useState(
    Boolean(overview.smtp?.enabled || overview.smtp?.host),
  )
  const [smtpAdvancedOpen, setSmtpAdvancedOpen] = useState(false)
  const [smtpHost, setSmtpHost] = useState(overview.smtp?.host || "")
  const [smtpPort, setSmtpPort] = useState(String(overview.smtp?.port || 465))
  const [smtpTlsMode, setSmtpTlsMode] = useState(overview.smtp?.tlsMode || "auto")
  const [smtpUsername, setSmtpUsername] = useState(overview.smtp?.username || "")
  const [smtpPassword, setSmtpPassword] = useState("")
  const [smtpFrom, setSmtpFrom] = useState(overview.smtp?.from || "")
  const [smtpFromName, setSmtpFromName] = useState(overview.smtp?.fromName || "Vantaloom")
  const [smtpDailyLimit, setSmtpDailyLimit] = useState(String(overview.smtp?.dailyMailLimit || 300))
  const [smtpAllowedDomains, setSmtpAllowedDomains] = useState(overview.smtp?.allowedDomains || "")
  const [smtpSaveBusy, setSmtpSaveBusy] = useState(false)
  const [smtpTestModalOpen, setSmtpTestModalOpen] = useState(false)
  const [smtpTestTo, setSmtpTestTo] = useState("")
  const [smtpTestBusy, setSmtpTestBusy] = useState(false)

  const handleSaveSettings = async (e: FormEvent) => {
    e.preventDefault()
    setSettingsBusy(true)
    try {
      await updateOpsSettings({
        registrationOpen: regOpenDraft,
        verifyEmail: verifyEmailDraft,
      })
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "注册策略已更新并立即生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存注册策略失败")
    } finally {
      setSettingsBusy(false)
    }
  }

  const handleSaveSMTP = async (e?: FormEvent, nextEnabledOverride?: boolean) => {
    e?.preventDefault()
    const enabled = nextEnabledOverride ?? smtpEnabled
    setSmtpSaveBusy(true)
    try {
      await updateOpsSMTP({
        enabled,
        host: smtpHost.trim(),
        port: Number.parseInt(smtpPort.trim(), 10) || 465,
        tlsMode: smtpTlsMode,
        username: smtpUsername.trim(),
        password: smtpPassword.trim() || undefined,
        from: smtpFrom.trim(),
        fromName: smtpFromName.trim() || "Vantaloom",
        dailyMailLimit: Number.parseInt(smtpDailyLimit.trim(), 10) || 300,
        allowedDomains: smtpAllowedDomains.trim(),
      })
      setSmtpPassword("")
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", enabled ? "内置 SMTP 发信参数已保存生效" : "内置 SMTP 发信已关闭")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存 SMTP 配置失败")
    } finally {
      setSmtpSaveBusy(false)
    }
  }

  const handleSendTestMail = async (e: FormEvent) => {
    e.preventDefault()
    setSmtpTestBusy(true)
    try {
      await testOpsSMTP({
        to: smtpTestTo.trim(),
        host: smtpHost.trim(),
        port: Number.parseInt(smtpPort.trim(), 10) || 465,
        tlsMode: smtpTlsMode,
        username: smtpUsername.trim(),
        password: smtpPassword.trim() || undefined,
        from: smtpFrom.trim(),
        fromName: smtpFromName.trim() || "Vantaloom",
      })
      setSmtpTestModalOpen(false)
      showToast("ok", `测试邮件已投递至 ${smtpTestTo.trim()}`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "发送测试邮件失败")
    } finally {
      setSmtpTestBusy(false)
    }
  }

  return (
    <>
      <PrismCard className="p-5 sm:p-6">
        <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
          <SlidersHorizontal className="h-4 w-4 text-[#e85d2a]" />
          账号注册策略
        </h2>

        <form onSubmit={(e) => void handleSaveSettings(e)} className="mt-4 space-y-4">
          <div className="flex items-center justify-between gap-4 border-b border-black/[0.05] pb-3.5">
            <div>
              <div className="text-[13px] font-semibold text-[#141416]">允许新用户注册</div>
              <div className="text-[12px] text-[#71717a]">
                关闭后仅已有账号可登录（若数据库尚无任何用户，首个管理员引导注册不受限）。
              </div>
            </div>
            <PrismSwitch
              checked={regOpenDraft}
              onChange={setRegOpenDraft}
              color={VTL_PALETTE.emerald}
              ariaLabel="允许新用户注册"
            />
          </div>

          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-[13px] font-semibold text-[#141416]">
                注册要求邮箱验证码
                <span
                  className={`ml-2 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                    overview.settings.mailerConfigured
                      ? "bg-emerald-50 text-emerald-700"
                      : "bg-amber-50 text-amber-700"
                  }`}
                >
                  {overview.settings.mailerConfigured ? "发信通道已就绪" : "未启用 SMTP"}
                </span>
              </div>
              <div className="text-[12px] text-[#71717a]">
                开启前请先在下方启用并测通内置 SMTP 发信服务。
              </div>
            </div>
            <PrismSwitch
              checked={verifyEmailDraft}
              onChange={setVerifyEmailDraft}
              color={VTL_PALETTE.cobalt}
              ariaLabel="注册要求邮箱验证码"
            />
          </div>

          <div className="flex justify-end pt-1">
            <button
              type="submit"
              disabled={settingsBusy}
              className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
            >
              {settingsBusy ? "保存中…" : "保存注册策略"}
            </button>
          </div>
        </form>
      </PrismCard>

      <PrismCard className="p-5 sm:p-6">
        <div className="flex items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                <Mail className="h-4 w-4 text-[#1c57e8]" />
                内置 SMTP 发信服务
              </h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  overview.smtp?.configured
                    ? "bg-emerald-50 text-emerald-700"
                    : "bg-black/[0.05] text-[#71717a]"
                }`}
              >
                {overview.smtp?.configured
                  ? `运行中 · ${overview.smtp.host}:${overview.smtp.port}`
                  : "未启用"}
              </span>
            </div>
            <p className="mt-0.5 text-[12px] text-[#71717a]">
              用于发送注册验证码等事务邮件（支持标准 SMTP，授权码 AES-GCM 加密入库，修改即刻热生效）。
            </p>
          </div>

          <div className="flex shrink-0 items-center gap-2.5">
            {!smtpEnabled && !smtpExpanded && (
              <button
                type="button"
                onClick={() => setSmtpExpanded(true)}
                className="h-8 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#52525b] hover:bg-[#f4f5f7]"
              >
                填写参数
              </button>
            )}
            <PrismSwitch
              checked={smtpEnabled}
              onChange={(next) => {
                setSmtpEnabled(next)
                if (next) setSmtpExpanded(true)
                else if (overview.smtp?.enabled) void handleSaveSMTP(undefined, false)
              }}
              color={VTL_PALETTE.cobalt}
              ariaLabel="启用内置 SMTP 发信"
            />
          </div>
        </div>

        <AnimatePresence initial={false}>
          {(smtpEnabled || smtpExpanded) && (
            <motion.form
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: "auto", opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
              onSubmit={(e) => void handleSaveSMTP(e)}
              className="overflow-hidden"
            >
              <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                  <div className="sm:col-span-5">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      SMTP 服务器地址
                    </label>
                    <input
                      type="text"
                      value={smtpHost}
                      onChange={(e) => setSmtpHost(e.target.value)}
                      placeholder="例如 smtp.qq.com"
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>
                  <div className="sm:col-span-2">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">端口</label>
                    <input
                      type="number"
                      min={1}
                      max={65535}
                      value={smtpPort}
                      onChange={(e) => setSmtpPort(e.target.value)}
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>
                  <div className="sm:col-span-5">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      加密传输方式
                    </label>
                    <PrismSelect
                      value={smtpTlsMode}
                      options={SMTP_TLS_OPTIONS}
                      onChange={setSmtpTlsMode}
                      fullWidth
                      ariaLabel="选择 SMTP 加密模式"
                    />
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                  <div className="sm:col-span-6">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      登录账号（发件邮箱）
                    </label>
                    <input
                      type="text"
                      value={smtpUsername}
                      onChange={(e) => setSmtpUsername(e.target.value)}
                      placeholder="noreply@example.com"
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>
                  <div className="sm:col-span-6">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      SMTP 授权码 / 密码
                    </label>
                    <input
                      type="password"
                      autoComplete="new-password"
                      value={smtpPassword}
                      onChange={(e) => setSmtpPassword(e.target.value)}
                      placeholder={
                        overview.smtp?.passwordSet ? "已加密保存，留空表示不修改" : "输入邮箱授权码"
                      }
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>
                </div>

                <div>
                  <button
                    type="button"
                    onClick={() => setSmtpAdvancedOpen((v) => !v)}
                    className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#52525b] hover:text-[#141416]"
                  >
                    <ChevronDown
                      className={`h-3.5 w-3.5 transition-transform ${
                        smtpAdvancedOpen ? "rotate-180" : ""
                      }`}
                    />
                    发件人名称、每日限额与允许邮箱后缀（可选）
                  </button>

                  {smtpAdvancedOpen && (
                    <div className="mt-2.5 grid grid-cols-1 gap-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5 sm:grid-cols-12">
                      <div className="sm:col-span-4">
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                          发件人名称
                        </label>
                        <input
                          type="text"
                          value={smtpFromName}
                          onChange={(e) => setSmtpFromName(e.target.value)}
                          className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                        />
                      </div>
                      <div className="sm:col-span-5">
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                          指定 From 邮箱（留空同登录账号）
                        </label>
                        <input
                          type="email"
                          value={smtpFrom}
                          onChange={(e) => setSmtpFrom(e.target.value)}
                          className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                        />
                      </div>
                      <div className="sm:col-span-3">
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                          每日发信上限
                        </label>
                        <input
                          type="number"
                          min={1}
                          max={100000}
                          value={smtpDailyLimit}
                          onChange={(e) => setSmtpDailyLimit(e.target.value)}
                          className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 font-mono text-[12px] outline-none focus:border-[#141416]"
                        />
                      </div>
                      <div className="sm:col-span-12">
                        <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                          允许注册的邮箱后缀（留空使用主流白名单，填 * 允许任意域名）
                        </label>
                        <input
                          type="text"
                          value={smtpAllowedDomains}
                          onChange={(e) => setSmtpAllowedDomains(e.target.value)}
                          className="h-8 w-full rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[12px] outline-none focus:border-[#141416]"
                        />
                      </div>
                    </div>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
                  <button
                    type="button"
                    onClick={() => setSmtpTestModalOpen(true)}
                    className="inline-flex h-8.5 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                  >
                    <Send className="h-3.5 w-3.5 text-[#1c57e8]" />
                    发送测试邮件
                  </button>
                  <button
                    type="submit"
                    disabled={smtpSaveBusy}
                    className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                  >
                    {smtpSaveBusy ? "保存中…" : "保存并生效"}
                  </button>
                </div>
              </div>
            </motion.form>
          )}
        </AnimatePresence>
      </PrismCard>

      <PrismModal
        open={smtpTestModalOpen}
        title="发送 SMTP 连通性测试邮件"
        subtitle="将使用当前表单填写的 SMTP 参数发送一封测试邮件。"
        onClose={() => setSmtpTestModalOpen(false)}
        maxWidthClass="max-w-[420px]"
      >
        <form onSubmit={(e) => void handleSendTestMail(e)} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">
              测试收件邮箱地址
            </label>
            <input
              type="email"
              required
              autoFocus
              value={smtpTestTo}
              onChange={(e) => setSmtpTestTo(e.target.value)}
              placeholder="name@example.com"
              className="h-9.5 w-full rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setSmtpTestModalOpen(false)}
              className="h-9 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={!smtpTestTo.trim() || smtpTestBusy}
              className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white disabled:opacity-45"
            >
              <Send className="h-3.5 w-3.5" />
              {smtpTestBusy ? "正在投递…" : "立即发送"}
            </button>
          </div>
        </form>
      </PrismModal>
    </>
  )
}
