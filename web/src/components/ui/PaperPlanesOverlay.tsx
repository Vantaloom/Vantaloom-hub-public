import { useId } from "react"
import { motion } from "motion/react"

/**
 * 两只俏皮折纸飞机（在多台设备卡片间飞行并绕 360° 小回环）：
 * - 使用 SVG 原生 <animateMotion rotate="auto">，保证机头沿贝塞尔回环切线丝滑俯仰、翻滚、拉平；
 * - 极淡虚线航迹呼应 LoomNet 多机之间的轻量穿梭感；
 * - 桌面端（1440×765 舞台坐标系）与移动/竖屏平板端（380×215 相对扇形容器）各自独立调校路径，全尺寸防裁切。
 */
export function PaperPlanesOverlay({ variant }: { variant: "desktop" | "mobile" }) {
  const uid = useId().replace(/:/g, "")
  const pathAId = `plane-path-a-${variant}-${uid}`
  const pathBId = `plane-path-b-${variant}-${uid}`

  if (variant === "mobile") {
    // 适配 390px 手机与 768px 竖屏平板的卡片扇形容器（viewBox 380×220）
    return (
      <motion.svg
        viewBox="0 0 380 220"
        fill="none"
        aria-hidden
        initial={{ opacity: 0 }}
        animate={{ opacity: 1 }}
        transition={{ duration: 0.9, delay: 0.4 }}
        className="pointer-events-none absolute -inset-x-2 -inset-y-6 z-20 h-[calc(100%+48px)] w-[calc(100%+16px)] overflow-visible"
      >
        <defs>
          {/* 飞机 A（钴蓝折纸）：左侧起飞 → 上方优雅 360° 小回环 → 掠过右侧安卓机 → 下弧绕回 */}
          <path
            id={pathAId}
            d="M 28,154 C 70,96 146,24 202,44 C 234,56 232,96 202,92 C 174,88 176,48 214,44 C 266,38 336,86 350,136 C 362,180 286,204 194,196 C 102,188 10,182 28,154 Z"
          />
          {/* 飞机 B（暖朱红折纸）：右侧起飞 → 底部穿梭 → 左侧小回环 → 回到右上方 */}
          <path
            id={pathBId}
            d="M 346,84 C 312,138 238,196 160,186 C 108,180 76,142 96,118 C 114,96 144,114 134,136 C 122,162 66,146 52,102 C 38,58 118,22 206,30 C 294,38 366,52 346,84 Z"
          />
        </defs>

        {/* 极克制棉纸虚线航迹 */}
        <use
          href={`#${pathAId}`}
          stroke="#2758e9"
          strokeOpacity="0.16"
          strokeWidth="1.25"
          strokeDasharray="3.5 5.5"
          strokeLinecap="round"
        />
        <use
          href={`#${pathBId}`}
          stroke="#c83722"
          strokeOpacity="0.14"
          strokeWidth="1.15"
          strokeDasharray="3 5.5"
          strokeLinecap="round"
        />

        {/* 纸飞机 A：钴蓝白双面折纸 */}
        <g>
          <animateMotion dur="11.5s" repeatCount="indefinite" rotate="auto">
            <mpath href={`#${pathAId}`} />
          </animateMotion>
          <PaperPlaneGlyph primary="#2758e9" shade="#1d40b0" fold="#dbeafe" scale={0.78} />
        </g>

        {/* 纸飞机 B：赤陶红奶油折纸，相位错开 */}
        <g>
          <animateMotion dur="13.5s" begin="-5.2s" repeatCount="indefinite" rotate="auto">
            <mpath href={`#${pathBId}`} />
          </animateMotion>
          <PaperPlaneGlyph primary="#d44530" shade="#9c2919" fold="#ffedd5" scale={0.68} />
        </g>
      </motion.svg>
    )
  }

  // 桌面与横屏平板端（绑定 StageFrame 1440×765 精确坐标系，环绕 7 张设备卡片飞行）
  return (
    <motion.svg
      viewBox="0 0 1440 765"
      fill="none"
      aria-hidden
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={{ duration: 0.9, delay: 2.1 }}
      className="pointer-events-none absolute inset-0 z-25 h-full w-full overflow-visible"
    >
      <defs>
        {/*
          纸飞机 A（钴蓝折纸）：
          从左端 Linux Rig (260, 480) 起飞 → 穿升至 Mac Studio 上方打一个俏皮 360° 空中回环 (665..740, 290..356)
          → 滑翔掠过明黄迷你主机与安卓手机 (1175, 420) → 绕卡片下缘优雅滑回左侧
        */}
        <path
          id={pathAId}
          d="M 248,474 C 310,368 468,284 624,302 C 708,312 734,376 686,390 C 638,404 624,334 684,310 C 774,274 962,316 1138,392 C 1228,430 1244,522 1146,554 C 986,606 544,598 332,544 C 242,521 220,522 248,474 Z"
        />
        {/*
          纸飞机 B（赤陶暖红折纸，略小且反向错峰）：
          从右端 Android 手机 (1186, 488) 起飞 → 贴卡片下方轻盈波浪掠过平板 → 在左二 Laptop 附近划个俏皮小圈
          → 掠过中上空回落右侧服务器
        */}
        <path
          id={pathBId}
          d="M 1184,484 C 1102,554 904,586 710,564 C 544,545 456,470 494,424 C 526,386 574,412 554,448 C 534,484 446,456 416,396 C 384,332 518,286 738,308 C 974,332 1248,428 1184,484 Z"
        />
      </defs>

      {/* 极细微铅笔虚线航迹（在棉纸画布上若有若无，不抢主视觉） */}
      <use
        href={`#${pathAId}`}
        stroke="#2758e9"
        strokeOpacity="0.16"
        strokeWidth="1.4"
        strokeDasharray="4 7"
        strokeLinecap="round"
      />
      <use
        href={`#${pathBId}`}
        stroke="#c83722"
        strokeOpacity="0.14"
        strokeWidth="1.25"
        strokeDasharray="3.5 6.5"
        strokeLinecap="round"
      />

      {/* 纸飞机 A（主蓝白折纸，含微弱地面落影感） */}
      <g>
        <animateMotion dur="12.5s" repeatCount="indefinite" rotate="auto">
          <mpath href={`#${pathAId}`} />
        </animateMotion>
        <PaperPlaneGlyph primary="#2758e9" shade="#1a3ea8" fold="#eff6ff" scale={1.08} />
      </g>

      {/* 纸飞机 B（赤陶奶油折纸，反向错峰） */}
      <g>
        <animateMotion dur="14.5s" begin="-6.0s" repeatCount="indefinite" rotate="auto">
          <mpath href={`#${pathBId}`} />
        </animateMotion>
        <PaperPlaneGlyph primary="#d44530" shade="#9a2717" fold="#fff7ed" scale={0.92} />
      </g>
    </motion.svg>
  )
}

/**
 * 朝向 +X（向右）的折纸小飞机几何：
 * - 机头在 (18, 0)，配合 <animateMotion rotate="auto"> 完美对准运动切线；
 * - 4 个折纸面（上翼、中折谷、阴影腹、下翼）呈现真实立体折纸感与极轻投影。
 */
function PaperPlaneGlyph({
  primary,
  shade,
  fold,
  scale = 1,
}: {
  primary: string
  shade: string
  fold: string
  scale?: number
}) {
  return (
    <g transform={`scale(${scale})`}>
      {/* 极轻柔和纸面投影 */}
      <path d="M16 4 L-12 -8 L-5 4 L-10 13 Z" fill="#18181b" opacity="0.11" />
      {/* 上翼（亮面） */}
      <path d="M18 0 L-13 -11 L-5 -1 Z" fill={fold} stroke={primary} strokeWidth="0.9" strokeLinejoin="round" />
      {/* 中折主翼 */}
      <path d="M18 0 L-5 -1 L-12 9 Z" fill={primary} />
      {/* 折叠内腹阴影 */}
      <path d="M18 0 L-5 -1 L-7 5 Z" fill={shade} />
      {/* 尾翼小折角 */}
      <path d="M-5 -1 L-7 5 L-11 2.5 Z" fill={fold} opacity="0.9" />
    </g>
  )
}
