import { useEffect, useRef, useState } from "react"
import {
  AnimatePresence,
  motion,
  useMotionValueEvent,
  useScroll,
  useSpring,
  useTransform,
} from "motion/react"
import { ChevronDown, ChevronUp } from "lucide-react"

import { BlurRevealText, EASE_GALLERY } from "../components/motion/BlurRevealText"
import { ArtTile, type ArtVariant } from "../components/ui/ArtTile"
import { PaperPlanesOverlay } from "../components/ui/PaperPlanesOverlay"
import { SpeechPill } from "../components/ui/SpeechPill"
import { StageFrame } from "../components/ui/StageFrame"
import { useLocale } from "../i18n/LocaleContext"

/**
 * 序列 A1（0–3s，101 帧 30fps 拟合，10 帧平均 SolidIoU = 90.4%）+
 * 序列 A2（3–6s，57 帧 15fps 测绘）：
 *
 * 关键不变量：
 * 1. 全程静态 zIndex = index + 1（1..7 永不翻转），彻底杜绝叠牌/展开过程中的 z-fighting 闪烁；
 * 2. 全程 7 卡共享外层非旋转 .surface-tile-union（GPU 先合并 alpha 剪影再做单次投影），杜绝叠卡时阴影叠加变黑；
 * 3. 3.3s→4.1s 滚轮合牌：7 卡顺原左→右层级紧缩至居中偏下 (cx=682, cy=528)，Hero 标题/按钮自然向上滚出视口；
 * 4. 4.2s→5.4s E-Commerce 展开：整列牌沿右下对角线平滑滑出并微放大（1.00→1.07），Card 0..4 精准落位 5 卡阶梯，
 *    Card 5..6（含顶层绿卡）顺同一对角轨迹自然滑出右下视口外，零突兀消失、零层级切换。
 */
const EASE_RISE = [0.26, 0.45, 0.44, 0.98] as const
const EASE_SCALE = [0.35, 0.0, 0.55, 1.0] as const
const EASE_UNROT = [0.55, 0.0, 0.4, 1.0] as const
const EASE_FAN = [0.53, 0.0, 0.22, 1.0] as const

const HERO_CARDS: {
  id: number
  variant: ArtVariant
  // 0–3s Hero 扇形稳态（相对舞台中心 x=720, y=441）
  fanX: number
  fanY: number
  fanRot: number
  // 3.8s–4.1s（a_015..a_017）紧叠牌中心 (cx=682, cy=528 -> 相对 720,441 为 dx=-38, dy=+87)
  deckX: number
  deckY: number
  // 5.4s（a_037）E-Commerce 右下对角 5 卡阶梯（Card 0..4 落位，Card 5..6 顺轨迹滑出右下视口）
  cascadeX: number
  cascadeY: number
}[] = [
    {
      id: 0,
      variant: "device-workstation",
      fanX: -386,
      fanY: 22,
      fanRot: -11.0,
      deckX: -38.5,
      deckY: 86,
      cascadeX: -66, // 7 卡完整留在视口内右下阶梯（按图一收尾 + 精确对准 a_037 左端 x=538）
      cascadeY: 80,
    },
    {
      id: 1,
      variant: "device-laptop",
      fanX: -252,
      fanY: -6, // 左气泡对应卡：微抽高位
      fanRot: -6.0,
      deckX: -38.2,
      deckY: 86,
      cascadeX: 38,
      cascadeY: 106,
    },
    {
      id: 2,
      variant: "device-macstudio",
      fanX: -124,
      fanY: 1,
      fanRot: -2.8,
      deckX: -38,
      deckY: 86,
      cascadeX: 142,
      cascadeY: 132,
    },
    {
      id: 3,
      variant: "device-tablet",
      fanX: 0,
      fanY: 0,
      fanRot: 0,
      deckX: -37.8,
      deckY: 86,
      cascadeX: 246,
      cascadeY: 158,
    },
    {
      id: 4,
      variant: "device-minipc",
      fanX: 124,
      fanY: 1,
      fanRot: 2.8,
      deckX: -37.5,
      deckY: 86,
      cascadeX: 350,
      cascadeY: 184,
    },
    {
      id: 5,
      variant: "device-server",
      fanX: 252,
      fanY: 9,
      fanRot: 5.2,
      deckX: -37.2,
      deckY: 86,
      cascadeX: 454,
      cascadeY: 208,
    },
    {
      id: 6,
      variant: "device-android",
      fanX: 386,
      fanY: 2, // 右气泡对应卡：微抽高位，始终位于最顶层 z=7，稳态停在右下角不出画
      fanRot: 7.0,
      deckX: -37,
      deckY: 86,
      cascadeX: 556,
      cascadeY: 224,
    },
  ]

/**
 * 第二屏「单智能体跨多台机器干活」巡航气泡剧本：
 * - 7 张设备卡片位置不动，两枚工作气泡在不同设备顶边之间平滑弹簧移动并切任务；
 * - 坐标基于 1440×765 StageFrame 中每张卡斜排展开后的中心与顶边，严格避免碰撞与超屏。
 */
const AGENT_MISSIONS: {
  primary: { cardIndex: number; label: string; labelZh: string; x: number; y: number; rotate: number }
  secondary: { cardIndex: number; label: string; labelZh: string; x: number; y: number; rotate: number }
}[] = [
  {
    primary: {
      cardIndex: 0,
      label: "Codex building on Linux Rig",
      labelZh: "Codex 正在 Linux 工作站编译",
      x: 656,
      y: 368,
      rotate: -3.5,
    },
    secondary: {
      cardIndex: 4,
      label: "Runner indexing Mini PC",
      labelZh: "Runner 正在 Mini PC 建索引",
      x: 1054,
      y: 472,
      rotate: 3,
    },
  },
  {
    primary: {
      cardIndex: 1,
      label: "Claude editing on MacBook",
      labelZh: "Claude 正在 MacBook 改代码",
      x: 760,
      y: 394,
      rotate: -2.5,
    },
    secondary: {
      cardIndex: 5,
      label: "Deployer testing on Server",
      labelZh: "Deployer 正在服务器跑回归",
      x: 1148,
      y: 496,
      rotate: 2.5,
    },
  },
  {
    primary: {
      cardIndex: 2,
      label: "Codex compiling on Mac Studio",
      labelZh: "Codex 正在 Mac Studio 打包",
      x: 862,
      y: 420,
      rotate: -3,
    },
    secondary: {
      cardIndex: 6,
      label: "Approved from Android",
      labelZh: "已由 Android 端审批通过",
      x: 1214,
      y: 510,
      rotate: 3.5,
    },
  },
  {
    primary: {
      cardIndex: 3,
      label: "Canvas syncing on iPad",
      labelZh: "设计画布正在同步到 iPad",
      x: 966,
      y: 446,
      rotate: -2,
    },
    secondary: {
      cardIndex: 0,
      label: "Tests green on Linux Rig",
      labelZh: "Linux 工作站测试全部通过",
      x: 656,
      y: 368,
      rotate: -3,
    },
  },
  {
    primary: {
      cardIndex: 1,
      label: "Claude reviewing on MacBook",
      labelZh: "Claude 正在 MacBook 审查差异",
      x: 760,
      y: 394,
      rotate: -3,
    },
    secondary: {
      cardIndex: 4,
      label: "Cache warming on Mini PC",
      labelZh: "Mini PC 正在预热构建缓存",
      x: 1054,
      y: 472,
      rotate: 3,
    },
  },
]

const MOBILE_SHOWCASE_DEVICES: {
  variant: ArtVariant
  name: string
  mission: string
  missionZh: string
}[] = [
  {
    variant: "device-workstation",
    name: "Linux Rig",
    mission: "Codex building on Linux Rig",
    missionZh: "Codex 正在 Linux 工作站编译",
  },
  {
    variant: "device-laptop",
    name: "MacBook",
    mission: "Claude editing on MacBook",
    missionZh: "Claude 正在 MacBook 改代码",
  },
  {
    variant: "device-macstudio",
    name: "Mac Studio",
    mission: "Codex compiling on Mac Studio",
    missionZh: "Codex 正在 Mac Studio 打包",
  },
  {
    variant: "device-tablet",
    name: "iPad",
    mission: "Canvas syncing on iPad",
    missionZh: "设计画布正在同步到 iPad",
  },
  {
    variant: "device-minipc",
    name: "Mini PC",
    mission: "Runner indexing Mini PC",
    missionZh: "Runner 正在 Mini PC 建索引",
  },
  {
    variant: "device-android",
    name: "Android",
    mission: "Approved from Android",
    missionZh: "已由 Android 端审批通过",
  },
]

export function HeroToShowcase() {
  const { isZh, t } = useLocale()
  const containerRef = useRef<HTMLDivElement>(null)
  const [missionStep, setMissionStep] = useState(0)
  const [cascadeReady, setCascadeReady] = useState(false)

  const { scrollYProgress } = useScroll({
    target: containerRef,
    offset: ["start start", "end end"],
  })
  const p = useSpring(scrollYProgress, { stiffness: 120, damping: 24, mass: 0.4 })

  useMotionValueEvent(scrollYProgress, "change", (latest) => {
    const ready = latest >= 0.72
    setCascadeReady((prev) => (prev === ready ? prev : ready))
  })

  useEffect(() => {
    const timer = window.setInterval(() => {
      setMissionStep((s) => (s + 1) % AGENT_MISSIONS.length)
    }, 2900)
    return () => window.clearInterval(timer)
  }, [])

  const currentMission = AGENT_MISSIONS[missionStep]
  const mobileActiveIndex = missionStep % MOBILE_SHOWCASE_DEVICES.length

  // Hero 文字与按钮随滚轮自然向上离开视口（对照 a_006..a_015 逐帧精校）
  const heroTitleY = useTransform(p, [0, 0.08, 0.14, 0.21, 0.28, 0.34], [0, 0, -16, -84, -270, -440])
  const heroTitleOpacity = useTransform(p, [0, 0.22, 0.27], [1, 1, 0])

  const heroSubY = useTransform(p, [0, 0.08, 0.14, 0.21, 0.28, 0.36], [0, 0, -14, -74, -295, -490])
  const heroSubOpacity = useTransform(p, [0, 0.29, 0.36], [1, 1, 0])

  const heroPillsY = useTransform(p, [0, 0.08, 0.14, 0.21, 0.28, 0.34], [0, 0, -16, -82, -270, -440])
  const heroPillsOpacity = useTransform(p, [0, 0.21, 0.27], [1, 1, 0])

  // E-Commerce 左侧文案逐行光学去模糊显现（精校 a_016 眉标 -> a_020 行1 -> a_023 行3 -> a_026 按钮微上浮落位）
  const ecomEyebrowOpacity = useTransform(p, [0.4, 0.45], [0, 1])
  const ecomLine1Opacity = useTransform(p, [0.5, 0.59], [0, 1])
  const ecomLine1Blur = useTransform(p, [0.5, 0.59], ["blur(10px)", "blur(0px)"])
  const ecomLine2Opacity = useTransform(p, [0.55, 0.64], [0, 1])
  const ecomLine2Blur = useTransform(p, [0.55, 0.64], ["blur(10px)", "blur(0px)"])
  const ecomLine3Opacity = useTransform(p, [0.6, 0.68], [0, 1])
  const ecomLine3Blur = useTransform(p, [0.6, 0.68], ["blur(10px)", "blur(0px)"])
  const ecomBodyOpacity = useTransform(p, [0.64, 0.72], [0, 1])
  const ecomBodyBlur = useTransform(p, [0.64, 0.72], ["blur(8px)", "blur(0px)"])
  const ecomCtaOpacity = useTransform(p, [0.67, 0.75], [0, 1])
  const ecomCtaBlur = useTransform(p, [0.67, 0.75], ["blur(8px)", "blur(0px)"])
  const ecomCtaY = useTransform(p, [0.67, 0.78], [20, 0])

  // @howard 与 @robin 在 7 卡阶梯到位时清晰弹出（对准 a_030..a_037）
  const howardOpacity = useTransform(p, [0.76, 0.84], [0, 1])
  const howardScale = useTransform(p, [0.76, 0.84], [0.65, 1])
  const robinOpacity = useTransform(p, [0.8, 0.88], [0, 1])
  const robinScale = useTransform(p, [0.8, 0.88], [0.65, 1])
  const arrowsOpacity = useTransform(p, [0.8, 0.9], [0, 1])

  return (
    <>
      {/* ── 手机与竖屏平板专属 Hero + E-Commerce 响应式布局（< 1024px，零裁剪零溢出） ── */}
      <section className="relative overflow-hidden bg-[#f4f4f4] px-5 pb-14 pt-[92px] md:px-10 md:pb-20 md:pt-[118px] lg:hidden">
        <div className="mx-auto flex max-w-[440px] flex-col items-center text-center md:max-w-[680px]">
          <h1 className="mb-8 text-[30px] font-medium leading-[1.12] tracking-[-0.03em] text-[#1a1a1a] sm:text-[36px] md:mb-10 md:text-[56px]">
            {t("A local workspace built", "为每一台设备而生的")}
            <br />
            {t("for every machine.", "本地工作台。")}
          </h1>

          <div className="surface-tile-union relative mb-8 flex h-[168px] w-full items-center justify-center md:mb-10 md:h-[228px]">
            {(
              [
                { v: "device-workstation", x: -102, y: 14, r: -11, z: 1 },
                { v: "device-laptop", x: -52, y: 2, r: -5, z: 2 },
                { v: "device-macstudio", x: 0, y: -2, r: 0, z: 3 },
                { v: "device-minipc", x: 52, y: 3, r: 5, z: 4 },
                { v: "device-android", x: 102, y: 12, r: 10, z: 5 },
              ] as { v: ArtVariant; x: number; y: number; r: number; z: number }[]
            ).map((c) => (
              <div
                key={c.v}
                style={{
                  transform: `translate3d(${c.x}px, ${c.y}px, 0) rotate(${c.r}deg)`,
                  zIndex: c.z,
                }}
                className="absolute md:scale-[1.32]"
              >
                <ArtTile variant={c.v} className="h-[118px] w-[134px] rounded-[16px]" />
              </div>
            ))}
            <PaperPlanesOverlay variant="mobile" />
            <div className="absolute left-3 top-0 z-30 md:left-10 md:top-2">
              <SpeechPill label={t("LAN Direct", "局域网直连")} bg="#2758e9" rotate={-4} />
            </div>
            <div className="absolute right-3 top-1 z-30 md:right-10 md:top-3">
              <SpeechPill label={t("P2P Direct", "P2P 直连")} bg="#6ca78d" rotate={6} />
            </div>
          </div>

          <p className="mb-6 max-w-[300px] text-[12px] font-medium leading-[1.5] text-[#52525b] md:mb-7 md:max-w-[460px] md:text-[14px]">
            {t(
              "Zero cloud lock-in. Connect your machines over LoomNet with agents, terminals, and plugins.",
              "告别云端锁定。通过 LoomNet 将你的所有设备与智能体、终端和插件无缝相连。",
            )}
          </p>

          <div className="flex items-center gap-4 md:gap-6">
            <a
              href="#get-started"
              className="inline-flex h-9 items-center justify-center rounded-full bg-[#1a1a1a] px-6 text-[11.5px] font-medium text-white md:h-10 md:px-7 md:text-[13px]"
            >
              {t("Join for free", "免费开始")}
            </a>
            <a
              href="#docs"
              className="inline-flex h-9 items-center px-3 text-[12px] font-medium text-[#52525b] md:text-[13.5px]"
            >
              {t("Read more", "阅读文档")}
            </a>
          </div>
        </div>

        {/* 手机与竖屏平板第二屏：单智能体跨机干活演示 */}
        <div className="mx-auto mt-16 max-w-[440px] md:mt-24 md:max-w-[680px]">
          <p className="mb-2.5 text-[10px] font-semibold tracking-[0.18em] text-[#1a1a1a]/75 uppercase md:text-[11px]">
            {t("LOOMNET AGENTS", "LOOMNET 智能体调度")}
          </p>
          <h2 className="mb-4 text-[34px] font-medium leading-[1.1] tracking-[-0.03em] text-[#1a1a1a] md:mb-5 md:text-[50px]">
            {t("One agent,", "一个智能体，")}
            <br />
            <span className="text-[#8f221c]">{t("dispatching work", "跨多台机器")}</span>
            <br />
            {t("across machines.", "协同干活。")}
          </h2>
          <p className="mb-5 max-w-[300px] text-[11.5px] font-medium leading-[1.58] text-[#262626] md:mb-7 md:max-w-[400px] md:text-[13.5px]">
            {t(
              "Kick off a task from your phone, build on your Linux rig, and review on Mac Studio. One agent orchestrates every connected machine in sync.",
              "在手机上发起任务，在 Linux 工作站上编译，在 Mac Studio 上审查预览。一个智能体即可同步调度所有已连接设备。",
            )}
          </p>

          <div className="mb-5 flex items-center gap-4 md:mb-7 md:gap-6">
            <a
              href="#get-started"
              className="inline-flex h-9 items-center justify-center rounded-full bg-[#1a1a1a] px-6 text-[11.5px] font-medium text-white md:h-10 md:px-7 md:text-[13px]"
            >
              {t("Join for free", "免费开始")}
            </a>
            <a
              href="#docs"
              className="inline-flex h-9 items-center px-3 text-[12px] font-medium text-[#52525b] md:text-[13.5px]"
            >
              {t("Read more", "阅读文档")}
            </a>
          </div>

          <div className="mb-3 flex min-h-[34px] items-center">
            <AnimatePresence mode="wait">
              <motion.div
                key={`${mobileActiveIndex}-${isZh ? "zh" : "en"}`}
                initial={{ opacity: 0, y: 6, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={{ opacity: 0, y: -5, scale: 0.96 }}
                transition={{ duration: 0.28, ease: EASE_GALLERY }}
              >
                <SpeechPill
                  size="agent"
                  pulse
                  tail="left"
                  label={
                    isZh
                      ? MOBILE_SHOWCASE_DEVICES[mobileActiveIndex].missionZh
                      : MOBILE_SHOWCASE_DEVICES[mobileActiveIndex].mission
                  }
                  bg="#b74a3e"
                  rotate={-1.5}
                />
              </motion.div>
            </AnimatePresence>
          </div>

          <div className="surface-tile-union relative mt-3 grid grid-cols-3 gap-2.5 md:gap-4">
            {MOBILE_SHOWCASE_DEVICES.map((device, idx) => {
              const isWorking = idx === mobileActiveIndex
              return (
                <motion.div
                  key={device.variant}
                  animate={{ y: isWorking ? -5 : 0, scale: isWorking ? 1.03 : 1 }}
                  transition={{ type: "spring", stiffness: 260, damping: 22 }}
                  className={`rounded-[14px] transition-shadow md:rounded-[18px] ${
                    isWorking ? "ring-2 ring-[#b74a3e]/80 ring-offset-2 ring-offset-[#f4f4f4]" : ""
                  }`}
                >
                  <ArtTile
                    variant={device.variant}
                    className="aspect-[1.12/1] w-full rounded-[14px] md:rounded-[18px]"
                  />
                </motion.div>
              )
            })}
          </div>
        </div>
      </section>

      {/* ── 横屏平板与桌面端 0–6s 完整逐帧舞台（>= 1024px，StageFrame 自动适配宽/高零裁剪） ── */}
      <section id="hero" ref={containerRef} className="relative hidden h-[280vh] lg:block">
        <div className="sticky top-0 flex h-screen w-full items-center justify-center overflow-hidden bg-[#f4f4f4]">
          {/* 画廊棉纸极淡日光柔波 */}
          <svg
            aria-hidden
            viewBox="0 0 1440 765"
            preserveAspectRatio="xMidYMid slice"
            className="pointer-events-none absolute inset-0 h-full w-full opacity-[0.65]"
          >
            <defs>
              <filter id="paperWave" x="-20%" y="-20%" width="140%" height="140%">
                <feGaussianBlur stdDeviation="42" />
              </filter>
            </defs>
            <g filter="url(#paperWave)">
              <path
                d="M-120,140 C260,60 440,390 780,330 C1100,270 1240,80 1560,170 L1560,245 C1220,165 1080,380 760,440 C400,500 220,170 -120,250 Z"
                fill="#e9e9ec"
              />
              <path
                d="M-60,540 C280,450 520,680 880,610 C1160,550 1320,420 1540,510 L1540,600 C1290,510 1120,670 840,715 C500,765 240,560 -60,640 Z"
                fill="#ececef"
              />
            </g>
          </svg>

        <StageFrame>
            {/* ── Beat 1: Hero 居中标题（Pass 5 精校 72px Medium -0.030em, top=116） ── */}
            <motion.div
              style={{ opacity: heroTitleOpacity, y: heroTitleY }}
              className="pointer-events-none absolute inset-x-0 top-[116px] z-20 flex flex-col items-center text-center"
            >
              <BlurRevealText
                as="h1"
                immediate
                stagger={0.135}
                delay={0.18}
                className={`text-[clamp(42px,5.0vw,72px)] font-medium tracking-[-0.03em] text-[#1a1a1a] ${
                  isZh ? "leading-[1.12]" : "leading-[1.05]"
                }`}
                tokens={
                  isZh
                    ? [
                        { text: "为每一台设备而生的", breakAfter: true },
                        { text: "本地工作台。" },
                      ]
                    : [
                        { text: "A local workspace built", breakAfter: true },
                        { text: "for every machine." },
                      ]
                }
              />
            </motion.div>

            {/* ── Beat 3: 左侧 LOOMNET AGENTS 多机智能体调度文案 ── */}
            <div className="absolute left-6 top-[92px] z-20 max-w-[540px] sm:left-[104px]">
              <motion.p
                style={{ opacity: ecomEyebrowOpacity }}
                className="mb-[15px] text-[10.5px] font-semibold tracking-[0.22em] text-[#1a1a1a]/75 uppercase"
              >
                {t("LOOMNET AGENTS", "LOOMNET 智能体调度")}
              </motion.p>
              <h2
                className={`mb-[44px] text-[clamp(40px,4.52vw,65px)] font-medium tracking-[-0.028em] text-[#1a1a1a] ${
                  isZh ? "leading-[1.12]" : "leading-[1.06]"
                }`}
              >
                <motion.span
                  style={{ opacity: ecomLine1Opacity, filter: ecomLine1Blur }}
                  className="block"
                >
                  {t("One agent,", "一个智能体，")}
                </motion.span>
                <motion.span
                  style={{ opacity: ecomLine2Opacity, filter: ecomLine2Blur }}
                  className="block text-[#8f221c]"
                >
                  {t("dispatching work", "跨多台机器")}
                </motion.span>
                <motion.span
                  style={{ opacity: ecomLine3Opacity, filter: ecomLine3Blur }}
                  className="block"
                >
                  {t("across machines.", "协同干活。")}
                </motion.span>
              </h2>
              <motion.p
                style={{ opacity: ecomBodyOpacity, filter: ecomBodyBlur }}
                className="mb-[54px] max-w-[306px] text-[12.5px] font-medium leading-[1.6] tracking-[-0.008em] text-[#262626]"
              >
                {t(
                  "Kick off a task from your phone, build on your Linux rig, and review on Mac Studio. One agent orchestrates every connected machine in sync.",
                  "在手机上发起任务，在 Linux 工作站上编译，在 Mac Studio 上审查预览。一个智能体即可同步调度所有已连接设备。",
                )}
              </motion.p>
              <motion.div
                style={{ opacity: ecomCtaOpacity, filter: ecomCtaBlur, y: ecomCtaY }}
                className="flex items-center gap-[30px]"
              >
                <a
                  href="#get-started"
                  className="inline-flex h-[35px] w-[156px] items-center justify-center rounded-full bg-[#1a1a1a] text-[12px] font-medium text-white transition-transform hover:scale-[1.02] active:scale-[0.98]"
                >
                  {t("Join for free", "免费开始")}
                </a>
                <a
                  href="#docs"
                  className="inline-flex h-[35px] items-center text-[12.5px] font-medium text-[#52525b] transition-colors hover:text-[#1a1a1a]"
                >
                  {t("Read more", "阅读文档")}
                </a>
              </motion.div>
            </div>

            {/* ── 首屏两只折纸小飞机（在 7 台设备间绕圈飞翔，滚轮离开 Hero 时自然淡出） ── */}
            <motion.div
              style={{ opacity: heroPillsOpacity, y: heroPillsY }}
              className="pointer-events-none absolute inset-0 z-25"
            >
              <PaperPlanesOverlay variant="desktop" />
            </motion.div>

            {/* ── @coplin (1.92s) 与 @andrea (2.07s) 错峰弹性冒出 ── */}
            <motion.div
              style={{ opacity: heroPillsOpacity, y: heroPillsY }}
              className="pointer-events-none absolute left-1/2 top-[272px] z-30 hidden -translate-x-[356px] sm:block"
            >
              <motion.div
                initial={{ opacity: 0, y: 10, scale: 0.45 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{
                  delay: 1.92,
                  type: "spring",
                  stiffness: 340,
                  damping: 20,
                  mass: 0.85,
                }}
              >
                <motion.div
                  animate={{ y: [0, -2.5, 0] }}
                  transition={{ delay: 2.55, duration: 3.6, repeat: Infinity, ease: "easeInOut" }}
                >
                  <SpeechPill
                    size="hero"
                    label={t("LAN Direct", "局域网直连")}
                    bg="#2758e9"
                    rotate={-3.5}
                  />
                </motion.div>
              </motion.div>
            </motion.div>

            <motion.div
              style={{ opacity: heroPillsOpacity, y: heroPillsY }}
              className="pointer-events-none absolute left-1/2 top-[290px] z-30 hidden translate-x-[376px] sm:block"
            >
              <motion.div
                initial={{ opacity: 0, y: 10, scale: 0.45 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{
                  delay: 2.07,
                  type: "spring",
                  stiffness: 340,
                  damping: 20,
                  mass: 0.85,
                }}
              >
                <motion.div
                  animate={{ y: [0, -2.5, 0] }}
                  transition={{ delay: 2.75, duration: 3.8, repeat: Infinity, ease: "easeInOut" }}
                >
                  <SpeechPill
                    size="hero"
                    label={t("P2P Direct", "P2P 直连")}
                    bg="#6ca78d"
                    rotate={7.5}
                  />
                </motion.div>
              </motion.div>
            </motion.div>

            {/* ── 第二屏动态巡航智能体工作气泡（卡片不动，气泡在各台机器上方弹性飞移） ── */}
            <motion.div
              style={{ opacity: howardOpacity, scale: howardScale }}
              className="pointer-events-none absolute left-0 top-0 z-30"
            >
              <motion.div
                animate={{
                  x: currentMission.primary.x,
                  y: currentMission.primary.y,
                }}
                transition={{ type: "spring", stiffness: 155, damping: 21, mass: 0.9 }}
                className="-translate-x-1/2 -translate-y-1/2"
              >
                <AnimatePresence mode="wait">
                  <motion.div
                    key={`${currentMission.primary.label}-${isZh ? "zh" : "en"}`}
                    initial={{ opacity: 0, scale: 0.92 }}
                    animate={{ opacity: 1, scale: 1 }}
                    exit={{ opacity: 0, scale: 0.94 }}
                    transition={{ duration: 0.22, ease: EASE_GALLERY }}
                  >
                    <SpeechPill
                      size="agent"
                      pulse
                      label={isZh ? currentMission.primary.labelZh : currentMission.primary.label}
                      bg="#b74a3e"
                      rotate={currentMission.primary.rotate}
                    />
                  </motion.div>
                </AnimatePresence>
              </motion.div>
            </motion.div>

            <motion.div
              style={{ opacity: robinOpacity, scale: robinScale }}
              className="pointer-events-none absolute left-0 top-0 z-30"
            >
              <motion.div
                animate={{
                  x: currentMission.secondary.x,
                  y: currentMission.secondary.y,
                }}
                transition={{ type: "spring", stiffness: 145, damping: 22, mass: 0.95 }}
                className="-translate-x-1/2 -translate-y-1/2"
              >
                <AnimatePresence mode="wait">
                  <motion.div
                    key={`${currentMission.secondary.label}-${isZh ? "zh" : "en"}`}
                    initial={{ opacity: 0, scale: 0.92 }}
                    animate={{ opacity: 1, scale: 1 }}
                    exit={{ opacity: 0, scale: 0.94 }}
                    transition={{ duration: 0.22, ease: EASE_GALLERY }}
                  >
                    <SpeechPill
                      size="sm"
                      pulse
                      label={isZh ? currentMission.secondary.labelZh : currentMission.secondary.label}
                      bg="#52525b"
                      rotate={currentMission.secondary.rotate}
                    />
                  </motion.div>
                </AnimatePresence>
              </motion.div>
            </motion.div>

            <motion.div
              style={{ opacity: arrowsOpacity }}
              className="absolute right-[34px] top-[520px] z-30 flex flex-col items-center gap-1"
            >
              <button
                type="button"
                aria-label={t("Previous agent mission", "上一条智能体任务")}
                onClick={() =>
                  setMissionStep((s) => (s + AGENT_MISSIONS.length - 1) % AGENT_MISSIONS.length)
                }
                className="flex h-7 w-7 items-center justify-center rounded-full text-[#71717a] transition hover:bg-black/5 hover:text-[#1a1a1a]"
              >
                <ChevronUp className="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                aria-label={t("Next agent mission", "下一条智能体任务")}
                onClick={() => setMissionStep((s) => (s + 1) % AGENT_MISSIONS.length)}
                className="flex h-7 w-7 items-center justify-center rounded-full text-[#71717a] transition hover:bg-black/5 hover:text-[#1a1a1a]"
              >
                <ChevronDown className="h-3.5 w-3.5" />
              </button>
            </motion.div>

            {/* ── 共享 7 卡舞台（去重影后精确几何中心 y=441px） ── */}
            <div className="absolute inset-x-0 top-[441px] z-10 flex h-0 items-center justify-center">
              {/* 非旋转联合投影层：GPU 先将 7 卡合并为单一 alpha 剪影再做一次投影（严格 max，杜绝叠卡黑边） */}
              <div className="surface-tile-union relative flex items-center justify-center">
                {/* 通道 A + B：单卡从底部升起 (+490 -> 0) 同时由 scale=1.26 平滑缩放到 1.00、rotate 由 -21° 平滑回正到 0° */}
                <motion.div
                  initial={{ x: 11, y: 490, scale: 1.26, rotate: -21.0 }}
                  animate={{ x: 0, y: 0, scale: 1.0, rotate: 0 }}
                  transition={{
                    x: { delay: 1.08, duration: 0.9, ease: EASE_FAN },
                    y: { duration: 1.02, ease: EASE_RISE },
                    scale: { delay: 0.42, duration: 1.12, ease: EASE_SCALE },
                    rotate: { delay: 0.4, duration: 1.0, ease: EASE_UNROT },
                  }}
                  className="relative flex items-center justify-center will-change-transform"
                >
                  {HERO_CARDS.map((card, i) => (
                    <PokerCard
                      key={card.id}
                      card={card}
                      index={i}
                      progress={p}
                      isWorking={
                        cascadeReady &&
                        (currentMission.primary.cardIndex === i ||
                          currentMission.secondary.cardIndex === i)
                      }
                    />
                  ))}
                </motion.div>
              </div>
            </div>

            {/* ── Beat 1: Hero 副标题与按钮（按 Ref 实测 sub y=570, pill x=582..736 y=630..664, readmore x=768..833） ── */}
            <motion.div
              style={{ opacity: heroSubOpacity, y: heroSubY }}
              className="absolute inset-x-0 top-[568px] z-20 flex flex-col items-center text-center"
            >
              <BlurRevealText
                as="p"
                immediate
                delay={1.24}
                stagger={0.072}
                className="text-[13.5px] font-medium leading-[1.2] tracking-[-0.005em] text-[#71717a]"
                tokens={[
                  t(
                    "Zero cloud lock-in. Connect your machines over LoomNet with agents, terminals, and plugins.",
                    "告别云端锁定。通过 LoomNet 将你的所有设备与智能体、终端和插件无缝相连。",
                  ),
                ]}
              />

              <div className="mt-[46px] flex -translate-x-[10px] items-center gap-[30px]">
                <motion.a
                  href="#get-started"
                  initial={{ opacity: 0, y: 8, filter: "blur(9px)", scale: 0.95 }}
                  animate={{ opacity: 1, y: 0, filter: "blur(0px)", scale: 1 }}
                  transition={{ duration: 0.56, delay: 1.5, ease: EASE_GALLERY }}
                  className="inline-flex h-[34px] w-[154px] items-center justify-center rounded-full bg-[#1a1a1a] text-[12px] font-medium text-white transition-transform hover:scale-[1.02] active:scale-[0.98]"
                >
                  {t("Join for free", "免费开始")}
                </motion.a>
                <motion.a
                  href="#docs"
                  initial={{ opacity: 0, y: 8, filter: "blur(9px)", scale: 0.95 }}
                  animate={{ opacity: 1, y: 0, filter: "blur(0px)", scale: 1 }}
                  transition={{ duration: 0.54, delay: 1.82, ease: EASE_GALLERY }}
                  className="inline-flex h-[34px] items-center justify-center text-[12.5px] font-medium text-[#71717a] transition-colors hover:text-[#1a1a1a]"
                >
                  {t("Read more", "阅读文档")}
                </motion.a>
              </div>
            </motion.div>
        </StageFrame>
        </div>
      </section>
    </>
  )
}

function PokerCard({
  card,
  index,
  progress,
  isWorking,
}: {
  card: (typeof HERO_CARDS)[number]
  index: number
  progress: ReturnType<typeof useSpring>
  isWorking: boolean
}) {
  const toDeckX = card.deckX - card.fanX
  const toDeckY = card.deckY - card.fanY
  const toCascX = card.cascadeX - card.fanX
  const toCascY = card.cascadeY - card.fanY

  // 严格按 a_006..a_037 (15fps) 逐帧测绘的非线性 S 型合牌 + 快出缓落展开曲线：
  // 0.14(a06)=9%合牌, 0.21(a08)=30%, 0.28(a10)=75%, 0.36(a13)=97%, 0.44(a16)=100%紧叠
  // 0.56(a20)=1%起势, 0.64(a23)=22%, 0.72(a26)=86%快出, 0.82(a30)=98%, 0.90(a37)=100%到位
  const scrollX = useTransform(
    progress,
    [0, 0.08, 0.14, 0.21, 0.28, 0.36, 0.44, 0.56, 0.64, 0.72, 0.82, 0.9, 1],
    [
      0,
      0,
      toDeckX * 0.09,
      toDeckX * 0.3,
      toDeckX * 0.75,
      toDeckX * 0.97,
      toDeckX,
      toDeckX + (toCascX - toDeckX) * 0.01,
      toDeckX + (toCascX - toDeckX) * 0.22,
      toDeckX + (toCascX - toDeckX) * 0.86,
      toDeckX + (toCascX - toDeckX) * 0.98,
      toCascX,
      toCascX,
    ],
  )
  const scrollY = useTransform(
    progress,
    [0, 0.08, 0.14, 0.21, 0.28, 0.36, 0.44, 0.56, 0.64, 0.72, 0.82, 0.9, 1],
    [
      0,
      0,
      toDeckY * 0.09,
      toDeckY * 0.3,
      toDeckY * 0.68,
      toDeckY * 0.95,
      toDeckY,
      toDeckY + (toCascY - toDeckY) * 0.02,
      toDeckY + (toCascY - toDeckY) * 0.22,
      toDeckY + (toCascY - toDeckY) * 0.86,
      toDeckY + (toCascY - toDeckY) * 0.98,
      toCascY,
      toCascY,
    ],
  )
  const scrollRot = useTransform(
    progress,
    [0, 0.08, 0.14, 0.21, 0.28, 0.36, 0.44, 1],
    [
      0,
      0,
      -card.fanRot * 0.1,
      -card.fanRot * 0.34,
      -card.fanRot * 0.8,
      -card.fanRot * 0.97,
      -card.fanRot,
      -card.fanRot,
    ],
  )
  const scrollScale = useTransform(
    progress,
    [0, 0.36, 0.44, 0.56, 0.64, 0.72, 0.86, 1],
    [1, 0.98, 0.975, 0.985, 1.02, 1.07, 1.08, 1.08],
  )

  const isLead = index === 6

  return (
    <motion.div
      style={{
        x: scrollX,
        y: scrollY,
        zIndex: index + 1, // 严格静态 1..7，零 z-fighting！
      }}
      className="absolute"
    >
      {/* 通道 C：1.08s → 1.98s 与父容器的 scale/rotate 收尾交叠 460ms，沿拟合单曲线 [0.53, 0, 0.22, 1] 展开 */}
      <motion.div
        initial={{
          x: 0,
          y: 0,
          rotate: 0,
          opacity: isLead ? 1 : 0,
        }}
        animate={{
          x: card.fanX,
          y: card.fanY,
          rotate: card.fanRot,
          opacity: 1,
        }}
        transition={{
          x: { delay: 1.08, duration: 0.9, ease: EASE_FAN },
          y: { delay: 1.08, duration: 0.9, ease: EASE_FAN },
          rotate: { delay: 1.08, duration: 0.9, ease: EASE_FAN },
          opacity: isLead
            ? { duration: 0.01 }
            : { delay: 1.07, duration: 0.03, ease: "linear" },
        }}
      >
        {/* 滚轮回正旋转与微缩放作用在卡片自身中心 (0,0)，不带 fanX 杠杆臂 */}
        <motion.div style={{ rotate: scrollRot, scale: scrollScale }}>
          <motion.div
            animate={{ y: isWorking ? -11 : 0 }}
            whileHover={{ y: -22, scale: 1.03 }}
            transition={{ type: "spring", stiffness: 280, damping: 23 }}
            className="cursor-pointer"
          >
            {/* 精确测绘卡片尺寸：218px × 184px (aspect=1.185)，外投影由父级 .surface-tile-union 非叠加统一合成 */}
            <ArtTile
              variant={card.variant}
              className="h-[184px] w-[218px] rounded-[22px]"
            />
          </motion.div>
        </motion.div>
      </motion.div>
    </motion.div>
  )
}
