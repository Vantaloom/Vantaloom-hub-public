import { useEffect, useRef, useState } from "react"
import { motion, useInView } from "motion/react"
import {
  BookOpen,
  Check,
  Compass,
  Copy,
  Cpu,
  CreditCard,
  Download,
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

type InstallPlatform = "windows" | "macos" | "linux" | "android" | "ios"

interface DownloadAsset {
  name: string
  url: string
  size: number
  tag: string
  page: string
}

interface DownloadsInfo {
  version?: string
  windows: DownloadAsset | null
  macos: DownloadAsset | null
  android: DownloadAsset | null
  ios: DownloadAsset | null
}

const NPM_INSTALL_CMD = "npm i -g @vantaloom/cli"

const RELEASE_PAGES = {
  desktop: "https://github.com/Vantaloom/Vantaloom-desktop/releases/latest",
  android: "https://github.com/Vantaloom/Vantaloom-app/releases/latest",
  ios: "https://github.com/Vantaloom/Vantaloom-app/releases",
} as const

const PLATFORM_OPTIONS: {
  id: InstallPlatform
  label: string
  cta: string
  ctaZh: string
  noun: string
  note: string
  noteZh: string
  fallbackUrl: string
  assetKey?: keyof Omit<DownloadsInfo, "version">
}[] = [
  {
    id: "windows",
    label: "Windows",
    cta: "Download for Windows",
    ctaZh: "下载 Windows 版",
    noun: "zip",
    note: "Portable zip — unzip and launch, runtime installs automatically.",
    noteZh: "便携绿色压缩包——解压即用，首次启动自动配置本地运行时。",
    fallbackUrl: RELEASE_PAGES.desktop,
    assetKey: "windows",
  },
  {
    id: "macos",
    label: "macOS",
    cta: "Download for macOS",
    ctaZh: "下载 macOS 版",
    noun: "DMG",
    note: "Universal Apple Silicon & Intel DMG, runtime installs on first launch.",
    noteZh: "Apple Silicon 与 Intel 通用 DMG 安装包，首次打开自动就绪。",
    fallbackUrl: RELEASE_PAGES.desktop,
    assetKey: "macos",
  },
  {
    id: "linux",
    label: "Linux",
    cta: "Copy Linux Install Command",
    ctaZh: "复制 Linux 安装命令",
    noun: "CLI",
    note: "Install globally via npm and start the local Go runtime on 127.0.0.1:8780.",
    noteZh: "通过 npm 全局安装并在 127.0.0.1:8780 启动本地 Go 运行时。",
    fallbackUrl: "https://www.npmjs.com/package/@vantaloom/cli",
  },
  {
    id: "android",
    label: "Android",
    cta: "Download Android APK",
    ctaZh: "下载 Android APK",
    noun: "APK",
    note: "Connect to desktop runtimes over LoomNet or run standalone on phone.",
    noteZh: "通过 LoomNet 直连桌面主机，也可在手机本地独立运行。",
    fallbackUrl: RELEASE_PAGES.android,
    assetKey: "android",
  },
  {
    id: "ios",
    label: "iOS",
    cta: "Download iOS IPA",
    ctaZh: "下载 iOS IPA",
    noun: "IPA",
    note: "Unsigned IPA package for personal signing and LoomNet remote control.",
    noteZh: "未签名 IPA 安装包，适用于自签安装与 LoomNet 远程控制。",
    fallbackUrl: RELEASE_PAGES.ios,
    assetKey: "ios",
  },
]

function detectVisitorPlatform(): InstallPlatform {
  if (typeof navigator === "undefined") return "windows"
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } }
  const ua = nav.userAgent || ""
  const hint = `${nav.userAgentData?.platform ?? ""} ${nav.platform ?? ""}`
  if (/android/i.test(ua) || /android/i.test(hint)) return "android"
  if (/iphone|ipad|ipod/i.test(ua) || /\bi(phone|pad|pod)/i.test(hint)) return "ios"
  if (/mac/i.test(hint) && nav.maxTouchPoints > 1) return "ios"
  if (/win/i.test(hint) || /windows/i.test(ua)) return "windows"
  if (/mac/i.test(hint) || /mac os x|macintosh/i.test(ua)) return "macos"
  if (/linux|cros|x11|bsd/i.test(hint) || /linux|cros|x11/i.test(ua)) return "linux"
  return "windows"
}

function formatSizeMb(bytes: number): string {
  if (!bytes) return ""
  const mb = bytes / (1024 * 1024)
  return mb >= 10 ? `${Math.round(mb)} MB` : `${mb.toFixed(1)} MB`
}

/**
 * 第 12 屏 Pricing（Personal Free / Team Paid Hub / Enterprise Custom Core）
 * + 第 13 屏 柠檬绿 2D 刚体物理落球横幅
 * + 第 14 屏 #get-started 双大卡（左：平台自动识别与手动切换下载 + npm 复制；右：阅读文档 & 探索扩展）
 * + 极简 Vantaloom 页脚
 */
export function MembershipPhysicsFooter() {
  const { t } = useLocale()

  return (
    <div className="mx-auto max-w-[1440px] px-5 md:px-10 lg:px-14 xl:px-[126px]">
      {/* ── Section 12: Pricing（Personal Free / Team Hub / Enterprise Custom Core） ── */}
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
                  "Free for individual builders. Paid plans to help teams deploy their own Hub, and custom Vantaloom core builds for enterprise.",
                  "个人开发者永久免费。团队版提供付费私有 Hub 搭建与协助部署，企业版支持定制 Vantaloom 本体与专属 SLA。",
                ),
              },
            ]}
          />
        </div>

        <div className="surface-tile-union flex flex-col items-center justify-center gap-4 sm:flex-row sm:gap-0 lg:justify-end lg:pr-[6px]">
          {/* Personal: Free */}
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
              <p className="mb-3 text-[15px] font-semibold text-[#1a1a1a]">
                {t("Personal", "个人版")}
              </p>
              <div className="text-[42px] font-bold leading-none tracking-[-0.04em] text-[#1a1a1a]">
                {t("Free", "免费")}
              </div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-[#71717a]">
              {t(
                "Local runtime, P2P direct mesh, and full agent workspace for personal use.",
                "完整本地运行时、P2P 直连网格与多智能体工作台，个人长期免费使用。",
              )}
            </p>
          </motion.a>

          {/* Team: Paid Self-Hosted Hub Setup (Featured Orange) */}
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
              <div className="text-[40px] font-bold leading-none tracking-[-0.04em]">
                {t("Pro", "专业版")}
              </div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-white/88">
              {t(
                "Paid plan with guided deployment for your team's own Hub, relay & access control.",
                "付费方案，协助团队搭建专属私有 Hub、加密中继服务与成员权限管控。",
              )}
            </p>
          </motion.a>

          {/* Enterprise: Custom Vantaloom Core */}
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
              <p className="mb-3 text-[15px] font-semibold text-[#1a1a1a]">
                {t("Enterprise", "企业版")}
              </p>
              <div className="text-[36px] font-bold leading-none tracking-[-0.04em] text-[#1a1a1a]">
                {t("Custom", "按需定制")}
              </div>
            </div>
            <p className="text-[11px] font-medium leading-[1.48] text-[#71717a]">
              {t(
                "Tailored Vantaloom core builds, private gateways, audit trails & dedicated SLA.",
                "支持定制 Vantaloom 本体内核、私有网关、审计日志与专属企业级 SLA。",
              )}
            </p>
          </motion.a>
        </div>
      </section>

      {/* ── Section 13: 柠檬绿跑马灯 + 真实 2D 刚体物理落球 ── */}
      <LimePhysicsBanner />

      {/* ── Section 14: #get-started 双大卡（左：平台下载 + npm 复制；右：阅读文档 & 探索扩展） ── */}
      <section id="get-started" className="scroll-mt-24">
        <div id="dual-cards" className="mt-[27px] grid grid-cols-1 gap-[18px] md:grid-cols-2">
          <InstallShowcaseCard />
          <DocsAndExtensionsCard />
        </div>
      </section>

      {/* ── Footer（Vantaloom 真实信息架构与导航） ── */}
      <footer id="footer" className="pb-10 pt-20 xl:-mx-[41px] xl:pb-[42px] xl:pt-[155px]">
        <div className="px-0 py-3">
          <div className="grid grid-cols-2 gap-8 md:grid-cols-[1.45fr_1fr_0.9fr_0.85fr] md:gap-8 xl:grid-cols-[531px_308px_246px_185px] xl:gap-0">
            <div className="col-span-2 md:col-span-1">
              <div className="mb-3.5 flex items-center gap-3">
                <VantaloomMark className="h-[24px] w-auto text-[#1a1a1a]" />
                <span className="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-white px-2.5 py-1 shadow-xs">
                  <i className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  <span className="font-mono text-[10px] font-medium text-[#52525b]">
                    {t("Local-first", "本地优先")}
                  </span>
                </span>
              </div>
              <p className="mb-7 max-w-[310px] text-[12.5px] font-medium leading-[1.58] text-[#52525b]">
                {t(
                  "A local-first agent workspace woven across every machine via LoomNet. Own your runtime, models, and projects.",
                  "通过 LoomNet 将你的所有设备织成一张本地优先的智能体工作网——运行时、模型与工程完全归你掌控。",
                )}
              </p>
              <div className="flex items-center gap-2.5">
                {[
                  { label: "GH", href: RELEASE_PAGES.desktop, title: t("GitHub Releases", "GitHub 发布页") },
                  { label: "NPM", href: "https://www.npmjs.com/package/@vantaloom/cli", title: "npm CLI" },
                  { label: "DOC", href: "#docs", title: t("Docs", "文档") },
                ].map((s) => (
                  <a
                    key={s.label}
                    href={s.href}
                    target={s.href.startsWith("http") ? "_blank" : undefined}
                    rel={s.href.startsWith("http") ? "noreferrer" : undefined}
                    title={s.title}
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
                {t("Extensions", "扩展市场")}
                <span className="rounded-md bg-[#18181b] px-1.5 py-0.5 text-[9.5px] font-semibold text-white">
                  MCP
                </span>
              </a>
              <a href="#docs" className="transition-opacity hover:opacity-70">
                {t("Docs", "文档")}
              </a>
              <a href="#gallery" className="transition-opacity hover:opacity-70">
                {t("Platforms", "全平台支持")}
              </a>
              <a
                href="https://www.npmjs.com/package/@vantaloom/cli"
                target="_blank"
                rel="noreferrer"
                className="transition-opacity hover:opacity-70"
              >
                {t("CLI Package", "CLI 命令行包")}
              </a>
            </div>

            <div className="col-span-2 flex flex-col justify-between gap-6 text-[13px] font-semibold leading-[1.3] text-[#1a1a1a] md:col-span-1 md:min-h-[208px] md:gap-8 md:pt-[11px]">
              <div className="flex flex-col gap-[13px]">
                <a
                  href={RELEASE_PAGES.desktop}
                  target="_blank"
                  rel="noreferrer"
                  className="transition-opacity hover:opacity-70"
                >
                  {t("Desktop Releases", "桌面端下载")}
                </a>
                <a
                  href={RELEASE_PAGES.android}
                  target="_blank"
                  rel="noreferrer"
                  className="transition-opacity hover:opacity-70"
                >
                  {t("Mobile Releases", "移动端下载")}
                </a>
                <a href="#membership" className="transition-opacity hover:opacity-70">
                  {t("Team Hub & Enterprise", "团队私有 Hub 与企业定制")}
                </a>
              </div>
              <p className="text-[11.5px] font-medium text-[#52525b] md:text-right">
                © 2026 Vantaloom.
              </p>
            </div>
          </div>
        </div>
      </footer>
    </div>
  )
}

/**
 * 左大卡：安装 Vantaloom（自动识别访客系统 + 手动切换 5 大平台下载 + npm CLI 一键复制）
 */
function InstallShowcaseCard() {
  const { isZh, t } = useLocale()
  const [platform, setPlatform] = useState<InstallPlatform>("windows")
  const [downloads, setDownloads] = useState<DownloadsInfo | null>(null)
  const [copiedNpm, setCopiedNpm] = useState(false)
  const [copiedLinux, setCopiedLinux] = useState(false)

  useEffect(() => {
    setPlatform(detectVisitorPlatform())
    const abort = new AbortController()
    fetch("/api/downloads/latest", { signal: abort.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: DownloadsInfo | null) => {
        if (data && !abort.signal.aborted) setDownloads(data)
      })
      .catch(() => {})
    return () => abort.abort()
  }, [])

  const current = PLATFORM_OPTIONS.find((opt) => opt.id === platform) ?? PLATFORM_OPTIONS[0]!
  const liveAsset = current.assetKey && downloads ? downloads[current.assetKey] : null
  const downloadHref = liveAsset?.url ?? current.fallbackUrl
  const sizeBadge = liveAsset ? formatSizeMb(liveAsset.size) : ""

  const copyCommand = async (cmd: string, kind: "npm" | "linux") => {
    try {
      await navigator.clipboard.writeText(cmd)
    } catch {
      // Fallback for non-secure contexts
    }
    if (kind === "npm") {
      setCopiedNpm(true)
      window.setTimeout(() => setCopiedNpm(false), 1800)
    } else {
      setCopiedLinux(true)
      window.setTimeout(() => setCopiedLinux(false), 1800)
    }
  }

  return (
    <motion.article
      initial={{ opacity: 0, y: 54 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount: 0.1 }}
      transition={{ duration: 0.62, ease: EASE_GALLERY }}
      whileHover={{ y: -4 }}
      className="surface-tile relative flex min-h-[450px] flex-col justify-between overflow-hidden rounded-[26px] bg-[#141416] p-7 text-white md:min-h-[500px] md:p-8 xl:min-h-[597px] xl:p-10"
    >
      {/* 极克制哑光几何拓扑底纹，无廉价高光 */}
      <svg
        aria-hidden
        viewBox="0 0 585 597"
        className="pointer-events-none absolute inset-0 h-full w-full"
      >
        <circle cx="486" cy="112" r="196" fill="#c71c56" opacity="0.22" />
        <circle cx="486" cy="112" r="126" fill="none" stroke="#ffffff" strokeOpacity="0.12" strokeWidth="1.5" strokeDasharray="5 7" />
        <circle cx="486" cy="112" r="56" fill="#e85d2a" opacity="0.28" />
      </svg>

      {/* 顶部：手动切换平台胶囊栏 */}
      <div className="relative z-10">
        <div className="mb-4 flex items-center justify-between gap-2">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-white/25 bg-white/10">
            <Download className="h-3.5 w-3.5 text-white" />
          </span>
          {downloads?.version && (
            <span className="rounded-full bg-white/10 px-2.5 py-1 font-mono text-[10.5px] text-white/75">
              v{downloads.version}
            </span>
          )}
        </div>

        <div
          role="tablist"
          aria-label="Choose platform"
          className="inline-flex flex-wrap items-center gap-1 rounded-[16px] bg-white/[0.08] p-1 sm:rounded-full"
        >
          {PLATFORM_OPTIONS.map((opt) => {
            const active = opt.id === platform
            return (
              <button
                key={opt.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setPlatform(opt.id)}
                className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors sm:px-3 ${
                  active
                    ? "bg-white text-[#141416]"
                    : "text-white/70 hover:text-white"
                }`}
              >
                {opt.label}
              </button>
            )
          })}
        </div>
      </div>

      {/* 底部：标题 + 平台下载按钮 + npm 一键复制 */}
      <div className="relative z-10 mt-10">
        <h3 className="mb-2.5 text-[32px] font-semibold leading-[1.12] tracking-[-0.03em] sm:text-[38px]">
          {t("Install", "安装")}
          <br />
          Vantaloom
        </h3>
        <p className="mb-5 max-w-[36ch] text-[12.5px] font-medium leading-[1.55] text-white/75">
          {isZh ? current.noteZh : current.note}
        </p>

        {/* 方法 1：按平台点击下载（Linux 为复制安装命令） */}
        <div className="mb-4 flex flex-wrap items-center gap-2.5">
          {current.id === "linux" ? (
            <button
              type="button"
              onClick={() => copyCommand(`${NPM_INSTALL_CMD} && vantaloom install`, "linux")}
              className="inline-flex h-10 items-center gap-2 rounded-full bg-white px-5 text-[12px] font-semibold text-[#141416] transition-transform hover:scale-[1.03] active:scale-[0.98]"
            >
              {copiedLinux ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
              <span>
                {copiedLinux
                  ? t("Copied Linux command", "已复制 Linux 命令")
                  : isZh
                    ? current.ctaZh
                    : current.cta}
              </span>
            </button>
          ) : (
            <a
              href={downloadHref}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-10 items-center gap-2 rounded-full bg-white px-5 text-[12px] font-semibold text-[#141416] transition-transform hover:scale-[1.03] active:scale-[0.98]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>{isZh ? current.ctaZh : current.cta}</span>
              <span className="rounded-full bg-black/8 px-2 py-0.5 font-mono text-[10px] font-medium text-[#52525b]">
                {current.noun}
                {sizeBadge ? ` ${sizeBadge}` : ""}
              </span>
            </a>
          )}
        </div>

        {/* 方法 2：npm CLI 命令一键复制 */}
        <div className="flex items-center justify-between gap-2 rounded-[14px] border border-white/12 bg-white/[0.06] px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2 font-mono text-[12px] text-white/90">
            <Terminal className="h-3.5 w-3.5 shrink-0 text-white/55" />
            <code className="truncate">{NPM_INSTALL_CMD}</code>
          </div>
          <button
            type="button"
            onClick={() => copyCommand(NPM_INSTALL_CMD, "npm")}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/12 px-3 py-1 text-[11px] font-medium text-white transition hover:bg-white/20"
          >
            {copiedNpm ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
            <span>{copiedNpm ? t("Copied", "已复制") : t("Copy", "复制")}</span>
          </button>
        </div>
      </div>
    </motion.article>
  )
}

/**
 * 右大卡：阅读文档 & 探索扩展（彻底清除原黑方底 bug，使用纯净透明背景旋转珊瑚花朵）
 */
function DocsAndExtensionsCard() {
  const { t } = useLocale()
  const petals = [
    { angle: 0, fill: "#f97316", opacity: 0.92 },
    { angle: 60, fill: "#fb923c", opacity: 0.88 },
    { angle: 120, fill: "#ea580c", opacity: 0.9 },
    { angle: 180, fill: "#f59e0b", opacity: 0.86 },
    { angle: 240, fill: "#fb7185", opacity: 0.86 },
    { angle: 300, fill: "#f97316", opacity: 0.9 },
  ]

  return (
    <motion.article
      id="docs"
      initial={{ opacity: 0, y: 54 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount: 0.1 }}
      transition={{ duration: 0.62, delay: 0.06, ease: EASE_GALLERY }}
      whileHover={{ y: -4 }}
      className="surface-paper relative flex min-h-[450px] flex-col justify-end overflow-hidden rounded-[26px] p-7 text-[#1a1a1a] md:min-h-[500px] md:p-8 xl:min-h-[597px] xl:p-10"
    >
      {/* 同一坐标系下的花茎、叶片、严格同心对称 6 瓣旋转花朵（任何尺寸下花心与花茎 100% 严丝合缝） */}
      <svg
        aria-hidden
        viewBox="0 0 585 597"
        preserveAspectRatio="xMaxYMid slice"
        className="pointer-events-none absolute inset-0 h-full w-full"
      >
        {/* 花茎与侧枝（起点精确锚定花心 422, 188） */}
        <path
          d="M422 188 C392 330, 404 468, 492 610"
          fill="none"
          stroke="#ea580c"
          strokeWidth="20"
          strokeLinecap="round"
          opacity="0.78"
        />
        <path
          d="M412 374 C462 362, 518 394, 574 452"
          fill="none"
          stroke="#fb923c"
          strokeWidth="15"
          strokeLinecap="round"
          opacity="0.68"
        />
        <ellipse
          cx="484"
          cy="486"
          rx="62"
          ry="34"
          fill="#fdba74"
          opacity="0.6"
          transform="rotate(-24 484 486)"
        />

        {/* 同心 6 瓣花朵（以 422, 188 为绝对旋转中心，平滑匀速自转零偏心抖动） */}
        <g transform="translate(422 188)">
          <motion.g
            animate={{ rotate: 360 }}
            transition={{ duration: 48, repeat: Infinity, ease: "linear" }}
            style={{ transformOrigin: "0px 0px" }}
          >
            {petals.map((petal) => (
              <g key={petal.angle} transform={`rotate(${petal.angle})`}>
                <ellipse
                  cx="0"
                  cy="-92"
                  rx="46"
                  ry="82"
                  fill={petal.fill}
                  opacity={petal.opacity}
                />
              </g>
            ))}
          </motion.g>
          {/* 花心稳居正中 */}
          <circle cx="0" cy="0" r="44" fill="#7c2d12" />
          <circle cx="0" cy="0" r="22" fill="#fed7aa" opacity="0.68" />
        </g>
      </svg>

      <div className="relative z-10 max-w-[310px]">
        <span className="mb-4 inline-flex h-8 w-8 items-center justify-center rounded-full bg-white text-[#141416] shadow-sm">
          <BookOpen className="h-3.5 w-3.5" />
        </span>
        <h3 className="mb-2.5 text-[32px] font-semibold leading-[1.12] tracking-[-0.03em] sm:text-[38px]">
          {t("Docs &", "文档与")}
          <br />
          {t("Extensions", "扩展生态")}
        </h3>
        <p className="mb-6 text-[12.5px] font-medium leading-[1.56] text-[#52525b]">
          {t(
            "Explore the LoomNet protocol guide, local runtime setup, and community MCP & JS extensions.",
            "查阅 LoomNet 协议手册、本地运行时部署指南，并探索社区 MCP 与 JS 扩展。",
          )}
        </p>
        <div className="flex flex-wrap items-center gap-2.5">
          <a
            href="#docs"
            className="inline-flex h-10 items-center gap-2 rounded-full bg-[#141416] px-5 text-[12px] font-semibold text-white transition-transform hover:scale-105 active:scale-95"
          >
            <BookOpen className="h-3.5 w-3.5" />
            {t("Read Docs", "阅读文档")}
          </a>
          <a
            href="#extensions"
            className="inline-flex h-10 items-center gap-2 rounded-full border border-black/12 bg-white px-5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 hover:bg-[#fafafa]"
          >
            <Puzzle className="h-3.5 w-3.5" />
            {t("Explore Extensions", "探索扩展")}
          </a>
        </div>
      </div>
    </motion.article>
  )
}

/**
 * 真实 2D 刚体物理落球横幅（保留重力、碰撞、滚动与重投，全面升级为 Vantaloom 极客标语与图标）
 */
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
      <div
        ref={boxRef}
        className="relative h-[360px] overflow-hidden rounded-[26px] bg-[#e2f95c] sm:h-[429px]"
      >
        <svg
          aria-hidden
          viewBox="0 0 800 360"
          className="pointer-events-none absolute inset-0 h-full w-full opacity-40"
        >
          <circle cx="130" cy="180" r="190" fill="none" stroke="#f5ffad" strokeWidth="36" />
          <circle cx="240" cy="210" r="120" fill="none" stroke="#f5ffad" strokeWidth="26" />
        </svg>

        {/* 顶部超大跑马灯 */}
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
                <span>{t("LoomNet Mesh", "LoomNet 互联")}</span>
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[#e85d2a] text-white">
                  <Network className="h-5 w-5" />
                </span>
                <span>{t("Own Your Keys", "掌控密钥")}</span>
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[#1c57e8] text-white">
                  <Cpu className="h-5 w-5" />
                </span>
                <span>{t("Zero Lock-in", "零云端锁定")}</span>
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
