import { ArrowLeft, ArrowRight, ChevronRight } from "lucide-react"
import type { Guide, GuideStep } from "../../data/docsTypes"
import { text } from "../../data/docsTypes"
import { useLocale } from "../../i18n/LocaleContext"
import { DocFigure, RichInlineText } from "./DocWidgets"
import { pickText } from "./DocPlatformWidget"

export function StepBody({ step }: { step: GuideStep }) {
  const { locale } = useLocale()
  return (
    <div className="space-y-5 text-base leading-7 text-zinc-700 [overflow-wrap:anywhere]">
      <p><RichInlineText text={pickText(step.body, locale)} /></p>
      {step.code && (
        <pre className="whitespace-pre-wrap rounded-xl bg-zinc-900 p-4 text-sm text-white select-all"><code>{step.code}</code></pre>
      )}
      {step.tip && (
        <p className="border-l-2 border-lime-400 pl-4 text-sm leading-6 text-zinc-600">
          <RichInlineText text={pickText(step.tip, locale)} />
        </p>
      )}
      {step.link && (
        <a href={step.link.href} className="inline-flex items-center gap-1 font-semibold text-zinc-900 hover:underline">
          {pickText(step.link.label, locale)} <ChevronRight size={16} />
        </a>
      )}
    </div>
  )
}

export function GuideReader({ guide, index, next }: { guide: Guide; index: number; next?: Guide }) {
  const { locale, t } = useLocale()
  const step = guide.steps[index]
  const path = "#docs/" + guide.slug + "/"
  const platform = guide.slug === "install-macos" ? "macOS" : guide.slug === "install-linux" ? "Linux" : "Windows"
  const hasMore = index + 1 < guide.steps.length
  return (
    <article>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl font-semibold tracking-tight">{pickText(guide.title, locale)}</h1>
        <div className="flex items-center gap-3 text-sm">
          {index > 0 && (
            <a className="flex items-center gap-1 hover:underline" href={path + index}>
              <ArrowLeft size={16} /> {t("Previous", "上一步")}
            </a>
          )}
          <span className="tabular-nums text-zinc-500">{index + 1} / {guide.steps.length}</span>
          <a
            href={hasMore ? path + (index + 2) : next ? "#docs/" + next.slug : "#docs"}
            className="inline-flex items-center gap-2 rounded-full bg-zinc-900 px-5 py-2.5 font-medium text-white hover:bg-zinc-700"
          >
            {hasMore ? t("Next", "下一步") : next ? pickText(next.title, locale) : t("Back to guides", "回到指南")}
            <ArrowRight size={16} />
          </a>
        </div>
      </div>
      <nav className="my-6 grid auto-cols-fr grid-flow-col gap-2" aria-label={t("Steps", "教程步骤")}>
        {guide.steps.map((item, i) => (
          <a key={i} href={path + (i + 1)} aria-current={index === i ? "step" : undefined}
            className="border-t-[3px] border-black/10 px-1 pt-3 text-sm text-zinc-500 hover:border-zinc-400 aria-[current]:border-zinc-900 aria-[current]:font-semibold aria-[current]:text-zinc-900">
            {i + 1}. {pickText(item.title, locale)}
          </a>
        ))}
      </nav>
      <div key={index} aria-live="polite"
        className="flex flex-wrap items-start gap-6 rounded-3xl border border-black/5 bg-white p-7 shadow-sm">
        <div className="min-w-0 flex-1 basis-64">
          <h2 className="mb-4 text-xl font-semibold">{pickText(step.title, locale)}</h2>
          <StepBody step={step} />
        </div>
        {step.shot && (
          <div className="min-w-0 flex-[2_1_23rem]">
            <DocFigure src={"/docs-shots/" + step.shot + ".webp"} alt={step.title}
              caption={text(platform + " 实机截图 · 点击放大", platform + " screenshot · Click to enlarge")} />
          </div>
        )}
      </div>
    </article>
  )
}
