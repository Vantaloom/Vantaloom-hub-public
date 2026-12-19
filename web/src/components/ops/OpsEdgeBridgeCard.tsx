import { useEffect, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import { Check, Copy, Route } from "lucide-react"

import { PRISM_EASE_STANDARD, PrismCard } from "../prism/PrismPrimitives"
import {
  fetchOpsOverview,
  updateOpsEdgeBridge,
  type OpsEdgeBridgeInfo,
  type OpsOverview,
} from "../../lib/opsApi"
import type { OpsToastFn } from "./opsFormatters"

const EDGE_MODE_ITEMS = [
  { id: "off", label: "关闭" },
  { id: "probe", label: "外部隧道探活监控" },
  { id: "managed", label: "Hub 内置多车道守护" },
] as const

interface Props {
  overview: OpsOverview
  activeEdge: OpsEdgeBridgeInfo | null
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

export function OpsEdgeBridgeCard({ overview, activeEdge, onOverviewUpdated, showToast }: Props) {
  const initMode = overview.edgeBridge?.mode
  const [edgeMode, setEdgeMode] = useState<"off" | "probe" | "managed">(
    initMode === "probe" || initMode === "managed" ? initMode : "off",
  )
  const [edgeJumpTarget, setEdgeJumpTarget] = useState(overview.edgeBridge?.jumpTarget || "")
  const [edgeBasePort, setEdgeBasePort] = useState(String(overview.edgeBridge?.basePort || 17850))
  const [edgeLanes, setEdgeLanes] = useState(String(overview.edgeBridge?.lanes || 4))
  const [edgeKnownHost, setEdgeKnownHost] = useState(overview.edgeBridge?.knownHostLine || "")
  const [edgePrivateKey, setEdgePrivateKey] = useState("")
  const [edgeBusy, setEdgeBusy] = useState(false)
  const [copiedCfCmd, setCopiedCfCmd] = useState(false)

  useEffect(() => {
    if (edgeMode === "off") return
    const timer = window.setInterval(() => {
      void fetchOpsOverview()
        .then((ov) => onOverviewUpdated(ov))
        .catch(() => {})
    }, 4000)
    return () => window.clearInterval(timer)
  }, [edgeMode, onOverviewUpdated])

  const handleSaveEdgeBridge = async (
    e?: FormEvent,
    nextModeOverride?: "off" | "probe" | "managed",
  ) => {
    e?.preventDefault()
    const targetMode = nextModeOverride ?? edgeMode
    const baseNum = Number.parseInt(edgeBasePort.trim(), 10) || 17850
    const lanesNum = Number.parseInt(edgeLanes.trim(), 10) || 4
    setEdgeBusy(true)
    try {
      await updateOpsEdgeBridge({
        mode: targetMode,
        jumpTarget: edgeJumpTarget.trim(),
        basePort: baseNum,
        lanes: lanesNum,
        knownHostLine: edgeKnownHost.trim(),
        privateKeyPem: edgePrivateKey.trim() || undefined,
      })
      setEdgePrivateKey("")
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "香港 / 境外边缘隧道配置已更新")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存边缘隧道配置失败")
    } finally {
      setEdgeBusy(false)
    }
  }

  return (
    <PrismCard className="p-5 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
              <Route className="h-4 w-4 text-[#7c3aed]" />
              香港 / 境外边缘隧道桥（Cloudflare 多车道加速）
            </h2>
            {edgeMode !== "off" && activeEdge && (
              <span
                className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  activeEdge.onlineLanes === activeEdge.lanes && activeEdge.lanes > 0
                    ? "bg-emerald-50 text-emerald-700"
                    : activeEdge.onlineLanes > 0
                      ? "bg-amber-50 text-amber-700"
                      : "bg-rose-50 text-rose-700"
                }`}
              >
                车道在线 {activeEdge.onlineLanes}/{activeEdge.lanes}
                {activeEdge.cloudflaredReady ? " · cloudflared 就绪" : ""}
              </span>
            )}
          </div>
          <p className="mt-0.5 text-[12px] text-[#71717a]">
            通过多条独立 SSH 车道将本机边缘端口转发至 Cloudflare 边缘，消除国内服务器直连 CF 丢包与单连接断线导致的 502/1033。
          </p>
        </div>

        <div className="inline-flex flex-wrap rounded-full border border-black/[0.08] bg-[#f8f9fb] p-0.5">
          {EDGE_MODE_ITEMS.map((m) => {
            const active = edgeMode === m.id
            return (
              <button
                key={m.id}
                type="button"
                disabled={edgeBusy}
                onClick={() => {
                  setEdgeMode(m.id)
                  if (m.id === "off" || m.id === "probe") {
                    void handleSaveEdgeBridge(undefined, m.id)
                  }
                }}
                className={`rounded-full px-3 py-1 text-[11.5px] font-semibold transition ${
                  active ? "bg-[#141416] text-white shadow-2xs" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {m.label}
              </button>
            )
          })}
        </div>
      </div>

      <AnimatePresence initial={false}>
        {edgeMode !== "off" && (
          <motion.form
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
            onSubmit={(e) => void handleSaveEdgeBridge(e)}
            className="overflow-hidden"
          >
            <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
              {(activeEdge?.laneItems?.length ?? 0) > 0 && (
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                  {activeEdge!.laneItems.map((ln) => (
                    <div
                      key={ln.lane}
                      className="rounded-[12px] border border-black/[0.06] bg-[#f8f9fb] px-3 py-2 text-[11.5px]"
                    >
                      <div className="flex items-center justify-between font-semibold">
                        <span className="text-[#141416]">车道 #{ln.lane}</span>
                        <span
                          className={`inline-flex items-center gap-1 text-[11px] ${
                            ln.online ? "text-emerald-700" : "text-rose-600"
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              ln.online ? "bg-emerald-500" : "bg-rose-500"
                            }`}
                          />
                          {ln.online ? "连通" : "未通"}
                        </span>
                      </div>
                      <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">
                        :{ln.ports.join(" / :")}
                      </div>
                      {ln.lastError && (
                        <div className="mt-1 truncate text-[10.5px] text-rose-600">{ln.lastError}</div>
                      )}
                    </div>
                  ))}
                </div>
              )}

              {edgeMode === "managed" && (
                <div className="space-y-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5">
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
                    <div className="sm:col-span-6">
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                        香港/境外 SSH 跳板机（user@host:port）
                      </label>
                      <input
                        type="text"
                        required
                        value={edgeJumpTarget}
                        onChange={(e) => setEdgeJumpTarget(e.target.value)}
                        placeholder="relay@hk-edge.example.com:22"
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="sm:col-span-3">
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                        起始本地端口
                      </label>
                      <input
                        type="number"
                        min={1024}
                        max={65000}
                        value={edgeBasePort}
                        onChange={(e) => setEdgeBasePort(e.target.value)}
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="sm:col-span-3">
                      <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                        独立车道数 (1-8)
                      </label>
                      <input
                        type="number"
                        min={1}
                        max={8}
                        value={edgeLanes}
                        onChange={(e) => setEdgeLanes(e.target.value)}
                        className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                      />
                    </div>
                  </div>

                  <div>
                    <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                      专用 SSH 私钥 PEM（AES-GCM 密封入库，{activeEdge?.hasPrivateKey ? "已加密保存，留空保持不变" : "首次必填"}）
                    </label>
                    <textarea
                      rows={3}
                      value={edgePrivateKey}
                      onChange={(e) => setEdgePrivateKey(e.target.value)}
                      placeholder={
                        activeEdge?.hasPrivateKey
                          ? "私钥已加密保存，如需轮换请粘贴新私钥…"
                          : "粘贴专用 OpenSSH / PKCS#8 PEM 格式私钥…"
                      }
                      className="w-full rounded-[10px] border border-black/[0.08] bg-white p-2.5 font-mono text-[11.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>

                  <div>
                    <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                      固定跳板机 Host 公钥行（可选，留空首次连接自动钉扎）
                    </label>
                    <input
                      type="text"
                      value={edgeKnownHost}
                      onChange={(e) => setEdgeKnownHost(e.target.value)}
                      placeholder="hk-edge.example.com ssh-ed25519 AAAA..."
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[11.5px] text-[#141416] outline-none focus:border-[#141416]"
                    />
                  </div>
                </div>
              )}

              {activeEdge?.cloudflaredCommand && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-[#f8f9fb] px-3 py-2 text-[11.5px]">
                  <code className="min-w-0 flex-1 truncate font-mono text-[#52525b]">
                    {activeEdge.cloudflaredCommand}
                  </code>
                  <button
                    type="button"
                    onClick={() => {
                      void navigator.clipboard?.writeText(activeEdge.cloudflaredCommand)
                      setCopiedCfCmd(true)
                      window.setTimeout(() => setCopiedCfCmd(false), 1800)
                    }}
                    className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11px] font-semibold text-[#141416] hover:bg-[#f4f5f7]"
                  >
                    {copiedCfCmd ? (
                      <Check className="h-3 w-3 text-emerald-600" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                    {copiedCfCmd ? "已复制" : "复制 cloudflared 参数"}
                  </button>
                </div>
              )}

              {edgeMode === "managed" && (
                <div className="flex justify-end">
                  <button
                    type="submit"
                    disabled={edgeBusy}
                    className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                  >
                    {edgeBusy ? "启动中…" : "保存并启动多车道守护"}
                  </button>
                </div>
              )}
            </div>
          </motion.form>
        )}
      </AnimatePresence>
    </PrismCard>
  )
}
