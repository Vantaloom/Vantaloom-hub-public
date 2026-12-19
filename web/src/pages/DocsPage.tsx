import { useEffect, useState } from "react"
import { ArrowRight, ChevronDown, Search } from "lucide-react"
import { DocPlatformDownloadWidget, pickText } from "../components/docs/DocPlatformWidget"
import { GuideReader, StepBody } from "../components/docs/GuideReader"
import { everyday, installations, maintenance, terminal } from "../data/docsCore"
import { plugins } from "../data/docsExtensions"
import { contribute } from "../data/docsRegistryGuide"
import { issues } from "../data/docsTroubleshooting"
import { text, type Guide, type GuideStep } from "../data/docsTypes"
import { useLocale } from "../i18n/LocaleContext"

const download: Guide = { slug: "quickstart", title: text("下载与安装", "Downloads"), steps: [] }
const help: Guide = { slug: "troubleshooting", title: text("常见问题", "Troubleshooting"), steps: issues }
const groups = [
  { name: text("开始使用", "Getting started"), guides: [download, ...installations] },
  { name: text("日常使用", "Everyday tasks"), guides: [...everyday, terminal, plugins] },
  { name: text("遇到问题", "Get help"), guides: [help, maintenance] },
  { name: text("插件开发", "Development"), guides: [contribute] },
]
const guides = groups.flatMap(group => group.guides)
const findGuide = (slug?: string) => guides.find(item => item.slug === slug)

function matches(step: GuideStep, query: string) {
  return [step.title.zh, step.title.en, step.body.zh, step.body.en, step.tip?.zh, step.tip?.en, step.code]
    .join(" ").toLowerCase().includes(query)
}

function readLocation() {
  const [, slug, part] = window.location.hash.replace(/^#\/?/, "").split("/")
  const guide = findGuide(slug) ?? download
  const page = Number(part)
  const index = Number.isInteger(page) && page >= 1 && page <= guide.steps.length ? page - 1 : 0
  return { guide, index, part }
}

export function DocsPage() {
  const { t, locale } = useLocale()
  const [location, setLocation] = useState(readLocation)
  const [search, setSearch] = useState("")
  const { guide, index, part } = location
  const query = search.trim().toLowerCase()

  useEffect(() => {
    function sync() {
      setLocation(readLocation())
      setSearch("")
    }
    window.addEventListener("hashchange", sync)
    return () => window.removeEventListener("hashchange", sync)
  }, [])

  useEffect(() => {
    if (guide === help && part) {
      document.getElementById("issue-" + part)?.scrollIntoView({ block: "nearest" })
    }
  }, [guide, part])

  const results = guides.flatMap(item => {
    const titleMatch = [item.title.zh, item.title.en].join(" ").toLowerCase().includes(query)
    if (titleMatch && item !== help) return [{ title: item.title, href: "#docs/" + item.slug }]
    return item.steps.flatMap((step, i) => {
      if (!titleMatch && !matches(step, query)) return []
      return [{ title: step.title, href: "#docs/" + item.slug + "/" + (item === help ? issues[i].id : i + 1) }]
    })
  })

  return (
    <main className="mx-auto grid max-w-[1480px] grid-cols-[14rem_minmax(0,1fr)] gap-10 px-[4vw] pb-16 pt-28">
      <aside className="sticky top-24 max-h-[calc(100vh-7rem)] self-start overflow-y-auto pr-1">
        <label className="flex items-center gap-2 rounded-xl border border-black/10 bg-white px-3 py-2.5 focus-within:border-zinc-600">
          <Search size={16} className="shrink-0 text-zinc-500" />
          <input type="search" aria-label={t("Search guides", "搜索指南")} placeholder={t("Find a task or error", "搜用法或报错")}
            className="min-w-0 flex-1 bg-transparent text-sm outline-none" value={search}
            onChange={event => setSearch(event.target.value)} />
        </label>
        {groups.map(group => (
          <nav className="mt-5" aria-label={pickText(group.name, locale)} key={group.name.en}>
            <h2 className="mb-1 px-3 text-xs font-medium text-zinc-500">{pickText(group.name, locale)}</h2>
            {group.guides.map(item => (
              <a key={item.slug} href={"#docs/" + item.slug} onClick={() => setSearch("")}
                aria-current={!query && item === guide ? "page" : undefined}
                className="block rounded-lg px-3 py-2 text-sm font-medium text-zinc-700 hover:bg-black/5 aria-[current]:bg-zinc-900 aria-[current]:text-white">
                {pickText(item.title, locale)}
              </a>
            ))}
          </nav>
        ))}
      </aside>
      <div className="min-w-0">
        {query ? (
          <section>
            <h1 className="mb-6 text-2xl font-semibold">{t("Search results", "搜索结果")} · {results.length}</h1>
            {results.length === 0 && <p>{t("Try a shorter phrase like “model” or “401”.", "试试更短的词，比如「模型」「找不到对话」或「401」。")}</p>}
            {results.map(result => (
              <a key={result.href} href={result.href} onClick={() => setSearch("")}
                className="flex items-center justify-between border-b border-black/10 py-4 hover:underline">
                {pickText(result.title, locale)} <ArrowRight size={16} />
              </a>
            ))}
          </section>
        ) : guide === help ? (
          <section>
            <h1 className="mb-6 text-3xl font-semibold">{pickText(help.title, locale)}</h1>
            {issues.map(issue => (
              <details id={"issue-" + issue.id} key={issue.id} open={issue.id === part} className="group mb-2 rounded-2xl border border-black/5 bg-white px-6">
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 font-medium">
                  {pickText(issue.title, locale)} <ChevronDown size={16} className="shrink-0 group-open:rotate-180" />
                </summary>
                <div className="pb-5"><StepBody step={issue} /></div>
              </details>
            ))}
          </section>
        ) : guide !== download ? (
          <GuideReader key={guide.slug} guide={guide} index={index} next={findGuide(guide.next)} />
        ) : null}
        <section hidden={guide !== download || !!query}>
          <h1 className="text-3xl font-semibold tracking-tight">{t("Install Vantaloom", "安装 Vantaloom")}</h1>
          <DocPlatformDownloadWidget guideSlug={guide.slug} onGuide={slug => { window.location.hash = "docs/" + slug }} />
          <div className="grid grid-cols-2 gap-4">
            {[everyday[0], help, everyday[2], plugins].map(item => (
              <a key={item.slug} href={"#docs/" + item.slug}
                className="group flex items-center justify-between gap-3 rounded-2xl border border-black/5 bg-white p-5 text-lg font-medium hover:border-black/20">
                {pickText(item.title, locale)}
                <ArrowRight size={19} className="transition-transform group-hover:translate-x-1" />
              </a>
            ))}
          </div>
        </section>
      </div>
    </main>
  )
}
