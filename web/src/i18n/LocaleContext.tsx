import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react"

export type Locale = "en" | "zh"

interface LocaleContextValue {
  locale: Locale
  isZh: boolean
  setLocale: (next: Locale) => void
  toggleLocale: () => void
  t: (en: string, zh: string) => string
}

const STORAGE_KEY = "vantaloom-locale"

function detectInitialLocale(): Locale {
  if (typeof window === "undefined") return "en"
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY)
    if (saved === "zh" || saved === "en") return saved
  } catch {
    // ignore storage errors
  }
  const langs = navigator.languages?.length ? navigator.languages : [navigator.language || "en"]
  for (const lang of langs) {
    if (lang.toLowerCase().startsWith("zh")) return "zh"
    if (lang.toLowerCase().startsWith("en")) return "en"
  }
  return "en"
}

const LocaleContext = createContext<LocaleContextValue | null>(null)

export function LocaleProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => detectInitialLocale())

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next)
    try {
      window.localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // ignore
    }
  }, [])

  const toggleLocale = useCallback(() => {
    setLocaleState((prev) => {
      const next: Locale = prev === "zh" ? "en" : "zh"
      try {
        window.localStorage.setItem(STORAGE_KEY, next)
      } catch {
        // ignore
      }
      return next
    })
  }, [])

  useEffect(() => {
    document.documentElement.lang = locale === "zh" ? "zh-CN" : "en"
    document.title = locale === "zh" ? "Vantaloom — 本地优先的多机智能体工作台" : "Vantaloom"
  }, [locale])

  const value = useMemo<LocaleContextValue>(
    () => ({
      locale,
      isZh: locale === "zh",
      setLocale,
      toggleLocale,
      t: (en, zh) => (locale === "zh" ? zh : en),
    }),
    [locale, setLocale, toggleLocale],
  )

  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>
}

export function useLocale(): LocaleContextValue {
  const ctx = useContext(LocaleContext)
  if (!ctx) {
    throw new Error("useLocale must be used inside LocaleProvider")
  }
  return ctx
}
