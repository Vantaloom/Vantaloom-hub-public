import { useEffect, useId, useMemo, useState } from "react"
import { motion } from "motion/react"
import {
  Activity,
  AlertCircle,
  ArrowUpRight,
  BarChart3,
  CheckCircle2,
  Coins,
  Cpu,
  Globe,
  MessageSquareWarning,
  RefreshCw,
  Server,
  ShieldAlert,
  Zap,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  CookieShapeSvg,
  PRISM_EASE_OUT_BACK,
  PRISM_EASE_STANDARD,
  PRISM_SPRING_PRESS,
  PrismCard,
  PrismSelect,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { microToUsd } from "../../lib/hubApi"
import {
  fetchAdminChannelSla,
  fetchAdminIssues,
  fetchAdminStats,
  fetchAdminTelemetry,
  fetchAdminUsageAnalytics,
  type AdminStats,
  type AdminUsageAnalytics,
  type ChannelSlaItem,
} from "../../lib/adminApi"

type FoldMode = "mobile" | "medium" | "desktop"

function fmtCompactCount(n: number): { value: string; unit: string } {
  if (n >= 1_000_000) return { value: (n / 1_000_000).toFixed(2), unit: "M" }
  if (n >= 10_000) return { value: (n / 1_000).toFixed(1), unit: "K" }
  return { value: n.toLocaleString(), unit: "" }
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}

function fmtClock(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "--:--"
  const mm = String(d.getMonth() + 1).padStart(2, "0")
  const dd = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  return `${mm}/${dd} ${hh}:${mi}`
}

// ── Edge-to-edge bottom area wave (identical visual DNA to Personal Dashboard) ──
function FullBleedWaveSvg({
  series,
  color,
  height = 78,
}: {
  series: number[]
  color: string
  height?: number
}) {
  const gradId = useId()
  const vals = series.length >= 2 ? series : [0, 0, 0, 0, 0, 0]
  const max = Math.max(...vals, 1)
  const min = Math.min(...vals, 0)
  const span = Math.max(max - min, 1)
  const w = 240
  const h = 80
  const coords = vals.map((v, idx) => ({
    x: (idx / (vals.length - 1)) * w,
    y: h - 10 - ((v - min) / span) * (h - 22),
  }))

  let line = `M ${coords[0]!.x.toFixed(1)},${coords[0]!.y.toFixed(1)}`
  for (let i = 0; i < coords.length - 1; i++) {
    const p0 = coords[i]!
    const p1 = coords[i + 1]!
    const cx = ((p0.x + p1.x) / 2).toFixed(1)
    line += ` C ${cx},${p0.y.toFixed(1)} ${cx},${p1.y.toFixed(1)} ${p1.x.toFixed(1)},${p1.y.toFixed(1)}`
  }
  const area = `${line} L ${w},${h} L 0,${h} Z`

  return (
    <div
      className="pointer-events-none absolute inset-x-0 bottom-0"
      style={{ height }}
      aria-hidden="true"
    >
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className="block h-full w-full">
        <defs>
          <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity="0.22" />
            <stop offset="100%" stopColor={color} stopOpacity="0.04" />
          </linearGradient>
        </defs>
        <path d={area} fill={`url(#${gradId})`} />
        <path
          d={line}
          fill="none"
          stroke={color}
          strokeWidth="2.4"
          vectorEffect="non-scaling-stroke"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </div>
  )
}

// ── Channel SLA Diagnostic Card (modeled on user's reference screenshot) ─────
function ChannelSlaCard({
  ch,
  nextRefreshSec,
}: {
  ch: ChannelSlaItem
  nextRefreshSec: number
}) {
  const { t } = useLocale()

  const statusStyle =
    ch.status === "outage"
      ? {
          label: t("SLA Alert", "渠道告警"),
          pill: "bg-rose-50 text-rose-600",
          iconBg: "bg-rose-50 text-rose-600",
          availColor: "#e11d48",
          barColor: "#e11d48",
        }
      : ch.status === "degraded"
        ? {
            label: t("Degraded", "性能降级"),
            pill: "bg-amber-50 text-amber-700",
            iconBg: "bg-amber-50 text-amber-700",
            availColor: "#d97706",
            barColor: "#d97706",
          }
        : {
            label: t("Operational", "正常运行"),
            pill: "bg-emerald-50 text-[#1f7a4c]",
            iconBg: "bg-emerald-50 text-[#1f7a4c]",
            availColor: "#16a34a",
            barColor: "#10b981",
          }

  const hasWindowSamples = ch.samples1h > 0
  const isNonStreaming = Boolean(ch.nonStreaming)
  const sampleWin = ch.sampleWindow ?? (hasWindowSamples ? "1h" : "none")

  const windowHeading =
    sampleWin === "1h"
      ? t("RECENT PERFORMANCE · LAST HOUR", "近 1 小时实时表现")
      : sampleWin === "24h"
        ? t("RECENT PERFORMANCE · LAST 24H", "近 24 小时表现（1h 无调用）")
        : sampleWin === "7d"
          ? t("RECENT PERFORMANCE · LAST 7D", "近 7 天表现（24h 无调用）")
          : t("RECENT PERFORMANCE · NO TRAFFIC", "近期暂无真实调用")

  const windowTagShort =
    sampleWin === "1h"
      ? t("1h", "近 1 小时")
      : sampleWin === "24h"
        ? t("24h", "近 24 小时")
        : sampleWin === "7d"
          ? t("7d", "近 7 天")
          : t("7d", "近 7 天")

  const maxTpsBar = Math.max(...ch.tpsBars, 1)
  const durationPct =
    hasWindowSamples && ch.avgRequestDurationSec > 0
      ? Math.min(100, Math.max(8, (ch.avgRequestDurationSec / 15) * 100))
      : 0
  const successPct = Math.min(100, Math.max(0, ch.successRate1hPct))
  const hasTtft = !isNonStreaming && hasWindowSamples && ch.firstTokenP50Sec > 0
  const ttftPct = hasTtft ? Math.min(100, Math.max(8, (ch.firstTokenP50Sec / 5) * 100)) : 0
  const ttftColor =
    ch.firstTokenP50Sec >= 2.2 ? "#e11d48" : ch.firstTokenP50Sec >= 1.4 ? "#f59e0b" : "#10b981"

  return (
    <PrismCard className="flex flex-col justify-between p-5">
      {/* 1. 顶部渠道标识 + 状态徽标 */}
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <span
            className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-[13px] ${statusStyle.iconBg}`}
          >
            <Cpu className="h-5 w-5" />
          </span>
          <div className="min-w-0">
            <h4 className="truncate text-[15.5px] font-bold tracking-[-0.015em] text-[#141416]">
              {ch.name}
            </h4>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] font-medium">
              <span className="rounded-[6px] bg-emerald-50 px-1.5 py-0.5 text-[#1f7a4c]">
                {ch.protocol}
              </span>
              <span className="truncate font-mono text-[#8e8e94]">{ch.modelTag}</span>
              <span className="rounded-[6px] bg-[#f4f5f7] px-1.5 py-0.5 text-[#52525b]">
                {ch.vendorTag}
              </span>
            </div>
          </div>
        </div>

        <span
          className={`shrink-0 rounded-full px-3 py-1 text-[11.5px] font-bold ${statusStyle.pill}`}
        >
          {statusStyle.label}
        </span>
      </div>

      {/* 2. 双延迟子卡（对话延迟 / 接口 Ping） */}
      <div className="mt-4 grid grid-cols-2 gap-2.5">
        <div className="rounded-[16px] border border-black/[0.04] bg-[#fafafa] px-3.5 py-3">
          <p className="flex items-center gap-1 text-[10.5px] font-semibold uppercase tracking-[0.04em] text-[#8e8e94]">
            <Zap className="h-3 w-3 shrink-0" />
            <span className="truncate">{t("Dialog Latency", "对话延迟")}</span>
          </p>
          <p className="mt-1.5 font-mono text-[20px] font-bold leading-none text-[#141416]">
            {ch.dialogLatencyMs > 0 ? (
              <>
                {ch.dialogLatencyMs}
                <span className="ml-1 text-[12px] font-medium text-[#8e8e94]">ms</span>
              </>
            ) : (
              <span className="text-[#8e8e94]">—</span>
            )}
          </p>
        </div>

        <div className="rounded-[16px] border border-black/[0.04] bg-[#fafafa] px-3.5 py-3">
          <p className="flex items-center gap-1 text-[10.5px] font-semibold uppercase tracking-[0.04em] text-[#8e8e94]">
            <Globe className="h-3 w-3 shrink-0" />
            <span className="truncate">{t("Endpoint Ping", "接口延迟")}</span>
          </p>
          <p className="mt-1.5 font-mono text-[20px] font-bold leading-none text-[#141416]">
            {ch.endpointPingMs > 0 ? (
              <>
                {ch.endpointPingMs}
                <span className="ml-1 text-[12px] font-medium text-[#8e8e94]">ms</span>
              </>
            ) : (
              <span className="text-[#8e8e94]">—</span>
            )}
          </p>
        </div>
      </div>

      {/* 3. 近 7 天可用率大字 */}
      <div className="mt-4 flex items-baseline justify-between gap-2 border-t border-black/[0.05] pt-3.5">
        <span className="text-[11.5px] font-semibold tracking-[0.04em] text-[#71717a]">
          {t("AVAILABILITY · 7 DAYS", "近 7 天可用率")}
        </span>
        <span
          className="font-mono text-[28px] font-bold leading-none tracking-[-0.03em]"
          style={{ color: statusStyle.availColor }}
        >
          {ch.availability7dPct.toFixed(2)}
          <span className="ml-0.5 text-[15px] font-semibold">%</span>
        </span>
      </div>

      {/* 4. 实时/近期表现（自适应 1h -> 24h -> 7d；AVG TPS 柱条 + 3 项指标进度条） */}
      <div className="mt-3 space-y-2.5">
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[#52525b]">
            <BarChart3 className="h-3.5 w-3.5 text-[#1f7a4c]" />
            <span>{windowHeading}</span>
          </span>
          <span className="font-mono text-[#8e8e94]">
            {t("Updated", "更新")} {fmtClock(ch.updatedAt)}
          </span>
        </div>

        <div className="flex items-end justify-between gap-3">
          <div className="shrink-0">
            <p className="text-[10.5px] font-semibold uppercase tracking-[0.04em] text-[#8e8e94]">
              {t("AVG TPS", "平均吐字速度")}
            </p>
            {isNonStreaming ? (
              <p className="mt-1 text-[12.5px] font-semibold text-[#8e8e94]">
                {t("N/A (Non-streaming)", "不适用（非流式）")}
              </p>
            ) : ch.avgTps > 0 ? (
              <p className="mt-0.5 font-mono text-[18px] font-bold leading-none text-[#141416]">
                {ch.avgTps.toFixed(1)}
                <span className="ml-1 text-[11.5px] font-medium text-[#8e8e94]">token/s</span>
              </p>
            ) : (
              <p className="mt-0.5 font-mono text-[18px] font-bold leading-none text-[#8e8e94]">—</p>
            )}
          </div>

          <div className="flex h-[32px] flex-1 max-w-[190px] items-end gap-1">
            {ch.tpsBars.map((val, i) => {
              const active = !isNonStreaming && val > 0
              const pct = active ? Math.max(18, Math.min(100, Math.round((val / maxTpsBar) * 100))) : 12
              return (
                <span
                  key={i}
                  title={active ? `${val} token/s` : t("Idle", "无采样")}
                  style={{
                    height: `${pct}%`,
                    backgroundColor: active ? statusStyle.barColor : "rgba(20, 20, 22, 0.08)",
                  }}
                  className="flex-1 rounded-[3px] opacity-90"
                />
              )
            })}
          </div>
        </div>

        {/* 3 条简洁进度条 */}
        <div className="space-y-2 pt-0.5">
          <div>
            <div className="mb-1 flex items-center justify-between text-[11px]">
              <span className="font-medium text-[#71717a]">{t("Avg Request Duration", "平均请求耗时")}</span>
              <span className="font-mono font-bold text-[#141416]">
                {hasWindowSamples && ch.avgRequestDurationSec > 0 ? `${ch.avgRequestDurationSec.toFixed(2)}s` : "—"}
              </span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-black/[0.06]">
              <div
                className="h-full rounded-full bg-[#94a3b8]"
                style={{ width: `${durationPct}%` }}
              />
            </div>
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between text-[11px]">
              <span className="font-medium text-[#71717a]">{t("Success Rate", "成功率")}</span>
              <span
                className="font-mono font-bold"
                style={{ color: successPct >= 98 ? "#16a34a" : successPct >= 95 ? "#d97706" : "#e11d48" }}
              >
                {successPct.toFixed(1)}%
              </span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-black/[0.06]">
              <div
                className="h-full rounded-full"
                style={{
                  width: `${successPct}%`,
                  backgroundColor: successPct >= 98 ? "#10b981" : successPct >= 95 ? "#f59e0b" : "#e11d48",
                }}
              />
            </div>
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between text-[11px]">
              <span className="font-medium text-[#71717a]">{t("First Token (P50)", "首字时间 (P50)")}</span>
              <span className="font-mono font-bold text-[#141416]">
                {isNonStreaming
                  ? t("N/A", "不适用")
                  : hasTtft
                    ? `${ch.firstTokenP50Sec.toFixed(2)}s`
                    : "—"}
              </span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-black/[0.06]">
              <div
                className="h-full rounded-full"
                style={{ width: `${ttftPct}%`, backgroundColor: ttftColor }}
              />
            </div>
          </div>
        </div>

        <p className="font-mono text-[11px] text-[#8e8e94]">
          {hasWindowSamples
            ? `${ch.samples1h.toLocaleString()} ${t(`samples (${windowTagShort})`, `次真实调用采样（${windowTagShort}）`)}`
            : t("No real samples in last 7 days", "近 7 天暂无真实调用采样")}
        </p>
      </div>

      {/* 5. 底部 60 点历史状态胶囊条（PAST -> NOW，无异常/空闲默认展示 100% 绿条，仅真实故障标黄/红） */}
      <div className="mt-4 border-t border-black/[0.05] pt-3">
        <div className="mb-2 flex items-center justify-between text-[10.5px] font-semibold tracking-[0.04em] text-[#8e8e94]">
          <span>
            {t(`HISTORY (${windowTagShort} · 60 PTS)`, `历史状态（${windowTagShort} · 60 点）`)}
          </span>
          <span className="font-mono">
            {t(`NEXT UPDATE IN ${nextRefreshSec}S`, `${nextRefreshSec}s 后刷新`)}
          </span>
        </div>

        <div className="flex h-[24px] items-end gap-[2px]">
          {ch.history60.map((state, idx) => {
            const hClass =
              state === "down"
                ? "h-[36%] bg-[#ef4444]"
                : state === "degraded"
                  ? "h-[60%] bg-[#f59e0b]"
                  : "h-full bg-[#10b981]"
            const tip =
              state === "down"
                ? t("Failed", "异常")
                : state === "degraded"
                  ? t("Degraded", "降级")
                  : t("Healthy", "正常")
            return (
              <span
                key={idx}
                title={`#${idx + 1}: ${tip}`}
                className={`flex-1 rounded-full transition-opacity hover:opacity-75 ${hClass}`}
              />
            )
          })}
        </div>

        <div className="mt-1.5 flex items-center justify-between font-mono text-[10px] tracking-[0.05em] text-[#a1a1aa]">
          <span>PAST</span>
          <span>NOW</span>
        </div>
      </div>
    </PrismCard>
  )
}

// ── Compact Today's Token Donut Chart ────────────────────────────────────────
interface DonutSlice {
  id: string
  label: string
  tokens: number
  color: string
  pct: number
}

function TodayTokenDonut({
  totalTokens,
  slices,
  hoveredId,
  onHover,
}: {
  totalTokens: number
  slices: DonutSlice[]
  hoveredId: string | null
  onHover: (id: string | null) => void
}) {
  const { t } = useLocale()
  const r = 54
  const circumference = 2 * Math.PI * r
  let offset = 0

  const activeSlice = slices.find((s) => s.id === hoveredId) ?? null

  return (
    <div className="relative flex h-[148px] w-[148px] shrink-0 items-center justify-center">
      <svg viewBox="0 0 140 140" className="h-full w-full -rotate-90">
        <circle cx="70" cy="70" r={r} fill="none" stroke="#f1f2f5" strokeWidth="18" />
        {slices.map((s) => {
          const arcLen = Math.max(0, (s.pct / 100) * circumference - (slices.length > 1 ? 3 : 0))
          const dashOffset = -offset
          offset += (s.pct / 100) * circumference
          const dimmed = hoveredId !== null && hoveredId !== s.id
          return (
            <motion.circle
              key={s.id}
              cx="70"
              cy="70"
              r={r}
              fill="none"
              stroke={s.color}
              strokeWidth={hoveredId === s.id ? 21 : 18}
              strokeLinecap="butt"
              strokeDasharray={`${arcLen.toFixed(2)} ${circumference.toFixed(2)}`}
              strokeDashoffset={dashOffset.toFixed(2)}
              initial={{ opacity: 0 }}
              animate={{ opacity: dimmed ? 0.3 : 1 }}
              transition={{ duration: 0.25, ease: PRISM_EASE_STANDARD }}
              className="cursor-pointer transition-[stroke-width]"
              onMouseEnter={() => onHover(s.id)}
              onMouseLeave={() => onHover(null)}
            />
          )
        })}
      </svg>

      <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-4 text-center">
        <span className="font-mono text-[19px] font-bold leading-none tracking-[-0.03em] text-[#141416]">
          {activeSlice ? fmtTokens(activeSlice.tokens) : fmtTokens(totalTokens)}
        </span>
        <span className="mt-1 max-w-[92px] truncate text-[10.5px] font-medium text-[#8e8e94]">
          {activeSlice ? `${activeSlice.pct.toFixed(1)}%` : t("Today Tokens", "当日总 Token")}
        </span>
      </div>
    </div>
  )
}

export function AdminOverviewView({
  foldMode,
  refreshKey,
  onTriggerRefresh,
  onJumpTab,
}: {
  foldMode: FoldMode
  refreshKey: number
  onTriggerRefresh: () => void
  onJumpTab: (tab: "admin-users" | "admin-official" | "admin-commerce" | "admin-ops") => void
}) {
  const { t } = useLocale()
  const [donutDim, setDonutDim] = useState<"model" | "user" | "channel">("model")
  const [hoveredSliceId, setHoveredSliceId] = useState<string | null>(null)
  const [slaFilter, setSlaFilter] = useState<string>("worst-2")

  const [stats, setStats] = useState<AdminStats | null>(null)
  const [analytics7d, setAnalytics7d] = useState<AdminUsageAnalytics | null>(null)
  const [analytics24h, setAnalytics24h] = useState<AdminUsageAnalytics | null>(null)
  const [slaChannels, setSlaChannels] = useState<ChannelSlaItem[]>([])
  const [pendingIssues, setPendingIssues] = useState(0)
  const [recentTelemetryCount, setRecentTelemetryCount] = useState(0)
  const [loading, setLoading] = useState(true)
  const [pulseSpin, setPulseSpin] = useState(0)
  const [nextRefreshSec, setNextRefreshSec] = useState(60)

  useEffect(() => {
    let alive = true
    setLoading(true)
    const since24h = new Date(Date.now() - 24 * 3600_000).toISOString()
    void Promise.all([
      fetchAdminStats(),
      fetchAdminUsageAnalytics("7d"),
      fetchAdminUsageAnalytics("24h"),
      fetchAdminChannelSla(),
      fetchAdminIssues(),
      fetchAdminTelemetry({ since: since24h, limit: 100 }),
    ])
      .then(([s, a7, a24, slaRes, issues, tel]) => {
        if (!alive) return
        setStats(s)
        setAnalytics7d(a7)
        setAnalytics24h(a24)
        setSlaChannels(slaRes.channels)
        setPendingIssues(issues.filter((i) => i.status === "pending").length)
        setRecentTelemetryCount(tel.count)
        setNextRefreshSec(60)
      })
      .finally(() => {
        if (alive) setLoading(false)
      })
    return () => {
      alive = false
    }
  }, [refreshKey])

  // Live 60s SLA auto-refresh countdown
  useEffect(() => {
    let alive = true
    const id = window.setInterval(() => {
      setNextRefreshSec((s) => {
        if (s <= 1) {
          void fetchAdminChannelSla()
            .then((res) => {
              if (alive) setSlaChannels(res.channels)
            })
            .catch(() => {})
          return 60
        }
        return s - 1
      })
    }, 1000)
    return () => {
      alive = false
      window.clearInterval(id)
    }
  }, [])

  const totals7d = analytics7d?.totals
  const spendSeries7d = useMemo(() => {
    const pts = analytics7d?.daily ?? []
    return pts.map((p) => p.costMicro)
  }, [analytics7d])
  const reqSeries7d = useMemo(() => {
    const pts = analytics7d?.daily ?? []
    return pts.map((p) => p.requests)
  }, [analytics7d])
  const failurePct =
    totals7d && totals7d.requests > 0 ? (totals7d.failures / totals7d.requests) * 100 : 0
  const onlinePct =
    stats && stats.totalMachines > 0
      ? Math.round((stats.onlineMachines / stats.totalMachines) * 100)
      : 0

  const reqCompact = fmtCompactCount(totals7d?.requests ?? 0)

  // Sorted worst-first SLA channels (outage/degraded first, then lower availability, then active ahead of unused)
  const sortedSla = useMemo(() => {
    const rank = (st: ChannelSlaItem["status"]) => (st === "outage" ? 0 : st === "degraded" ? 1 : 2)
    return [...slaChannels].sort((a, b) => {
      if (rank(a.status) !== rank(b.status)) return rank(a.status) - rank(b.status)
      if (a.availability7dPct !== b.availability7dPct) return a.availability7dPct - b.availability7dPct
      return (b.samples7d ?? b.samples1h) - (a.samples7d ?? a.samples1h)
    })
  }, [slaChannels])
  const alertChannelCount = sortedSla.filter((c) => c.status !== "operational").length

  const visibleSlaChannels = useMemo(() => {
    if (slaFilter === "worst-2") return sortedSla.slice(0, 2)
    if (slaFilter === "all") return sortedSla
    const single = sortedSla.find((c) => c.id === slaFilter)
    return single ? [single] : sortedSla.slice(0, 2)
  }, [sortedSla, slaFilter])

  const slaOptions = useMemo(
    () => [
      {
        value: "worst-2",
        label: t("Worst 2 channels (Default)", "最差 2 个渠道（默认）"),
        dotColor: alertChannelCount > 0 ? VTL_PALETTE.rose : VTL_PALETTE.emerald,
      },
      {
        value: "all",
        label: t(`All channels (${sortedSla.length})`, `全部渠道 (${sortedSla.length})`),
      },
      ...sortedSla.map((c) => ({
        value: c.id,
        label: c.name,
        meta: `${c.availability7dPct.toFixed(1)}%`,
        dotColor:
          c.status === "outage"
            ? VTL_PALETTE.rose
            : c.status === "degraded"
              ? VTL_PALETTE.amber
              : VTL_PALETTE.emerald,
      })),
    ],
    [sortedSla, alertChannelCount, t],
  )

  // Today's (24h) Token Donut Slices (max 5 slices + Other)
  const donutPalette = [
    VTL_PALETTE.vermilion,
    VTL_PALETTE.cobalt,
    VTL_PALETTE.emerald,
    VTL_PALETTE.violet,
    VTL_PALETTE.amber,
    "#94a3b8",
  ]

  const { todayTotalTokens, donutSlices } = useMemo(() => {
    const raw =
      donutDim === "model"
        ? (analytics24h?.byModel ?? []).map((r) => ({ id: r.modelId, label: r.modelId, tokens: r.totalTokens }))
        : donutDim === "user"
          ? (analytics24h?.byUser ?? []).map((r) => ({
              id: r.userId,
              label: r.userName || r.userId,
              tokens: r.totalTokens,
            }))
          : (analytics24h?.byChannel ?? []).map((r) => ({
              id: r.channel,
              label: r.channel,
              tokens: r.totalTokens,
            }))

    const nonZero = raw.filter((r) => r.tokens > 0).sort((a, b) => b.tokens - a.tokens)
    const total = nonZero.reduce((sum, r) => sum + r.tokens, 0)
    if (total === 0) return { todayTotalTokens: 0, donutSlices: [] as DonutSlice[] }

    const top = nonZero.slice(0, 5)
    const restTokens = nonZero.slice(5).reduce((sum, r) => sum + r.tokens, 0)
    const combined =
      restTokens > 0
        ? [...top, { id: "__other__", label: t("Others", "其他"), tokens: restTokens }]
        : top

    const slices: DonutSlice[] = combined.map((item, idx) => ({
      id: item.id,
      label: item.label,
      tokens: item.tokens,
      color: donutPalette[idx % donutPalette.length]!,
      pct: (item.tokens / total) * 100,
    }))
    return { todayTotalTokens: total, donutSlices: slices }
  }, [analytics24h, donutDim, t])

  // ── 1. 集群在线状态主卡 ──
  const renderClusterHeroCard = (heightClass = "h-[206px]") => (
    <PrismCard className={`relative flex flex-col justify-between overflow-hidden p-5 sm:p-6 ${heightClass}`}>
      <motion.div
        aria-hidden="true"
        animate={{ rotate: pulseSpin * 30, scale: loading ? 1.08 : 1 }}
        transition={{ duration: 0.6, ease: PRISM_EASE_OUT_BACK }}
        className="pointer-events-none absolute -right-14 -top-16 h-[240px] w-[240px] text-[#e85d2a]/[0.095] sm:-right-16 sm:-top-20 sm:h-[275px] sm:w-[275px]"
      >
        <CookieShapeSvg lobes={12} className="h-full w-full" />
      </motion.div>

      <div className="relative flex h-full items-center justify-between gap-4">
        <div className="flex h-full min-w-0 flex-1 flex-col justify-between">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#71717a]">
              <Server className="h-3.5 w-3.5 text-[#e85d2a]" />
              <span>{t("Hub Cluster", "全站运行状态")}</span>
            </span>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-[#1f7a4c]">
              <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
              <span>
                {stats ? t(`${onlinePct}% online`, `在线率 ${onlinePct}%`) : t("Syncing", "同步中")}
              </span>
            </span>
          </div>

          <div className="my-auto py-1">
            <p className="truncate text-[23px] font-bold tracking-[-0.025em] text-[#141416] sm:text-[26px]">
              {stats ? `${stats.onlineMachines} / ${stats.totalMachines}` : "—"}
              <span className="ml-1.5 text-[15px] font-semibold text-[#71717a] sm:text-[16px]">
                {t("machines online", "台机器在线")}
              </span>
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-x-6 gap-y-1 text-[12px]">
            <button
              type="button"
              onClick={() => onJumpTab("admin-users")}
              className="text-left transition hover:opacity-75"
            >
              <span className="block text-[10.5px] text-[#8e8e94]">{t("Users", "注册用户")}</span>
              <span className="font-mono font-semibold text-[#141416]">
                {stats ? `${stats.totalUsers}` : "—"}
              </span>
            </button>
            <div>
              <span className="block text-[10.5px] text-[#8e8e94]">{t("7d Error Rate", "近 7 天异常率")}</span>
              <span
                className={`font-mono font-semibold ${
                  failurePct >= 3
                    ? "text-rose-600"
                    : failurePct >= 1.5
                      ? "text-amber-600"
                      : "text-[#1f7a4c]"
                }`}
              >
                {failurePct.toFixed(2)}%
              </span>
            </div>
          </div>
        </div>

        <motion.button
          type="button"
          whileHover={{ scale: 1.05 }}
          whileTap={{ scale: 0.91 }}
          transition={PRISM_SPRING_PRESS}
          disabled={loading}
          onClick={() => {
            setPulseSpin((s) => s + 1)
            onTriggerRefresh()
          }}
          title={t("Refresh live metrics", "刷新实时数据")}
          aria-label={t("Refresh live metrics", "刷新实时数据")}
          className="relative flex h-[74px] w-[74px] shrink-0 items-center justify-center sm:h-[84px] sm:w-[84px]"
        >
          <CookieShapeSvg
            lobes={12}
            className="h-full w-full text-[#e85d2a] drop-shadow-[0_10px_20px_rgba(232,93,42,0.34)]"
          />
          <span className="absolute inset-0 flex items-center justify-center text-white">
            <RefreshCw className={`h-6 w-6 ${loading ? "animate-spin" : ""}`} strokeWidth={2.2} />
          </span>
        </motion.button>
      </div>
    </PrismCard>
  )

  // ── 2. 7 天消费波浪卡 ──
  const renderRevenueWaveCard = (compact = false, heightClass = "h-[206px]") => (
    <div
      className={`relative flex flex-col justify-between overflow-hidden ${heightClass} ${
        compact
          ? "rounded-[20px] bg-[#f4f5f7] p-3.5"
          : "rounded-[26px] bg-white p-5 shadow-[0_0.5px_1px_rgba(0,0,0,0.05),0_2px_6px_rgba(0,0,0,0.04),0_12px_32px_-6px_rgba(0,0,0,0.08)] sm:rounded-[28px]"
      }`}
    >
      <FullBleedWaveSvg
        series={spendSeries7d}
        color={VTL_PALETTE.emerald}
        height={compact ? 58 : 84}
      />
      <div className="relative z-10 flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#52525b]">
          <Coins className="h-3.5 w-3.5 text-[#1f7a4c]" />
          <span>{t("7d Spend", "近 7 天消费")}</span>
        </span>
        {!compact && (
          <span className="rounded-full bg-emerald-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#1f7a4c]">
            7d
          </span>
        )}
      </div>
      <div className="relative z-10 mb-auto mt-2.5">
        <span
          className={`${
            compact ? "text-[22px]" : "text-[30px]"
          } font-bold leading-none tracking-[-0.03em] text-[#141416]`}
        >
          {totals7d ? microToUsd(totals7d.costMicro) : "—"}
        </span>
        <p className="mt-1.5 text-[11.5px] text-[#71717a]">
          {totals7d ? t(`${totals7d.failures} failed`, `失败 ${totals7d.failures} 次`) : "—"}
        </p>
      </div>
    </div>
  )

  // ── 3. 7 天调用量波浪卡 ──
  const renderTrafficWaveCard = (compact = false, heightClass = "h-[206px]") => (
    <div
      className={`relative flex flex-col justify-between overflow-hidden ${heightClass} ${
        compact
          ? "rounded-[20px] bg-[#f4f5f7] p-3.5"
          : "rounded-[26px] bg-white p-5 shadow-[0_0.5px_1px_rgba(0,0,0,0.05),0_2px_6px_rgba(0,0,0,0.04),0_12px_32px_-6px_rgba(0,0,0,0.08)] sm:rounded-[28px]"
      }`}
    >
      <FullBleedWaveSvg
        series={reqSeries7d}
        color={VTL_PALETTE.violet}
        height={compact ? 58 : 84}
      />
      <div className="relative z-10 flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#52525b]">
          <Zap className="h-3.5 w-3.5 text-[#7c3aed]" />
          <span>{t("7d Calls", "近 7 天调用")}</span>
        </span>
        {!compact && (
          <span className="rounded-full bg-violet-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#7c3aed]">
            7d
          </span>
        )}
      </div>
      <div className="relative z-10 mb-auto mt-2.5">
        <div className="flex items-baseline gap-1">
          <span
            className={`${
              compact ? "text-[22px]" : "text-[30px]"
            } font-bold leading-none tracking-[-0.03em] text-[#141416]`}
          >
            {totals7d ? reqCompact.value : "—"}
          </span>
          <span className="text-[12.5px] font-semibold text-[#71717a]">
            {reqCompact.unit} {t("req", "次")}
          </span>
        </div>
        <p className="mt-1.5 text-[11.5px] text-[#71717a]">
          {totals7d ? `${fmtTokens(totals7d.totalTokens)} Tokens` : "—"}
        </p>
      </div>
    </div>
  )

  // ── 4. 两条「需要处理」横条 ──
  const renderActionStrip = (
    title: string,
    count: number,
    unitLabel: string,
    emptyText: string,
    accent: string,
    Icon: typeof MessageSquareWarning,
  ) => {
    const hasItems = count > 0
    return (
      <PrismCard
        onClick={() => onJumpTab("admin-ops")}
        className="group flex items-center justify-between gap-4 px-5 py-4"
      >
        <div className="flex min-w-0 items-center gap-3.5">
          <span
            className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[13px]"
            style={{
              backgroundColor: hasItems ? `${accent}16` : "#ecfdf5",
              color: hasItems ? accent : VTL_PALETTE.emerald,
            }}
          >
            {hasItems ? <Icon className="h-4.5 w-4.5" /> : <CheckCircle2 className="h-4.5 w-4.5" />}
          </span>
          <div className="min-w-0">
            <p className="text-[12.5px] font-semibold text-[#71717a]">{title}</p>
            <p className="mt-0.5 text-[17px] font-bold tracking-[-0.02em] text-[#141416]">
              {hasItems ? (
                <>
                  <span className="font-mono" style={{ color: accent }}>
                    {count}
                  </span>{" "}
                  <span className="text-[14px] font-semibold">{unitLabel}</span>
                </>
              ) : (
                <span className="text-[14.5px] font-semibold text-[#1f7a4c]">{emptyText}</span>
              )}
            </p>
          </div>
        </div>

        <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#f4f5f7] px-3 py-1.5 text-[12px] font-semibold text-[#141416] transition group-hover:bg-[#141416] group-hover:text-white">
          <span>{hasItems ? t("Handle", "去处理") : t("View", "查看")}</span>
          <ArrowUpRight className="h-3.5 w-3.5" />
        </span>
      </PrismCard>
    )
  }

  // ── 5. 各个模型渠道 SLA 告警模块（默认展示最差 2 个 + 下拉切换） ──
  const renderChannelSlaSection = () => (
    <section className="space-y-3">
      <div className="flex flex-col gap-2.5 px-1 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          <ShieldAlert
            className={`h-4 w-4 ${alertChannelCount > 0 ? "text-rose-600" : "text-[#1f7a4c]"}`}
          />
          <h3 className="text-[14.5px] font-semibold text-[#141416]">
            {t("Model Channel SLA Alerts", "模型渠道 SLA 告警")}
          </h3>
          <span
            className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
              sortedSla.length === 0
                ? "bg-[#f4f5f7] text-[#71717a]"
                : alertChannelCount > 0
                  ? "bg-rose-50 text-rose-600"
                  : "bg-emerald-50 text-[#1f7a4c]"
            }`}
          >
            {sortedSla.length === 0
              ? t("No channels configured", "暂未配置渠道")
              : alertChannelCount > 0
                ? t(`${alertChannelCount} degraded / alerting`, `${alertChannelCount} 个渠道告警`)
                : t("All channels healthy", "全部渠道正常")}
          </span>
        </div>

        {sortedSla.length > 0 && (
          <div className="w-full sm:w-[230px]">
            <PrismSelect
              fullWidth
              align="right"
              ariaLabel={t("Select SLA channels to display", "切换显示的 SLA 渠道")}
              value={slaFilter}
              onChange={setSlaFilter}
              options={slaOptions}
            />
          </div>
        )}
      </div>

      {visibleSlaChannels.length === 0 ? (
        <PrismCard className="px-5 py-10 text-center text-[13px] text-[#8e8e94]">
          {t("No official model channels or Jev upstreams configured yet.", "暂未配置官方模型供应商或 Jev 上游渠道。")}
        </PrismCard>
      ) : (
        <div
          className={`grid grid-cols-1 gap-4 ${
            visibleSlaChannels.length > 1 ? "lg:grid-cols-2" : ""
          }`}
        >
          {visibleSlaChannels.map((ch) => (
            <motion.div
              key={ch.id}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.22, ease: EASE_GALLERY }}
            >
              <ChannelSlaCard ch={ch} nextRefreshSec={nextRefreshSec} />
            </motion.div>
          ))}
        </div>
      )}
    </section>
  )

  // ── 6. 紧凑「当日总消耗 Token 圆环饼图」（支持按模型 / 按用户 / 按渠道） ──
  const renderTodayTokenDonutCard = () => (
    <PrismCard className="p-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Activity className="h-4 w-4 text-[#1c57e8]" />
          <h3 className="text-[14px] font-semibold text-[#141416]">
            {t("Today Token Usage", "当日总消耗 Token")}
          </h3>
          <span className="font-mono text-[13px] font-bold text-[#141416]">
            {fmtTokens(todayTotalTokens)}
          </span>
        </div>

        <div className="inline-flex rounded-full bg-[#f4f4f5] p-0.5">
          {(
            [
              { id: "model" as const, label: t("By Model", "按模型") },
              { id: "user" as const, label: t("By User", "按用户") },
              { id: "channel" as const, label: t("By Channel", "按渠道") },
            ] as const
          ).map((d) => (
            <button
              key={d.id}
              type="button"
              onClick={() => {
                setDonutDim(d.id)
                setHoveredSliceId(null)
              }}
              className={`relative rounded-full px-3 py-1 text-[11.5px] font-semibold transition ${
                donutDim === d.id ? "text-white" : "text-[#52525b] hover:text-[#141416]"
              }`}
            >
              {donutDim === d.id && (
                <motion.span
                  layoutId="admin-donut-dim"
                  transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
                  className="absolute inset-0 rounded-full bg-[#141416]"
                />
              )}
              <span className="relative z-10">{d.label}</span>
            </button>
          ))}
        </div>
      </div>

      {donutSlices.length === 0 ? (
        <div className="py-8 text-center text-[12.5px] text-[#8e8e94]">
          {t("No token consumption recorded today.", "今日暂无 Token 消耗记录。")}
        </div>
      ) : (
        <div className="mt-4 flex flex-col items-center gap-5 sm:flex-row sm:items-center sm:gap-7">
          <TodayTokenDonut
            totalTokens={todayTotalTokens}
            slices={donutSlices}
            hoveredId={hoveredSliceId}
            onHover={setHoveredSliceId}
          />

          <div className="grid w-full min-w-0 flex-1 grid-cols-1 gap-2 sm:grid-cols-2">
            {donutSlices.map((s) => {
              const highlighted = hoveredSliceId === s.id
              return (
                <div
                  key={s.id}
                  onMouseEnter={() => setHoveredSliceId(s.id)}
                  onMouseLeave={() => setHoveredSliceId(null)}
                  className={`flex items-center justify-between gap-2.5 rounded-[12px] px-3 py-2 transition ${
                    highlighted ? "bg-[#f4f5f7]" : "bg-[#fafafa] hover:bg-[#f4f5f7]"
                  }`}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className="h-2.5 w-2.5 shrink-0 rounded-full"
                      style={{ backgroundColor: s.color }}
                    />
                    <span className="truncate text-[12.5px] font-semibold text-[#141416]">
                      {s.label}
                    </span>
                  </div>
                  <div className="flex shrink-0 items-baseline gap-2 font-mono text-[12px]">
                    <span className="font-bold text-[#141416]">{fmtTokens(s.tokens)}</span>
                    <span className="w-[40px] text-right text-[11px] text-[#8e8e94]">
                      {s.pct.toFixed(1)}%
                    </span>
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}
    </PrismCard>
  )

  if (foldMode === "mobile") {
    return (
      <div className="space-y-4">
        {renderClusterHeroCard("h-[192px]")}

        <PrismCard className="p-4">
          <div className="mb-3 flex items-center justify-between">
            <span className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#141416]">
              <Coins className="h-4 w-4 text-[#1f7a4c]" />
              <span>{t("7d Overview", "近 7 天消费与调用")}</span>
            </span>
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            {renderRevenueWaveCard(true, "h-[156px]")}
            {renderTrafficWaveCard(true, "h-[156px]")}
          </div>
        </PrismCard>

        <div className="space-y-3">
          {renderActionStrip(
            t("Pending Issues", "待处理工单"),
            pendingIssues,
            t("open tickets", "条待处理"),
            t("All caught up", "暂无待办工单"),
            VTL_PALETTE.amber,
            MessageSquareWarning,
          )}
          {renderActionStrip(
            t("Client Errors (24h)", "近 24 小时异常上报"),
            recentTelemetryCount,
            t("error reports", "条客户端报错"),
            t("No errors in 24h", "近 24 小时无报错"),
            VTL_PALETTE.rose,
            AlertCircle,
          )}
        </div>

        {renderChannelSlaSection()}
        {renderTodayTokenDonutCard()}
      </div>
    )
  }

  if (foldMode === "medium") {
    return (
      <div className="space-y-4">
        {renderClusterHeroCard("h-[198px]")}
        <div className="grid grid-cols-2 gap-4">
          {renderRevenueWaveCard(false, "h-[188px]")}
          {renderTrafficWaveCard(false, "h-[188px]")}
        </div>
        <div className="grid grid-cols-2 gap-4">
          {renderActionStrip(
            t("Pending Issues", "待处理工单"),
            pendingIssues,
            t("open tickets", "条待处理"),
            t("All caught up", "暂无待办工单"),
            VTL_PALETTE.amber,
            MessageSquareWarning,
          )}
          {renderActionStrip(
            t("Client Errors (24h)", "近 24 小时异常上报"),
            recentTelemetryCount,
            t("error reports", "条客户端报错"),
            t("No errors in 24h", "近 24 小时无报错"),
            VTL_PALETTE.rose,
            AlertCircle,
          )}
        </div>
        {renderChannelSlaSection()}
        {renderTodayTokenDonutCard()}
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-4 gap-4">
        <div className="col-span-2">{renderClusterHeroCard("h-[206px]")}</div>
        <div className="col-span-1">{renderRevenueWaveCard(false, "h-[206px]")}</div>
        <div className="col-span-1">{renderTrafficWaveCard(false, "h-[206px]")}</div>
      </div>

      <div className="grid grid-cols-2 gap-4">
        {renderActionStrip(
          t("Pending Issues", "待处理工单"),
          pendingIssues,
          t("open tickets", "条待处理"),
          t("All caught up", "暂无待办工单"),
          VTL_PALETTE.amber,
          MessageSquareWarning,
        )}
        {renderActionStrip(
          t("Client Errors (24h)", "近 24 小时异常上报"),
          recentTelemetryCount,
          t("error reports", "条客户端报错"),
          t("No errors in 24h", "近 24 小时无报错"),
          VTL_PALETTE.rose,
          AlertCircle,
        )}
      </div>

      {renderChannelSlaSection()}
      {renderTodayTokenDonutCard()}
    </div>
  )
}
