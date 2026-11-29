import { useEffect, useId, useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  ArrowLeft,
  ArrowRight,
  BookOpen,
  Check,
  ChevronRight,
  Copy,
  FileCode2,
  Info,
  Menu,
  Puzzle,
  Search,
  ShieldAlert,
  Sparkles,
  Terminal,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../components/motion/BlurRevealText"
import {
  DocAgentPromptCard,
  DocFigure,
  DocLinkCards,
  DocPlatformDownloadWidget,
  DocSteps,
  RichInlineText,
  pickText,
  type BiText,
} from "../components/docs/DocWidgets"
import { CORE_DOCS_ARTICLES } from "../data/docsCore"
import { EXTENSION_DOCS_ARTICLES } from "../data/docsExtensions"
import type { DocArticle, DocSection } from "../data/docsTypes"
import { useLocale } from "../i18n/LocaleContext"

const DOCS_ARTICLES: DocArticle[] = [...CORE_DOCS_ARTICLES, ...EXTENSION_DOCS_ARTICLES]

function CopyCodeButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  const { t } = useLocale()
  return (
    <button
      type="button"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text)
        } catch {
          // ignore
        }
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1600)
      }}
      className="inline-flex items-center gap-1.5 rounded-full bg-white/10 px-2.5 py-1 text-[11px] font-medium text-white/80 transition hover:bg-white/18 hover:text-white"
    >
      {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
      <span>{copied ? t("Copied", "已复制") : t("Copy", "复制")}</span>
    </button>
  )
}

function DocCodeBlock({ code }: { code: NonNullable<DocSection["code"]> }) {
  const [tabIdx, setTabIdx] = useState(0)
  const tabGroupId = useId()
  const { locale } = useLocale()
  const activeText = code.tabs ? code.tabs[tabIdx]?.code ?? "" : code.content ?? ""

  return (
    <div className="my-5 overflow-hidden rounded-[14px] border border-black/[0.08] bg-[#141519] text-white shadow-[0_12px_28px_-14px_rgba(0,0,0,0.35)]">
      <div className="flex items-center justify-between gap-2 border-b border-white/[0.08] px-3.5 py-2.5 sm:px-4">
        {code.tabs ? (
          <div className="no-scrollbar flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
            {code.tabs.map((tab, i) => {
              const active = i === tabIdx
              return (
                <button
                  key={tab.label.en}
                  type="button"
                  onClick={() => setTabIdx(i)}
                  className={`relative shrink-0 whitespace-nowrap rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors ${
                    active ? "text-[#141416]" : "text-white/60 hover:text-white"
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId={`doc-code-pill-${tabGroupId}`}
                      transition={{ type: "spring", stiffness: 420, damping: 34 }}
                      className="absolute inset-0 rounded-full bg-white"
                    />
                  )}
                  <span className="relative z-10">{pickText(tab.label, locale)}</span>
                </button>
              )
            })}
          </div>
        ) : (
          <span className="inline-flex min-w-0 items-center gap-1.5 truncate font-mono text-[11.5px] text-white/65">
            <Terminal className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">{pickText(code.title, locale)}</span>
          </span>
        )}
        <div className="shrink-0">
          <CopyCodeButton text={activeText} />
        </div>
      </div>
      <AnimatePresence mode="wait" initial={false}>
        <motion.pre
          key={tabIdx}
          initial={{ opacity: 0, y: 3 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -3 }}
          transition={{ duration: 0.16, ease: EASE_GALLERY }}
          className="overflow-x-auto p-4 font-mono text-[12.5px] leading-[1.68] text-[#e4e4e7]"
        >
          <code>{activeText}</code>
        </motion.pre>
      </AnimatePresence>
    </div>
  )
}

export function DocsPage({
  onNavigate,
}: {
  onNavigate: (page: "home" | "docs" | "extensions" | "account", hash?: string) => void
}) {
  const { locale, t } = useLocale()
  const [activeSlug, setActiveSlug] = useState(DOCS_ARTICLES[0]!.slug)
  const [activeHeading, setActiveHeading] = useState(DOCS_ARTICLES[0]!.sections[0]!.id)
  const [expandedSections, setExpandedSections] = useState<Record<string, boolean>>({
    "connect-model": true,
    "headless-enroll": true,
  })
  const [searchOpen, setSearchOpen] = useState(false)
  const [query, setQuery] = useState("")
  const [copiedMd, setCopiedMd] = useState(false)
  const [mobileNavOpen, setMobileNavOpen] = useState(false)

  const currentIdx = DOCS_ARTICLES.findIndex((a) => a.slug === activeSlug)
  const article = DOCS_ARTICLES[currentIdx] ?? DOCS_ARTICLES[0]!
  const prevArticle = currentIdx > 0 ? DOCS_ARTICLES[currentIdx - 1] : null
  const nextArticle =
    currentIdx < DOCS_ARTICLES.length - 1 ? DOCS_ARTICLES[currentIdx + 1] : null

  const categories = useMemo(() => {
    const map = new Map<string, { label: BiText; docs: DocArticle[] }>()
    for (const doc of DOCS_ARTICLES) {
      const key = doc.category.en
      const bucket = map.get(key) ?? { label: doc.category, docs: [] }
      bucket.docs.push(doc)
      map.set(key, bucket)
    }
    return Array.from(map.values())
  }, [])

  const searchResults = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return DOCS_ARTICLES
    return DOCS_ARTICLES.filter((a) => {
      const hay = [
        a.title.en,
        a.title.zh,
        a.description.en,
        a.description.zh,
        a.category.en,
        a.category.zh,
        ...a.sections.flatMap((s) => [
          s.heading.en,
          s.heading.zh,
          ...s.paragraphs.flatMap((p) => [p.en, p.zh]),
          ...(s.subSections?.flatMap((sub) => [
            sub.heading.en,
            sub.heading.zh,
            ...sub.paragraphs.flatMap((p) => [p.en, p.zh]),
          ]) ?? []),
          ...(s.steps?.flatMap((st) => [st.title.en, st.title.zh, st.detail.en, st.detail.zh]) ?? []),
          ...(s.agentPrompts?.flatMap((ap) => [ap.title.en, ap.title.zh, ap.prompt.en, ap.prompt.zh]) ?? []),
        ]),
      ]
        .join(" ")
        .toLowerCase()
      return hay.includes(q)
    })
  }, [query])

  useEffect(() => {
    setActiveHeading(article.sections[0]?.id ?? "")
    window.scrollTo({ top: 0 })
  }, [article.slug])

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        setSearchOpen((v) => !v)
      }
      if (e.key === "Escape") {
        setSearchOpen(false)
        setMobileNavOpen(false)
      }
    }
    window.addEventListener("keydown", onKeyDown)
    return () => window.removeEventListener("keydown", onKeyDown)
  }, [])

  const copyArticleMarkdown = async () => {
    const md = [
      `# ${pickText(article.title, locale)}`,
      "",
      pickText(article.description, locale),
      "",
      ...article.sections.flatMap((s) => [
        `## ${pickText(s.heading, locale)}`,
        "",
        ...s.paragraphs.map((p) => pickText(p, locale)),
        ...(s.subSections
          ? s.subSections.flatMap((sub) => [
              "",
              `### ${pickText(sub.heading, locale)}`,
              "",
              ...sub.paragraphs.map((p) => pickText(p, locale)),
            ])
          : []),
        ...(s.steps
          ? [
              "",
              ...s.steps.map(
                (st, i) =>
                  `${i + 1}. **${pickText(st.title, locale)}**: ${pickText(st.detail, locale)}${
                    st.code ? `\n   \`${st.code}\`` : ""
                  }`,
              ),
            ]
          : []),
        ...(s.agentPrompts
          ? s.agentPrompts.flatMap((ap) => [
              "",
              `### ${pickText(ap.title, locale)}`,
              "```text",
              pickText(ap.prompt, locale),
              "```",
            ])
          : []),
        s.code
          ? ["```", s.code.tabs ? s.code.tabs[0]?.code ?? "" : s.code.content ?? "", "```"].join("\n")
          : "",
        "",
      ]),
    ].join("\n")
    try {
      await navigator.clipboard.writeText(md)
    } catch {
      // ignore
    }
    setCopiedMd(true)
    window.setTimeout(() => setCopiedMd(false), 1800)
  }

  const scrollToHeading = (id: string) => {
    setActiveHeading(id)
    const el = document.getElementById(id)
    if (el) {
      const y = el.getBoundingClientRect().top + window.scrollY - 98
      window.scrollTo({ top: Math.max(0, y), behavior: "smooth" })
    }
  }

  const renderSidebarNav = (isMobileDrawer = false) => (
    <div className="space-y-5">
      {categories.map((group) => (
        <div key={group.label.en}>
          <p className="mb-2 px-2.5 text-[10.5px] font-semibold tracking-[0.14em] text-[#8e8e94] uppercase">
            {pickText(group.label, locale)}
          </p>
          <div className="space-y-1">
            {group.docs.map((doc) => {
              const active = doc.slug === article.slug
              return (
                <div key={doc.slug}>
                  <button
                    type="button"
                    onClick={() => {
                      setActiveSlug(doc.slug)
                      if (isMobileDrawer) setMobileNavOpen(false)
                    }}
                    className={`flex w-full items-center justify-between rounded-[11px] px-2.5 py-2 text-left text-[13px] transition-all ${
                      active
                        ? "bg-white font-semibold text-[#141416] shadow-[0_2px_8px_rgba(0,0,0,0.05)] ring-1 ring-black/[0.06]"
                        : "font-medium text-[#52525b] hover:bg-black/[0.035] hover:text-[#18181b]"
                    }`}
                  >
                    <span className="truncate">{pickText(doc.title, locale)}</span>
                    <motion.span
                      animate={{ rotate: active ? 90 : 0 }}
                      transition={{ duration: 0.24, ease: EASE_GALLERY }}
                      className="ml-1.5 inline-flex shrink-0"
                    >
                      <ChevronRight
                        className={`h-3.5 w-3.5 transition-opacity ${
                          active ? "opacity-80" : "opacity-40"
                        }`}
                      />
                    </motion.span>
                  </button>

                  {/* 丝滑手风琴展开/收起子章节目录动画 */}
                  <AnimatePresence initial={false}>
                    {active && doc.sections.length > 0 && (
                      <motion.div
                        key={`toc-${doc.slug}`}
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.28, ease: EASE_GALLERY }}
                        className="overflow-hidden"
                      >
                        <div className="ml-3 mt-1.5 mb-2 space-y-0.5 border-l border-black/[0.08] pl-2.5">
                          {doc.sections.map((sec, sIdx) => {
                            const hasChildren = Boolean(sec.subSections && sec.subSections.length > 0)
                            const isSubExpanded = Boolean(expandedSections[sec.id])
                            const isSubActive =
                              activeHeading === sec.id ||
                              Boolean(sec.subSections?.some((sub) => sub.id === activeHeading))
                            return (
                              <motion.div
                                key={sec.id}
                                initial={{ opacity: 0, x: -6 }}
                                animate={{ opacity: 1, x: 0 }}
                                transition={{
                                  duration: 0.22,
                                  delay: sIdx * 0.035,
                                  ease: EASE_GALLERY,
                                }}
                              >
                                <div className="flex items-center gap-1">
                                  <button
                                    type="button"
                                    onClick={() => {
                                      if (hasChildren) {
                                        setExpandedSections((prev) => ({
                                          ...prev,
                                          [sec.id]: true,
                                        }))
                                      }
                                      scrollToHeading(sec.id)
                                      if (isMobileDrawer) setMobileNavOpen(false)
                                    }}
                                    className={`flex-1 truncate rounded-[7px] px-2 py-1 text-left text-[12px] transition-colors ${
                                      isSubActive
                                        ? "bg-black/[0.05] font-semibold text-[#141416]"
                                        : "font-medium text-[#71717a] hover:bg-black/[0.03] hover:text-[#18181b]"
                                    }`}
                                  >
                                    {pickText(sec.heading, locale)}
                                  </button>
                                  {hasChildren && (
                                    <button
                                      type="button"
                                      aria-label={t("Toggle sub-sections", "展开或收起子步骤")}
                                      onClick={() =>
                                        setExpandedSections((prev) => ({
                                          ...prev,
                                          [sec.id]: !prev[sec.id],
                                        }))
                                      }
                                      className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[6px] text-[#71717a] transition hover:bg-black/[0.05] hover:text-[#141416]"
                                    >
                                      <motion.span
                                        animate={{ rotate: isSubExpanded ? 90 : 0 }}
                                        transition={{ duration: 0.2, ease: EASE_GALLERY }}
                                        className="inline-flex"
                                      >
                                        <ChevronRight className="h-3 w-3" />
                                      </motion.span>
                                    </button>
                                  )}
                                </div>

                                {/* 三级子步骤嵌套展开菜单 */}
                                <AnimatePresence initial={false}>
                                  {hasChildren && isSubExpanded && (
                                    <motion.div
                                      initial={{ height: 0, opacity: 0 }}
                                      animate={{ height: "auto", opacity: 1 }}
                                      exit={{ height: 0, opacity: 0 }}
                                      transition={{ duration: 0.24, ease: EASE_GALLERY }}
                                      className="overflow-hidden"
                                    >
                                      <div className="ml-2.5 mt-1 mb-1.5 space-y-0.5 border-l border-black/[0.07] pl-2.5">
                                        {sec.subSections!.map((sub) => {
                                          const isLeafActive = activeHeading === sub.id
                                          return (
                                            <button
                                              key={sub.id}
                                              type="button"
                                              onClick={() => {
                                                scrollToHeading(sub.id)
                                                if (isMobileDrawer) setMobileNavOpen(false)
                                              }}
                                              className={`block w-full truncate rounded-[6px] px-2 py-1 text-left text-[11.5px] transition-colors ${
                                                isLeafActive
                                                  ? "bg-white font-semibold text-[#141416] shadow-[0_1px_3px_rgba(0,0,0,0.05)]"
                                                  : "text-[#71717a] hover:bg-black/[0.03] hover:text-[#18181b]"
                                              }`}
                                            >
                                              {pickText(sub.heading, locale)}
                                            </button>
                                          )
                                        })}
                                      </div>
                                    </motion.div>
                                  )}
                                </AnimatePresence>
                              </motion.div>
                            )
                          })}
                        </div>
                      </motion.div>
                    )}
                  </AnimatePresence>
                </div>
              )
            })}
          </div>
        </div>
      ))}
    </div>
  )

  return (
    <div className="min-h-screen overscroll-none bg-white pb-16 pt-[64px] text-[#1a1a1a] md:pt-[70px] lg:bg-[#f4f4f4] lg:pb-20 lg:pt-[102px] xl:pt-[108px]">
      {/* ── 移动端固定在顶部的章节与搜索条（< lg，下滑全程吸顶） ── */}
      <div className="sticky top-[64px] z-30 flex items-center justify-between gap-2 border-b border-black/[0.06] bg-[#f4f4f4]/92 px-4 py-2.5 backdrop-blur-md md:top-[70px] md:px-9 lg:hidden">
        <button
          type="button"
          onClick={() => setMobileNavOpen(true)}
          className="inline-flex h-9 min-w-0 items-center gap-2 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-medium text-[#18181b] shadow-xs"
        >
          <Menu className="h-3.5 w-3.5 shrink-0" />
          <span className="max-w-[230px] truncate">
            {pickText(article.category, locale)} / {pickText(article.title, locale)}
          </span>
        </button>
        <button
          type="button"
          onClick={() => setSearchOpen(true)}
          aria-label={t("Search docs", "搜索文档")}
          className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-black/[0.08] bg-white text-[#52525b] shadow-xs"
        >
          <Search className="h-3.5 w-3.5" />
        </button>
      </div>

      {/* ── 桌面端加宽绝对固定侧边栏（fixed 锚定视口，滚动与切章 0px 抖动偏移） ── */}
      <aside className="fixed bottom-6 left-6 top-[92px] z-20 hidden w-[312px] flex-col overscroll-none lg:left-10 lg:flex xl:left-[74px] xl:w-[332px]">
        {/* 顶部固定搜索触发框 */}
        <button
          type="button"
          onClick={() => setSearchOpen(true)}
          className="mb-4 flex h-10 w-full shrink-0 items-center justify-between rounded-[12px] border border-black/[0.08] bg-white px-3.5 text-[12.5px] text-[#71717a] shadow-[0_2px_8px_rgba(0,0,0,0.03)] transition hover:border-black/20 hover:text-[#18181b]"
        >
          <span className="inline-flex items-center gap-2">
            <Search className="h-3.5 w-3.5" />
            <span>{t("Search docs...", "搜索文档...")}</span>
          </span>
          <kbd className="rounded bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-[10px] font-medium text-[#71717a]">
            Ctrl K
          </kbd>
        </button>

        {/* 中部独立滚动章节树（隐藏滚动条，保持丝滑滚动） */}
        <nav
          aria-label={t("Documentation navigation", "文档导航")}
          className="no-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-none pr-0.5"
        >
          {renderSidebarNav(false)}
        </nav>

        {/* 底部锚定扩展商店快捷卡片 */}
        <div className="mt-4 shrink-0 rounded-[18px] border border-black/[0.07] bg-white p-4 shadow-[0_10px_28px_-18px_rgba(24,24,27,0.14)]">
          <span className="mb-2.5 inline-flex h-8 w-8 items-center justify-center rounded-[10px] bg-[#1c57e8] text-white">
            <Puzzle className="h-4 w-4" />
          </span>
          <p className="text-[13.5px] font-semibold text-[#141416]">
            {t("Browse Extensions", "探索扩展市场")}
          </p>
          <p className="mt-1 text-[11.5px] leading-[1.52] text-[#71717a]">
            {t(
              "Install official MCP bridges, desktop tools, and canvas nodes.",
              "浏览官方 MCP 桥接、桌面操控与设计画布扩展。",
            )}
          </p>
          <button
            type="button"
            onClick={() => onNavigate("extensions")}
            className="mt-3 inline-flex items-center gap-1 text-[12px] font-semibold text-[#141416] transition hover:opacity-70"
          >
            <span>{t("Open Registry", "打开扩展商店")}</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
      </aside>

      {/* ── 右侧无宽度上限饱满正文容器（手机/窄屏无侧栏，直接全宽无外框；桌面端与侧栏配对卡片化） ── */}
      <main className="w-full px-0 lg:pl-[380px] lg:pr-10 xl:pl-[438px] xl:pr-[74px]">
        <AnimatePresence mode="wait">
          <motion.article
            key={article.slug}
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.24, ease: EASE_GALLERY }}
            className="w-full bg-white px-5 py-6 md:px-9 md:py-8 lg:rounded-[24px] lg:border lg:border-black/[0.07] lg:p-10 lg:shadow-[0_20px_50px_-24px_rgba(24,24,27,0.12)] xl:px-14 xl:py-12"
          >
            {/* 顶部面包屑 + Copy Markdown */}
            <div className="mb-6 flex flex-wrap items-center justify-between gap-3 border-b border-black/[0.06] pb-5">
              <div className="flex items-center gap-2 text-[12px] font-medium text-[#71717a]">
                <span className="inline-flex h-6 w-6 items-center justify-center rounded-lg bg-[#f4f4f5] text-[#18181b]">
                  <BookOpen className="h-3.5 w-3.5" />
                </span>
                <span>{pickText(article.category, locale)}</span>
                <ChevronRight className="h-3 w-3 opacity-60" />
                <span className="text-[#18181b]">{pickText(article.title, locale)}</span>
              </div>

              <div className="flex items-center gap-3">
                <span className="font-mono text-[11px] text-[#8e8e94]">
                  {pickText(article.readTime, locale)}
                </span>
                <button
                  type="button"
                  onClick={copyArticleMarkdown}
                  className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.08] bg-[#fafafa] px-3 text-[11.5px] font-medium text-[#3f3f46] transition hover:border-black/20 hover:bg-white hover:text-[#18181b]"
                >
                  {copiedMd ? (
                    <Check className="h-3 w-3 text-emerald-600" />
                  ) : (
                    <FileCode2 className="h-3 w-3" />
                  )}
                  <span>
                    {copiedMd ? t("Copied MD", "已复制 MD") : t("Copy Markdown", "复制 Markdown")}
                  </span>
                </button>
              </div>
            </div>

            {/* 文章标题与摘要 */}
            <header className="mb-9">
              <h1 className="mb-3 text-[32px] font-semibold leading-[1.12] tracking-[-0.03em] text-[#141416] md:text-[42px]">
                {pickText(article.title, locale)}
              </h1>
              <p className="text-[15px] font-medium leading-[1.68] text-[#52525b]">
                {pickText(article.description, locale)}
              </p>
            </header>

            {/* 正文小节 */}
            <div className="space-y-11">
              {article.sections.map((section) => (
                <section key={section.id} id={section.id} className="scroll-mt-24">
                  <h2 className="mb-3 text-[20px] font-semibold tracking-[-0.02em] text-[#18181b]">
                    {pickText(section.heading, locale)}
                  </h2>

                  {section.paragraphs.map((para, idx) => (
                    <p
                      key={idx}
                      className="mb-3.5 text-[14.5px] leading-[1.78] text-[#3f3f46]"
                    >
                      <RichInlineText text={pickText(para, locale)} />
                    </p>
                  ))}

                  {/* 实用多平台下载交互组件 */}
                  {section.platformDownloadWidget && <DocPlatformDownloadWidget />}

                  {/* 编号步骤引导条 */}
                  {section.steps && <DocSteps steps={section.steps} />}

                  {/* 一键复制发给 Agent 的提示词卡片 */}
                  {section.agentPrompts &&
                    section.agentPrompts.map((promptCard, pIdx) => (
                      <DocAgentPromptCard key={pIdx} {...promptCard} />
                    ))}

                  {/* 真实 Vantaloom 界面截图（支持点击放大） */}
                  {section.figures &&
                    section.figures.map((fig, fIdx) => <DocFigure key={fIdx} {...fig} />)}

                  {/* 三级子步骤链路详情（与左侧嵌套菜单双向锚定） */}
                  {section.subSections && section.subSections.length > 0 && (
                    <div className="my-6 space-y-5 border-l-2 border-black/[0.07] pl-4 sm:pl-6">
                      {section.subSections.map((sub) => (
                        <div key={sub.id} id={sub.id} className="scroll-mt-24">
                          <h3 className="mb-2 text-[16px] font-semibold tracking-[-0.015em] text-[#141416]">
                            {pickText(sub.heading, locale)}
                          </h3>
                          {sub.paragraphs.map((p, pIdx) => (
                            <p
                              key={pIdx}
                              className="mb-3 text-[14px] leading-[1.75] text-[#3f3f46]"
                            >
                              <RichInlineText text={pickText(p, locale)} />
                            </p>
                          ))}
                          {sub.code && <DocCodeBlock code={sub.code} />}
                          {sub.table && (
                            <div className="my-4 overflow-x-auto rounded-[13px] border border-black/[0.07]">
                              <table className="w-full border-collapse text-left text-[12.5px]">
                                <thead>
                                  <tr className="border-b border-black/[0.06] bg-[#fafafa] text-[#71717a]">
                                    {sub.table.headers.map((h) => (
                                      <th key={h.en} className="px-3.5 py-2.5 font-semibold">
                                        {pickText(h, locale)}
                                      </th>
                                    ))}
                                  </tr>
                                </thead>
                                <tbody className="divide-y divide-black/[0.05]">
                                  {sub.table.rows.map((row, rIdx) => (
                                    <tr key={rIdx} className="bg-white">
                                      {row.map((cell, cIdx) => (
                                        <td
                                          key={cIdx}
                                          className={`px-3.5 py-2.5 leading-[1.55] ${
                                            cIdx === 0
                                              ? "font-mono text-[12px] font-semibold text-[#18181b]"
                                              : "text-[#3f3f46]"
                                          }`}
                                        >
                                          {pickText(cell, locale)}
                                        </td>
                                      ))}
                                    </tr>
                                  ))}
                                </tbody>
                              </table>
                            </div>
                          )}
                          {sub.callout && (
                            <div
                              className={`my-4 flex gap-3 rounded-[13px] border p-3.5 text-[12.5px] leading-[1.62] ${
                                sub.callout.tone === "warn"
                                  ? "border-amber-500/25 bg-amber-50/70 text-amber-950"
                                  : sub.callout.tone === "tip"
                                    ? "border-emerald-500/25 bg-emerald-50/65 text-emerald-950"
                                    : "border-blue-500/20 bg-blue-50/60 text-slate-900"
                              }`}
                            >
                              <span className="mt-0.5 shrink-0">
                                {sub.callout.tone === "warn" ? (
                                  <ShieldAlert className="h-4 w-4 text-amber-600" />
                                ) : sub.callout.tone === "tip" ? (
                                  <Sparkles className="h-4 w-4 text-emerald-600" />
                                ) : (
                                  <Info className="h-4 w-4 text-blue-600" />
                                )}
                              </span>
                              <div>
                                <p className="font-semibold">{pickText(sub.callout.title, locale)}</p>
                                <p className="mt-1 opacity-85">
                                  <RichInlineText text={pickText(sub.callout.body, locale)} />
                                </p>
                              </div>
                            </div>
                          )}
                        </div>
                      ))}
                    </div>
                  )}

                  {/* 多标签代码块 */}
                  {section.code && <DocCodeBlock code={section.code} />}

                  {/* 结构化对比表 */}
                  {section.table && (
                    <div className="my-5 overflow-x-auto rounded-[14px] border border-black/[0.07]">
                      <table className="w-full border-collapse text-left text-[13px]">
                        <thead>
                          <tr className="border-b border-black/[0.06] bg-[#fafafa] text-[#71717a]">
                            {section.table.headers.map((h) => (
                              <th key={h.en} className="px-4 py-3 font-semibold">
                                {pickText(h, locale)}
                              </th>
                            ))}
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-black/[0.05]">
                          {section.table.rows.map((row, rIdx) => (
                            <tr key={rIdx} className="bg-white">
                              {row.map((cell, cIdx) => (
                                <td
                                  key={cIdx}
                                  className={`px-4 py-3 leading-[1.58] ${
                                    cIdx === 0
                                      ? "font-mono text-[12.5px] font-semibold text-[#18181b]"
                                      : "text-[#3f3f46]"
                                  }`}
                                >
                                  {pickText(cell, locale)}
                                </td>
                              ))}
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}

                  {/* 提示/安全边界 Callout */}
                  {section.callout && (
                    <div
                      className={`my-5 flex gap-3 rounded-[14px] border p-4 text-[13px] leading-[1.65] ${
                        section.callout.tone === "warn"
                          ? "border-amber-500/25 bg-amber-50/70 text-amber-950"
                          : section.callout.tone === "tip"
                            ? "border-emerald-500/25 bg-emerald-50/65 text-emerald-950"
                            : "border-blue-500/20 bg-blue-50/60 text-slate-900"
                      }`}
                    >
                      <span className="mt-0.5 shrink-0">
                        {section.callout.tone === "warn" ? (
                          <ShieldAlert className="h-4 w-4 text-amber-600" />
                        ) : section.callout.tone === "tip" ? (
                          <Sparkles className="h-4 w-4 text-emerald-600" />
                        ) : (
                          <Info className="h-4 w-4 text-blue-600" />
                        )}
                      </span>
                      <div>
                        <p className="font-semibold">{pickText(section.callout.title, locale)}</p>
                        <p className="mt-1 opacity-85">
                          <RichInlineText text={pickText(section.callout.body, locale)} />
                        </p>
                      </div>
                    </div>
                  )}

                  {/* 双列导览卡片 */}
                  {section.linkCards && (
                    <DocLinkCards
                      items={section.linkCards}
                      onSelectDoc={(slug) => setActiveSlug(slug)}
                      onOpenExtensions={() => onNavigate("extensions")}
                    />
                  )}
                </section>
              ))}
            </div>

            {/* 底部上一篇 / 下一篇导览 */}
            <div className="mt-12 grid grid-cols-1 gap-3 border-t border-black/[0.06] pt-7 sm:grid-cols-2">
              {prevArticle ? (
                <button
                  type="button"
                  onClick={() => setActiveSlug(prevArticle.slug)}
                  className="group flex flex-col items-start rounded-[16px] border border-black/[0.07] bg-[#fafafa] p-4 text-left transition hover:border-black/20 hover:bg-white"
                >
                  <span className="inline-flex items-center gap-1 text-[11px] font-medium text-[#8e8e94]">
                    <ArrowLeft className="h-3 w-3 transition-transform group-hover:-translate-x-0.5" />
                    {t("Previous", "上一篇")}
                  </span>
                  <span className="mt-1 text-[14px] font-semibold text-[#18181b]">
                    {pickText(prevArticle.title, locale)}
                  </span>
                </button>
              ) : (
                <div />
              )}

              {nextArticle && (
                <button
                  type="button"
                  onClick={() => setActiveSlug(nextArticle.slug)}
                  className="group flex flex-col items-end rounded-[16px] border border-black/[0.07] bg-[#fafafa] p-4 text-right transition hover:border-black/20 hover:bg-white"
                >
                  <span className="inline-flex items-center gap-1 text-[11px] font-medium text-[#8e8e94]">
                    {t("Next", "下一篇")}
                    <ArrowRight className="h-3 w-3 transition-transform group-hover:translate-x-0.5" />
                  </span>
                  <span className="mt-1 text-[14px] font-semibold text-[#18181b]">
                    {pickText(nextArticle.title, locale)}
                  </span>
                </button>
              )}
            </div>
          </motion.article>
        </AnimatePresence>
      </main>

      {/* ── 移动端左侧导航抽屉 ── */}
      <AnimatePresence>
        {mobileNavOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setMobileNavOpen(false)}
            className="fixed inset-0 z-50 flex overscroll-none bg-black/30 backdrop-blur-xs lg:hidden"
          >
            <motion.div
              initial={{ x: -300 }}
              animate={{ x: 0 }}
              exit={{ x: -300 }}
              transition={{ duration: 0.24, ease: EASE_GALLERY }}
              onClick={(e) => e.stopPropagation()}
              className="flex h-full w-[290px] flex-col bg-[#f4f4f4] p-5 shadow-2xl"
            >
              <div className="mb-4 flex shrink-0 items-center justify-between">
                <span className="text-[14px] font-semibold text-[#141416]">
                  {t("Documentation", "文档目录")}
                </span>
                <button
                  type="button"
                  onClick={() => setMobileNavOpen(false)}
                  aria-label={t("Close navigation", "关闭目录")}
                  className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-white text-[#52525b]"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
              <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-none">
                {renderSidebarNav(true)}
              </div>
              <div className="mt-4 shrink-0 rounded-[16px] border border-black/[0.07] bg-white p-3.5">
                <p className="text-[12.5px] font-semibold text-[#141416]">
                  {t("Browse Extensions", "探索扩展市场")}
                </p>
                <button
                  type="button"
                  onClick={() => {
                    setMobileNavOpen(false)
                    onNavigate("extensions")
                  }}
                  className="mt-1.5 inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#1c57e8]"
                >
                  <span>{t("Open Registry", "打开扩展商店")}</span>
                  <ArrowRight className="h-3 w-3" />
                </button>
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* ── Ctrl+K 双语文档全文检索模态框 ── */}
      <AnimatePresence>
        {searchOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setSearchOpen(false)}
            className="fixed inset-0 z-50 flex items-start justify-center overscroll-none bg-black/25 px-4 pt-[12vh] backdrop-blur-xs"
          >
            <motion.div
              initial={{ opacity: 0, scale: 0.96, y: -10 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.96, y: -8 }}
              transition={{ duration: 0.2, ease: EASE_GALLERY }}
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-[560px] overflow-hidden rounded-[20px] border border-black/[0.08] bg-white shadow-[0_28px_70px_-16px_rgba(24,24,27,0.28)]"
            >
              <div className="flex items-center gap-3 border-b border-black/[0.06] px-4 py-3.5">
                <Search className="h-4 w-4 text-[#71717a]" />
                <input
                  autoFocus
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder={t(
                    "Search Quickstart, LoomNet, MCP, plugin.json, llms.txt...",
                    "搜索快速开始、LoomNet、MCP、plugin.json、llms.txt...",
                  )}
                  className="w-full bg-transparent text-[14px] text-[#18181b] outline-none placeholder:text-[#a1a1aa]"
                />
                <button
                  type="button"
                  onClick={() => setSearchOpen(false)}
                  className="rounded-md bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-[10px] text-[#71717a]"
                >
                  ESC
                </button>
              </div>
              <div className="no-scrollbar max-h-[340px] overflow-y-auto overscroll-none p-2">
                {searchResults.length === 0 ? (
                  <p className="py-8 text-center text-[13px] text-[#8e8e94]">
                    {t("No matching documentation pages.", "未找到匹配的文档页面。")}
                  </p>
                ) : (
                  searchResults.map((doc) => (
                    <button
                      key={doc.slug}
                      type="button"
                      onClick={() => {
                        setActiveSlug(doc.slug)
                        setSearchOpen(false)
                        setQuery("")
                      }}
                      className="flex w-full items-center justify-between rounded-[12px] px-3.5 py-2.5 text-left transition hover:bg-[#f4f4f5]"
                    >
                      <div className="min-w-0">
                        <p className="truncate text-[13.5px] font-semibold text-[#18181b]">
                          {pickText(doc.title, locale)}
                        </p>
                        <p className="mt-0.5 line-clamp-1 text-[12px] text-[#71717a]">
                          {pickText(doc.description, locale)}
                        </p>
                      </div>
                      <span className="ml-3 shrink-0 rounded-full bg-[#f4f4f5] px-2 py-0.5 text-[10.5px] font-medium text-[#52525b]">
                        {pickText(doc.category, locale)}
                      </span>
                    </button>
                  ))
                )}
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
