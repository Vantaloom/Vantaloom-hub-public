import { useEffect, useRef } from "react"
import { useAnimationFrame, useInView } from "motion/react"
import {
  Blocks,
  Bot,
  Clock,
  Code2,
  Cpu,
  Database,
  FileCode2,
  GitBranch,
  Globe,
  KeyRound,
  Layers,
  LayoutGrid,
  Monitor,
  Network,
  Plug,
  Puzzle,
  Search,
  ShieldCheck,
  Sparkles,
  Terminal,
  Webhook,
  Workflow,
  type LucideIcon,
} from "lucide-react"

import { BlurRevealText } from "../components/motion/BlurRevealText"
import { useLocale } from "../i18n/LocaleContext"

const HALO_PITCH = 132
const HALO_COUNT = 13
const HALO_TRACK_W = HALO_PITCH * HALO_COUNT

interface HaloTileMeta {
  bg: string
  icon: LucideIcon
}

const TOP_TILES: HaloTileMeta[] = [
  { bg: "#e88a6e", icon: Plug },
  { bg: "#2b6b46", icon: GitBranch },
  { bg: "#1c57e8", icon: Globe },
  { bg: "#e5a00d", icon: Workflow },
  { bg: "#1c1d21", icon: Terminal },
  { bg: "#d9561a", icon: Cpu },
  { bg: "#c92038", icon: ShieldCheck },
  { bg: "#e85d2a", icon: Code2 },
  { bg: "#f0c419", icon: Sparkles },
  { bg: "#d44b32", icon: Bot },
  { bg: "#5b4fe8", icon: Layers },
  { bg: "#2563eb", icon: Network },
  { bg: "#27272a", icon: Database },
]

const BOTTOM_TILES: HaloTileMeta[] = [
  { bg: "#2563eb", icon: Monitor },
  { bg: "#e88a6e", icon: LayoutGrid },
  { bg: "#e5a00d", icon: Clock },
  { bg: "#18181b", icon: KeyRound },
  { bg: "#2a201c", icon: FileCode2 },
  { bg: "#d9561a", icon: Webhook },
  { bg: "#be185d", icon: Search },
  { bg: "#1c57e8", icon: Blocks },
  { bg: "#2b6b46", icon: Puzzle },
  { bg: "#d6362b", icon: Terminal },
  { bg: "#e85d2a", icon: Cpu },
  { bg: "#f0c419", icon: Sparkles },
  { bg: "#c92038", icon: GitBranch },
]

const TOP_FOURIER = [130.291, 24.14, -11.531, -17.864, 12.649, 8.369, -23.223, 4.938, -16.033, -1.522, -6.36] as const
const BOT_FOURIER = [563.709, -22.246, 11.526, 17.79, -11.593, -7.313, 21.793, -4.232, 17.01, 1.599, 6.014] as const

function evalFourier(c: readonly number[], x: number): number {
  let y = c[0]!
  for (let k = 1; k <= 5; k++) {
    const a = (2 * Math.PI * k * x) / 1440
    y += c[2 * k - 1]! * Math.cos(a) + c[2 * k]! * Math.sin(a)
  }
  return y
}
function evalFourierSlope(c: readonly number[], x: number): number {
  let dy = 0
  for (let k = 1; k <= 5; k++) {
    const w = (2 * Math.PI * k) / 1440
    const a = w * x
    dy += w * (-c[2 * k - 1]! * Math.sin(a) + c[2 * k]! * Math.cos(a))
  }
  return dy
}
function haloTopY(leftX: number): number {
  return evalFourier(TOP_FOURIER, leftX + 48) - 86
}
function haloTopRot(leftX: number): number {
  return Math.max(-10, Math.min(10, evalFourierSlope(TOP_FOURIER, leftX + 48) * 18))
}
function haloBotY(leftX: number): number {
  return evalFourier(BOT_FOURIER, leftX + 48) - 510
}
function haloBotRot(leftX: number): number {
  return Math.max(-10, Math.min(10, evalFourierSlope(BOT_FOURIER, leftX + 48) * 18))
}

export function HaloWaveSection() {
  const { isZh } = useLocale()
  const haloRef = useRef<HTMLDivElement>(null)
  const haloInView = useInView(haloRef, { amount: 0.15 })
  const topTileRefs = useRef<(HTMLDivElement | null)[]>([])
  const botTileRefs = useRef<(HTMLDivElement | null)[]>([])
  const phaseRef = useRef(0)
  const startWallRef = useRef<number | null>(null)

  const paintHalo = (shift: number) => {
    for (let i = 0; i < HALO_COUNT; i++) {
      const topEl = topTileRefs.current[i]
      if (topEl) {
        const rawX = (((i * HALO_PITCH - 6 + HALO_PITCH - shift) % HALO_TRACK_W) + HALO_TRACK_W) % HALO_TRACK_W - HALO_PITCH
        topEl.style.transform = `translate3d(${rawX.toFixed(1)}px, ${haloTopY(rawX).toFixed(1)}px, 0) rotate(${haloTopRot(rawX).toFixed(2)}deg)`
      }
      const botEl = botTileRefs.current[i]
      if (botEl) {
        const rawX = (((i * HALO_PITCH + 84 + HALO_PITCH + shift) % HALO_TRACK_W) + HALO_TRACK_W) % HALO_TRACK_W - HALO_PITCH
        botEl.style.transform = `translate3d(${rawX.toFixed(1)}px, ${haloBotY(rawX).toFixed(1)}px, 0) rotate(${haloBotRot(rawX).toFixed(2)}deg)`
      }
    }
  }

  useEffect(() => {
    paintHalo(0)
  }, [])

  useAnimationFrame(() => {
    if (!haloInView) {
      startWallRef.current = null
      return
    }
    const now = performance.now()
    if (startWallRef.current === null) {
      startWallRef.current = now - (phaseRef.current / 99.0) * 1000
    }
    phaseRef.current = (((now - startWallRef.current) / 1000) * 99.0) % HALO_TRACK_W
    paintHalo(phaseRef.current)
  })

  return (
    <section id="halo" ref={haloRef} className="relative overflow-hidden py-14 md:py-16 xl:py-[88px]">
      <div className="surface-tile-union relative h-[186px] w-full">
        {TOP_TILES.map((tile, i) => {
          const Icon = tile.icon
          return (
            <div
              key={i}
              ref={(el) => {
                topTileRefs.current[i] = el
              }}
              className="absolute left-0 top-0 will-change-transform"
            >
              <div
                style={{ backgroundColor: tile.bg }}
                className="flex h-[96px] w-[96px] items-center justify-center rounded-[20px] text-white"
              >
                <Icon className="h-9 w-9" strokeWidth={1.65} />
              </div>
            </div>
          )
        })}
      </div>

      <div className="mx-auto flex h-[210px] max-w-[780px] flex-col items-center justify-center px-5 text-center sm:-mt-[8px] sm:h-[238px] sm:px-6 sm:pb-[6px]">
        <span className="mb-2 inline-flex h-8 w-8 items-center justify-center rounded-xl bg-white text-[#141416] shadow-[0_2px_10px_rgba(0,0,0,0.06)]">
          <Puzzle className="h-4 w-4" strokeWidth={1.75} />
        </span>
        <BlurRevealText
          as="h2"
          className={`mb-2 text-[clamp(32px,4.58vw,66px)] font-medium tracking-[-0.026em] text-[#1a1a1a] ${
            isZh ? "leading-[1.12]" : "leading-[1.03]"
          }`}
          tokens={
            isZh
              ? [{ text: "为你的每一种工作流", breakAfter: true }, { text: "自由扩展能力" }]
              : [{ text: "Extend everything", breakAfter: true }, { text: "you build with" }]
          }
        />
        <BlurRevealText
          as="p"
          delay={0.2}
          stagger={0.035}
          className="max-w-[400px] text-[13.5px] font-medium leading-[1.56] tracking-[-0.01em] text-[#52525b]"
          tokens={
            isZh
              ? [{ text: "基于 Cordis 插件内核与 GPL-3.0 市场，按需安装", breakAfter: true }, { text: "ACP 智能体、MCP 与本地原生扩展。" }]
              : [{ text: "Powered by Cordis & the GPL-3.0 registry — install", breakAfter: true }, { text: "ACP agents, MCP tools, and native sidecars on demand." }]
          }
        />
      </div>

      <div className="surface-tile-union relative h-[212px] w-full">
        {BOTTOM_TILES.map((tile, i) => {
          const Icon = tile.icon
          return (
            <div
              key={i}
              ref={(el) => {
                botTileRefs.current[i] = el
              }}
              className="absolute left-0 top-0 will-change-transform"
            >
              <div
                style={{ backgroundColor: tile.bg }}
                className="flex h-[96px] w-[96px] items-center justify-center rounded-[20px] text-white"
              >
                <Icon className="h-9 w-9" strokeWidth={1.65} />
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}
