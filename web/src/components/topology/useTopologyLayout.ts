import { useState, useRef, useMemo, useEffect, type PointerEvent } from "react"
import type { TopologyMachineNode } from "../../lib/topologyApi"

export interface Point {
  x: number
  y: number
}

export const CANVAS_W = 940
export const CANVAS_H = 480
export const HUB_BOX = { x: 190, y: 20, w: 560, h: 52, cx: 470, bottomY: 72 }
export const NODE_W = 194
export const NODE_H = 68

function computeMachinePositions(machines: TopologyMachineNode[]): Map<string, Point> {
  const pos = new Map<string, Point>()
  const n = machines.length
  if (n === 0) return pos
  if (n === 1) {
    pos.set(machines[0]!.id, { x: 450, y: 275 })
    return pos
  }
  if (n === 2) {
    pos.set(machines[0]!.id, { x: 260, y: 275 })
    pos.set(machines[1]!.id, { x: 640, y: 275 })
    return pos
  }
  const cols = Math.min(4, Math.max(2, Math.ceil(Math.sqrt(n + 1))))
  const rows = Math.ceil(n / cols)
  machines.forEach((m, idx) => {
    const row = Math.floor(idx / cols)
    const col = idx % cols
    const itemsInRow = row === rows - 1 ? n - row * cols : cols
    const usableW = CANVAS_W - 240
    const stepX = itemsInRow > 1 ? usableW / (itemsInRow - 1) : 0
    const startX = itemsInRow > 1 ? 120 : CANVAS_W / 2
    const arcLift = itemsInRow >= 3 && col > 0 && col < itemsInRow - 1 ? 34 : 0
    const baseY = rows === 1 ? 265 + arcLift : 210 + row * 145 + (row % 2 === 1 ? 10 : 0)
    pos.set(m.id, {
      x: startX + col * stepX,
      y: baseY,
    })
  })
  return pos
}

type Layout = Record<string, Point>
function readLayout(key: string): Layout {
  const raw = localStorage.getItem(key)
  if (!raw) return {}
  const data: Layout = JSON.parse(raw)
  return Object.fromEntries(
    Object.entries(data).filter(([, p]) => Number.isFinite(p?.x) && Number.isFinite(p?.y)),
  )
}
function bounds(positions: Map<string, Point>) {
  const pts = [...positions.values()]
  const x = Math.min(0, ...pts.map((p) => p.x - 125))
  const y = Math.min(0, ...pts.map((p) => p.y - 64))
  const width = Math.max(CANVAS_W, ...pts.map((p) => p.x + 125)) - x
  const height = Math.max(CANVAS_H, ...pts.map((p) => p.y + 64)) - y
  return { x, y, width, height }
}

export function useTopologyLayout(key: string, machines: TopologyMachineNode[]) {
  const svgRef = useRef<SVGSVGElement>(null)
  const [layout, setLayout] = useState<Layout>(() => readLayout(key))
  const positions = useMemo(() => {
    const points = computeMachinePositions(machines)
    for (const m of machines) if (layout[m.id]) points.set(m.id, layout[m.id]!)
    return points
  }, [layout, machines])
  const [view, setView] = useState(() => bounds(positions))
  const drag = useRef<{ id?: string; origin: Point; start: Point; inverse: DOMMatrix } | null>(null)
  const toSvgCoords = (x: number, y: number) =>
    new DOMPoint(x, y).matrixTransform(svgRef.current!.getScreenCTM()!.inverse())
  function begin(e: PointerEvent, id?: string) {
    if (e.button !== 0) return
    e.stopPropagation()
    const svg = svgRef.current!
    svg.setPointerCapture(e.pointerId)
    drag.current = {
      id,
      origin: id ? positions.get(id)! : view,
      start: toSvgCoords(e.clientX, e.clientY),
      inverse: svg.getScreenCTM()!.inverse(),
    }
  }
  function move(e: PointerEvent) {
    const d = drag.current
    if (!d) return
    const pt = new DOMPoint(e.clientX, e.clientY).matrixTransform(d.inverse)
    const dx = pt.x - d.start.x,
      dy = pt.y - d.start.y
    if (d.id) setLayout({ ...layout, [d.id]: { x: d.origin.x + dx, y: d.origin.y + dy } })
    else setView({ ...view, x: d.origin.x - dx, y: d.origin.y - dy })
  }
  function end() {
    if (drag.current?.id) localStorage.setItem(key, JSON.stringify(layout))
    drag.current = null
  }
  useEffect(() => {
    const svg = svgRef.current!
    function zoom(e: WheelEvent) {
      e.preventDefault()
      if (drag.current) return
      const pt = toSvgCoords(e.clientX, e.clientY)
      setView((v) => {
        const scale = e.deltaY > 0 ? 1.12 : 1 / 1.12
        if (v.width * scale < 240 || v.width * scale > 30000) return v
        return {
          x: pt.x + (v.x - pt.x) * scale,
          y: pt.y + (v.y - pt.y) * scale,
          width: v.width * scale,
          height: v.height * scale,
        }
      })
    }
    svg.addEventListener("wheel", zoom, { passive: false })
    return () => svg.removeEventListener("wheel", zoom)
  }, [])
  function reset() {
    localStorage.removeItem(key)
    setLayout({})
    setView(bounds(computeMachinePositions(machines)))
  }
  return {
    positions,
    svgRef,
    begin,
    move,
    end,
    toSvgCoords,
    reset,
    fit: () => setView(bounds(positions)),
    viewBox: [view.x, view.y, view.width, view.height].join(" "),
  }
}
