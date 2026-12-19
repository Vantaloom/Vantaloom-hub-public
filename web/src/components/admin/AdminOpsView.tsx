import { Fragment, useCallback, useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Activity,
  ArrowRight,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Copy,
  Cpu,
  Globe,
  Image as ImageIcon,
  MessageSquare,
  Paperclip,
  Search,
  Server,
  Trash2,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PRISM_SPRING_PRESS,
  PrismCard,
  PrismConfirmDialog,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { formatRelativeTime } from "../../lib/hubApi"
import {
  deleteAdminIssue,
  fetchAdminIssues,
  fetchAdminTelemetry,
  fetchAdminTelemetryById,
  patchAdminIssue,
  type AdminIssueItem,
  type AdminIssueStatus,
  type TelemetryReport,
} from "../../lib/adminApi"

type SubTab = "issues" | "telemetry"
const PAGE_SIZE = 15

function fmtShortTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "—"
  const mo = String(d.getMonth() + 1).padStart(2, "0")
  const da = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  return `${mo}-${da} ${hh}:${mi}`
}

export function AdminOpsView({
  refreshKey,
  drilledReport,
  onChangeDrilledReport,
}: {
  refreshKey: number
  drilledReport: TelemetryReport | null
  onChangeDrilledReport: (report: TelemetryReport | null) => void
}) {
  const { locale, t } = useLocale()
  const [subTab, setSubTab] = useState<SubTab>("issues")

  // Issues
  const [issues, setIssues] = useState<AdminIssueItem[]>([])
  const [statusFilter, setStatusFilter] = useState<"all" | AdminIssueStatus>("all")
  const [typeFilter, setTypeFilter] = useState<"all" | "bug" | "feature" | "billing" | "other">("all")
  const [issueQuery, setIssueQuery] = useState("")
  const [expandedIssueId, setExpandedIssueId] = useState<string | null>(null)
  const [pendingDeleteIssue, setPendingDeleteIssue] = useState<AdminIssueItem | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)

  // Telemetry (Level 1 narrow table + inline expand + Level 2 drill-down!)
  const [reports, setReports] = useState<TelemetryReport[]>([])
  const [telKindFilter, setTelKindFilter] = useState("ALL")
  const [telGroupFilter, setTelGroupFilter] = useState<"all" | "5xx" | "429" | "net">("all")
  const [telQuery, setTelQuery] = useState("")
  const [telPage, setTelPage] = useState(1)
  const [expandedTelId, setExpandedTelId] = useState<string | null>(null)
  const [drillingId, setDrillingId] = useState<string | null>(null)
  const [copiedKey, setCopiedKey] = useState<string | null>(null)

  const loadAll = useCallback(async () => {
    const [iss, tel] = await Promise.all([
      fetchAdminIssues(),
      fetchAdminTelemetry({ limit: 200 }),
    ])
    setIssues(iss)
    setReports(tel.reports)
  }, [])

  useEffect(() => {
    void loadAll()
  }, [loadAll, refreshKey])

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore
    }
    setCopiedKey(key)
    window.setTimeout(() => setCopiedKey((cur) => (cur === key ? null : cur)), 1500)
  }

  const statusMeta: Record<AdminIssueStatus, { label: string; color: string }> = {
    pending: { label: t("Pending", "待处理"), color: VTL_PALETTE.amber },
    preparing: { label: t("Preparing", "排期中"), color: VTL_PALETTE.cobalt },
    done: { label: t("Done", "已完成"), color: VTL_PALETTE.emerald },
    noplan: { label: t("No Plan", "暂不计划"), color: "#71717a" },
  }

  const filteredIssues = useMemo(() => {
    const q = issueQuery.trim().toLowerCase()
    return issues.filter((i) => {
      if (statusFilter !== "all" && i.status !== statusFilter) return false
      if (typeFilter !== "all" && i.type !== typeFilter) return false
      if (!q) return true
      return (
        i.title.toLowerCase().includes(q) ||
        i.submitterName.toLowerCase().includes(q) ||
        i.content.toLowerCase().includes(q)
      )
    })
  }, [issues, statusFilter, typeFilter, issueQuery])

  const distinctErrorKinds = useMemo(
    () => Array.from(new Set(reports.map((r) => r.errorKind))).sort(),
    [reports],
  )

  const filteredReports = useMemo(() => {
    const q = telQuery.trim().toLowerCase()
    return reports.filter((r) => {
      if (telKindFilter !== "ALL" && r.errorKind !== telKindFilter) return false
      if (telGroupFilter === "5xx" && r.statusCode < 500) return false
      if (telGroupFilter === "429" && r.statusCode !== 429) return false
      if (telGroupFilter === "net" && r.statusCode !== 0 && !r.errorKind.includes("tunnel")) return false
      if (!q) return true
      return (
        r.id.toLowerCase().includes(q) ||
        r.deviceId.toLowerCase().includes(q) ||
        r.providerName.toLowerCase().includes(q) ||
        r.providerHost.toLowerCase().includes(q) ||
        r.message.toLowerCase().includes(q)
      )
    })
  }, [reports, telKindFilter, telGroupFilter, telQuery])

  const telTotalPages = Math.max(1, Math.ceil(filteredReports.length / PAGE_SIZE))
  const safeTelPage = Math.min(telPage, telTotalPages)
  const pagedReports = useMemo(
    () => filteredReports.slice((safeTelPage - 1) * PAGE_SIZE, safeTelPage * PAGE_SIZE),
    [filteredReports, safeTelPage],
  )

  useEffect(() => {
    setTelPage(1)
    setExpandedTelId(null)
  }, [telKindFilter, telGroupFilter, telQuery])

  const handleStatusChange = async (id: string, nextStatus: AdminIssueStatus) => {
    await patchAdminIssue(id, { status: nextStatus })
    await loadAll()
  }

  const handleDrillReport = async (r: TelemetryReport) => {
    setDrillingId(r.id)
    try {
      const full = await fetchAdminTelemetryById(r.id)
      onChangeDrilledReport(full)
    } finally {
      setDrillingId(null)
    }
  }

  // ══════════════════════════════════════════════════════════════════════════
  // LEVEL 2: DRILLED-IN TELEMETRY DIAGNOSTIC DETAIL WORKSPACE
  // (Top high-contrast "← 返回诊断列表" header bar is rendered by AccountPage!)
  // ══════════════════════════════════════════════════════════════════════════
  if (drilledReport) {
    const netEntries = Object.entries(drilledReport.network ?? {})
    const summaryText = [
      `Report: ${drilledReport.id}`,
      `Device: ${drilledReport.deviceId} (${drilledReport.os}/${drilledReport.arch}, v${drilledReport.appVersion})`,
      `Provider: ${drilledReport.providerName} (${drilledReport.providerHost})`,
      `Status: ${drilledReport.statusCode > 0 ? `HTTP ${drilledReport.statusCode}` : "Network/Client"} / ${drilledReport.errorKind}`,
      `Fallback: ${drilledReport.fallbackPath || "—"}`,
      `Message: ${drilledReport.message}`,
    ].join("\n")

    return (
      <motion.div
        key={`tel-drill-${drilledReport.id}`}
        initial={{ opacity: 0, x: 12 }}
        animate={{ opacity: 1, x: 0 }}
        exit={{ opacity: 0, x: -8 }}
        transition={{ duration: 0.2, ease: EASE_GALLERY }}
        className="space-y-4"
      >
        {/* 1. 顶部 4 格核心诊断卡片 */}
        <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
          <PrismCard className="p-4">
            <p className="text-[11px] font-semibold text-[#8e8e94]">{t("Status & Error Kind", "状态码与错误类型")}</p>
            <p className="mt-1.5 font-mono text-[18px] font-bold text-rose-600">
              {drilledReport.statusCode > 0 ? `HTTP ${drilledReport.statusCode}` : t("Network", "网络层")}
            </p>
            <p className="mt-1 truncate font-mono text-[11.5px] text-[#52525b]">{drilledReport.errorKind}</p>
          </PrismCard>

          <PrismCard className="p-4">
            <p className="flex items-center gap-1 text-[11px] font-semibold text-[#8e8e94]">
              <Server className="h-3 w-3 text-[#1c57e8]" />
              <span>{t("Provider & Host", "上游与目标主机")}</span>
            </p>
            <p className="mt-1.5 truncate text-[15px] font-bold text-[#141416]">{drilledReport.providerName}</p>
            <p className="mt-1 truncate font-mono text-[11.5px] text-[#71717a]">{drilledReport.providerHost}</p>
          </PrismCard>

          <PrismCard className="p-4">
            <p className="flex items-center gap-1 text-[11px] font-semibold text-[#8e8e94]">
              <Cpu className="h-3 w-3 text-[#1f7a4c]" />
              <span>{t("Client Runtime", "客户端运行环境")}</span>
            </p>
            <p className="mt-1.5 font-mono text-[15px] font-bold text-[#141416]">v{drilledReport.appVersion}</p>
            <p className="mt-1 truncate font-mono text-[11.5px] text-[#71717a]">
              {drilledReport.os}/{drilledReport.arch} · {drilledReport.numCpu} CPU · {drilledReport.goVersion}
            </p>
          </PrismCard>

          <PrismCard className="p-4">
            <p className="flex items-center gap-1 text-[11px] font-semibold text-[#8e8e94]">
              <Globe className="h-3 w-3 text-[#7c3aed]" />
              <span>{t("Origin & Time", "来源网段与时间")}</span>
            </p>
            <p className="mt-1.5 font-mono text-[14.5px] font-bold text-[#141416]">
              {drilledReport.clientIpCoarse || "—"}
            </p>
            <p className="mt-1 truncate font-mono text-[11.5px] text-[#71717a]">
              {drilledReport.tz} · {fmtShortTime(drilledReport.receivedAt)}
            </p>
          </PrismCard>
        </div>

        {/* 2. 完整错误上下文与回退链路 */}
        <PrismCard className="p-5">
          <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
            <h3 className="text-[14px] font-semibold text-[#141416]">
              {t("Error Context & Fallback Path", "报错详情与回退路径")}
            </h3>
            <button
              type="button"
              onClick={() => void copyText("tel-summary", summaryText)}
              className="inline-flex h-8 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
            >
              {copiedKey === "tel-summary" ? <Check className="h-3.5 w-3.5 text-[#1f7a4c]" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copiedKey === "tel-summary" ? t("Copied Summary", "已复制摘要") : t("Copy Summary", "复制排查摘要")}</span>
            </button>
          </div>

          <div className="rounded-[16px] border border-rose-200/70 bg-rose-50/75 p-4">
            <p className="font-mono text-[13px] leading-[1.65] text-rose-950">{drilledReport.message}</p>
          </div>

          <div className="mt-3.5 grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div className="rounded-[14px] bg-[#fafafa] px-3.5 py-2.5">
              <p className="text-[11px] text-[#8e8e94]">{t("Device ID", "设备 ID")}</p>
              <p className="mt-0.5 font-mono text-[12.5px] font-semibold text-[#141416]">{drilledReport.deviceId}</p>
            </div>
            <div className="rounded-[14px] bg-[#fafafa] px-3.5 py-2.5">
              <p className="text-[11px] text-[#8e8e94]">{t("Fallback Path", "回退路径")}</p>
              <p className="mt-0.5 font-mono text-[12.5px] font-semibold text-[#e85d2a]">
                {drilledReport.fallbackPath || "—"}
              </p>
            </div>
            <div className="rounded-[14px] bg-[#fafafa] px-3.5 py-2.5">
              <p className="text-[11px] text-[#8e8e94]">{t("Occurred / Received", "触发 / 上报时间")}</p>
              <p className="mt-0.5 font-mono text-[12px] text-[#52525b]">
                {fmtShortTime(drilledReport.occurredAt)} → {fmtShortTime(drilledReport.receivedAt)}
              </p>
            </div>
          </div>
        </PrismCard>

        {/* 3. 网络探测指标 + 原始 JSON 快照 */}
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <PrismCard className="p-5 lg:col-span-5">
            <h3 className="text-[14px] font-semibold text-[#141416]">
              {t("Network Probe Metrics", "网络探测指标")}
            </h3>
            {netEntries.length === 0 ? (
              <p className="mt-3 text-[12.5px] text-[#8e8e94]">{t("No network fields reported.", "未附带网络探测字段。")}</p>
            ) : (
              <div className="mt-3 grid grid-cols-2 gap-2.5">
                {netEntries.map(([k, v]) => (
                  <div key={k} className="rounded-[12px] bg-[#fafafa] px-3 py-2.5">
                    <p className="font-mono text-[11px] text-[#8e8e94]">{k}</p>
                    <p className="mt-0.5 truncate font-mono text-[13.5px] font-bold text-[#141416]">
                      {typeof v === "object" ? JSON.stringify(v) : String(v)}
                    </p>
                  </div>
                ))}
              </div>
            )}
          </PrismCard>

          <PrismCard className="p-5 lg:col-span-7">
            <div className="mb-3 flex items-center justify-between gap-2">
              <h3 className="text-[14px] font-semibold text-[#141416]">
                {t("Raw Telemetry Payload", "完整原始上报 JSON")}
              </h3>
              <button
                type="button"
                onClick={() => void copyText("tel-json", JSON.stringify(drilledReport, null, 2))}
                className="inline-flex h-7.5 items-center gap-1 rounded-full bg-[#f4f5f7] px-2.5 text-[11.5px] font-semibold text-[#141416]"
              >
                {copiedKey === "tel-json" ? <Check className="h-3 w-3 text-[#1f7a4c]" /> : <Copy className="h-3 w-3" />}
                <span>{copiedKey === "tel-json" ? t("Copied", "已复制") : "JSON"}</span>
              </button>
            </div>
            <pre className="no-scrollbar max-h-[260px] overflow-auto rounded-[14px] bg-[#141416] p-4 font-mono text-[11.5px] leading-[1.6] text-[#e4e4e7]">
              {JSON.stringify(drilledReport, null, 2)}
            </pre>
          </PrismCard>
        </div>
      </motion.div>
    )
  }

  // ══════════════════════════════════════════════════════════════════════════
  // LEVEL 1: ISSUES TABLE & TELEMETRY TABLE (Click row -> inline expand -> drill down)
  // ══════════════════════════════════════════════════════════════════════════
  const renderTelemetryInlineDrawer = (r: TelemetryReport) => (
    <div className="flex flex-col gap-3 bg-[#fafafa] px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center lg:justify-between">
      <div className="min-w-0 flex-1 space-y-1.5 text-[12px]">
        <p className="font-mono text-[#141416]">{r.message}</p>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-[11.5px] text-[#71717a]">
          <span>ID: {r.id}</span>
          <span>IP: {r.clientIpCoarse || "—"}</span>
          <span>{r.fallbackPath ? `${t("Fallback", "回退")}: ${r.fallbackPath}` : ""}</span>
          <span>
            {r.numCpu} CPU · {r.goVersion} · {r.locale}
          </span>
        </div>
      </div>

      <motion.button
        type="button"
        whileTap={{ scale: 0.96 }}
        transition={PRISM_SPRING_PRESS}
        disabled={drillingId === r.id}
        onClick={() => void handleDrillReport(r)}
        className="inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#27272a] disabled:opacity-45"
      >
        <span>{drillingId === r.id ? "..." : t("Inspect Full Report", "下钻查看完整诊断")}</span>
        <ArrowRight className="h-3.5 w-3.5" />
      </motion.button>
    </div>
  )

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="no-scrollbar inline-flex max-w-full overflow-x-auto rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              {
                id: "issues" as const,
                label: t("Issues Board", "问题工单"),
                icon: MessageSquare,
                count: issues.filter((i) => i.status === "pending").length,
              },
              {
                id: "telemetry" as const,
                label: t("Client Telemetry", "客户端诊断遥测"),
                icon: Activity,
                count: reports.length,
              },
            ] as const
          ).map(({ id, label, icon: Icon, count }) => {
            const active = subTab === id
            return (
              <button
                key={id}
                type="button"
                onClick={() => setSubTab(id)}
                className={`relative inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3.5 py-1.5 text-[12.5px] font-semibold transition ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="admin-ops-subtab"
                    transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                    className="absolute inset-0 rounded-full bg-[#d97706]"
                  />
                )}
                <Icon className="relative z-10 h-3.5 w-3.5" />
                <span className="relative z-10">{label}</span>
                <span
                  className={`relative z-10 rounded-full px-1.5 font-mono text-[10.5px] ${
                    active ? "bg-white/20 text-white" : "bg-black/[0.06] text-[#71717a]"
                  }`}
                >
                  {count}
                </span>
              </button>
            )
          })}
        </div>
      </div>

      <AnimatePresence mode="wait">
        {/* ── 1. 问题工单紧凑窄行表（点击行内展开详情与附件） ── */}
        {subTab === "issues" && (
          <motion.div
            key="ops-issues"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <PrismSelect
                  value={statusFilter}
                  onChange={(v) => setStatusFilter(v as typeof statusFilter)}
                  options={[
                    { value: "all", label: `${t("All statuses", "全部状态")} (${issues.length})` },
                    { value: "pending", label: statusMeta.pending.label, dotColor: statusMeta.pending.color },
                    { value: "preparing", label: statusMeta.preparing.label, dotColor: statusMeta.preparing.color },
                    { value: "done", label: statusMeta.done.label, dotColor: statusMeta.done.color },
                    { value: "noplan", label: statusMeta.noplan.label, dotColor: statusMeta.noplan.color },
                  ]}
                />
                <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
                  {(
                    [
                      { id: "all", label: t("All", "全部") },
                      { id: "bug", label: "Bug" },
                      { id: "feature", label: t("Feature", "需求") },
                      { id: "billing", label: t("Billing", "计费") },
                      { id: "other", label: t("Other", "其他") },
                    ] as const
                  ).map((tp) => (
                    <button
                      key={tp.id}
                      type="button"
                      onClick={() => setTypeFilter(tp.id)}
                      className={`rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition ${
                        typeFilter === tp.id
                          ? "bg-[#f4f4f5] text-[#141416]"
                          : "text-[#71717a] hover:text-[#141416]"
                      }`}
                    >
                      {tp.label}
                    </button>
                  ))}
                </div>
              </div>

              <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[230px] sm:flex-none">
                <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
                <input
                  value={issueQuery}
                  onChange={(e) => setIssueQuery(e.target.value)}
                  placeholder={t("Search title or submitter...", "搜索工单标题或提交者...")}
                  className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                />
              </label>
            </div>

            <PrismCard className="divide-y divide-black/[0.05] overflow-hidden">
              {filteredIssues.length === 0 ? (
                <div className="px-5 py-12 text-center text-[13px] text-[#8e8e94]">
                  {t("No issues match filter.", "当前筛选下暂无工单。")}
                </div>
              ) : (
                filteredIssues.map((item) => {
                  const expanded = expandedIssueId === item.id
                  return (
                    <div key={item.id}>
                      <div className="flex flex-col justify-between gap-2.5 px-4 py-3 sm:flex-row sm:items-center sm:px-5">
                        <button
                          type="button"
                          onClick={() => setExpandedIssueId(expanded ? null : item.id)}
                          className="flex min-w-0 flex-1 items-start gap-2.5 text-left"
                        >
                          <ChevronDown
                            className={`mt-1 h-3.5 w-3.5 shrink-0 text-[#8e8e94] transition-transform ${
                              expanded ? "rotate-180 text-[#141416]" : ""
                            }`}
                          />
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span
                                className={`rounded-full px-2 py-0.2 text-[10px] font-semibold uppercase ${
                                  item.type === "bug"
                                    ? "bg-rose-50 text-rose-600"
                                    : item.type === "feature"
                                      ? "bg-blue-50 text-[#1c57e8]"
                                      : "bg-[#f4f5f7] text-[#52525b]"
                                }`}
                              >
                                {item.type}
                              </span>
                              <span className="truncate text-[13.5px] font-semibold text-[#141416]">
                                {item.title}
                              </span>
                            </div>
                            <p className="mt-0.5 text-[11.5px] text-[#71717a]">
                              {item.submitterName}
                              {item.machineName ? ` · ${item.machineName}` : ""} ·{" "}
                              {formatRelativeTime(item.createdAt, locale)}
                              {item.images.length > 0 && (
                                <span className="ml-2 inline-flex items-center gap-0.5 text-[#1c57e8]">
                                  <ImageIcon className="h-3 w-3" /> {item.images.length}
                                </span>
                              )}
                              {item.attachments.length > 0 && (
                                <span className="ml-2 inline-flex items-center gap-0.5 text-[#7c3aed]">
                                  <Paperclip className="h-3 w-3" /> {item.attachments.length}
                                </span>
                              )}
                            </p>
                          </div>
                        </button>

                        <div className="flex shrink-0 items-center justify-end gap-2">
                          <div className="w-[126px]">
                            <PrismSelect
                              fullWidth
                              align="right"
                              value={item.status}
                              onChange={(v) => void handleStatusChange(item.id, v as AdminIssueStatus)}
                              options={(["pending", "preparing", "done", "noplan"] as const).map((s) => ({
                                value: s,
                                label: statusMeta[s].label,
                                dotColor: statusMeta[s].color,
                              }))}
                            />
                          </div>
                          <button
                            type="button"
                            onClick={() => setPendingDeleteIssue(item)}
                            className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100"
                            aria-label={`Delete ${item.title}`}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      </div>

                      <AnimatePresence initial={false}>
                        {expanded && (
                          <motion.div
                            initial={{ height: 0, opacity: 0 }}
                            animate={{ height: "auto", opacity: 1 }}
                            exit={{ height: 0, opacity: 0 }}
                            transition={{ duration: 0.2, ease: EASE_GALLERY }}
                            className="overflow-hidden border-t border-black/[0.05] bg-[#fafafa]"
                          >
                            <div className="space-y-2.5 px-5 py-3.5 text-[12.5px] leading-[1.65] text-[#52525b]">
                              <p>{item.content}</p>
                              {(item.images.length > 0 || item.attachments.length > 0) && (
                                <div className="flex flex-wrap gap-2 pt-1">
                                  {item.images.map((img) => (
                                    <span
                                      key={img.id}
                                      className="inline-flex items-center gap-1 rounded-full bg-blue-50 px-2.5 py-0.5 font-mono text-[11px] text-[#1c57e8]"
                                    >
                                      <ImageIcon className="h-3 w-3" />
                                      {img.filename}
                                    </span>
                                  ))}
                                  {item.attachments.map((att) => (
                                    <span
                                      key={att.id}
                                      className="inline-flex items-center gap-1 rounded-full bg-violet-50 px-2.5 py-0.5 font-mono text-[11px] text-[#7c3aed]"
                                    >
                                      <Paperclip className="h-3 w-3" />
                                      {att.filename} ({Math.max(1, Math.round(att.size / 1024))} KB)
                                    </span>
                                  ))}
                                </div>
                              )}
                            </div>
                          </motion.div>
                        )}
                      </AnimatePresence>
                    </div>
                  )
                })
              )}
            </PrismCard>
          </motion.div>
        )}

        {/* ── 2. 客户端诊断遥测（与用户管理一致：全宽窄行表 + 点击行内展开 + 下钻） ── */}
        {subTab === "telemetry" && (
          <motion.div
            key="ops-tel"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-3"
          >
            {/* 紧凑筛选工具栏 */}
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <PrismSelect
                  value={telKindFilter}
                  onChange={setTelKindFilter}
                  ariaLabel={t("Filter by error kind", "按错误类型筛选")}
                  options={[
                    { value: "ALL", label: t("All error kinds", "全部错误类型") },
                    ...distinctErrorKinds.map((k) => ({ value: k, label: k })),
                  ]}
                />

                <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
                  {(
                    [
                      { id: "all", label: t("All", "全部") },
                      { id: "5xx", label: "5xx" },
                      { id: "429", label: "429" },
                      { id: "net", label: t("Network", "网络/隧道") },
                    ] as const
                  ).map((g) => (
                    <button
                      key={g.id}
                      type="button"
                      onClick={() => setTelGroupFilter(g.id)}
                      className={`rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition ${
                        telGroupFilter === g.id
                          ? "bg-[#f4f4f5] text-[#141416]"
                          : "text-[#71717a] hover:text-[#141416]"
                      }`}
                    >
                      {g.label}
                    </button>
                  ))}
                </div>
              </div>

              <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[240px] sm:flex-none">
                <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
                <input
                  value={telQuery}
                  onChange={(e) => setTelQuery(e.target.value)}
                  placeholder={t("Search device, provider, error...", "搜索设备 ID、供应商或报错...")}
                  className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                />
                {telQuery && (
                  <button type="button" onClick={() => setTelQuery("")} className="text-[#9a9aa0]">
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </label>
            </div>

            <PrismCard className="overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.05] px-4 py-2.5 text-[12px] text-[#71717a] sm:px-5">
                <span>
                  {t("Reports", "遥测记录")}{" "}
                  <strong className="font-mono text-[#141416]">{filteredReports.length}</strong>
                </span>
                <span className="text-[11px] text-[#9a9aa0]">
                  {t("Click a row to expand summary and drill down", "点击任意条目展开简略报错并下钻完整诊断")}
                </span>
              </div>

              {/* 桌面 / 平板窄行表格（严格全宽不横向溢出，确保行内展开后的下钻按钮始终完整可见） */}
              <div className="hidden md:block">
                <table className="w-full table-fixed text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="w-9 px-3 py-2.5" />
                      <th className="w-[104px] px-2.5 py-2.5 font-medium">{t("Received", "上报时间")}</th>
                      <th className="w-[190px] px-2.5 py-2.5 font-medium">{t("Status / Kind", "状态与类型")}</th>
                      <th className="px-2.5 py-2.5 font-medium">{t("Provider / Host", "供应商与主机")}</th>
                      <th className="w-[170px] px-2.5 py-2.5 font-medium lg:w-[205px]">{t("Client & OS", "版本与系统")}</th>
                      <th className="hidden w-[138px] px-2.5 py-2.5 font-medium xl:table-cell">{t("Device", "设备 ID")}</th>
                      <th className="hidden w-[180px] px-3 py-2.5 font-medium 2xl:table-cell">{t("Fallback", "回退路径")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {pagedReports.length === 0 ? (
                      <tr>
                        <td colSpan={7} className="px-4 py-12 text-center text-[13px] text-[#8e8e94]">
                          {t("No matching telemetry reports.", "暂无匹配的诊断遥测记录。")}
                        </td>
                      </tr>
                    ) : (
                      pagedReports.map((r) => {
                        const expanded = expandedTelId === r.id
                        return (
                          <Fragment key={r.id}>
                            <tr
                              onClick={() => setExpandedTelId((cur) => (cur === r.id ? null : r.id))}
                              className={`cursor-pointer transition-colors ${
                                expanded ? "bg-[#f4f5f7]/80" : "hover:bg-[#fafafa]"
                              }`}
                            >
                              <td className="px-3 py-2.5 text-center text-[#8e8e94]">
                                <ChevronDown
                                  className={`inline-block h-3.5 w-3.5 transition-transform ${
                                    expanded ? "rotate-180 text-[#141416]" : ""
                                  }`}
                                />
                              </td>
                              <td className="whitespace-nowrap px-2.5 py-2.5 font-mono text-[11.5px] text-[#71717a]">
                                {fmtShortTime(r.receivedAt)}
                              </td>
                              <td className="px-2.5 py-2.5">
                                <span
                                  className={`inline-block max-w-full truncate rounded-full px-2 py-0.5 font-mono text-[10.5px] font-semibold ${
                                    r.statusCode >= 500
                                      ? "bg-rose-50 text-rose-600"
                                      : r.statusCode === 429
                                        ? "bg-amber-50 text-amber-800"
                                        : "bg-blue-50 text-[#1c57e8]"
                                  }`}
                                >
                                  {r.statusCode > 0 ? `HTTP ${r.statusCode}` : "NET"} · {r.errorKind}
                                </span>
                              </td>
                              <td className="px-2.5 py-2.5">
                                <div className="truncate font-semibold text-[#141416]">{r.providerName}</div>
                                <div className="truncate font-mono text-[10.5px] text-[#8e8e94]">{r.providerHost}</div>
                              </td>
                              <td className="truncate px-2.5 py-2.5 font-mono text-[11.5px] text-[#52525b]">
                                v{r.appVersion} · {r.os}/{r.arch}
                              </td>
                              <td className="hidden truncate px-2.5 py-2.5 font-mono text-[11.5px] text-[#71717a] xl:table-cell">
                                {r.deviceId}
                              </td>
                              <td className="hidden truncate px-3 py-2.5 font-mono text-[11px] text-[#52525b] 2xl:table-cell">
                                {r.fallbackPath || "—"}
                              </td>
                            </tr>

                            <AnimatePresence initial={false}>
                              {expanded && (
                                <tr>
                                  <td colSpan={7} className="p-0">
                                    <motion.div
                                      initial={{ height: 0, opacity: 0 }}
                                      animate={{ height: "auto", opacity: 1 }}
                                      exit={{ height: 0, opacity: 0 }}
                                      transition={{ duration: 0.2, ease: EASE_GALLERY }}
                                      className="overflow-hidden border-t border-black/[0.05]"
                                    >
                                      {renderTelemetryInlineDrawer(r)}
                                    </motion.div>
                                  </td>
                                </tr>
                              )}
                            </AnimatePresence>
                          </Fragment>
                        )
                      })
                    )}
                  </tbody>
                </table>
              </div>

              {/* 手机紧凑行表 */}
              <div className="divide-y divide-black/[0.05] md:hidden">
                {pagedReports.map((r) => {
                  const expanded = expandedTelId === r.id
                  return (
                    <div key={r.id}>
                      <button
                        type="button"
                        onClick={() => setExpandedTelId((cur) => (cur === r.id ? null : r.id))}
                        className={`flex w-full items-center justify-between gap-2 px-4 py-2.5 text-left ${
                          expanded ? "bg-[#f4f5f7]/80" : "active:bg-[#fafafa]"
                        }`}
                      >
                        <div className="flex min-w-0 flex-1 items-center gap-2">
                          <ChevronDown
                            className={`h-3.5 w-3.5 shrink-0 text-[#8e8e94] transition-transform ${
                              expanded ? "rotate-180 text-[#141416]" : ""
                            }`}
                          />
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-1.5">
                              <span
                                className={`shrink-0 rounded-full px-1.5 py-0.2 font-mono text-[10px] font-semibold ${
                                  r.statusCode >= 500
                                    ? "bg-rose-50 text-rose-600"
                                    : r.statusCode === 429
                                      ? "bg-amber-50 text-amber-800"
                                      : "bg-blue-50 text-[#1c57e8]"
                                }`}
                              >
                                {r.statusCode > 0 ? r.statusCode : "NET"}
                              </span>
                              <span className="truncate text-[13px] font-semibold text-[#141416]">
                                {r.providerName}
                              </span>
                            </div>
                            <p className="truncate font-mono text-[11px] text-[#71717a]">
                              {r.errorKind} · v{r.appVersion} · {r.os}
                            </p>
                          </div>
                        </div>
                        <span className="shrink-0 font-mono text-[11px] text-[#8e8e94]">
                          {formatRelativeTime(r.receivedAt, locale)}
                        </span>
                      </button>

                      <AnimatePresence initial={false}>
                        {expanded && (
                          <motion.div
                            initial={{ height: 0, opacity: 0 }}
                            animate={{ height: "auto", opacity: 1 }}
                            exit={{ height: 0, opacity: 0 }}
                            transition={{ duration: 0.2, ease: EASE_GALLERY }}
                            className="overflow-hidden border-t border-black/[0.05]"
                          >
                            {renderTelemetryInlineDrawer(r)}
                          </motion.div>
                        )}
                      </AnimatePresence>
                    </div>
                  )
                })}
              </div>

              {telTotalPages > 1 && (
                <div className="flex items-center justify-between border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] text-[#71717a] sm:px-5">
                  <span className="font-mono">
                    {safeTelPage} / {telTotalPages} · {filteredReports.length}
                  </span>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={safeTelPage <= 1}
                      onClick={() => setTelPage((p) => Math.max(1, p - 1))}
                      className="inline-flex h-7.5 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-medium text-[#141416] disabled:opacity-40"
                    >
                      <ChevronLeft className="h-3.5 w-3.5" />
                      {t("Prev", "上一页")}
                    </button>
                    <button
                      type="button"
                      disabled={safeTelPage >= telTotalPages}
                      onClick={() => setTelPage((p) => Math.min(telTotalPages, p + 1))}
                      className="inline-flex h-7.5 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-medium text-[#141416] disabled:opacity-40"
                    >
                      {t("Next", "下一页")}
                      <ChevronRight className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              )}
            </PrismCard>
          </motion.div>
        )}
      </AnimatePresence>

      <PrismConfirmDialog
        open={Boolean(pendingDeleteIssue)}
        title={t("Delete Issue Ticket", "删除问题工单")}
        description={
          pendingDeleteIssue
            ? t(
                `Permanently delete issue "${pendingDeleteIssue.title}" along with all uploaded images and attachments?`,
                `确定永久删除工单「${pendingDeleteIssue.title}」及其全部图片和附件？`,
              )
            : ""
        }
        confirmLabel={t("Confirm Delete", "确认删除")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
        busy={deleteBusy}
        onConfirm={async () => {
          if (!pendingDeleteIssue) return
          setDeleteBusy(true)
          try {
            await deleteAdminIssue(pendingDeleteIssue.id)
            setPendingDeleteIssue(null)
            await loadAll()
          } finally {
            setDeleteBusy(false)
          }
        }}
        onCancel={() => setPendingDeleteIssue(null)}
      />
    </div>
  )
}
