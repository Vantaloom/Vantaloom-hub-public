import { useEffect, useState } from "react"
import { motion } from "motion/react"
import { Globe, User } from "lucide-react"

import { useLocale } from "../../i18n/LocaleContext"
import { EASE_GALLERY } from "../motion/BlurRevealText"
import { VantaloomMark } from "./VantaloomMark"

export type SiteRoute = "home" | "docs" | "extensions" | "account"

export function Navbar({
  route = "home",
  onNavigate,
}: {
  route?: SiteRoute
  onNavigate?: (page: SiteRoute, hash?: string) => void
}) {
  const [scrolledPastGateway, setScrolledPastGateway] = useState(false)
  const { isZh, toggleLocale, t } = useLocale()

  useEffect(() => {
    const checkGlass = () => {
      if (route !== "home") {
        setScrolledPastGateway(true)
        return
      }
      const gw = document.querySelector<HTMLElement>("#gateway")
      if (!gw) {
        setScrolledPastGateway(false)
        return
      }
      const rect = gw.getBoundingClientRect()
      const needGlass = rect.top <= -120 && rect.bottom >= 80
      setScrolledPastGateway((prev) => (prev === needGlass ? prev : needGlass))
    }

    checkGlass()
    window.addEventListener("scroll", checkGlass, { passive: true })
    window.addEventListener("resize", checkGlass)
    return () => {
      window.removeEventListener("scroll", checkGlass)
      window.removeEventListener("resize", checkGlass)
    }
  }, [route])

  const navItems: { label: string; href: string; target: SiteRoute; hash?: string }[] = [
    { label: t("Get Started", "快速开始"), href: "#get-started", target: "home", hash: "#get-started" },
    { label: t("Pricing", "定价"), href: "#membership", target: "home", hash: "#membership" },
    { label: t("Docs", "文档"), href: "#docs", target: "docs" },
    { label: t("Extension", "扩展"), href: "#extensions", target: "extensions" },
  ]

  const isCompactGlass = route !== "home" || scrolledPastGateway

  return (
    <header
      className={`pointer-events-none fixed inset-x-0 top-0 z-50 transition-all duration-300 ${
        isCompactGlass
          ? "border-b border-black/[0.06] bg-[#f4f4f4]/88 backdrop-blur-md"
          : "border-b border-transparent bg-transparent"
      }`}
    >
      <div
        className={`flex items-center justify-between px-5 transition-[height] duration-300 md:px-9 lg:px-10 xl:pl-[74px] xl:pr-[74px] ${
          route === "home" ? "mx-auto max-w-[1440px]" : "w-full"
        } ${
          isCompactGlass ? "h-[64px] md:h-[70px] xl:h-[74px]" : "h-[72px] md:h-[88px] xl:h-[116px]"
        }`}
      >
        <motion.a
          href="#hero"
          aria-label="Vantaloom"
          onClick={(e) => {
            if (!onNavigate) return
            e.preventDefault()
            onNavigate("home", "")
          }}
          initial={{ opacity: 0, filter: "blur(6px)" }}
          animate={{ opacity: 1, filter: "blur(0px)" }}
          transition={{ duration: 0.5, delay: 0.14, ease: EASE_GALLERY }}
          className="pointer-events-auto inline-flex items-center text-[#1a1a1a] transition-opacity hover:opacity-80"
        >
          <VantaloomMark className="h-[22px] w-auto sm:h-[26px]" />
        </motion.a>

        <div className="pointer-events-auto flex items-center gap-2.5 sm:gap-4 lg:gap-7 xl:gap-[42px]">
          {/* 移动端精简 Docs / Extension 快捷切页 */}
          <div className="flex items-center gap-3 text-[12.5px] font-medium lg:hidden">
            <a
              href="#docs"
              onClick={(e) => {
                if (!onNavigate) return
                e.preventDefault()
                onNavigate("docs")
              }}
              className={route === "docs" ? "font-semibold text-[#141416]" : "text-[#52525b]"}
            >
              {t("Docs", "文档")}
            </a>
            <a
              href="#extensions"
              onClick={(e) => {
                if (!onNavigate) return
                e.preventDefault()
                onNavigate("extensions")
              }}
              className={route === "extensions" ? "font-semibold text-[#141416]" : "text-[#52525b]"}
            >
              {t("Extension", "扩展")}
            </a>
          </div>

          <nav aria-label="Main" className="hidden items-center gap-5 lg:flex xl:gap-[30px]">
            {navItems.map((item, idx) => {
              const reverseIdx = navItems.length - 1 - idx
              const active =
                (item.target === "docs" && route === "docs") ||
                (item.target === "extensions" && route === "extensions")
              return (
                <motion.a
                  key={item.href}
                  href={item.href}
                  onClick={(e) => {
                    if (!onNavigate) return
                    e.preventDefault()
                    onNavigate(item.target, item.hash)
                  }}
                  initial={{ opacity: 0, filter: "blur(7px)", x: 6 }}
                  animate={{ opacity: 1, filter: "blur(0px)", x: 0 }}
                  transition={{
                    duration: 0.5,
                    delay: 0.32 + reverseIdx * 0.095,
                    ease: EASE_GALLERY,
                  }}
                  className={`inline-flex items-center gap-1.5 text-[13.5px] tracking-[-0.01em] transition-colors ${
                    active
                      ? "font-semibold text-[#141416]"
                      : "font-medium text-[#1a1a1a]/75 hover:text-[#1a1a1a]"
                  }`}
                >
                  {item.label}
                </motion.a>
              )
            })}
          </nav>

          {/* 右上角：i18n 中英切换按钮 + 个人主页人头按钮 */}
          <motion.div
            initial={{ opacity: 0, filter: "blur(6px)", scale: 0.92 }}
            animate={{ opacity: 1, filter: "blur(0px)", scale: 1 }}
            transition={{ duration: 0.45, delay: 0.16, ease: EASE_GALLERY }}
            className="flex items-center gap-2"
          >
            <button
              type="button"
              onClick={toggleLocale}
              aria-label={isZh ? "Switch to English" : "切换为中文"}
              title={isZh ? "Switch to English" : "切换为中文"}
              className="inline-flex h-9 items-center gap-1.5 rounded-full bg-white px-3 text-[12px] font-semibold text-[#1a1a1a] shadow-[0_3px_12px_rgba(0,0,0,0.05)] transition-transform hover:scale-105 active:scale-95"
            >
              <Globe className="h-3.5 w-3.5 shrink-0" strokeWidth={1.75} />
              <span>{isZh ? "中文" : "EN"}</span>
            </button>

            <button
              type="button"
              onClick={() => onNavigate?.("account")}
              aria-label={t("Account", "个人主页")}
              title={t("Account & Hub Console", "账号与 Hub 控制台")}
              className={`inline-flex h-9 w-9 items-center justify-center rounded-full shadow-[0_3px_12px_rgba(0,0,0,0.05)] transition-all hover:scale-105 active:scale-95 ${
                route === "account"
                  ? "bg-[#141416] text-white"
                  : "bg-white text-[#1a1a1a]"
              }`}
            >
              <User className="h-4 w-4" strokeWidth={1.65} />
            </button>
          </motion.div>
        </div>
      </div>
    </header>
  )
}
