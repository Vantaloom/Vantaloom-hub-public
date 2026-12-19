import { useCallback, useEffect, useMemo, useState } from "react"
import {
  Activity,
  ArrowDownLeft,
  ArrowUpRight,
  Database,
  FileText,
  Radio,
  RefreshCw,
  Server,
  ShieldAlert,
} from "lucide-react"

import { PrismCard, PrismConfirmDialog } from "../prism/PrismPrimitives"
import {
  fetchOpsLogs,
  fetchOpsOverview,
  fetchOpsSecurityLogs,
  fetchOpsTraffic,
  revokeAllHubTokens,
  type OpsEdgeBridgeInfo,
  type OpsOverview,
  type OpsSecurityEvent,
  type OpsTrafficSnapshot,
} from "../../lib/opsApi"
import {
  formatAuditEventLabel,
  formatBytesText,
  formatRateText,
  formatTimeShort,
  formatUptime,
  type AuditCategory,
  type OpsToastFn,
} from "./opsFormatters"

interface Props {
  overview: OpsOverview
  activeTraffic: OpsTrafficSnapshot | null
  activeEdge: OpsEdgeBridgeInfo | null
  onTrafficUpdated: (tr: OpsTrafficSnapshot) => void
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

export function OpsMonitorTab({
  overview,
  activeTraffic,
  activeEdge,
  onTrafficUpdated,
  onOverviewUpdated,
  showToast,
}: Props) {
  const [logMode, setLogMode] = useState<"security" | "runtime">("security")
  const [secCategory, setSecCategory] = useState<AuditCategory>("anomaly")
  const [onlyFailedSec, setOnlyFailedSec] = useState(false)
  const [secEvents, setSecEvents] = useState<OpsSecurityEvent[]>([])
  const [runtimeLines, setRuntimeLines] = useState<string[]>([])
  const [logsBusy, setLogsBusy] = useState(false)
  const [confirmGlobalRevoke, setConfirmGlobalRevoke] = useState(false)
  const [globalRevokeBusy, setGlobalRevokeBusy] = useState(false)

  const refreshMonitorAndLogs = useCallback(
    async (silent = false) => {
      if (!silent) setLogsBusy(true)
      try {
        const [tr, sec, runLogs] = await Promise.all([
          fetchOpsTraffic(),
          fetchOpsSecurityLogs(onlyFailedSec, secCategory),
          logMode === "runtime" ? fetchOpsLogs(200) : Promise.resolve(null),
        ])
        onTrafficUpdated(tr)
        setSecEvents(sec)
        if (runLogs) setRuntimeLines(runLogs.lines)
      } catch (err) {
        if (!silent) showToast("err", err instanceof Error ? err.message : "刷新监控与审计数据失败")
      } finally {
        if (!silent) setLogsBusy(false)
      }
    },
    [onlyFailedSec, secCategory, logMode, onTrafficUpdated, showToast],
  )

  useEffect(() => {
    void refreshMonitorAndLogs(false)
    const timer = window.setInterval(() => {
      void refreshMonitorAndLogs(true)
    }, 2500)
    return () => window.clearInterval(timer)
  }, [refreshMonitorAndLogs])

  const maxChannelBytes = useMemo(() => {
    let m = 1
    for (const c of activeTraffic?.channels ?? []) {
      if (c.totalBytes > m) m = c.totalBytes
    }
    return m
  }, [activeTraffic])

  const handleGlobalRevoke = async () => {
    setGlobalRevokeBusy(true)
    try {
      const res = await revokeAllHubTokens()
      setConfirmGlobalRevoke(false)
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", `已全站应急吊销所有会话（当前代际 v${res.globalTokenVersion}）`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "全站会话吊销失败")
    } finally {
      setGlobalRevokeBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
        <PrismCard className="flex h-[114px] flex-col justify-between p-4">
          <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
            <span>当前活跃总连接</span>
            <Radio className="h-4 w-4 text-[#1f7a4c]" />
          </div>
          <div className="text-[20px] font-bold tracking-tight text-[#141416]">
            {activeTraffic?.totalActiveConns ?? 0} 条连接
          </div>
          <div className="truncate text-[11.5px] text-[#71717a]">
            信令在线机器 {activeTraffic?.signalingOnline ?? overview.counts.onlineMachines} 台
          </div>
        </PrismCard>

        <PrismCard className="flex h-[114px] flex-col justify-between p-4">
          <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
            <span>实时总吞吐速率</span>
            <Activity className="h-4 w-4 text-[#1c57e8]" />
          </div>
          <div className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
            {formatRateText(activeTraffic?.totalBps ?? 0)}
          </div>
          <div className="flex items-center gap-2.5 truncate font-mono text-[11px] text-[#71717a]">
            <span className="inline-flex items-center gap-0.5">
              <ArrowDownLeft className="h-3 w-3 text-[#1f7a4c]" />
              {formatRateText(activeTraffic?.totalRxBps ?? 0)}
            </span>
            <span className="inline-flex items-center gap-0.5">
              <ArrowUpRight className="h-3 w-3 text-[#1c57e8]" />
              {formatRateText(activeTraffic?.totalTxBps ?? 0)}
            </span>
          </div>
        </PrismCard>

        <PrismCard className="flex h-[114px] flex-col justify-between p-4">
          <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
            <span>累计转发与运行</span>
            <Database className="h-4 w-4 text-[#7c3aed]" />
          </div>
          <div className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
            {formatBytesText(activeTraffic?.totalBytes ?? 0)}
          </div>
          <div className="truncate text-[11.5px] text-[#71717a]">
            在线 {formatUptime(overview.uptimeSec)} · 库 {formatBytesText(overview.dbSizeBytes)}
          </div>
        </PrismCard>

        <PrismCard className="flex h-[114px] flex-col justify-between p-4">
          <div className="flex items-center justify-between text-[12px] font-semibold text-[#71717a]">
            <span>渠道与鉴权异常</span>
            <ShieldAlert className="h-4 w-4 text-[#e85d2a]" />
          </div>
          <div className="flex items-baseline justify-between gap-2">
            <span className="font-mono text-[20px] font-bold tracking-tight text-[#141416]">
              {(activeTraffic?.totalErrors ?? 0) + overview.security.failedEvents24h} 次
            </span>
            <button
              type="button"
              onClick={() => setConfirmGlobalRevoke(true)}
              className="rounded-full bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-600 transition hover:bg-rose-100"
            >
              全站吊销
            </button>
          </div>
          <div className="truncate text-[11.5px] text-[#71717a]">
            渠道拦截 {activeTraffic?.totalErrors ?? 0} · 24h 登录失败 {overview.security.failedEvents24h}
          </div>
        </PrismCard>
      </div>

      <PrismCard className="p-5">
        <div className="border-b border-black/[0.06] pb-3.5">
          <h2 className="flex items-center gap-2 text-[14.5px] font-bold text-[#141416]">
            <Server className="h-4 w-4 text-[#1c57e8]" />
            分渠道实时连接、速率与累计统计
          </h2>
        </div>

        <div className="mt-2 divide-y divide-black/[0.05]">
          {(activeTraffic?.channels ?? []).map((ch) => {
            const ratio = Math.min(100, Math.round((ch.totalBytes / maxChannelBytes) * 100))
            return (
              <div key={ch.id} className="py-3">
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded-full bg-[#1c57e8]/10 px-2 py-0.5 text-[10px] font-bold text-[#1c57e8]">
                        接入入口
                      </span>
                      <span className="text-[13px] font-bold text-[#141416]">{ch.label}</span>
                      {ch.errorCount > 0 && (
                        <span className="rounded-full bg-rose-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-rose-600">
                          异常 {ch.errorCount}
                        </span>
                      )}
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-x-3 text-[11.5px] text-[#71717a]">
                      <span>
                        当前活跃连接：
                        <strong className="ml-0.5 font-mono text-[#141416]">{ch.activeConns}</strong>
                      </span>
                      <span>
                        累计建连：
                        <strong className="ml-0.5 font-mono text-[#52525b]">{ch.totalConns}</strong>
                      </span>
                    </div>
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-4 sm:text-right">
                    <div>
                      <div className="font-mono text-[13.5px] font-bold text-[#141416]">
                        {formatRateText(ch.totalBps)}
                      </div>
                      <div className="font-mono text-[10.5px] text-[#8e8e94]">
                        RX {formatRateText(ch.rxBps)} · TX {formatRateText(ch.txBps)}
                      </div>
                    </div>
                    <div className="min-w-[82px]">
                      <div className="font-mono text-[13px] font-semibold text-[#141416]">
                        {formatBytesText(ch.totalBytes)}
                      </div>
                      <div className="text-[10.5px] text-[#8e8e94]">累计总计</div>
                    </div>
                  </div>
                </div>
                {ch.totalBytes > 0 && (
                  <div className="mt-2 h-1 w-full overflow-hidden rounded-full bg-black/[0.05]">
                    <div
                      className="h-full rounded-full bg-[#1c57e8] transition-all duration-300"
                      style={{ width: `${Math.max(3, ratio)}%` }}
                    />
                  </div>
                )}
              </div>
            )
          })}

          {activeEdge && activeEdge.mode !== "off" && (
            <div className="py-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-bold text-emerald-700">
                  边缘跳板
                </span>
                <span className="text-[13px] font-bold text-[#141416]">
                  香港 / 境外 CF 边缘隧道 ({activeEdge.mode === "managed" ? "内置守护" : "外部探活"})
                </span>
              </div>
              <div className="mt-1 text-[11.5px] text-[#71717a]">
                连通车道 {activeEdge.onlineLanes}/{activeEdge.lanes} · cloudflared{" "}
                {activeEdge.cloudflaredReady ? "已就绪" : "未探测到就绪端口"}
              </div>
            </div>
          )}
        </div>
      </PrismCard>

      <PrismCard className="p-5">
        <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-black/[0.06] pb-3.5">
          <div className="flex flex-wrap items-center gap-2">
            <div className="inline-flex rounded-full bg-[#f4f5f7] p-0.5">
              <button
                type="button"
                onClick={() => setLogMode("security")}
                className={`rounded-full px-3 py-1 text-[12px] font-semibold transition ${
                  logMode === "security" ? "bg-white text-[#141416] shadow-xs" : "text-[#71717a]"
                }`}
              >
                异常与安全审计
              </button>
              <button
                type="button"
                onClick={() => setLogMode("runtime")}
                className={`rounded-full px-3 py-1 text-[12px] font-semibold transition ${
                  logMode === "runtime" ? "bg-white text-[#141416] shadow-xs" : "text-[#71717a]"
                }`}
              >
                运行日志 (hub.log)
              </button>
            </div>

            {logMode === "security" && (
              <div className="inline-flex rounded-full border border-black/[0.06] bg-white p-0.5">
                {(
                  [
                    { id: "anomaly", label: "渠道与异常告警" },
                    { id: "all", label: "全部审计" },
                    { id: "auth", label: "登录与操作" },
                  ] as const
                ).map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setSecCategory(item.id)}
                    className={`rounded-full px-2.5 py-0.5 text-[11.5px] font-semibold transition ${
                      secCategory === item.id
                        ? "bg-[#141416] text-white"
                        : "text-[#52525b] hover:text-[#141416]"
                    }`}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            )}
          </div>

          <div className="flex items-center gap-2">
            {logMode === "security" && secCategory !== "anomaly" && (
              <button
                type="button"
                onClick={() => setOnlyFailedSec((v) => !v)}
                className={`h-8 rounded-full border px-3 text-[12px] font-semibold transition ${
                  onlyFailedSec
                    ? "border-rose-200 bg-rose-50 text-rose-700"
                    : "border-black/[0.08] bg-white text-[#52525b]"
                }`}
              >
                仅看异常/拦截
              </button>
            )}
            <button
              type="button"
              disabled={logsBusy}
              onClick={() => void refreshMonitorAndLogs(false)}
              className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${logsBusy ? "animate-spin" : ""}`} />
              刷新
            </button>
          </div>
        </div>

        {logMode === "security" ? (
          <div className="mt-3 max-h-[420px] overflow-y-auto">
            {secEvents.length === 0 ? (
              <div className="py-12 text-center text-[12.5px] text-[#8e8e94]">
                当前暂无符合筛选条件的异常或安全审计条目
              </div>
            ) : (
              <div className="divide-y divide-black/[0.05]">
                {secEvents.map((ev) => {
                  const isNetAnomaly = ev.event.startsWith("net_")
                  return (
                    <div
                      key={ev.id}
                      className="flex flex-col gap-1 py-2.5 text-[12px] sm:flex-row sm:items-center sm:justify-between sm:gap-3"
                    >
                      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                        <span
                          className={`inline-flex shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-bold ${
                            isNetAnomaly
                              ? "bg-amber-50 text-amber-800"
                              : ev.success
                                ? "bg-emerald-50 text-emerald-700"
                                : "bg-rose-50 text-rose-700"
                          }`}
                        >
                          {isNetAnomaly ? "渠道异常" : ev.success ? "操作通过" : "安全拦截"}
                        </span>
                        <span className="font-semibold text-[#141416]">
                          {formatAuditEventLabel(ev.event)}
                        </span>
                        <code className="rounded bg-black/[0.04] px-1.5 py-0.5 font-mono text-[10.5px] text-[#71717a]">
                          {ev.event}
                        </code>
                        {(ev.email || ev.userId) && (
                          <span className="truncate text-[#52525b]">{ev.email || ev.userId}</span>
                        )}
                        {ev.detail && <span className="break-all text-[#71717a]">· {ev.detail}</span>}
                      </div>
                      <div className="flex shrink-0 items-center gap-3 font-mono text-[11px] text-[#8e8e94]">
                        <span>{ev.ip || "—"}</span>
                        <span>{formatTimeShort(ev.createdAt)}</span>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
        ) : (
          <div className="mt-3">
            <div className="max-h-[420px] overflow-auto rounded-[14px] bg-[#141416] p-3.5 font-mono text-[11.5px] leading-[1.65] text-[#e4e4e7]">
              {runtimeLines.length === 0 ? (
                <div className="text-[#71717a]">暂无运行日志输出</div>
              ) : (
                runtimeLines.map((ln, idx) => (
                  <div key={idx} className="whitespace-pre-wrap break-all">
                    {ln}
                  </div>
                ))
              )}
            </div>
            {overview.logFilePath && (
              <div className="mt-2 flex items-center gap-1.5 text-[11px] text-[#8e8e94]">
                <FileText className="h-3.5 w-3.5" />
                <span className="truncate font-mono">{overview.logFilePath}</span>
              </div>
            )}
          </div>
        )}
      </PrismCard>

      <PrismConfirmDialog
        open={confirmGlobalRevoke}
        title="确认应急吊销全站所有会话？"
        description="全站所有用户（含管理员与已绑定机器）当前持有的登录令牌将立即作废，活跃信令连接将被强制断开。不会影响任何账号已绑定的 2FA 密钥。"
        confirmLabel="立即全站吊销"
        tone="danger"
        busy={globalRevokeBusy}
        onCancel={() => setConfirmGlobalRevoke(false)}
        onConfirm={handleGlobalRevoke}
      />
    </div>
  )
}
