import { useState } from "react"
import { Plus } from "lucide-react"

import { useLocale } from "../../i18n/LocaleContext"
import { AgentRoleCard, type AgentRoleId } from "./AgentRoleCard"

// 严格对应 JourneyToFolder.tsx 6 张飞卡落入 3×2 网格的精确槽位，实现零闪烁 1:1 交棒
const PROJECT_AGENTS: AgentRoleId[] = [
  "builder",
  "reviewer",
  "planner",
  "architect",
  "tester",
  "deployer",
]

const SANDBOX_AGENTS: AgentRoleId[] = [
  "researcher",
  "designer",
  "docs",
  "security",
  "bench",
  "curator",
]

interface UnifiedFolderCardProps {
  cardsOpacity?: number
  className?: string
}

/**
 * 单一整体「工程」文件夹组件（严格保留 99.06% 外框 + 黑色斜切折页几何结构一像素不变）：
 * - 顶层白条 Sandbox + Create；
 * - 中层黑色斜切角 Project 标签；
 * - 下层白色卡槽 3×2 网格（6 位纯色+白色图标智能体归入同一工程，桌面与手机端共用同一完整单元，绝不散开）。
 */
export function UnifiedFolderCard({ cardsOpacity = 1, className = "" }: UnifiedFolderCardProps) {
  const { t } = useLocale()
  const [activeTab, setActiveTab] = useState<"project" | "sandbox">("project")
  const agents = activeTab === "project" ? PROJECT_AGENTS : SANDBOX_AGENTS

  return (
    <div
      className={`relative aspect-[606/509] w-full overflow-hidden rounded-[22px] bg-white shadow-[0_2px_6px_-4px_rgba(15,15,20,0.04)] ${className}`}
    >
      {/* ── Row 1: Sandbox + Create 顶栏 (11.00% 高度) ── */}
      <div className="relative z-10 flex h-[11.0%] items-center justify-between px-[4.2%]">
        <button
          type="button"
          onClick={() => setActiveTab("sandbox")}
          className={`text-[clamp(15px,1.55vw,21px)] font-semibold tracking-[-0.028em] transition-colors ${
            activeTab === "sandbox" ? "text-[#141416]" : "text-[#141416]/85 hover:text-[#141416]"
          }`}
        >
          {t("Sandbox", "实验沙盒")}
        </button>

        <button
          type="button"
          onClick={() => setActiveTab((tab) => (tab === "project" ? "sandbox" : "project"))}
          className="inline-flex h-[56%] items-center gap-1.5 rounded-full bg-[#f4f4f5] px-3.5 text-[clamp(10.5px,0.92vw,12px)] font-semibold text-[#141416] transition hover:bg-[#e8e8ec]"
        >
          <span className="flex h-3.5 w-3.5 items-center justify-center rounded-full bg-[#141416] text-white sm:h-4 sm:w-4">
            <Plus className="h-2.5 w-2.5" strokeWidth={2.5} />
          </span>
          {t("Create", "新建")}
        </button>
      </div>

      {/* ── Row 2: 黑色斜切角 Project 折页标签层 ── */}
      <div className="relative z-10 h-[16.5%] w-full">
        <svg
          viewBox="0 0 604 84"
          preserveAspectRatio="none"
          className="block h-full w-full"
          aria-hidden
        >
          <path
            d="M0,84 L0,18 Q0,0 18,0 L440,0 C454,0 462,4 472,14 L486,27 C493,31 500,32 512,32 L586,32 Q604,32 604,50 L604,84 Z"
            fill={activeTab === "project" ? "#141416" : "#27272a"}
          />
        </svg>

        <button
          type="button"
          onClick={() => setActiveTab("project")}
          className="absolute left-[4.2%] top-[16%] text-[clamp(15px,1.5vw,21px)] font-semibold tracking-[-0.025em] text-white"
        >
          {t("Project", "工程")}
        </button>
      </div>

      {/* ── Row 3: 整体嵌套 3×2 智能体工程卡槽 ── */}
      <div className="absolute inset-x-0 bottom-0 top-[23.58%] z-20 overflow-hidden rounded-t-[20px] bg-white">
        <div
          style={{ opacity: cardsOpacity }}
          className="grid h-full w-full grid-cols-3 grid-rows-2 gap-x-[3.8%] gap-y-[6.2%] transition-opacity duration-150"
        >
          {agents.map((role, i) => (
            <div
              key={`${activeTab}-${i}`}
              className="relative h-full w-full overflow-hidden rounded-[14px] sm:rounded-[18px]"
            >
              <AgentRoleCard role={role} compact className="h-full w-full" />
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
