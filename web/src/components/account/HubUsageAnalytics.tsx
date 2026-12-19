import { useCallback, useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertCircle,
  BarChart3,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Download,
  RefreshCw,
  Search,
  TrendingUp,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import {
  fetchUsageLogs,
  microToUsd,
  type UsageLogPage,
  type UsageRequestLog,
} from "../../lib/hubApi"

const MODEL_PALETTE = [
  VTL_PALETTE.vermilion,
  VTL_PALETTE.cobalt,
  VTL_PALETTE.emerald,
  VTL_PALETTE.violet,
  VTL_PALETTE.amber,
  "#0891b2",
  "#e11d48",
  "#4f46e5",
]

function hashModelColor(model: string): string {
  let h = 2166136261
  for (let i = 0; i < model.length; i++) {
    h ^= model.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return MODEL_PALETTE[Math.abs(h) % MODEL_PALETTE.length] ?? VTL_PALETTE.amber
}

function formatCompactTokens(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0"
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 1 : 2)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(n >= 100_000 ? 0 : 1)}K`
  return `${Math.round(n)}`
}

function formatMs(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "—"
  if (ms >= 1000) return `${(ms / 1000).toFixed(1)}s`
  return `${Math.round(ms)}ms`
}

function formatLogTime(iso: string, range: "today" | "24h" | "7d"): string {
  const d = new Date(iso)
  const hh = String(d.getHours()).padStart(2, "0")
  const mm = String(d.getMinutes()).padStart(2, "0")
  const ss = String(d.getSeconds()).padStart(2, "0")
  if (range === "7d") {
    const mo = String(d.getMonth() + 1).padStart(2, "0")
    const da = String(d.getDate()).padStart(2, "0")
    return `${mo}-${da} ${hh}:${mm}`
  }
  return `${hh}:${mm}:${ss}`
}

type RangeKey = "today" | "24h" | "7d"
type StatusKey = "all" | "ok" | "error"
type MetricKey = "tokens" | "cost" | "requests"

export function HubUsageAnalytics({
  adminUserId,
  catalogModels,
}: {
  adminUserId?: string
  catalogModels?: Array<{ id: string; displayName?: string }>
} = {}) {
  const { locale, t } = useLocale()
  const [range, setRange] = useState<RangeKey>("7d")
  const [modelFilter, setModelFilter] = useState<string>("ALL")
  const [statusFilter, setStatusFilter] = useState<StatusKey>("all")
  const [query, setQuery] = useState("")
  const [page, setPage] = useState(1)
  const [metric, setMetric] = useState<MetricKey>("tokens")
  const [chartType, setChartType] = useState<"bar" | "line">("bar")
  const [expandedFailId, setExpandedFailId] = useState<string | null>(null)
  const [hoveredBucket, setHoveredBucket] = useState<number | null>(null)
  const [loading, setLoading] = useState(true)
  const [logPage, setLogPage] = useState<UsageLogPage | null>(null)

  const PAGE_SIZE = 50

  const loadPage = useCallback(async () => {
    setLoading(true)
    try {
      const res = await fetchUsageLogs({
        range,
        page,
        pageSize: PAGE_SIZE,
        model: modelFilter,
        status: statusFilter,
        q: query,
        adminUserId,
      })
      setLogPage(res.data)
    } finally {
      setLoading(false)
    }
  }, [range, page, modelFilter, statusFilter, query, adminUserId])

  useEffect(() => {
    void loadPage()
  }, [loadPage])

  // Reset to page 1 when filters change
  useEffect(() => {
    setPage(1)
    setExpandedFailId(null)
  }, [range, modelFilter, statusFilter, query])

  const items = logPage?.items ?? []
  const summary = logPage?.summary

  // Read full-range chart buckets, model breakdown & 7-day heatmap from API response
  // (decoupled from the 50/page table slice so all 7 days render accurately regardless of page!)
  const { buckets, modelStats, heatmapCells } = useMemo(() => {
    const rawBuckets = logPage?.buckets ?? []
    const mappedBuckets = rawBuckets.map((b) => {
      const byModel = new Map<string, number>()
      for (const [mName, vals] of Object.entries(b.byModel)) {
        const v = metric === "tokens" ? vals.tokens : metric === "cost" ? vals.costMicro : vals.requests
        if (v > 0) byModel.set(mName, v)
      }
      const total = metric === "tokens" ? b.totalTokens : metric === "cost" ? b.totalCostMicro : b.totalRequests
      return { label: b.label, byModel, total }
    })

    return {
      buckets: mappedBuckets,
      modelStats: logPage?.modelBreakdown ?? [],
      heatmapCells:
        logPage?.heatmap ?? Array.from({ length: 7 }, () => Array.from({ length: 24 }, () => 0)),
    }
  }, [logPage, metric])

  const maxBucketTotal = useMemo(() => Math.max(...buckets.map((b) => b.total), 1), [buckets])
  const maxHeat = useMemo(() => Math.max(...heatmapCells.flat(), 1), [heatmapCells])
  const maxModelTps = useMemo(() => Math.max(...modelStats.map((m) => m.avgTps), 100), [modelStats])

  const catalogNameById = useMemo(() => {
    const map = new Map<string, string>()
    for (const cm of catalogModels ?? []) {
      if (cm.id) map.set(cm.id, cm.displayName?.trim() || cm.id)
    }
    return map
  }, [catalogModels])

  const knownModelIds = useMemo(() => {
    const seen = new Set<string>()
    const ordered: string[] = []
    const push = (id: string | undefined) => {
      const clean = id?.trim()
      if (!clean || seen.has(clean)) return
      seen.add(clean)
      ordered.push(clean)
    }
    for (const id of logPage?.availableModels ?? []) push(id)
    for (const ms of modelStats) push(ms.model)
    for (const cm of catalogModels ?? []) push(cm.id)
    if (modelFilter !== "ALL") push(modelFilter)
    return ordered
  }, [logPage?.availableModels, modelStats, catalogModels, modelFilter])

  const modelColorMap = useMemo(() => {
    const map = new Map<string, string>()
    knownModelIds.forEach((id, idx) => {
      map.set(id, MODEL_PALETTE[idx % MODEL_PALETTE.length]!)
    })
    return map
  }, [knownModelIds])

  const modelColor = useCallback(
    (model: string) => modelColorMap.get(model) ?? hashModelColor(model),
    [modelColorMap],
  )

  const modelLabel = useCallback(
    (id: string) => catalogNameById.get(id) ?? (id === "jev" ? "Jev" : id),
    [catalogNameById],
  )

  const modelFilterOptions = useMemo(
    () => [
      { value: "ALL", label: t("All models", "全部模型") },
      ...knownModelIds.map((id) => ({
        value: id,
        label: modelLabel(id),
        dotColor: modelColor(id),
      })),
    ],
    [knownModelIds, modelLabel, modelColor, t],
  )

  const handleExportCsv = () => {
    const headers = [
      "id",
      "timestamp",
      "model",
      "inputTokens",
      "outputTokens",
      "cacheWriteTokens",
      "cacheReadTokens",
      "cacheHitRate",
      "costUsd",
      "ttftMs",
      "durationMs",
      "tokensPerSec",
      "status",
      "errorCode",
    ]
    const rows = items.map((r) => [
      r.id,
      r.timestamp,
      r.model,
      r.inputTokens,
      r.outputTokens,
      r.cacheWriteTokens,
      r.cacheReadTokens,
      r.cacheHitRate,
      (r.costMicro / 1_000_000).toFixed(4),
      r.ttftMs,
      r.durationMs,
      r.tokensPerSec,
      r.status,
      r.status === "error" ? (r.errorDetail?.errorCode ?? "error") : "",
    ])
    const csv = [headers.join(","), ...rows.map((r) => r.join(","))].join("\n")
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8" })
    const url = URL.createObjectURL(blob)
    const a = document.createElement("a")
    a.href = url
    a.download = `vantaloom-usage-${range}-p${page}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  const formatBucketMetric = (v: number) => {
    if (metric === "tokens") return formatCompactTokens(v)
    if (metric === "cost") return microToUsd(v)
    return `${v}`
  }

  const dayLabels =
    locale === "zh"
      ? ["6天前", "5天前", "4天前", "3天前", "前天", "昨天", "今天"]
      : ["D-6", "D-5", "D-4", "D-3", "D-2", "Yest", "Today"]

  const pageStart = logPage && logPage.total > 0 ? (logPage.page - 1) * logPage.pageSize + 1 : 0
  const pageEnd = logPage ? Math.min(logPage.total, logPage.page * logPage.pageSize) : 0

  return (
    <div className="space-y-4">
      {/* ── 顶部筛选与操作工具栏（零原生 <select>，全部用 PrismSelect + 滑动胶囊） ── */}
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          {/* 时间范围胶囊（仅支持 7 天内） */}
          <div className="inline-flex items-center gap-1 rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
            {(
              [
                { id: "today", label: t("Today", "今天") },
                { id: "24h", label: t("24h", "24 小时") },
                { id: "7d", label: t("7 Days", "近 7 天") },
              ] as const
            ).map((r) => {
              const active = range === r.id
              return (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => setRange(r.id)}
                  className={`relative rounded-full px-3.5 py-1 text-[12px] font-semibold transition-colors ${
                    active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId="usage-range-pill"
                      transition={{ type: "spring", stiffness: 420, damping: 32 }}
                      className="absolute inset-0 rounded-full bg-[#141416]"
                    />
                  )}
                  <span className="relative z-10">{r.label}</span>
                </button>
              )
            })}
          </div>

          {/* 右侧实时费用摘要 */}
          <div className="flex items-center gap-2 text-[12px] text-[#71717a]">
            <span className="font-mono text-[13.5px] font-semibold text-[#1f7a4c]">
              {microToUsd(summary?.costMicro ?? 0)}
            </span>
            <span>·</span>
            <span>
              {summary?.totalRequests ?? 0} {t("requests (7d max)", "次请求（最多保留 7 天）")}
            </span>
          </div>
        </div>

        {/* 第二行：自定义模型下拉 + 状态胶囊 + 搜索 + 导出 CSV */}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <PrismSelect
              value={modelFilter}
              onChange={setModelFilter}
              ariaLabel={t("Filter by model", "按模型筛选")}
              options={modelFilterOptions}
            />

            <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
              {(
                [
                  { id: "all", label: t("All", "全部") },
                  { id: "ok", label: t("Success", "成功") },
                  { id: "error", label: t("Failed", "仅失败") },
                ] as const
              ).map((st) => {
                const active = statusFilter === st.id
                return (
                  <button
                    key={st.id}
                    type="button"
                    onClick={() => setStatusFilter(st.id)}
                    className={`relative rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition-colors ${
                      active ? "text-[#141416]" : "text-[#71717a] hover:text-[#141416]"
                    }`}
                  >
                    {active && (
                      <motion.span
                        layoutId="usage-status-pill"
                        transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                        className="absolute inset-0 rounded-[8px] bg-[#f4f4f5]"
                      />
                    )}
                    <span className="relative z-10">{st.label}</span>
                  </button>
                )
              })}
            </div>
          </div>

          <div className="flex flex-1 flex-wrap items-center justify-end gap-2 sm:flex-none">
            <label className="flex h-8.5 min-w-[170px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[210px] sm:flex-none">
              <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t("Search model, error code...", "搜索模型、错误码...")}
                className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
              />
              {query && (
                <button type="button" onClick={() => setQuery("")} className="text-[#9a9aa0]">
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </label>

            <button
              type="button"
              onClick={handleExportCsv}
              className="inline-flex h-8.5 items-center gap-1.5 rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:text-[#141416]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>{t("Export CSV", "导出 CSV")}</span>
            </button>
          </div>
        </div>
      </div>

      {/* ── 5 列固定等高顶栏指标卡（完全对标参考图第一排） ── */}
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
        <PrismCard className="flex h-[96px] flex-col justify-between p-4">
          <span className="text-[11.5px] font-medium text-[#8e8e94]">Token</span>
          <p className="font-mono text-[22px] font-semibold leading-none tracking-[-0.025em] text-[#141416]">
            {formatCompactTokens(summary?.totalTokens ?? 0)}
          </p>
          <p className="truncate font-mono text-[10.5px] text-[#8e8e94]">
            {t("In", "入")} {formatCompactTokens(summary?.inputTokens ?? 0)} · {t("Out", "出")}{" "}
            {formatCompactTokens(summary?.outputTokens ?? 0)} · {t("Cache", "缓存")}{" "}
            {formatCompactTokens(summary?.cacheReadTokens ?? 0)}
          </p>
        </PrismCard>

        <PrismCard className="flex h-[96px] flex-col justify-between p-4">
          <span className="text-[11.5px] font-medium text-[#8e8e94]">{t("Requests", "请求")}</span>
          <p className="font-mono text-[22px] font-semibold leading-none tracking-[-0.025em] text-[#141416]">
            {(summary?.totalRequests ?? 0).toLocaleString()}
          </p>
          <p className="truncate text-[10.5px] text-[#8e8e94]">
            {summary?.failedRequests ? (
              <span className="text-rose-600">
                {summary.failedRequests} {t("failed", "次失败")}
              </span>
            ) : (
              t("All succeeded", "全部成功")
            )}
          </p>
        </PrismCard>

        <PrismCard className="flex h-[96px] flex-col justify-between p-4">
          <span className="text-[11.5px] font-medium text-[#8e8e94]">{t("Estimated Cost", "费用")}</span>
          <p className="font-mono text-[22px] font-semibold leading-none tracking-[-0.025em] text-[#1f7a4c]">
            {microToUsd(summary?.costMicro ?? 0)}
          </p>
          <p className="truncate text-[10.5px] text-[#8e8e94]">
            {t("Official channel metering", "官方渠道按单价计费")}
          </p>
        </PrismCard>

        <PrismCard className="flex h-[96px] flex-col justify-between p-4">
          <span className="text-[11.5px] font-medium text-[#8e8e94]">{t("Cache Hit Rate", "缓存命中率")}</span>
          <p className="font-mono text-[22px] font-semibold leading-none tracking-[-0.025em] text-[#e85d2a]">
            {(summary?.avgCacheHitRate ?? 0).toFixed(2)}%
          </p>
          <p className="truncate text-[10.5px] text-[#8e8e94]">
            {t("Prompt cache read ratio", "提示词缓存读取占比")}
          </p>
        </PrismCard>

        <PrismCard className="col-span-2 flex h-[96px] flex-col justify-between p-4 md:col-span-1">
          <span className="text-[11.5px] font-medium text-[#8e8e94]">{t("Output Speed", "输出速度")}</span>
          <p className="font-mono text-[21px] font-semibold leading-none tracking-[-0.025em] text-[#141416]">
            {summary?.avgTps ?? 0} <span className="text-[12px] font-medium text-[#71717a]">tok/s</span>
          </p>
          <p className="truncate text-[10.5px] text-[#8e8e94]">
            {t("Avg TTFT", "首字平均")} {formatMs(summary?.avgTtftMs ?? 0)}
          </p>
        </PrismCard>
      </div>

      {/* ── 主堆叠趋势图 + 右侧按模型拆分列表（完全对标参考图第二块） ── */}
      <PrismCard className="p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex items-center gap-2">
            <div className="inline-flex items-center gap-0.5 rounded-[10px] bg-[#f4f5f7] p-0.5">
              {(
                [
                  { id: "tokens", label: "Token" },
                  { id: "cost", label: t("Cost", "费用") },
                  { id: "requests", label: t("Requests", "请求") },
                ] as const
              ).map((m) => {
                const active = metric === m.id
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => setMetric(m.id)}
                    className={`relative rounded-[8px] px-3 py-1 text-[12px] font-semibold transition-colors ${
                      active ? "text-[#141416]" : "text-[#71717a] hover:text-[#141416]"
                    }`}
                  >
                    {active && (
                      <motion.span
                        layoutId="usage-metric-pill"
                        transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                        className="absolute inset-0 rounded-[8px] bg-white shadow-xs"
                      />
                    )}
                    <span className="relative z-10">{m.label}</span>
                  </button>
                )
              })}
            </div>

            <div className="inline-flex items-center rounded-[10px] bg-[#f4f5f7] p-0.5">
              <button
                type="button"
                aria-label="Bar chart"
                onClick={() => setChartType("bar")}
                className={`rounded-[7px] p-1.5 transition ${
                  chartType === "bar" ? "bg-white text-[#141416] shadow-xs" : "text-[#8e8e94]"
                }`}
              >
                <BarChart3 className="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                aria-label="Line chart"
                onClick={() => setChartType("line")}
                className={`rounded-[7px] p-1.5 transition ${
                  chartType === "line" ? "bg-white text-[#141416] shadow-xs" : "text-[#8e8e94]"
                }`}
              >
                <TrendingUp className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          <span className="text-[11.5px] font-medium text-[#8e8e94]">
            {t("Grouped by model", "按模型拆分")}
          </span>
        </div>

        <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
          {/* 左侧 8 列：活泼多色堆叠柱状/折线图 */}
          <div className="relative flex flex-col justify-end lg:col-span-8">
            <div className="relative flex h-[176px] items-end gap-2 border-b border-black/[0.06] pb-1 sm:gap-3">
              {chartType === "bar" ? (
                buckets.map((b, bIdx) => {
                  const pct = Math.max(b.total > 0 ? 6 : 0, Math.round((b.total / maxBucketTotal) * 100))
                  const segs = Array.from(b.byModel.entries())
                  return (
                    <div
                      key={`${b.label}-${bIdx}`}
                      onMouseEnter={() => setHoveredBucket(bIdx)}
                      onMouseLeave={() => setHoveredBucket(null)}
                      className="relative flex h-full flex-1 flex-col items-center justify-end"
                    >
                      {hoveredBucket === bIdx && b.total > 0 && (
                        <div className="pointer-events-none absolute -top-8 z-20 whitespace-nowrap rounded-full bg-[#141416] px-2.5 py-0.5 font-mono text-[10.5px] font-semibold text-white shadow-md">
                          {b.label} · {formatBucketMetric(b.total)}
                        </div>
                      )}
                      <motion.div
                        initial={{ height: 0 }}
                        animate={{ height: `${pct}%` }}
                        transition={{ duration: 0.35, delay: bIdx * 0.025, ease: PRISM_EASE_STANDARD }}
                        className="flex w-full max-w-[34px] flex-col-reverse overflow-hidden rounded-t-[7px]"
                      >
                        {segs.map(([mName, mVal]) => (
                          <div
                            key={mName}
                            style={{
                              height: `${(mVal / Math.max(b.total, 1)) * 100}%`,
                              backgroundColor: modelColor(mName),
                            }}
                            className="w-full"
                          />
                        ))}
                      </motion.div>
                    </div>
                  )
                })
              ) : buckets.length === 0 ? (
                <div className="flex h-full w-full items-center justify-center text-[12px] text-[#8e8e94]">
                  {t("No data in range", "当前范围暂无数据")}
                </div>
              ) : (
                <svg viewBox="0 0 400 160" className="h-full w-full overflow-visible">
                  {(() => {
                    const pts = buckets.map((b, idx) => ({
                      x: (idx / Math.max(1, buckets.length - 1)) * 400,
                      y: 152 - (b.total / maxBucketTotal) * 136,
                    }))
                    const path = pts
                      .map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`)
                      .join(" ")
                    const area = `${path} L 400,156 L 0,156 Z`
                    return (
                      <>
                        <defs>
                          <linearGradient id="usage-line-grad" x1="0" y1="0" x2="0" y2="1">
                            <stop offset="0%" stopColor={VTL_PALETTE.vermilion} stopOpacity="0.22" />
                            <stop offset="100%" stopColor={VTL_PALETTE.vermilion} stopOpacity="0.01" />
                          </linearGradient>
                        </defs>
                        <path d={area} fill="url(#usage-line-grad)" />
                        <path
                          d={path}
                          fill="none"
                          stroke={VTL_PALETTE.vermilion}
                          strokeWidth="2.4"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                        {pts.map((p, i) => (
                          <circle
                            key={i}
                            cx={p.x}
                            cy={p.y}
                            r="3.2"
                            fill="#ffffff"
                            stroke={VTL_PALETTE.vermilion}
                            strokeWidth="2"
                          />
                        ))}
                      </>
                    )
                  })()}
                </svg>
              )}
            </div>
            <div className="mt-2 flex items-center justify-between font-mono text-[10px] text-[#9a9aa0]">
              {buckets.map((b, i) => (
                <span
                  key={`${b.label}-lbl-${i}`}
                  className={buckets.length > 8 && i % 2 === 1 ? "hidden sm:inline" : ""}
                >
                  {b.label}
                </span>
              ))}
            </div>
          </div>

          {/* 右侧 4 列：各模型汇总明细 */}
          <div className="space-y-3 border-t border-black/[0.06] pt-4 lg:col-span-4 lg:border-l lg:border-t-0 lg:pl-5 lg:pt-0">
            {modelStats.length === 0 ? (
              <p className="py-10 text-center text-[12px] text-[#8e8e94]">{t("No data in range", "当前范围暂无数据")}</p>
            ) : (
              modelStats.map((ms) => (
                  <div key={ms.model} className="space-y-1">
                    <div className="flex items-center justify-between gap-2 text-[12.5px]">
                      <span className="inline-flex min-w-0 items-center gap-2 font-semibold text-[#141416]">
                        <span
                          className="h-2.5 w-2.5 shrink-0 rounded-[3px]"
                          style={{ backgroundColor: modelColor(ms.model) }}
                        />
                        <span className="truncate">{ms.model}</span>
                      </span>
                      <span className="shrink-0 font-mono font-semibold text-[#141416]">
                        {metric === "tokens"
                          ? formatCompactTokens(ms.tokens)
                          : metric === "cost"
                            ? microToUsd(ms.costMicro)
                            : `${ms.requests}`}
                      </span>
                    </div>
                    <p className="pl-4.5 font-mono text-[11px] text-[#8e8e94]">
                      {ms.requests} {t("req", "次")} · {microToUsd(ms.costMicro)} · {ms.avgTps} tok/s ·{" "}
                      {t("hit", "命中")} {ms.avgCacheHitRate.toFixed(1)}%
                    </p>
                  </div>
                ))
            )}
          </div>
        </div>
      </PrismCard>

      {/* ── 模型速度排行 + 7 天小时热力图（并排固定高度卡片） ── */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <PrismCard className="p-5 xl:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-[14px] font-semibold text-[#141416]">{t("Model Speed", "模型速度")}</h3>
            <span className="text-[11px] text-[#8e8e94]">{t("TPS · TTFT · Reqs", "速率 · 首字 · 请求")}</span>
          </div>
          <div className="space-y-2.5">
            {modelStats.length === 0 ? (
              <p className="py-10 text-center text-[12px] text-[#8e8e94]">{t("No data in range", "当前范围暂无数据")}</p>
            ) : (
              modelStats.map((ms) => {
                const barPct = ms.avgTps > 0 ? Math.max(4, Math.min(100, Math.round((ms.avgTps / maxModelTps) * 100))) : 0
                return (
                  <div key={ms.model} className="space-y-1">
                    <div className="flex items-center justify-between gap-2 text-[12px]">
                      <span className="inline-flex min-w-0 items-center gap-1.5 font-medium text-[#141416]">
                        <span
                          className="h-2 w-2 shrink-0 rounded-full"
                          style={{ backgroundColor: modelColor(ms.model) }}
                        />
                        <span className="truncate">{modelLabel(ms.model)}</span>
                      </span>
                      <span className="shrink-0 font-mono text-[11.5px] text-[#52525b]">
                        <strong className="text-[#141416]">{ms.avgTps}</strong> tok/s · {formatMs(ms.avgTtftMs)} ·{" "}
                        {ms.requests}
                      </span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-[#f4f5f7]">
                      <div
                        style={{ width: `${barPct}%`, backgroundColor: modelColor(ms.model) }}
                        className="h-full rounded-full opacity-85"
                      />
                    </div>
                  </div>
                )
              })
            )}
          </div>
        </PrismCard>

        <PrismCard className="p-5 xl:col-span-7">
          <div className="mb-3 flex items-center justify-between gap-2">
            <div>
              <h3 className="text-[14px] font-semibold text-[#141416]">{t("7-Day Activity Heatmap", "7 天用量热力图")}</h3>
              <p className="text-[11px] text-[#8e8e94]">{t("Hourly request density over the last 7 days", "近 7 天按小时请求活跃分布")}</p>
            </div>
            <div className="flex items-center gap-1 text-[10px] text-[#8e8e94]">
              <span>{t("Low", "低")}</span>
              {["#f4f5f7", "#fde2d7", "#f8b499", "#f08256", "#e85d2a"].map((c) => (
                <span key={c} className="h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: c }} />
              ))}
              <span>{t("High", "高")}</span>
            </div>
          </div>

          <div className="overflow-x-auto no-scrollbar">
            <div className="min-w-[420px] space-y-1.5">
              {heatmapCells.map((row, dayIdx) => (
                <div key={dayIdx} className="flex items-center gap-1.5">
                  <span className="w-10 shrink-0 font-mono text-[10px] text-[#8e8e94]">
                    {dayLabels[dayIdx]}
                  </span>
                  <div className="grid flex-1 grid-cols-24 gap-1">
                    {row.map((val, hr) => {
                      const ratio = val / maxHeat
                      const bg =
                        val === 0
                          ? "#f4f5f7"
                          : ratio < 0.25
                            ? "#fde2d7"
                            : ratio < 0.5
                              ? "#f8b499"
                              : ratio < 0.78
                                ? "#f08256"
                                : "#e85d2a"
                      return (
                        <div
                          key={hr}
                          title={`${dayLabels[dayIdx]} ${String(hr).padStart(2, "0")}:00 · ${val} ${t("req", "次")}`}
                          style={{ backgroundColor: bg }}
                          className="aspect-square rounded-[3px] transition-transform hover:scale-125"
                        />
                      )
                    })}
                  </div>
                </div>
              ))}
              <div className="flex justify-between pl-11.5 pt-0.5 font-mono text-[9.5px] text-[#9a9aa0]">
                <span>00:00</span>
                <span>06:00</span>
                <span>12:00</span>
                <span>18:00</span>
                <span>23:00</span>
              </div>
            </div>
          </div>
        </PrismCard>
      </div>

      {/* ── 近 7 天请求流水表（50 条/页按需分页；成功仅摘要，仅失败展开详情） ── */}
      <PrismCard className="overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.06] px-5 py-3.5">
          <div>
            <h3 className="text-[14px] font-semibold text-[#141416]">
              {t("Request Logs (Last 7 Days)", "近 7 天请求记录")}
            </h3>
            <p className="mt-0.5 text-[11.5px] text-[#8e8e94]">
              {t(
                "Successful requests keep metrics only; detailed diagnostics are stored exclusively for failed requests.",
                "成功请求仅保留聚合指标，不记录正文详情；仅失败请求保留错误详情供排查。",
              )}
            </p>
          </div>
          {loading && <RefreshCw className="h-3.5 w-3.5 animate-spin text-[#8e8e94]" />}
        </div>

        {/* 桌面/平板表格视图 */}
        <div className="hidden overflow-x-auto md:block">
          <table className="w-full border-collapse text-left text-[12px]">
            <thead>
              <tr className="border-b border-black/[0.06] bg-[#f8f8fa] text-[11px] font-semibold text-[#71717a]">
                <th className="px-4 py-2.5">{t("Time", "时间")}</th>
                <th className="px-3 py-2.5">{t("Model", "模型")}</th>
                <th className="px-3 py-2.5 text-right">{t("In", "输入")}</th>
                <th className="px-3 py-2.5 text-right">{t("Out", "输出")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cache W", "缓存写")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cache R", "缓存读")}</th>
                <th className="px-3 py-2.5 text-right">{t("Hit", "命中率")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cost", "费用")}</th>
                <th className="px-3 py-2.5 text-right">{t("TTFT", "首字")}</th>
                <th className="px-3 py-2.5 text-right">{t("Time", "耗时")}</th>
                <th className="px-3 py-2.5 text-right">{t("Speed", "速度")}</th>
                <th className="px-4 py-2.5 text-right">{t("Status", "状态")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-black/[0.05] font-mono">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={12} className="px-4 py-12 text-center font-sans text-[13px] text-[#8e8e94]">
                    {t("No matching requests in the selected window.", "当前筛选条件下暂无请求记录。")}
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const isFail = row.status === "error"
                  const isExpanded = isFail && expandedFailId === row.id
                  return (
                    <LogTableRow
                      key={row.id}
                      row={row}
                      range={range}
                      color={modelColor(row.model)}
                      isExpanded={isExpanded}
                      onToggleExpand={() =>
                        isFail && setExpandedFailId((cur) => (cur === row.id ? null : row.id))
                      }
                    />
                  )
                })
              )}
            </tbody>
          </table>
        </div>

        {/* 手机窄屏精简列表视图（< md） */}
        <div className="divide-y divide-black/[0.05] md:hidden">
          {items.map((row) => {
            const isFail = row.status === "error"
            const isExpanded = isFail && expandedFailId === row.id
            return (
              <div key={row.id} className="px-4 py-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="inline-flex min-w-0 items-center gap-1.5 text-[12.5px] font-semibold text-[#141416]">
                    <span
                      className="h-2 w-2 shrink-0 rounded-full"
                      style={{ backgroundColor: modelColor(row.model) }}
                    />
                    <span className="truncate">{row.model}</span>
                  </span>
                  {isFail ? (
                    <button
                      type="button"
                      onClick={() => setExpandedFailId((cur) => (cur === row.id ? null : row.id))}
                      className="inline-flex shrink-0 items-center gap-1 rounded-full bg-rose-50 px-2 py-0.5 text-[11px] font-semibold text-rose-700"
                    >
                      <AlertCircle className="h-3 w-3" />
                      <span>{t("Failed · Details", "失败 · 详情")}</span>
                    </button>
                  ) : (
                    <span className="inline-flex shrink-0 items-center gap-1 text-[11px] font-semibold text-[#1f7a4c]">
                      <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
                      {t("OK", "成功")}
                    </span>
                  )}
                </div>

                <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2 font-mono text-[11px] text-[#71717a]">
                  <span>{formatLogTime(row.timestamp, range)}</span>
                  <span>
                    {formatCompactTokens(row.inputTokens)} / {formatCompactTokens(row.outputTokens)} ·{" "}
                    <strong className="text-[#1f7a4c]">{microToUsd(row.costMicro)}</strong>
                  </span>
                </div>

                <AnimatePresence initial={false}>
                  {isExpanded && row.errorDetail && (
                    <motion.div
                      initial={{ height: 0, opacity: 0 }}
                      animate={{ height: "auto", opacity: 1 }}
                      exit={{ height: 0, opacity: 0 }}
                      transition={{ duration: 0.2, ease: EASE_GALLERY }}
                      className="overflow-hidden"
                    >
                      <div className="mt-2.5 rounded-[12px] bg-rose-50/90 p-3 text-[11.5px] text-rose-950">
                        <p className="font-mono font-semibold">
                          HTTP {row.errorDetail.httpStatus} · {row.errorDetail.errorCode}
                        </p>
                        <p className="mt-1 leading-[1.55]">{row.errorDetail.message}</p>
                        <p className="mt-1 font-mono text-[10.5px] opacity-75">
                          ID: {row.errorDetail.requestId}
                        </p>
                      </div>
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>
            )
          })}
        </div>

        {/* 按需分页底栏（严格每页 50 条） */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-black/[0.06] bg-[#fafafa] px-5 py-3 text-[12px] text-[#71717a]">
          <span>
            {t(
              `Showing ${pageStart}–${pageEnd} of ${logPage?.total ?? 0} (50 / page)`,
              `第 ${pageStart}–${pageEnd} 条，共 ${logPage?.total ?? 0} 条（每页 50 条，按需加载）`,
            )}
          </span>

          <div className="flex items-center gap-1">
            <button
              type="button"
              disabled={!logPage || logPage.page <= 1 || loading}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="inline-flex h-8 items-center gap-1 rounded-[9px] border border-black/[0.08] bg-white px-2.5 text-[12px] font-medium text-[#141416] transition hover:border-black/25 disabled:opacity-40"
            >
              <ChevronLeft className="h-3.5 w-3.5" />
              <span>{t("Prev", "上一页")}</span>
            </button>

            {(() => {
              const totalP = logPage?.totalPages ?? 1
              const curP = logPage?.page ?? 1
              const pages: Array<number | "ellipsis"> = []
              if (totalP <= 7) {
                for (let i = 1; i <= totalP; i++) pages.push(i)
              } else {
                pages.push(1)
                if (curP > 3) pages.push("ellipsis")
                for (let i = Math.max(2, curP - 1); i <= Math.min(totalP - 1, curP + 1); i++) pages.push(i)
                if (curP < totalP - 2) pages.push("ellipsis")
                pages.push(totalP)
              }
              return pages.map((pNum, idx) =>
                pNum === "ellipsis" ? (
                  <span key={`el-${idx}`} className="px-1 font-mono text-[12px] text-[#8e8e94]">
                    …
                  </span>
                ) : (
                  <button
                    key={pNum}
                    type="button"
                    onClick={() => setPage(pNum)}
                    className={`h-8 min-w-[32px] rounded-[9px] font-mono text-[12px] font-semibold transition ${
                      pNum === curP
                        ? "bg-[#141416] text-white"
                        : "border border-black/[0.08] bg-white text-[#52525b] hover:border-black/25"
                    }`}
                  >
                    {pNum}
                  </button>
                ),
              )
            })()}

            <button
              type="button"
              disabled={!logPage || logPage.page >= logPage.totalPages || loading}
              onClick={() => setPage((p) => Math.min(logPage?.totalPages ?? 1, p + 1))}
              className="inline-flex h-8 items-center gap-1 rounded-[9px] border border-black/[0.08] bg-white px-2.5 text-[12px] font-medium text-[#141416] transition hover:border-black/25 disabled:opacity-40"
            >
              <span>{t("Next", "下一页")}</span>
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </PrismCard>
    </div>
  )
}

function LogTableRow({
  row,
  range,
  color,
  isExpanded,
  onToggleExpand,
}: {
  row: UsageRequestLog
  range: RangeKey
  color: string
  isExpanded: boolean
  onToggleExpand: () => void
}) {
  const { t } = useLocale()
  const isFail = row.status === "error"

  return (
    <>
      <tr
        onClick={isFail ? onToggleExpand : undefined}
        className={`transition ${
          isFail
            ? "cursor-pointer bg-rose-50/35 hover:bg-rose-50/70"
            : "hover:bg-[#fafafa]"
        }`}
      >
        <td className="whitespace-nowrap px-4 py-2.5 text-[#71717a]">{formatLogTime(row.timestamp, range)}</td>
        <td className="whitespace-nowrap px-3 py-2.5 font-sans font-medium text-[#141416]">
          <span className="inline-flex items-center gap-1.5">
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: color }}
            />
            <span>{row.model}</span>
          </span>
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#3f3f46]">
          {formatCompactTokens(row.inputTokens)}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#3f3f46]">
          {row.outputTokens > 0 ? formatCompactTokens(row.outputTokens) : "—"}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#8e8e94]">
          {row.cacheWriteTokens > 0 ? formatCompactTokens(row.cacheWriteTokens) : "0"}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#3f3f46]">
          {row.cacheReadTokens > 0 ? formatCompactTokens(row.cacheReadTokens) : "0"}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#3f3f46]">
          {isFail ? "—" : `${row.cacheHitRate.toFixed(1)}%`}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right font-semibold text-[#1f7a4c]">
          {isFail ? "$0.00" : microToUsd(row.costMicro)}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#d97706]">
          {formatMs(row.ttftMs)}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#e85d2a]">
          {formatMs(row.durationMs)}
        </td>
        <td className="whitespace-nowrap px-3 py-2.5 text-right text-[#52525b]">
          {row.tokensPerSec > 0 ? `${row.tokensPerSec} tok/s` : "—"}
        </td>
        <td className="whitespace-nowrap px-4 py-2.5 text-right font-sans">
          {isFail ? (
            <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2 py-0.5 text-[11px] font-semibold text-rose-700">
              <span>{t("Failed", "失败")}</span>
              <ChevronDown
                className={`h-3 w-3 transition-transform ${isExpanded ? "rotate-180" : ""}`}
              />
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#1f7a4c]">
              <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
              <span>{t("OK", "成功")}</span>
            </span>
          )}
        </td>
      </tr>

      {/* 仅失败请求允许展开错误详情（成功请求不记录详情） */}
      {isFail && isExpanded && row.errorDetail && (
        <tr className="bg-rose-50/75 font-sans">
          <td colSpan={12} className="px-5 py-3">
            <div className="flex flex-wrap items-start justify-between gap-3 rounded-[12px] border border-rose-200/80 bg-white px-4 py-3 text-[12px]">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex items-center gap-1 rounded bg-rose-100 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-rose-800">
                    HTTP {row.errorDetail.httpStatus}
                  </span>
                  <code className="font-mono text-[11.5px] font-semibold text-[#141416]">
                    {row.errorDetail.errorCode}
                  </code>
                  <span className="rounded-full bg-[#f4f4f5] px-2 py-0.5 text-[10.5px] font-medium text-[#52525b]">
                    {row.errorDetail.retryable ? t("Retryable", "可重试") : t("Non-retryable", "不可重试")}
                  </span>
                </div>
                <p className="text-[#3f3f46]">{row.errorDetail.message}</p>
              </div>
              <span className="font-mono text-[11px] text-[#8e8e94]">
                {row.errorDetail.requestId}
              </span>
            </div>
          </td>
        </tr>
      )}
    </>
  )
}
