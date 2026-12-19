import { useId, useEffect, useMemo, useRef, useState, type ReactNode } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertTriangle,
  Check,
  ChevronDown,
  MoreHorizontal,
  PanelLeftClose,
  PanelLeftOpen,
  Shield,
  User as UserIcon,
  X,
  type LucideIcon,
} from "lucide-react"

// ── Motion tokens ported directly from chen08209/prism_ui ───────────────────
export const PRISM_EASE_STANDARD = [0.2, 0, 0, 1] as const
export const PRISM_EASE_OUT_BACK = [0.34, 1.48, 0.64, 1] as const
export const PRISM_SPRING_PRESS = {
  type: "spring" as const,
  mass: 1,
  stiffness: 311,
  damping: 21,
}
export const PRISM_SPRING_TRAVEL = {
  type: "spring" as const,
  duration: 0.4,
  bounce: 0.15,
}

// ── Vantaloom Home-Page Lively Palette Tokens ───────────────────────────────
export const VTL_PALETTE = {
  vermilion: "#e85d2a",
  emerald: "#1f7a4c",
  cobalt: "#1c57e8",
  violet: "#7c3aed",
  amber: "#d97706",
  rose: "#e11d48",
  obsidian: "#141416",
} as const

// ── MaterialShapes.cookie12Sided smooth scalloped SVG path ──────────────────
function buildCookiePath(lobes = 12, innerRatio = 0.885, samples = 144): string {
  const cx = 50
  const cy = 50
  const rMid = 46 * ((1 + innerRatio) / 2)
  const amp = 46 * ((1 - innerRatio) / 2)
  const pts: string[] = []
  for (let i = 0; i < samples; i++) {
    const theta = (i / samples) * Math.PI * 2
    const r = rMid + amp * Math.cos(lobes * theta)
    const x = cx + r * Math.cos(theta)
    const y = cy + r * Math.sin(theta)
    pts.push(`${i === 0 ? "M" : "L"}${x.toFixed(2)},${y.toFixed(2)}`)
  }
  return `${pts.join(" ")} Z`
}

const COOKIE_12_PATH = buildCookiePath(12, 0.885, 168)
const COOKIE_9_PATH = buildCookiePath(9, 0.88, 144)

export function CookieShapeSvg({
  lobes = 12,
  className = "",
  fill = "currentColor",
}: {
  lobes?: 9 | 12
  className?: string
  fill?: string
}) {
  return (
    <svg viewBox="0 0 100 100" className={className} aria-hidden="true">
      <path d={lobes === 9 ? COOKIE_9_PATH : COOKIE_12_PATH} fill={fill} />
    </svg>
  )
}

// ── FlClash DashboardCard (style.dart e1Light shadow + 28/30px corner) ──────
export function PrismCard({
  children,
  className = "",
  onClick,
}: {
  children: ReactNode
  className?: string
  onClick?: () => void
}) {
  return (
    <div
      onClick={onClick}
      role={onClick ? "button" : undefined}
      tabIndex={onClick ? 0 : undefined}
      onKeyDown={
        onClick
          ? (e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault()
                onClick()
              }
            }
          : undefined
      }
      className={`rounded-[26px] bg-white shadow-[0_0.5px_1px_rgba(0,0,0,0.05),0_2px_6px_rgba(0,0,0,0.04),0_12px_32px_-6px_rgba(0,0,0,0.08)] sm:rounded-[28px] ${
        onClick ? "cursor-pointer transition hover:shadow-[0_1px_2px_rgba(0,0,0,0.06),0_16px_38px_-8px_rgba(0,0,0,0.12)]" : ""
      } ${className}`}
    >
      {children}
    </div>
  )
}

// ── PrismUI Elastic Switch (switch.dart: 52×32 track, squishy stretching thumb) ──
export function PrismSwitch({
  checked,
  disabled,
  onChange,
  label,
  ariaLabel,
  activeColor,
  color,
}: {
  checked: boolean
  disabled?: boolean
  onChange: (next: boolean) => void
  label?: string
  ariaLabel?: string
  activeColor?: string
  color?: string
}) {
  const [pressed, setPressed] = useState(false)
  const resolvedColor = color ?? activeColor ?? VTL_PALETTE.vermilion

  const thumbWidth = pressed ? 32 : 24
  const thumbX = checked ? 52 - 4 - thumbWidth : 4

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel ?? label ?? "Toggle"}
      disabled={disabled}
      onPointerDown={() => setPressed(true)}
      onPointerUp={() => setPressed(false)}
      onPointerLeave={() => setPressed(false)}
      onPointerCancel={() => setPressed(false)}
      onClick={() => onChange(!checked)}
      style={{ backgroundColor: checked ? resolvedColor : "#d4d4d8" }}
      className="relative inline-flex h-[32px] w-[52px] shrink-0 items-center rounded-full transition-colors duration-250 disabled:opacity-45"
    >
      <motion.span
        animate={{
          x: thumbX,
          width: thumbWidth,
          height: pressed ? 22 : 24,
        }}
        transition={{
          x: { duration: 0.3, ease: PRISM_EASE_OUT_BACK },
          width: { duration: 0.15, ease: PRISM_EASE_STANDARD },
          height: { duration: 0.15, ease: PRISM_EASE_STANDARD },
        }}
        className="block rounded-full bg-white shadow-[0_2px_6px_rgba(0,0,0,0.2)]"
      />
    </button>
  )
}

// ── Custom Non-Native Dropdown Select (replaces all native <select> elements) ──
export interface PrismSelectOption<T extends string = string> {
  value: T
  label: string
  dotColor?: string
  meta?: string
}

export function PrismSelect<T extends string>({
  value,
  options,
  onChange,
  prefixLabel,
  ariaLabel,
  className = "",
  align = "left",
  fullWidth = false,
  above = false,
}: {
  value: T
  options: PrismSelectOption<T>[]
  onChange: (next: T) => void
  prefixLabel?: string
  ariaLabel?: string
  className?: string
  align?: "left" | "right"
  fullWidth?: boolean
  above?: boolean
}) {
  const [open, setOpen] = useState(false)
  const listId = useId()
  const triggerRef = useRef<HTMLButtonElement>(null)
  const [active, setActive] = useState(0)

  function showOptions() {
    setActive(Math.max(0, options.findIndex((option) => option.value === value)))
    setOpen(true)
  }

  useEffect(() => {
    if (open) document.getElementById(listId + "-" + active)?.scrollIntoView({ block: "nearest" })
  }, [open, active, listId])

  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onPointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false)
    }
    document.addEventListener("mousedown", onPointerDown)
    window.addEventListener("keydown", onKeyDown)
    return () => {
      document.removeEventListener("mousedown", onPointerDown)
      window.removeEventListener("keydown", onKeyDown)
    }
  }, [open])

  const selected = options.find((o) => o.value === value) ?? options[0]

  return (
    <div
      ref={rootRef}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false)
      }}
      className={`relative ${fullWidth ? "block w-full" : "inline-block"} ${className}`}>
      <motion.button
        type="button"
        whileTap={{ scale: 0.97 }}
        ref={triggerRef}
        role="combobox"
        aria-haspopup="listbox"
        aria-controls={open ? listId : undefined}
        aria-activedescendant={open ? listId + "-" + active : undefined}
        onKeyDown={(event) => {
          const key = event.key
          if (!options.length) return
          if (key === "Escape" && open) {
            event.stopPropagation()
            setOpen(false)
            return
          }
          if (key === "Enter" || key === " ") {
            event.preventDefault()
            if (event.repeat) return
            if (!open) {
              showOptions()
              return
            }
            if (options[active]) onChange(options[active].value)
            setOpen(false)
            return
          }
          if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(key)) return
          event.preventDefault()
          if (!open) showOptions()
          if (key === "Home") setActive(0)
          else if (key === "End") setActive(options.length - 1)
          else if (open) setActive((i) => Math.max(0, Math.min(options.length - 1, i + (key === "ArrowDown" ? 1 : -1))))
        }}
        aria-expanded={open}
        aria-label={ariaLabel}
        onClick={() => open ? setOpen(false) : showOptions()}
        className={`inline-flex h-8.5 w-full items-center justify-between gap-2 rounded-[10px] border bg-white px-3 text-[12px] font-medium text-[#141416] shadow-[0_1px_3px_rgba(0,0,0,0.03)] transition ${
          open ? "border-[#141416]/30 ring-2 ring-[#141416]/[0.06]" : "border-black/[0.08] hover:border-black/20"
        }`}
      >
        <span className="inline-flex min-w-0 items-center gap-1.5 truncate">
          {selected?.dotColor && (
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: selected.dotColor }}
            />
          )}
          {prefixLabel && <span className="shrink-0 text-[#8e8e94]">{prefixLabel}</span>}
          <span className="truncate font-semibold text-[#141416]">{selected?.label}</span>
        </span>
        <motion.span
          animate={{ rotate: open ? 180 : 0 }}
          transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
          className="inline-flex shrink-0 text-[#8e8e94]"
        >
          <ChevronDown className="h-3.5 w-3.5" />
        </motion.span>
      </motion.button>

      <AnimatePresence>
        {open && (
          <motion.div
            id={listId}
            role="listbox"
            aria-label={ariaLabel}
            initial={{ opacity: 0, y: -4, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -4, scale: 0.97 }}
            transition={{ duration: 0.16, ease: PRISM_EASE_STANDARD }}
            className={`absolute ${above ? "bottom-full mb-1.5" : "top-full mt-1.5"} z-50 min-w-full w-max max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl border border-black/[0.08] bg-white p-1 shadow-xl ${
              align === "right" ? "right-0" : "left-0"
            }`}
          >
            <div className="no-scrollbar max-h-[240px] overflow-y-auto">
              {options.map((opt, index) => {
                const isSelected = opt.value === value
                return (
                  <button
                    key={opt.value}
                    type="button"
                    id={listId + "-" + index}
                    role="option"
                    tabIndex={-1}
                    onMouseDown={(event) => event.preventDefault()}
                    onPointerMove={() => setActive(index)}
                    aria-selected={isSelected}
                    onClick={() => {
                      triggerRef.current?.focus()
                      onChange(opt.value)
                      setOpen(false)
                    }}
                    className={`flex w-full items-center justify-between gap-2.5 rounded-lg ${index === active ? "ring-1 ring-inset ring-black/20" : ""} px-2.5 py-1.5 text-left text-xs transition ${
                      isSelected
                        ? "bg-[#141416]/[0.06] font-semibold text-[#141416]"
                        : "font-medium text-[#52525b] hover:bg-black/[0.04] hover:text-[#141416]"
                    }`}
                  >
                    <span className="inline-flex min-w-0 items-center gap-2 truncate">
                      {opt.dotColor && (
                        <span
                          className="h-2 w-2 shrink-0 rounded-full"
                          style={{ backgroundColor: opt.dotColor }}
                        />
                      )}
                      <span className="truncate">{opt.label}</span>
                    </span>
                    <span className="inline-flex shrink-0 items-center gap-1.5">
                      {opt.meta && (
                        <span className="font-mono text-[10.5px] text-[#8e8e94]">{opt.meta}</span>
                      )}
                      {isSelected && <Check className="h-3.5 w-3.5 text-[#e85d2a]" strokeWidth={2.4} />}
                    </span>
                  </button>
                )
              })}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

export interface PrismNavItem<T extends string = string> {
  id: T
  label: string
  shortLabel?: string
  icon: LucideIcon
  badge?: string
  accent?: string
}

export interface PrismModeSwitcherConfig {
  mode: "user" | "admin"
  userLabel: string
  adminLabel: string
  onChange: (mode: "user" | "admin") => void
}

// ── PrismUI Collapsible Sidebar (sidebar.dart: 220px expanded <-> 68px rail + overlay mode) ──
export function PrismNavigationSidebar<T extends string>({
  items,
  activeId,
  expanded,
  overlayMode,
  overlayOpen,
  onSelect,
  onToggle,
  onCloseOverlay,
  modeSwitcher,
  footer,
  topOffsetClass = "top-[74px]",
}: {
  items: PrismNavItem<T>[]
  activeId: T
  expanded: boolean
  overlayMode: boolean
  overlayOpen: boolean
  onSelect: (id: T) => void
  onToggle: () => void
  onCloseOverlay: () => void
  modeSwitcher?: PrismModeSwitcherConfig
  footer?: ReactNode
  topOffsetClass?: string
}) {
  const showExpanded = !overlayMode && expanded
  const railWidth = showExpanded ? 220 : 68

  const renderNavList = (isExpanded: boolean, indicatorScope: string) => (
    <div className="flex h-full flex-col justify-between py-3">
      <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-none px-2.5">
        <div className={`mb-2.5 flex items-center ${isExpanded ? "justify-between px-1" : "justify-center"}`}>
          <motion.button
            type="button"
            whileTap={{ scale: 0.92 }}
            onClick={onToggle}
            title={isExpanded ? "收起侧边栏" : "展开侧边栏"}
            aria-label={isExpanded ? "Collapse sidebar" : "Expand sidebar"}
            className="inline-flex h-10 w-10 items-center justify-center rounded-[10px] text-[#52525b] transition hover:bg-black/[0.06] hover:text-[#141416]"
          >
            {isExpanded ? (
              <PanelLeftClose className="h-[19px] w-[19px]" />
            ) : (
              <PanelLeftOpen className="h-[19px] w-[19px]" />
            )}
          </motion.button>

          {isExpanded && modeSwitcher && modeSwitcher.mode === "admin" && (
            <span className="inline-flex items-center gap-1 rounded-full bg-[#141416] px-2 py-0.5 font-mono text-[10px] font-semibold tracking-[0.06em] text-white">
              <Shield className="h-2.5 w-2.5 text-[#e85d2a]" />
              <span>ADMIN</span>
            </span>
          )}
        </div>

        {/* 个人 / 管理员 模式切换器 */}
        {modeSwitcher && (
          <div className={`mb-3 ${isExpanded ? "px-0.5" : "flex justify-center"}`}>
            {isExpanded ? (
              <div
                role="tablist"
                aria-label="Console mode switcher"
                className="relative grid grid-cols-2 rounded-[12px] bg-black/[0.055] p-1"
              >
                {(
                  [
                    { id: "user" as const, label: modeSwitcher.userLabel, Icon: UserIcon },
                    { id: "admin" as const, label: modeSwitcher.adminLabel, Icon: Shield },
                  ] as const
                ).map(({ id, label, Icon }) => {
                  const selected = modeSwitcher.mode === id
                  return (
                    <button
                      key={id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => modeSwitcher.onChange(id)}
                      className={`relative flex h-8 items-center justify-center gap-1.5 rounded-[9px] text-[12px] font-semibold transition-colors ${
                        selected ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                      }`}
                    >
                      {selected && (
                        <motion.span
                          layoutId={`prism-mode-pill-${indicatorScope}`}
                          transition={{ duration: 0.24, ease: PRISM_EASE_STANDARD }}
                          className={`absolute inset-0 rounded-[9px] shadow-xs ${
                            id === "admin" ? "bg-[#141416]" : "bg-[#141416]"
                          }`}
                        />
                      )}
                      <Icon
                        className={`relative z-10 h-3.5 w-3.5 ${
                          selected && id === "admin" ? "text-[#e85d2a]" : ""
                        }`}
                      />
                      <span className="relative z-10">{label}</span>
                    </button>
                  )
                })}
              </div>
            ) : (
              <motion.button
                type="button"
                whileTap={{ scale: 0.92 }}
                onClick={() =>
                  modeSwitcher.onChange(modeSwitcher.mode === "admin" ? "user" : "admin")
                }
                title={
                  modeSwitcher.mode === "admin"
                    ? `切回${modeSwitcher.userLabel}`
                    : `切换到${modeSwitcher.adminLabel}`
                }
                aria-label={
                  modeSwitcher.mode === "admin"
                    ? `Switch to ${modeSwitcher.userLabel}`
                    : `Switch to ${modeSwitcher.adminLabel}`
                }
                className={`relative inline-flex h-10 w-10 items-center justify-center rounded-[12px] transition ${
                  modeSwitcher.mode === "admin"
                    ? "bg-[#141416] text-white shadow-xs"
                    : "bg-white text-[#141416] shadow-[0_2px_8px_-4px_rgba(0,0,0,0.16)] hover:bg-black/[0.04]"
                }`}
              >
                {modeSwitcher.mode === "admin" ? (
                  <Shield className="h-[18px] w-[18px] text-[#e85d2a]" />
                ) : (
                  <UserIcon className="h-[18px] w-[18px]" />
                )}
                <span
                  className={`absolute right-1.5 top-1.5 h-1.5 w-1.5 rounded-full ${
                    modeSwitcher.mode === "admin" ? "bg-[#e85d2a]" : "bg-[#1f7a4c]"
                  }`}
                />
              </motion.button>
            )}
          </div>
        )}

        <nav key={modeSwitcher?.mode ?? "single"} className="space-y-1">
          {items.map((item) => {
            const active = item.id === activeId
            const Icon = item.icon
            const accent = item.accent ?? VTL_PALETTE.vermilion
            return (
              <motion.button
                key={item.id}
                type="button"
                whileTap={{ scale: 0.97 }}
                title={!isExpanded ? item.label : undefined}
                onClick={() => {
                  onSelect(item.id)
                  if (overlayMode && overlayOpen) onCloseOverlay()
                }}
                className={`relative flex h-[40px] w-full items-center rounded-[10px] transition-colors ${
                  isExpanded ? "px-3" : "justify-center px-0"
                } ${
                  active
                    ? "text-[#141416]"
                    : "text-[#52525b] hover:bg-black/[0.045] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <>
                    <motion.span
                      layoutId={`prism-rail-bg-${indicatorScope}`}
                      transition={{ duration: 0.28, ease: PRISM_EASE_STANDARD }}
                      className="absolute inset-0 rounded-[10px] bg-white shadow-[0_2px_10px_-4px_rgba(20,20,22,0.12)]"
                    />
                    <motion.span
                      layoutId={`prism-rail-indicator-${indicatorScope}`}
                      transition={{ duration: 0.32, ease: PRISM_EASE_OUT_BACK }}
                      style={{ backgroundColor: accent }}
                      className="absolute left-0 top-1/2 h-[16px] w-[3px] -translate-y-1/2 rounded-full"
                    />
                  </>
                )}

                <span className="relative z-10 inline-flex shrink-0 items-center justify-center">
                  <Icon
                    className="h-[19px] w-[19px] transition-colors"
                    style={{ color: active ? accent : "#52525b" }}
                    strokeWidth={active ? 2.2 : 1.85}
                  />
                </span>

                {isExpanded && (
                  <motion.span
                    initial={{ opacity: 0, x: -4 }}
                    animate={{ opacity: 1, x: 0 }}
                    transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
                    className={`relative z-10 ml-3 flex min-w-0 flex-1 items-center justify-between text-[13px] ${
                      active ? "font-semibold text-[#141416]" : "font-medium"
                    }`}
                  >
                    <span className="truncate">{item.label}</span>
                    {item.badge && (
                      <span className="ml-2 shrink-0 rounded-full bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#52525b]">
                        {item.badge}
                      </span>
                    )}
                  </motion.span>
                )}
              </motion.button>
            )
          })}
        </nav>
      </div>

      {isExpanded && footer && (
        <div className="shrink-0 border-t border-black/[0.06] px-2.5 pt-2.5">{footer}</div>
      )}
    </div>
  )

  return (
    <>
      <motion.aside
        animate={{ width: railWidth }}
        transition={{ duration: 0.25, ease: PRISM_EASE_STANDARD }}
        className={`fixed bottom-0 left-0 ${topOffsetClass} z-20 hidden border-r border-black/[0.06] bg-[#ededef]/90 backdrop-blur-md sm:block`}
      >
        {renderNavList(showExpanded, "rail")}
      </motion.aside>

      <AnimatePresence>
        {overlayMode && overlayOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.2 }}
            onClick={onCloseOverlay}
            className="fixed inset-0 z-40 hidden bg-black/20 backdrop-blur-[1px] sm:block"
          >
            <motion.div
              initial={{ x: -220 }}
              animate={{ x: 0 }}
              exit={{ x: -220 }}
              transition={{ duration: 0.25, ease: PRISM_EASE_STANDARD }}
              onClick={(e) => e.stopPropagation()}
              className={`fixed bottom-0 left-0 ${topOffsetClass} w-[220px] border-r border-black/[0.08] bg-[#f0f0f2] shadow-[16px_0_40px_-12px_rgba(0,0,0,0.22)]`}
            >
              {renderNavList(true, "overlay")}
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </>
  )
}

// ── PrismUI Mobile Floating Liquid Glass NavigationDock (navigation_dock.dart) ──
// Supports optional detached floating User/Admin mode switcher orb + automatic overflow "More" sheet
// so neither User mode nor dense Admin mode ever overflows on 360px-430px viewports.
export function PrismNavigationDock<T extends string>({
  items,
  activeId,
  onSelect,
  modeSwitcher,
  moreLabel = "更多",
}: {
  items: PrismNavItem<T>[]
  activeId: T
  onSelect: (id: T) => void
  modeSwitcher?: PrismModeSwitcherConfig
  moreLabel?: string
}) {
  const [moreOpen, setMoreOpen] = useState(false)
  const wrapperRef = useRef<HTMLDivElement>(null)

  const maxDirect = modeSwitcher ? 5 : 6
  const hasOverflow = items.length > maxDirect
  const primaryItems = useMemo(
    () => (hasOverflow ? items.slice(0, maxDirect - 1) : items),
    [items, hasOverflow, maxDirect],
  )
  const overflowItems = useMemo(
    () => (hasOverflow ? items.slice(maxDirect - 1) : []),
    [items, hasOverflow, maxDirect],
  )
  const activeOverflowItem = overflowItems.find((i) => i.id === activeId) ?? null

  useEffect(() => {
    setMoreOpen(false)
  }, [activeId, modeSwitcher?.mode])

  useEffect(() => {
    if (!moreOpen) return
    const onDown = (e: MouseEvent) => {
      if (wrapperRef.current && !wrapperRef.current.contains(e.target as Node)) {
        setMoreOpen(false)
      }
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMoreOpen(false)
    }
    document.addEventListener("mousedown", onDown)
    document.addEventListener("keydown", onKey)
    return () => {
      document.removeEventListener("mousedown", onDown)
      document.removeEventListener("keydown", onKey)
    }
  }, [moreOpen])

  const dockModeKey = modeSwitcher?.mode ?? "user"

  return (
    <div
      ref={wrapperRef}
      className="pointer-events-none fixed inset-x-0 bottom-3.5 z-40 flex justify-center px-3 sm:hidden"
    >
      <div className="relative flex w-full max-w-[430px] items-center gap-2">
        {/* 溢出项液态玻璃弹层（例如用户模式下的「分享反馈 / 设置」） */}
        <AnimatePresence>
          {moreOpen && overflowItems.length > 0 && (
            <motion.div
              initial={{ opacity: 0, y: 10, scale: 0.96 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 8, scale: 0.96 }}
              transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
              className="pointer-events-auto absolute bottom-[72px] right-0 z-50 min-w-[184px] overflow-hidden rounded-[20px] border border-white/85 bg-white/95 p-1.5 shadow-[0_20px_48px_-14px_rgba(20,20,22,0.28),0_2px_10px_rgba(0,0,0,0.08)] backdrop-blur-2xl"
            >
              {overflowItems.map((item) => {
                const active = item.id === activeId
                const Icon = item.icon
                const accent = item.accent ?? VTL_PALETTE.vermilion
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      onSelect(item.id)
                      setMoreOpen(false)
                    }}
                    className={`flex w-full items-center justify-between gap-3 rounded-[13px] px-3 py-2.5 text-left text-[13px] transition ${
                      active
                        ? "bg-black/[0.06] font-semibold text-[#141416]"
                        : "font-medium text-[#52525b] hover:bg-black/[0.04] hover:text-[#141416]"
                    }`}
                  >
                    <span className="inline-flex items-center gap-2.5">
                      <Icon
                        className="h-[18px] w-[18px]"
                        style={{ color: active ? accent : "#52525b" }}
                      />
                      <span>{item.label}</span>
                    </span>
                    {active && (
                      <span
                        className="h-1.5 w-1.5 rounded-full"
                        style={{ backgroundColor: accent }}
                      />
                    )}
                  </button>
                )
              })}
            </motion.div>
          )}
        </AnimatePresence>

        {/* 主液态玻璃底栏（严格最多 5 格，绝不溢出） */}
        <nav
          aria-label="Mobile hub dock"
          className={`pointer-events-auto flex h-[62px] min-w-0 flex-1 items-center rounded-full border p-1 shadow-[0_14px_38px_-10px_rgba(20,20,22,0.24),0_2px_10px_-2px_rgba(20,20,22,0.08)] backdrop-blur-2xl transition-colors ${
            dockModeKey === "admin"
              ? "border-[#e85d2a]/20 bg-white/92"
              : "border-white/80 bg-white/86"
          }`}
        >
          <AnimatePresence mode="wait" initial={false}>
            <motion.div
              key={dockModeKey}
              initial={{ opacity: 0, y: 5 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -5 }}
              transition={{ duration: 0.16, ease: PRISM_EASE_STANDARD }}
              className="flex h-full w-full items-center justify-between gap-0.5"
            >
              {primaryItems.map((item) => {
                const active = item.id === activeId
                const Icon = item.icon
                const accent = item.accent ?? VTL_PALETTE.vermilion
                return (
                  <motion.button
                    key={item.id}
                    type="button"
                    whileTap={{ scale: 0.92 }}
                    transition={PRISM_SPRING_PRESS}
                    onClick={() => onSelect(item.id)}
                    style={{ color: active ? accent : "#52525b" }}
                    className="relative flex h-full min-w-0 flex-1 flex-col items-center justify-center rounded-full px-1 transition-colors"
                  >
                    {active && (
                      <motion.span
                        layoutId={`prism-dock-lens-${dockModeKey}`}
                        transition={PRISM_SPRING_TRAVEL}
                        style={{ backgroundColor: `${accent}18` }}
                        className="absolute inset-0 rounded-full shadow-[inset_0_1px_0_rgba(255,255,255,0.85)]"
                      />
                    )}
                    <Icon
                      className="relative z-10 h-[19px] w-[19px] shrink-0"
                      strokeWidth={active ? 2.25 : 1.85}
                    />
                    <span className="relative z-10 mt-0.5 max-w-full truncate text-[10px] font-semibold leading-tight">
                      {item.shortLabel ?? item.label}
                    </span>
                  </motion.button>
                )
              })}

              {hasOverflow && (
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.92 }}
                  transition={PRISM_SPRING_PRESS}
                  onClick={() => setMoreOpen((v) => !v)}
                  aria-expanded={moreOpen}
                  aria-label={moreLabel}
                  style={{
                    color: activeOverflowItem
                      ? activeOverflowItem.accent ?? VTL_PALETTE.obsidian
                      : moreOpen
                        ? VTL_PALETTE.obsidian
                        : "#52525b",
                  }}
                  className="relative flex h-full min-w-0 flex-1 flex-col items-center justify-center rounded-full px-1 transition-colors"
                >
                  {(activeOverflowItem || moreOpen) && (
                    <motion.span
                      layoutId={`prism-dock-lens-${dockModeKey}`}
                      transition={PRISM_SPRING_TRAVEL}
                      style={{
                        backgroundColor: `${activeOverflowItem?.accent ?? VTL_PALETTE.obsidian}16`,
                      }}
                      className="absolute inset-0 rounded-full shadow-[inset_0_1px_0_rgba(255,255,255,0.85)]"
                    />
                  )}
                  <MoreHorizontal
                    className="relative z-10 h-[19px] w-[19px] shrink-0"
                    strokeWidth={activeOverflowItem || moreOpen ? 2.25 : 1.85}
                  />
                  <span className="relative z-10 mt-0.5 max-w-full truncate text-[10px] font-semibold leading-tight">
                    {activeOverflowItem ? activeOverflowItem.shortLabel ?? activeOverflowItem.label : moreLabel}
                  </span>
                </motion.button>
              )}
            </motion.div>
          </AnimatePresence>
        </nav>

        {/* 右侧独立悬浮模式切换球（用户 <-> 管理员，单手拇指一键切换且绝不挤占主底栏） */}
        {modeSwitcher && (
          <motion.button
            type="button"
            whileTap={{ scale: 0.9 }}
            transition={PRISM_SPRING_PRESS}
            onClick={() => {
              setMoreOpen(false)
              modeSwitcher.onChange(modeSwitcher.mode === "admin" ? "user" : "admin")
            }}
            aria-label={
              modeSwitcher.mode === "admin"
                ? `切换到${modeSwitcher.userLabel}`
                : `切换到${modeSwitcher.adminLabel}`
            }
            className={`pointer-events-auto relative flex h-[62px] w-[58px] shrink-0 flex-col items-center justify-center rounded-full border shadow-[0_14px_34px_-10px_rgba(20,20,22,0.28),0_2px_10px_-2px_rgba(20,20,22,0.1)] backdrop-blur-2xl transition-colors ${
              modeSwitcher.mode === "admin"
                ? "border-[#e85d2a]/35 bg-white/95 text-[#141416]"
                : "border-black/20 bg-[#141416]/95 text-white"
            }`}
          >
            {modeSwitcher.mode === "admin" ? (
              <>
                <UserIcon className="h-[19px] w-[19px] text-[#1f7a4c]" strokeWidth={2.2} />
                <span className="mt-0.5 text-[10px] font-bold leading-tight text-[#141416]">
                  {modeSwitcher.userLabel}
                </span>
              </>
            ) : (
              <>
                <Shield className="h-[19px] w-[19px] text-[#e85d2a]" strokeWidth={2.2} />
                <span className="mt-0.5 text-[10px] font-bold leading-tight text-white">
                  {modeSwitcher.adminLabel}
                </span>
              </>
            )}
          </motion.button>
        )}
      </div>
    </div>
  )
}

// ── PrismUI Custom Modal & Confirmation Dialog (replaces ALL browser-native confirm/alert) ──
export function PrismModal({
  open,
  title,
  subtitle,
  onClose,
  children,
  maxWidthClass = "max-w-[460px]",
}: {
  open: boolean
  title: string
  subtitle?: string
  onClose: () => void
  children: ReactNode
  maxWidthClass?: string
}) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose()
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [open, onClose])

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          role="dialog"
          aria-modal="true"
          aria-label={title}
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16 }}
          onClick={onClose}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/32 p-4 backdrop-blur-[3px]"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.95, y: 8 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 6 }}
            transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
            onClick={(e) => e.stopPropagation()}
            className={`w-full ${maxWidthClass} overflow-hidden rounded-[24px] border border-black/[0.08] bg-white shadow-[0_28px_70px_-18px_rgba(20,20,22,0.34)]`}
          >
            <div className="flex items-start justify-between gap-3 border-b border-black/[0.06] px-5 py-4">
              <div className="min-w-0">
                <h3 className="text-[15.5px] font-bold tracking-[-0.015em] text-[#141416]">{title}</h3>
                {subtitle && <p className="mt-0.5 text-[12px] text-[#71717a]">{subtitle}</p>}
              </div>
              <button
                type="button"
                onClick={onClose}
                aria-label="Close dialog"
                className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[#8e8e94] transition hover:bg-black/[0.06] hover:text-[#141416]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="no-scrollbar max-h-[calc(85vh-76px)] overflow-y-auto p-5">{children}</div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}

export function PrismConfirmDialog({
  open,
  title,
  description,
  confirmLabel = "确认",
  cancelLabel = "取消",
  tone = "danger",
  busy = false,
  onConfirm,
  onCancel,
}: {
  open: boolean
  title: string
  description: string
  confirmLabel?: string
  cancelLabel?: string
  tone?: "danger" | "warning" | "primary"
  busy?: boolean
  onConfirm: () => void | Promise<void>
  onCancel: () => void
}) {
  const iconTone =
    tone === "danger"
      ? "bg-rose-50 text-rose-600"
      : tone === "warning"
        ? "bg-amber-50 text-amber-700"
        : "bg-[#f4f5f7] text-[#141416]"
  const btnTone =
    tone === "danger"
      ? "bg-rose-600 hover:bg-rose-700 text-white"
      : tone === "warning"
        ? "bg-amber-600 hover:bg-amber-700 text-white"
        : "bg-[#141416] hover:bg-[#27272a] text-white"

  return (
    <PrismModal open={open} title={title} onClose={busy ? () => {} : onCancel} maxWidthClass="max-w-[420px]">
      <div className="flex items-start gap-3.5">
        <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-[13px] ${iconTone}`}>
          <AlertTriangle className="h-5 w-5" />
        </span>
        <p className="text-[13px] leading-[1.65] text-[#52525b]">{description}</p>
      </div>
      <div className="mt-5 flex items-center justify-end gap-2">
        <button
          type="button"
          autoFocus
          disabled={busy}
          onClick={onCancel}
          className="h-9 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] disabled:opacity-45"
        >
          {cancelLabel}
        </button>
        <motion.button
          type="button"
          whileTap={{ scale: 0.96 }}
          disabled={busy}
          onClick={() => void onConfirm()}
          className={`h-9 rounded-full px-4 text-[12.5px] font-semibold transition disabled:opacity-45 ${btnTone}`}
        >
          {busy ? "..." : confirmLabel}
        </motion.button>
      </div>
    </PrismModal>
  )
}
