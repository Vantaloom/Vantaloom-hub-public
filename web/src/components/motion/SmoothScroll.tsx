import { useEffect } from "react"
import Lenis from "lenis"

interface BeatSpec {
  id: string
  sel: string
  ratio: number
  offsetPx: number
  /** Center the target element vertically in the viewport (clamped below fixed navbar) */
  center?: boolean
  /** Duration (s) when entering this beat via gear snap */
  duration: number
}

/**
 * 全站 15 档齿轮式编排停靠点（严格对应参考片 0–43s 全部视觉节拍）：
 * 桌面端滚轮轻拨一格即锁定齿轮，沿丝滑缓动曲线完整播完本页到下一页的编排动效，
 * 中途不可停在半成品过渡帧，到位后释放惯性冷却等待下一档。
 */
const STORY_BEATS: BeatSpec[] = [
  { id: "hero-fan",       sel: "#hero",        ratio: 0.0,  offsetPx: 0,    duration: 1.15 },
  { id: "ecommerce",      sel: "#hero",        ratio: 0.94, offsetPx: 0,    duration: 1.55 },
  { id: "gateway",        sel: "#gateway",     ratio: 0.0,  offsetPx: 0,    duration: 1.1  },
  { id: "trusted-brands", sel: "#gateway",     ratio: 1.0,  offsetPx: 0,    duration: 1.0  },
  { id: "vision-fan",     sel: "#vision",      ratio: 0.28, offsetPx: 0,    duration: 1.55 },
  { id: "vision-cards",   sel: "#vision",      ratio: 0.53, offsetPx: 0,    duration: 1.85 },
  { id: "vision-folder",  sel: "#vision",      ratio: 0.99, offsetPx: 0,    duration: 1.75 },
  { id: "halo",           sel: "#halo",        ratio: 0.0,  offsetPx: 0,    center: true, duration: 1.15 },
  { id: "story-top",      sel: "#story",       ratio: 0.0,  offsetPx: 20,   duration: 1.15 },
  { id: "story-bottom",   sel: "#story",       ratio: 0.0,  offsetPx: 604,  duration: 1.15 },
  { id: "marketplace",    sel: "#extension",   ratio: 0.0,  offsetPx: -12,  center: true, duration: 1.15 },
  { id: "dock-banner",    sel: "#gallery",     ratio: 0.04, offsetPx: 0,    duration: 1.15 },
  { id: "gallery-wall",   sel: "#gallery",     ratio: 0.86, offsetPx: 0,    duration: 1.6  },
  { id: "membership",     sel: "#membership",  ratio: 0.0,  offsetPx: 0,    center: true, duration: 1.15 },
  { id: "lime-physics",   sel: "#lime-banner", ratio: 0.0,  offsetPx: 0,    center: true, duration: 1.1  },
  { id: "dual-cards",     sel: "#dual-cards",  ratio: 0.0,  offsetPx: 0,    center: true, duration: 1.1  },
  { id: "footer",         sel: "#footer",      ratio: 1.0,  offsetPx: 0,    duration: 1.05 },
]

function easeInOutQuart(t: number): number {
  return t < 0.5 ? 8 * t * t * t * t : 1 - (-2 * t + 2) ** 4 / 2
}

function computeBeatPositions(): number[] {
  const maxScroll = Math.max(0, document.documentElement.scrollHeight - window.innerHeight)
  const positions: number[] = []
  for (const beat of STORY_BEATS) {
    const el = document.querySelector<HTMLElement>(beat.sel)
    if (!el || el.offsetHeight === 0) continue
    const top = el.getBoundingClientRect().top + window.scrollY
    const scrollable = Math.max(0, el.offsetHeight - window.innerHeight)
    let rawY: number
    if (beat.center) {
      // 垂直居中于视口，同时兼顾顶栏高度，在不同屏幕高度（765px / 900px / 1080px）下都稳定落点
      const centeredTop = top - (window.innerHeight - el.offsetHeight) / 2
      rawY = centeredTop + beat.offsetPx
    } else if (beat.id === "footer") {
      rawY = maxScroll
    } else {
      rawY = top + scrollable * beat.ratio + beat.offsetPx
    }
    const y = Math.max(0, Math.min(maxScroll, Math.round(rawY)))
    positions.push(y)
  }
  return positions
}

/**
 * Lenis 阻尼 + 桌面端不可中断齿轮吸附引擎（Gear-Detent Paged Scroll）：
 * - 桌面端（>= 768px）：滚轮 / 方向键触发后立即锁死齿轮，直至当前档位完整滑到下一档位，掌控全站编排动效；
 * - 移动端（< 768px）：保留自然顺滑触摸惯性，不劫持垂直阅读手势；
 * - 程序化跳转（如导航锚点或 Playwright 截屏）不受干扰。
 */
export function SmoothScrollProvider({
  children,
  enabled = true,
}: {
  children: React.ReactNode
  enabled?: boolean
}) {
  useEffect(() => {
    if (!enabled) return
    const prefersReduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches
    if (prefersReduced) return

    const lenis = new Lenis({
      lerp: 0.085,
      smoothWheel: false, // 桌面端由齿轮吸附引擎接管 wheel，避免双重拦截冲突
      touchMultiplier: 1.35,
    })

    let rafId = 0
    const raf = (time: number) => {
      lenis.raf(time)
      rafId = requestAnimationFrame(raf)
    }
    rafId = requestAnimationFrame(raf)

    let isGearLocked = false
    let cooldownUntil = 0
    let unlockTimer = 0

    const findNearestBeatIndex = (positions: number[], currentY: number) => {
      let bestIdx = 0
      let bestDist = Infinity
      for (let i = 0; i < positions.length; i++) {
        const d = Math.abs(positions[i]! - currentY)
        if (d < bestDist) {
          bestDist = d
          bestIdx = i
        }
      }
      return bestIdx
    }

    const engageGear = (dir: 1 | -1) => {
      const now = performance.now()
      if (isGearLocked || now < cooldownUntil) return

      const positions = computeBeatPositions()
      if (positions.length === 0) return

      const currentY = window.scrollY
      const curIdx = findNearestBeatIndex(positions, currentY)
      // If user is already far past/before the nearest beat in the same direction, snap cleanly to next
      let targetIdx = curIdx + dir
      if (dir === 1 && positions[curIdx]! > currentY + 80) targetIdx = curIdx
      if (dir === -1 && positions[curIdx]! < currentY - 80) targetIdx = curIdx
      targetIdx = Math.max(0, Math.min(positions.length - 1, targetIdx))

      const targetY = positions[targetIdx]!
      if (Math.abs(targetY - currentY) < 4) return

      const spec = STORY_BEATS[Math.min(targetIdx, STORY_BEATS.length - 1)]!
      const duration = spec.duration

      isGearLocked = true
      window.clearTimeout(unlockTimer)

      lenis.scrollTo(targetY, {
        duration,
        easing: easeInOutQuart,
        lock: true,
        force: true,
        onComplete: () => {
          isGearLocked = false
          cooldownUntil = performance.now() + 210
        },
      })

      // Safety fallback unlock in case Lenis onComplete is interrupted
      unlockTimer = window.setTimeout(() => {
        isGearLocked = false
        cooldownUntil = performance.now() + 180
      }, Math.round(duration * 1000) + 120)
    }

    const onWheel = (e: WheelEvent) => {
      // Phone & portrait tablet (< 1024px) use natural smooth scrolling
      if (window.innerWidth < 1024) return
      // Allow zoom pinch gestures
      if (e.ctrlKey || e.metaKey) return

      e.preventDefault()
      if (isGearLocked || performance.now() < cooldownUntil) return
      if (Math.abs(e.deltaY) < 6) return

      engageGear(e.deltaY > 0 ? 1 : -1)
    }

    const onKeyDown = (e: KeyboardEvent) => {
      if (window.innerWidth < 1024) return
      const tag = (e.target as HTMLElement | null)?.tagName
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return

      if (e.key === "ArrowDown" || e.key === "PageDown" || (e.key === " " && !e.shiftKey)) {
        e.preventDefault()
        engageGear(1)
      } else if (e.key === "ArrowUp" || e.key === "PageUp" || (e.key === " " && e.shiftKey)) {
        e.preventDefault()
        engageGear(-1)
      }
    }

    window.addEventListener("wheel", onWheel, { passive: false })
    window.addEventListener("keydown", onKeyDown)

    return () => {
      window.clearTimeout(unlockTimer)
      window.removeEventListener("wheel", onWheel)
      window.removeEventListener("keydown", onKeyDown)
      cancelAnimationFrame(rafId)
      lenis.destroy()
    }
  }, [enabled])

  return <>{children}</>
}
