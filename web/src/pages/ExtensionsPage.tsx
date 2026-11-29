import { useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertTriangle,
  Box,
  Check,
  ChevronRight,
  Copy,
  Cpu,
  Download,
  ExternalLink,
  Layers,
  Monitor,
  Network,
  Plug,
  Search,
  ShieldCheck,
  Sliders,
  Sparkles,
  Terminal,
  X,
  type LucideIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import { PrismSelect } from "../components/prism/PrismPrimitives"
import { useLocale } from "../i18n/LocaleContext"
import {
  fetchPluginExamples,
  fetchPluginIndex,
  formatBytes,
  formatRelativeTime,
  permissionLabel,
  runtimeLabel,
  type HostedPlugin,
  type PluginIndex,
} from "../lib/hubApi"

function useIsMobile(breakpoint = 768) {
  const [isMobile, setIsMobile] = useState(false)
  useEffect(() => {
    const mq = window.matchMedia(`(max-width: ${breakpoint - 1}px)`)
    const update = () => setIsMobile(mq.matches)
    update()
    mq.addEventListener("change", update)
    return () => mq.removeEventListener("change", update)
  }, [breakpoint])
  return isMobile
}

interface PluginVisual {
  bg: string
  tint: string
  accentText: string
  icon: LucideIcon
}

function getPluginVisual(plugin: HostedPlugin): PluginVisual {
  if (plugin.id === "dev.vantaloom.desktop-use") {
    return { bg: "#e85d2a", tint: "#fff4ef", accentText: "text-[#e85d2a]", icon: Monitor }
  }
  if (plugin.id === "codex-channel") {
    return { bg: "#141416", tint: "#f3f4f6", accentText: "text-[#141416]", icon: Sparkles }
  }
  if (plugin.id === "nug-channel") {
    return { bg: "#6d28d9", tint: "#f5f3ff", accentText: "text-[#6d28d9]", icon: Network }
  }
  if (plugin.id === "lean-mode") {
    return { bg: "#1e6b45", tint: "#ecfdf5", accentText: "text-[#1e6b45]", icon: Sliders }
  }
  if (plugin.runtime === "mcp") {
    return { bg: "#1c57e8", tint: "#eff6ff", accentText: "text-[#1c57e8]", icon: Plug }
  }
  if (plugin.runtime === "sidecar-http" || plugin.runtime === "sidecar-stdio") {
    return { bg: "#7c3aed", tint: "#f5f3ff", accentText: "text-[#7c3aed]", icon: Cpu }
  }
  if (plugin.canvasNodes && plugin.canvasNodes.length > 0) {
    return { bg: "#d97706", tint: "#fffbeb", accentText: "text-[#b45309]", icon: Layers }
  }
  return { bg: "#27272a", tint: "#f4f4f5", accentText: "text-[#3f3f46]", icon: Box }
}

function CompactPluginCard({
  plugin,
  copiedKey,
  onCopyUrl,
  onOpen,
}: {
  plugin: HostedPlugin
  copiedKey: string | null
  onCopyUrl: (plugin: HostedPlugin) => void
  onOpen: (plugin: HostedPlugin) => void
}) {
  const { locale, t } = useLocale()
  const visual = getPluginVisual(plugin)
  const Icon = visual.icon
  const copied = copiedKey === `url:${plugin.id}`
  const perms = plugin.permissions ?? []

  return (
    <motion.div
      layout
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, y: 4 }}
      transition={{ duration: 0.2, ease: EASE_GALLERY }}
      onClick={() => onOpen(plugin)}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault()
          onOpen(plugin)
        }
      }}
      className={`group flex cursor-pointer flex-col justify-between rounded-[14px] border bg-white p-3.5 text-left shadow-[0_2px_10px_-6px_rgba(24,24,27,0.08)] transition-all hover:-translate-y-0.5 hover:shadow-[0_12px_28px_-14px_rgba(24,24,27,0.16)] ${
        plugin.error
          ? "border-red-300/80 hover:border-red-400"
          : "border-black/[0.06] hover:border-black/[0.14]"
      }`}
    >
      <div>
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2.5">
            <span
              className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] text-white"
              style={{ backgroundColor: visual.bg }}
            >
              <Icon className="h-4 w-4" strokeWidth={1.9} />
            </span>
            <div className="min-w-0">
              <h3 className="truncate text-[13.5px] font-semibold leading-tight text-[#141416]">
                {plugin.name || plugin.id}
              </h3>
              <p className="mt-0.5 flex items-center gap-1 truncate text-[11px] font-medium text-emerald-700">
                <ShieldCheck className="h-3 w-3 shrink-0" />
                <span className="truncate">
                  {plugin.author ? `${plugin.author}` : t("Vantaloom Official", "Vantaloom 官方")}
                </span>
              </p>
            </div>
          </div>

          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation()
              onCopyUrl(plugin)
            }}
            className={`inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border px-2.5 text-[11.5px] font-medium transition ${
              copied
                ? "border-emerald-500/30 bg-emerald-50 text-emerald-700"
                : "border-black/[0.09] bg-white text-[#18181b] hover:border-black/25 hover:bg-[#fafafa]"
            }`}
          >
            {copied ? <Check className="h-3 w-3" /> : <Download className="h-3 w-3" />}
            <span>{copied ? t("Copied", "已复制") : t("Install", "安装")}</span>
          </button>
        </div>

        {plugin.error ? (
          <p className="mt-2.5 line-clamp-2 flex items-start gap-1.5 text-[12px] leading-[1.55] text-red-700">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>{plugin.error}</span>
          </p>
        ) : (
          <p className="mt-2.5 line-clamp-2 text-[12px] leading-[1.6] text-[#6b6b73]">
            {plugin.summary || plugin.description || t("No description.", "暂无说明。")}
          </p>
        )}
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 pt-1 text-[11px] text-[#8e8e94]">
        <span className={`font-medium ${visual.accentText}`}>
          {runtimeLabel(plugin.runtime, locale)}
        </span>
        <span className="font-mono">v{plugin.version}</span>
        <span>{formatBytes(plugin.bytes)}</span>
        {perms.length === 0 ? (
          <span className="ml-auto rounded-[5px] bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700">
            {t("Zero perms", "零权限")}
          </span>
        ) : (
          <span className="ml-auto rounded-[5px] bg-[#f4f4f5] px-1.5 py-0.5 text-[10px] font-medium text-[#71717a]">
            {permissionLabel(perms[0]!, locale)}
            {perms.length > 1 ? ` +${perms.length - 1}` : ""}
          </span>
        )}
      </div>
    </motion.div>
  )
}

function PluginDetailSheet({
  plugin,
  copiedKey,
  onCopy,
  onClose,
}: {
  plugin: HostedPlugin
  copiedKey: string | null
  onCopy: (key: string, text: string) => void
  onClose: () => void
}) {
  const { locale, t } = useLocale()
  const visual = getPluginVisual(plugin)
  const Icon = visual.icon
  const perms = plugin.permissions ?? []
  const copiedUrl = copiedKey === `detail-url:${plugin.id}`
  const copiedSha = copiedKey === `detail-sha:${plugin.id}`

  const capGroups: { label: string; items: string[]; mono?: boolean }[] = [
    { label: t("Tools", "工具"), items: plugin.tools ?? [], mono: true },
    { label: t("Views", "视图"), items: plugin.views ?? [] },
    { label: t("Canvas Nodes", "画布节点"), items: plugin.canvasNodes ?? [] },
    { label: t("Slash Commands", "斜杠命令"), items: plugin.slashCommands ?? [], mono: true },
    { label: t("Agent Presets", "专家预设"), items: plugin.agentPresets ?? [] },
    { label: t("Contributes", "每轮贡献"), items: plugin.contributes ?? [], mono: true },
  ].filter((g) => g.items.length > 0)

  return (
    <div className="flex max-h-[86vh] flex-col overflow-hidden bg-white">
      {/* 顶部标题区（对应截图三） */}
      <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-5 pb-4">
        <div className="flex min-w-0 items-center gap-3">
          <span
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[12px] text-white"
            style={{ backgroundColor: visual.bg }}
          >
            <Icon className="h-5 w-5" strokeWidth={1.9} />
          </span>
          <div className="min-w-0">
            <h2 className="truncate text-[17px] font-semibold tracking-[-0.015em] text-[#141416]">
              {plugin.name || plugin.id}
            </h2>
            <p className="mt-0.5 truncate text-[12px] text-[#71717a]">
              {plugin.author || "Vantaloom"} · <span className="font-mono">{plugin.id}</span>
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <button
            type="button"
            onClick={() => onCopy(`detail-url:${plugin.id}`, plugin.installUrl)}
            className={`inline-flex h-8.5 items-center gap-1.5 rounded-[10px] border px-3.5 text-[12.5px] font-medium transition ${
              copiedUrl
                ? "border-emerald-500/30 bg-emerald-50 text-emerald-700"
                : "border-black/[0.12] bg-white text-[#141416] hover:border-black/25 hover:bg-[#fafafa]"
            }`}
          >
            {copiedUrl ? <Check className="h-3.5 w-3.5" /> : <Download className="h-3.5 w-3.5" />}
            <span>{copiedUrl ? t("URL Copied", "已复制安装地址") : t("Install", "安装")}</span>
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("Close", "关闭")}
            className="inline-flex h-8 w-8 items-center justify-center rounded-full text-[#8e8e94] transition hover:bg-black/[0.05] hover:text-[#141416]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      {/* 可滚动详情主体 */}
      <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-none px-6 pb-6">
        {plugin.error && (
          <div className="mb-4 flex items-start gap-2 rounded-[11px] border border-red-200 bg-red-50 px-3.5 py-2.5 text-[12.5px] text-red-800">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-red-600" />
            <span>{plugin.error}</span>
          </div>
        )}

        <p className="text-[13.5px] leading-[1.75] text-[#27272a]">
          {plugin.description || plugin.summary}
        </p>

        {/* 4 列简洁元数据条（对应截图三版本/大小/运行时/宿主） */}
        <div className="mt-4 grid grid-cols-2 gap-3 rounded-[13px] bg-[#f7f7f8] px-4 py-3 sm:grid-cols-4">
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Version", "版本")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              v{plugin.version}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Runtime", "运行时")}</p>
            <p className="mt-0.5 text-[13px] font-semibold text-[#141416]">
              {runtimeLabel(plugin.runtime, locale)}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Size", "包体大小")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {formatBytes(plugin.bytes)}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Min Host", "最低宿主")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {plugin.minHostVersion ? `>= ${plugin.minHostVersion}` : t("Any", "不限")}
            </p>
          </div>
        </div>

        {/* 快捷操作芯片行（对应截图三 npm/源码/主页 芯片） */}
        <div className="mt-3.5 flex flex-wrap items-center gap-2">
          <a
            href={plugin.installUrl}
            download={plugin.file}
            className="inline-flex items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#fafafa] px-2.5 py-1 text-[11.5px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:bg-white"
          >
            <Download className="h-3 w-3" />
            <span>{plugin.file}</span>
          </a>
          {plugin.homepage && (
            <a
              href={plugin.homepage}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#fafafa] px-2.5 py-1 text-[11.5px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:bg-white"
            >
              <span>{t("Homepage", "主页")}</span>
              <ExternalLink className="h-3 w-3" />
            </a>
          )}
          {plugin.platforms?.map((os) => (
            <span
              key={os}
              className="rounded-[8px] border border-black/[0.06] bg-[#fafafa] px-2 py-1 font-mono text-[11px] text-[#52525b]"
            >
              {os}
            </span>
          ))}
          {plugin.shareable && (
            <span className="rounded-[8px] bg-blue-50 px-2 py-1 text-[11px] font-medium text-[#1c57e8]">
              {t("Cross-machine shareable", "支持跨机共享")}
            </span>
          )}
          {plugin.updatedAt && (
            <span className="ml-auto text-[11px] text-[#8e8e94]">
              {formatRelativeTime(plugin.updatedAt, locale)}
            </span>
          )}
        </div>

        {/* README 风格安装说明 */}
        <div className="mt-5 space-y-4 border-t border-black/[0.06] pt-5">
          {plugin.summary && (
            <blockquote className="border-l-2 border-black/15 pl-3.5 text-[13px] leading-[1.68] text-[#52525b]">
              {plugin.summary}
            </blockquote>
          )}

          <div>
            <h3 className="mb-2 text-[13.5px] font-semibold text-[#141416]">
              {t("Install in Vantaloom", "安装方式")}
            </h3>
            <p className="mb-2.5 text-[12.5px] leading-[1.65] text-[#52525b]">
              {t(
                "Install directly inside Vantaloom Settings -> Plugins -> Market (verifies SHA-256 automatically), or paste this URL into Install -> URL:",
                "在 Vantaloom 客户端「设置 → 插件 → 插件市场」内直接安装（自动校验 SHA-256）；或复制下方地址粘贴到「安装 → URL」：",
              )}
            </p>
            <div className="flex items-center justify-between gap-2 rounded-[10px] border border-black/[0.08] bg-[#f7f7f8] px-3.5 py-2.5 font-mono text-[12px] text-[#141416]">
              <span className="truncate">{plugin.installUrl}</span>
              <button
                type="button"
                onClick={() => onCopy(`detail-url:${plugin.id}`, plugin.installUrl)}
                className="inline-flex shrink-0 items-center gap-1 rounded-[7px] bg-white px-2.5 py-1 text-[11px] font-medium text-[#141416] shadow-xs ring-1 ring-black/[0.08] transition hover:bg-[#fafafa]"
              >
                {copiedUrl ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                <span>{copiedUrl ? t("Copied", "已复制") : t("Copy", "复制")}</span>
              </button>
            </div>
          </div>

          {/* 权限边界 */}
          <div>
            <h3 className="mb-2 text-[13.5px] font-semibold text-[#141416]">
              {t("Permissions", "声明权限")}
            </h3>
            {perms.length === 0 ? (
              <p className="inline-flex items-center gap-1.5 rounded-[9px] bg-emerald-50 px-3 py-1.5 text-[12px] font-medium text-emerald-800">
                <ShieldCheck className="h-3.5 w-3.5" />
                <span>{t("Zero permissions — sandboxed with no network or process access.", "零权限运行，不访问网络也不拉起外部进程。")}</span>
              </p>
            ) : (
              <div className="flex flex-wrap gap-1.5">
                {perms.map((perm) => (
                  <span
                    key={perm}
                    className="inline-flex items-center gap-1.5 rounded-[8px] border border-black/[0.07] bg-[#fafafa] px-2.5 py-1 text-[12px] text-[#3f3f46]"
                  >
                    <code className="font-mono text-[11px] font-semibold text-[#141416]">{perm}</code>
                    <span className="text-[#71717a]">{permissionLabel(perm, locale)}</span>
                  </span>
                ))}
              </div>
            )}
          </div>

          {/* 能力清单 */}
          {capGroups.length > 0 && (
            <div className="space-y-2.5">
              <h3 className="text-[13.5px] font-semibold text-[#141416]">
                {t("Capabilities", "包含能力")}
              </h3>
              {capGroups.map((group) => (
                <div key={group.label}>
                  <p className="mb-1 text-[11.5px] text-[#8e8e94]">
                    {group.label} ({group.items.length})
                  </p>
                  <div className="flex flex-wrap gap-1.5">
                    {group.items.slice(0, 20).map((item) => (
                      <span
                        key={item}
                        className={`rounded-[7px] bg-[#f4f4f5] px-2 py-0.5 text-[11.5px] text-[#27272a] ${
                          group.mono ? "font-mono text-[11px]" : "font-medium"
                        }`}
                      >
                        {item}
                      </span>
                    ))}
                    {group.items.length > 20 && (
                      <span className="rounded-[7px] bg-[#f4f4f5] px-2 py-0.5 text-[11px] text-[#8e8e94]">
                        +{group.items.length - 20}
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}

          {/* 更新日志 */}
          {plugin.changelog && plugin.changelog.length > 0 && (
            <div>
              <h3 className="mb-2 text-[13.5px] font-semibold text-[#141416]">
                {t("Changelog", "更新记录")}
              </h3>
              <div className="space-y-1.5">
                {plugin.changelog.map((c) => (
                  <p key={c.version} className="text-[12.5px] leading-[1.6] text-[#52525b]">
                    <span className="mr-2 font-mono font-semibold text-[#141416]">v{c.version}</span>
                    {c.notes}
                  </p>
                ))}
              </div>
            </div>
          )}

          {/* 精简 SHA-256 校验行 */}
          <div className="flex items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-[#fafafa] px-3 py-2 text-[11px] text-[#71717a]">
            <span className="truncate font-mono">SHA-256: {plugin.sha256}</span>
            <button
              type="button"
              onClick={() => onCopy(`detail-sha:${plugin.id}`, plugin.sha256)}
              className="inline-flex shrink-0 items-center gap-1 font-medium text-[#141416] hover:opacity-70"
            >
              {copiedSha ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
              <span>{copiedSha ? t("Copied", "已复制") : t("Copy", "复制")}</span>
            </button>
          </div>
        </div>
      </div>

      {/* 底部极简提示条（对应截图三底栏） */}
      <div className="flex shrink-0 items-center justify-between gap-3 border-t border-black/[0.06] bg-[#fafafa] px-6 py-3 text-[11.5px] text-[#8e8e94]">
        <span className="truncate">
          {t(
            "Extensions run locally with explicit manifest permissions and verifiable SHA-256 checksums.",
            "插件运行于你的本地运行时，仅获得声明权限并提供可核验的 SHA-256 校验和。",
          )}
        </span>
        <button
          type="button"
          onClick={onClose}
          className="shrink-0 font-medium text-[#141416] transition hover:opacity-70"
        >
          {t("Close", "关闭")}
        </button>
      </div>
    </div>
  )
}

export function ExtensionsPage({
  onNavigate,
}: {
  onNavigate: (page: "home" | "docs" | "extensions" | "account", hash?: string) => void
}) {
  const { locale, t } = useLocale()
  const isMobile = useIsMobile(768)

  const [catalog, setCatalog] = useState<PluginIndex | null>(null)
  const [examples, setExamples] = useState<PluginIndex | null>(null)
  const [category, setCategory] = useState<string>("ALL")
  const [runtimeFilter, setRuntimeFilter] = useState<string>("ALL")
  const [query, setQuery] = useState("")
  const [quickUrl, setQuickUrl] = useState("")
  const [selected, setSelected] = useState<HostedPlugin | null>(null)
  const [copiedKey, setCopiedKey] = useState<string | null>(null)

  useEffect(() => {
    void Promise.all([fetchPluginIndex(), fetchPluginExamples()]).then(([officialRes, exampleRes]) => {
      setCatalog(officialRes.data)
      setExamples(exampleRes.data)
    })
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSelected(null)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore
    }
    setCopiedKey(key)
    window.setTimeout(() => setCopiedKey((cur) => (cur === key ? null : cur)), 1700)
  }

  const officialPlugins = catalog?.plugins ?? []
  const examplePlugins = examples?.plugins ?? []
  const allPlugins = useMemo(
    () => [
      ...officialPlugins,
      ...examplePlugins.map((p) => ({ ...p, category: p.category || "开发示例" })),
    ],
    [officialPlugins, examplePlugins],
  )

  const spotlightPlugins = useMemo(
    () =>
      [...officialPlugins]
        .sort(
          (a, b) =>
            new Date(b.updatedAt ?? 0).getTime() - new Date(a.updatedAt ?? 0).getTime(),
        )
        .slice(0, 3),
    [officialPlugins],
  )

  const categoryList = useMemo(() => {
    const ordered: string[] = []
    for (const p of allPlugins) {
      const cat = p.category || "其他"
      if (!ordered.includes(cat)) ordered.push(cat)
    }
    return ["ALL", ...ordered]
  }, [allPlugins])

  const filteredPlugins = useMemo(() => {
    const q = query.trim().toLowerCase()
    return allPlugins.filter((p) => {
      const cat = p.category || "其他"
      if (category !== "ALL" && cat !== category) return false
      if (runtimeFilter !== "ALL" && p.runtime !== runtimeFilter) return false
      if (!q) return true
      return [
        p.id,
        p.name,
        p.summary ?? "",
        p.description ?? "",
        p.author ?? "",
        cat,
        ...(p.tags ?? []),
        ...(p.tools ?? []),
      ]
        .join(" ")
        .toLowerCase()
        .includes(q)
    })
  }, [allPlugins, category, runtimeFilter, query])

  const groupedSections = useMemo(() => {
    const map = new Map<string, HostedPlugin[]>()
    for (const p of filteredPlugins) {
      const cat = p.category || "其他"
      const arr = map.get(cat) ?? []
      arr.push(p)
      map.set(cat, arr)
    }
    return Array.from(map.entries())
  }, [filteredPlugins])

  return (
    <div className="min-h-screen overscroll-none bg-[#f4f4f4] pb-24 pt-[86px] text-[#1a1a1a] md:pt-[100px]">
      <div className="w-full px-5 md:px-9 lg:px-10 xl:px-[74px]">
        {/* ── 顶部 3 列最近上新展台（桌面/平板显示，手机等窄屏隐藏） ── */}
        <section className="mb-7 hidden md:block">
          <div className="mb-3 flex items-baseline justify-between">
            <div className="flex items-baseline gap-2">
              <h1 className="text-[16px] font-semibold tracking-[-0.015em] text-[#141416]">
                {t("New Arrivals", "最近上新")}
              </h1>
              <span className="text-[12px] text-[#8e8e94]">
                {t("Latest published .vtlx extensions", "最新上架与更新的 .vtlx 扩展")}
              </span>
            </div>
            <button
              type="button"
              onClick={() => onNavigate("docs")}
              className="inline-flex items-center gap-0.5 text-[12px] font-medium text-[#71717a] transition hover:text-[#141416]"
            >
              <span>{t("Build an extension", "开发扩展指南")}</span>
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          </div>

          <div className="grid grid-cols-1 gap-3.5 md:grid-cols-3">
            {spotlightPlugins.map((plugin) => {
              const visual = getPluginVisual(plugin)
              const Icon = visual.icon
              const copied = copiedKey === `spot:${plugin.id}`
              return (
                <motion.div
                  key={plugin.id}
                  whileHover={{ y: -2 }}
                  transition={{ duration: 0.2, ease: EASE_GALLERY }}
                  onClick={() => setSelected(plugin)}
                  role="button"
                  tabIndex={0}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault()
                      setSelected(plugin)
                    }
                  }}
                  className="group relative flex cursor-pointer flex-col justify-between overflow-hidden rounded-[18px] border border-black/[0.06] bg-white p-5 text-left shadow-[0_8px_24px_-16px_rgba(24,24,27,0.12)] transition hover:border-black/[0.14]"
                >
                  <div
                    className="pointer-events-none absolute -right-8 -top-8 h-32 w-32 rounded-full opacity-55 blur-2xl"
                    style={{ backgroundColor: visual.tint }}
                  />
                  <div className="relative flex items-start justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-3">
                      <span
                        className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[13px] text-white shadow-xs"
                        style={{ backgroundColor: visual.bg }}
                      >
                        <Icon className="h-5 w-5" strokeWidth={1.9} />
                      </span>
                      <div className="min-w-0">
                        <span className="text-[11px] font-medium text-[#8e8e94]">
                          {plugin.category || runtimeLabel(plugin.runtime, locale)}
                        </span>
                        <h2 className="truncate text-[16px] font-semibold tracking-[-0.015em] text-[#141416]">
                          {plugin.name}
                        </h2>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        void copyText(`spot:${plugin.id}`, plugin.installUrl)
                      }}
                      className={`inline-flex h-7.5 shrink-0 items-center gap-1 rounded-full border px-3 text-[11.5px] font-medium transition ${
                        copied
                          ? "border-emerald-500/30 bg-emerald-50 text-emerald-700"
                          : "border-black/[0.09] bg-white text-[#141416] hover:border-black/25"
                      }`}
                    >
                      {copied ? <Check className="h-3 w-3" /> : <Download className="h-3 w-3" />}
                      <span>{copied ? t("Copied", "已复制") : t("Install", "安装")}</span>
                    </button>
                  </div>

                  <p className="relative mt-3.5 line-clamp-2 text-[12.5px] leading-[1.65] text-[#52525b]">
                    {plugin.summary || plugin.description}
                  </p>

                  <div className="relative mt-4 flex items-center justify-between text-[11px] text-[#8e8e94]">
                    <span className="font-mono">
                      v{plugin.version} · {formatBytes(plugin.bytes)}
                    </span>
                    <span className="inline-flex items-center gap-0.5 font-medium text-[#52525b] transition group-hover:text-[#141416]">
                      <span>{t("Details", "查看详情")}</span>
                      <ChevronRight className="h-3 w-3" />
                    </span>
                  </div>
                </motion.div>
              )
            })}
          </div>
        </section>

        {/* ── 极简一行分类标签 + 搜索筛选栏（直接铺在 #f4f4f4 画布上，完全匹配截图二） ── */}
        <section className="mb-6 flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <div className="no-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
            {categoryList.map((cat) => {
              const active = category === cat
              const count =
                cat === "ALL"
                  ? allPlugins.length
                  : allPlugins.filter((p) => (p.category || "其他") === cat).length
              return (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory(cat)}
                  className={`relative inline-flex shrink-0 items-center gap-1.5 rounded-[9px] px-3 py-1.5 text-[12.5px] font-medium transition-colors ${
                    active ? "text-[#141416]" : "text-[#71717a] hover:bg-black/[0.04] hover:text-[#141416]"
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId="ext-category-pill"
                      transition={{ type: "spring", stiffness: 440, damping: 34 }}
                      className="absolute inset-0 rounded-[9px] border border-black/[0.08] bg-white shadow-xs"
                    />
                  )}
                  <span className="relative z-10">{cat === "ALL" ? t("All", "全部") : cat}</span>
                  <span className="relative z-10 font-mono text-[11px] text-[#9a9aa0]">{count}</span>
                </button>
              )
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <PrismSelect
              value={runtimeFilter}
              onChange={setRuntimeFilter}
              prefixLabel={t("Runtime:", "运行时")}
              ariaLabel={t("Filter by runtime", "按运行时筛选")}
              options={[
                { value: "ALL", label: t("All", "全部") },
                { value: "sidecar-http", label: "Sidecar HTTP", dotColor: "#7c3aed" },
                { value: "mcp", label: "MCP", dotColor: "#e85d2a" },
                { value: "js", label: "JS", dotColor: "#1f7a4c" },
              ]}
            />

            <label className="flex h-8.5 min-w-[190px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[220px] sm:flex-none">
              <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t("Search plugins...", "搜索插件...")}
                className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
              />
              {query && (
                <button
                  type="button"
                  onClick={() => setQuery("")}
                  className="ml-1 text-[#9a9aa0] hover:text-[#141416]"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </label>
          </div>
        </section>

        {/* ── 按分类分组的 4 列紧凑网格（完全匹配截图二） ── */}
        {groupedSections.length === 0 ? (
          <div className="rounded-[16px] border border-black/[0.06] bg-white py-14 text-center text-[13px] text-[#8e8e94]">
            {t("No matching extensions found.", "未找到匹配的扩展。")}
          </div>
        ) : (
          <div className="space-y-8">
            {groupedSections.map(([sectionTitle, items]) => (
              <section key={sectionTitle}>
                <div className="mb-3 flex items-center justify-between">
                  <div className="flex items-baseline gap-2">
                    <h2 className="text-[14px] font-semibold text-[#141416]">{sectionTitle}</h2>
                    <span className="font-mono text-[12px] text-[#9a9aa0]">{items.length}</span>
                  </div>
                  {category === "ALL" && (
                    <button
                      type="button"
                      onClick={() => setCategory(sectionTitle)}
                      className="inline-flex items-center gap-0.5 text-[12px] text-[#8e8e94] transition hover:text-[#141416]"
                    >
                      <span>{t("View all", "查看全部")}</span>
                      <ChevronRight className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  <AnimatePresence mode="popLayout">
                    {items.map((plugin) => (
                      <CompactPluginCard
                        key={plugin.id}
                        plugin={plugin}
                        copiedKey={copiedKey}
                        onCopyUrl={(p) => void copyText(`url:${p.id}`, p.installUrl)}
                        onOpen={(p) => setSelected(p)}
                      />
                    ))}
                  </AnimatePresence>
                </div>
              </section>
            ))}
          </div>
        )}
      </div>

      {/* ── 底部极简快速定位 / 安装栏（匹配截图二底栏） ── */}
      <div className="fixed inset-x-0 bottom-0 z-30 border-t border-black/[0.06] bg-[#f4f4f4]/90 backdrop-blur-md">
        <div className="flex w-full items-center gap-3 px-5 py-2.5 md:px-9 lg:px-10 xl:px-[74px]">
          <span className="hidden shrink-0 text-[12px] font-medium text-[#71717a] sm:inline">
            {t("Have a .vtlx URL?", "已有想装的？")}
          </span>
          <div className="flex h-9 flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] focus-within:border-black/25">
            <Terminal className="mr-2 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
            <input
              value={quickUrl}
              onChange={(e) => setQuickUrl(e.target.value)}
              placeholder={t(
                "Paste a .vtlx URL or plugin id to copy for Vantaloom Settings -> Plugins...",
                "输入插件 ID 或 .vtlx 地址，一键定位或复制给 Vantaloom 客户端安装",
              )}
              className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
            />
          </div>
          <button
            type="button"
            onClick={() => {
              const val = quickUrl.trim()
              if (!val) {
                void copyText("quick-bar", `${window.location.origin}/api/plugins`)
                return
              }
              const match = allPlugins.find(
                (p) =>
                  p.id.toLowerCase() === val.toLowerCase() ||
                  p.name.toLowerCase().includes(val.toLowerCase()),
              )
              if (match) {
                setSelected(match)
              } else {
                void copyText("quick-bar", val)
              }
            }}
            className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-[10px] bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            {copiedKey === "quick-bar" ? (
              <>
                <Check className="h-3.5 w-3.5 text-emerald-400" />
                <span>{t("Copied", "已复制")}</span>
              </>
            ) : (
              <span>{quickUrl.trim() ? t("Open", "打开") : t("Copy Feed", "复制目录")}</span>
            )}
          </button>
        </div>
      </div>

      {/* ── 桌面居中弹窗 / 手机底部抽屉（匹配截图三） ── */}
      <AnimatePresence>
        {selected && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setSelected(null)}
            className={`fixed inset-0 z-50 flex overscroll-none bg-black/35 backdrop-blur-xs ${
              isMobile ? "items-end justify-center p-0" : "items-center justify-center p-6"
            }`}
          >
            <motion.div
              initial={isMobile ? { y: "100%" } : { opacity: 0, scale: 0.96, y: 12 }}
              animate={isMobile ? { y: 0 } : { opacity: 1, scale: 1, y: 0 }}
              exit={isMobile ? { y: "100%" } : { opacity: 0, scale: 0.96, y: 10 }}
              transition={{ duration: 0.24, ease: EASE_GALLERY }}
              onClick={(e) => e.stopPropagation()}
              className={
                isMobile
                  ? "w-full overflow-hidden rounded-t-[24px] bg-white shadow-2xl"
                  : "w-full max-w-[720px] overflow-hidden rounded-[20px] border border-black/[0.08] bg-white shadow-[0_32px_90px_-24px_rgba(24,24,27,0.38)]"
              }
            >
              {isMobile && (
                <div className="flex justify-center bg-white pt-2.5 pb-1">
                  <span className="h-1 w-10 rounded-full bg-black/15" />
                </div>
              )}
              <PluginDetailSheet
                plugin={selected}
                copiedKey={copiedKey}
                onCopy={(k, text) => void copyText(k, text)}
                onClose={() => setSelected(null)}
              />
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
