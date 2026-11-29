import { useEffect, useRef, useState } from "react"
import { motion, useMotionValueEvent, useScroll, useSpring, useTransform } from "motion/react"
import {
  Bot,
  Code2,
  Cpu,
  FolderKanban,
  GitBranch,
  GitMerge,
  Layers,
  ShieldCheck,
  Terminal,
  Workflow,
} from "lucide-react"

import { AgentRoleCard, type AgentRoleId } from "../components/ui/AgentRoleCard"
import { SpeechPill } from "../components/ui/SpeechPill"
import { StageFrame } from "../components/ui/StageFrame"
import { UnifiedFolderCard } from "../components/ui/UnifiedFolderCard"
import { useLocale } from "../i18n/LocaleContext"

/**
 * 12.8s–20.4s 连续参数化 7 卡统一动效引擎（按 30fps 138 帧全逐帧取证重建）：
 *
 * 1. 空白起手（p=0.000..0.015）：画布完全干净空白，零滞留卡片（严格对应 f_020）；
 * 2. Act 1A (f_026→f_052, p=0.016→0.18)：7 张卡按 0→6 错峰从同一右下角原点平滑喷涌放大；
 * 3. Act 1B (f_053→f_076, p=0.175→0.305)：绕底部枢纽 (50% 82%) 交叉扫扇至 -21°..+15° 扑克手牌；
 * 4. Act 1→2 (f_090→f_115, p=0.315→0.485)：先保倾角加速沿 45° 对角展开并叠加 +9° 扭矩，再回正至 0°；
 * 5. Act 2 彩蛋 (f_116→f_124, p=0.485→0.530)：#4 上提 -40px 弹出 @johnson；
 * 6. Act 2→3 (f_055→f_089, p=0.59→0.98)：7 卡收敛入右侧单一整体 <UnifiedFolderCard>（99% 边框吻合，
 *    绝非散开拼接），黑标 Personal 上滑揭幕，左下 7 枚涂鸦球 2D 物理掉落，左侧 Vision 显现；
 * 7. 移动端（< md）采用独立响应式排布与同一整体 <UnifiedFolderCard>，零错位、零散开。
 */

function clamp01(t: number) {
  return t <= 0 ? 0 : t >= 1 ? 1 : t
}
function easeOutQuad(t: number) {
  const c = clamp01(t)
  return 1 - (1 - c) * (1 - c)
}
function easeOutCubic(t: number) {
  const c = clamp01(t)
  return 1 - (1 - c) ** 3
}
function easeInOutCubic(t: number) {
  const c = clamp01(t)
  return c < 0.5 ? 4 * c * c * c : 1 - (-2 * c + 2) ** 3 / 2
}
function cubicBezier(x1: number, y1: number, x2: number, y2: number, x: number) {
  const cx = clamp01(x)
  if (cx <= 0 || cx >= 1) return cx
  let t = cx
  for (let i = 0; i < 6; i++) {
    const u = 1 - t
    const bx = 3 * u * u * t * x1 + 3 * u * t * t * x2 + t * t * t
    const dbx = 3 * u * u * x1 + 6 * u * t * (x2 - x1) + 3 * t * t * (1 - x2)
    if (Math.abs(dbx) < 1e-6) break
    t = clamp01(t - (bx - cx) / dbx)
  }
  const u = 1 - t
  return 3 * u * u * t * y1 + 3 * u * t * t * y2 + t * t * t
}
function lerp(a: number, b: number, t: number) {
  return a + (b - a) * t
}

interface DeckCardSpec {
  id: number
  kind: "agent" | "project-hub"
  role?: AgentRoleId
  popStart: number
  accX: number
  accY: number
  fanX: number
  fanY: number
  fanRot: number
  diagX: number
  diagY: number
  johnsonLiftY: number
  gridX: number
  gridY: number
}

const SPAWN_X = 144
const SPAWN_Y = -2

// Exact UnifiedFolderCard slot centers relative to 1440×765 stage center (720, 382.5):
// Folder sits at x=732..1336 (w=604), y=140..650 (h=510), white pocket y=262..650 (h=388).
// 3 cols x 2 rows (cardW=186, cardH=182, gapX=23, gapY=24):
//   col centers x = 825, 1034, 1243 -> dx = +105, +314, +523
//   row centers y = 353, 559       -> dy = -29, +176
const DECK_CARDS: DeckCardSpec[] = [
  {
    id: 0,
    kind: "agent",
    role: "architect",
    popStart: 0.015, // 严格 > 0，保证 p=0 入口完全空白无滞留卡！
    accX: 104,
    accY: -176,
    fanX: -28,
    fanY: -152,
    fanRot: -21,
    diagX: -514,
    diagY: -166,
    johnsonLiftY: 0,
    gridX: 105,
    gridY: 176,
  },
  {
    id: 1,
    kind: "project-hub",
    popStart: 0.024,
    accX: 84,
    accY: -170,
    fanX: -16,
    fanY: -154,
    fanRot: -15,
    diagX: -340,
    diagY: -88,
    johnsonLiftY: 0,
    gridX: 314,
    gridY: 74,
  },
  {
    id: 2,
    kind: "agent",
    role: "builder",
    popStart: 0.03,
    accX: 64,
    accY: -164,
    fanX: -4,
    fanY: -155,
    fanRot: -9,
    diagX: -168,
    diagY: -10,
    johnsonLiftY: 0,
    gridX: 105,
    gridY: -29,
  },
  {
    id: 3,
    kind: "agent",
    role: "reviewer",
    popStart: 0.036,
    accX: 44,
    accY: -158,
    fanX: 8,
    fanY: -156,
    fanRot: -3,
    diagX: 4,
    diagY: 68,
    johnsonLiftY: 0,
    gridX: 314,
    gridY: -29,
  },
  {
    id: 4,
    kind: "agent",
    role: "planner",
    popStart: 0.045,
    accX: 24,
    accY: -152,
    fanX: 20,
    fanY: -154,
    fanRot: 3,
    diagX: 176,
    diagY: 146,
    johnsonLiftY: -40,
    gridX: 523,
    gridY: -29,
  },
  {
    id: 5,
    kind: "agent",
    role: "tester",
    popStart: 0.055,
    accX: 4,
    accY: -146,
    fanX: 32,
    fanY: -151,
    fanRot: 9,
    diagX: 348,
    diagY: 224,
    johnsonLiftY: 0,
    gridX: 314,
    gridY: 176,
  },
  {
    id: 6,
    kind: "agent",
    role: "deployer",
    popStart: 0.066,
    accX: -16,
    accY: -140,
    fanX: 44,
    fanY: -148,
    fanRot: 15,
    diagX: 522,
    diagY: 302,
    johnsonLiftY: 0,
    gridX: 523,
    gridY: 176,
  },
]

const VISION_BADGE_ICONS = [Code2, GitBranch, Terminal, ShieldCheck, Cpu, FolderKanban, Workflow]

interface DoodleBody {
  id: number
  x: number
  y: number
  vx: number
  vy: number
  r: number
  angle: number
}

export function JourneyToFolder() {
  const { isZh, t } = useLocale()
  const ref = useRef<HTMLDivElement>(null)
  const [orbsDropped, setOrbsDropped] = useState(false)
  const [folderSettled, setFolderSettled] = useState(false)

  const { scrollYProgress } = useScroll({
    target: ref,
    offset: ["start start", "end end"],
  })
  const p = useSpring(scrollYProgress, { stiffness: 120, damping: 24, mass: 0.38 })

  useMotionValueEvent(p, "change", (val) => {
    if (val >= 0.775 && !orbsDropped) setOrbsDropped(true)
    if (val < 0.45 && orbsDropped) setOrbsDropped(false)
    const isSettled = val >= 0.785
    if (isSettled !== folderSettled) setFolderSettled(isSettled)
  })

  // Act 1 宣言逐行去模糊显现（p=0..0.015 完全空白，f_029 起显现）
  const line1Opacity = useTransform(p, (v) => easeOutCubic((v - 0.024) / 0.068))
  const line1Blur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.024) / 0.068)) * 10}px)`)
  const line2Opacity = useTransform(p, (v) => easeOutCubic((v - 0.06) / 0.08))
  const line2Blur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.06) / 0.08)) * 10}px)`)
  const line3Opacity = useTransform(p, (v) => easeOutCubic((v - 0.112) / 0.085))
  const line3Blur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.112) / 0.085)) * 10}px)`)

  const act1ScrollY = useTransform(p, (v) => {
    const enter = (1 - easeOutCubic((v - 0.015) / 0.078)) * 56
    const tExit = clamp01((v - 0.312) / 0.104)
    const exit = tExit * tExit * -540
    return enter + exit
  })
  const act1ExitOpacity = useTransform(p, (v) => 1 - easeOutCubic((v - 0.415) / 0.028))

  const alicianScale = useTransform(p, (v) => lerp(0.4, 1, easeOutCubic((v - 0.065) / 0.055)))
  const alicianOpacity = useTransform(
    p,
    (v) => easeOutCubic((v - 0.065) / 0.045) * (1 - easeOutCubic((v - 0.38) / 0.035)),
  )
  const andreaScale = useTransform(p, (v) => lerp(0.4, 1, easeOutCubic((v - 0.13) / 0.055)))
  const andreaOpacity = useTransform(
    p,
    (v) => easeOutCubic((v - 0.13) / 0.045) * (1 - easeOutCubic((v - 0.38) / 0.035)),
  )
  const miniIconsOpacity = useTransform(
    p,
    (v) => easeOutCubic((v - 0.19) / 0.07) * (1 - easeOutCubic((v - 0.37) / 0.04)),
  )
  const miniIconsY = useTransform(p, (v) => (1 - easeOutCubic((v - 0.19) / 0.07)) * 14)

  // Act 2 @johnson 橙色气泡
  const johnsonOpacity = useTransform(
    p,
    (v) => easeOutCubic((v - 0.485) / 0.04) * (1 - easeOutCubic((v - 0.59) / 0.05)),
  )
  const johnsonScale = useTransform(p, (v) => lerp(0.55, 1, easeOutCubic((v - 0.485) / 0.045)))

  // Act 3 右侧单一整体 <UnifiedFolderCard> 同步揭幕（f_063→f_071 随 6 卡归位无缝接管为一体壳）
  const folderShellY = useTransform(p, (v) => (1 - easeOutCubic((v - 0.74) / 0.1)) * 68)
  const folderShellOpacity = useTransform(p, (v) => easeOutCubic((v - 0.74) / 0.055))
  // 浮飞 6 张智能体卡落位至整体文件夹槽位后在单帧内无缝交棒，避免双影与遮挡闪烁
  const deckHandoffOpacity = useTransform(p, (v) => (v >= 0.785 ? 0 : 1))

  // Act 3 左侧 Vision 延迟逐行去模糊显现（完全还原 ref_text_brands_sheet.png 字体字重与圆角胶囊 Read more）
  const eyeOpacity = useTransform(p, (v) => easeOutCubic((v - 0.65) / 0.04))
  const vLine1Opacity = useTransform(p, (v) => easeOutCubic((v - 0.855) / 0.055))
  const vLine1Blur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.855) / 0.055)) * 10}px)`)
  const vLine2Opacity = useTransform(p, (v) => easeOutCubic((v - 0.89) / 0.055))
  const vLine2Blur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.89) / 0.055)) * 10}px)`)
  const vBodyOpacity = useTransform(p, (v) => easeOutCubic((v - 0.915) / 0.045))
  const vBodyBlur = useTransform(p, (v) => `blur(${(1 - easeOutCubic((v - 0.915) / 0.045)) * 8}px)`)
  const vLinkOpacity = useTransform(p, (v) => easeOutCubic((v - 0.94) / 0.035))

  return (
    <>
      {/* ── 手机与竖屏平板专属响应式布局（< 1024px）：多智能体扇形 + 整体工程文件夹 ── */}
      <section className="mx-auto max-w-[540px] px-5 py-16 md:max-w-[700px] md:px-10 md:py-24 lg:hidden">
        <div className="mb-10 flex flex-col items-center text-center md:mb-16">
          <div className="surface-tile-union relative mb-7 flex h-[146px] w-full items-center justify-center md:mb-9 md:h-[192px]">
            {(
              [
                { rId: "builder", x: -58, y: 12, r: -14, z: 1 },
                { rId: "reviewer", x: -28, y: 3, r: -7, z: 2 },
                { rId: "planner", x: 0, y: 0, r: 0, z: 3 },
                { rId: "tester", x: 28, y: 4, r: 7, z: 4 },
                { rId: "deployer", x: 58, y: 12, r: 14, z: 5 },
              ] as { rId: AgentRoleId; x: number; y: number; r: number; z: number }[]
            ).map((item) => (
              <div
                key={item.rId}
                style={{
                  transform: `translate3d(${item.x}px, ${item.y}px, 0) rotate(${item.r}deg)`,
                  zIndex: item.z,
                }}
                className="absolute md:scale-[1.28]"
              >
                <AgentRoleCard role={item.rId} compact className="h-[116px] w-[108px] rounded-[16px]" />
              </div>
            ))}
          </div>

          <div className="mb-3 flex items-center gap-2 md:mb-4 md:gap-3">
            <SpeechPill label={t("Planner", "规划师")} bg="#141416" rotate={-3} />
            <SpeechPill label={t("Builder", "构建者")} bg="#2554ff" rotate={4} />
          </div>

          <p className="text-[24px] font-medium leading-[1.24] tracking-[-0.028em] text-[#1a1a1a] md:text-[36px] md:leading-[1.18]">
            {isZh ? (
              <>
                一条指令自动拆解给多位专属智能体 / 彼此
                <span className="text-[#56c596]">并行协作</span>{" "}
                <span className="text-[#a1a1aa]">共享同一代码库、记忆与目标。</span>
              </>
            ) : (
              <>
                One prompt splits across specialized agents / working in{" "}
                <span className="text-[#56c596]">parallel</span>{" "}
                <span className="text-[#a1a1aa]">sharing one codebase, memory, and goal.</span>
              </>
            )}
          </p>
        </div>

        <div className="mb-7 md:mb-10">
          <span className="mb-4 inline-flex h-8 w-8 items-center justify-center rounded-full bg-white text-[#141416] shadow-[0_2px_10px_rgba(0,0,0,0.06)]">
            <FolderKanban className="h-4 w-4" strokeWidth={1.75} />
          </span>
          <h2 className="mb-3 text-[28px] font-semibold leading-[1.16] tracking-[-0.026em] text-[#1a1a1a] md:text-[40px]">
            {t("Every agent team,", "每个智能体小队，")}
            <br />
            {t("one local project.", "汇聚于同一本地工程。")}
          </h2>
          <p className="mb-4 max-w-[460px] text-[12px] font-medium leading-[1.58] text-[#1a1a1a] md:mb-5 md:text-[13.5px]">
            {t(
              "Group specialized agents, shared memory, terminals, and permissions into a single project folder ready to run across any connected machine.",
              "将专职智能体、共享记忆、原生终端与权限边界收纳进同一个工程文件夹，在任意已连接设备上随时启动。",
            )}
          </p>
          <a
            href="#docs"
            className="inline-flex h-8 items-center rounded-full border border-black/10 bg-white px-4 text-[11px] font-medium text-[#1a1a1a] md:h-9 md:px-5 md:text-[12px]"
          >
            {t("Read more", "阅读文档")}
          </a>
        </div>

        {/* 手机与竖屏平板单一整体工程文件夹（100% 等比壳体 + 斜切黑标 + 3×2 卡槽，绝不散开） */}
        <UnifiedFolderCard className="mx-auto max-w-[360px] md:max-w-[540px]" />
      </section>

      {/* ── 横屏平板与桌面端 12.8s–20.4s 完整逐帧舞台（>= 1024px，StageFrame 自动等比缩放） ── */}
      <section id="vision" ref={ref} className="relative hidden h-[460vh] lg:block">
        <div className="sticky top-0 flex h-screen w-full items-center justify-center overflow-hidden bg-[#f4f4f4]">
          <StageFrame>
            {/* ── ACT 1: 居中多智能体协同宣言（z-10，p=0..0.015 完全透明） ── */}
            <motion.div
              style={{ y: act1ScrollY, opacity: act1ExitOpacity }}
              className="pointer-events-none absolute inset-0 z-10"
            >
              <motion.div
                style={{ opacity: alicianOpacity, scale: alicianScale }}
                className={`absolute left-1/2 top-[318px] ${
                  isZh ? "-translate-x-[356px]" : "-translate-x-[388px]"
                }`}
              >
                <SpeechPill label={t("Planner", "规划师")} bg="#141416" rotate={-3} />
              </motion.div>
              <motion.div
                style={{ opacity: andreaOpacity, scale: andreaScale }}
                className={`absolute left-1/2 top-[322px] ${
                  isZh ? "translate-x-[278px]" : "translate-x-[432px]"
                }`}
              >
                <SpeechPill label={t("Builder", "构建者")} bg="#2554ff" rotate={6} />
              </motion.div>

              <div className="absolute inset-x-0 top-[368px] mx-auto max-w-[1230px] px-4 text-center">
                <p
                  className={`text-[clamp(30px,3.8vw,53px)] font-medium tracking-[-0.021em] text-[#1a1a1a] ${
                    isZh ? "leading-[1.22]" : "leading-[1.11]"
                  }`}
                >
                  <motion.span
                    style={{ opacity: line1Opacity, filter: line1Blur }}
                    className="block"
                  >
                    {t(
                      "One prompt splits across specialized agents",
                      "一条指令拆解给多位专属智能体",
                    )}
                  </motion.span>
                  <motion.span
                    style={{ opacity: line2Opacity, filter: line2Blur }}
                    className="block"
                  >
                    {isZh ? (
                      <>
                        / 彼此{" "}
                        <span className="text-[#56c596]">并行协作</span>{" "}
                        <Bot
                          aria-hidden
                          className="mx-1.5 inline-block h-[0.78em] w-[0.78em] align-[-0.1em] text-[#1a1a1a]"
                          strokeWidth={1.8}
                        />{" "}
                        <span className="text-[#b8b8be]">实时共享</span>
                      </>
                    ) : (
                      <>
                        / working in{" "}
                        <span className="text-[#56c596]">parallel</span>{" "}
                        <Bot
                          aria-hidden
                          className="mx-1.5 inline-block h-[0.78em] w-[0.78em] align-[-0.1em] text-[#1a1a1a]"
                          strokeWidth={1.8}
                        />{" "}
                        <span className="text-[#b8b8be]">sharing</span>
                      </>
                    )}
                  </motion.span>
                  <motion.span
                    style={{ opacity: line3Opacity, filter: line3Blur }}
                    className="block text-[#b8b8be]"
                  >
                    {isZh ? (
                      <>
                        同一代码库、记忆{" "}
                        <span className="mx-1.5 inline-flex h-[0.68em] w-[0.68em] -rotate-8 items-center justify-center rounded-[8px] bg-[#e85d2a] align-[-0.1em] text-white">
                          <GitBranch className="h-[0.52em] w-[0.52em]" />
                        </span>{" "}
                        与交付目标。
                      </>
                    ) : (
                      <>
                        one codebase, memory,{" "}
                        <span className="mx-1.5 inline-flex h-[0.68em] w-[0.68em] -rotate-8 items-center justify-center rounded-[8px] bg-[#e85d2a] align-[-0.1em] text-white">
                          <GitBranch className="h-[0.52em] w-[0.52em]" />
                        </span>{" "}
                        and goal.
                      </>
                    )}
                  </motion.span>
                </p>

                <motion.div
                  style={{ opacity: miniIconsOpacity, y: miniIconsY }}
                  className="mt-[44px] inline-flex items-center gap-3"
                >
                  {[Bot, GitBranch, Cpu].map((Icon, i) => (
                    <span
                      key={i}
                      className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-white text-[#141416] shadow-[0_4px_14px_rgba(0,0,0,0.06)]"
                    >
                      <Icon className="h-4 w-4" strokeWidth={1.75} />
                    </span>
                  ))}
                </motion.div>
              </div>
            </motion.div>

            {/* ── ACT 2: Planner 上提橙金气泡 ── */}
            <motion.div
              style={{ opacity: johnsonOpacity, scale: johnsonScale }}
              className="pointer-events-none absolute left-1/2 top-[292px] z-30 translate-x-[205px]"
            >
              <SpeechPill
                size="hero"
                label={t("Orchestrator", "总编排")}
                bg="#e5a00d"
                rotate={-2.5}
              />
            </motion.div>

            {/* ── ACT 3: 左侧「工程」概念阐释 ── */}
            <div className="absolute left-[104px] top-[132px] z-10 w-[480px]">
              <motion.span
                style={{ opacity: eyeOpacity }}
                className="mb-4 inline-flex h-[32px] w-[32px] items-center justify-center rounded-full bg-white text-[#141416] shadow-[0_2px_10px_rgba(0,0,0,0.06)]"
              >
                <FolderKanban className="h-4 w-4" strokeWidth={1.85} />
              </motion.span>
              <h2
                className={`mb-[18px] text-[42px] font-semibold tracking-[-0.026em] text-[#1a1a1a] ${
                  isZh ? "leading-[1.18]" : "leading-[1.11]"
                }`}
              >
                <motion.span
                  style={{ opacity: vLine1Opacity, filter: vLine1Blur }}
                  className="block whitespace-nowrap"
                >
                  {t("Every agent team,", "每个智能体小队，")}
                </motion.span>
                <motion.span
                  style={{ opacity: vLine2Opacity, filter: vLine2Blur }}
                  className="block whitespace-nowrap"
                >
                  {t("one local project.", "汇聚于同一本地工程。")}
                </motion.span>
              </h2>
              <motion.p
                style={{ opacity: vBodyOpacity, filter: vBodyBlur }}
                className="mb-[18px] max-w-[445px] text-[13.5px] font-medium leading-[1.56] tracking-[-0.012em] text-[#1a1a1a]"
              >
                {t(
                  "Group specialized agents, shared memory, terminals, and permissions into a single project folder ready to run across any connected machine.",
                  "将专职智能体、共享记忆、原生终端与权限边界收纳进同一个工程文件夹，在任意已连接设备上随时启动。",
                )}
              </motion.p>
              <motion.a
                style={{ opacity: vLinkOpacity }}
                href="#docs"
                className="inline-flex h-8 items-center rounded-full border border-black/[0.08] bg-white/90 px-5 text-[12px] font-medium text-[#1a1a1a] transition hover:border-black/20 hover:bg-white"
              >
                {t("Read more", "阅读文档")}
              </motion.a>

              <VisionPhysicsOrbs active={orbsDropped} />
            </div>

            {/* ── ACT 3: 右侧单一整体文件夹（飞行途中位于 z-[15] 承接飞卡防遮挡，落定后升至 z-[25] 可交互） ── */}
            <motion.div
              style={{ y: folderShellY, opacity: folderShellOpacity }}
              className={`absolute right-[101px] top-[143px] w-[606px] ${
                folderSettled ? "z-[25]" : "z-[15]"
              }`}
            >
              <UnifiedFolderCard cardsOpacity={folderSettled ? 1 : 0} />
            </motion.div>

            {/* ── 统一 7 卡飞行舞台（全程高于未落定文件夹壳，零吞卡、零 z-fighting） ── */}
            <motion.div
              style={{ opacity: deckHandoffOpacity }}
              className="surface-tile-union pointer-events-none absolute inset-0 z-20 flex items-center justify-center"
            >
              {DECK_CARDS.map((card) => (
                <UnifiedDeckCard key={card.id} card={card} progress={p} />
              ))}
            </motion.div>
          </StageFrame>
        </div>
      </section>
    </>
  )
}

function UnifiedDeckCard({
  card,
  progress,
}: {
  card: DeckCardSpec
  progress: ReturnType<typeof useSpring>
}) {
  const { t } = useLocale()
  const isProjectHub = card.kind === "project-hub"

  const x = useTransform(progress, (v) => {
    const uPop = easeOutQuad((v - card.popStart) / 0.155)
    const uFan = easeInOutCubic((v - 0.165) / 0.135)
    const uDiag = cubicBezier(0.45, 0, 0.18, 1, (v - 0.322) / 0.208)
    const uGrid = cubicBezier(0.28, 0, 0.3, 1, (v - 0.59) / 0.19)

    let pos = lerp(SPAWN_X, card.accX, uPop)
    pos = lerp(pos, card.fanX, uFan)
    pos = lerp(pos, card.diagX, uDiag)
    pos = lerp(pos, card.gridX, uGrid)
    return pos
  })

  const y = useTransform(progress, (v) => {
    const uPop = easeOutQuad((v - card.popStart) / 0.155)
    const uFan = easeInOutCubic((v - 0.165) / 0.135)
    const uDiag = cubicBezier(0.45, 0, 0.18, 1, (v - 0.322) / 0.208)
    const uLift = easeOutCubic((v - 0.49) / 0.04)
    const uGrid = cubicBezier(0.28, 0, 0.3, 1, (v - 0.59) / 0.19)

    const diagSwoop = Math.sin(uDiag * Math.PI) * 16
    let pos = lerp(SPAWN_Y, card.accY, uPop)
    pos = lerp(pos, card.fanY, uFan)
    pos = lerp(pos, card.diagY, uDiag) + diagSwoop
    pos += card.johnsonLiftY * uLift * (1 - uGrid)
    pos = lerp(pos, card.gridY, uGrid)
    return pos
  })

  const rotate = useTransform(progress, (v) => {
    const uFan = easeInOutCubic((v - 0.165) / 0.135)
    const uUntwist = easeOutCubic((v - 0.39) / 0.105)
    const peelTorque = Math.sin(clamp01((v - 0.335) / 0.125) * Math.PI) * 9
    return card.fanRot * uFan * (1 - uUntwist) + peelTorque
  })

  const scale = useTransform(progress, (v) => {
    const uPop = easeOutQuad((v - card.popStart) / 0.155)
    const uDiag = cubicBezier(0.45, 0, 0.18, 1, (v - 0.322) / 0.208)
    const uGrid = cubicBezier(0.28, 0, 0.3, 1, (v - 0.59) / 0.19)

    let s = lerp(0.46, 1.03, uPop)
    s = lerp(s, 1.155, uDiag)
    s = lerp(s, isProjectHub ? 1.0 : 0.875, uGrid)
    return s
  })

  // 严格从 0 开始淡入；白色中枢卡在 0.62→0.74 平滑交棒给底层文件夹白壳，绝不与智能体卡抢层
  const opacity = useTransform(progress, (v) => {
    const fadeIn = clamp01((v - card.popStart) / 0.014)
    if (!isProjectHub) return fadeIn
    return fadeIn * (1 - easeOutCubic((v - 0.62) / 0.12))
  })

  const width = useTransform(progress, (v) =>
    isProjectHub ? lerp(212, 604, cubicBezier(0.28, 0, 0.3, 1, (v - 0.59) / 0.19)) : 212,
  )
  const height = useTransform(progress, (v) =>
    isProjectHub ? lerp(214, 388, cubicBezier(0.28, 0, 0.3, 1, (v - 0.59) / 0.19)) : 214,
  )
  const marketTextOpacity = useTransform(progress, (v) => 1 - easeOutCubic((v - 0.56) / 0.07))
  // 全程严格静态 zIndex，杜绝飞入 Project 过程中的 z-fighting 层级翻转
  const staticZIndex = 10 + card.id

  return (
    <motion.div
      style={{ x, y, opacity, zIndex: staticZIndex }}
      className="pointer-events-auto absolute"
    >
      <motion.div
        style={{
          rotate,
          scale,
          width,
          height,
          transformOrigin: "50% 82%",
        }}
        className="relative overflow-hidden rounded-[22px]"
      >
        {isProjectHub ? (
          <div className="flex h-full w-full flex-col justify-between bg-white p-5">
            <motion.div
              style={{ opacity: marketTextOpacity }}
              className="flex h-full flex-col justify-between"
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h3 className="text-[15px] font-semibold leading-snug text-[#141416]">
                    {t("Where Agents", "智能体在此")}
                    <br />
                    {t("Form a Project", "汇聚成工程")}
                  </h3>
                  <p className="mt-1 text-[10px] font-medium text-[#8e8e94]">
                    {t("6 active roles", "6 位协同角色")}
                  </p>
                </div>
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[#141416] text-white">
                  <GitMerge className="h-3.5 w-3.5" />
                </span>
              </div>
              <p className="text-[11px] font-medium leading-[1.48] tracking-[-0.01em] text-[#1a1a1a]">
                {t("Shared context, git history, and permissions — ", "共享上下文、Git 历史与权限边界——")}
                <span className="text-[#6b6b73]">
                  {t("unified inside one local project.", "统一归于一个本地工程。")}
                </span>
              </p>
            </motion.div>
          </div>
        ) : (
          <AgentRoleCard role={card.role!} className="h-full w-full rounded-[22px]" />
        )}
      </motion.div>
    </motion.div>
  )
}

function VisionPhysicsOrbs({ active }: { active: boolean }) {
  const [bodies, setBodies] = useState<DoodleBody[]>([])
  const bodiesRef = useRef<DoodleBody[]>([])

  useEffect(() => {
    if (!active) {
      setBodies([])
      return
    }
    const W = 368
    const H = 264
    const r = 24

    const initial: DoodleBody[] = VISION_BADGE_ICONS.map((_, i) => ({
      id: i,
      x: 42 + (i % 4) * 66 + (Math.random() - 0.5) * 18,
      y: -30 - i * 38,
      vx: (Math.random() - 0.45) * 2.6,
      vy: 1.2 + Math.random() * 1.4,
      r,
      angle: (Math.random() - 0.5) * 50,
    }))
    bodiesRef.current = initial
    setBodies([...initial])

    let rafId = 0
    const gravity = 0.46
    const bounce = 0.44

    const tick = () => {
      const list = bodiesRef.current
      for (const b of list) {
        b.vy += gravity
        b.x += b.vx
        b.y += b.vy
        b.vx *= 0.988
        b.angle += b.vx * 2.1

        if (b.y + b.r > H - 6) {
          b.y = H - 6 - b.r
          if (Math.abs(b.vy) > 0.7) {
            b.vy = -b.vy * bounce
          } else {
            b.vy = 0
            b.vx *= 0.94
          }
        }
        if (b.x - b.r < 6) {
          b.x = 6 + b.r
          b.vx = Math.abs(b.vx) * 0.65
        } else if (b.x + b.r > W - 6) {
          b.x = W - 6 - b.r
          b.vx = -Math.abs(b.vx) * 0.65
        }
      }

      for (let iter = 0; iter < 2; iter++) {
        for (let i = 0; i < list.length; i++) {
          for (let j = i + 1; j < list.length; j++) {
            const a = list[i]!
            const b = list[j]!
            const dx = b.x - a.x
            const dy = b.y - a.y
            const dist = Math.hypot(dx, dy) || 0.001
            const minDist = a.r + b.r + 4
            if (dist < minDist) {
              const nx = dx / dist
              const ny = dy / dist
              const overlap = (minDist - dist) * 0.5
              a.x -= nx * overlap
              a.y -= ny * overlap
              b.x += nx * overlap
              b.y += ny * overlap
              const relVel = (b.vx - a.vx) * nx + (b.vy - a.vy) * ny
              if (relVel < 0) {
                const imp = -(1 + bounce) * relVel * 0.5
                a.vx -= imp * nx
                a.vy -= imp * ny
                b.vx += imp * nx
                b.vy += imp * ny
              }
            }
          }
        }
      }

      setBodies(list.map((b) => ({ ...b })))
      rafId = requestAnimationFrame(tick)
    }

    rafId = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafId)
  }, [active])

  return (
    <div className="relative mt-6 h-[240px] w-[368px] overflow-visible">
      {bodies.map((b) => {
        const Icon = VISION_BADGE_ICONS[b.id]!
        return (
          <button
            key={b.id}
            type="button"
            aria-label="Nudge badge"
            onClick={() => {
              const target = bodiesRef.current[b.id]
              if (target) {
                target.vy = -8.5
                target.vx = (Math.random() - 0.5) * 8
              }
            }}
            style={{
              width: b.r * 2,
              height: b.r * 2,
              transform: `translate3d(${b.x - b.r}px, ${b.y - b.r}px, 0) rotate(${b.angle}deg)`,
            }}
            className="absolute left-0 top-0 flex cursor-pointer items-center justify-center rounded-full border-2 border-[#18181b]/80 bg-white text-[#141416] shadow-[0_6px_18px_-6px_rgba(0,0,0,0.10)] will-change-transform"
          >
            <Icon className="h-[20px] w-[20px]" strokeWidth={1.65} />
          </button>
        )
      })}
    </div>
  )
}
