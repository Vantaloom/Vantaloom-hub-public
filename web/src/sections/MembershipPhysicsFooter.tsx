import { useEffect, useRef, useState } from "react"
import { motion, useInView } from "motion/react"
import {
  Compass,
  Cpu,
  CreditCard,
  GitBranch,
  Layers,
  Network,
  Puzzle,
  Rocket,
  ShieldCheck,
  Terminal,
  Workflow,
} from "lucide-react"

import { BlurRevealText, EASE_GALLERY } from "../components/motion/BlurRevealText"
import { VantaloomMark } from "../components/ui/VantaloomMark"
import { useLocale } from "../i18n/LocaleContext"
import { DocsAndExtensionsCard, InstallShowcaseCard } from "./InstallShowcaseCards"

const PHYSICS_ICONS = [
  Terminal,
  Cpu,
  GitBranch,
  Network,
  Puzzle,
  Layers,
  ShieldCheck,
  Workflow,
  Rocket,
]

interface Ball {
  id: number
  x: number
  y: number
  vx: number
  vy: number
  r: number
  angle: number
  vAngle: number
}

export function MembershipPhysicsFooter() {
  const { t } = useLocale()

  return (
    <div className="mx-auto max-w-[1440px] px-5 md:px-10 lg:px-14 xl:px-[126px]">
      <section
        id="membership"
        className="grid grid-cols-1 items-center gap-10 pb-16 pt-14 lg:grid-cols-[288px_1fr] lg:gap-6 xl:-mx-[22px] xl:grid-cols-[360px_1fr] xl:gap-10 xl:pb-[150px] xl:pt-[162px]"
      >
        <div>
          <span className="mb-4 inline-flex h-8 w-8 items-center justify-center rounded-xl bg-white text-[#141416] shadow-[0_2px_10px_rgba(0,0,0,0.06)]">
            <CreditCard className="h-4 w-4" strokeWidth={1.75} />
          </span>
          <BlurRevealText
            as="h2"
            className="mb-3 text-[34px] font-semibold tracking-[-0.02em] text-[#1a1a1a] sm:text-[40px]"
            tokens={[t("Pricing", "定价方案")]}
          />
          <BlurRevealText
            as="p"
            delay={0.14}
            stagger={0.03}
            className="max-w-[310px] text-[12.5px] font-medium leading-[1.58] tracking-[-0.01em] text-[#1a1a1a]"
            tokens={[
              {
                text: t(
                  "GPL-3.0 open-source & free for individual builders. Paid plans help teams deploy a private signaling Hub, and Enterprise offers custom Vantaloom core builds.",
                  "GPL-3.0 开源，个人开发者永久免费。团队版提供私有 Hub 信令与拓扑管控协助部署，企业版支持定制 Vantaloom 本体与专属 SLA。",
                ),
              },
            ]}
          />
        </div>

        <div className="surface-tile-union flex flex-col items-center justify-center gap-4 sm:flex-row sm:gap-0 lg:justify-end lg:pr-[6px]">
          <motion.a
            href="#get-started"
            initial={{ opacity: 0, y: -22, rotate: -6 }}
            whileInView={{ opacity: 1, y: 2, rotate: -3.5 }}
            viewport={{ once: true, amount: 0.1 }}
            whileHover={{ y: -8, rotate: 0, zIndex: 20 }}
            transition={{ duration: 0.72, ease: EASE_GALLERY }}
            className="relative z-10 flex h-[206px] w-full max-w-[260px] flex-col justify-between rounded-[22px] bg-white p-5 sm:-mr-3 sm:w-[190px] xl:w-[208px]"
          >
            <div>
              <p className="mb-3 text-[15px] font-semibold text-[#1a1a1a]">{t("Personal", "个人版")}</p>
              <div className="text-[42px] font-bold leading-none tracking-[-0.04em] text-[#1a1a1a]">
                {t("Free", "免费")}
              </div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-[#71717a]">
              {t(
                "Portable local runtime, FastP2P & LAN directional mesh, and full GPL-3.0 plugin market.",
                "完整便携内核、FastP2P 与局域网单向授权组网、全量开源插件生态，个人免费使用。",
              )}
            </p>
          </motion.a>

          <motion.a
            href="#get-started"
            initial={{ opacity: 0, y: 20, scale: 0.94 }}
            whileInView={{ opacity: 1, y: -6, scale: 1 }}
            viewport={{ once: true, amount: 0.1 }}
            whileHover={{ y: -14, scale: 1.03 }}
            transition={{ duration: 0.72, delay: 0.08, ease: EASE_GALLERY }}
            className="relative z-20 flex h-[218px] w-full max-w-[270px] flex-col justify-between rounded-[22px] bg-[#e85d2a] p-5 text-white sm:w-[204px] xl:w-[222px]"
          >
            <div>
              <div className="mb-3 flex items-center justify-between">
                <p className="text-[15px] font-semibold">{t("Team", "团队版")}</p>
                <span className="inline-block rotate-[8deg] rounded-full bg-white px-2.5 py-0.5 text-[10.5px] font-semibold text-[#141416] shadow-xs">
                  {t("Private Hub", "私有 Hub")}
                </span>
              </div>
              <div className="text-[40px] font-bold leading-none tracking-[-0.04em]">{t("Pro", "专业版")}</div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-white/88">
              {t(
                "Guided deployment for your team's private Hub, directional topology governance & internal .vtlx registry.",
                "协助团队搭建专属私有信令 Hub、有向拓扑权限治理与内部 .vtlx 私有插件源。",
              )}
            </p>
          </motion.a>

          <motion.a
            href="#footer"
            initial={{ opacity: 0, y: 42, rotate: 7 }}
            whileInView={{ opacity: 1, y: 4, rotate: 3.5 }}
            viewport={{ once: true, amount: 0.1 }}
            whileHover={{ y: -8, rotate: 0, zIndex: 20 }}
            transition={{ duration: 0.75, delay: 0.14, ease: EASE_GALLERY }}
            className="relative z-10 flex h-[206px] w-full max-w-[260px] flex-col justify-between rounded-[22px] bg-white p-5 sm:-ml-3 sm:w-[190px] xl:w-[208px]"
          >
            <div>
              <p className="mb-3 text-[15px] font-semibold text-[#1a1a1a]">{t("Enterprise", "企业版")}</p>
              <div className="text-[36px] font-bold leading-none tracking-[-0.04em] text-[#1a1a1a]">
                {t("Custom", "按需定制")}
              </div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-[#71717a]">
              {t(
                "Tailored Vantaloom core builds, private VMH gateways, audit trails & dedicated SLA.",
                "支持定制 Vantaloom 本体内核、私有 VMH 聚合网关、审计日志与专属企业级 SLA。",
              )}
            </p>
          </motion.a>
        </div>
      </section>

      <LimePhysicsBanner />

      <section id="get-started" className="scroll-mt-24">
        <div id="dual-cards" className="mt-[27px] grid grid-cols-1 gap-[18px] md:grid-cols-2">
          <InstallShowcaseCard />
          <DocsAndExtensionsCard />
        </div>
      </section>

      <footer id="footer" className="pb-10 pt-20 xl:-mx-[41px] xl:pb-[42px] xl:pt-[155px]">
        <div className="px-0 py-3">
          <div className="grid grid-cols-2 gap-8 md:grid-cols-[1.45fr_1fr_0.9fr_0.85fr] md:gap-8 xl:grid-cols-[531px_308px_246px_185px] xl:gap-0">
            <div className="col-span-2 md:col-span-1">
              <div className="mb-3.5 flex items-center gap-3">
                <VantaloomMark className="h-[24px] w-auto text-[#1a1a1a]" />
                <span className="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-white px-2.5 py-1 shadow-xs">
                  <i className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  <span className="font-mono text-[10px] font-medium text-[#52525b]">
                    {t("GPL-3.0 · Local-first", "GPL-3.0 · 本地优先")}
                  </span>
                </span>
              </div>
              <p className="mb-7 max-w-[310px] text-[12.5px] font-medium leading-[1.58] text-[#52525b]">
                {t(
                  "A portable local-first agent workspace woven across authorized machines via LoomNet. Own your runtime, models, and projects.",
                  "通过 LoomNet 单向授权网格连接你的所有设备——零 Node.js 便携运行时、模型与工程完全归你掌控。",
                )}
              </p>
              <div className="flex items-center gap-2.5">
                {[
                  { label: "EXT", href: "#extensions", aria: t("Plugin market", "插件市场") },
                  { label: "DOC", href: "#docs", aria: t("Docs", "文档") },
                ].map((s) => (
                  <a
                    key={s.label}
                    href={s.href}
                    target={s.href.startsWith("http") ? "_blank" : undefined}
                    rel={s.href.startsWith("http") ? "noreferrer" : undefined}
                    aria-label={s.aria}
                    className="flex h-9 w-9 items-center justify-center rounded-full bg-white font-mono text-[10px] font-semibold text-[#18181b] shadow-[0_2px_8px_rgba(0,0,0,0.04)] transition-transform hover:-translate-y-0.5"
                  >
                    {s.label}
                  </a>
                ))}
              </div>
            </div>

            <div className="flex flex-col gap-[12.5px] text-[13px] font-semibold leading-[1.3] text-[#1a1a1a] md:pt-[11px]">
              <a href="#get-started" className="transition-opacity hover:opacity-70">
                {t("Get Started", "快速开始")}
              </a>
              <a href="#gateway" className="transition-opacity hover:opacity-70">
                {t("Workspace", "工作台")}
              </a>
              <a href="#vision" className="transition-opacity hover:opacity-70">
                {t("Multi-Agent Projects", "多智能体工程")}
              </a>
              <a href="#story" className="transition-opacity hover:opacity-70">
                {t("LoomNet Architecture", "LoomNet 架构")}
              </a>
              <a href="#membership" className="transition-opacity hover:opacity-70">
                {t("Pricing", "定价")}
              </a>
            </div>

            <div className="flex flex-col gap-[13px] text-[13px] font-semibold leading-[1.3] text-[#1a1a1a] md:pt-[11px]">
              <a href="#extensions" className="inline-flex items-center gap-1.5 transition-opacity hover:opacity-70">
                {t("Plugin Market", "插件市场")}
                <span className="rounded-md bg-[#18181b] px-1.5 py-0.5 text-[9.5px] font-semibold text-white">
                  VTLX
                </span>
              </a>
              <a href="#docs" className="transition-opacity hover:opacity-70">
                {t("Docs", "文档")}
              </a>
              <a href="#gallery" className="transition-opacity hover:opacity-70">
                {t("Platforms", "全平台支持")}
              </a>
            </div>

            <div className="col-span-2 flex flex-col justify-between gap-6 text-[13px] font-semibold leading-[1.3] text-[#1a1a1a] md:col-span-1 md:min-h-[208px] md:gap-8 md:pt-[11px]">
              <div className="flex flex-col gap-[13px]">
                <a
                  href="#get-started"
                  className="transition-opacity hover:opacity-70"
                >
                  {t("Portable Releases", "便携版下载")}
                </a>
                <a href="#membership" className="transition-opacity hover:opacity-70">
                  {t("Team Hub & Enterprise", "团队私有 Hub 与企业定制")}
                </a>
              </div>
              <p className="text-[11.5px] font-medium text-[#52525b] md:text-right">© 2026 Vantaloom.</p>
            </div>
          </div>
        </div>
      </footer>
    </div>
  )
}

function LimePhysicsBanner() {
  const { t } = useLocale()
  const boxRef = useRef<HTMLDivElement>(null)
  const inView = useInView(boxRef, { once: true, amount: 0.35 })
  const [balls, setBalls] = useState<Ball[]>([])
  const ballsRef = useRef<Ball[]>([])
  const [dropSeed, setDropSeed] = useState(0)

  useEffect(() => {
    if (!inView) return
    const el = boxRef.current
    if (!el) return
    const r = 34
    const initial: Ball[] = PHYSICS_ICONS.map((_, i) => ({
      id: i,
      x: 56 + (i % 3) * 52 + (Math.random() - 0.5) * 16,
      y: -24 - i * 44,
      vx: 3.2 + (i % 5) * 1.35 + Math.random() * 1.4,
      vy: 1.2 + Math.random() * 1.5,
      r,
      angle: (Math.random() - 0.5) * 45,
      vAngle: 2.2 + Math.random() * 2.5,
    }))
    ballsRef.current = initial
    setBalls([...initial])

    let rafId = 0
    const gravity = 0.42
    const bounce = 0.52
    const friction = 0.992

    const step = () => {
      const list = ballsRef.current
      const w = el.clientWidth
      const h = el.clientHeight
      for (const b of list) {
        b.vy += gravity
        b.x += b.vx
        b.y += b.vy
        b.vx *= friction
        b.angle += b.vx * 1.55
        if (b.y + b.r > h - 14) {
          b.y = h - 14 - b.r
          if (Math.abs(b.vy) > 0.8) {
            b.vy = -b.vy * bounce
          } else {
            b.vy = 0
            b.vx *= 0.96
          }
        }
        if (b.x - b.r < 14) {
          b.x = 14 + b.r
          b.vx = Math.abs(b.vx) * 0.7
        } else if (b.x + b.r > w - 14) {
          b.x = w - 14 - b.r
          b.vx = -Math.abs(b.vx) * 0.7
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
            const minDist = a.r + b.r + 3
            if (dist < minDist) {
              const nx = dx / dist
              const ny = dy / dist
              const overlap = (minDist - dist) * 0.5
              a.x -= nx * overlap
              a.y -= ny * overlap
              b.x += nx * overlap
              b.y += ny * overlap
              const dvx = b.vx - a.vx
              const dvy = b.vy - a.vy
              const relVel = dvx * nx + dvy * ny
              if (relVel < 0) {
                const impulse = -(1 + bounce) * relVel * 0.5
                a.vx -= impulse * nx
                a.vy -= impulse * ny
                b.vx += impulse * nx
                b.vy += impulse * ny
              }
            }
          }
        }
      }
      setBalls(list.map((b) => ({ ...b })))
      rafId = requestAnimationFrame(step)
    }

    rafId = requestAnimationFrame(step)
    return () => cancelAnimationFrame(rafId)
  }, [inView, dropSeed])

  const nudgeBall = (id: number) => {
    const b = ballsRef.current.find((item) => item.id === id)
    if (!b) return
    b.vy = -10.5
    b.vx = (Math.random() - 0.5) * 11
  }

  return (
    <section id="lime-banner" className="py-0">
      <div ref={boxRef} className="relative h-[360px] overflow-hidden rounded-[26px] bg-[#e2f95c] sm:h-[429px]">
        <svg aria-hidden viewBox="0 0 800 360" className="pointer-events-none absolute inset-0 h-full w-full opacity-40">
          <circle cx="130" cy="180" r="190" fill="none" stroke="#f5ffad" strokeWidth="36" />
          <circle cx="240" cy="210" r="120" fill="none" stroke="#f5ffad" strokeWidth="26" />
        </svg>

        <div className="relative z-10 overflow-hidden pt-5">
          <div className="pr-marquee-track pr-marquee-track--slow items-center gap-6">
            {[0, 1].map((dup) => (
              <div
                key={dup}
                className="flex shrink-0 items-center gap-5 pr-5 text-[clamp(30px,4vw,48px)] font-medium tracking-[-0.035em] text-[#141416]"
              >
                <span>{t("Local First", "本地优先")}</span>
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[#141416] text-white">
                  <Terminal className="h-5 w-5" />
                </span>
                <span>{t("Directional Mesh", "单向授权织网")}</span>
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[#e85d2a] text-white">
                  <Network className="h-5 w-5" />
                </span>
                <span>{t("GPL-3.0 Plugins", "GPL-3.0 插件生态")}</span>
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[#1c57e8] text-white">
                  <Cpu className="h-5 w-5" />
                </span>
                <span>{t("Zero Node.js", "零 Node.js 依赖")}</span>
              </div>
            ))}
          </div>
        </div>

        <button
          type="button"
          onClick={() => setDropSeed((n) => n + 1)}
          className="absolute bottom-4 right-5 z-20 inline-flex items-center gap-1.5 rounded-full bg-black/8 px-3 py-1 text-[11px] font-medium text-[#141416]/75 backdrop-blur-xs transition hover:bg-black/14"
        >
          <Compass className="h-3 w-3" />
          {t("Drop again", "重新掉落")}
        </button>

        {balls.map((b) => {
          const Icon = PHYSICS_ICONS[b.id]!
          return (
            <button
              key={b.id}
              type="button"
              aria-label="Bounce icon"
              onClick={() => nudgeBall(b.id)}
              style={{
                width: b.r * 2,
                height: b.r * 2,
                transform: `translate3d(${b.x - b.r}px, ${b.y - b.r}px, 0) rotate(${b.angle}deg)`,
              }}
              className="absolute left-0 top-0 z-10 flex cursor-pointer items-center justify-center rounded-full bg-white text-[#141416] shadow-[0_8px_20px_-8px_rgba(0,0,0,0.14)] will-change-transform"
            >
              <Icon className="h-6 w-6" strokeWidth={1.55} />
            </button>
          )
        })}
      </div>
    </section>
  )
}
