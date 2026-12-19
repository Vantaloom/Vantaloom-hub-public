import { useMemo, useState, type PointerEvent as ReactPointerEvent } from "react"
import type {
  TopologyDirectionalEdge,
  TopologyHubSummary,
  TopologyMachineNode,
} from "../../lib/topologyApi"

import { useTopologyLayout, CANVAS_W, CANVAS_H, NODE_W, NODE_H, HUB_BOX, type Point } from "./useTopologyLayout"
import { publicLabel, PhysicalLinks } from "./PublicNetwork"

function boundaryPoint(center: Point, toward: Point): Point {
  const dx = toward.x - center.x
  const dy = toward.y - center.y
  if (Math.abs(dx) < 1 && Math.abs(dy) < 1) return center
  const hw = NODE_W / 2 + 5
  const hh = NODE_H / 2 + 5
  const scale = 1 / Math.max(Math.abs(dx) / hw, Math.abs(dy) / hh)
  return {
    x: center.x + dx * scale,
    y: center.y + dy * scale,
  }
}

export function TopologyCanvasSvg({
  hub,
  layoutKey,
  machines,
  edges,
  selectedMachineId,
  selectedEdgeId,
  disabled,
  isZh,
  onSelectMachine,
  onSelectEdge,
  onCreateEdge,
}: {
  layoutKey:string
  hub: TopologyHubSummary
  machines: TopologyMachineNode[]
  edges: TopologyDirectionalEdge[]
  selectedMachineId: string | null
  selectedEdgeId: string | null
  disabled?: boolean
  isZh: boolean
  onSelectMachine: (id: string) => void
  onSelectEdge: (edge: TopologyDirectionalEdge) => void
  onCreateEdge: (fromId: string, toId: string) => void
}) {
  const layout = useTopologyLayout(layoutKey,machines)
  const {svgRef,positions,toSvgCoords}=layout
  const [dragFromId, setDragFromId] = useState<string | null>(null)
  const [dragCursor, setDragCursor] = useState<Point | null>(null)
  const [hoverTargetId, setHoverTargetId] = useState<string | null>(null)


  const edgePairSet = useMemo(() => {
    const s = new Set<string>()
    for (const e of edges) s.add(`${e.fromMachineId}::${e.toMachineId}`)
    return s
  }, [edges])


  const findHitMachine = (pt: Point, excludeId: string): string | null => {
    for (const m of machines) {
      if (m.id === excludeId) continue
      const c = positions.get(m.id)
      if (!c) continue
      if (Math.abs(pt.x - c.x) <= NODE_W / 2 + 8 && Math.abs(pt.y - c.y) <= NODE_H / 2 + 8) {
        return m.id
      }
    }
    return null
  }

  const handleNodePointerDown = (e: ReactPointerEvent, machineId: string) => {
    e.stopPropagation()
    if (disabled || e.button!==0) return
    svgRef.current?.setPointerCapture(e.pointerId)
    onSelectMachine(machineId)
    const pt = toSvgCoords(e.clientX, e.clientY)
    setDragFromId(machineId)
    setDragCursor(pt)
    setHoverTargetId(null)
  }

  const handleCanvasPointerMove = (e: ReactPointerEvent) => {
    if (!dragFromId) return layout.move(e)
    const pt = toSvgCoords(e.clientX, e.clientY)
    setDragCursor(pt)
    setHoverTargetId(findHitMachine(pt, dragFromId))
  }

  const handleCanvasPointerUp = (e: ReactPointerEvent) => {
    if (!dragFromId) return layout.end()
    const pt = toSvgCoords(e.clientX, e.clientY)
    const targetId = findHitMachine(pt, dragFromId)
    const sourceId = dragFromId
    setDragFromId(null)
    setDragCursor(null)
    setHoverTargetId(null)
    if (targetId && targetId !== sourceId) {
      onCreateEdge(sourceId, targetId)
    }
  }

  const dragStartCenter = dragFromId ? positions.get(dragFromId) ?? null : null
  const dragTargetCenter = hoverTargetId ? positions.get(hoverTargetId) ?? null : null

  return (
    <div className="relative h-full min-h-[400px] w-full select-none overflow-hidden rounded-[20px] border border-black/[0.06] bg-[#fafafb]">
      <svg
        ref={svgRef}
        viewBox={layout.viewBox}
        onPointerDown={(e)=>layout.begin(e)}
        onPointerMove={handleCanvasPointerMove}
        onPointerUp={handleCanvasPointerUp}
        onPointerCancel={() => {
          layout.end()
          if (dragFromId) {
            setDragFromId(null)
            setDragCursor(null)
            setHoverTargetId(null)
          }
        }}
        className="h-full w-full touch-none"
      >
        <defs>
          <pattern id="topo-dots" width="22" height="22" patternUnits="userSpaceOnUse">
            <circle cx="2" cy="2" r="1" fill="#d4d4d8" opacity="0.55" />
          </pattern>
          <marker id="arrow-gray" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto">
            <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#94a3b8" />
          </marker>
          <marker id="arrow-solid" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto">
            <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#1f7a4c" />
          </marker>
          <marker id="arrow-red" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto">
            <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#e11d48" />
          </marker>
          <marker id="arrow-preview" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto">
            <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#1c57e8" />
          </marker>
        </defs>

        <rect width={CANVAS_W} height={CANVAS_H} fill="url(#topo-dots)" />

        {/* 1. Hub-to-Machine Presence Lines (Strictly NO arrowheads per design) */}
        {machines.map((m) => {
          const p = positions.get(m.id)
          if (!p) return null
          if (m.hubConnected) {
            const anchorX = Math.max(HUB_BOX.x + 36, Math.min(HUB_BOX.x + HUB_BOX.w - 36, p.x))
            const topPt = { x: p.x, y: p.y - NODE_H / 2 }
            const midY = (HUB_BOX.bottomY + topPt.y) / 2
            const d = `M ${anchorX} ${HUB_BOX.bottomY} C ${anchorX} ${midY}, ${topPt.x} ${midY}, ${topPt.x} ${topPt.y}`
            return (
              <path
                key={`hub-direct-${m.id}`}
                d={d}
                fill="none"
                stroke="#cbd5e1"
                strokeWidth={1.8}
              />
            )
          }
          if (m.hubViaMachineId) {
            const viaPos = positions.get(m.hubViaMachineId)
            if (!viaPos) return null
            const start = boundaryPoint(viaPos, p)
            const end = boundaryPoint(p, viaPos)
            const mx = (start.x + end.x) / 2
            const my = (start.y + end.y) / 2 - 14
            const d = `M ${start.x} ${start.y} Q ${mx} ${my} ${end.x} ${end.y}`
            return (
              <g key={`hub-bridge-${m.id}`}>
                <path d={d} fill="none" stroke="#93c5fd" strokeWidth={1.7} strokeDasharray="4 4" />
                <rect x={mx - 42} y={my - 9} width={84} height={17} rx={8.5} fill="#eff6ff" stroke="#bfdbfe" />
                <text x={mx} y={my + 3} textAnchor="middle" fontSize="9.5" fontWeight="600" fill="#1d4ed8">
                  {isZh ? `跳板入网` : "Hub Bridge"}
                </text>
              </g>
            )
          }
          return null
        })}

        {/* 2. Directional Machine-to-Machine Edges (Arrow points to accessed target) */}
        {edges.map((edge) => {
          const fromCenter = positions.get(edge.fromMachineId)
          const toCenter = positions.get(edge.toMachineId)
          if (!fromCenter || !toCenter) return null

          const hasReverse = edgePairSet.has(`${edge.toMachineId}::${edge.fromMachineId}`)
          const dx = toCenter.x - fromCenter.x
          const dy = toCenter.y - fromCenter.y
          const len = Math.max(1, Math.hypot(dx, dy))
          const nx = (-dy / len) * (hasReverse ? 12 : 0)
          const ny = (dx / len) * (hasReverse ? 12 : 0)

          const shiftedFrom = { x: fromCenter.x + nx, y: fromCenter.y + ny }
          const shiftedTo = { x: toCenter.x + nx, y: toCenter.y + ny }
          const hops = (edge.viaMachineIds ?? []).flatMap((id) => {
            const point = positions.get(id)
            return point ? [{ x: point.x + nx, y: point.y + ny }] : []
          })
          const route = [shiftedFrom, ...hops, shiftedTo]
          const segments = route.slice(1).map((end, i) => {
            const start = route[i]!
            const p1 = boundaryPoint(start, end)
            const p2 = boundaryPoint(end, start)
            return { p1, p2 }
          })
          const d = segments.map(({ p1, p2 }) => `M ${p1.x} ${p1.y} L ${p2.x} ${p2.y}`).join(" ")
          const middle = segments[Math.floor(segments.length / 2)]!
          const midX = (middle.p1.x + middle.p2.x) / 2
          const midY = (middle.p1.y + middle.p2.y) / 2

          const isSolid = edge.authState === "granted" && edge.connected
          const isRed = edge.authState === "granted" && !edge.connected
          const stroke = isSolid ? "#1f7a4c" : isRed ? "#e11d48" : "#94a3b8"
          const marker = isSolid ? "url(#arrow-solid)" : isRed ? "url(#arrow-red)" : "url(#arrow-gray)"
          const isSelected = selectedEdgeId === edge.id
          const relayLabel =
            edge.viaMachineNames?.length > 0
              ? `${isZh ? "经 " : "via "}${edge.viaMachineNames.join(" / ")}`
              : edge.transport==="public" ? (isZh?"公网 TCP":"Public TCP") : null

          return (
            <g
              key={edge.id}
              onPointerDown={ev=>ev.stopPropagation()}
              onClick={(ev) => {
                ev.stopPropagation()
                onSelectEdge(edge)
              }}
              className="cursor-pointer"
            >
              <path d={d} fill="none" stroke="transparent" strokeWidth={18} />
              {isSelected && (
                <path
                  d={d}
                  fill="none"
                  stroke={stroke}
                  strokeOpacity={0.22}
                  strokeWidth={8}
                  strokeLinecap="round"
                />
              )}
              <path
                d={d}
                fill="none"
                stroke={stroke}
                strokeWidth={isSelected ? 2.8 : 2.1}
                strokeDasharray={isSolid ? undefined : "6 5"}
                markerEnd={marker}
              />
              {isSolid && (edge.txBytesPerSec>0||edge.rxBytesPerSec>0) && (
                <path d={d} fill="none" stroke="#71dfb7" strokeWidth={3} strokeDasharray="5 18">
                  <animate attributeName="stroke-dashoffset" from="23" to="0" dur="0.8s" repeatCount="indefinite" />
                </path>
              )}
              {relayLabel && (
                <g transform={`translate(${midX}, ${midY})`}>
                  <rect
                    x={-Math.min(72, relayLabel.length * 4.4 + 10)}
                    y={-10}
                    width={Math.min(144, relayLabel.length * 8.8 + 20)}
                    height={19}
                    rx={9.5}
                    fill="#ffffff"
                    stroke={stroke}
                    strokeWidth={1.1}
                  />
                  <text x={0} y={3.5} textAnchor="middle" fontSize="9.5" fontWeight="600" fill="#18181b">
                    {relayLabel.length > 16 ? `${relayLabel.slice(0, 15)}…` : relayLabel}
                  </text>
                </g>
              )}
            </g>
          )
        })}

        <PhysicalLinks machines={machines} positions={positions} edge={edges.find(e=>e.id===selectedEdgeId)} />
        {/* 3. Live Drag-to-Connect Preview Arrow */}
        {dragStartCenter && dragCursor && (
          <path
            d={`M ${dragStartCenter.x} ${dragStartCenter.y} L ${
              dragTargetCenter ? boundaryPoint(dragTargetCenter, dragStartCenter).x : dragCursor.x
            } ${
              dragTargetCenter ? boundaryPoint(dragTargetCenter, dragStartCenter).y : dragCursor.y
            }`}
            fill="none"
            stroke="#1c57e8"
            strokeWidth={2.2}
            strokeDasharray="6 5"
            markerEnd="url(#arrow-preview)"
          />
        )}

        {/* 4. Top Wide & Flat Vantaloom Hub Bar */}
        <g>
          <rect
            x={HUB_BOX.x}
            y={HUB_BOX.y}
            width={HUB_BOX.w}
            height={HUB_BOX.h}
            rx={16}
            fill="#141416"
          />
          <circle cx={HUB_BOX.x + 26} cy={HUB_BOX.y + HUB_BOX.h / 2} r={4.5} fill="#22c55e" />
          <text
            x={HUB_BOX.x + 42}
            y={HUB_BOX.y + 30}
            fontSize="13.5"
            fontWeight="700"
            fill="#ffffff"
          >
            {hub.name || "Vantaloom Hub"}
          </text>
          <text
            x={HUB_BOX.x + HUB_BOX.w - 22}
            y={HUB_BOX.y + 30}
            textAnchor="end"
            fontSize="11"
            fontFamily="ui-monospace, monospace"
            fill="#a1a1aa"
          >
            {isZh
              ? `直连 ${hub.onlineCount} · 跳板 ${hub.bridgedCount} · 共 ${hub.totalMachines} 台`
              : `Direct ${hub.onlineCount} · Bridged ${hub.bridgedCount} · Total ${hub.totalMachines}`}
          </text>
        </g>

        {/* 5. Machine Island Nodes (Press & drag from one machine to another) */}
        {machines.map((m) => {
          const c = positions.get(m.id)
          if (!c) return null
          const isSelected = selectedMachineId === m.id
          const isDragSource = dragFromId === m.id
          const isDropTarget = hoverTargetId === m.id
          const dotColor = m.hubConnected
            ? "#1f7a4c"
            : m.hubViaMachineId
              ? "#1c57e8"
              : "#a1a1aa"

          return (
            <g
              key={m.id}
              transform={`translate(${c.x - NODE_W / 2}, ${c.y - NODE_H / 2})`}
              onPointerDown={(ev) => { if (!disabled) { onSelectMachine(m.id); layout.begin(ev,m.id) } }}
              className={disabled ? "cursor-default" : "cursor-grab active:cursor-grabbing"}
            >
              <rect
                width={NODE_W}
                height={NODE_H}
                rx={15}
                fill="#ffffff"
                stroke={
                  isDropTarget
                    ? "#1c57e8"
                    : isDragSource || isSelected
                      ? "#141416"
                      : "#e4e4e7"
                }
                strokeWidth={isDropTarget || isDragSource || isSelected ? 2 : 1.2}
              />
              <circle cx={18} cy={22} r={4.5} fill={dotColor} />
              <text x={30} y={26} fontSize="12.5" fontWeight="700" fill="#141416">
                {m.name.length > 17 ? `${m.name.slice(0, 16)}…` : m.name}
              </text>
              <text
                x={16}
                y={46}
                fontSize="10"
                fontFamily="ui-monospace, monospace"
                fill="#71717a"
              >
                {`${m.platform}/${m.arch} · ${m.localIp || m.publicIp || "—"}`.slice(0, 29)}
              </text>
              <circle cx={NODE_W} cy={NODE_H/2} r={8} fill="#1c57e8" stroke="white" strokeWidth={2.5}
                className="cursor-crosshair" onPointerDown={ev=>handleNodePointerDown(ev,m.id)}/>
              {m.public && publicLabel(m,isZh) ? (
                <text x={16} y={60} fontSize="10" fontWeight="600" fill={m.public.Expired?"#be123c":"#1c57e8"}>{publicLabel(m,isZh)}</text>
              ) : m.hubViaMachineName && !m.hubConnected && (
                <text x={16} y={60} fontSize="9.5" fontWeight="600" fill="#1c57e8">
                  {(isZh ? `经 ${m.hubViaMachineName}` : `via ${m.hubViaMachineName}`).slice(0, 25)}
                </text>
              )}
            </g>
          )
        })}
      </svg>
      <div className="absolute bottom-3 right-3 flex gap-3 rounded-xl border border-black/10 bg-white px-3 py-2 text-xs">
        <button onClick={layout.fit}>{isZh?"适应画布":"Fit"}</button>
        <button onClick={layout.reset}>{isZh?"恢复自动布局":"Auto layout"}</button>
      </div>

      {machines.length === 0 && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center pt-14 text-center text-[13px] text-[#8e8e94]">
          {isZh ? "当前账户暂无绑定设备，在客户端登录 Hub 后自动出现在此画布。" : "No devices registered yet."}
        </div>
      )}
    </div>
  )
}
