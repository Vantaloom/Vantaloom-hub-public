import { useCallback, useEffect, useState } from "react"
import { SmoothScrollProvider } from "./components/motion/SmoothScroll"
import { Navbar, type SiteRoute } from "./components/ui/Navbar"
import { LocaleProvider } from "./i18n/LocaleContext"
import { isLocalOpsMode } from "./lib/opsApi"
import { AccountPage } from "./pages/AccountPage"
import { DocsPage } from "./pages/DocsPage"
import { ExtensionsPage } from "./pages/ExtensionsPage"
import { LocalOpsPage } from "./pages/LocalOpsPage"
import { DockToGallery } from "./sections/DockToGallery"
import { GatewayAndTrusted } from "./sections/GatewayAndTrusted"
import { HaloAndStoryBento } from "./sections/HaloAndStoryBento"
import { HeroToShowcase } from "./sections/HeroToShowcase"
import { JourneyToFolder } from "./sections/JourneyToFolder"
import { MembershipPhysicsFooter } from "./sections/MembershipPhysicsFooter"

function routeFromLocation(pathname: string, hash: string): SiteRoute {
  const cleanHash = hash.replace(/^#\/?/, "").toLowerCase()
  if (cleanHash === "docs" || cleanHash.startsWith("docs/")) return "docs"
  if (cleanHash === "extension" || cleanHash === "extensions" || cleanHash === "plugins") return "extensions"
  if (cleanHash === "account" || cleanHash === "console" || cleanHash === "login" || cleanHash === "register" || cleanHash === "dashboard") {
    return "account"
  }

  const seg = pathname.replace(/^\/+|\/+$/g, "").split("/")[0]?.toLowerCase() ?? ""
  if (seg === "docs") return "docs"
  if (seg === "plugins" || seg === "extensions") return "extensions"
  if (seg === "dashboard" || seg === "login" || seg === "register" || seg === "account") return "account"
  return "home"
}

export function App() {
  const [opsMode, setOpsMode] = useState<boolean>(() => isLocalOpsMode())
  const [route, setRoute] = useState<SiteRoute>(() =>
    typeof window !== "undefined" ? routeFromLocation(window.location.pathname, window.location.hash) : "home",
  )

  const navigate = useCallback((page: SiteRoute, hash?: string) => {
    if (page === "docs") {
      window.location.hash = hash ? "docs/" + hash : "docs"
      setRoute("docs")
      window.scrollTo({ top: 0 })
      return
    }
    if (page === "extensions") {
      window.history.pushState(null, "", "/#extensions")
      setRoute("extensions")
      window.scrollTo({ top: 0 })
      return
    }
    if (page === "account") {
      window.history.pushState(null, "", "/#account")
      setRoute("account")
      window.scrollTo({ top: 0 })
      return
    }

    const nextHash = hash ?? ""
    window.history.pushState(null, "", nextHash ? `/${nextHash}` : "/")
    setRoute("home")

    window.requestAnimationFrame(() => {
      window.setTimeout(() => {
        if (nextHash && nextHash.startsWith("#")) {
          const target = document.querySelector<HTMLElement>(nextHash)
          if (target) {
            target.scrollIntoView({ behavior: "smooth", block: "start" })
            return
          }
        }
        window.scrollTo({ top: 0, behavior: "smooth" })
      }, 40)
    })
  }, [])

  useEffect(() => {
    const sync = () => {
      setOpsMode(isLocalOpsMode())
      const next = routeFromLocation(window.location.pathname, window.location.hash)
      setRoute(next)
      if (next !== "home") {
        window.scrollTo({ top: 0 })
      }
    }
    window.addEventListener("hashchange", sync)
    window.addEventListener("popstate", sync)
    return () => {
      window.removeEventListener("hashchange", sync)
      window.removeEventListener("popstate", sync)
    }
  }, [])

  if (opsMode) {
    return <LocalOpsPage />
  }

  return (
    <LocaleProvider>
      <SmoothScrollProvider enabled={route === "home"}>
        <div className="min-h-screen bg-[#f4f4f4] text-[#1a1a1a] selection:bg-[#1a1a1a] selection:text-white">
          <Navbar route={route} onNavigate={navigate} />
          {route === "docs" ? (
            <DocsPage />
          ) : route === "extensions" ? (
            <ExtensionsPage onNavigate={navigate} />
          ) : route === "account" ? (
            <AccountPage onNavigate={navigate} />
          ) : (
            <main>
              {/* 序列 A: Hero 7 设备卡扇形 + 小纸飞机 → 第二屏单智能体跨机干活 */}
              <HeroToShowcase />

              {/* 第 3 屏 亮色高保真 Vantaloom 工作台 + 第 4 屏 生态模型品牌横带 */}
              <GatewayAndTrusted />

              {/* 序列 B: 多智能体协同展扇 → 对角展开 → 收入 Project 整体工程文件夹 */}
              <JourneyToFolder />

              {/* 第 8 屏 扩展波浪墙 + 第 9 屏 核心架构 Bento + 第 10 屏 扩展轮播 */}
              <HaloAndStoryBento />

              {/* 序列 C: 全平台物理放大 Dock → 5×3 多端能力画廊墙 */}
              <DockToGallery />

              {/* 第 12 屏 Pricing + 第 13 屏 柠檬绿物理落球 + 第 14 屏 Get Started 双大卡与页脚 */}
              <MembershipPhysicsFooter />
            </main>
          )}
        </div>
      </SmoothScrollProvider>
    </LocaleProvider>
  )
}
