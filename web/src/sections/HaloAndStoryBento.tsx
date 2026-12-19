import { useEffect, useState } from "react"
import { motion } from "motion/react"
import {
  ChevronLeft,
  ChevronRight,
  Cpu,
  GitBranch,
  Globe,
  Layers,
  LayoutGrid,
  Monitor,
  Network,
  Plug,
  Terminal,
  type LucideIcon,
} from "lucide-react"

import { BlurRevealText, EASE_GALLERY } from "../components/motion/BlurRevealText"
import { SpeechPill } from "../components/ui/SpeechPill"
import { useLocale } from "../i18n/LocaleContext"
import { HaloWaveSection } from "./HaloWaveSection"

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
    title: "ACP Multi-Agent",
    titleZh: "ACP 独立智能体包",
    subtitle: "Claude Code, Codex, AGY, Pi",
    subtitleZh: "按需从市场安装与回退",
    bg: "#4f46e5",
    icon: Plug,
  },
  {
    title: "VMH Gateway",
    titleZh: "VMH 官方聚合网关",
    subtitle: "LLM, Search & JEV Judge",
    subtitleZh: "安装即动态挂载模型与搜索",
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
    title: "Desktop & Tray",
    titleZh: "原生桌面壳与托盘",
    subtitle: "Cold reverse-wake daemon",
    subtitleZh: "独立唤醒便携内核常驻",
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

const LOOMNET_LADDER: { en: string; zh: string }[] = [
  { en: "LAN QUIC Direct", zh: "局域网 QUIC 直连" },
  { en: "WAN Public Direct", zh: "公网端点直连" },
  { en: "FastP2P Hole Punch", zh: "FastP2P 并发打洞" },
  { en: "Peer Jump-Host Bridge", zh: "已授权节点跳板桥接" },
]

export function HaloAndStoryBento() {
  const { isZh, t } = useLocale()
  const [marketIdx, setMarketIdx] = useState(0)
  const [reelIndex, setReelIndex] = useState(0)

  useEffect(() => {
    const id = window.setInterval(() => {
      setReelIndex((i) => (i + 1) % LOOMNET_LADDER.length)
    }, 2400)
    return () => window.clearInterval(id)
  }, [])

  const visibleMarket = [
    EXTENSION_CARDS[marketIdx % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 1) % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 2) % EXTENSION_CARDS.length]!,
    EXTENSION_CARDS[(marketIdx + 3) % EXTENSION_CARDS.length]!,
  ]
  const progressPct = ((marketIdx % EXTENSION_CARDS.length) / (EXTENSION_CARDS.length - 1)) * 72 + 28

  return (
    <>
      <HaloWaveSection />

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
                ? [{ text: "为真实工程而生，", breakAfter: true }, { text: "原生运行于你的硬件" }]
                : [{ text: "Built for real work", breakAfter: true }, { text: "on your hardware" }]
            }
          />
        </div>

        <div className="grid grid-cols-1 gap-[18px] md:grid-cols-2">
          <div className="flex flex-col gap-[28px]">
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
                    <span className="mt-3 text-[12px] font-medium text-white/90">{t("Split IDE", "分屏 IDE")}</span>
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
                    <span className="mt-3 text-[12px] font-medium text-white/95">{t("Canvas", "设计画布")}</span>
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
                    <span className="mt-3 text-[12.5px] font-medium text-white/90">{t("Card Flow", "对话卡片流")}</span>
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
                  <span>127.0.0.1:8790</span>
                  <span className="inline-flex items-center gap-1.5 text-emerald-400">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                    {t("Portable Kernel Online", "便携内核在线")}
                  </span>
                </div>
                <div className="my-auto grid grid-cols-3 gap-3">
                  {[
                    { label: "ConPTY", bg: "#e85d2a", icon: Terminal },
                    { label: t("Git Core", "Git 核心"), bg: "#266b46", icon: GitBranch },
                    { label: t("Zero Node", "零 Node 依赖"), bg: "#1c57e8", icon: Cpu },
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
                    "Single binary + CLI · Portable folder · 3-version instant rollback",
                    "单二进制含 CLI · 剪切目录即迁移 · 插件 3 版本离线瞬时回退",
                  )}
                </p>
              </motion.div>
              <div className="p-7">
                <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.025em] text-[#1a1a1a]">
                  {t("Single Portable Kernel, Zero Node.js", "单二进制便携内核，零 Node.js 依赖")}
                </h3>
                <p className="mb-4 text-[12px] font-medium leading-[1.55] tracking-[-0.01em] text-[#3f3f46]">
                  {t(
                    "One self-contained directory holds your Go kernel, CLI, web assets, and multi-account profiles on 127.0.0.1:8790.",
                    "单个自包含目录同时承载 Go 内核、内置 CLI、Web 静态工作台与多账号隔离数据（单端口 127.0.0.1:8790）。",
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

          <div className="flex flex-col gap-[26px] md:mt-[56px] xl:mt-[88px]">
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
                    animate={{ x: [-14, 16, 10, -16, -14], y: [-6, -8, 8, 4, -6] }}
                    transition={{ duration: 6.5, repeat: Infinity, ease: "easeInOut" }}
                    className="relative flex h-[70px] w-[70px] items-center justify-center rounded-full bg-[#1e3dff]"
                  >
                    <div className="h-[34px] w-[34px] rounded-full bg-[#141416]" />
                    <span className="absolute left-3 top-2.5 h-3 w-3 rounded-full bg-white" />
                  </motion.div>
                </div>
              </div>
              <div className="p-7 pb-9">
                <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.025em] text-[#1a1a1a]">
                  {t("Directional Access & Human Control", "单向访问授权与全链路审批")}
                </h3>
                <p className="mb-4 text-[12px] font-medium leading-[1.55] tracking-[-0.01em] text-[#3f3f46]">
                  {t(
                    "Machines start as isolated islands. Drag A to B to request unidirectional access; B approves on screen while B to A stays blocked.",
                    "所有机器默认彼此隔离。按住 A 拖向 B 仅申请 A 对 B 的单向访问权，目标端弹窗确认后放行，反向天然隔离。",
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
                  {t("LOOMNET MESH PATHS", "LOOMNET 组网路径")}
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

      <section id="extension" className="mx-auto max-w-[1440px] px-5 pb-20 pt-16 md:px-10 lg:px-14 xl:px-[104px] xl:pb-28 xl:pt-[145px]">
        <div id="marketplace" className="mb-10 flex flex-wrap items-end justify-between gap-6 sm:mb-[48px]">
          <div>
            <p className="mb-2.5 text-[10px] font-semibold tracking-[0.20em] text-[#1a1a1a]/80 uppercase">
              {isZh ? (
                <>
                  独立建仓 &amp; <span className="text-[#ba38e6]">GPL-3.0 开源生态</span>
                </>
              ) : (
                <>
                  MULTI-REPO &amp; <span className="text-[#ba38e6]">GPL-3.0 ECOSYSTEM</span>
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
                  ? [{ text: "按插件独立打包与回退的", breakAfter: true }, { text: "开放插件市场" }]
                  : [{ text: "Modular Plugins", breakAfter: true }, { text: "with Instant Rollback" }]
              }
            />
          </div>

          <a
            href="#extensions"
            className="inline-flex h-9 items-center rounded-full bg-[#ba38e6] px-6 text-[12px] font-semibold text-white shadow-[0_10px_24px_-8px_rgba(186,56,230,0.55)] transition-transform hover:scale-105 active:scale-95"
          >
            {t("Explore All", "浏览全部插件")}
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
                    "Indexed by Vantaloom-plugins from any Git forge — update individual plugins cleanly and roll back across 3 cached versions offline.",
                    "默认启用 Vantaloom-plugins 开源索引源（不限 Git 托管平台）——单插件独立升级、崩溃熔断隔离、本地保留 3 版本瞬时回退。",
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
                    transition={{ duration: 0.34, delay: idx * 0.16, ease: EASE_GALLERY }}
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
