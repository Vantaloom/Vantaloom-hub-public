import { useEffect, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ArrowRight,
  Bot,
  Check,
  Copy,
  Download,
  ExternalLink,
  Maximize2,
  Sparkles,
  Terminal,
  X,
  type LucideIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale, type Locale } from "../../i18n/LocaleContext"

export interface BiText {
  en: string
  zh: string
}

export function pickText(text: BiText, locale: Locale): string {
  return locale === "zh" ? text.zh : text.en
}

export function RichInlineText({ text }: { text: string }) {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*)/g)
  return (
    <>
      {parts.map((part, idx) => {
        if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
          return (
            <code
              key={idx}
              className="mx-0.5 rounded-[5px] border border-black/[0.07] bg-[#f4f4f6] px-1.5 py-0.5 font-mono text-[12px] font-medium text-[#141416]"
            >
              {part.slice(1, -1)}
            </code>
          )
        }
        if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
          return (
            <strong key={idx} className="font-semibold text-[#141416]">
              {part.slice(2, -2)}
            </strong>
          )
        }
        return <span key={idx}>{part}</span>
      })}
    </>
  )
}

/* ──────────────────────────────────────────────────────────────────────────────
 * 1. 实用多平台下载与安装交互组件（直接嵌在快速开始文档里）
 *    - 自动识别访客平台，手动切换 Windows / macOS / Linux / Android & iOS / npm CLI
 *    - 真实拉取 /api/downloads/latest，回退到真实 GitHub Releases / npm 包页面
 *    - 提供真实下载按钮（含格式/体积徽标）+ 对应安装与验证命令一键复制
 * ────────────────────────────────────────────────────────────────────────────── */

type DocPlatformId = "windows" | "macos" | "linux" | "mobile" | "cli"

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

const RELEASE_URLS = {
  desktop: "https://github.com/Vantaloom/Vantaloom-desktop/releases/latest",
  android: "https://github.com/Vantaloom/Vantaloom-app/releases/latest",
  ios: "https://github.com/Vantaloom/Vantaloom-app/releases",
  npm: "https://www.npmjs.com/package/@vantaloom/cli",
} as const

function detectDocPlatform(): DocPlatformId {
  if (typeof navigator === "undefined") return "windows"
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } }
  const ua = nav.userAgent || ""
  const hint = `${nav.userAgentData?.platform ?? ""} ${nav.platform ?? ""}`
  if (/android|iphone|ipad|ipod/i.test(ua) || /android|\bi(phone|pad|pod)/i.test(hint)) return "mobile"
  if (/win/i.test(hint) || /windows/i.test(ua)) return "windows"
  if (/mac/i.test(hint) || /mac os x|macintosh/i.test(ua)) return "macos"
  if (/linux|x11|bsd/i.test(hint) || /linux|x11/i.test(ua)) return "linux"
  return "windows"
}

function formatMb(bytes?: number): string {
  if (!bytes) return ""
  const mb = bytes / (1024 * 1024)
  return mb >= 10 ? `${Math.round(mb)} MB` : `${mb.toFixed(1)} MB`
}

export function DocPlatformDownloadWidget() {
  const { locale, t } = useLocale()
  const [platform, setPlatform] = useState<DocPlatformId>("windows")
  const [downloads, setDownloads] = useState<DownloadsInfo | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [checkedSteps, setCheckedSteps] = useState<Record<number, boolean>>({})

  useEffect(() => {
    setPlatform(detectDocPlatform())
    const ctrl = new AbortController()
    fetch("/api/downloads/latest", { signal: ctrl.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: DownloadsInfo | null) => {
        if (data && !ctrl.signal.aborted) setDownloads(data)
      })
      .catch(() => {})
    return () => ctrl.abort()
  }, [])

  const copyCmd = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore clipboard errors in restricted contexts
    }
    setCopiedId(id)
    window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1700)
  }

  const tabs: { id: DocPlatformId; label: BiText }[] = [
    { id: "windows", label: { en: "Windows", zh: "Windows" } },
    { id: "macos", label: { en: "macOS", zh: "macOS" } },
    { id: "linux", label: { en: "Linux", zh: "Linux" } },
    { id: "mobile", label: { en: "Android / iOS", zh: "Android / iOS" } },
    { id: "cli", label: { en: "npm CLI", zh: "npm 命令行" } },
  ]

  const winAsset = downloads?.windows
  const macAsset = downloads?.macos
  const androidAsset = downloads?.android
  const iosAsset = downloads?.ios

  const platformMeta: Record<
    DocPlatformId,
    {
      headline: BiText
      desc: BiText
      primaryDownload?: { label: BiText; href: string; badge: string }
      secondaryDownload?: { label: BiText; href: string; badge: string }
      cliLabel: BiText
      cliCmd: string
      checklist: BiText[]
    }
  > = {
    windows: {
      headline: { en: "Windows Desktop (Portable + Native ConPTY)", zh: "Windows 桌面版（绿色解压 + 原生 ConPTY）" },
      desc: {
        en: "Download the standalone Windows package, unzip and launch Vantaloom. On first launch it initializes the local Go runtime on 127.0.0.1:8780 automatically — no administrator privileges required.",
        zh: "下载 Windows 桌面端压缩包，解压后双击即可运行。首次启动会自动拉起本地 Go 运行时（127.0.0.1:8780）与原生 ConPTY 终端，全程无需管理员权限。",
      },
      primaryDownload: {
        label: { en: "Download for Windows", zh: "下载 Windows 桌面版" },
        href: winAsset?.url ?? RELEASE_URLS.desktop,
        badge: `zip${winAsset ? ` · ${formatMb(winAsset.size)}` : ""}`,
      },
      secondaryDownload: {
        label: { en: "All GitHub Releases", zh: "查看全部发布版本" },
        href: RELEASE_URLS.desktop,
        badge: "GitHub",
      },
      cliLabel: { en: "Or install runtime via PowerShell / npm", zh: "或通过 PowerShell / npm 安装运行时" },
      cliCmd: "npm install -g @vantaloom/cli\nvantaloom install\nvantaloom status",
      checklist: [
        { en: "Unzip and launch Vantaloom Desktop (or run vantaloom install)", zh: "解压并启动 Vantaloom 桌面端（或运行 vantaloom install）" },
        { en: "Verify local runtime is listening on http://127.0.0.1:8780", zh: "确认本地运行时已在 http://127.0.0.1:8780 就绪" },
      ],
    },
    macos: {
      headline: { en: "macOS Desktop (Apple Silicon & Intel)", zh: "macOS 桌面版（Apple Silicon 与 Intel 通用）" },
      desc: {
        en: "Drag Vantaloom.app into Applications. The bundled local Go runtime starts in user-space with native Unix PTY terminals and zero sudo/root prompts.",
        zh: "下载 DMG 镜像并将 Vantaloom.app 拖入「应用程序」。内置本地 Go 运行时以普通用户权限运行，无需 sudo 或网络扩展提权。",
      },
      primaryDownload: {
        label: { en: "Download for macOS", zh: "下载 macOS 桌面版" },
        href: macAsset?.url ?? RELEASE_URLS.desktop,
        badge: `DMG${macAsset ? ` · ${formatMb(macAsset.size)}` : ""}`,
      },
      secondaryDownload: {
        label: { en: "All GitHub Releases", zh: "查看全部发布版本" },
        href: RELEASE_URLS.desktop,
        badge: "GitHub",
      },
      cliLabel: { en: "Or install runtime via Terminal / npm", zh: "或通过终端 / npm 安装" },
      cliCmd: "npm install -g @vantaloom/cli\nvantaloom install\nvantaloom status",
      checklist: [
        { en: "Open the DMG and move Vantaloom.app to Applications", zh: "挂载 DMG 并将 Vantaloom.app 移至「应用程序」" },
        { en: "Launch Vantaloom and check runtime health via vantaloom status", zh: "启动应用，或运行 vantaloom status 核对端口状态" },
      ],
    },
    linux: {
      headline: { en: "Linux Workstation & Headless Server", zh: "Linux 工作站与无界面服务器" },
      desc: {
        en: "Ideal for remote build rigs and GPU boxes. Install the single-binary Go runtime via npm CLI and optionally join your existing LoomNet account unattended with an enrollment code.",
        zh: "非常适合编译工作站与 GPU 主机。通过 npm CLI 一键安装单二进制 Go 运行时，还可配合注册码无人值守接入已有 LoomNet 账号。",
      },
      primaryDownload: {
        label: { en: "View @vantaloom/cli on npm", zh: "查看 npm 包 @vantaloom/cli" },
        href: RELEASE_URLS.npm,
        badge: "linux-x64",
      },
      cliLabel: { en: "Install & start local runtime on Linux", zh: "在 Linux 上安装并启动本地运行时" },
      cliCmd: "npm install -g @vantaloom/cli\nvantaloom install\nvantaloom ports",
      checklist: [
        { en: "Node.js 18+ installed, run vantaloom install", zh: "确认已安装 Node.js 18+，执行 vantaloom install" },
        { en: "For headless servers, link with vantaloom join --code <CODE>", zh: "无界面服务器可执行 vantaloom join --code <注册码> 接入" },
      ],
    },
    mobile: {
      headline: { en: "Android APK & iOS Companion", zh: "Android APK 与 iOS 移动客户端" },
      desc: {
        en: "Control your desktop runtimes over LoomNet from anywhere, or enable Android's built-in local Go runtime + Ubuntu sandbox to run agents directly on your phone.",
        zh: "随时随地通过 LoomNet 远程连接桌面主机审批与看终端；Android 端更内置本地 ARM64 Go 运行时与沙盒，支持手机离线独立跑智能体。",
      },
      primaryDownload: {
        label: { en: "Download Android APK", zh: "下载 Android APK" },
        href: androidAsset?.url ?? RELEASE_URLS.android,
        badge: `APK${androidAsset ? ` · ${formatMb(androidAsset.size)}` : ""}`,
      },
      secondaryDownload: {
        label: { en: "Download iOS IPA", zh: "下载 iOS IPA" },
        href: iosAsset?.url ?? RELEASE_URLS.ios,
        badge: `IPA${iosAsset ? ` · ${formatMb(iosAsset.size)}` : ""}`,
      },
      cliLabel: { en: "Pair from your desktop CLI (optional)", zh: "从桌面端签发接入码（可选）" },
      cliCmd: "vantaloom enroll-code --ttl-minutes 15",
      checklist: [
        { en: "Install the APK on Android (or sign IPA for iOS)", zh: "在手机上安装 APK（iOS 可自签安装 IPA）" },
        { en: "Sign in to the same Hub account or run standalone local mode", zh: "登录同一 Hub 账号互联，或切换本地独立模式" },
      ],
    },
    cli: {
      headline: { en: "One-Line Zero-Install Bootstrap (npx)", zh: "一行命令快速安装与管理（npx / npm）" },
      desc: {
        en: "The @vantaloom/cli automatically downloads the verified platform runtime package (@vantaloom/runtime-<platform>) with SHA-512 integrity check, configures autostart, and starts the local web workspace.",
        zh: "@vantaloom/cli 会自动拉取对应平台运行时包（并做 SHA-512 完整性校验），自动配置开机自启并启动本地 Web 工作台。",
      },
      primaryDownload: {
        label: { en: "Open @vantaloom/cli on npm", zh: "前往 npm 查看 CLI" },
        href: RELEASE_URLS.npm,
        badge: "CLI",
      },
      cliLabel: { en: "Global install or instant npx run", zh: "全局安装或使用 npx 立即安装" },
      cliCmd: "npx --yes @vantaloom/cli@latest install\n# " + (locale === "zh" ? "查看运行状态与端口：" : "Check status & ports:") + "\nvantaloom status && vantaloom ports",
      checklist: [
        { en: "Run vantaloom status to verify API & Web are ready", zh: "运行 vantaloom status 确认 API 与前端工作台就绪" },
        { en: "Run vantaloom autostart status to manage boot service", zh: "运行 vantaloom autostart status 查看或管理开机自启" },
      ],
    },
  }

  const active = platformMeta[platform]

  return (
    <div className="my-6 overflow-hidden rounded-[18px] border border-black/[0.08] bg-[#fafafa] shadow-[0_12px_30px_-22px_rgba(24,24,27,0.16)]">
      {/* 顶部平台切换标签栏 */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-black/[0.06] bg-white px-4 py-3 sm:px-5">
        <div
          role="tablist"
          aria-label={t("Choose platform", "选择安装平台")}
          className="no-scrollbar flex min-w-0 flex-1 items-center gap-1 overflow-x-auto"
        >
          {tabs.map((tab) => {
            const isSelected = tab.id === platform
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={isSelected}
                onClick={() => setPlatform(tab.id)}
                className={`relative shrink-0 whitespace-nowrap rounded-full px-3 py-1.5 text-[12px] font-medium transition-colors ${
                  isSelected
                    ? "text-white"
                    : "text-[#52525b] hover:bg-black/[0.04] hover:text-[#141416]"
                }`}
              >
                {isSelected && (
                  <motion.span
                    layoutId="doc-dl-platform-pill"
                    transition={{ type: "spring", stiffness: 420, damping: 34 }}
                    className="absolute inset-0 rounded-full bg-[#141416] shadow-xs"
                  />
                )}
                <span className="relative z-10">{pickText(tab.label, locale)}</span>
              </button>
            )
          })}
        </div>

        {downloads?.version && (
          <span className="shrink-0 rounded-full border border-black/[0.07] bg-[#f4f4f5] px-2.5 py-0.5 font-mono text-[10.5px] font-medium text-[#52525b]">
            v{downloads.version}
          </span>
        )}
      </div>

      {/* 主体内容：下载按钮 + 简介 + 命令行 + 可勾选清单 */}
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={platform}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          transition={{ duration: 0.2, ease: EASE_GALLERY }}
          className="p-5 sm:p-6"
        >
          <div className="flex flex-col justify-between gap-4 lg:flex-row lg:items-start">
          <div className="min-w-0 flex-1">
            <h3 className="text-[16px] font-semibold tracking-[-0.015em] text-[#141416]">
              {pickText(active.headline, locale)}
            </h3>
            <p className="mt-1.5 text-[13.5px] leading-[1.65] text-[#52525b]">
              {pickText(active.desc, locale)}
            </p>
          </div>

          {/* 真实可点击下载按钮组 */}
          <div className="flex shrink-0 flex-wrap items-center gap-2.5">
            {active.primaryDownload && (
              <a
                href={active.primaryDownload.href}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-10 items-center gap-2 rounded-full bg-[#141416] px-4.5 text-[12.5px] font-semibold text-white shadow-[0_8px_20px_-8px_rgba(20,20,22,0.5)] transition hover:bg-[#27272a]"
              >
                <Download className="h-3.5 w-3.5" />
                <span>{pickText(active.primaryDownload.label, locale)}</span>
                <span className="rounded-full bg-white/15 px-2 py-0.5 font-mono text-[10px] font-medium text-white/90">
                  {active.primaryDownload.badge}
                </span>
              </a>
            )}
            {active.secondaryDownload && (
              <a
                href={active.secondaryDownload.href}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-10 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-4 text-[12px] font-medium text-[#18181b] transition hover:border-black/25 hover:bg-[#fafafa]"
              >
                <span>{pickText(active.secondaryDownload.label, locale)}</span>
                <ExternalLink className="h-3 w-3 opacity-65" />
              </a>
            )}
          </div>
        </div>

        {/* 配套命令行块 */}
        <div className="mt-4 overflow-hidden rounded-[12px] border border-black/[0.08] bg-[#141519] text-white">
          <div className="flex items-center justify-between gap-2 border-b border-white/[0.08] px-3.5 py-2">
            <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-white/65">
              <Terminal className="h-3.5 w-3.5" />
              {pickText(active.cliLabel, locale)}
            </span>
            <button
              type="button"
              onClick={() => copyCmd(`dl-${platform}`, active.cliCmd)}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/10 px-2.5 py-1 text-[11px] font-medium text-white/85 transition hover:bg-white/20"
            >
              {copiedId === `dl-${platform}` ? (
                <Check className="h-3 w-3 text-emerald-400" />
              ) : (
                <Copy className="h-3 w-3" />
              )}
              <span>{copiedId === `dl-${platform}` ? t("Copied", "已复制") : t("Copy", "复制")}</span>
            </button>
          </div>
          <pre className="overflow-x-auto px-3.5 py-3 font-mono text-[12px] leading-[1.68] text-[#e4e4e7]">
            <code>{active.cliCmd}</code>
          </pre>
        </div>

        {/* 交互式进度勾选条 */}
        <div className="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-2">
          {active.checklist.map((step, idx) => {
            const checked = Boolean(checkedSteps[idx])
            return (
              <button
                key={idx}
                type="button"
                onClick={() => setCheckedSteps((prev) => ({ ...prev, [idx]: !prev[idx] }))}
                className={`flex items-center gap-2.5 rounded-[11px] border px-3 py-2 text-left text-[12px] transition ${
                  checked
                    ? "border-emerald-500/25 bg-emerald-50/70 text-emerald-950"
                    : "border-black/[0.06] bg-white text-[#3f3f46] hover:border-black/[0.14]"
                }`}
              >
                <span
                  className={`flex h-4.5 w-4.5 shrink-0 items-center justify-center rounded-full border transition ${
                    checked
                      ? "border-emerald-600 bg-emerald-600 text-white"
                      : "border-black/20 bg-[#fafafa] text-transparent"
                  }`}
                >
                  <Check className="h-3 w-3" strokeWidth={2.5} />
                </span>
                <span className={checked ? "line-through opacity-75" : "font-medium"}>
                  {pickText(step, locale)}
                </span>
              </button>
            )
          })}
        </div>
        </motion.div>
      </AnimatePresence>
    </div>
  )
}

/* ──────────────────────────────────────────────────────────────────────────────
 * 2. 真实截图画廊相框 + 点击放大 Lightbox
 * ────────────────────────────────────────────────────────────────────────────── */
export function DocFigure({
  src,
  alt,
  caption,
  badge,
}: {
  src: string
  alt: BiText
  caption?: BiText
  badge?: BiText
}) {
  const { locale, t } = useLocale()
  const [zoomed, setZoomed] = useState(false)

  useEffect(() => {
    if (!zoomed) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setZoomed(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [zoomed])

  return (
    <>
      <figure className="my-6 overflow-hidden rounded-[18px] border border-black/[0.08] bg-[#f8f8fa] shadow-[0_14px_34px_-22px_rgba(24,24,27,0.18)]">
        <div
          onClick={() => setZoomed(true)}
          role="button"
          tabIndex={0}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault()
              setZoomed(true)
            }
          }}
          aria-label={t("Zoom screenshot", "放大查看截图")}
          className="group relative cursor-zoom-in overflow-hidden bg-white"
        >
          <img
            src={src}
            alt={pickText(alt, locale)}
            loading="lazy"
            className="block w-full object-cover transition-transform duration-300 group-hover:scale-[1.008]"
          />
          <span className="pointer-events-none absolute right-3 top-3 inline-flex items-center gap-1.5 rounded-full border border-black/[0.08] bg-white/90 px-2.5 py-1 text-[11px] font-medium text-[#18181b] opacity-0 shadow-sm backdrop-blur-xs transition-opacity group-hover:opacity-100">
            <Maximize2 className="h-3 w-3" />
            <span>{t("Click to zoom", "点击放大")}</span>
          </span>
          {badge && (
            <span className="pointer-events-none absolute left-3 top-3 rounded-full border border-black/[0.08] bg-white/92 px-2.5 py-0.5 text-[10.5px] font-semibold text-[#18181b] shadow-xs backdrop-blur-xs">
              {pickText(badge, locale)}
            </span>
          )}
        </div>
        {caption && (
          <figcaption className="border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] leading-[1.55] text-[#6b6b73]">
            {pickText(caption, locale)}
          </figcaption>
        )}
      </figure>

      <AnimatePresence>
        {zoomed && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setZoomed(false)}
            className="fixed inset-0 z-50 flex items-center justify-center overscroll-none bg-black/70 p-4 backdrop-blur-xs md:p-8"
          >
            <motion.div
              initial={{ opacity: 0, scale: 0.96 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.96 }}
              transition={{ duration: 0.2, ease: EASE_GALLERY }}
              onClick={(e) => e.stopPropagation()}
              className="relative max-h-[90vh] max-w-[1280px] overflow-hidden rounded-[20px] border border-white/15 bg-white shadow-2xl"
            >
              <button
                type="button"
                onClick={() => setZoomed(false)}
                aria-label={t("Close preview", "关闭大图预览")}
                className="absolute right-3 top-3 z-10 inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/75 text-white transition hover:bg-black"
              >
                <X className="h-4 w-4" />
              </button>
              <img
                src={src}
                alt={pickText(alt, locale)}
                className="block max-h-[82vh] w-auto object-contain"
              />
              {caption && (
                <div className="border-t border-black/[0.06] bg-[#fafafa] px-5 py-3 text-[12.5px] text-[#52525b]">
                  {pickText(caption, locale)}
                </div>
              )}
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </>
  )
}

/* ──────────────────────────────────────────────────────────────────────────────
 * 3. 一键复制发给 Agent 的提示词卡片（用户安装扩展 & 开发者委托开发扩展）
 * ────────────────────────────────────────────────────────────────────────────── */
export function DocAgentPromptCard({
  badge,
  title,
  hint,
  prompt,
}: {
  badge: BiText
  title: BiText
  hint: BiText
  prompt: BiText
}) {
  const { locale, t } = useLocale()
  const [copied, setCopied] = useState(false)
  const promptText = pickText(prompt, locale)

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(promptText)
    } catch {
      // ignore
    }
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1800)
  }

  return (
    <div className="my-5 overflow-hidden rounded-[16px] border border-[#1c57e8]/18 bg-gradient-to-b from-[#f6f8ff] to-white shadow-[0_10px_28px_-20px_rgba(28,87,232,0.22)]">
      <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[#1c57e8]/10 px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[9px] bg-[#1c57e8] text-white">
            <Bot className="h-4 w-4" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[13px] font-semibold text-[#141416]">
                {pickText(title, locale)}
              </span>
              <span className="inline-flex items-center gap-1 rounded-full bg-[#1c57e8]/10 px-2 py-0.5 text-[10px] font-semibold text-[#1c57e8]">
                <Sparkles className="h-2.5 w-2.5" />
                {pickText(badge, locale)}
              </span>
            </div>
            <p className="text-[11.5px] text-[#6b6b73]">{pickText(hint, locale)}</p>
          </div>
        </div>

        <button
          type="button"
          onClick={handleCopy}
          className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full px-3.5 text-[11.5px] font-semibold transition ${
            copied
              ? "bg-emerald-600 text-white"
              : "bg-[#141416] text-white hover:bg-[#27272a]"
          }`}
        >
          {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
          <span>
            {copied
              ? t("Prompt Copied", "已复制提示词")
              : t("Copy for Agent", "复制发给 Agent")}
          </span>
        </button>
      </div>

      <pre className="max-h-[260px] overflow-auto overscroll-none whitespace-pre-wrap break-words bg-white/80 px-4 py-3.5 font-mono text-[12px] leading-[1.68] text-[#27272a]">
        {promptText}
      </pre>
    </div>
  )
}

/* ──────────────────────────────────────────────────────────────────────────────
 * 4. 编号步骤引导条（让操作文档有清晰行动节奏，不再冷冰冰）
 * ────────────────────────────────────────────────────────────────────────────── */
export function DocSteps({
  steps,
}: {
  steps: { title: BiText; detail: BiText; code?: string }[]
}) {
  const { locale, t } = useLocale()
  const [copiedIdx, setCopiedIdx] = useState<number | null>(null)

  const copyLine = async (idx: number, cmd: string) => {
    try {
      await navigator.clipboard.writeText(cmd)
    } catch {
      // ignore
    }
    setCopiedIdx(idx)
    window.setTimeout(() => setCopiedIdx((cur) => (cur === idx ? null : cur)), 1500)
  }

  return (
    <ol className="my-5 space-y-3">
      {steps.map((step, i) => (
        <li
          key={i}
          className="relative flex gap-3.5 rounded-[14px] border border-black/[0.06] bg-[#fafafa] p-4"
        >
          <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[#141416] font-mono text-[11.5px] font-semibold text-white">
            {i + 1}
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-[13.5px] font-semibold text-[#18181b]">
              {pickText(step.title, locale)}
            </p>
            <p className="mt-1 text-[13px] leading-[1.68] text-[#52525b]">
              <RichInlineText text={pickText(step.detail, locale)} />
            </p>
            {step.code && (
              <div className="mt-2.5 flex items-center justify-between gap-2 rounded-[9px] border border-black/[0.07] bg-white px-3 py-2 font-mono text-[11.5px] text-[#18181b]">
                <code className="truncate">{step.code}</code>
                <button
                  type="button"
                  onClick={() => copyLine(i, step.code!)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-md bg-[#f4f4f5] px-2 py-0.5 font-sans text-[10.5px] font-semibold text-[#18181b] transition hover:bg-[#e4e4e7]"
                >
                  {copiedIdx === i ? (
                    <Check className="h-3 w-3 text-emerald-600" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedIdx === i ? t("Copied", "已复制") : t("Copy", "复制")}</span>
                </button>
              </div>
            )}
          </div>
        </li>
      ))}
    </ol>
  )
}

/* ──────────────────────────────────────────────────────────────────────────────
 * 5. 双列导览卡片（关联章节或外部资源快捷跳转）
 * ────────────────────────────────────────────────────────────────────────────── */
export function DocLinkCards({
  items,
  onSelectDoc,
  onOpenExtensions,
}: {
  items: {
    title: BiText
    desc: BiText
    icon: LucideIcon
    accentBg: string
    targetDocSlug?: string
    openExtensions?: boolean
    href?: string
  }[]
  onSelectDoc: (slug: string) => void
  onOpenExtensions: () => void
}) {
  const { locale } = useLocale()

  return (
    <div className="my-5 grid grid-cols-1 gap-3 sm:grid-cols-2">
      {items.map((item, idx) => {
        const Icon = item.icon
        const inner = (
          <>
            <div className="flex items-start justify-between gap-3">
              <span
                style={{ backgroundColor: item.accentBg }}
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px] text-white"
              >
                <Icon className="h-4 w-4" strokeWidth={1.8} />
              </span>
              <ArrowRight className="h-4 w-4 text-[#a1a1aa] transition-transform group-hover:translate-x-0.5 group-hover:text-[#18181b]" />
            </div>
            <p className="mt-3 text-[13.5px] font-semibold text-[#141416]">
              {pickText(item.title, locale)}
            </p>
            <p className="mt-1 text-[12px] leading-[1.55] text-[#6b6b73]">
              {pickText(item.desc, locale)}
            </p>
          </>
        )

        if (item.href) {
          return (
            <a
              key={idx}
              href={item.href}
              target="_blank"
              rel="noreferrer"
              className="group block rounded-[16px] border border-black/[0.07] bg-[#fafafa] p-4 transition hover:-translate-y-0.5 hover:border-black/20 hover:bg-white"
            >
              {inner}
            </a>
          )
        }

        return (
          <button
            key={idx}
            type="button"
            onClick={() => {
              if (item.openExtensions) onOpenExtensions()
              else if (item.targetDocSlug) onSelectDoc(item.targetDocSlug)
            }}
            className="group block w-full rounded-[16px] border border-black/[0.07] bg-[#fafafa] p-4 text-left transition hover:-translate-y-0.5 hover:border-black/20 hover:bg-white"
          >
            {inner}
          </button>
        )
      })}
    </div>
  )
}
