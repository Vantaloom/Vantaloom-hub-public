import { useState, type FormEvent } from "react"
import { ImagePlus, MessageSquarePlus, Send, X } from "lucide-react"

import { useLocale } from "../../i18n/LocaleContext"
import {
  createIssue,
  formatRelativeTime,
  type IssueItem,
  type IssueStatus,
  type IssueType,
} from "../../lib/hubApi"

export function HubCommunityView({
  issues,
  onRefreshIssues,
}: {
  issues: IssueItem[]
  onRefreshIssues: () => Promise<void>
}) {
  const { locale, t } = useLocale()
  const [issueTitle, setIssueTitle] = useState("")
  const [issueType, setIssueType] = useState<IssueType>("bug")
  const [issueContent, setIssueContent] = useState("")
  const [issueFiles, setIssueFiles] = useState<File[]>([])
  const [submittingIssue, setSubmittingIssue] = useState(false)
  const [issueToast, setIssueToast] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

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
      setIssueToast({ tone: "ok", text: t("Feedback submitted to Hub board.", "反馈已提交至 Hub 问题看板。") })
    } catch (err) {
      await onRefreshIssues().catch(() => {})
      setIssueToast({
        tone: "err",
        text: err instanceof Error ? err.message : t("Submit failed", "提交失败，请重试"),
      })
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-white px-3.5 py-1.5 text-[12.5px] font-semibold text-[#141416] shadow-xs ring-1 ring-black/[0.06]">
          <MessageSquarePlus className="h-3.5 w-3.5 text-[#e85d2a]" />
          <span>{t(`Community & Issue Feedback (${issues.length})`, `问题反馈与建议 (${issues.length})`)}</span>
        </span>
        <span className="text-[12px] text-[#71717a]">
          {t(
            "Install official.community in Vantaloom Market to submit feedback directly inside the app.",
            "在 Vantaloom 插件市场安装「社区与反馈 (official.community)」后也可在端内直接提交与追踪。",
          )}
        </span>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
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
                      aria-label={t("Remove attachment", "移除附件")}
                    >
                      <X className="h-3 w-3" />
                    </button>
                  </span>
                ))}
              </div>
            )}
          </div>

          {issueToast && (
            <p className={`text-[12px] font-medium ${issueToast.tone === "ok" ? "text-emerald-700" : "text-red-600"}`}>
              {issueToast.text}
            </p>
          )}

          <button
            type="submit"
            disabled={submittingIssue}
            className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-[11px] bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
          >
            <Send className="h-3.5 w-3.5" />
            <span>{submittingIssue ? t("Submitting...", "正在提交...") : t("Submit Feedback", "提交反馈")}</span>
          </button>
        </form>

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
      </div>
    </div>
  )
}
