import { useCallback, useEffect, useMemo, useState, useRef } from "react"
import {
  AlertTriangle,
  ArrowRight,
  Laptop,
  Monitor,
  Network,
  Plus,
  RefreshCw,
  Server,
  Smartphone,
  Trash2,
  type LucideIcon,
} from "lucide-react"

import { PrismCard, PrismSelect, VTL_PALETTE } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { formatBytes, formatRelativeTime } from "../../lib/hubApi"
import {
  decideUserTopologyEdge,
  createAdminUserTopologyEdge,
  createUserTopologyEdge,
  deleteAdminUserTopologyEdge,
  deleteUserTopologyEdge,
  fetchAdminUserTopology,
  fetchUserTopology,
  type TopologyDirectionalEdge,
  type TopologySnapshot,
} from "../../lib/topologyApi"
import { DeviceLoad, publicLabel, HopDetails, PathPreview } from "./PublicNetwork"
import { TopologyCanvasSvg } from "./TopologyCanvasSvg"

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

export function DirectionalTopologyWorkspace({
  mode,
  userId,
  refreshKey = 0,
}: {
  mode: "user" | "admin"
  userId?: string
  refreshKey?: number
}) {
  const { locale, isZh, t } = useLocale()
  const [snapshot, setSnapshot] = useState<TopologySnapshot>({
    hub: { name: "Vantaloom Hub", onlineCount: 0, bridgedCount: 0, totalMachines: 0 },
    machines: [],
    edges: [],
  })
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [selectedMachineId, setSelectedMachineId] = useState<string | null>(null)
  const [selectedEdgeId, setSelectedEdgeId] = useState<string | null>(null)

  const [preview,setPreview]=useState<[string,string]|null>(null)
  const [quickFrom, setQuickFrom] = useState("")
  const [quickTo, setQuickTo] = useState("")

  const sequence = useRef(0)
  const loadTopology = useCallback(async (silent=false) => {
    const request = ++sequence.current
    if (!silent) {
      setLoading(true)
      setError(null)
    }
    try {
      const data =
        mode === "admin" && userId
          ? await fetchAdminUserTopology(userId)
          : await fetchUserTopology()
      if (request !== sequence.current) return
      setError(null)
      setSnapshot(data)
      setSelectedMachineId((cur) =>
        cur && data.machines.some((m) => m.id === cur) ? cur : data.machines[0]?.id ?? null,
      )
    } catch (err) {
      if (request !== sequence.current) return
      setError(err instanceof Error ? err.message : t("Failed to load topology", "读取设备拓扑失败"))
    } finally {
      if (request === sequence.current) setLoading(false)
    }
  }, [mode, userId, t])

  useEffect(() => {
    void loadTopology()
  }, [loadTopology, refreshKey])

  useEffect(() => {
    if (snapshot.machines.length >= 2) {
      if (!quickFrom || !snapshot.machines.some((m) => m.id === quickFrom)) {
        setQuickFrom(snapshot.machines[0]!.id)
      }
      if (!quickTo || !snapshot.machines.some((m) => m.id === quickTo) || quickTo === quickFrom) {
        const second = snapshot.machines.find((m) => m.id !== (quickFrom || snapshot.machines[0]!.id))
        if (second) setQuickTo(second.id)
      }
    }
  }, [snapshot.machines, quickFrom, quickTo])

  const selectedEdge = useMemo(
    () => snapshot.edges.find((e) => e.id === selectedEdgeId) ?? null,
    [snapshot.edges, selectedEdgeId],
  )

  useEffect(()=>{
    if (busy || preview || loading) return
    const timer=window.setInterval(()=>void loadTopology(true),5000)
    return ()=>window.clearInterval(timer)
  },[busy,preview,loading,loadTopology])

  async function decide(edge:TopologyDirectionalEdge,approve:boolean){
    setBusy(true)
    try{
      await decideUserTopologyEdge(edge, approve)
      await loadTopology()
    }catch(e){setError(String(e))}finally{setBusy(false)}
  }

  const handleCreateEdge = async (fromId: string, toId: string,pin:string) => {
    if (!fromId || !toId || fromId === toId || busy) return
    setBusy(true)
    setError(null)
    try {
      const next =
        mode === "admin" && userId
          ? await createAdminUserTopologyEdge(userId, fromId, toId,undefined,pin)
          : await createUserTopologyEdge(fromId, toId,undefined,pin)
      setPreview(null)
      sequence.current++
      setSnapshot(next)
      const created = next.edges.find((e) => e.fromMachineId === fromId && e.toMachineId === toId)
      if (created) setSelectedEdgeId(created.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : t("Failed to create directional link", "创建单向访问失败"))
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteEdge = async (edge: TopologyDirectionalEdge) => {
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      const next =
        mode === "admin" && userId
          ? await deleteAdminUserTopologyEdge(userId, edge.fromMachineId, edge.toMachineId)
          : await deleteUserTopologyEdge(edge.fromMachineId, edge.toMachineId)
      sequence.current++
      setSnapshot(next)
      setSelectedEdgeId(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : t("Failed to revoke link", "撤销单向连线失败"))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      {/* Top Legend & Quick Connect Toolbar */}
      <PrismCard className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[12px] text-[#52525b]">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[#141416]">
            <Network className="h-3.5 w-3.5 text-[#1f7a4c]" />
            <span>
              {t(
                "Drag a device to move it or its blue handle to request access",
                "拖动设备调整位置，拖动蓝色圆点申请单向访问",
              )}
            </span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-dashed border-[#94a3b8]" />
            <span>{t("Pending / Denied (Blocked)", "待授权或已拒绝")}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-[#1f7a4c]" />
            <span>{t("Approved & Connected", "单向已连通")}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-dashed border-[#e11d48]" />
            <span>{t("Approved & Unreachable", "已授权但断连")}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-dashed border-blue-600" />
            {t("TCP dial direction", "公网 TCP 连出方向")}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {snapshot.machines.length >= 2 && (
            <>
              <PrismSelect
                value={quickFrom}
                onChange={setQuickFrom}
                ariaLabel={t("Initiator machine", "发起端设备")}
                options={snapshot.machines.map((m) => ({
                  value: m.id,
                  label: m.name,
                  dotColor: m.hubConnected ? VTL_PALETTE.emerald : "#a1a1aa",
                }))}
              />
              <ArrowRight className="h-3.5 w-3.5 text-[#8e8e94]" />
              <PrismSelect
                value={quickTo}
                onChange={setQuickTo}
                ariaLabel={t("Target machine", "被访问端设备")}
                options={snapshot.machines
                  .filter((m) => m.id !== quickFrom)
                  .map((m) => ({
                    value: m.id,
                    label: m.name,
                    dotColor: m.hubConnected ? VTL_PALETTE.emerald : "#a1a1aa",
                  }))}
              />
              <button
                type="button"
                disabled={busy || !quickFrom || !quickTo || quickFrom === quickTo}
                onClick={() => setPreview([quickFrom,quickTo])}
                className="inline-flex h-8.5 items-center gap-1 rounded-full bg-[#141416] px-3.5 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-40"
              >
                <Plus className="h-3.5 w-3.5" />
                <span>{t("Link", "建立单向连线")}</span>
              </button>
            </>
          )}
          <button
            type="button"
            onClick={() => void loadTopology()}
            disabled={loading || busy}
            aria-label={t("Refresh topology", "刷新拓扑")}
            className="inline-flex h-8.5 w-8.5 items-center justify-center rounded-full bg-[#f4f5f7] text-[#141416] transition hover:bg-black/[0.08] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
          </button>
        </div>
      </PrismCard>

      {preview && <PathPreview key={preview.join("/")} snapshot={snapshot} from={preview[0]} to={preview[1]} busy={busy}
        confirm={pin=>void handleCreateEdge(preview[0],preview[1],pin)} cancel={()=>setPreview(null)}/>}
      {error && (
        <div className="flex items-center gap-2 rounded-[14px] border border-rose-200 bg-rose-50 px-4 py-2.5 text-[12.5px] text-rose-800">
          <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
          <span>{error}</span>
        </div>
      )}

      {/* Left Device List + Right Interactive Topology Graph */}
      <div className="grid min-h-[450px] grid-cols-1 gap-4 lg:grid-cols-12">
        <PrismCard className="flex max-h-[500px] flex-col overflow-hidden p-3.5 lg:col-span-4">
          <div className="mb-2.5 flex items-center justify-between px-1">
            <h3 className="text-[13px] font-semibold text-[#141416]">
              {t("Devices", "设备列表")}
            </h3>
            <span className="font-mono text-[11.5px] text-[#71717a]">
              {snapshot.hub.onlineCount + snapshot.hub.bridgedCount}/{snapshot.machines.length}
            </span>
          </div>

          <div className="no-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
            {snapshot.machines.length === 0 ? (
              <p className="py-12 text-center text-[12.5px] text-[#8e8e94]">
                {t("No devices bound yet.", "暂无已绑定设备。")}
              </p>
            ) : (
              snapshot.machines.map((m) => {
                const OsIcon = platformIcon(m.platform)
                const active = selectedMachineId === m.id
                const outCount = snapshot.edges.filter((e) => e.fromMachineId === m.id).length
                const inCount = snapshot.edges.filter((e) => e.toMachineId === m.id).length
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => setSelectedMachineId(m.id)}
                    className={`flex w-full items-center justify-between gap-2.5 rounded-[16px] p-3 text-left transition ${
                      active
                        ? "bg-[#141416] text-white"
                        : "bg-[#f4f5f7]/80 text-[#141416] hover:bg-[#f4f5f7]"
                    }`}
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span
                        className={`relative flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px] ${
                          active ? "bg-white/15 text-white" : "bg-white text-[#141416] shadow-2xs"
                        }`}
                      >
                        <OsIcon className="h-4 w-4" />
                        <span
                          className={`absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ${
                            active ? "ring-[#141416]" : "ring-white"
                          } ${
                            m.hubConnected
                              ? "bg-[#1f7a4c]"
                              : m.hubViaMachineId
                                ? "bg-[#1c57e8]"
                                : "bg-[#a1a1aa]"
                          }`}
                        />
                      </span>
                      <div className="min-w-0">
                        <p className="truncate text-[13px] font-semibold">{m.name}</p>
                        <p
                          className={`truncate font-mono text-[11px] ${
                            active ? "text-white/70" : "text-[#71717a]"
                          }`}
                        >
                          {m.platform}/{m.arch} · {m.localIp || m.publicIp || "—"}
                        </p>
                        {m.public && <p className="text-xs">{publicLabel(m,isZh)}</p>}
                        {!m.hubConnected && m.hubViaMachineName && (
                          <p
                            className={`mt-0.5 truncate text-[10.5px] font-semibold ${
                              active ? "text-sky-300" : "text-[#1c57e8]"
                            }`}
                          >
                            {isZh ? `经跳板 ${m.hubViaMachineName} 可达` : `Bridged via ${m.hubViaMachineName}`}
                          </p>
                        )}
                      </div>
                    </div>

                    <div className="shrink-0 text-right font-mono text-[10.5px]">
                      <span
                        className={`inline-block rounded-full px-2 py-0.5 font-semibold ${
                          active
                            ? "bg-white/15 text-white"
                            : "bg-white text-[#52525b]"
                        }`}
                      >
                        {isZh ? `出 ${outCount} / 入 ${inCount}` : `Out ${outCount} / In ${inCount}`}
                      </span>
                    </div>
                  </button>
                )
              })
            )}
          </div>
        </PrismCard>

        <PrismCard className="min-h-[450px] p-3 lg:col-span-8">
          <TopologyCanvasSvg
            key={snapshot.accountId}
            layoutKey={"hub.positions."+snapshot.accountId}
            hub={snapshot.hub}
            machines={snapshot.machines}
            edges={snapshot.edges}
            selectedMachineId={selectedMachineId}
            selectedEdgeId={selectedEdge?.id ?? null}
            disabled={busy}
            isZh={isZh}
            onSelectMachine={setSelectedMachineId}
            onSelectEdge={(e) => setSelectedEdgeId(e.id)}
            onCreateEdge={(fromId, toId) => setPreview([fromId,toId])}
          />
        </PrismCard>
      </div>

      {/* Bottom Selected Edge Detail Inspector Panel */}
      <PrismCard className="p-4 sm:px-5">
        <DeviceLoad machines={snapshot.machines} id={selectedMachineId}/>
        {!selectedEdge ? (
          <div className="flex flex-wrap items-center justify-between gap-2 text-[12.5px] text-[#71717a]">
            <span>
              {t(
                "Click any directional arrow on the topology graph above to inspect initiator, target, jump-host hops, RTT latency, errors, or revoke access.",
                "点击上方拓扑图中的任意一条连线，即可在此查看发起端与受访端、跳板中继路径、RTT 延迟、流量与报错详情，或随时撤销单向授权。",
              )}
            </span>
            <span className="font-mono text-[11.5px] text-[#9a9aa0]">
              {t(`${snapshot.edges.length} directional edges`, `当前共 ${snapshot.edges.length} 条单向连线`)}
            </span>
          </div>
        ) : (
          <div className="flex flex-col gap-3.5 lg:flex-row lg:items-center lg:justify-between">
            <div className="space-y-2">
              <div className="flex flex-wrap items-center gap-2 text-[14px] font-semibold text-[#141416]">
                <span>{selectedEdge.fromMachineName}</span>
                {selectedEdge.viaMachineNames.map((hop) => (
                  <span key={hop} className="inline-flex items-center gap-1.5">
                    <ArrowRight className="h-3.5 w-3.5 text-[#8e8e94]" />
                    <span className="rounded-full bg-blue-50 px-2.5 py-0.5 text-[11.5px] font-semibold text-[#1c57e8]">
                      {isZh ? `跳板: ${hop}` : `Hop: ${hop}`}
                    </span>
                  </span>
                ))}
                <ArrowRight className="h-3.5 w-3.5 text-[#8e8e94]" />
                <span>{selectedEdge.toMachineName}</span>

                <span
                  className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                    selectedEdge.authState !== "granted"
                      ? "bg-[#f4f5f7] text-[#52525b]"
                      : selectedEdge.connected
                        ? "bg-emerald-50 text-[#1f7a4c]"
                        : "bg-rose-50 text-rose-700"
                  }`}
                >
                  {selectedEdge.authState === "denied"
                    ? t("Denied (Blocked)", "受访端已拒绝")
                    : selectedEdge.authState !== "granted"
                      ? t("Awaiting Target Approval (Blocked)", "待受访端授权")
                      : selectedEdge.connected
                        ? t("Approved & Connected", "单向已连通")
                        : t("Approved & Unreachable", "已授权但当前断连")}
                </span>
              </div>

              <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-[12px] text-[#52525b]">
                <span>
                  {t("Transport:", "传输协议：")}{" "}
                  <strong className="font-mono text-[#141416]">{selectedEdge.transport === "public" ? t("Public TCP","公网 TCP") : selectedEdge.transport || "—"}</strong>
                </span>
                <span>
                  {t("Latency:", "往返延迟：")}{" "}
                  <strong className="font-mono text-[#141416]">
                    {selectedEdge.rttMs > 0 ? `${selectedEdge.rttMs} ms` : "—"}
                  </strong>
                </span>
                <span>
                  {t("Traffic:", "累计流量：")}{" "}
                  <strong className="font-mono text-[#141416]">
                    TX {formatBytes(selectedEdge.txBytes)} / RX {formatBytes(selectedEdge.rxBytes)}
                  </strong>
                </span>
                <span>
                  {t("Real-time rate:", "实时速率：")}{" "}
                  <strong className="font-mono text-[#141416]">
                    TX {formatBytes(selectedEdge.txBytesPerSec || 0)}/s / RX {formatBytes(selectedEdge.rxBytesPerSec || 0)}/s
                  </strong>
                </span>
                <span>
                  {t("Last handshake:", "最近握手：")}{" "}
                  <span className="font-mono">
                    {selectedEdge.lastHandshakeUnixMs
                      ? formatRelativeTime(new Date(selectedEdge.lastHandshakeUnixMs).toISOString(), locale)
                      : "—"}
                  </span>
                </span>
                <span>
                  {t("Updated:", "最近更新：")}{" "}
                  <span className="font-mono">{formatRelativeTime(selectedEdge.updatedAt, locale)}</span>
                </span>
              </div>

              <HopDetails key={selectedEdge.id} machines={snapshot.machines} edge={selectedEdge}/>
              {mode==="user"&&selectedEdge.authState==="pending"&&<div className="flex gap-3 text-sm">
                <button disabled={busy} onClick={()=>void decide(selectedEdge,true)}>{t("Approve access","批准单向访问")}</button>
                <button disabled={busy} onClick={()=>void decide(selectedEdge,false)}>{t("Deny","拒绝")}</button>
              </div>}
              {(selectedEdge.diagnostics || selectedEdge.lastError) && (
                <p className={`text-[12px] font-medium ${selectedEdge.connected ? "text-[#52525b]" : "text-rose-700"}`}>
                  {t("Diagnosis:", "连接诊断：")} {selectedEdge.lastError || selectedEdge.diagnostics}
                </p>
              )}
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleDeleteEdge(selectedEdge)}
                className="inline-flex h-9 items-center gap-1.5 rounded-full bg-rose-50 px-4 text-[12px] font-semibold text-rose-700 transition hover:bg-rose-100 disabled:opacity-50"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>{t("Revoke Unidirectional Link", "撤销此单向连线")}</span>
              </button>
            </div>
          </div>
        )}
      </PrismCard>
    </div>
  )
}
