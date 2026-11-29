import { useEffect, useRef, useState } from "react"
import { motion, useAnimationFrame, useInView } from "motion/react"
import {
  Blocks,
  Bot,
  ChevronLeft,
  ChevronRight,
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

import { BlurRevealText, EASE_GALLERY } from "../components/motion/BlurRevealText"
import { SpeechPill } from "../components/ui/SpeechPill"
import { useLocale } from "../i18n/LocaleContext"

const HALO_PITCH = 132
const HALO_COUNT = 13
const HALO_TRACK_W = HALO_PITCH * HALO_COUNT

interface HaloTileMeta {
  bg: string
  icon: LucideIcon
}

// 严格承袭原 Halo 暖冷交替色板，采用零塑料反光的哑光纯色 + 居中纯白线性图标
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

// Exact 5-harmonic Fourier track fitted to 8fps Ref f_009..f_021 (N=140 tiles, RMSE=4.0px across full 1440px width)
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

const EXTENSION_CARDS: {
  title: string
  titleZh: string
  subtitle: string
  subtitleZh: string
  bg: string
  icon: LucideIcon
}[] = [
  {
    title: "ConPTY Terminal",
    titleZh: "ConPTY 原生终端",
    subtitle: "Native local shell",
    subtitleZh: "零延迟本机终端",
    bg: "#18181b",
    icon: Terminal,
  },
  {
    title: "MCP Gateway",
    titleZh: "MCP 通用网关",
    subtitle: "Plug any tool server",
    subtitleZh: "即插即用工具生态",
    bg: "#4f46e5",
    icon: Plug,
  },
  {
    title: "GenUI Canvas",
    titleZh: "GenUI 动态画布",
    subtitle: "Interactive visual nodes",
    subtitleZh: "交互式可视化节点",
    bg: "#e85d2a",
    icon: Layers,
  },
  {
    title: "Browser Bridge",
    titleZh: "浏览器调试桥",
    subtitle: "Live DOM & DevTools",
    subtitleZh: "实时 DOM 与视觉巡检",
    bg: "#1c57e8",
    icon: Globe,
  },
  {
    title: "Desktop Control",
    titleZh: "桌面控制",
    subtitle: "Cross-machine GUI ops",
    subtitleZh: "跨设备桌面自动化",
    bg: "#266b46",
    icon: Monitor,
  },
  {
    title: "Git & Diffs",
    titleZh: "Git 差异审查",
    subtitle: "Inline branch & review",
    subtitleZh: "分支隔离与行内审批",
    bg: "#e5a00d",
    icon: GitBranch,
  },
]

// LoomNet 四级智能连接阶梯（完美对应右下黑屏 4 行循环聚焦滚筒）
const LOOMNET_LADDER: { en: string; zh: string }[] = [
  { en: "LAN Direct", zh: "局域网直连" },
  { en: "WAN Direct", zh: "公网直连" },
  { en: "UDP Hole Punch", zh: "UDP 打洞直连" },
  { en: "Encrypted Relay", zh: "端到端加密中继" },
]

export function HaloAndStoryBento() {
  const { isZh, t } = useLocale()
  const haloRef = useRef<HTMLDivElement>(null)
  const haloInView = useInView(haloRef, { amount: 0.15 })
  const topTileRefs = useRef<(HTMLDivElement | null)[]>([])
  const botTileRefs = useRef<(HTMLDivElement | null)[]>([])
  const phaseRef = useRef(0)
  const startWallRef = useRef<number | null>(null)
  const [marketIdx, setMarketIdx] = useState(0)
  const [reelIndex, setReelIndex] = useState(0)

  useEffect(() => {
    const id = window.setInterval(() => {
      setReelIndex((i) => (i + 1) % LOOMNET_LADDER.length)
    }, 2400)
    return () => window.clearInterval(id)
  }, [])

  const paintHalo = (shift: number) => {
    for (let i = 0; i < HALO_COUNT; i++) {
      const topEl = topTileRefs.current[i]
      if (topEl) {
        const rawX = (((i * HALO_PITCH - 6 + HALO_PITCH - shift) % HALO_TRACK_W) + HALO_TRACK_W) % HALO_TRACK_W - HALO_PITCH
        const y = haloTopY(rawX)
        const rot = haloTopRot(rawX)
        topEl.style.transform = `translate3d(${rawX.toFixed(1)}px, ${y.toFixed(1)}px, 0) rotate(${rot.toFixed(2)}deg)`
      }
      const botEl = botTileRefs.current[i]
      if (botEl) {
        const rawX = (((i * HALO_PITCH + 84 + HALO_PITCH + shift) % HALO_TRACK_W) + HALO_TRACK_W) % HALO_TRACK_W - HALO_PITCH
        const y = haloBotY(rawX)
        const rot = haloBotRot(rawX)
        botEl.style.transform = `translate3d(${rawX.toFixed(1)}px, ${y.toFixed(1)}px, 0) rotate(${rot.toFixed(2)}deg)`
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

  const visibleMarket = [
    EXTENSION_CARDS[marketIdx % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 1) % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 2) % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 3) % EXTENSION_CARDS.length]!,
  ]
  const progressPct = ((marketIdx % EXTENSION_CARDS.length) / (EXTENSION_CARDS.length - 1)) * 72 + 28

  return (
    <>
      {/* ── Section 8: Extension & MCP 波浪卡墙（严格保留 5 阶傅里叶 99px/s 波浪轨道） ── */}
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
                ? [
                    { text: "为你的每一种工作流", breakAfter: true },
                    { text: "自由扩展能力" },
                  ]
                : [
                    { text: "Extend everything", breakAfter: true },
                    { text: "you build with" },
                  ]
            }
          />
          <BlurRevealText
            as="p"
            delay={0.2}
            stagger={0.035}
            className="max-w-[380px] text-[13.5px] font-medium leading-[1.56] tracking-[-0.01em] text-[#52525b]"
            tokens={
              isZh
                ? [
                    { text: "按最小权限接入 JS 插件、MCP 工具服务与", breakAfter: true },
                    { text: "本地原生 Sidecar。" },
                  ]
                : [
                    { text: "Plug in JS extensions, MCP servers, and local", breakAfter: true },
                    { text: "sidecars with scoped permissions." },
                  ]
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

      {/* ── Section 9: 非对称 2×2 Bento — Vantaloom 四大硬核特色 ── */}
      <section id="story" className="mx-auto max-w-[1440px] px-5 py-16 md:px-10 lg:px-16 xl:px-[165px] xl:pb-[112px] xl:pt-[128px]">
        <div className="mb-10 text-center xl:mb-10 xl:pl-[26px]">
          <p className="mb-3 text-[10.5px] font-semibold tracking-[0.18em] text-[#1a1a1a]/80 uppercase">
            {isZh ? (
              <>
                核心 <span className="text-[#2554ff]">架构设计</span>
              </>
            ) : (
              <>
                CORE <span className="text-[#2554ff]">ARCHITECTURE</span>
              </>
            )}
          </p>
          <BlurRevealText
            as="h2"
            className={`text-[clamp(34px,4.5vw,64px)] font-medium tracking-[-0.022em] text-[#1a1a1a] ${
              isZh ? "leading-[1.14]" : "leading-[1.06]"
            }`}
            tokens={
              isZh
                ? [
                    { text: "为真实工程而生，", breakAfter: true },
                    { text: "原生运行于你的硬件" },
                  ]
                : [
                    { text: "Built for real work", breakAfter: true },
                    { text: "on your hardware" },
                  ]
            }
          />
        </div>

        <div className="grid grid-cols-1 gap-[18px] md:grid-cols-2">
          {/* 左列 */}
          <div className="flex flex-col gap-[28px]">
            {/* Bento 1: 三种工作区布局叠卡呼吸 */}
            <motion.article
              initial={{ opacity: 0, y: 26 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, amount: 0.05 }}
              transition={{ duration: 0.72, ease: EASE_GALLERY }}
              className="surface-paper relative flex min-h-[438px] flex-col justify-between rounded-[26px] p-7 pb-6"
            >
              <div className="flex items-center justify-between">
                <span className="inline-flex items-center gap-1.5 rounded-full bg-[#fafafa] px-3 py-1.5 text-[11.5px] font-semibold text-[#18181b]">
                  <span className="flex h-4 w-4 items-center justify-center rounded-full bg-[#141416] text-white">
                    <LayoutGrid className="h-2.5 w-2.5" />
                  </span>
                  {t("3 Workspace Modes", "3 种工作区模式")}
                </span>
                <motion.div
                  animate={{ y: [0, -4, 0], rotate: [7, 4, 7] }}
                  transition={{ duration: 4.2, repeat: Infinity, ease: "easeInOut" }}
                >
                  <SpeechPill label={t("Canvas", "设计画布")} bg="#2541ff" rotate={0} />
                </motion.div>
              </div>

              <div className="surface-tile-union relative mb-auto mt-2 flex h-[196px] items-center justify-center">
                <motion.div
                  animate={{ rotate: [-11, -7, -11], x: [-26, -20, -26] }}
                  transition={{ duration: 5.2, repeat: Infinity, ease: "easeInOut" }}
                  whileHover={{ rotate: -16, x: -32 }}
                  className="absolute"
                >
                  <div className="flex h-[172px] w-[148px] flex-col items-center justify-center rounded-[18px] bg-[#1c57e8] text-white">
                    <Terminal className="h-10 w-10" strokeWidth={1.65} />
                    <span className="mt-3 text-[12px] font-medium text-white/90">
                      {t("Split IDE", "分屏 IDE")}
                    </span>
                  </div>
                </motion.div>
                <motion.div
                  animate={{ rotate: [10, 5, 10], x: [22, 16, 22], y: [14, 10, 14] }}
                  transition={{ duration: 5.2, repeat: Infinity, ease: "easeInOut" }}
                  whileHover={{ rotate: 15, x: 30 }}
                  className="absolute"
                >
                  <div className="flex h-[172px] w-[148px] flex-col items-center justify-center rounded-[18px] bg-[#e5a00d] text-white">
                    <Layers className="h-10 w-10" strokeWidth={1.65} />
                    <span className="mt-3 text-[12px] font-medium text-white/95">
                      {t("Canvas", "设计画布")}
                    </span>
                  </div>
                </motion.div>
                <motion.div
                  animate={{ rotate: [-2, 1.5, -2], y: [0, -4, 0] }}
                  transition={{ duration: 4.8, repeat: Infinity, ease: "easeInOut" }}
                  whileHover={{ y: -10, scale: 1.04 }}
                  className="relative z-10"
                >
                  <div className="flex h-[188px] w-[162px] flex-col items-center justify-center rounded-[20px] bg-[#1c1d21] text-white">
                    <LayoutGrid className="h-11 w-11" strokeWidth={1.65} />
                    <span className="mt-3 text-[12.5px] font-medium text-white/90">
                      {t("Card Flow", "对话卡片流")}
                    </span>
                  </div>
                </motion.div>
              </div>

              <div>
                <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.025em] text-[#1a1a1a]">
                  {t("Card, IDE, or Canvas", "卡片、IDE 或无限画布")}
                </h3>
                <p className="mb-4 text-[12px] font-medium leading-[1.55] tracking-[-0.01em] text-[#3f3f46]">
                  {t(
                    "Switch seamlessly between conversation cards, live split terminals, and a freeform design canvas.",
                    "在对话卡片流、实时分屏终端与自由设计画布之间随时切换，适配不同阶段的研发节奏。",
                  )}
                </p>
                <a
                  href="#docs"
                  className="inline-flex h-8 items-center rounded-full border border-black/[0.08] bg-white px-4 text-[11.5px] font-medium text-[#18181b] transition hover:border-black/25"
                >
                  {t("How it works", "了解工作原理")}
                </a>
              </div>
            </motion.article>

            {/* Bento 3: Go 单进程本地运行时海报卡 */}
            <motion.article
              initial={{ opacity: 0, y: 26 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, amount: 0.05 }}
              transition={{ duration: 0.72, ease: EASE_GALLERY }}
              className="overflow-hidden rounded-[26px] bg-[#f4f4f6]"
            >
              <motion.div
                whileHover={{ scale: 1.02 }}
                transition={{ duration: 0.55, ease: EASE_GALLERY }}
                className="relative flex h-[272px] w-full flex-col justify-between overflow-hidden bg-[#18181b] p-7 text-white"
              >
                <div className="flex items-center justify-between font-mono text-[11px] text-white/55">
                  <span>127.0.0.1:8780</span>
                  <span className="inline-flex items-center gap-1.5 text-emerald-400">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                    {t("Go Runtime Online", "Go 运行时在线")}
                  </span>
                </div>
                <div className="my-auto grid grid-cols-3 gap-3">
                  {[
                    { label: "ConPTY", bg: "#e85d2a", icon: Terminal },
                    { label: t("Git Core", "Git 核心"), bg: "#266b46", icon: GitBranch },
                    { label: t("Zero Cloud", "零云依赖"), bg: "#1c57e8", icon: Cpu },
                  ].map((b) => {
                    const Icon = b.icon
                    return (
                      <div
                        key={b.label}
                        style={{ backgroundColor: b.bg }}
                        className="flex h-[108px] flex-col items-center justify-center rounded-[16px] text-white"
                      >
                        <Icon className="h-7 w-7" strokeWidth={1.7} />
                        <span className="mt-2 text-[11px] font-medium text-white/90">{b.label}</span>
                      </div>
                    )
                  })}
                </div>
                <p className="font-mono text-[11px] text-white/50">
                  {t(
                    "Single binary · Offline ready · Your keys stay on disk",
                    "单二进制文件 · 支持离线运行 · 密钥仅留存本地磁盘",
                  )}
                </p>
              </motion.div>
              <div className="p-7">
                <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.025em] text-[#1a1a1a]">
                  {t("Single Go Binary, Zero Cloud", "单 Go 进程，零云端锁定")}
                </h3>
                <p className="mb-4 text-[12px] font-medium leading-[1.55] tracking-[-0.01em] text-[#3f3f46]">
                  {t(
                    "One local process serves your UI, real ConPTY terminals, and git workspace with zero cloud lock-in.",
                    "一个本地进程同时承载前端工作台、原生 ConPTY 终端与 Git 工作区，不依赖任何云端托管。",
                  )}
                </p>
                <a
                  href="#get-started"
                  className="inline-flex h-8 items-center rounded-full border border-black/[0.08] bg-white px-4 text-[11.5px] font-medium text-[#18181b] transition hover:border-black/25"
                >
                  {t("Install locally", "本地安装")}
                </a>
              </div>
            </motion.article>
          </div>

          {/* 右列 */}
          <div className="flex flex-col gap-[26px] md:mt-[56px] xl:mt-[88px]">
            {/* Bento 2: 克莱因蓝灵动眼球 — 全链路可观测与审批把关 */}
            <motion.article
              initial={{ opacity: 0, y: 26 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, amount: 0.05 }}
              transition={{ duration: 0.72, delay: 0.08, ease: EASE_GALLERY }}
              className="overflow-hidden rounded-[26px] bg-[#f4f4f6]"
            >
              <div className="relative flex h-[264px] w-full items-center justify-center overflow-hidden bg-[#1e3dff]">
                <motion.div
                  animate={{ rotate: 360 }}
                  transition={{ duration: 28, repeat: Infinity, ease: "linear" }}
                  className="pointer-events-none absolute h-[220px] w-[220px] rounded-full border border-dashed border-white/25"
                />
                <motion.div
                  animate={{ rotate: -360 }}
                  transition={{ duration: 20, repeat: Infinity, ease: "linear" }}
                  className="pointer-events-none absolute h-[168px] w-[168px] rounded-full border border-white/15"
                />
                <div className="relative flex h-[106px] w-[182px] items-center justify-center rounded-full bg-white shadow-[0_18px_40px_rgba(0,0,0,0.22)]">
                  <motion.div
                    animate={{
                      x: [-14, 16, 10, -16, -14],
                      y: [-6, -8, 8, 4, -6],
                    }}
                    transition={{ duration: 6.5, repeat: Infinity, ease: "easeInOut" }}
                    className="relative flex h-[70px] w-[70px] items-center justify-center rounded-full bg-[#1e3dff]"
                  >
                    <div className="h-[34px] w-[34px] rounded-full bg-[#141416]" />
                    <span className="absolute left-3 top-2.5 h-3 w-3 rounded-full bg-white" />
                  </motion.div>
                </div>
                <motion.span
                  animate={{ x: [-12, 12, -12] }}
                  transition={{ duration: 4.5, repeat: Infinity, ease: "easeInOut" }}
                  className="pointer-events-none absolute bottom-9 right-14 h-2.5 w-14 rounded-full bg-[#ff7a2f]"
                />
                <motion.span
                  animate={{ x: [10, -10, 10] }}
                  transition={{ duration: 5.2, repeat: Infinity, ease: "easeInOut" }}
                  className="pointer-events-none absolute left-14 top-9 h-2.5 w-10 rounded-full bg-[#ffd23f]"
                />
              </div>
              <div className="p-7 pb-9">
                <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.025em] text-[#1a1a1a]">
                  {t("Human-in-the-loop Control", "全链路人工审批把关")}
                </h3>
                <p className="mb-4 text-[12px] font-medium leading-[1.55] tracking-[-0.01em] text-[#3f3f46]">
                  {t(
                    "Watch every command, file write, and remote execution live — approve from desktop or mobile.",
                    "实时观测每一次命令执行、文件改动与跨机调用，随时在桌面端或手机端一键确认放行。",
                  )}
                </p>
                <a
                  href="#docs"
                  className="inline-flex h-8 items-center rounded-full border border-black/[0.08] bg-white px-4 text-[11.5px] font-medium text-[#18181b] transition hover:border-black/25"
                >
                  {t("Read more", "阅读文档")}
                </a>
              </div>
            </motion.article>

            {/* Bento 4: 深黑 4 行循环聚焦滚筒 — LoomNet 四级连接阶梯 */}
            <motion.article
              initial={{ opacity: 0, y: 26 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, amount: 0.05 }}
              transition={{ duration: 0.72, delay: 0.08, ease: EASE_GALLERY }}
              className="surface-paper relative flex min-h-[454px] items-end justify-center overflow-hidden rounded-[26px] px-8 pt-12"
            >
              <span className="absolute right-6 top-6 flex h-9 w-9 items-center justify-center rounded-full bg-[#141416] text-white">
                <Network className="h-4 w-4" />
              </span>

              <div className="flex h-[311px] w-[261px] flex-col items-center justify-center rounded-t-[28px] bg-[#161618] px-6 text-center shadow-[0_24px_48px_-12px_rgba(0,0,0,0.35)]">
                <span className="mb-7 text-[9px] font-semibold tracking-[0.2em] text-white/45 uppercase">
                  {t("LOOMNET LADDER", "LOOMNET 四级连接阶梯")}
                </span>
                <div className="flex flex-col gap-3">
                  {LOOMNET_LADDER.map((item, idx) => {
                    const isFocused = idx === reelIndex
                    return (
                      <motion.span
                        key={item.en}
                        animate={{
                          scale: isFocused ? 1.08 : 0.94,
                          opacity: isFocused ? 1 : 0.42,
                          y: isFocused ? 0 : idx < reelIndex ? -2 : 2,
                        }}
                        transition={{ duration: 0.55, ease: EASE_GALLERY }}
                        className={
                          isFocused
                            ? "text-[20px] font-semibold tracking-[-0.03em] text-white"
                            : "text-stroke-subtle text-[17px] font-semibold tracking-[-0.03em]"
                        }
                      >
                        {isZh ? item.zh : item.en}
                      </motion.span>
                    )
                  })}
                </div>
              </div>
            </motion.article>
          </div>
        </div>
      </section>

      {/* ── Section 10: 精选扩展与工作流能力（4 卡轮播，#extension 锚点） ── */}
      <section id="extension" className="mx-auto max-w-[1440px] px-5 pb-20 pt-16 md:px-10 lg:px-14 xl:px-[104px] xl:pb-28 xl:pt-[145px]">
        <div id="marketplace" className="mb-10 flex flex-wrap items-end justify-between gap-6 sm:mb-[48px]">
          <div>
            <p className="mb-2.5 text-[10px] font-semibold tracking-[0.20em] text-[#1a1a1a]/80 uppercase">
              {isZh ? (
                <>
                  内置即用 &amp; <span className="text-[#ba38e6]">开放扩展</span>
                </>
              ) : (
                <>
                  BUILT-IN &amp; <span className="text-[#ba38e6]">EXTENSIBLE</span>
                </>
              )}
            </p>
            <BlurRevealText
              as="h2"
              className={`text-[clamp(34px,4.5vw,62px)] font-medium tracking-[-0.022em] text-[#1a1a1a] ${
                isZh ? "leading-[1.14]" : "leading-[1.05]"
              }`}
              tokens={
                isZh
                  ? [
                      { text: "覆盖每套技术栈的", breakAfter: true },
                      { text: "精选扩展生态" },
                    ]
                  : [
                      { text: "Extensions", breakAfter: true },
                      { text: "for Every Stack" },
                    ]
              }
            />
          </div>

          <a
            href="#extensions"
            className="inline-flex h-9 items-center rounded-full bg-[#ba38e6] px-6 text-[12px] font-semibold text-white shadow-[0_10px_24px_-8px_rgba(186,56,230,0.55)] transition-transform hover:scale-105 active:scale-95"
          >
            {t("Explore All", "浏览全部扩展")}
          </a>
        </div>

        <div className="grid grid-cols-1 gap-7 lg:grid-cols-[288px_1fr]">
          <div className="flex flex-col justify-between gap-6">
            <BlurRevealText
              as="p"
              stagger={0.03}
              className="max-w-[260px] text-[13px] font-medium leading-[1.58] tracking-[-0.01em] text-[#1a1a1a] lg:-mt-[25px]"
              tokens={[
                {
                  text: t(
                    "Install JS plugins, MCP tool servers, or native sidecars — every extension runs locally with clear permission scopes.",
                    "自由安装 JS 插件、MCP 工具服务或原生 Sidecar——每个扩展均在本地以清晰权限边界运行。",
                  ),
                },
              ]}
            />
            <div className="flex items-center gap-2">
              <button
                type="button"
                aria-label={t("Previous", "上一组")}
                onClick={() => setMarketIdx((i) => (i - 1 + EXTENSION_CARDS.length) % EXTENSION_CARDS.length)}
                className="flex h-8 w-8 items-center justify-center rounded-full bg-[#f3f4f6] text-[#18181b] transition hover:bg-[#e5e7eb]"
              >
                <ChevronLeft className="h-4 w-4" />
              </button>
              <button
                type="button"
                aria-label={t("Next", "下一组")}
                onClick={() => setMarketIdx((i) => (i + 1) % EXTENSION_CARDS.length)}
                className="flex h-8 w-8 items-center justify-center rounded-full bg-[#f3f4f6] text-[#18181b] transition hover:bg-[#e5e7eb]"
              >
                <ChevronRight className="h-4 w-4" />
              </button>
            </div>
          </div>

          <div>
            <div className="surface-tile-union grid grid-cols-2 gap-3 sm:grid-cols-4">
              {visibleMarket.map((item, idx) => {
                const Icon = item.icon
                return (
                  <motion.div
                    key={item.title}
                    layout
                    initial={{ opacity: 0, y: 44, scale: 0.92, filter: "blur(10px)" }}
                    whileInView={{ opacity: 1, y: 0, scale: 1, filter: "blur(0px)" }}
                    viewport={{ once: true, amount: 0.05 }}
                    whileHover={{ y: -8, rotate: idx % 2 === 0 ? -1.5 : 1.5 }}
                    transition={{
                      duration: 0.34,
                      delay: idx * 0.16,
                      ease: EASE_GALLERY,
                    }}
                    className="group cursor-pointer"
                  >
                    <div
                      style={{ backgroundColor: item.bg }}
                      className="flex h-[197px] w-full flex-col items-center justify-center rounded-[20px] text-white"
                    >
                      <Icon className="h-12 w-12" strokeWidth={1.6} />
                    </div>
                    <p className="mt-3 text-[13.5px] font-semibold tracking-[-0.015em] text-[#1a1a1a]">
                      {isZh ? item.titleZh : item.title}
                    </p>
                    <p className="text-[11.5px] font-medium text-[#71717a]">
                      {isZh ? item.subtitleZh : item.subtitle}
                    </p>
                  </motion.div>
                )
              })}
            </div>

            <div className="mt-7 h-[2px] w-full overflow-hidden rounded-full bg-[#e4e4e7]">
              <motion.div
                className="h-full rounded-full bg-[#141416]"
                animate={{ width: `${progressPct}%` }}
                transition={{ duration: 0.45, ease: EASE_GALLERY }}
              />
            </div>
          </div>
        </div>
      </section>
    </>
  )
}
