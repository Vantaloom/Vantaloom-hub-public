import { useDownloads } from "../../lib/useDownloads"
import { ArchitectureSelect } from "../ArchitectureSelect"
import { useEffect, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import { Check, Copy, Download, ArrowRight, Terminal } from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale, type Locale } from "../../i18n/LocaleContext"

export interface BiText {
  en: string
  zh: string
}

export function pickText(text: BiText, locale: Locale): string {
  return locale === "zh" ? text.zh : text.en
}

const tabs = [
  { id: "windows", label: "Windows" },
  { id: "macos", label: "macOS" },
  { id: "linux", label: "Linux" },
] as const

function formatMb(bytes?: number): string {
  if (!bytes) return ""
  const mb = bytes / (1024 * 1024)
  return mb >= 10 ? `${Math.round(mb)} MB` : `${mb.toFixed(1)} MB`
}

export function DocPlatformDownloadWidget({ guideSlug, onGuide }: { guideSlug: string; onGuide: (slug: string) => void }) {
  const { t } = useLocale()
  const { platform, setPlatform, arch, setArch, seed, status, command } = useDownloads()
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle")
  const [checkedSteps, setCheckedSteps] = useState<Record<number, boolean>>({})

  useEffect(() => {
    const tab = tabs.find(item => "install-" + item.id === guideSlug)
    if (tab) setPlatform(tab.id)
  }, [guideSlug, setPlatform])

  useEffect(() => {
    setCheckedSteps({})
    setCopyState("idle")
  }, [platform, arch])

  const copyCmd = async () => {
    try {
      await navigator.clipboard.writeText(command)
      setCopyState("copied")
    } catch {
      setCopyState("failed")
    }
    window.setTimeout(() => setCopyState("idle"), 1800)
  }

  const guide = {
    windows: {
      shell: "PowerShell",
      hint: t("Check System type under Settings → System → About.", "打开系统设置 → 系统 → 系统信息，查看「系统类型」。"),
      checklist: [t("Check the installation drive", "确认安装盘符"), t("Reopen PowerShell after setup", "安装后重新打开 PowerShell")],
    },
    macos: {
      shell: "Terminal · Bash",
      hint: t("In About This Mac, choose ARM64 for Apple silicon or x64 for Intel.", "从「关于本机」查看芯片。Apple 芯片选 ARM64，Intel 选 x64。"),
      checklist: [t("Check your Mac chip", "核对芯片类型"), t("Open a new Terminal window", "打开新的终端窗口")],
    },
    linux: {
      shell: "Bash",
      hint: t("Run uname -m. Choose x64 for x86_64 or ARM64 for aarch64.", "运行 uname -m。x86_64 选 x64，aarch64 选 ARM64。"),
      checklist: [t("Check your CPU with uname -m", "用 uname -m 核对处理器"), t("Check that vantaloom status works", "运行 vantaloom status 查看状态")],
    },
  }[platform]

  return (
    <div className="my-6 rounded-2xl border border-black/[0.08] bg-[#fafafa] shadow-sm">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-t-2xl border-b border-black/[0.06] bg-white px-4 py-3 sm:px-5">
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
                  isSelected ? "text-white" : "text-[#52525b] hover:bg-black/[0.04] hover:text-[#141416]"
                }`}
              >
                {isSelected && (
                  <motion.span
                    layoutId="doc-dl-platform-pill"
                    transition={{ type: "spring", stiffness: 420, damping: 34 }}
                    className="absolute inset-0 rounded-full bg-[#141416] shadow-xs"
                  />
                )}
                <span className="relative z-10">{tab.label}</span>
              </button>
            )
          })}
        </div>

        <ArchitectureSelect value={arch} onChange={setArch} />
      </div>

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
              <p className="text-sm leading-relaxed text-[#3f3f46]">{guide.hint}</p>
              <button
                type="button"
                className="mt-2 inline-flex items-center gap-1 text-sm font-semibold underline underline-offset-4"
                onClick={() => onGuide("install-" + platform)}
              >
                {t("Installation guide", "查看安装步骤")}
                <ArrowRight className="h-3.5 w-3.5" />
              </button>
            </div>
            {status ? (
              <span role="status" className="text-sm text-[#52525b]">{status}</span>
            ) : (
              <a href={seed?.url} className="inline-flex items-center gap-2 rounded-full bg-[#141416] px-4 py-2 text-sm text-white">
                <Download className="h-4 w-4" />
                {t("Download", "下载")} {seed?.tag} {formatMb(seed?.size)}
              </a>
            )}
          </div>

          {!status && (
            <>
              <div className="mt-4 overflow-hidden rounded-[12px] border border-black/[0.08] bg-[#141519] text-white">
                <div className="flex items-center justify-between gap-2 border-b border-white/[0.08] px-3.5 py-2">
                  <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-white/65">
                    <Terminal className="h-3.5 w-3.5" />
                    {guide.shell} · {t("Detects CPU on this computer", "按执行命令的电脑自动识别架构")}
                  </span>
                  <button
                    type="button"
                    onClick={() => void copyCmd()}
                    className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/10 px-2.5 py-1 text-[11px] font-medium text-white/85 transition hover:bg-white/20"
                  >
                    {copyState === "copied" ? (
                      <Check className="h-3 w-3 text-emerald-400" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                    <span>{copyState === "failed" ? t("Copy failed", "复制失败") : copyState === "copied" ? t("Copied", "已复制") : t("Copy", "复制")}</span>
                  </button>
                </div>
                <pre className="overflow-x-auto px-3.5 py-3 font-mono text-[12px] leading-[1.68] text-[#e4e4e7]">
                  <code>{command}</code>
                </pre>
              </div>

              <div className="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-2">
                {guide.checklist.map((step, idx) => {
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
                        {step}
                      </span>
                    </button>
                  )
                })}
              </div>
            </>
          )}
        </motion.div>
      </AnimatePresence>
    </div>
  )
}
