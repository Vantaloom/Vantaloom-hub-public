import { motion } from "motion/react"

/**
 * 复刻视频里极具灵动感的对话气泡式 @handle 胶囊：
 * - 带轻微倾角（-6deg ~ +6deg）
 * - 底部居中一枚圆润小三角指向（与普通扁平 badge 截然不同）
 * - 极轻的弹簧弹出入场 + 悬停微弹
 */
export function SpeechPill({
  label,
  bg,
  color = "#ffffff",
  rotate = 0,
  className = "",
  tail = "center",
  size = "sm",
  pulse = false,
}: {
  label: string
  bg: string
  color?: string
  rotate?: number
  className?: string
  tail?: "left" | "center" | "right"
  size?: "sm" | "hero" | "agent"
  pulse?: boolean
}) {
  const tailPos =
    tail === "left" ? "left-4" : tail === "right" ? "right-4" : "left-1/2 -translate-x-1/2"
  const sizeClass =
    size === "hero"
      ? "px-[20px] py-[8.5px] text-[18px] font-normal leading-none tracking-[-0.025em]"
      : size === "agent"
        ? "gap-2 px-[16px] py-[8px] text-[13px] font-medium leading-none tracking-[-0.015em] whitespace-nowrap"
        : "gap-1.5 px-3.5 py-1.5 text-[12.5px] font-medium tracking-[-0.01em] whitespace-nowrap"

  return (
    <motion.span
      style={{ backgroundColor: bg, color, rotate }}
      whileHover={{ scale: 1.07, y: -2 }}
      transition={{ type: "spring", stiffness: 360, damping: 20 }}
      className={`relative inline-flex select-none items-center rounded-full shadow-[0_10px_24px_-8px_rgba(0,0,0,0.22)] ${sizeClass} ${className}`}
    >
      {pulse && (
        <span className="relative flex h-2 w-2 shrink-0" aria-hidden>
          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-white/75 opacity-75" />
          <span className="relative inline-flex h-2 w-2 rounded-full bg-white" />
        </span>
      )}
      <span>{label}</span>
      <span
        aria-hidden
        style={{ backgroundColor: bg }}
        className={`absolute -bottom-[5px] ${tailPos} h-3 w-3 rotate-45 rounded-[2px]`}
      />
    </motion.span>
  )
}
