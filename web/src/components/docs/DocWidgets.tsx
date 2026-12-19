import { useRef } from "react"
import { Maximize2, X } from "lucide-react"

import { useLocale } from "../../i18n/LocaleContext"
import { pickText, type BiText } from "./DocPlatformWidget"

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

export function DocFigure({
  src,
  alt,
  caption,
}: {
  src: string
  alt: BiText
  caption?: BiText
}) {
  const { locale, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)

  return (
    <>
      <figure className="overflow-hidden rounded-2xl border border-black/[0.08] bg-[#f8f8fa] shadow-sm">
        <button
          type="button"
          onClick={() => dialog.current?.showModal()}
          aria-label={t("Zoom screenshot", "放大查看截图")}
          className="group relative block w-full cursor-zoom-in overflow-hidden bg-white"
        >
          <img
            src={src}
            alt={pickText(alt, locale)}
            className="block h-auto max-h-[54vh] w-full object-contain transition-transform duration-300 group-hover:scale-[1.008]"
          />
          <span className="pointer-events-none absolute right-3 top-3 inline-flex items-center gap-1.5 rounded-full border border-black/[0.08] bg-white/90 px-2.5 py-1 text-[11px] font-medium text-[#18181b] opacity-0 shadow-sm backdrop-blur-xs transition-opacity group-hover:opacity-100">
            <Maximize2 className="h-3 w-3" />
            <span>{t("Click to zoom", "点击放大")}</span>
          </span>
        </button>
        {caption && (
          <figcaption className="border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] leading-[1.55] text-[#6b6b73]">
            {pickText(caption, locale)}
          </figcaption>
        )}
      </figure>

      <dialog
        ref={dialog}
        aria-label={pickText(alt, locale)}
        onClick={event => {
          if (event.target === event.currentTarget) dialog.current?.close()
        }}
        className="m-auto max-h-[94vh] max-w-[94vw] overflow-hidden rounded-2xl bg-transparent shadow-2xl backdrop:bg-black/75 backdrop:backdrop-blur-xs"
      >
        <div className="relative">
          <button
            type="button"
            onClick={() => dialog.current?.close()}
            aria-label={t("Close preview", "关闭大图预览")}
            className="absolute right-3 top-3 inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/75 text-white hover:bg-black"
          >
            <X className="h-4 w-4" />
          </button>
          <img src={src} alt={pickText(alt, locale)} className="block max-h-[94vh] max-w-[94vw] object-contain" />
        </div>
      </dialog>
    </>
  )
}
