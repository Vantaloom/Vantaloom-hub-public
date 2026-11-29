import {
  BookOpen,
  Code2,
  Compass,
  FlaskConical,
  Gauge,
  Lock,
  Palette,
  Rocket,
  Search,
  ShieldCheck,
  Sparkles,
  Workflow,
  type LucideIcon,
} from "lucide-react"

import { useLocale } from "../../i18n/LocaleContext"

export type AgentRoleId =
  | "architect"
  | "builder"
  | "reviewer"
  | "planner"
  | "tester"
  | "deployer"
  | "researcher"
  | "designer"
  | "docs"
  | "security"
  | "bench"
  | "curator"

export interface AgentRoleMeta {
  id: AgentRoleId
  name: string
  nameZh: string
  bg: string
  icon: LucideIcon
}

export const AGENT_ROLES: Record<AgentRoleId, AgentRoleMeta> = {
  // 主工程文件夹 6 位核心协同智能体（纯哑光平面色卡，零塑料高光）
  architect: {
    id: "architect",
    name: "Architect",
    nameZh: "架构师",
    bg: "#1c1d21",
    icon: Compass,
  },
  builder: {
    id: "builder",
    name: "Builder",
    nameZh: "构建者",
    bg: "#e85d2a",
    icon: Code2,
  },
  reviewer: {
    id: "reviewer",
    name: "Reviewer",
    nameZh: "审查官",
    bg: "#266b46",
    icon: ShieldCheck,
  },
  planner: {
    id: "planner",
    name: "Planner",
    nameZh: "规划师",
    bg: "#e5a00d",
    icon: Workflow,
  },
  tester: {
    id: "tester",
    name: "Tester",
    nameZh: "测试员",
    bg: "#d6362b",
    icon: FlaskConical,
  },
  deployer: {
    id: "deployer",
    name: "Deployer",
    nameZh: "发布者",
    bg: "#1c57e8",
    icon: Rocket,
  },

  // 第二个工程（Sandbox）切换时展示的 6 位专项智能体
  researcher: {
    id: "researcher",
    name: "Researcher",
    nameZh: "研究员",
    bg: "#5b21b6",
    icon: Search,
  },
  designer: {
    id: "designer",
    name: "Designer",
    nameZh: "设计师",
    bg: "#be185d",
    icon: Palette,
  },
  docs: {
    id: "docs",
    name: "Docs",
    nameZh: "文档官",
    bg: "#0f766e",
    icon: BookOpen,
  },
  security: {
    id: "security",
    name: "Security",
    nameZh: "安全审计",
    bg: "#334155",
    icon: Lock,
  },
  bench: {
    id: "bench",
    name: "Bench",
    nameZh: "性能压测",
    bg: "#b45309",
    icon: Gauge,
  },
  curator: {
    id: "curator",
    name: "Curator",
    nameZh: "策展人",
    bg: "#0369a1",
    icon: Sparkles,
  },
}

/**
 * 极致纯粹的平面纯色 + 白色居中图标智能体卡片：
 * 彻底移除渐变光泽、内描边与投影，呈现克制的哑光平面印刷色卡质感。
 */
export function AgentRoleCard({
  role,
  className = "",
  compact = false,
}: {
  role: AgentRoleId
  className?: string
  compact?: boolean
}) {
  const { isZh } = useLocale()
  const meta = AGENT_ROLES[role]
  const Icon = meta.icon

  return (
    <div
      style={{ backgroundColor: meta.bg }}
      className={`relative flex select-none flex-col items-center justify-center overflow-hidden text-white ${className}`}
    >
      <Icon
        className={
          compact
            ? "h-[34%] w-[34%] text-white"
            : "h-[54px] w-[54px] text-white"
        }
        strokeWidth={1.65}
      />

      <span
        className={`pointer-events-none absolute inset-x-0 text-center font-medium tracking-[-0.015em] text-white/90 ${
          compact ? "bottom-[9%] text-[clamp(9px,0.85vw,12px)]" : "bottom-4 text-[13px]"
        }`}
      >
        {isZh ? meta.nameZh : meta.name}
      </span>
    </div>
  )
}
