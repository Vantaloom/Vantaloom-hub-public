import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Check,
  Copy,
  CreditCard,
  ExternalLink,
  Gift,
  ImagePlus,
  MessageSquarePlus,
  Send,
  Share2,
  Sparkles,
  Trash2,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { HubUsageAnalytics } from "./HubUsageAnalytics"
import { useLocale } from "../../i18n/LocaleContext"
import {
  createIssue,
  deleteShare,
  formatBytes,
  formatRelativeTime,
  microToUsd,
  redeemCode,
  type IssueItem,
  type IssueStatus,
  type IssueType,
  type OfficialCatalog,
  type ShareItem,
  type UsagePoint,
} from "../../lib/hubApi"

function ProgressMeter({ used, limit, tone = "vermilion" }: { used: number; limit: number; tone?: "blue" | "ink" | "vermilion" }) {
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-black/[0.06]">
      <motion.div
        initial={{ width: 0 }}
        animate={{ width: `${pct}%` }}
        transition={{ duration: 0.45, ease: EASE_GALLERY }}
        className={`h-full rounded-full ${
          tone === "ink" ? "bg-[#1f7a4c]" : tone === "blue" ? "bg-[#e85d2a]" : "bg-[#e85d2a]"
        }`}
      />
    </div>
  )
}

export function HubBillingView({
  catalog,
  usageRange,
  usagePoints,
  onChangeRange,
  onRefreshCatalog,
}: {
  catalog: OfficialCatalog | null
  usageRange: "24h" | "7d" | "30d"
  usagePoints: UsagePoint[]
  onChangeRange: (r: "24h" | "7d" | "30d") => void
  onRefreshCatalog: () => Promise<void>
}) {
  const { locale, t } = useLocale()
  const [viewMode, setViewMode] = useState<"usage" | "plans">("usage")
  const [codeInput, setCodeInput] = useState("")
  const [redeeming, setRedeeming] = useState(false)
  const [redeemFeedback, setRedeemFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null)
  void usageRange
  void usagePoints
  void onChangeRange

  const handleRedeem = async (e: FormEvent) => {
    e.preventDefault()
    if (!codeInput.trim()) return
    setRedeeming(true)
    setRedeemFeedback(null)
    try {
      const res = await redeemCode(codeInput)
      setCodeInput("")
      await onRefreshCatalog()
      if (res.kind === "plan") {
        setRedeemFeedback({
          tone: "ok",
          text: t(
            `Subscription activated: ${res.subscription?.plan?.name ?? "Plan"}`,
            `套餐兑换成功：已激活「${res.subscription?.plan?.name ?? "官方套餐"}」`,
          ),
        })
      } else {
        setRedeemFeedback({
          tone: "ok",
          text: t(
            `Balance topped up by ${microToUsd(res.valueMicro ?? 0)}. Current balance: ${microToUsd(res.balanceMicro)}`,
            `余额充值成功 +${microToUsd(res.valueMicro ?? 0)}，当前余额 ${microToUsd(res.balanceMicro)}`,
          ),
        })
      }
    } catch (err) {
      setRedeemFeedback({
        tone: "err",
        text: err instanceof Error ? err.message : t("Redeem failed", "兑换失败"),
      })
    } finally {
      setRedeeming(false)
    }
  }

  const sub = catalog?.subscription

  const protocolLabel = (proto: string) => {
    if (proto === "anthropic") return "Anthropic"
    if (proto === "openai-responses") return "OpenAI Responses"
    if (proto === "openai-chat") return "OpenAI Chat"
    return proto
  }

  return (
    <div className="space-y-4">
      {/* 顶部分段滑动开关：用量分析 / 套餐与兑换 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-full bg-white p-1 shadow-[0_4px_14px_-8px_rgba(24,24,27,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "usage", label: t("Usage & Logs (7d)", "用量明细（近 7 天）") },
              { id: "plans", label: t("Plans & Redeem", "套餐与兑换") },
            ] as const
          ).map((tab) => {
            const active = viewMode === tab.id
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setViewMode(tab.id)}
                className={`relative rounded-full px-4 py-1.5 text-[12.5px] font-semibold transition-colors ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="billing-submode-pill"
                    transition={{ type: "spring", stiffness: 420, damping: 32 }}
                    className="absolute inset-0 rounded-full bg-[#e85d2a]"
                  />
                )}
                <span className="relative z-10">{tab.label}</span>
              </button>
            )
          })}
        </div>

        {sub?.active && sub.plan && (
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white px-3 py-1 text-[12px] font-medium text-[#52525b] shadow-xs ring-1 ring-black/[0.06]">
            <span className="h-2 w-2 rounded-full bg-[#1f7a4c]" />
            <span>{sub.plan.name}</span>
            <span className="font-mono font-semibold text-[#1f7a4c]">
              {microToUsd(catalog?.balanceMicro ?? 0)}
            </span>
          </span>
        )}
      </div>

      <AnimatePresence mode="wait" initial={false}>
        {viewMode === "usage" ? (
          <motion.div
            key="billing-usage-panel"
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.22, ease: EASE_GALLERY }}
          >
            <HubUsageAnalytics />
          </motion.div>
        ) : (
          <motion.div
            key="billing-plans-panel"
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.22, ease: EASE_GALLERY }}
            className="space-y-5"
          >
      {/* 顶部 Bento：当前套餐额度窗口 + 兑换码与账户余额 */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        {/* 当前官方渠道套餐卡片 */}
        <div className="rounded-[22px] border border-black/[0.06] bg-white p-5 shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)] xl:col-span-7">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-[#e85d2a]/10 px-2.5 py-0.5 text-[11px] font-semibold text-[#e85d2a]">
                <Sparkles className="h-3 w-3" />
                <span>{t("VMH Official Channel", "VMH 官方模型渠道")}</span>
              </span>
              <h3 className="mt-2 text-[20px] font-semibold tracking-[-0.02em] text-[#141416]">
                {sub?.active && sub.plan
                  ? sub.plan.name
                  : t("No Active Subscription", "尚未开通官方渠道套餐")}
              </h3>
            </div>
            {sub?.expiresAt && (
              <span className="rounded-full border border-black/[0.07] bg-[#fafafa] px-3 py-1 font-mono text-[11.5px] text-[#52525b]">
                {t("Expires", "到期")} {new Date(sub.expiresAt).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}
              </span>
            )}
          </div>

          {sub?.active && sub.window5h && sub.window7d ? (
            <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="rounded-[15px] border border-black/[0.06] bg-[#fafafa] p-3.5">
                <div className="mb-1.5 flex items-center justify-between text-[12px]">
                  <span className="font-semibold text-[#141416]">{t("5-Hour Window", "5 小时滚动额度")}</span>
                  <span className="font-mono text-[11px] text-[#71717a]">
                    {t("Resets", "重置")} {formatRelativeTime(sub.window5h.resetsAt, locale)}
                  </span>
                </div>
                <ProgressMeter used={sub.window5h.usedMicro} limit={sub.window5h.limitMicro} tone="blue" />
                <div className="mt-2 flex items-center justify-between font-mono text-[11.5px] text-[#52525b]">
                  <span>
                    {t("Used", "已用")} {microToUsd(sub.window5h.usedMicro)}
                  </span>
                  <span className="font-semibold text-[#141416]">
                    {t("Left", "剩余")} {microToUsd(sub.window5h.remainingMicro)} / {microToUsd(sub.window5h.limitMicro)}
                  </span>
                </div>
              </div>

              <div className="rounded-[15px] border border-black/[0.06] bg-[#fafafa] p-3.5">
                <div className="mb-1.5 flex items-center justify-between text-[12px]">
                  <span className="font-semibold text-[#141416]">{t("7-Day Window", "7 天周期额度")}</span>
                  <span className="font-mono text-[11px] text-[#71717a]">
                    {t("Resets", "重置")} {formatRelativeTime(sub.window7d.resetsAt, locale)}
                  </span>
                </div>
                <ProgressMeter used={sub.window7d.usedMicro} limit={sub.window7d.limitMicro} tone="ink" />
                <div className="mt-2 flex items-center justify-between font-mono text-[11.5px] text-[#52525b]">
                  <span>
                    {t("Used", "已用")} {microToUsd(sub.window7d.usedMicro)}
                  </span>
                  <span className="font-semibold text-[#141416]">
                    {t("Left", "剩余")} {microToUsd(sub.window7d.remainingMicro)} / {microToUsd(sub.window7d.limitMicro)}
                  </span>
                </div>
              </div>
            </div>
          ) : (
            <p className="mt-3 text-[13px] leading-[1.65] text-[#71717a]">
              {t(
                "Redeem a plan code on the right to enable the built-in VMH official model channel in your Vantaloom client.",
                "在右侧核销套餐兑换码即可开通 Vantaloom 客户端内置的 VMH 官方模型渠道。",
              )}
            </p>
          )}
        </div>

        {/* 兑换码 + 账户余额卡片 */}
        <div className="flex flex-col justify-between rounded-[22px] border border-black/[0.06] bg-white p-5 shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)] xl:col-span-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#52525b]">
                <CreditCard className="h-3.5 w-3.5" />
                <span>{t("Account Balance (Web Search)", "账户余额（联网搜索按次扣费）")}</span>
              </span>
              <span className="font-mono text-[22px] font-semibold tracking-[-0.02em] text-[#141416]">
                {microToUsd(catalog?.balanceMicro ?? 0)}
              </span>
            </div>

            <form onSubmit={handleRedeem} className="mt-4 space-y-2.5">
              <label className="block text-[12px] font-semibold text-[#3f3f46]">
                {t("Redeem Plan or Balance Code", "核销套餐码或余额充值码")}
              </label>
              <div className="flex items-center gap-2">
                <div className="relative flex flex-1 items-center">
                  <Gift className="pointer-events-none absolute left-3 h-4 w-4 text-[#8e8e94]" />
                  <input
                    type="text"
                    value={codeInput}
                    onChange={(e) => setCodeInput(e.target.value)}
                    placeholder={t("Enter plan or balance redeem code", "输入套餐兑换码或余额充值码")}
                    className="h-10 w-full rounded-[11px] border border-black/[0.1] bg-[#fafafa] pl-9 pr-3 font-mono text-[12.5px] text-[#141416] outline-none transition focus:border-[#141416] focus:bg-white"
                  />
                </div>
                <button
                  type="submit"
                  disabled={redeeming || !codeInput.trim()}
                  className="inline-flex h-10 shrink-0 items-center rounded-[11px] bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                >
                  {redeeming ? t("Redeeming...", "核销中...") : t("Redeem", "兑换")}
                </button>
              </div>
              {redeemFeedback && (
                <p
                  className={`text-[12px] font-medium ${
                    redeemFeedback.tone === "ok" ? "text-emerald-700" : "text-red-600"
                  }`}
                >
                  {redeemFeedback.text}
                </p>
              )}
            </form>
          </div>
          <p className="mt-3 text-[11.5px] text-[#8e8e94]">
            {t(
              "Supports both official channel subscription codes and web-search balance top-up codes.",
              "同一输入框同时支持官方模型套餐码与联网搜索余额充值码。",
            )}
          </p>
        </div>
      </div>

      {/* 可选套餐卡片（仅支持兑换码开通） */}
      {catalog && catalog.plans.length > 0 && (
        <div>
          <div className="mb-2.5 flex items-center justify-between px-1">
            <h3 className="text-[13px] font-semibold text-[#52525b]">
              {t("Available Official Plans", "可选官方渠道套餐")}
            </h3>
            <span className="text-[11.5px] text-[#8e8e94]">
              {t("Activation via redeem code only", "仅支持兑换码开通")}
            </span>
          </div>
          <div className="grid grid-cols-1 gap-3.5 md:grid-cols-3">
            {catalog.plans.map((plan) => {
              const isCurrent = sub?.active && sub.plan?.id === plan.id
              return (
                <div
                  key={plan.id}
                  className={`rounded-[20px] border bg-white p-4 shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)] ${
                    isCurrent ? "border-[#1c57e8]/45 ring-1 ring-[#1c57e8]/20" : "border-black/[0.06]"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <h4 className="text-[15px] font-semibold text-[#141416]">{plan.name}</h4>
                    {isCurrent && (
                      <span className="rounded-full bg-blue-50 px-2 py-0.5 text-[10.5px] font-semibold text-[#1c57e8]">
                        {t("Current", "当前套餐")}
                      </span>
                    )}
                  </div>
                  <p className="mt-1.5 text-[12px] leading-[1.6] text-[#71717a]">{plan.description}</p>
                  <div className="mt-4 grid grid-cols-3 gap-2 border-t border-black/[0.05] pt-3 text-center">
                    <div>
                      <p className="text-[10.5px] text-[#8e8e94]">5h</p>
                      <p className="font-mono text-[13px] font-semibold text-[#141416]">
                        {microToUsd(plan.limit5hMicro)}
                      </p>
                    </div>
                    <div>
                      <p className="text-[10.5px] text-[#8e8e94]">7d</p>
                      <p className="font-mono text-[13px] font-semibold text-[#141416]">
                        {microToUsd(plan.limit7dMicro)}
                      </p>
                    </div>
                    <div>
                      <p className="text-[10.5px] text-[#8e8e94]">{t("Duration", "周期")}</p>
                      <p className="font-mono text-[13px] font-semibold text-[#141416]">
                        {plan.durationDays}d
                      </p>
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {/* 官方模型与单价表 */}
      {catalog && catalog.models.length > 0 && (
        <div className="overflow-hidden rounded-[22px] border border-black/[0.06] bg-white shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)]">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.06] px-5 py-3.5">
            <h3 className="text-[14.5px] font-semibold text-[#141416]">
              {t("Official Models & Pricing (USD / 1M tokens)", "官方渠道可用模型与计费（USD / 1M tokens）")}
            </h3>
            {catalog.jev?.available && (
              <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 font-mono text-[11px] font-medium text-emerald-700">
                JEV {microToUsd(catalog.jev.priceInputMicro)}/1M
              </span>
            )}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-black/[0.05] bg-[#fafafa] text-[#71717a]">
                  <th className="px-5 py-2.5 font-semibold">{t("Model", "模型")}</th>
                  <th className="px-4 py-2.5 font-semibold">{t("Protocol", "协议")}</th>
                  <th className="px-4 py-2.5 font-semibold">{t("Context", "上下文")}</th>
                  <th className="px-4 py-2.5 font-semibold">{t("Input", "输入")}</th>
                  <th className="px-4 py-2.5 font-semibold">{t("Cache Read", "缓存读")}</th>
                  <th className="px-4 py-2.5 font-semibold">{t("Output", "输出")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-black/[0.05]">
                {catalog.models.map((m) => (
                  <tr key={m.id} className="hover:bg-[#fafafa]">
                    <td className="px-5 py-3 font-semibold text-[#141416]">{m.displayName}</td>
                    <td className="px-4 py-3 text-[#52525b]">{protocolLabel(m.protocol)}</td>
                    <td className="px-4 py-3 font-mono text-[#52525b]">{m.contextK}K</td>
                    <td className="px-4 py-3 font-mono text-[#141416]">{microToUsd(m.priceInputMicro)}</td>
                    <td className="px-4 py-3 font-mono text-[#52525b]">
                      {m.priceCacheReadMicro > 0 ? microToUsd(m.priceCacheReadMicro) : "—"}
                    </td>
                    <td className="px-4 py-3 font-mono text-[#141416]">{microToUsd(m.priceOutputMicro)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

export function HubCommunityView({
  shares,
  issues,
  onRefreshShares,
  onRefreshIssues,
}: {
  shares: ShareItem[]
  issues: IssueItem[]
  onRefreshShares: () => Promise<void>
  onRefreshIssues: () => Promise<void>
}) {
  const { locale, t } = useLocale()
  const [subTab, setSubTab] = useState<"shares" | "feedback">("shares")
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [deletingShareId, setDeletingShareId] = useState<string | null>(null)

  // Feedback form (POST /api/issues + /images)
  const [issueTitle, setIssueTitle] = useState("")
  const [issueType, setIssueType] = useState<IssueType>("bug")
  const [issueContent, setIssueContent] = useState("")
  const [issueFiles, setIssueFiles] = useState<File[]>([])
  const [submittingIssue, setSubmittingIssue] = useState(false)
  const [issueToast, setIssueToast] = useState<string | null>(null)

  const copyShareUrl = async (item: ShareItem) => {
    try {
      await navigator.clipboard.writeText(item.url)
    } catch {
      // ignore
    }
    setCopiedId(item.id)
    window.setTimeout(() => setCopiedId((cur) => (cur === item.id ? null : cur)), 1600)
  }

  const handleDeleteShare = async (id: string) => {
    setDeletingShareId(id)
    try {
      await deleteShare(id)
      await onRefreshShares()
    } finally {
      setDeletingShareId(null)
    }
  }

  const handleSubmitIssue = async (e: FormEvent) => {
    e.preventDefault()
    if (!issueTitle.trim() || !issueContent.trim()) return
    setSubmittingIssue(true)
    setIssueToast(null)
    try {
      await createIssue({
        title: issueTitle,
        type: issueType,
        content: issueContent,
        files: issueFiles,
      })
      setIssueTitle("")
      setIssueContent("")
      setIssueFiles([])
      await onRefreshIssues()
      setIssueToast(t("Feedback submitted to Hub board.", "反馈已提交至 Hub 问题看板。"))
    } finally {
      setSubmittingIssue(false)
    }
  }

  const statusMeta: Record<IssueStatus, { zh: string; en: string; cls: string }> = {
    pending: { zh: "待审批", en: "Pending", cls: "bg-amber-50 text-amber-700" },
    preparing: { zh: "准备完成", en: "Preparing", cls: "bg-blue-50 text-[#1c57e8]" },
    done: { zh: "已完成", en: "Done", cls: "bg-emerald-50 text-emerald-700" },
    noplan: { zh: "暂时无计划", en: "No Plan", cls: "bg-[#f4f4f5] text-[#71717a]" },
  }

  const typeMeta: Record<IssueType, { zh: string; en: string }> = {
    bug: { zh: "功能异常", en: "Bug" },
    feature: { zh: "功能建议", en: "Feature" },
    billing: { zh: "计费与余额", en: "Billing" },
    other: { zh: "其他", en: "Other" },
  }

  const totalViews = shares.reduce((acc, s) => acc + s.views, 0)

  return (
    <div className="space-y-5">
      {/* 顶部分段滑动开关：我的分享 / 问题反馈 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-full bg-white p-1 shadow-[0_4px_14px_-8px_rgba(24,24,27,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "shares", label: t(`Shares (${shares.length})`, `我的分享 (${shares.length})`), icon: Share2 },
              { id: "feedback", label: t(`Feedback (${issues.length})`, `问题反馈 (${issues.length})`), icon: MessageSquarePlus },
            ] as const
          ).map((item) => {
            const active = subTab === item.id
            const Icon = item.icon
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setSubTab(item.id)}
                className={`relative inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] font-semibold transition-colors ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="community-subtab-pill"
                    transition={{ type: "spring", stiffness: 420, damping: 32 }}
                    className="absolute inset-0 rounded-full bg-[#141416]"
                  />
                )}
                <Icon className="relative z-10 h-3.5 w-3.5" />
                <span className="relative z-10">{item.label}</span>
              </button>
            )
          })}
        </div>

        {subTab === "shares" && (
          <span className="text-[12px] text-[#71717a]">
            {t(
              `${shares.length} links · ${totalViews} views · Created from Vantaloom client`,
              `共 ${shares.length} 条分享 · 累计 ${totalViews} 次浏览（在 Vantaloom 客户端会话内发起）`,
            )}
          </span>
        )}
      </div>

      <AnimatePresence mode="wait" initial={false}>
        {subTab === "shares" ? (
          <motion.div
            key="shares-panel"
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.22, ease: EASE_GALLERY }}
            className="overflow-hidden rounded-[22px] border border-black/[0.06] bg-white shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)]"
          >
            {shares.length === 0 ? (
              <div className="px-6 py-14 text-center text-[13px] text-[#71717a]">
                {t(
                  "No shared conversations yet. Use Share inside Vantaloom desktop or mobile to publish one.",
                  "暂无会话分享。在 Vantaloom 桌面端或手机端会话右上角点击「分享」即可生成公开只读链接。",
                )}
              </div>
            ) : (
              <div className="divide-y divide-black/[0.05]">
                {shares.map((item) => (
                  <div
                    key={item.id}
                    className="flex flex-col justify-between gap-3 px-5 py-4 transition hover:bg-[#fafafa] sm:flex-row sm:items-center"
                  >
                    <div className="min-w-0">
                      <a
                        href={item.url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex max-w-full items-center gap-1.5 text-[14px] font-semibold text-[#141416] hover:text-[#1c57e8]"
                      >
                        <span className="truncate">{item.title}</span>
                        <ExternalLink className="h-3.5 w-3.5 shrink-0 opacity-60" />
                      </a>
                      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[#71717a]">
                        <span>
                          {item.convCount} {t("conv", "会话")} · {item.rounds} {t("rounds", "轮次")}
                        </span>
                        <span className="font-mono">{formatBytes(item.size)}</span>
                        <span>
                          {item.views} {t("views", "次浏览")}
                        </span>
                        <span>{formatRelativeTime(item.createdAt, locale)}</span>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-2">
                      <button
                        type="button"
                        onClick={() => void copyShareUrl(item)}
                        className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-medium text-[#141416] transition hover:border-black/25"
                      >
                        {copiedId === item.id ? (
                          <Check className="h-3.5 w-3.5 text-emerald-600" />
                        ) : (
                          <Copy className="h-3.5 w-3.5" />
                        )}
                        <span>{copiedId === item.id ? t("Copied", "已复制") : t("Copy Link", "复制链接")}</span>
                      </button>
                      <button
                        type="button"
                        disabled={deletingShareId === item.id}
                        onClick={() => void handleDeleteShare(item.id)}
                        aria-label={t("Revoke share", "删除分享")}
                        className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-black/[0.08] bg-white text-[#71717a] transition hover:border-red-200 hover:bg-red-50 hover:text-red-600 disabled:opacity-45"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </motion.div>
        ) : (
          <motion.div
            key="feedback-panel"
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.22, ease: EASE_GALLERY }}
            className="grid grid-cols-1 gap-5 xl:grid-cols-12"
          >
            {/* 左侧：提交反馈表单 */}
            <form
              onSubmit={handleSubmitIssue}
              className="space-y-3.5 rounded-[22px] border border-black/[0.06] bg-white p-5 shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)] xl:col-span-5"
            >
              <h3 className="text-[15px] font-semibold text-[#141416]">
                {t("Submit Feedback", "提交问题或建议")}
              </h3>

              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#3f3f46]">
                  {t("Title", "标题")}
                </label>
                <input
                  type="text"
                  maxLength={120}
                  required
                  value={issueTitle}
                  onChange={(e) => setIssueTitle(e.target.value)}
                  placeholder={t("Short summary (max 120 chars)", "一句话概括问题或需求（最多 120 字）")}
                  className="h-10 w-full rounded-[11px] border border-black/[0.1] bg-[#fafafa] px-3 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>

              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#3f3f46]">
                  {t("Category", "类型")}
                </label>
                <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
                  {(["bug", "feature", "billing", "other"] as const).map((tp) => {
                    const active = issueType === tp
                    return (
                      <button
                        key={tp}
                        type="button"
                        onClick={() => setIssueType(tp)}
                        className={`rounded-[9px] border px-2.5 py-1.5 text-[12px] font-medium transition ${
                          active
                            ? "border-[#141416] bg-[#141416] text-white"
                            : "border-black/[0.08] bg-[#fafafa] text-[#52525b] hover:border-black/20"
                        }`}
                      >
                        {locale === "zh" ? typeMeta[tp].zh : typeMeta[tp].en}
                      </button>
                    )
                  })}
                </div>
              </div>

              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#3f3f46]">
                  {t("Details", "详细说明")}
                </label>
                <textarea
                  rows={4}
                  required
                  value={issueContent}
                  onChange={(e) => setIssueContent(e.target.value)}
                  placeholder={t(
                    "Describe reproduction steps, expected behavior, or feature scenario...",
                    "描述复现步骤、当前客户端版本，或期望的使用场景...",
                  )}
                  className="w-full resize-none rounded-[11px] border border-black/[0.1] bg-[#fafafa] p-3 text-[13px] leading-[1.6] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>

              <div>
                <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-black/[0.1] bg-[#fafafa] px-3 py-1.5 text-[12px] font-medium text-[#3f3f46] transition hover:border-black/25 hover:bg-white">
                  <ImagePlus className="h-3.5 w-3.5" />
                  <span>{t("Attach screenshots (max 10)", "附带截图（最多 10 张）")}</span>
                  <input
                    type="file"
                    accept="image/*"
                    multiple
                    className="hidden"
                    onChange={(e) => {
                      const picked = Array.from(e.target.files ?? [])
                      if (picked.length > 0) {
                        setIssueFiles((prev) => [...prev, ...picked].slice(0, 10))
                      }
                    }}
                  />
                </label>
                {issueFiles.length > 0 && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {issueFiles.map((f, idx) => (
                      <span
                        key={`${f.name}-${idx}`}
                        className="inline-flex items-center gap-1 rounded-full bg-[#f4f4f5] px-2.5 py-0.5 text-[11px] text-[#3f3f46]"
                      >
                        <span className="max-w-[140px] truncate">{f.name}</span>
                        <button
                          type="button"
                          onClick={() => setIssueFiles((prev) => prev.filter((_, i) => i !== idx))}
                        >
                          <X className="h-3 w-3" />
                        </button>
                      </span>
                    ))}
                  </div>
                )}
              </div>

              {issueToast && <p className="text-[12px] font-medium text-emerald-700">{issueToast}</p>}

              <button
                type="submit"
                disabled={submittingIssue}
                className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-[11px] bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
              >
                <Send className="h-3.5 w-3.5" />
                <span>{submittingIssue ? t("Submitting...", "正在提交...") : t("Submit Feedback", "提交反馈")}</span>
              </button>
            </form>

            {/* 右侧：历史反馈列表 */}
            <div className="space-y-3 xl:col-span-7">
              {issues.length === 0 ? (
                <div className="rounded-[22px] border border-black/[0.06] bg-white px-6 py-14 text-center text-[13px] text-[#71717a]">
                  {t("No feedback submitted yet.", "还没有提交过问题反馈。")}
                </div>
              ) : (
                issues.map((iss) => {
                  const st = statusMeta[iss.status] ?? statusMeta.pending
                  const tp = typeMeta[iss.type] ?? typeMeta.other
                  return (
                    <div
                      key={iss.id}
                      className="rounded-[20px] border border-black/[0.06] bg-white p-4 shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-2">
                        <h4 className="text-[14.5px] font-semibold text-[#141416]">{iss.title}</h4>
                        <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${st.cls}`}>
                          {locale === "zh" ? st.zh : st.en}
                        </span>
                      </div>
                      <p className="mt-2 text-[13px] leading-[1.65] text-[#52525b]">{iss.content}</p>
                      <div className="mt-3 flex flex-wrap items-center gap-2 text-[11.5px] text-[#8e8e94]">
                        <span className="rounded bg-[#f4f4f5] px-2 py-0.5 font-medium text-[#52525b]">
                          {locale === "zh" ? tp.zh : tp.en}
                        </span>
                        <span className="font-mono">{iss.id}</span>
                        <span>{formatRelativeTime(iss.createdAt, locale)}</span>
                        {iss.images && iss.images.length > 0 && (
                          <span>
                            · {iss.images.length} {t("images", "张附图")}
                          </span>
                        )}
                      </div>
                    </div>
                  )
                })
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
