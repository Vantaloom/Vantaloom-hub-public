import { useDownloads, type InstallPlatform } from "../lib/useDownloads"
import { ArchitectureSelect } from "../components/ArchitectureSelect"
import { useState } from "react"
import { motion } from "motion/react"
import { BookOpen, Check, Copy, Download, Puzzle, Terminal } from "lucide-react"

import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import { useLocale } from "../i18n/LocaleContext"

const PLATFORM_OPTIONS: {
  id: InstallPlatform
  label: string
  cta: string
  ctaZh: string
  noun: string
  note: string
  noteZh: string
}[] = [
  {
    id: "windows",
    label: "Windows",
    cta: "Download Portable Bundle",
    ctaZh: "下载 Windows 便携包",
    noun: "zip",
    note: "PowerShell installs to D:\\Vantaloom when D: exists, otherwise to %LOCALAPPDATA%\\Vantaloom. No Node.js required.",
    noteZh: "用 PowerShell 安装，无需 Node.js。默认安装到 D:\\Vantaloom，没有 D 盘时使用 %LOCALAPPDATA%\\Vantaloom。",
  },
  {
    id: "macos",
    label: "macOS",
    cta: "Download for macOS",
    ctaZh: "下载 macOS 便携包",
    noun: "tar.gz",
    note: "Choose ARM64 for Apple silicon or x64 for Intel. Use the address shown by vantaloom status.",
    noteZh: "Apple 芯片选 ARM64，Intel 芯片选 x64。安装后运行 vantaloom status，查看工作台地址。",
  },
  {
    id: "linux",
    label: "Linux",
    cta: "Download for Linux",
    ctaZh: "下载 Linux 便携包",
    noun: "tar.gz",
    note: "Check uname -m for your architecture. The default directory is ~/.local/share/vantaloom.",
    noteZh: "运行 uname -m 确认架构。安装器默认使用 ~/.local/share/vantaloom，也支持 XDG_DATA_HOME。",
  },
]

function formatSizeMb(bytes: number): string {
  if (!bytes) return ""
  const mb = bytes / (1024 * 1024)
  return mb >= 10 ? `${Math.round(mb)} MB` : `${mb.toFixed(1)} MB`
}

export function InstallShowcaseCard() {
  const { isZh, t } = useLocale()
  const { platform, setPlatform, arch, setArch, seed, status, command } = useDownloads()
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle")

  const current = PLATFORM_OPTIONS.find((opt) => opt.id === platform) ?? PLATFORM_OPTIONS[0]!
  const sizeBadge = seed ? formatSizeMb(seed.size) : ""

  const copyCommand = async () => {
    try {
      await navigator.clipboard.writeText(command)
      setCopyState("copied")
    } catch {
      setCopyState("failed")
    }
    window.setTimeout(() => setCopyState("idle"), 1800)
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
      <svg aria-hidden viewBox="0 0 585 597" className="pointer-events-none absolute inset-0 h-full w-full">
        <circle cx="486" cy="112" r="196" fill="#c71c56" opacity="0.22" />
        <circle cx="486" cy="112" r="126" fill="none" stroke="#ffffff" strokeOpacity="0.12" strokeWidth="1.5" strokeDasharray="5 7" />
        <circle cx="486" cy="112" r="56" fill="#e85d2a" opacity="0.28" />
      </svg>

      <div className="relative z-10">
        <div className="mb-4 flex items-center justify-between gap-2">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-white/25 bg-white/10">
            <Download className="h-3.5 w-3.5 text-white" />
          </span>
          <span className="rounded-full bg-white/10 px-2.5 py-1 font-mono text-[10.5px] text-white/80">
            {seed?.tag && `${seed.tag} · `}GPL-3.0
          </span>
        </div>

        <div
          role="tablist"
          aria-label={t("Choose platform", "选择安装平台")}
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
                onClick={() => { setPlatform(opt.id); setCopyState("idle") }}
                className={`rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors sm:px-3 ${
                  active ? "bg-white text-[#141416]" : "text-white/70 hover:text-white"
                }`}
              >
                {opt.label}
              </button>
            )
          })}
        </div>
      </div>

      <div className="relative z-10 mt-10">
        <h3 className="mb-2.5 text-[32px] font-semibold leading-[1.12] tracking-[-0.03em] sm:text-[38px]">
          {t("Install", "安装")}
          <br />
          Vantaloom 1.0
        </h3>
        <p className="mb-5 max-w-[38ch] text-[12.5px] font-medium leading-[1.55] text-white/75">
          {isZh ? current.noteZh : current.note}
        </p>

        <div className="mb-4 flex flex-wrap items-center gap-2.5">
          <ArchitectureSelect value={arch} onChange={setArch} above />
          {status ? (
            <span role="status" className="text-sm text-white/80">{status}</span>
          ) : (
            <a
              href={seed?.url}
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

        {seed?.url && (
          <div className="flex items-center justify-between gap-2 rounded-[14px] border border-white/12 bg-white/[0.06] px-3.5 py-2.5">
            <div className="flex min-w-0 items-center gap-2 font-mono text-[12px] text-white/90">
              <Terminal className="h-3.5 w-3.5 shrink-0 text-white/55" />
              <code className="truncate">{command}</code>
            </div>
            <button
              type="button"
              onClick={() => void copyCommand()}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/12 px-3 py-1 text-[11px] font-medium text-white transition hover:bg-white/20"
            >
              {copyState === "copied" ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
              <span>{copyState === "failed" ? t("Copy failed", "复制失败") : copyState === "copied" ? t("Copied", "已复制") : t("Copy", "复制")}</span>
            </button>
          </div>
        )}
      </div>
    </motion.article>
  )
}

export function DocsAndExtensionsCard() {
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
      <svg
        aria-hidden
        viewBox="0 0 585 597"
        preserveAspectRatio="xMaxYMid slice"
        className="pointer-events-none absolute inset-0 h-full w-full"
      >
        <path d="M422 188 C392 330, 404 468, 492 610" fill="none" stroke="#ea580c" strokeWidth="20" strokeLinecap="round" opacity="0.78" />
        <path d="M412 374 C462 362, 518 394, 574 452" fill="none" stroke="#fb923c" strokeWidth="15" strokeLinecap="round" opacity="0.68" />
        <ellipse cx="484" cy="486" rx="62" ry="34" fill="#fdba74" opacity="0.6" transform="rotate(-24 484 486)" />
        <g transform="translate(422 188)">
          <motion.g
            animate={{ rotate: 360 }}
            transition={{ duration: 48, repeat: Infinity, ease: "linear" }}
            style={{ transformOrigin: "0px 0px" }}
          >
            {petals.map((petal) => (
              <g key={petal.angle} transform={`rotate(${petal.angle})`}>
                <ellipse cx="0" cy="-92" rx="46" ry="82" fill={petal.fill} opacity={petal.opacity} />
              </g>
            ))}
          </motion.g>
          <circle cx="0" cy="0" r="44" fill="#7c2d12" />
          <circle cx="0" cy="0" r="22" fill="#fed7aa" opacity="0.68" />
        </g>
      </svg>

      <div className="relative z-10 max-w-[330px]">
        <span className="mb-4 inline-flex h-8 w-8 items-center justify-center rounded-full bg-white text-[#141416] shadow-sm">
          <BookOpen className="h-3.5 w-3.5" />
        </span>
        <h3 className="mb-2.5 text-[32px] font-semibold leading-[1.12] tracking-[-0.03em] sm:text-[38px]">
          {t("Getting started", "新手入门")}
          <br />
          {t("& plugins", "与插件市场")}
        </h3>
        <p className="mb-6 text-[12.5px] font-medium leading-[1.56] text-[#52525b]">
          {t(
            "Follow the steps to install Vantaloom, start a conversation and troubleshoot common problems.",
            "按步骤完成安装、发出第一条消息。遇到问题，搜一下报错内容就能查看排查步骤。",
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
            {t("Plugin Market", "插件市场")}
          </a>
        </div>
      </div>
    </motion.article>
  )
}
