import { useState } from "react"
import { currentPlatform } from "../../lib/releasePlatform"
import { motion } from "motion/react"
import {
  AlertTriangle,
  Box,
  Check,
  Copy,
  Cpu,
  Download,
  ExternalLink,
  GitBranch,
  Layers,
  MessageSquare,
  Monitor,
  Network,
  Plug,
  ShieldCheck,
  Sliders,
  Sparkles,
  X,
  type LucideIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { useLocale } from "../../i18n/LocaleContext"
import {
  formatBytes,
  formatRelativeTime,
  permissionLabel,
  runtimeLabel,
} from "../../lib/hubApi"

import type { MarketPluginItem } from "../../data/pluginPreviews"
import { PrismSelect } from "../prism/PrismPrimitives"

export interface PluginVisual {
  bg: string
  tint: string
  accentText: string
  icon: LucideIcon
}

export function getPluginVisual(plugin: MarketPluginItem): PluginVisual {
  if (plugin.id === "official.vmh") {
    return { bg: "#e85d2a", tint: "#fff4ef", accentText: "text-[#e85d2a]", icon: Sparkles }
  }
  if (plugin.id === "official.community") {
    return { bg: "#1c57e8", tint: "#eff6ff", accentText: "text-[#1c57e8]", icon: MessageSquare }
  }
  if (plugin.id === "official.desktop-shell" || plugin.id === "official.system-tray" || plugin.id === "dev.vantaloom.desktop-use") {
    return { bg: "#1e6b45", tint: "#ecfdf5", accentText: "text-[#1e6b45]", icon: Monitor }
  }
  if (plugin.id.startsWith("official.acp-")) {
    return { bg: "#141416", tint: "#f3f4f6", accentText: "text-[#141416]", icon: Cpu }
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
  if (plugin.runtime === "sidecar-http" || plugin.runtime === "sidecar-stdio" || plugin.runtime === "cordis") {
    return { bg: "#7c3aed", tint: "#f5f3ff", accentText: "text-[#7c3aed]", icon: Cpu }
  }
  if (plugin.canvasNodes && plugin.canvasNodes.length > 0) {
    return { bg: "#d97706", tint: "#fffbeb", accentText: "text-[#b45309]", icon: Layers }
  }
  return { bg: "#27272a", tint: "#f4f4f5", accentText: "text-[#3f3f46]", icon: Box }
}

export function CompactPluginCard({
  plugin,
  onOpen,
}: {
  plugin: MarketPluginItem
  onOpen: (plugin: MarketPluginItem) => void
}) {
  const { locale, t } = useLocale()
  const visual = getPluginVisual(plugin)
  const Icon = visual.icon
  const perms = plugin.permissions ?? []
  const licenseBadge = plugin.license ? plugin.license.replace("-or-later", "") : ""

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
                  {plugin.author || t("Unknown publisher", "未注明发布者")}
                </span>
              </p>
            </div>
          </div>

          {plugin.preview && (
            <span className="shrink-0 rounded-full bg-amber-50 px-2.5 py-1 text-xs font-medium text-amber-800">
              {t("Coming soon", "待发布")}
            </span>
          )}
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
          {plugin.runtime ? runtimeLabel(plugin.runtime, locale) : t("Details", "查看详情")}
        </span>
        <span className="font-mono">v{plugin.version}</span>
        {!!plugin.bytes && <span>{formatBytes(plugin.bytes)}</span>}
        {licenseBadge && <span className="rounded bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-xs font-medium text-[#52525b]">
          {licenseBadge}
        </span>}
        {perms.length === 0 ? (
          <span className="ml-auto rounded-[5px] bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700">
            {t("No permissions listed", "未声明权限")}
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

export function PluginDetailSheet({
  plugin,
  copiedKey,
  onCopy,
  onClose,
}: {
  plugin: MarketPluginItem
  copiedKey: string | null
  onCopy: (key: string, text: string) => void
  onClose: () => void
}) {
  const { locale, t } = useLocale()
  const visual = getPluginVisual(plugin)
  const Icon = visual.icon
  const perms = plugin.permissions ?? []
  const [platform, setPlatform] = useState(currentPlatform)
  const assets = plugin.platformAssets ?? {}
  const platforms = Object.keys(assets)
  const url = plugin.error || plugin.preview ? undefined : platforms.length ? assets[platform] : plugin.installUrl
  const sha = platforms.length ? plugin.platformSha256?.[platform] : plugin.sha256
  const copiedUrl = copiedKey === `detail-url:${plugin.id}:${platform}`
  const copiedSha = copiedKey === `detail-sha:${plugin.id}:${platform}`
  const repoHref = plugin.repositoryUrl?.replace(/\.git$/, "") || plugin.homepage

  const capGroups: { label: string; items: string[]; mono?: boolean }[] = [
    { label: t("Tools", "工具"), items: plugin.tools ?? [], mono: true },
    { label: t("Views", "视图"), items: plugin.views ?? [] },
    { label: t("Canvas Nodes", "画布节点"), items: plugin.canvasNodes ?? [] },
    { label: t("Slash Commands", "斜杠命令"), items: plugin.slashCommands ?? [], mono: true },
    { label: t("Agent Presets", "专家预设"), items: plugin.agentPresets ?? [] },
    { label: t("Contributes", "扩展贡献"), items: plugin.contributes ?? [], mono: true },
  ].filter((g) => g.items.length > 0)

  return (
    <div className="flex max-h-[86vh] flex-col overflow-hidden bg-white">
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
              {plugin.author || t("Unknown publisher", "未注明发布者")} · <span className="font-mono">{plugin.id}</span>
              {plugin.source ? ` · ${plugin.source}` : ""}
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {plugin.preview && <span className="text-sm font-medium text-amber-800">{t("Coming soon", "待发布")}</span>}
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

        {!plugin.preview && <div className="mt-4 grid grid-cols-2 gap-3 rounded-xl bg-[#f7f7f8] px-4 py-3 sm:grid-cols-4">
          <div>
            {repoHref?.startsWith("https://github.com/") ? (
              <a href={`${repoHref.replace(/\.git$/, "")}/releases${plugin.releaseTag ? "/tag/" + encodeURIComponent(plugin.releaseTag) : ""}`} target="_blank" rel="noreferrer" className="text-[11px] underline">{plugin.releaseTag || t("Version history", "版本历史")}</a>
            ) : <p className="text-[11px] text-[#8e8e94]">{t("Version", "版本")}</p>}
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">v{plugin.version}</p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Runtime", "运行时")}</p>
            <p className="mt-0.5 text-[13px] font-semibold text-[#141416]">
              {runtimeLabel(plugin.runtime, locale)}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("License", "开源协议")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {plugin.license || "—"}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[#8e8e94]">{t("Min Host", "最低宿主")}</p>
            <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
              {plugin.minHostVersion ? `>= ${plugin.minHostVersion}` : "—"}
            </p>
          </div>
        </div>}

        <div className="mt-3.5 flex flex-wrap items-center gap-2">
          {url && (
            <a
              href={url}
              download={plugin.file}
              className="inline-flex items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#fafafa] px-2.5 py-1 text-[11.5px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:bg-white"
            >
              <Download className="h-3 w-3" />
              <span>{plugin.file || `${plugin.id}.vtlx`}</span>
            </a>
          )}
          {!plugin.preview && repoHref && (
            <a
              href={repoHref}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#fafafa] px-2.5 py-1 text-[11.5px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:bg-white"
            >
              <GitBranch className="h-3 w-3" />
              <span>{t("Source Repository", "源码仓库")}</span>
              <ExternalLink className="h-3 w-3" />
            </a>
          )}
          {plugin.preview && <span className="text-xs text-zinc-500">{t("Planned for", "计划支持")}</span>}
          {plugin.platforms?.map((os) => (
            <span
              key={os}
              className="rounded-[8px] border border-black/[0.06] bg-[#fafafa] px-2 py-1 font-mono text-[11px] text-[#52525b]"
            >
              {os}
            </span>
          ))}
          {plugin.updatedAt && (
            <span className="ml-auto text-[11px] text-[#8e8e94]">
              {formatRelativeTime(plugin.updatedAt, locale)}
            </span>
          )}
        </div>

        <div className="mt-5 space-y-4 border-t border-black/[0.06] pt-5">
          {plugin.preview ? (
            <p className="text-sm text-zinc-600">
              {t("This plugin is listed in the official registry. Its installer is pending release.", "官方目录已收录这个插件，安装包还没发布。")}
            </p>
          ) : !plugin.error && (
            <div>
              <h3 className="mb-2 text-sm font-semibold">{t("Installation", "如何安装")}</h3>
              <p className="mb-3 text-sm text-zinc-600">
                {t("Open Customization & extensions → Plugin market, sync and search by name.", "打开「定制与扩展 → 插件市场」，点「同步」，搜索插件名后安装。")}
              </p>
              {platforms.length > 0 && (
                <PrismSelect
                  ariaLabel={t("Platform", "平台")}
                  value={platform}
                  options={[
                    ...(!platforms.includes(platform) ? [{ value: platform, label: t("Choose platform", "选择平台") }] : []),
                    ...platforms.map(key => ({ value: key, label: key })),
                  ]}
                  onChange={setPlatform}
                />
              )}
              {url ? (
                <div className="mt-3 flex items-center justify-between gap-2 rounded-xl bg-zinc-50 px-3 py-2 font-mono text-xs">
                  <span className="truncate">{url}</span>
                  <button
                    type="button"
                    disabled={!url}
                    onClick={() => url && onCopy(`detail-url:${plugin.id}:${platform}`, url)}
                    className="inline-flex shrink-0 items-center gap-1 rounded-md bg-white px-2.5 py-1 text-xs font-medium text-[#141416] shadow-xs ring-1 ring-black/[0.08] transition hover:bg-[#fafafa]"
                  >
                    {copiedUrl ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedUrl ? t("Copied", "已复制") : t("Copy", "复制")}</span>
                  </button>
                </div>
              ) : (
                <p className="mt-3 text-sm text-zinc-600">
                  {t("No download for this platform.", "当前平台暂无安装包。")}
                </p>
              )}
            </div>
          )}

          <div>
            <h3 className="mb-2 text-[13.5px] font-semibold text-[#141416]">
              {t("Permissions", "声明权限")}
            </h3>
            {perms.length === 0 ? (
              <p className="inline-flex items-center gap-1.5 rounded-[9px] bg-emerald-50 px-3 py-1.5 text-[12px] font-medium text-emerald-800">
                <ShieldCheck className="h-3.5 w-3.5" />
                <span>{t("No extra permissions listed.", "未声明额外权限。")}</span>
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
                  </div>
                </div>
              ))}
            </div>
          )}

          {url && sha && (
            <div className="flex items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-[#fafafa] px-3 py-2 text-[11px] text-[#71717a]">
              <span className="truncate font-mono">SHA-256: {sha}</span>
              <button
                type="button"
                onClick={() => onCopy(`detail-sha:${plugin.id}:${platform}`, sha)}
                className="inline-flex shrink-0 items-center gap-1 font-medium text-[#141416] hover:opacity-70"
              >
                {copiedSha ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                <span>{copiedSha ? t("Copied", "已复制") : t("Copy", "复制")}</span>
              </button>
            </div>
          )}
        </div>
      </div>

      <div className="flex shrink-0 items-center justify-between gap-3 border-t border-black/[0.06] bg-[#fafafa] px-6 py-3 text-[11.5px] text-[#8e8e94]">
        <span className="truncate">
          {plugin.license}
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
