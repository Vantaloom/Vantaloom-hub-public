import { useId, type CSSProperties } from "react"

export type ArtVariant =
  | "device-workstation"
  | "device-laptop"
  | "device-macstudio"
  | "device-tablet"
  | "device-minipc"
  | "device-server"
  | "device-android"
  | "crimson-collage"
  | "cobalt-sketch"
  | "sun-yellow"
  | "peach-skate"
  | "terracotta-portrait"
  | "red-66"
  | "emerald-street"
  | "minimal-white"
  | "orange-figure"
  | "meadow-green"
  | "amber-knight"
  | "vermilion-frame"
  | "klein-cloud"
  | "coral-hero"
  | "cobalt-eye"
  | "neon-pop"
  | "dot-matrix"
  | "prism-wave"
  | "vivid-butterfly"
  | "azure-rider"
  | "burnt-spotlight"
  | "magenta-studio"
  | "coral-bloom"
  | "gallery-soft"

/**
 * 印刷级丝网/拼贴抽象画廊卡（替代版权照片）：
 * 摒弃廉价渐变圆和模板标签，用高对比瑞士平面构成 + 极细微纸面颗粒 + 边缘柔光
 * 还原参考视频卡片的色彩密度、印刷质感与视觉重量。
 */
export function ArtTile({
  variant,
  className = "",
  style,
  children,
}: {
  variant: ArtVariant
  className?: string
  style?: CSSProperties
  showCaption?: boolean
  children?: React.ReactNode
}) {
  const uid = useId().replace(/:/g, "")
  const grainId = `grain-${variant}-${uid}`
  const cloudId = `cloud-${uid}`

  return (
    <div
      style={style}
      className={`relative overflow-hidden select-none bg-[#18181b] ${className}`}
    >
      <svg
        viewBox="0 0 300 300"
        preserveAspectRatio="xMidYMid slice"
        className="pointer-events-none absolute inset-0 h-full w-full"
        aria-hidden
      >
        <defs>
          <filter id={grainId}>
            <feTurbulence type="fractalNoise" baseFrequency="0.85" numOctaves="2" stitchTiles="stitch" />
            <feColorMatrix type="saturate" values="0" />
            <feComponentTransfer>
              <feFuncA type="linear" slope="0.065" />
            </feComponentTransfer>
          </filter>
          <filter id={cloudId} x="-30%" y="-30%" width="160%" height="160%">
            <feGaussianBlur stdDeviation="10" />
          </filter>
        </defs>

        {renderArtwork(variant, uid, cloudId)}

        {/* 极细微丝网印刷纸感噪点 */}
        <rect width="300" height="300" filter={`url(#${grainId})`} opacity="0.7" />
      </svg>

      {/* 极克制的画廊卡面顶部柔光反射 */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 rounded-[inherit] ring-1 ring-inset ring-white/15"
      />

      {children}
    </div>
  )
}

function renderArtwork(variant: ArtVariant, uid: string, cloudId: string) {
  switch (variant) {
    /* ── Vantaloom LoomNet 7 设备丝网工业设计海报卡（严格承袭原 7 卡色板与明暗交替） ── */
    case "device-workstation":
      // Card 0（最左锚点）：Linux GPU Workstation 塔式主机 — 深炭 #18110f + 赤陶红 #c83722 + 暖铜 #d67847
      return (
        <g>
          <rect width="300" height="300" fill="#18110f" />
          {/* 机箱斜切立面与赤陶色透视面 */}
          <path d="M20 22 H236 L272 56 V280 H20 Z" fill="#241613" />
          <path d="M236 22 L272 56 V280 L236 254 Z" fill="#a8331c" />
          {/* 顶部标志性双散热条与状态灯（避开右半遮挡区） */}
          <rect x="42" y="44" width="116" height="10" rx="5" fill="#c83722" />
          <rect x="42" y="62" width="84" height="6" rx="3" fill="#fed7aa" opacity="0.45" />
          <circle cx="174" cy="49" r="5.5" fill="#fb923c" />
          {/* Dieter Rams 风格赤陶双层涡轮风扇环（居中偏左，叠压时仍完整醒目） */}
          <circle cx="128" cy="176" r="82" fill="#140c0a" stroke="#c83722" strokeWidth="11" />
          <circle cx="128" cy="176" r="56" fill="none" stroke="#d67847" strokeWidth="7.5" strokeDasharray="24 10" />
          <circle cx="128" cy="176" r="24" fill="#d67847" />
          <circle cx="128" cy="176" r="9" fill="#18110f" />
          {/* 底部极细机箱脚垫线条 */}
          <rect x="42" y="266" width="54" height="7" rx="3.5" fill="#c83722" opacity="0.55" />
        </g>
      )

    case "device-laptop":
      // Card 1（左二，蓝气泡下）：MacBook / Laptop 笔记本 — 绯红 #c9182b + 炭黑 #1f1e24 + 玫粉 #e14191 + 暖纸白 #f5f5f2
      return (
        <g>
          <rect width="300" height="300" fill="#c9182b" />
          {/* 背后建筑感几何暗块与斜切玫红光带 */}
          <rect x="86" y="0" width="214" height="300" fill="#212026" />
          <path d="M52 72 L276 22 L276 92 L52 142 Z" fill="#e14191" opacity="0.88" />
          {/* 展开笔记本屏幕（微倾斜海报透视，重心偏左保证叠压后一眼认出） */}
          <g transform="rotate(-7 146 146)">
            <rect x="38" y="64" width="204" height="128" rx="14" fill="#e6e2da" />
            <rect x="46" y="72" width="188" height="112" rx="8" fill="#141418" />
            <rect x="124" y="72" width="32" height="7" rx="3.5" fill="#27272a" />
            {/* 屏内极简抽象 Agent + 终端双栏色块 */}
            <rect x="58" y="88" width="66" height="84" rx="6" fill="#272630" />
            <rect x="66" y="98" width="38" height="7" rx="3.5" fill="#e14191" />
            <rect x="66" y="112" width="48" height="5" rx="2.5" fill="#d9cab3" opacity="0.65" />
            <rect x="66" y="123" width="40" height="5" rx="2.5" fill="#d9cab3" opacity="0.4" />
            <rect x="66" y="146" width="50" height="16" rx="4" fill="#c9182b" opacity="0.85" />
            <rect x="132" y="88" width="90" height="54" rx="6" fill="#f5f5f2" />
            <line x1="142" y1="104" x2="204" y2="104" stroke="#18181b" strokeWidth="4" strokeLinecap="round" />
            <line x1="142" y1="117" x2="188" y2="117" stroke="#c9182b" strokeWidth="3.5" strokeLinecap="round" />
            <line x1="142" y1="129" x2="198" y2="129" stroke="#18181b" strokeWidth="2.5" opacity="0.4" strokeLinecap="round" />
            <rect x="132" y="148" width="90" height="24" rx="5" fill="#c9182b" opacity="0.92" />
            {/* 下方梯形金属键盘底座 */}
            <path d="M36 196 H244 L264 224 H16 Z" fill="#d9cab3" />
            <path d="M16 224 H264 L260 232 H20 Z" fill="#17171b" />
            <rect x="58" y="202" width="164" height="8" rx="2" fill="#212026" opacity="0.55" />
            <rect x="114" y="213" width="52" height="7" rx="2" fill="#212026" opacity="0.32" />
          </g>
        </g>
      )

    case "device-macstudio":
      // Card 2（左三，亮白蓝呼吸口）：Mac Studio 桌面方盒 — 雾白 #eceef4 + 克莱因蓝 #1d4ed8 + 精密墨线 #1e293b
      return (
        <g>
          <rect width="300" height="300" fill="#eceef4" />
          {/* 顶部克莱因蓝建筑波浪与左侧蓝图色柱 */}
          <path d="M0 0 H300 V48 C236 32 184 58 118 38 C64 22 28 46 0 40 Z" fill="#1d4ed8" />
          <rect x="24" y="68" width="46" height="202" rx="10" fill="#2563eb" opacity="0.16" />
          {/* 柔和蓝图底影 */}
          <rect x="52" y="224" width="186" height="24" rx="12" fill="#1d4ed8" opacity="0.2" />
          {/* Mac Studio 一体铝银圆角方盒（重心偏左，无易裁切长文字，纯工业设计造型） */}
          <rect x="38" y="92" width="198" height="136" rx="28" fill="#ffffff" stroke="#1e293b" strokeWidth="2.8" />
          {/* 顶部微亮金属斜角折射面 */}
          <path d="M56 106 H218 C222 106 224 112 218 116 H56 C50 112 52 106 56 106 Z" fill="#dbeafe" />
          {/* 底部黑色悬浮进风底座 */}
          <rect x="62" y="228" width="150" height="12" rx="6" fill="#1e293b" />
          {/* 正面左侧：标志性双 Thunderbolt USB-C 槽 + 宽 SD 卡槽 */}
          <rect x="68" y="168" width="9.5" height="26" rx="4.75" fill="#1e293b" />
          <rect x="86" y="168" width="9.5" height="26" rx="4.75" fill="#1e293b" />
          <rect x="108" y="177" width="42" height="8.5" rx="4.25" fill="#1e293b" />
          {/* 左侧极简状态指示灯（克莱因蓝光晕） */}
          <circle cx="72" cy="136" r="6" fill="#2563eb" />
          <circle cx="72" cy="136" r="13" fill="#2563eb" opacity="0.18" />
          <line x1="94" y1="136" x2="148" y2="136" stroke="#1d4ed8" strokeWidth="3.5" strokeLinecap="round" opacity="0.72" />
          {/* 右侧备用呼吸白灯 */}
          <circle cx="204" cy="181" r="5" fill="#2563eb" />
        </g>
      )

    case "device-tablet":
      // Card 3（正中柔和过渡）：iPad / 平板画布 — 柔桃 #f7b7a3 + 珊瑚 #f58b6e + 深青灰 #274046 + 亮橙 #ff6b35
      return (
        <g>
          <rect width="300" height="300" fill="#f7b7a3" />
          <path d="M0 0 H300 V176 C214 152 108 196 0 162 Z" fill="#f58b6e" />
          <path d="M0 206 C92 186 190 220 300 192 V300 H0 Z" fill="#f2d5cd" />
          {/* 左侧斜搭的极简手写笔（在扇形叠压露出的左半区一眼可见） */}
          <g transform="translate(36 58) rotate(-14)">
            <rect x="0" y="0" width="14" height="156" rx="7" fill="#ffffff" stroke="#274046" strokeWidth="2.6" />
            <rect x="2" y="22" width="10" height="16" fill="#f58b6e" opacity="0.6" />
            <path d="M1.5 148 L7 168 L12.5 148 Z" fill="#ff6b35" />
          </g>
          {/* 斜置超窄边框平板 */}
          <g transform="rotate(6 164 154)">
            <rect x="64" y="64" width="194" height="164" rx="22" fill="#274046" />
            <rect x="75" y="75" width="172" height="142" rx="14" fill="#fff7f3" />
            {/* 屏内设计画布拼贴 */}
            <rect x="88" y="88" width="84" height="74" rx="10" fill="#ff6b35" />
            <circle cx="130" cy="125" r="22" fill="#274046" />
            <rect x="180" y="88" width="54" height="32" rx="8" fill="#f58b6e" opacity="0.65" />
            <rect x="180" y="128" width="54" height="34" rx="8" fill="#274046" opacity="0.16" />
            <rect x="88" y="172" width="146" height="32" rx="9" fill="#274046" opacity="0.92" />
            <circle cx="106" cy="188" r="5" fill="#ff6b35" />
            <rect x="120" y="184" width="78" height="8" rx="4" fill="#f7b7a3" opacity="0.85" />
          </g>
        </g>
      )

    case "device-minipc":
      // Card 4（右三，高光能量明黄）：Home Mini Node / 迷你主机 — 明黄 #ffd819 + 纯白 #ffffff + 朱红 #e52521 + 墨黑 #18181b
      return (
        <g>
          <rect width="300" height="300" fill="#ffd819" />
          {/* 倾斜 Teenage Engineering 风工业迷你主机 */}
          <g transform="rotate(-8 148 156)">
            <rect x="46" y="54" width="196" height="196" rx="26" fill="#ffffff" stroke="#18181b" strokeWidth="3.5" />
            {/* 上半区：朱红穿孔散热面板 */}
            <rect x="62" y="70" width="164" height="82" rx="14" fill="#e52521" />
            {[0, 1, 2, 3, 4].map((col) =>
              [0, 1, 2].map((row) => (
                <circle
                  key={`${col}-${row}`}
                  cx={86 + col * 29}
                  cy={92 + row * 19}
                  r="4.5"
                  fill="#18181b"
                  opacity="0.82"
                />
              )),
            )}
            {/* 下半区：旋钮、状态指示灯与网口标示 */}
            <circle cx="98" cy="196" r="24" fill="#18181b" />
            <circle cx="98" cy="196" r="10" fill="#ffd819" />
            <rect x="138" y="176" width="82" height="16" rx="5" fill="#18181b" />
            <rect x="138" y="200" width="52" height="12" rx="4" fill="#18181b" opacity="0.45" />
            <circle cx="208" cy="206" r="7" fill="#e52521" />
          </g>
        </g>
      )

    case "device-server":
      // Card 5（右二，强撞色托底）：Rack Server 机房服务器 — 深群青 #0d53c2 + 朱红 #e11d24 + 鹅黄 #fbbf24 + 纯白 #ffffff
      return (
        <g>
          <rect width="300" height="300" fill="#0d53c2" />
          {/* 左上大朱红警示/状态几何圆 */}
          <circle cx="72" cy="64" r="56" fill="#e11d24" />
          <circle cx="72" cy="64" r="18" fill="#18181b" />
          {/* 三层 1U 机架刀片结构 */}
          <g transform="translate(32 94)">
            <rect x="0" y="0" width="232" height="44" rx="10" fill="#111827" />
            <rect x="16" y="14" width="76" height="16" rx="4" fill="#ffffff" />
            <rect x="104" y="18" width="44" height="8" rx="4" fill="#3b82f6" />
            <circle cx="188" cy="22" r="5.5" fill="#fbbf24" />
            <circle cx="208" cy="22" r="5.5" fill="#ef4444" />

            <rect x="0" y="54" width="232" height="44" rx="10" fill="#ffffff" />
            <rect x="16" y="68" width="98" height="16" rx="4" fill="#0d53c2" />
            <rect x="126" y="72" width="48" height="8" rx="4" fill="#111827" opacity="0.35" />
            <circle cx="192" cy="76" r="5.5" fill="#e11d24" />
            <circle cx="210" cy="76" r="5.5" fill="#111827" />

            <rect x="0" y="108" width="232" height="44" rx="10" fill="#111827" />
            <rect x="16" y="122" width="128" height="16" rx="4" fill="#fbbf24" />
            <circle cx="192" cy="130" r="5.5" fill="#34d399" />
            <circle cx="210" cy="130" r="5.5" fill="#ffffff" opacity="0.6" />
          </g>
          {/* 底部鹅黄总线 */}
          <rect x="0" y="256" width="300" height="22" fill="#fbbf24" />
          <rect x="32" y="262" width="118" height="10" rx="3" fill="#18181b" />
        </g>
      )

    case "device-android": {
      // Card 6（最右顶卡 / 0–1s 唯一升起主角）：Android 手机随身端 — 祖母绿渐变 #1b5938→#65b386 + 纯白圆角块
      const gradId = `android-emerald-${uid}`
      return (
        <g>
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#1b5938" />
              <stop offset="55%" stopColor="#2c7a4f" />
              <stop offset="100%" stopColor="#65b386" />
            </linearGradient>
          </defs>
          <rect width="300" height="300" fill={`url(#${gradId})`} />
          <circle cx="72" cy="78" r="76" fill="#ffffff" opacity="0.14" />
          <circle cx="236" cy="224" r="92" fill="#0d351f" opacity="0.32" />
          {/* 纤薄圆角安卓手机近景机身 */}
          <rect x="46" y="28" width="168" height="256" rx="32" fill="#0e2418" />
          <rect x="56" y="38" width="148" height="236" rx="24" fill="#f3f8f5" />
          {/* 安卓标志性顶部居中微打孔前置镜头 */}
          <circle cx="130" cy="52" r="5" fill="#0e2418" />
          {/* 手机屏幕内极简 Vantaloom 会话流卡片 */}
          <rect x="70" y="70" width="120" height="44" rx="14" fill="#1b5938" />
          <rect x="82" y="82" width="64" height="9" rx="4.5" fill="#ffffff" opacity="0.95" />
          <rect x="82" y="97" width="86" height="6" rx="3" fill="#a7f3d0" opacity="0.72" />
          <rect x="70" y="124" width="120" height="58" rx="14" fill="#e1efe7" />
          <rect x="82" y="138" width="76" height="8" rx="4" fill="#174e31" />
          <rect x="82" y="153" width="94" height="6" rx="3" fill="#174e31" opacity="0.35" />
          <rect x="82" y="165" width="68" height="6" rx="3" fill="#174e31" opacity="0.35" />
          {/* 底部对话输入框与手势条 */}
          <rect x="70" y="196" width="120" height="32" rx="16" fill="#ffffff" stroke="#1b5938" strokeOpacity="0.18" strokeWidth="1.5" />
          <rect x="84" y="209" width="58" height="6" rx="3" fill="#174e31" opacity="0.3" />
          <circle cx="174" cy="212" r="9" fill="#2c7a4f" />
          <rect x="103" y="256" width="54" height="5" rx="2.5" fill="#174e31" opacity="0.42" />
          {/* 右侧 3 枚 LoomNet 实时跃点信号 */}
          <circle cx="250" cy="186" r="8" fill="#d1fae5" />
          <circle cx="250" cy="212" r="8" fill="#a7f3d0" opacity="0.82" />
          <circle cx="250" cy="238" r="8" fill="#6ee7b7" opacity="0.6" />
          {/* 手机物理侧键隐喻 */}
          <rect x="214" y="84" width="4" height="32" rx="2" fill="#d1fae5" opacity="0.7" />
          <rect x="214" y="124" width="4" height="18" rx="2" fill="#d1fae5" opacity="0.48" />
        </g>
      )
    }

    case "crimson-collage":
      return (
        <g>
          <rect width="300" height="300" fill="#c9182b" />
          <rect x="64" y="0" width="172" height="300" fill="#212026" />
          <path d="M56 108 L244 54 L244 124 L56 178 Z" fill="#e14191" opacity="0.9" />
          <circle cx="152" cy="158" r="76" fill="#d9cab3" opacity="0.9" />
          <rect x="0" y="218" width="300" height="82" fill="#17171b" opacity="0.88" />
          <rect x="24" y="128" width="112" height="58" rx="4" fill="#f5f5f2" transform="rotate(-12 80 157)" />
          <line x1="38" y1="148" x2="114" y2="132" stroke="#18181b" strokeWidth="3.5" />
          <line x1="42" y1="164" x2="100" y2="152" stroke="#18181b" strokeWidth="2.5" opacity="0.55" />
          <line x1="210" y1="26" x2="210" y2="274" stroke="#ffffff" strokeWidth="1.5" opacity="0.22" />
        </g>
      )

    case "terracotta-portrait":
      return (
        <g>
          <rect width="300" height="300" fill="#18110f" />
          <circle cx="164" cy="166" r="144" fill="none" stroke="#c83722" strokeWidth="14" />
          <circle cx="164" cy="166" r="108" fill="none" stroke="#c83722" strokeWidth="12" />
          <circle cx="164" cy="166" r="76" fill="#d67847" />
          <path d="M62 118 C92 42 226 42 248 128 Z" fill="#b42318" />
          <path d="M84 226 C126 176 202 186 244 242 L244 300 L72 300 Z" fill="#a84323" />
          <text x="150" y="64" fill="#fff7ed" fontSize="22" fontWeight="700" fontFamily="Plus Jakarta Sans" letterSpacing="-1" opacity="0.92">
            ATELIER
          </text>
          <text x="150" y="88" fill="#fed7aa" fontSize="20" fontWeight="600" fontFamily="Plus Jakarta Sans" letterSpacing="-0.5" opacity="0.78">
            EDITION
          </text>
        </g>
      )

    case "emerald-street": {
      const emId = `emeraldGrad-${uid}`
      return (
        <g>
          <defs>
            <linearGradient id={emId} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#1b5938" />
              <stop offset="55%" stopColor="#2c7a4f" />
              <stop offset="100%" stopColor="#65b386" />
            </linearGradient>
          </defs>
          <rect width="300" height="300" fill={`url(#${emId})`} />
          <circle cx="88" cy="96" r="78" fill="#ffffff" opacity="0.16" />
          <circle cx="212" cy="212" r="96" fill="#0d351f" opacity="0.34" />
          <path d="M28 52 H272 V128 C210 106 98 148 28 118 Z" fill="#ffffff" opacity="0.92" />
          <text x="42" y="102" fill="#164e30" fontSize="34" fontWeight="800" fontFamily="Syne, sans-serif" letterSpacing="-2">
            GROVE
          </text>
          <rect x="40" y="176" width="170" height="84" rx="18" fill="#f3f8f5" opacity="0.94" />
          <rect x="58" y="196" width="84" height="12" rx="6" fill="#1b5938" />
          <rect x="58" y="218" width="128" height="8" rx="4" fill="#1b5938" opacity="0.35" />
          <rect x="58" y="234" width="96" height="8" rx="4" fill="#1b5938" opacity="0.35" />
          <circle cx="248" cy="198" r="7" fill="#d1fae5" />
          <circle cx="248" cy="220" r="7" fill="#d1fae5" />
          <circle cx="248" cy="242" r="7" fill="#d1fae5" />
        </g>
      )
    }

    case "cobalt-sketch":
      return (
        <g>
          <rect width="300" height="300" fill="#eceef4" />
          <path d="M0 0 H300 V44 C240 28 190 54 120 34 C65 18 28 42 0 36 Z" fill="#1d4ed8" />
          <rect x="24" y="64" width="62" height="196" fill="#2563eb" opacity="0.85" />
          <rect x="34" y="84" width="42" height="56" fill="#dbeafe" opacity="0.55" />
          <rect x="34" y="156" width="42" height="84" fill="#1e3a8a" opacity="0.5" />
          <path
            d="M128 280 C128 188 158 118 214 96 C252 82 278 124 272 178 C266 232 240 264 236 290"
            fill="none"
            stroke="#1e293b"
            strokeWidth="2.5"
          />
          <circle cx="212" cy="136" r="36" fill="none" stroke="#1e293b" strokeWidth="2.2" />
          <path d="M108 164 L182 140 L166 226 L104 214 Z" fill="#ffffff" stroke="#1e293b" strokeWidth="2" />
          <line x1="120" y1="176" x2="164" y2="162" stroke="#2563eb" strokeWidth="4" />
          <line x1="118" y1="192" x2="156" y2="180" stroke="#1e293b" strokeWidth="2" />
        </g>
      )

    case "sun-yellow":
      return (
        <g>
          <rect width="300" height="300" fill="#ffd819" />
          <rect x="74" y="70" width="166" height="202" rx="14" fill="#ffffff" transform="rotate(-7 156 170)" />
          <path d="M62 72 L222 52 L236 164 L76 184 Z" fill="#e52521" />
          <polygon points="88,162 212,146 218,224 94,240" fill="#ffffff" />
          <circle cx="146" cy="118" r="24" fill="#18181b" />
          <circle cx="182" cy="126" r="20" fill="#fca5a5" />
          <rect x="108" y="176" width="88" height="14" rx="2" fill="#18181b" transform="rotate(-7 152 183)" />
          <rect x="112" y="200" width="64" height="10" rx="2" fill="#18181b" opacity="0.65" transform="rotate(-7 144 205)" />
        </g>
      )

    case "peach-skate":
      return (
        <g>
          <rect width="300" height="300" fill="#f7b7a3" />
          <path d="M0 0 H300 V190 C220 165 110 210 0 175 Z" fill="#f58b6e" />
          <path d="M0 198 C90 178 185 215 300 185 V300 H0 Z" fill="#f2d5cd" />
          <ellipse cx="176" cy="144" rx="52" ry="74" fill="#274046" transform="rotate(14 176 144)" />
          <circle cx="184" cy="96" r="26" fill="#ff6b35" />
          <path d="M108 192 L228 164 L236 180 L114 208 Z" fill="#18181b" />
          <circle cx="136" cy="208" r="10" fill="#ff5a1f" />
          <circle cx="206" cy="192" r="10" fill="#ff5a1f" />
        </g>
      )

    case "red-66":
      return (
        <g>
          <rect width="300" height="300" fill="#0d53c2" />
          <circle cx="88" cy="76" r="68" fill="#e11d24" />
          <circle cx="88" cy="76" r="22" fill="#18181b" />
          <path d="M180 42 H286 V196 H180 Z" fill="#ef4444" />
          <text x="118" y="182" fill="#ffffff" fontSize="118" fontWeight="800" fontFamily="Plus Jakarta Sans" letterSpacing="-8">
            66
          </text>
          <rect x="0" y="196" width="300" height="36" fill="#fbbf24" />
          <rect x="24" y="207" width="166" height="14" rx="2" fill="#18181b" />
        </g>
      )

    case "klein-cloud":
      return (
        <g>
          <rect width="300" height="300" fill="#0848ff" />
          <g filter={`url(#${cloudId})`}>
            <circle cx="174" cy="94" r="46" fill="#d9ebff" />
            <circle cx="124" cy="136" r="52" fill="#ffffff" />
            <circle cx="184" cy="162" r="56" fill="#cfe5ff" />
            <circle cx="128" cy="206" r="50" fill="#ffffff" />
            <circle cx="178" cy="226" r="42" fill="#e5f2ff" />
          </g>
        </g>
      )

    case "minimal-white":
      return (
        <g>
          <rect width="300" height="300" fill="#e2e0db" />
          <rect x="26" y="34" width="160" height="26" rx="4" fill="#18181b" />
          <rect x="26" y="70" width="128" height="26" rx="4" fill="#18181b" />
          <rect x="128" y="78" width="84" height="156" rx="34" fill="#9333ea" transform="rotate(-24 170 156)" />
          <rect x="148" y="106" width="44" height="62" rx="8" fill="#f3e8ff" transform="rotate(-24 170 137)" />
          <rect x="26" y="242" width="214" height="22" rx="4" fill="#18181b" opacity="0.85" />
        </g>
      )

    case "orange-figure":
      return (
        <g>
          <rect width="300" height="300" fill="#dcd7cf" />
          <circle cx="148" cy="96" r="42" fill="#ffffff" />
          <path d="M106 86 C114 48 182 48 190 86 Z" fill="#18181b" />
          <rect x="102" y="138" width="96" height="94" rx="22" fill="#f97316" />
          <rect x="136" y="138" width="28" height="94" fill="#ea580c" />
          <rect x="114" y="232" width="28" height="44" rx="8" fill="#18181b" />
          <rect x="158" y="232" width="28" height="44" rx="8" fill="#18181b" />
        </g>
      )

    case "meadow-green":
      return (
        <g>
          <rect width="300" height="300" fill="#2d6e41" />
          <rect width="300" height="130" fill="#4f8b5b" />
          <circle cx="152" cy="112" r="24" fill="#f6d5c4" />
          <path d="M118 144 H186 L196 220 H108 Z" fill="#f5d9cf" />
          <circle cx="106" cy="242" r="38" fill="none" stroke="#18181b" strokeWidth="6" />
          <circle cx="204" cy="242" r="38" fill="none" stroke="#18181b" strokeWidth="6" />
        </g>
      )

    case "amber-knight":
      return (
        <g>
          <rect width="300" height="300" fill="#ffb800" />
          <circle cx="150" cy="138" r="76" fill="#ffca2c" />
          <path d="M84 300 L118 168 L150 132 L182 168 L216 300 Z" fill="#5c200a" />
          <circle cx="150" cy="144" r="24" fill="#290f05" />
          <path d="M74 166 L108 156 L96 204 Z" fill="#1c0a03" />
        </g>
      )

    case "vermilion-frame":
      return (
        <g>
          <rect width="300" height="300" fill="#d94218" />
          <rect x="34" y="24" width="232" height="252" rx="34" fill="#18181b" />
          <rect x="58" y="48" width="184" height="204" rx="22" fill="#e2e8f0" />
          <circle cx="122" cy="126" r="26" fill="#334155" />
          <circle cx="182" cy="132" r="26" fill="#475569" />
          <rect x="86" y="160" width="128" height="92" rx="16" fill="#1e293b" />
        </g>
      )

    case "coral-hero":
      return (
        <g>
          <rect width="300" height="300" fill="#ea6a3d" />
          <ellipse cx="160" cy="154" rx="76" ry="96" fill="#f2b89b" />
          <path d="M84 128 C96 42 224 42 238 134 C210 92 118 92 84 128 Z" fill="#3b2119" />
          <circle cx="126" cy="152" r="30" fill="#1e293b" stroke="#f8fafc" strokeWidth="3.5" />
          <circle cx="192" cy="152" r="30" fill="#1e293b" stroke="#f8fafc" strokeWidth="3.5" />
          <line x1="156" y1="150" x2="162" y2="150" stroke="#f8fafc" strokeWidth="3.5" />
          <ellipse cx="159" cy="204" rx="18" ry="8" fill="#d9483b" />
        </g>
      )

    case "cobalt-eye":
      return (
        <g>
          <rect width="300" height="300" fill="#1724ff" />
          <circle cx="150" cy="150" r="88" fill="#ffffff" opacity="0.14" />
          <path d="M52 150 C92 84, 208 84, 248 150 C208 216, 92 216, 52 150 Z" fill="#ffffff" />
          <circle cx="150" cy="150" r="42" fill="#2563eb" />
          <circle cx="150" cy="150" r="22" fill="#0f172a" />
          <circle cx="160" cy="138" r="8" fill="#ffffff" />
          <rect x="40" y="182" width="152" height="16" rx="8" fill="rgba(255,255,255,0.28)" />
          <rect x="116" y="112" width="136" height="14" rx="7" fill="rgba(255,255,255,0.22)" />
        </g>
      )

    case "neon-pop":
      return (
        <g>
          <rect width="300" height="300" fill="#f08de0" />
          <circle cx="222" cy="84" r="64" fill="#e5ff4d" />
          <circle cx="86" cy="214" r="76" fill="#7dd3fc" />
          <circle cx="154" cy="152" r="68" fill="#fde2d8" />
          <path d="M98 118 C118 76 190 76 208 118 Z" fill="#2dd4bf" />
          <path d="M132 184 Q154 202 176 184" fill="none" stroke="#be123c" strokeWidth="8" strokeLinecap="round" />
        </g>
      )

    case "dot-matrix":
      return (
        <g>
          <rect width="300" height="300" fill="#09090b" />
          {Array.from({ length: 7 }).map((_, row) =>
            Array.from({ length: 7 }).map((__, col) => {
              const dist = Math.hypot(row - 3, col - 3)
              const r = Math.max(2.5, 16 - dist * 3.1)
              return (
                <g key={`${row}-${col}`}>
                  <rect
                    x={16 + col * 39}
                    y={16 + row * 39}
                    width="39"
                    height="39"
                    fill="none"
                    stroke="rgba(255,255,255,0.16)"
                    strokeWidth="0.7"
                  />
                  <circle
                    cx={35.5 + col * 39}
                    cy={35.5 + row * 39}
                    r={r}
                    fill="#ffffff"
                    opacity={Math.max(0.2, 1 - dist * 0.16)}
                  />
                </g>
              )
            }),
          )}
        </g>
      )

    case "prism-wave": {
      const prismId = `prismBg-${uid}`
      return (
        <g>
          <defs>
            <linearGradient id={prismId} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#f5f5f7" />
              <stop offset="35%" stopColor="#6366f1" />
              <stop offset="60%" stopColor="#06b6d4" />
              <stop offset="80%" stopColor="#f59e0b" />
              <stop offset="100%" stopColor="#1c1917" />
            </linearGradient>
          </defs>
          <rect width="300" height="300" fill={`url(#${prismId})`} />
          {Array.from({ length: 12 }).map((_, idx) => (
            <rect
              key={idx}
              x={-40 + idx * 32}
              y={-40}
              width="20"
              height="400"
              transform="rotate(24 150 150)"
              fill={idx % 2 === 0 ? "rgba(255,255,255,0.28)" : "rgba(17,17,19,0.16)"}
            />
          ))}
        </g>
      )
    }

    case "vivid-butterfly":
      return (
        <g>
          <rect width="300" height="300" fill="#dad4c8" />
          <path d="M150 150 L44 54 L138 36 Z" fill="#facc15" />
          <path d="M150 150 L258 58 L254 166 Z" fill="#2563eb" />
          <path d="M150 150 L42 152 L74 260 Z" fill="#16a34a" />
          <path d="M150 150 L256 244 L148 268 Z" fill="#ef4444" />
          <circle cx="150" cy="150" r="22" fill="#18181b" />
        </g>
      )

    case "azure-rider":
      return (
        <g>
          <rect width="300" height="300" fill="#3b82f6" />
          <circle cx="218" cy="86" r="54" fill="#34d399" />
          <path d="M36 226 L146 112 L264 218 L220 264 L82 264 Z" fill="#ef4444" />
          <circle cx="148" cy="108" r="34" fill="#1e293b" />
          <rect x="92" y="220" width="120" height="24" rx="12" fill="#fef08a" />
        </g>
      )

    case "burnt-spotlight":
      return (
        <g>
          <rect width="300" height="300" fill="#e1580b" />
          <circle cx="158" cy="116" r="56" fill="#231814" />
          <ellipse cx="158" cy="120" rx="34" ry="44" fill="#8b4d32" />
          <path d="M108 176 H208 L224 300 H92 Z" fill="#d9460f" />
          <path d="M114 186 L202 186" stroke="#ff9c66" strokeWidth="6" />
        </g>
      )

    case "magenta-studio":
      return (
        <g>
          <rect width="300" height="300" fill="#c70e56" />
          <circle cx="210" cy="118" r="96" fill="#e11d74" opacity="0.5" />
          <ellipse cx="176" cy="106" rx="54" ry="68" fill="#dfb39b" />
          <path d="M126 84 C142 38 214 38 228 86 Z" fill="#e7d2b5" />
          <path d="M72 300 C92 198 164 184 246 218 L272 300 Z" fill="#161215" />
        </g>
      )

    case "coral-bloom":
      return (
        <g>
          <rect width="300" height="300" fill="transparent" />
          <g transform="translate(150 150)">
            <ellipse cx="0" cy="-78" rx="44" ry="86" fill="#f97316" opacity="0.92" transform="rotate(-10)" />
            <ellipse cx="68" cy="-34" rx="42" ry="84" fill="#fb923c" opacity="0.88" transform="rotate(42)" />
            <ellipse cx="66" cy="44" rx="42" ry="84" fill="#ea580c" opacity="0.88" transform="rotate(102)" />
            <ellipse cx="-24" cy="70" rx="42" ry="82" fill="#f97316" opacity="0.86" transform="rotate(162)" />
            <ellipse cx="-74" cy="14" rx="42" ry="82" fill="#f59e0b" opacity="0.82" transform="rotate(-128)" />
            <ellipse cx="-62" cy="-52" rx="42" ry="82" fill="#fb7185" opacity="0.82" transform="rotate(-64)" />
            <circle cx="0" cy="0" r="38" fill="#7c2d12" />
            <circle cx="0" cy="0" r="20" fill="#fed7aa" opacity="0.55" />
          </g>
        </g>
      )

    default:
      return (
        <g>
          <rect width="300" height="300" fill="#d8dce6" />
          <circle cx="150" cy="144" r="78" fill="#94a3b8" opacity="0.45" />
          <circle cx="150" cy="144" r="44" fill="#ffffff" opacity="0.6" />
        </g>
      )
  }
}
