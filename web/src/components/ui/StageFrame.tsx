import { useEffect, useState, type ReactNode } from "react"

const STAGE_W = 1440
const STAGE_H = 765

/**
 * 自适应平板横屏 / 小屏笔记本的 1440×765 编排舞台容器：
 * - 在 >= 1438×764 桌面端保持 scale = 1 且不注入 transform（与像素验收基线零偏差）；
 * - 在平板横屏（1024×768 / 1180×820）与矮屏笔记本（1280×720 / 1366×700）按 min(vw/1440, vh/765) 等比缩放，
 *   确保所有逐帧卡片、气泡、整体文件夹与 5 列画廊墙在宽/高两个维度都零裁剪、零溢出。
 */
export function StageFrame({
  children,
  className = "",
}: {
  children: ReactNode
  className?: string
}) {
  const [scale, setScale] = useState(1)

  useEffect(() => {
    const update = () => {
      const vw = window.innerWidth
      const vh = window.innerHeight
      if (vw >= 1438 && vh >= 764) {
        setScale(1)
      } else {
        setScale(Math.min(1, vw / STAGE_W, vh / STAGE_H))
      }
    }
    update()
    window.addEventListener("resize", update)
    return () => window.removeEventListener("resize", update)
  }, [])

  return (
    <div
      style={
        scale < 1
          ? {
              transform: `scale(${scale})`,
              transformOrigin: "center center",
            }
          : undefined
      }
      className={`relative mx-auto h-[765px] shrink-0 ${
        scale < 1 ? "w-[1440px]" : "w-full max-w-[1440px]"
      } ${className}`}
    >
      {children}
    </div>
  )
}
