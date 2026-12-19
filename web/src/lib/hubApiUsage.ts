import type {
  RedeemResult,
  UsageChartBucket,
  UsageLogFailureDetail,
  UsageLogPage,
  UsageModelBreakdown,
  UsageRequestLog,
} from "./hubApiTypes"
import { HubApiError } from "./hubApiFormat"
import { isDemoSession, tryHubFetch } from "./hubApiCore"
import { demoStore } from "./hubApiDemo"

const DEMO_USAGE_MODELS = [
  { id: "claude-sonnet-4-6", inPrice: 3.0, outPrice: 15.0, cacheReadPrice: 0.3, baseTps: 156, baseTtft: 1350 },
  { id: "gpt-5.4", inPrice: 2.5, outPrice: 10.0, cacheReadPrice: 0.25, baseTps: 142, baseTtft: 1180 },
  { id: "gemini-2.5-pro", inPrice: 1.25, outPrice: 10.0, cacheReadPrice: 0.31, baseTps: 178, baseTtft: 980 },
  { id: "claude-opus-4-6", inPrice: 15.0, outPrice: 75.0, cacheReadPrice: 1.5, baseTps: 94, baseTtft: 2150 },
] as const

const DEMO_FAILURE_CATALOG: UsageLogFailureDetail[] = [
  {
    httpStatus: 429,
    errorCode: "upstream_rate_limited",
    message: "上游模型通道瞬时限流，已建议退避重试（未扣除本轮输出费用）。",
    requestId: "req_err_429_8a2f",
    retryable: true,
  },
  {
    httpStatus: 502,
    errorCode: "upstream_stream_cut",
    message: "上游流式响应在首字返回前意外断开连接（EOF）。",
    requestId: "req_err_502_1c9e",
    retryable: true,
  },
  {
    httpStatus: 400,
    errorCode: "context_length_exceeded",
    message: "请求上下文超过该模型上限（200K tokens），请先压缩会话或切换更大窗口模型。",
    requestId: "req_err_400_9d41",
    retryable: false,
  },
]

let cachedDemoLogs: UsageRequestLog[] | null = null

function getDemoUsageLogs(): UsageRequestLog[] {
  if (cachedDemoLogs) return cachedDemoLogs
  const list: UsageRequestLog[] = []
  const totalCount = 185
  const baseTs = Date.now()

  // Simple deterministic LCG so pagination & sorting stay stable across renders
  let seed = 20261129
  const rand = () => {
    seed = (seed * 1664525 + 1013904223) >>> 0
    return seed / 4294967296
  }

  for (let i = 0; i < totalCount; i++) {
    // Spread across the last 7 days, weighted denser in the last 24h
    const ageHours = i < 64 ? (i / 64) * 23.5 : 24 + ((i - 64) / (totalCount - 64)) * (6 * 24 - 1)
    const ts = new Date(baseTs - ageHours * 3600_000 - Math.floor(rand() * 180_000))
    const rModel = rand()
    const modelSpec =
      rModel < 0.44
        ? DEMO_USAGE_MODELS[0]!
        : rModel < 0.74
          ? DEMO_USAGE_MODELS[1]!
          : rModel < 0.91
            ? DEMO_USAGE_MODELS[2]!
            : DEMO_USAGE_MODELS[3]!

    const isError = i % 19 === 4 || i % 37 === 11
    const inputTokens = Math.round(1400 + rand() * 9800)
    const cacheReadTokens = isError ? 0 : Math.round((80 + rand() * 310) * 1000)
    const cacheWriteTokens = !isError && rand() > 0.78 ? Math.round((12 + rand() * 48) * 1000) : 0
    const outputTokens = isError ? 0 : Math.round(320 + rand() * 3400)
    const totalIn = inputTokens + cacheReadTokens + cacheWriteTokens
    const cacheHitRate = totalIn > 0 ? Math.round((cacheReadTokens / totalIn) * 10000) / 100 : 0
    const ttftMs = Math.round(modelSpec.baseTtft * (0.65 + rand() * 0.95))
    const tps = isError ? 0 : Math.round(modelSpec.baseTps * (0.78 + rand() * 0.46))
    const durationMs = isError ? ttftMs + Math.round(rand() * 3200) : ttftMs + Math.round((outputTokens / Math.max(tps, 1)) * 1000)
    const costUsd = isError
      ? 0
      : (inputTokens * modelSpec.inPrice +
          outputTokens * modelSpec.outPrice +
          cacheReadTokens * modelSpec.cacheReadPrice +
          cacheWriteTokens * modelSpec.inPrice * 1.25) /
        1_000_000

    const failTpl = DEMO_FAILURE_CATALOG[i % DEMO_FAILURE_CATALOG.length]!

    list.push({
      id: `log_${String(totalCount - i).padStart(4, "0")}`,
      timestamp: ts.toISOString(),
      model: modelSpec.id,
      inputTokens,
      outputTokens,
      cacheWriteTokens,
      cacheReadTokens,
      cacheHitRate,
      costMicro: Math.round(costUsd * 1_000_000),
      ttftMs,
      durationMs,
      tokensPerSec: tps,
      status: isError ? "error" : "ok",
      ...(isError
        ? {
            errorDetail: {
              ...failTpl,
              requestId: `${failTpl.requestId}_${String(i).padStart(3, "0")}`,
            },
          }
        : {}),
    })
  }

  cachedDemoLogs = list
  return list
}

export async function fetchUsageLogs(params: {
  range: "today" | "24h" | "7d"
  page: number
  pageSize?: number
  model?: string
  status?: "all" | "ok" | "error"
  q?: string
  adminUserId?: string
}): Promise<{ data: UsageLogPage; live: boolean }> {
  const pageSize = Math.min(50, Math.max(1, params.pageSize ?? 50))
  const page = Math.max(1, params.page)

  if (!isDemoSession()) {
    const qs = new URLSearchParams({
      range: params.range,
      page: String(page),
      pageSize: String(pageSize),
      tzOffset: String(-new Date().getTimezoneOffset()),
      ...(params.model && params.model !== "ALL" ? { model: params.model } : {}),
      ...(params.status && params.status !== "all" ? { status: params.status } : {}),
      ...(params.q?.trim() ? { q: params.q.trim() } : {}),
    })
    const endpoint = params.adminUserId
      ? `/api/admin/users/${encodeURIComponent(params.adminUserId)}/usage-logs?${qs.toString()}`
      : `/api/billing/logs?${qs.toString()}`
    const res = await tryHubFetch<UsageLogPage>(endpoint, { method: "GET" }, true)
    if (res.ok) {
      return {
        data: {
          ...res.data,
          items: Array.isArray(res.data?.items) ? res.data.items : [],
          availableModels: Array.isArray(res.data?.availableModels) ? res.data.availableModels : [],
          buckets: Array.isArray(res.data?.buckets) ? res.data.buckets : [],
          modelBreakdown: Array.isArray(res.data?.modelBreakdown) ? res.data.modelBreakdown : [],
          heatmap: Array.isArray(res.data?.heatmap) ? res.data.heatmap : [],
        },
        live: true,
      }
    }
    if (!res.offline) {
      throw res.error
    }
  }

  const all = getDemoUsageLogs()
  const nowMs = Date.now()
  const startOfToday = new Date()
  startOfToday.setHours(0, 0, 0, 0)
  const cutoffMs =
    params.range === "today"
      ? startOfToday.getTime()
      : params.range === "24h"
        ? nowMs - 24 * 3600_000
        : nowMs - 7 * 86400_000

  const q = params.q?.trim().toLowerCase() ?? ""
  const availableModelSet = new Set<string>()
  for (const row of all) {
    if (new Date(row.timestamp).getTime() >= cutoffMs && row.model) {
      availableModelSet.add(row.model)
    }
  }
  const availableModels = Array.from(availableModelSet)

  const filtered = all.filter((row) => {
    const t = new Date(row.timestamp).getTime()
    if (t < cutoffMs) return false
    if (params.model && params.model !== "ALL" && row.model !== params.model) return false
    if (params.status && params.status !== "all" && row.status !== params.status) return false
    if (q) {
      const hay = [
        row.model,
        row.id,
        row.errorDetail?.errorCode ?? "",
        row.errorDetail?.message ?? "",
      ]
        .join(" ")
        .toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })

  const total = filtered.length
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const safePage = Math.min(page, totalPages)
  const start = (safePage - 1) * pageSize
  const items = filtered.slice(start, start + pageSize)

  let inputTokens = 0
  let outputTokens = 0
  let cacheReadTokens = 0
  let cacheWriteTokens = 0
  let costMicro = 0
  let failedRequests = 0
  let tpsSum = 0
  let tpsCount = 0
  let ttftSum = 0
  let hitSum = 0
  let okCount = 0

  const bucketCount = params.range === "7d" ? 7 : 12
  const spanMs = params.range === "7d" ? 7 * 86400_000 : 24 * 3600_000
  const bucketWidthMs = spanMs / bucketCount
  const buckets: UsageChartBucket[] = Array.from({ length: bucketCount }, (_, idx) => {
    const bucketEnd = new Date(nowMs - (bucketCount - 1 - idx) * bucketWidthMs)
    const label =
      params.range === "7d"
        ? `${String(bucketEnd.getMonth() + 1).padStart(2, "0")}-${String(bucketEnd.getDate()).padStart(2, "0")}`
        : `${String(bucketEnd.getHours()).padStart(2, "0")}:00`
    return { label, totalTokens: 0, totalCostMicro: 0, totalRequests: 0, byModel: {} }
  })

  const modelAgg = new Map<
    string,
    { tokens: number; costMicro: number; requests: number; okCount: number; tpsSum: number; ttftSum: number; hitSum: number }
  >()
  const heatmap: number[][] = Array.from({ length: 7 }, () => Array.from({ length: 24 }, () => 0))

  for (const r of filtered) {
    const rowTokens = r.inputTokens + r.outputTokens + r.cacheReadTokens + r.cacheWriteTokens
    inputTokens += r.inputTokens
    outputTokens += r.outputTokens
    cacheReadTokens += r.cacheReadTokens
    cacheWriteTokens += r.cacheWriteTokens
    costMicro += r.costMicro
    ttftSum += r.ttftMs
    if (r.status === "error") {
      failedRequests += 1
    } else {
      okCount += 1
      hitSum += r.cacheHitRate
      if (r.tokensPerSec > 0) {
        tpsSum += r.tokensPerSec
        tpsCount += 1
      }
    }

    const mRec = modelAgg.get(r.model) ?? {
      tokens: 0,
      costMicro: 0,
      requests: 0,
      okCount: 0,
      tpsSum: 0,
      ttftSum: 0,
      hitSum: 0,
    }
    mRec.tokens += rowTokens
    mRec.costMicro += r.costMicro
    mRec.requests += 1
    mRec.ttftSum += r.ttftMs
    if (r.status === "ok") {
      mRec.okCount += 1
      mRec.tpsSum += r.tokensPerSec
      mRec.hitSum += r.cacheHitRate
    }
    modelAgg.set(r.model, mRec)

    const tsMs = new Date(r.timestamp).getTime()
    const ageMs = Math.max(0, nowMs - tsMs)
    const bIdx = Math.max(0, Math.min(bucketCount - 1, bucketCount - 1 - Math.floor(ageMs / bucketWidthMs)))
    const b = buckets[bIdx]!
    b.totalTokens += rowTokens
    b.totalCostMicro += r.costMicro
    b.totalRequests += 1
    const bm = b.byModel[r.model] ?? { tokens: 0, costMicro: 0, requests: 0 }
    bm.tokens += rowTokens
    bm.costMicro += r.costMicro
    bm.requests += 1
    b.byModel[r.model] = bm

    const dayIdx = Math.max(0, Math.min(6, 6 - Math.floor(ageMs / 86400_000)))
    const hour = new Date(r.timestamp).getHours()
    heatmap[dayIdx]![hour] = (heatmap[dayIdx]![hour] ?? 0) + 1
  }

  const modelBreakdown: UsageModelBreakdown[] = Array.from(modelAgg.entries())
    .map(([model, v]) => ({
      model,
      tokens: v.tokens,
      costMicro: v.costMicro,
      requests: v.requests,
      okCount: v.okCount,
      avgTps: v.okCount > 0 ? Math.round(v.tpsSum / v.okCount) : 0,
      avgTtftMs: v.requests > 0 ? Math.round(v.ttftSum / v.requests) : 0,
      avgCacheHitRate: v.okCount > 0 ? Math.round((v.hitSum / v.okCount) * 10) / 10 : 0,
    }))
    .sort((a, b) => b.tokens - a.tokens)

  return {
    live: false,
    data: {
      items,
      total,
      page: safePage,
      pageSize,
      totalPages,
      availableModels,
      buckets,
      modelBreakdown,
      heatmap,
      summary: {
        totalTokens: inputTokens + outputTokens + cacheReadTokens + cacheWriteTokens,
        inputTokens,
        outputTokens,
        cacheReadTokens,
        cacheWriteTokens,
        totalRequests: total,
        failedRequests,
        costMicro,
        avgCacheHitRate: okCount > 0 ? Math.round((hitSum / okCount) * 100) / 100 : 0,
        avgTps: tpsCount > 0 ? Math.round(tpsSum / tpsCount) : 0,
        avgTtftMs: total > 0 ? Math.round(ttftSum / total) : 0,
      },
    },
  }
}

export async function redeemCode(code: string): Promise<RedeemResult> {
  const clean = code.trim()
  if (!clean) throw new HubApiError("请输入兑换码", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<RedeemResult>(
      "/api/billing/redeem",
      { method: "POST", body: JSON.stringify({ code: clean }) },
      true,
    )
    if (res.ok) return res.data
    if (!res.offline) throw res.error
  }
  // Demo redemption: codes starting with PLAN activate Max plan, others top up $5.00
  if (clean.toUpperCase().startsWith("PLAN")) {
    const maxPlan = demoStore.catalog.plans[2]!
    demoStore.catalog.subscription = {
      active: true,
      plan: maxPlan,
      expiresAt: new Date(Date.now() + 30 * 86400_000).toISOString(),
      window5h: {
        limitMicro: maxPlan.quota5hMicro,
        usedMicro: 0,
        remainingMicro: maxPlan.quota5hMicro,
        resetsAt: new Date(Date.now() + 5 * 3600_000).toISOString(),
      },
      window7d: {
        limitMicro: maxPlan.quota7dMicro,
        usedMicro: 0,
        remainingMicro: maxPlan.quota7dMicro,
        resetsAt: new Date(Date.now() + 7 * 86400_000).toISOString(),
      },
    }
    return {
      kind: "plan",
      balanceMicro: demoStore.catalog.balanceMicro,
      subscription: demoStore.catalog.subscription,
    }
  }
  demoStore.catalog.balanceMicro += 5_000_000
  return {
    kind: "balance",
    valueMicro: 5_000_000,
    balanceMicro: demoStore.catalog.balanceMicro,
  }
}
