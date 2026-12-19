import { useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Check,
  ChevronRight,
  Search,
  Terminal,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import { PrismSelect } from "../components/prism/PrismPrimitives"
import {
  CompactPluginCard,
  PluginDetailSheet,
} from "../components/extensions/PluginMarketCards"
import { marketCatalog, type MarketPluginItem } from "../data/pluginPreviews"
import { useLocale } from "../i18n/LocaleContext"
import {
  fetchPluginExamples,
  fetchPluginIndex,
  runtimeLabel,
  type PluginIndex,
} from "../lib/hubApi"

export function ExtensionsPage({
  onNavigate,
}: {
  onNavigate: (page: "home" | "docs" | "extensions" | "account", hash?: string) => void
}) {
  const { locale, t } = useLocale()

  const [notice, setNotice] = useState("")
  const [unavailable, setUnavailable] = useState(false)
  const [catalog, setCatalog] = useState<PluginIndex | null>(null)
  const [examples, setExamples] = useState<PluginIndex | null>(null)
  const [category, setCategory] = useState<string>("ALL")
  const [runtimeFilter, setRuntimeFilter] = useState<string>("ALL")
  const [query, setQuery] = useState("")
  const [quickUrl, setQuickUrl] = useState("")
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [copiedKey, setCopiedKey] = useState<string | null>(null)

  useEffect(() => {
    void Promise.all([fetchPluginIndex(), fetchPluginExamples()]).then(([officialRes, exampleRes]) => {
      setUnavailable(!officialRes.live)
      setCatalog(officialRes.data)
      setExamples(exampleRes.data)
    })
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSelectedId(null)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      setNotice(t("Copy failed. Check clipboard access.", "复制失败，请检查剪贴板权限。"))
      return
    }
    setNotice("")
    setCopiedKey(key)
    window.setTimeout(() => setCopiedKey((cur) => (cur === key ? null : cur)), 1700)
  }

  const allPlugins = useMemo<MarketPluginItem[]>(() => [
    ...marketCatalog(catalog?.plugins ?? [], locale),
    ...(examples?.plugins ?? []).map(p => ({ ...p, category: p.category || t("Examples", "开发示例") })),
  ], [catalog, examples, locale, t])

  useEffect(() => {
    setCategory("ALL")
    setSelectedId(null)
  }, [locale])

  const selected = allPlugins.find(plugin => plugin.id === selectedId)
  const runtimes = Array.from(new Set(allPlugins.flatMap(p => p.runtime ? [p.runtime] : [])))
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
    const map = new Map<string, MarketPluginItem[]>()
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
        <section className="mb-7 flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">{t("Plugin market", "插件市场")}</h1>
            <p className="mt-2 text-sm text-zinc-600" role={unavailable ? "alert" : "status"}>
              {unavailable
                ? t("Couldn’t load the live registry. Previews are still available.", "插件列表加载失败，仍可查看预告。")
                : !catalog ? t("Checking releases…", "正在查询已发布的插件…")
                : allPlugins.every(plugin => plugin.preview || plugin.error)
                  ? t("No releases yet. Explore upcoming plugins and their permissions.", "还没有已发布的安装包，可以先看看每个插件的用途和权限。")
                  : t("Open a plugin to see supported platforms and permissions.", "点开插件查看支持的系统和需要的权限。")}
            </p>
          </div>
          <div className="flex items-center gap-4 text-sm">
            <button type="button" onClick={() => onNavigate("docs", "ext-registry-contribute")}>{t("Contribute", "提交插件")}</button>
            <button type="button" className="rounded-full bg-zinc-900 px-5 py-2.5 text-white" onClick={() => onNavigate("docs", "ext-user-install")}>
              {t("How to install", "怎么安装插件？")}
            </button>
          </div>
        </section>

        {/* ── 分类标签 + 搜索筛选栏 ── */}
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
            {runtimes.length > 0 && <PrismSelect
              value={runtimeFilter}
              onChange={setRuntimeFilter}
              prefixLabel={t("Runtime", "运行时")}
              ariaLabel={t("Filter by runtime", "按运行时筛选")}
              options={[
                { value: "ALL", label: t("All", "全部") },
                ...runtimes.map(value => ({ value, label: runtimeLabel(value, locale) })),
              ]}
            />}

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

        {/* ── 4 列紧凑网格 ── */}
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
                        onOpen={(p) => setSelectedId(p.id)}
                      />
                    ))}
                  </AnimatePresence>
                </div>
              </section>
            ))}
          </div>
        )}
      </div>

      {/* ── 底部快速定位与源目录复制栏 ── */}
      <div className="fixed inset-x-0 bottom-0 z-30 border-t border-black/[0.06] bg-[#f4f4f4]/90 backdrop-blur-md">
        <div className="flex w-full items-center gap-3 px-5 py-2.5 md:px-9 lg:px-10 xl:px-[74px]">
          <span className="hidden shrink-0 text-[12px] font-medium text-[#71717a] sm:inline">
            {t("Quick locate or registry feed:", "快速定位或市场源地址：")}
          </span>
          <div className="flex h-9 flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] focus-within:border-black/25">
            <Terminal className="mr-2 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
            <input
              value={quickUrl}
              onChange={(e) => { setQuickUrl(e.target.value); setNotice(""); setCopiedKey(null) }}
              placeholder={t(
                "Enter a plugin ID (e.g. official.vmh) or .vtlx URL...",
                "输入插件 ID（如 official.vmh）或 .vtlx 地址一键定位",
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
                  p.installUrl === val || Object.values(p.platformAssets ?? {}).includes(val) ||
                  p.name.toLowerCase().includes(val.toLowerCase()),
              )
              if (match) {
                setSelectedId(match.id)
              } else {
                setNotice(t("No matching plugin.", "没有找到对应的插件。"))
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
              <span>{quickUrl.trim() ? t("Open", "打开") : t("Copy Feed", "复制源地址")}</span>
            )}
          </button>
        </div>
      </div>

      {notice && (
        <button role="alert" className="fixed bottom-20 left-1/2 z-60 -translate-x-1/2 rounded-lg bg-zinc-900 px-4 py-2 text-sm text-white" onClick={() => setNotice("")}>{notice}</button>
      )}
      <AnimatePresence>
        {selected && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setSelectedId(null)}
            className="fixed inset-0 z-50 flex items-center justify-center overscroll-none bg-black/35 p-6 backdrop-blur-xs"
          >
            <motion.div
              role="dialog"
              aria-modal="true"
              aria-label={selected.name}
              initial={{ opacity: 0, scale: 0.96, y: 12 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.96, y: 10 }}
              transition={{ duration: 0.24, ease: EASE_GALLERY }}
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-[720px] overflow-hidden rounded-2xl border border-black/[0.08] bg-white shadow-2xl"
            >
              <PluginDetailSheet
                key={selected.id}
                plugin={selected}
                copiedKey={copiedKey}
                onCopy={(k, text) => void copyText(k, text)}
                onClose={() => setSelectedId(null)}
              />
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
