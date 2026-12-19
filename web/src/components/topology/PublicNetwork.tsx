import { useEffect, useRef, useState } from "react"
import type {
  TopologyMachineNode as Machine,
  TopologyDirectionalEdge as Edge,
  TopologySnapshot,
} from "../../lib/topologyApi"
import { formatBytes } from "../../lib/hubApi"
import { useLocale } from "../../i18n/LocaleContext"
import { PrismSelect } from "../prism/PrismPrimitives"
import type { Point } from "./useTopologyLayout"

export function publicLabel(m: Machine, zh: boolean) {
  const p = m.public
  if (!p) return ""
  if (p.Expired) return zh ? "测活过期" : "Expired"
  if (!p.Published)
    return p.Verified
      ? zh
        ? "验证通过 · 未发布"
        : "Verified · private"
      : p.Links?.length
        ? zh
          ? "公网连出"
          : "Outbound TCP"
        : ""
  if (!p.Relay) return zh ? "公网直连" : "Public TCP"
  const full = p.Active >= p.Limit
  const title = full ? (zh ? "满载" : "Full") : zh ? "公网跳板" : "TCP relay"
  return title + " · " + p.Active + "/" + p.Limit + " · " + p.Mbps + " Mbps"
}

function hops(machines: Machine[], edge: Edge) {
  const via = edge.pinnedVia || edge.viaMachineIds?.[0]
  return machines.flatMap((m) => {
    if (!m.public?.Published || (via && m.id !== via)) return []
    return (m.public.Links ?? []).flatMap((l) => {
      if (l.Outbound && !via) return []
      const from = machines.find((n) => n.id === l.Peer)
      if (!from || ![edge.fromMachineId, edge.toMachineId].includes(l.Peer)) return []
      if (!via && ![edge.fromMachineId, edge.toMachineId].includes(m.id)) return []
      return [{ from: l.Outbound ? m : from, to: l.Outbound ? from : m, ...l }]
    })
  })
}

export function PhysicalLinks({
  machines,
  positions,
  edge,
}: {
  machines: Machine[]
  positions: Map<string, Point>
  edge?: Edge
}) {
  if (!edge || (!edge.pinnedVia && edge.transport !== "public")) return null
  return (
    <g pointerEvents="none">
      {hops(machines, edge).map((l) => {
        const a = positions.get(l.from.id),
          b = positions.get(l.to.id)
        if (!a || !b) return null
        const dx = b.x - a.x,
          dy = b.y - a.y
        const len = Math.max(1, Math.hypot(dx, dy))
        const x = (a.x + b.x) / 2 - (60 * dy) / len,
          y = (a.y + b.y) / 2 + (60 * dx) / len
        const inset = 1 / Math.max(Math.abs(b.x - x) / 102, Math.abs(b.y - y) / 40, 1)
        return (
          <path
            key={l.from.id + l.to.id}
            d={`M ${a.x} ${a.y} Q ${x} ${y} ${b.x + (x - b.x) * inset} ${b.y + (y - b.y) * inset}`}
            fill="none"
            stroke="#1c57e8"
            strokeWidth="2"
            strokeDasharray="3 4"
            markerEnd="url(#arrow-preview)"
          />
        )
      })}
    </g>
  )
}

export function HopDetails({ machines, edge }: { machines: Machine[]; edge: Edge }) {
  const { t } = useLocale()
  const previousRelay = useRef<string | undefined>(undefined)
  const [change, setChange] = useState("")
  const currentRelay = edge.viaMachineIds?.[0]
  useEffect(() => {
    if (edge.pinnedVia || edge.transport !== "public") {
      previousRelay.current = undefined
      setChange("")
      return
    }
    if (!edge.connected) return
    const previous = previousRelay.current
    previousRelay.current = currentRelay
    if (!previous || previous === currentRelay) return
    const node = machines.find((m) => m.id === previous)
    const status = node?.public
    const bothLinked = [edge.fromMachineId, edge.toMachineId].every(
      (id) => status?.Allowed?.includes(id) && status.Links?.some((link) => link.Peer === id),
    )
    const reason = !status?.Relay || !bothLinked
      ? t("previous relay unavailable", "原跳板不可用")
      : status.Active >= status.Limit
        ? t("previous relay at capacity", "原跳板已满载")
        : currentRelay
          ? t("route selected by current link cost", "按当前链路开销选路")
          : t("direct path available", "直连可用")
    setChange(t("Switched from ", "已自动切换，原跳板 ") + (node?.name ?? previous) + " · " + reason)
  }, [currentRelay, edge, machines, t])
  if (!edge.pinnedVia && edge.transport !== "public") return null
  const pin = machines.find((m) => m.id === edge.pinnedVia)
  return (
    <div className="space-y-1 text-xs text-blue-800">
      {change && <div>{change}</div>}
      {edge.pinnedVia && (
        <div>
          {t("Pinned relay", "固定跳板")} · {pin?.name ?? edge.pinnedVia}
          {!pin?.public?.Relay && t(" · Unavailable", " · 不可用")}
        </div>
      )}
      {hops(machines, edge).map((l) => (
        <div key={l.Peer + l.to.id}>
          {l.from.name} → {l.to.name} · TCP / TLS 1.3 · {l.RTT} ms · {formatBytes(l.Rate)}/s ·{" "}
          {t("Handshake", "握手")} {new Date(l.Handshake).toLocaleTimeString()}
        </div>
      ))}
    </div>
  )
}

export function PathPreview({
  snapshot,
  from,
  to,
  busy,
  confirm,
  cancel,
}: {
  snapshot: TopologySnapshot
  from: string
  to: string
  busy: boolean
  confirm: (pin: string) => void
  cancel: () => void
}) {
  const { t } = useLocale()
  const machine = (id: string) => snapshot.machines.find((m) => m.id === id)
  const edge = snapshot.edges.find((e) => e.fromMachineId === from && e.toMachineId === to)
  const [pin, setPin] = useState(edge?.pinnedVia ?? "")
  const options = snapshot.machines.filter(
    (m) => m.public?.Relay && m.public.Allowed?.includes(from) && m.public.Allowed.includes(to),
  )
  const direct =
    (machine(to)?.public?.Published && machine(to)?.public?.Allowed?.includes(from)) ||
    (machine(from)?.public?.Published && machine(from)?.public?.Allowed?.includes(to))
  return (
    <div className="flex flex-wrap items-center gap-4 rounded-2xl border border-blue-200 bg-blue-50 p-4 text-sm">
      <div className="min-w-0 flex-1">
        <strong>
          {machine(from)?.name} → {pin && (machine(pin)?.name ?? pin) + " → "}
          {machine(to)?.name}
        </strong>
        <div className="mt-1 text-xs">
          {edge?.authState === "granted"
            ? t("Granted", "已授权")
            : edge?.authState === "denied"
              ? t("Denied", "已拒绝")
              : t("Approval required", "需目标端批准")}
          {direct && t(" · Public TCP", " · 公网直连")}
          {options.map((m) => " · " + m.name + " (" + m.public!.Active + "/" + m.public!.Limit + ")")}
        </div>
      </div>
      <PrismSelect
        value={pin}
        onChange={setPin}
        ariaLabel={t("Route", "路径")}
        options={[
          { value: "", label: t("Automatic", "自动选路") },
          ...options.map((m) => ({ value: m.id, label: m.name })),
        ]}
      />
      <button onClick={cancel}>{t("Cancel", "取消")}</button>
      <button
        disabled={busy || (!!pin && !options.some((m) => m.id === pin))}
        className="rounded-full bg-black px-4 py-2 text-white disabled:opacity-50"
        onClick={() => confirm(pin)}
      >
        {edge?.authState === "granted" ? t("Save route", "保存路径") : t("Request access", "确认申请")}
      </button>
    </div>
  )
}

export function DeviceLoad({ machines, id }: { machines: Machine[]; id: string | null }) {
  const { t, isZh } = useLocale()
  const m = machines.find((item) => item.id === id)
  const p = m?.public
  if (!m || !p || !publicLabel(m, isZh)) return null
  return (
    <div className="mb-3 space-y-1 text-xs text-slate-700">
      <strong>
        {m.name} · {publicLabel(m, isZh)}
      </strong>
      {p.Verified > 0 && (
        <span>
          {" "}
          · {t("Last check", "最后验证")} {new Date(p.Verified).toLocaleString()}
        </span>
      )}
      {p.Links?.map((l) => (
        <div key={l.Peer}>
          {machines.find((peer) => peer.id === l.Peer)?.name ?? l.Peer} · TCP / TLS 1.3 · {l.RTT} ms ·{" "}
          {formatBytes(l.Rate)}/s · {t("Handshake", "握手")} {new Date(l.Handshake).toLocaleTimeString()}
        </div>
      ))}
    </div>
  )
}
