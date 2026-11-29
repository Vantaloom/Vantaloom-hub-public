import { useRef, useState } from "react"
import { motion, useMotionValue, useScroll, useSpring, useTransform } from "motion/react"
import {
  Cpu,
  Globe,
  Monitor,
  Puzzle,
  Smartphone,
  Star,
  Tablet,
  Terminal,
} from "lucide-react"

import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import { AgentRoleCard, type AgentRoleId } from "../components/ui/AgentRoleCard"
import { ArtTile, type ArtVariant } from "../components/ui/ArtTile"
import { SpeechPill } from "../components/ui/SpeechPill"
import { StageFrame } from "../components/ui/StageFrame"
import { VantaloomMark } from "../components/ui/VantaloomMark"
import { useLocale } from "../i18n/LocaleContext"

const DOCK_ITEMS = [
  { id: "cli", bg: "#141416", fg: "#ffffff", Icon: Terminal, label: "CLI", distFromCenter: 3 },
  { id: "android", bg: "#e11d48", fg: "#ffffff", Icon: Smartphone, label: "Android", distFromCenter: 2 },
  { id: "tablet", bg: "#ffffff", fg: "#e85d2a", Icon: Tablet, label: "iPadOS", distFromCenter: 1 },
  { id: "desktop", bg: "#e85d2a", fg: "#ffffff", Icon: Monitor, label: "Desktop", featured: true, distFromCenter: 0 },
  { id: "linux", bg: "#ffffff", fg: "#141416", Icon: Cpu, label: "Linux Node", distFromCenter: 1 },
  { id: "hub", bg: "#1c57e8", fg: "#ffffff", Icon: Globe, label: "LoomNet Hub", distFromCenter: 2 },
  { id: "ext", bg: "#ffffff", fg: "#141416", Icon: Puzzle, label: "Extensions", distFromCenter: 3 },
]

function cubicBezier(x1: number, y1: number, x2: number, y2: number, x: number): number {
  if (x <= 0) return 0
  if (x >= 1) return 1
  const cx = 3 * x1
  const bx = 3 * (x2 - x1) - cx
  const ax = 1 - cx - bx
  const cy = 3 * y1
  const by = 3 * (y2 - y1) - cy
  const ay = 1 - cy - by
  let t = x
  for (let i = 0; i < 6; i++) {
    const xt = ((ax * t + bx) * t + cx) * t - x
    const dxt = (3 * ax * t + 2 * bx) * t + cx
    if (Math.abs(xt) < 1e-5 || Math.abs(dxt) < 1e-6) break
    t = Math.max(0, Math.min(1, t - xt / dxt))
  }
  return ((ay * t + by) * t + cy) * t
}

const clamp01 = (v: number) => Math.max(0, Math.min(1, v))
const lerp = (a: number, b: number, t: number) => a + (b - a) * t

interface WallTileSpec {
  id: string
  kind: "device" | "agent"
  device?: ArtVariant
  agent?: AgentRoleId
  x: number
  y: number
  w: number
  h: number
  col: number
  z: number
}

// 5 列透视画廊墙：全部替换为 Vantaloom 设备海报卡 + 纯哑光智能体色卡，保持高色彩密度与品牌统一
const WALL_TILES: WallTileSpec[] = [
  // Col 0 (far left)
  { id: "c0r0", kind: "device", device: "device-tablet",      x: 150, y: 59,  w: 164, h: 184, col: 0, z: 5 },
  { id: "c0r1", kind: "agent",  agent: "planner",             x: 150, y: 313, w: 164, h: 184, col: 0, z: 5 },
  { id: "c0r2", kind: "device", device: "device-laptop",      x: 150, y: 568, w: 164, h: 184, col: 0, z: 5 },
  // Col 1 (inner left)
  { id: "c1r0", kind: "device", device: "device-workstation", x: 356, y: 42,  w: 188, h: 184, col: 1, z: 10 },
  { id: "c1r1", kind: "agent",  agent: "designer",            x: 356, y: 312, w: 188, h: 184, col: 1, z: 10 },
  { id: "c1r2", kind: "device", device: "device-android",     x: 356, y: 582, w: 188, h: 184, col: 1, z: 10 },
  // Col 2 top & bottom
  { id: "c2r0", kind: "agent",  agent: "researcher",          x: 626, y: -38, w: 188, h: 186, col: 2, z: 12 },
  { id: "c2r2", kind: "agent",  agent: "deployer",            x: 626, y: 656, w: 188, h: 186, col: 2, z: 12 },
  // Col 3 (inner right)
  { id: "c3r0", kind: "device", device: "device-macstudio",   x: 893, y: 42,  w: 188, h: 184, col: 3, z: 10 },
  { id: "c3r1", kind: "device", device: "device-server",      x: 893, y: 312, w: 188, h: 184, col: 3, z: 10 },
  { id: "c3r2", kind: "agent",  agent: "builder",             x: 893, y: 582, w: 188, h: 184, col: 3, z: 10 },
  // Col 4 (far right)
  { id: "c4r0", kind: "device", device: "device-minipc",      x: 1126, y: 59,  w: 164, h: 184, col: 4, z: 5 },
  { id: "c4r1", kind: "agent",  agent: "reviewer",            x: 1126, y: 313, w: 164, h: 184, col: 4, z: 5 },
  { id: "c4r2", kind: "agent",  agent: "tester",              x: 1126, y: 568, w: 164, h: 184, col: 4, z: 5 },
]

function WallTileVisual({ spec, className }: { spec: WallTileSpec; className: string }) {
  if (spec.kind === "agent" && spec.agent) {
    return <AgentRoleCard role={spec.agent} compact className={className} />
  }
  return <ArtTile variant={spec.device!} className={className} />
}

function CenterFocalArtwork() {
  return (
    <div className="relative h-full w-full overflow-hidden bg-[#df5622]">
      {/* 极简多机编织拓扑几何纹样 */}
      <svg
        viewBox="0 0 600 600"
        preserveAspectRatio="xMidYMid slice"
        className="pointer-events-none absolute inset-0 h-full w-full"
        aria-hidden
      >
        <circle cx="300" cy="300" r="210" fill="none" stroke="#ffffff" strokeOpacity="0.14" strokeWidth="1.5" strokeDasharray="6 8" />
        <circle cx="300" cy="300" r="138" fill="none" stroke="#ffffff" strokeOpacity="0.22" strokeWidth="1.5" />
        <circle cx="300" cy="300" r="68" fill="#18181b" />
        <line x1="300" y1="300" x2="176" y2="196" stroke="#ffffff" strokeOpacity="0.35" strokeWidth="1.5" />
        <line x1="300" y1="300" x2="432" y2="210" stroke="#ffffff" strokeOpacity="0.35" strokeWidth="1.5" />
        <line x1="300" y1="300" x2="424" y2="416" stroke="#ffffff" strokeOpacity="0.35" strokeWidth="1.5" />
        <line x1="300" y1="300" x2="180" y2="410" stroke="#ffffff" strokeOpacity="0.35" strokeWidth="1.5" />
        <circle cx="176" cy="196" r="14" fill="#ffffff" />
        <circle cx="432" cy="210" r="11" fill="#fde68a" />
        <circle cx="424" cy="416" r="13" fill="#ffffff" />
        <circle cx="180" cy="410" r="10" fill="#fed7aa" />
      </svg>
      <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
        <VantaloomMark className="h-5 w-auto text-white" />
      </div>
    </div>
  )
}

export function DockToGallery() {
  const { t } = useLocale()
  const mouseX = useMotionValue(Infinity)
  const stageRef = useRef<HTMLDivElement>(null)
  const [starred, setStarred] = useState(false)

  const { scrollYProgress } = useScroll({
    target: stageRef,
    offset: ["start start", "end end"],
  })
  const p = useSpring(scrollYProgress, { stiffness: 125, damping: 26, mass: 0.4 })

  const wallDriftY = useTransform(p, (v) => -20 * cubicBezier(0.4, 0, 0.2, 1, clamp01((v - 0.88) / 0.12)))

  const dockY = useTransform(p, (v) => {
    if (v <= 0.08) return -10 * (v / 0.08)
    const u = cubicBezier(0.45, 0, 0.25, 1, clamp01((v - 0.08) / 0.26))
    return -10 - 255 * u
  })
  const dockOpacity = useTransform(p, (v) => 1 - cubicBezier(0.3, 0, 0.7, 1, clamp01((v - 0.22) / 0.1)))

  const heroWidth = useTransform(p, (v) => {
    const u = cubicBezier(0.28, 0.02, 0.22, 1, clamp01((v - 0.075) / 0.56))
    return lerp(1350, 369, u)
  })
  const heroHeight = useTransform(p, (v) => {
    const u = cubicBezier(0.28, 0.02, 0.22, 1, clamp01((v - 0.075) / 0.56))
    return lerp(460, 440, u)
  })
  const heroTop = useTransform(p, (v) => {
    const drift = -20 * cubicBezier(0.4, 0, 0.2, 1, clamp01((v - 0.88) / 0.12))
    if (v <= 0.075) {
      return lerp(602, 584, v / 0.075) + drift
    }
    const u = cubicBezier(0.26, 0.04, 0.2, 1, clamp01((v - 0.075) / 0.56))
    return lerp(584, 182, u) + drift
  })
  const heroRadius = useTransform(p, (v) => {
    const u = cubicBezier(0.3, 0, 0.3, 1, clamp01((v - 0.075) / 0.56))
    return lerp(28, 22, u)
  })

  const overlayOpacity = useTransform(p, (v) => cubicBezier(0.2, 0, 0.2, 1, clamp01((v - 0.54) / 0.22)))
  const overlayScale = useTransform(p, (v) => lerp(0.92, 1, cubicBezier(0.2, 0, 0.2, 1, clamp01((v - 0.54) / 0.22))))

  return (
    <>
      {/* ── 手机与竖屏平板专属 Dock + 多端能力墙（< 1024px） ── */}
      <section className="mx-auto max-w-[540px] px-5 py-14 md:max-w-[700px] md:px-10 md:py-20 lg:hidden">
        <div className="mb-6 flex justify-center md:mb-8">
          <div className="surface-paper inline-flex h-[54px] items-end gap-2 rounded-[18px] px-3 pb-2 md:h-[64px] md:gap-2.5 md:rounded-[20px] md:px-4 md:pb-2.5">
            {DOCK_ITEMS.map((item) => {
              const Icon = item.Icon
              const size = item.featured ? 46 : 34
              return (
                <span
                  key={item.id}
                  style={{ width: size, height: size, background: item.bg, color: item.fg }}
                  className="flex shrink-0 items-center justify-center rounded-[11px] shadow-[0_4px_12px_-4px_rgba(0,0,0,0.16)]"
                >
                  <Icon className="h-[46%] w-[46%]" strokeWidth={1.8} />
                </span>
              )
            })}
          </div>
        </div>

        <div className="surface-tile-union relative mb-4 overflow-hidden rounded-[22px] md:mb-5 md:rounded-[26px]">
          <div className="relative h-[340px] w-full md:h-[440px]">
            <CenterFocalArtwork />
            <div className="absolute inset-0 flex flex-col justify-between p-4">
              <div className="flex items-start justify-between">
                <div className="mt-4">
                  <SpeechPill label="LoomNet" bg="#b83b11" rotate={-8} />
                </div>
                <button
                  type="button"
                  onClick={() => setStarred((v) => !v)}
                  className="inline-flex h-8 items-center gap-1.5 rounded-full bg-white px-3.5 text-[11.5px] font-medium text-[#141416] shadow-xs"
                >
                  <Star
                    className={`h-3.5 w-3.5 ${
                      starred ? "fill-amber-400 text-amber-400" : "text-[#141416]"
                    }`}
                  />
                  {t("Star", "收藏")}
                </button>
              </div>
              <div className="flex items-center gap-2.5 text-white">
                <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-white text-[#141416] shadow-xs">
                  <Monitor className="h-3.5 w-3.5" />
                </span>
                <div className="leading-tight">
                  <p className="text-[11.5px] font-semibold">
                    {t("Vantaloom Core", "Vantaloom 核心")}
                  </p>
                  <p className="text-[10px] text-white/85">
                    {t("Every platform in sync", "全平台实时协同")}
                  </p>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="surface-tile-union grid grid-cols-3 gap-2.5 md:gap-4">
          {WALL_TILES.slice(0, 6).map((t) => (
            <WallTileVisual
              key={t.id}
              spec={t}
              className="aspect-square w-full rounded-[14px] md:rounded-[18px]"
            />
          ))}
        </div>
      </section>

      {/* ── 横屏平板与桌面端 5 列透视画廊墙 + 宽幅变形焦点卡（>= 1024px） ── */}
      <section id="gallery" ref={stageRef} className="relative hidden h-[260vh] lg:block">
        <div className="sticky top-0 flex h-screen w-full items-center justify-center overflow-hidden bg-[#f4f4f4]">
          <StageFrame>
            {/* ── 悬浮 macOS 物理放大全平台 Dock ── */}
            <motion.div
              style={{ y: dockY, opacity: dockOpacity }}
              className="absolute inset-x-0 top-[312px] z-30 flex justify-center"
            >
              <motion.div
                initial={{ scaleX: 0.32, opacity: 0, filter: "blur(10px)" }}
                whileInView={{ scaleX: 1, opacity: 1, filter: "blur(0px)" }}
                viewport={{ once: true, amount: 0.3 }}
                transition={{ duration: 0.75, ease: EASE_GALLERY }}
                onMouseMove={(e) => mouseX.set(e.pageX)}
                onMouseLeave={() => mouseX.set(Infinity)}
                className="surface-paper inline-flex h-[72px] items-end gap-3 rounded-[22px] px-5 pb-2.5"
              >
                {DOCK_ITEMS.map((item) => (
                  <DockIcon key={item.id} item={item} mouseX={mouseX} />
                ))}
              </motion.div>
            </motion.div>

            {/* ── 5 列透视画廊墙 + 宽幅变形焦点卡 ── */}
            <div className="surface-tile-union relative h-full w-full">
              {WALL_TILES.map((spec) => (
                <SurroundingTile key={spec.id} spec={spec} progress={p} wallDriftY={wallDriftY} />
              ))}

              <motion.div
                style={{
                  width: heroWidth,
                  height: heroHeight,
                  top: heroTop,
                  borderRadius: heroRadius,
                  left: "50%",
                  x: "-50%",
                }}
                className="absolute z-20 max-w-[1390px] overflow-hidden will-change-transform"
              >
                <CenterFocalArtwork />

                <motion.div
                  style={{ opacity: overlayOpacity, scale: overlayScale }}
                  className="absolute inset-0 flex flex-col justify-between p-5"
                >
                  <div className="flex items-start justify-between">
                    <div className="mt-8">
                      <SpeechPill label="LoomNet" bg="#b83b11" rotate={-10} />
                    </div>
                    <button
                      type="button"
                      onClick={() => setStarred((v) => !v)}
                      className="inline-flex h-8 items-center gap-1.5 rounded-full bg-white px-3.5 text-[11.5px] font-semibold text-[#141416] shadow-xs transition-transform hover:scale-105 active:scale-95"
                    >
                      <Star
                        className={`h-3.5 w-3.5 ${
                          starred ? "fill-amber-400 text-amber-400" : "text-[#141416]"
                        }`}
                      />
                      {t("Star", "收藏")}
                    </button>
                  </div>

                  <div className="flex items-center gap-2.5 text-white">
                    <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-white text-[#141416] shadow-xs">
                      <Monitor className="h-3.5 w-3.5" />
                    </span>
                    <div className="leading-tight">
                      <p className="text-[11.5px] font-semibold">
                        {t("Vantaloom Core", "Vantaloom 核心")}
                      </p>
                      <p className="text-[10px] text-white/85">
                        {t("Every platform in sync", "全平台实时协同")}
                      </p>
                    </div>
                  </div>
                </motion.div>
              </motion.div>
            </div>
          </StageFrame>
        </div>
      </section>
    </>
  )
}

function SurroundingTile({
  spec,
  progress,
  wallDriftY,
}: {
  spec: WallTileSpec
  progress: ReturnType<typeof useSpring>
  wallDriftY: ReturnType<typeof useTransform<number, number>>
}) {
  const settledCx = spec.x + spec.w / 2
  const settledCy = spec.y + spec.h / 2
  const originX = (720 + (settledCx - 720) * 0.48) - settledCx
  const originY = (520 + (settledCy - 402) * 0.44) - settledCy

  const x = useTransform(progress, (v) => {
    const u = cubicBezier(0.34, 0.12, 0.22, 1, clamp01((v - 0.22) / 0.42))
    return lerp(originX, 0, u)
  })
  const y = useTransform(progress, (v) => {
    const u = cubicBezier(0.34, 0.12, 0.22, 1, clamp01((v - 0.22) / 0.42))
    const drift = wallDriftY.get()
    return lerp(originY, 0, u) + drift
  })
  const scale = useTransform(progress, (v) => {
    const u = cubicBezier(0.34, 0.12, 0.22, 1, clamp01((v - 0.22) / 0.42))
    return lerp(0.76, 1, u)
  })
  const opacity = useTransform(progress, (v) => clamp01((v - 0.22) / 0.08))

  return (
    <motion.div
      style={{
        left: spec.x,
        top: spec.y,
        width: spec.w,
        height: spec.h,
        zIndex: spec.z,
        x,
        y,
        scale,
        opacity,
      }}
      className="absolute hidden will-change-transform sm:block"
    >
      <WallTileVisual spec={spec} className="h-full w-full rounded-[20px]" />
    </motion.div>
  )
}

function DockIcon({
  item,
  mouseX,
}: {
  item: (typeof DOCK_ITEMS)[number]
  mouseX: ReturnType<typeof useMotionValue<number>>
}) {
  const ref = useRef<HTMLButtonElement>(null)
  const distance = useTransform(mouseX, (val) => {
    const bounds = ref.current?.getBoundingClientRect() ?? { x: 0, width: 0 }
    return val - bounds.x - bounds.width / 2
  })
  const baseSize = item.featured ? 62 : 44
  const widthSync = useTransform(distance, [-110, 0, 110], [baseSize, baseSize + 18, baseSize])
  const width = useSpring(widthSync, { mass: 0.12, stiffness: 220, damping: 16 })

  const Icon = item.Icon

  return (
    <motion.button
      ref={ref}
      type="button"
      aria-label={item.label}
      initial={{ opacity: 0, scale: 0.35, y: 8 }}
      whileInView={{ opacity: 1, scale: 1, y: 0 }}
      viewport={{ once: true, amount: 0.3 }}
      transition={{
        duration: 0.55,
        delay: 0.08 + item.distFromCenter * 0.08,
        ease: EASE_GALLERY,
      }}
      style={{ width, height: width, background: item.bg, color: item.fg }}
      className="flex shrink-0 items-center justify-center rounded-[15px] shadow-[0_6px_16px_-6px_rgba(0,0,0,0.16)]"
    >
      <Icon className="h-[46%] w-[46%]" strokeWidth={1.8} />
    </motion.button>
  )
}
