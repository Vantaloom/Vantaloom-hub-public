import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import { CreditCard, Gift, Sparkles } from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { HubUsageAnalytics } from "./HubUsageAnalytics"
import { useLocale } from "../../i18n/LocaleContext"
import {
  formatRelativeTime,
  formatSafeDate,
  microToUsd,
  redeemCode,
  type OfficialCatalog,
} from "../../lib/hubApi"

export { HubCommunityView } from "./HubFeedbackView"

function ProgressMeter({
  used,
  limit,
  tone = "vermilion",
}: {
  used: number
  limit: number
  tone?: "blue" | "ink" | "vermilion"
}) {
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-black/[0.06]">
      <motion.div
        initial={{ width: 0 }}
        animate={{ width: `${pct}%` }}
        transition={{ duration: 0.45, ease: EASE_GALLERY }}
        className={`h-full rounded-full ${tone === "ink" ? "bg-[#1f7a4c]" : "bg-[#e85d2a]"}`}
      />
    </div>
  )
}

export function HubBillingView({
  catalog,
  onRefreshCatalog,
}: {
  catalog: OfficialCatalog | null
  onRefreshCatalog: () => Promise<void>
}) {
  const { locale, t } = useLocale()
  const [viewMode, setViewMode] = useState<"usage" | "plans">("usage")
  const [codeInput, setCodeInput] = useState("")
  const [redeeming, setRedeeming] = useState(false)
  const [redeemFeedback, setRedeemFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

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
    if (proto === "openai-v1" || proto === "openai-chat") return "OpenAI Chat"
    return proto
  }

  return (
    <div className="space-y-4">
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
            <HubUsageAnalytics catalogModels={catalog?.models} />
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
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
              <div className="rounded-[22px] border border-black/[0.06] bg-white p-5 shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)] xl:col-span-7">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-[#e85d2a]/10 px-2.5 py-0.5 text-[11px] font-semibold text-[#e85d2a]">
                      <Sparkles className="h-3 w-3" />
                      <span>{t("VMH Official Plugin (official.vmh)", "VMH 官方聚合网关插件")}</span>
                    </span>
                    <h3 className="mt-2 text-[20px] font-semibold tracking-[-0.02em] text-[#141416]">
                      {sub?.active && sub.plan
                        ? sub.plan.name
                        : t("No Active Subscription", "尚未开通官方渠道套餐")}
                    </h3>
                  </div>
                  {sub?.expiresAt && (
                    <span className="rounded-full border border-black/[0.07] bg-[#fafafa] px-3 py-1 font-mono text-[11.5px] text-[#52525b]">
                      {t("Expires", "到期")} {formatSafeDate(sub.expiresAt, locale)}
                    </span>
                  )}
                </div>

                {sub?.active && sub.window5h && sub.window7d ? (
                  <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
                    <div className="rounded-[15px] border border-black/[0.06] bg-[#fafafa] p-3.5">
                      <div className="mb-1.5 flex items-center justify-between text-[12px]">
                        <span className="font-semibold text-[#141416]">{t("5-Hour Window", "5 小时滚动额度")}</span>
                        <span className="font-mono text-[11px] text-[#71717a]">
                          {sub.window5h.resetsAt
                            ? `${t("Resets", "重置")} ${formatRelativeTime(sub.window5h.resetsAt, locale)}`
                            : t("Starts on next call", "下次调用时计时")}
                        </span>
                      </div>
                      <ProgressMeter used={sub.window5h.usedMicro} limit={sub.window5h.limitMicro} tone="blue" />
                      <div className="mt-2 flex items-center justify-between font-mono text-[11.5px] text-[#52525b]">
                        <span>{t("Used", "已用")} {microToUsd(sub.window5h.usedMicro)}</span>
                        <span className="font-semibold text-[#141416]">
                          {t("Left", "剩余")} {microToUsd(sub.window5h.remainingMicro)} / {microToUsd(sub.window5h.limitMicro)}
                        </span>
                      </div>
                    </div>

                    <div className="rounded-[15px] border border-black/[0.06] bg-[#fafafa] p-3.5">
                      <div className="mb-1.5 flex items-center justify-between text-[12px]">
                        <span className="font-semibold text-[#141416]">{t("7-Day Window", "7 天周期额度")}</span>
                        <span className="font-mono text-[11px] text-[#71717a]">
                          {sub.window7d.resetsAt
                            ? `${t("Resets", "重置")} ${formatRelativeTime(sub.window7d.resetsAt, locale)}`
                            : t("Starts on next call", "下次调用时计时")}
                        </span>
                      </div>
                      <ProgressMeter used={sub.window7d.usedMicro} limit={sub.window7d.limitMicro} tone="ink" />
                      <div className="mt-2 flex items-center justify-between font-mono text-[11.5px] text-[#52525b]">
                        <span>{t("Used", "已用")} {microToUsd(sub.window7d.usedMicro)}</span>
                        <span className="font-semibold text-[#141416]">
                          {t("Left", "剩余")} {microToUsd(sub.window7d.remainingMicro)} / {microToUsd(sub.window7d.limitMicro)}
                        </span>
                      </div>
                    </div>
                  </div>
                ) : (
                  <p className="mt-3 text-[13px] leading-[1.65] text-[#71717a]">
                    {t(
                      "Redeem a plan code on the right and install official.vmh in Vantaloom Market to inject VMH Models, JEV, and Search.",
                      "在右侧核销套餐码并在 Vantaloom 插件市场安装「VMH 官方聚合服务 (official.vmh)」，即可动态挂载 VMH 模型、JEV 判据与联网搜索。",
                    )}
                  </p>
                )}
              </div>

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
                      <p className={`text-[12px] font-medium ${redeemFeedback.tone === "ok" ? "text-emerald-700" : "text-red-600"}`}>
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
                            <p className="font-mono text-[13px] font-semibold text-[#141416]">{microToUsd(plan.quota5hMicro)}</p>
                          </div>
                          <div>
                            <p className="text-[10.5px] text-[#8e8e94]">7d</p>
                            <p className="font-mono text-[13px] font-semibold text-[#141416]">{microToUsd(plan.quota7dMicro)}</p>
                          </div>
                          <div>
                            <p className="text-[10.5px] text-[#8e8e94]">{t("Duration", "周期")}</p>
                            <p className="font-mono text-[13px] font-semibold text-[#141416]">
                              {plan.cycleDays > 0 ? `${plan.cycleDays}d` : "—"}
                            </p>
                          </div>
                        </div>
                      </div>
                    )
                  })}
                </div>
              </div>
            )}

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
