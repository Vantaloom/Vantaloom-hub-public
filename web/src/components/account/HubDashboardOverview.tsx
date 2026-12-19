import { motion } from "motion/react"
import {
  Activity,
  ArrowUpRight,
  Laptop,
  Monitor,
  Network,
  Server,
  Smartphone,
  type LucideIcon,
} from "lucide-react"

import {
  CookieShapeSvg,
  PRISM_EASE_STANDARD,
  PrismCard,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import {
  formatRelativeTime,
  machineNetChips,
  microToUsd,
  type Machine,
  type OfficialCatalog,
  type User,
} from "../../lib/hubApi"

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

function RemainingPieChart({
  remainingRatio,
  color,
  size = 44,
}: {
  remainingRatio: number
  color: string
  size?: number
}) {
  const clamped = Math.max(0, Math.min(1, remainingRatio))
  const r = 10
  const circumference = 2 * Math.PI * r
  const dash = clamped * circumference

  return (
    <svg width={size} height={size} viewBox="0 0 40 40" className="-rotate-90 shrink-0" aria-hidden="true">
      <circle cx="20" cy="20" r="19" fill="#f1f2f5" />
      <motion.circle
        cx="20"
        cy="20"
        r={r}
        fill="transparent"
        stroke={color}
        strokeWidth="20"
        strokeDasharray={`${dash.toFixed(2)} ${circumference.toFixed(2)}`}
        initial={{ strokeDasharray: `0 ${circumference.toFixed(2)}` }}
        animate={{ strokeDasharray: `${dash.toFixed(2)} ${circumference.toFixed(2)}` }}
        transition={{ duration: 0.55, ease: PRISM_EASE_STANDARD }}
      />
      <circle cx="20" cy="20" r="6" fill="#ffffff" />
    </svg>
  )
}

export function HubDashboardOverview({
  user,
  machines,
  onlineMachines,
  catalog,
  onOpenMachines,
  onOpenTopology,
  onSelectMachine,
}: {
  user: User
  machines: Machine[]
  onlineMachines: Machine[]
  catalog: OfficialCatalog | null
  onOpenMachines: () => void
  onOpenTopology: () => void
  onSelectMachine: (machineId: string) => void
}) {
  const { locale, t } = useLocale()
  const sub = catalog?.subscription
  const w5h = sub?.window5h
  const w7d = sub?.window7d
  const w5hRemRatio = w5h && w5h.limitMicro > 0 ? w5h.remainingMicro / w5h.limitMicro : 0
  const w7dRemRatio = w7d && w7d.limitMicro > 0 ? w7d.remainingMicro / w7d.limitMicro : 0
  const w5hRemPct = Math.round(w5hRemRatio * 100)
  const w7dRemPct = Math.round(w7dRemRatio * 100)

  const renderQuotaStrip = (
    title: string,
    remainingMicro: number,
    limitMicro: number,
    resetsAt: string | null | undefined,
    remRatio: number,
    remPct: number,
    color: string,
  ) => (
    <PrismCard className="flex h-[82px] items-center justify-between gap-4 px-5">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <span className="text-[13px] font-semibold text-[#141416]">{title}</span>
          {resetsAt && (
            <span className="text-[11px] text-[#8e8e94]">
              {formatRelativeTime(resetsAt, locale)}
              {t(" reset", "重置")}
            </span>
          )}
        </div>
        <div className="mt-1 flex items-baseline gap-1.5 font-mono">
          <span className="text-[18px] font-bold tracking-[-0.02em] text-[#141416]">
            {microToUsd(remainingMicro)}
          </span>
          <span className="text-[11.5px] text-[#8e8e94]">/ {microToUsd(limitMicro)}</span>
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2.5">
        <div className="text-right">
          <p className="font-mono text-[14px] font-bold leading-none" style={{ color }}>
            {remPct}%
          </p>
          <p className="mt-0.5 text-[10.5px] text-[#8e8e94]">{t("left", "剩余")}</p>
        </div>
        <RemainingPieChart remainingRatio={remRatio} color={color} size={46} />
      </div>
    </PrismCard>
  )

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        <PrismCard className="relative flex min-h-[190px] flex-col justify-between overflow-hidden p-5 sm:p-6 lg:col-span-7">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -right-14 -top-16 h-[240px] w-[240px] text-[#e85d2a]/[0.095]"
          >
            <CookieShapeSvg lobes={12} className="h-full w-full" />
          </div>

          <div className="relative flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#71717a]">
              <Activity className="h-3.5 w-3.5 text-[#e85d2a]" />
              <span>{t("Hub Presence", "Hub 设备接入")}</span>
            </span>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-[#1f7a4c]">
              <span className="h-1.5 w-1.5 rounded-full bg-[#1f7a4c]" />
              <span>
                {onlineMachines.length > 0
                  ? t(`${onlineMachines.length} connected`, `已连接 ${onlineMachines.length} 台`)
                  : t("No machines online", "暂无在线设备")}
              </span>
            </span>
          </div>

          <div className="relative my-2 min-w-0">
            <h2 className="truncate text-[22px] font-semibold leading-tight tracking-[-0.025em] text-[#141416] sm:text-[26px]">
              {onlineMachines.length > 0
                ? `${onlineMachines.length} / ${machines.length} ${t("Linked to Hub", "台已连入 Hub")}`
                : t("Hub Standby", "Hub 待机")}
            </h2>
            <p className="mt-1 truncate text-[12px] text-[#71717a]">
              {user.name} · {user.email}
            </p>
          </div>

          <div className="relative flex flex-wrap items-center gap-x-6 gap-y-1 text-[11.5px] text-[#71717a]">
            <div>
              <span className="block text-[10.5px] text-[#9a9aa0]">{t("Active Plan", "当前方案")}</span>
              <span className="font-semibold text-[#141416]">
                {sub?.active && sub.plan ? sub.plan.name : t("Free", "免费版")}
              </span>
            </div>
            <div>
              <span className="block text-[10.5px] text-[#9a9aa0]">{t("Search Balance", "搜索余额")}</span>
              <span className="font-mono font-semibold text-[#1f7a4c]">
                {microToUsd(catalog?.balanceMicro ?? 0)}
              </span>
            </div>
          </div>
        </PrismCard>

        <PrismCard className="flex min-h-[190px] flex-col justify-between p-5 sm:p-6 lg:col-span-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#141416]">
                <Network className="h-3.5 w-3.5 text-[#1f7a4c]" />
                <span>{t("Directional Mesh Topology", "有向单向组网拓扑")}</span>
              </span>
              <span className="rounded-full bg-[#f4f5f7] px-2.5 py-0.5 font-mono text-[10.5px] font-semibold text-[#52525b]">
                LoomNet 1.0
              </span>
            </div>
            <p className="mt-2.5 text-[13px] leading-[1.6] text-[#52525b]">
              {t(
                "Devices default to isolated islands. Drag from A to B on the Topology canvas to grant unidirectional access or route through jump-hosts.",
                "默认每台设备都是独立孤岛。在拓扑画布按住 A 拖向 B 即可建立单向访问，支持离线内网设备经跳板节点接入。",
              )}
            </p>
          </div>

          <div className="mt-4 flex items-center justify-between gap-3">
            <span className="font-mono text-[12px] text-[#71717a]">
              {t(`${machines.length} registered nodes`, `共 ${machines.length} 台绑定设备`)}
            </span>
            <button
              type="button"
              onClick={onOpenTopology}
              className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a]"
            >
              <span>{t("Open Topology Graph", "进入设备拓扑")}</span>
              <ArrowUpRight className="h-3.5 w-3.5" />
            </button>
          </div>
        </PrismCard>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {renderQuotaStrip(
          t("5h Quota", "5 小时额度"),
          w5h?.remainingMicro ?? 0,
          w5h?.limitMicro ?? 0,
          w5h?.resetsAt,
          w5hRemRatio,
          w5hRemPct,
          VTL_PALETTE.vermilion,
        )}
        {renderQuotaStrip(
          t("7d Quota", "7 天额度"),
          w7d?.remainingMicro ?? 0,
          w7d?.limitMicro ?? 0,
          w7d?.resetsAt,
          w7dRemRatio,
          w7dRemPct,
          VTL_PALETTE.emerald,
        )}
      </div>

      <PrismCard className="overflow-hidden">
        <div className="flex items-center justify-between border-b border-black/[0.05] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <h3 className="text-[14px] font-semibold text-[#141416]">
              {t("Online Machines", "当前在线机器")}
            </h3>
            <span className="rounded-full bg-emerald-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-[#1f7a4c]">
              {onlineMachines.length}
            </span>
          </div>
          <button
            type="button"
            onClick={onOpenMachines}
            className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#141416] transition hover:opacity-70"
          >
            <span>{t("All", "全部")}</span>
            <ArrowUpRight className="h-3.5 w-3.5" />
          </button>
        </div>

        {onlineMachines.length === 0 ? (
          <div className="px-5 py-10 text-center text-[13px] text-[#8e8e94]">
            {t("No machines online", "暂无在线机器")}
          </div>
        ) : (
          <div className="divide-y divide-black/[0.05]">
            {onlineMachines.map((m) => {
              const OsIcon = platformIcon(m.platform)
              const activeChips = (machineNetChips(m, locale) ?? []).filter((c) => c.active > 0)
              return (
                <div
                  key={m.id}
                  className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 transition hover:bg-[#fafafa]"
                >
                  <button
                    type="button"
                    onClick={() => {
                      onSelectMachine(m.id)
                      onOpenMachines()
                    }}
                    className="flex min-w-0 flex-1 items-center gap-3 text-left"
                  >
                    <span className="relative flex h-9.5 w-9.5 shrink-0 items-center justify-center rounded-[12px] bg-[#f4f5f7] text-[#141416]">
                      <OsIcon className="h-4.5 w-4.5" />
                      <span className="absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full bg-[#1f7a4c] ring-2 ring-white" />
                    </span>
                    <div className="min-w-0">
                      <p className="truncate text-[14px] font-semibold text-[#141416]">{m.name}</p>
                      <p className="truncate font-mono text-[11.5px] text-[#71717a]">
                        {m.platform} · {m.arch} · {m.localIp}
                      </p>
                    </div>
                  </button>

                  <div className="flex shrink-0 items-center gap-2">
                    {activeChips.map((c) => (
                      <span
                        key={c.key}
                        className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                          c.key === "direct"
                            ? "bg-emerald-50 text-[#1f7a4c]"
                            : "bg-blue-50 text-[#1c57e8]"
                        }`}
                      >
                        {c.label} {c.active}
                      </span>
                    ))}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </PrismCard>
    </div>
  )
}
