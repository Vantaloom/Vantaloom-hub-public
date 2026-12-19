import { useMemo, useState } from "react"
import { motion } from "motion/react"
import {
  HardDrive,
  Laptop,
  Monitor,
  Plus,
  Search,
  Server,
  Smartphone,
  Trash2,
  Wallet,
  type LucideIcon,
} from "lucide-react"

import { HubUsageAnalytics } from "../account/HubUsageAnalytics"
import { EASE_GALLERY } from "../motion/BlurRevealText"
import { PRISM_EASE_STANDARD, PrismCard, VTL_PALETTE } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { formatRelativeTime, formatSafeDate, microToUsd } from "../../lib/hubApi"
import type {
  AdminBillingUserSummary,
  AdminMachine,
  AdminUserSubscriptionDetail,
} from "../../lib/adminApi"

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

function ProgressMeter({ used, limit, color }: { used: number; limit: number; color: string }) {
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-black/[0.06]">
      <motion.div
        initial={{ width: 0 }}
        animate={{ width: `${pct}%` }}
        transition={{ duration: 0.4, ease: EASE_GALLERY }}
        className="h-full rounded-full"
        style={{ backgroundColor: color }}
      />
    </div>
  )
}

export function AdminUserMachinesPanel({
  machines,
  onRequestUnbind,
}: {
  machines: AdminMachine[]
  onRequestUnbind: (machine: AdminMachine) => void
}) {
  const { locale, t } = useLocale()
  const [machineQuery, setMachineQuery] = useState("")
  const [selectedMachineId, setSelectedMachineId] = useState<string | null>(machines[0]?.id ?? null)

  const filteredMachines = useMemo(() => {
    const q = machineQuery.trim().toLowerCase()
    if (!q) return machines
    return machines.filter(
      (m) =>
        m.name.toLowerCase().includes(q) ||
        m.platform.toLowerCase().includes(q) ||
        m.localIp.toLowerCase().includes(q) ||
        (m.publicIp ?? "").toLowerCase().includes(q),
    )
  }, [machines, machineQuery])

  const selectedMachine =
    filteredMachines.find((m) => m.id === selectedMachineId) ?? filteredMachines[0] ?? null

  return (
    <div className="grid min-h-[430px] grid-cols-1 gap-4 lg:grid-cols-12">
      <PrismCard className="flex flex-col overflow-hidden p-3.5 lg:col-span-5">
        <label className="relative mb-2.5 block shrink-0">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[#8e8e94]" />
          <input
            value={machineQuery}
            onChange={(e) => setMachineQuery(e.target.value)}
            placeholder={t("Filter machines or IP...", "筛选机器名或 IP...")}
            className="h-9.5 w-full rounded-[12px] bg-[#f4f5f7] pl-8.5 pr-3 text-[12.5px] text-[#141416] outline-none focus:bg-white focus:ring-2 focus:ring-black/[0.08]"
          />
        </label>
        <div className="no-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto">
          {filteredMachines.map((m) => {
            const active = m.id === selectedMachine?.id
            const OsIcon = platformIcon(m.platform)
            return (
              <button
                key={m.id}
                type="button"
                onClick={() => setSelectedMachineId(m.id)}
                className={`flex w-full items-center gap-3 rounded-[16px] px-3 py-2.5 text-left transition ${
                  active ? "bg-[#141416] text-white" : "bg-[#fafafa] text-[#141416] hover:bg-black/[0.04]"
                }`}
              >
                <span
                  className={`relative flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px] ${
                    active ? "bg-white/15 text-white" : "bg-white text-[#141416] shadow-2xs"
                  }`}
                >
                  <OsIcon className="h-4 w-4" />
                  <span
                    className={`absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ${
                      active ? "ring-[#141416]" : "ring-white"
                    } ${m.status === "online" ? "bg-[#1f7a4c]" : "bg-[#a1a1aa]"}`}
                  />
                </span>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[13px] font-semibold">{m.name}</p>
                  <p className={`truncate font-mono text-[11px] ${active ? "text-white/65" : "text-[#8e8e94]"}`}>
                    {m.platform}/{m.arch} · {m.localIp}
                  </p>
                </div>
              </button>
            )
          })}
        </div>
      </PrismCard>

      <PrismCard className="p-6 lg:col-span-7">
        {selectedMachine ? (
          <div className="space-y-4">
            <div className="flex flex-wrap items-start justify-between gap-3 border-b border-black/[0.06] pb-4">
              <div>
                <h3 className="text-[19px] font-semibold text-[#141416]">{selectedMachine.name}</h3>
                <p className="mt-0.5 font-mono text-[12px] text-[#71717a]">
                  {selectedMachine.id} · {selectedMachine.platform}/{selectedMachine.arch}
                </p>
              </div>
              <button
                type="button"
                onClick={() => onRequestUnbind(selectedMachine)}
                className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-rose-50 px-3.5 text-[12px] font-semibold text-rose-700 hover:bg-rose-100"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>{t("Force Unbind", "强制下线并解绑")}</span>
              </button>
            </div>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              <div className="rounded-[14px] bg-[#f4f5f7] p-3">
                <p className="text-[11px] text-[#8e8e94]">{t("Local IP", "内网 IP")}</p>
                <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">{selectedMachine.localIp || "—"}</p>
              </div>
              <div className="rounded-[14px] bg-[#f4f5f7] p-3">
                <p className="text-[11px] text-[#8e8e94]">{t("Public IP", "外网 IP")}</p>
                <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">{selectedMachine.publicIp || "—"}</p>
              </div>
              <div className="rounded-[14px] bg-[#f4f5f7] p-3">
                <p className="text-[11px] text-[#8e8e94]">{t("Heartbeat", "最近心跳")}</p>
                <p className="mt-0.5 text-[13px] font-semibold text-[#141416]">
                  {formatRelativeTime(selectedMachine.lastHeartbeat, locale)}
                </p>
              </div>
            </div>
          </div>
        ) : (
          <div className="flex h-full min-h-[220px] flex-col items-center justify-center text-[#8e8e94]">
            <HardDrive className="h-8 w-8 opacity-35" />
            <p className="mt-2.5 text-[13px]">{t("No bound machines", "暂无已绑定机器")}</p>
          </div>
        )}
      </PrismCard>
    </div>
  )
}

export function AdminUserUsagePanel({
  userId,
  billing,
  subDetail,
  onOpenGrantModal,
  onOpenBalanceModal,
}: {
  userId: string
  billing: AdminBillingUserSummary | undefined
  subDetail: AdminUserSubscriptionDetail | null
  onOpenGrantModal: () => void
  onOpenBalanceModal: (dir: 1 | -1) => void
}) {
  const { locale, t } = useLocale()
  const [billingSubTab, setBillingSubTab] = useState<"usage" | "plans">("usage")
  const sub = subDetail?.subscription
  const plan = sub?.plan ?? null

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-full bg-white p-1 shadow-[0_4px_14px_-8px_rgba(24,24,27,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "usage", label: t("Usage & Logs (7d)", "用量明细（近 7 天）") },
              { id: "plans", label: t("Plans & Balance", "套餐额度与调账") },
            ] as const
          ).map((tab) => {
            const active = billingSubTab === tab.id
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setBillingSubTab(tab.id)}
                className={`relative rounded-full px-4 py-1.5 text-[12.5px] font-semibold transition-colors ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="admin-user-billing-mode"
                    transition={{ duration: 0.2, ease: PRISM_EASE_STANDARD }}
                    className="absolute inset-0 rounded-full bg-[#141416]"
                  />
                )}
                <span className="relative z-10">{tab.label}</span>
              </button>
            )
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={onOpenGrantModal}
            className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#141416] px-3.5 text-[12px] font-semibold text-white hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Grant / Renew Plan", "发放 / 续期套餐")}</span>
          </button>
          <button
            type="button"
            onClick={() => onOpenBalanceModal(1)}
            className="inline-flex h-8.5 items-center gap-1 rounded-full bg-emerald-50 px-3.5 text-[12px] font-semibold text-[#1f7a4c] hover:bg-emerald-100"
          >
            <Wallet className="h-3.5 w-3.5" />
            <span>{t("Credit", "加款")}</span>
          </button>
          <button
            type="button"
            onClick={() => onOpenBalanceModal(-1)}
            className="inline-flex h-8.5 items-center gap-1 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#52525b] hover:bg-black/[0.08]"
          >
            <span>{t("Debit", "扣款")}</span>
          </button>
        </div>
      </div>

      {billingSubTab === "usage" ? (
        <HubUsageAnalytics adminUserId={userId} />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <PrismCard className="p-5 lg:col-span-2">
            <h3 className="text-[20px] font-bold text-[#141416]">
              {sub?.active && plan ? plan.name : t("No active subscription", "暂无有效订阅")}
            </h3>
            {sub?.expiresAt && (
              <p className="mt-0.5 font-mono text-[12px] text-[#71717a]">
                {t("Expires", "到期时间")} {formatSafeDate(sub.expiresAt, locale)}
              </p>
            )}
            {sub?.active && (sub.window5h || sub.window7d) && (
              <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
                {sub.window5h && (
                  <div className="rounded-[16px] bg-[#fafafa] p-4">
                    <div className="mb-2 flex items-center justify-between text-[12px]">
                      <span className="font-semibold text-[#52525b]">5h</span>
                      <span className="font-mono font-bold text-[#141416]">
                        {microToUsd(sub.window5h.usedMicro)} / {microToUsd(sub.window5h.limitMicro)}
                      </span>
                    </div>
                    <ProgressMeter used={sub.window5h.usedMicro} limit={sub.window5h.limitMicro} color={VTL_PALETTE.vermilion} />
                  </div>
                )}
                {sub.window7d && (
                  <div className="rounded-[16px] bg-[#fafafa] p-4">
                    <div className="mb-2 flex items-center justify-between text-[12px]">
                      <span className="font-semibold text-[#52525b]">7d</span>
                      <span className="font-mono font-bold text-[#141416]">
                        {microToUsd(sub.window7d.usedMicro)} / {microToUsd(sub.window7d.limitMicro)}
                      </span>
                    </div>
                    <ProgressMeter used={sub.window7d.usedMicro} limit={sub.window7d.limitMicro} color={VTL_PALETTE.emerald} />
                  </div>
                )}
              </div>
            )}
          </PrismCard>
          <PrismCard className="p-5">
            <p className="text-[11.5px] font-semibold uppercase tracking-[0.06em] text-[#8e8e94]">
              {t("Balance", "账户余额")}
            </p>
            <p className="mt-2 font-mono text-[32px] font-bold text-[#141416]">
              {microToUsd(billing?.balanceMicro ?? 0)}
            </p>
          </PrismCard>
        </div>
      )}
    </div>
  )
}
