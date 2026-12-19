import { useMemo, useState } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Check,
  Edit3,
  Laptop,
  Monitor,
  Network,
  Search,
  Server,
  Smartphone,
  Trash2,
  X,
  type LucideIcon,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { PrismCard, PrismSelect, VTL_PALETTE } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import {
  formatRelativeTime,
  machineNetChips,
  pathLabel,
  type Machine,
} from "../../lib/hubApi"

function platformIcon(platform: string): LucideIcon {
  const p = platform.toLowerCase()
  if (p === "android" || p === "ios") return Smartphone
  if (p === "darwin" || p === "macos") return Laptop
  if (p === "linux") return Server
  return Monitor
}

export function HubMachinesView({
  machines,
  selectedMachineId,
  isMobileSplit,
  machineBusy,
  onSelectMachineId,
  onRenameMachine,
  onDeleteMachine,
  onOpenTopology,
}: {
  machines: Machine[]
  selectedMachineId: string | null
  isMobileSplit: boolean
  machineBusy: boolean
  onSelectMachineId: (id: string) => void
  onRenameMachine: (id: string, name: string) => Promise<void>
  onDeleteMachine: (id: string) => Promise<void>
  onOpenTopology: () => void
}) {
  const { locale, t } = useLocale()
  const [machineQuery, setMachineQuery] = useState("")
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameDraft, setRenameDraft] = useState("")

  const filteredMachines = useMemo(() => {
    const q = machineQuery.trim().toLowerCase()
    if (!q) return machines
    return machines.filter((m) =>
      [m.name, m.platform, m.arch, m.localIp, m.publicIp ?? ""].join(" ").toLowerCase().includes(q),
    )
  }, [machines, machineQuery])

  const selectedMachine = useMemo(
    () => machines.find((m) => m.id === selectedMachineId) ?? filteredMachines[0] ?? null,
    [machines, selectedMachineId, filteredMachines],
  )

  const renderMachineDetailBody = (machine: Machine) => (
    <motion.div
      key={machine.id}
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, y: -4 }}
      transition={{ duration: 0.2, ease: EASE_GALLERY }}
      className="space-y-5"
    >
      <div className="flex flex-col gap-3 border-b border-black/[0.06] pb-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 flex-1">
          {renamingId === machine.id ? (
            <div className="flex items-center gap-2">
              <input
                autoFocus
                maxLength={64}
                value={renameDraft}
                onChange={(e) => setRenameDraft(e.target.value)}
                className="h-9 flex-1 rounded-[10px] border border-[#141416] px-3 text-[14px] font-semibold outline-none"
              />
              <button
                type="button"
                disabled={machineBusy || !renameDraft.trim()}
                onClick={async () => {
                  await onRenameMachine(machine.id, renameDraft)
                  setRenamingId(null)
                }}
                className="inline-flex h-9 items-center gap-1 rounded-[10px] bg-[#141416] px-3 text-[12px] font-semibold text-white disabled:opacity-50"
              >
                <Check className="h-3.5 w-3.5" />
                <span>{t("Save", "保存")}</span>
              </button>
              <button
                type="button"
                onClick={() => setRenamingId(null)}
                className="text-[12px] text-[#71717a]"
              >
                {t("Cancel", "取消")}
              </button>
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <h2 className="truncate text-[20px] font-semibold tracking-[-0.02em] text-[#141416]">
                {machine.name}
              </h2>
              <span
                className={`shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  machine.status === "online"
                    ? "bg-emerald-50 text-[#1f7a4c]"
                    : "bg-black/[0.06] text-[#71717a]"
                }`}
              >
                {machine.status === "online" ? t("Online", "在线") : t("Offline", "离线")}
              </span>
            </div>
          )}
          <p className="mt-1 font-mono text-[12px] text-[#71717a]">
            {machine.id} · {machine.platform} / {machine.arch}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={onOpenTopology}
            className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#141416] px-3.5 text-[12px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Network className="h-3.5 w-3.5" />
            <span>{t("Topology", "设备拓扑")}</span>
          </button>
          <button
            type="button"
            onClick={() => {
              setRenamingId(machine.id)
              setRenameDraft(machine.name)
            }}
            className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-medium text-[#141416] transition hover:bg-black/[0.08]"
          >
            <Edit3 className="h-3.5 w-3.5" />
            <span>{t("Rename", "重命名")}</span>
          </button>
          <button
            type="button"
            disabled={machineBusy}
            onClick={() => void onDeleteMachine(machine.id)}
            className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-rose-50 px-3.5 text-[12px] font-medium text-rose-700 transition hover:bg-rose-100 disabled:opacity-50"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>{t("Remove", "移除")}</span>
          </button>
        </div>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        <div className="rounded-[16px] bg-[#f4f5f7] p-3">
          <p className="text-[11px] text-[#8e8e94]">{t("Local IP", "内网 IP")}</p>
          <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
            {machine.localIp || "—"}
          </p>
        </div>
        <div className="rounded-[16px] bg-[#f4f5f7] p-3">
          <p className="text-[11px] text-[#8e8e94]">{t("Public IP", "外网 IP")}</p>
          <p className="mt-0.5 font-mono text-[13px] font-semibold text-[#141416]">
            {machine.publicIp || "—"}
          </p>
        </div>
        <div className="rounded-[16px] bg-[#f4f5f7] p-3">
          <p className="text-[11px] text-[#8e8e94]">{t("Heartbeat", "最近心跳")}</p>
          <p className="mt-0.5 text-[13px] font-semibold text-[#141416]">
            {formatRelativeTime(machine.lastHeartbeat, locale)}
          </p>
        </div>
      </div>

      <div>
        <h3 className="mb-2.5 text-[13px] font-semibold text-[#141416]">
          {t("LoomNet Direct & P2P Status", "LoomNet 直连与 P2P 链路概况")}
        </h3>
        {machine.status !== "online" ? (
          <div className="rounded-[16px] bg-[#f4f5f7] p-4 text-[12.5px] text-[#71717a]">
            {t("Machine is currently offline.", "当前设备处于离线状态。")}
          </div>
        ) : !machine.netStatus ? (
          <div className="rounded-[16px] bg-[#f4f5f7] p-4 text-[12.5px] text-[#71717a]">
            {t("Runtime has not reported telemetry yet.", "该设备尚未上报连接状态。")}
          </div>
        ) : (
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              {(machineNetChips(machine, locale) ?? [])
                .filter((chip) => chip.key !== "relay")
                .map((chip) => (
                  <div key={chip.key} className="rounded-[16px] bg-[#f4f5f7] p-3">
                    <div className="flex items-center justify-between">
                      <span className="text-[12.5px] font-semibold text-[#141416]">{chip.label}</span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                          chip.active > 0
                            ? "bg-emerald-50 text-[#1f7a4c]"
                            : chip.available
                              ? "bg-white text-[#52525b]"
                              : "bg-amber-50 text-amber-700"
                        }`}
                      >
                        {chip.active > 0
                          ? `${chip.active} ${t("active", "活跃")}`
                          : chip.available
                            ? t("Ready", "可用")
                            : t("Unavailable", "不可用")}
                      </span>
                    </div>
                    {chip.reason && (
                      <p className="mt-1.5 text-[11px] leading-[1.45] text-[#71717a]">{chip.reason}</p>
                    )}
                  </div>
                ))}
            </div>

            {(machine.netStatus.links?.length ?? 0) > 0 && (
              <div className="overflow-hidden rounded-[16px] border border-black/[0.06]">
                <table className="w-full border-collapse text-left text-[12px]">
                  <thead>
                    <tr className="border-b border-black/[0.05] bg-[#f4f5f7] text-[#71717a]">
                      <th className="px-3.5 py-2 font-semibold">{t("Peer", "对端设备")}</th>
                      <th className="px-3.5 py-2 font-semibold">{t("Path", "当前路径")}</th>
                      <th className="px-3.5 py-2 font-semibold">{t("Via", "通道详情")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {(machine.netStatus.links ?? []).map((lk, idx) => (
                      <tr key={`${lk.peer}-${idx}`}>
                        <td className="px-3.5 py-2.5 font-semibold text-[#141416]">{lk.peer}</td>
                        <td className="px-3.5 py-2.5">
                          <span className="rounded-full bg-[#e85d2a]/10 px-2 py-0.5 text-[11px] font-medium text-[#e85d2a]">
                            {pathLabel(lk.path, locale)}
                          </span>
                        </td>
                        <td className="px-3.5 py-2.5 font-mono text-[#52525b]">{lk.via || "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
      </div>
    </motion.div>
  )

  if (isMobileSplit) {
    return (
      <div className="flex min-h-[calc(100vh-230px)] flex-col gap-3.5">
        <PrismSelect
          value={selectedMachine?.id ?? ""}
          onChange={(id) => {
            onSelectMachineId(id)
            setRenamingId(null)
          }}
          prefixLabel={t("Machine", "当前机器")}
          ariaLabel={t("Select machine", "选择机器")}
          className="w-full"
          options={machines.map((m) => ({
            value: m.id,
            label: m.name,
            dotColor: m.status === "online" ? VTL_PALETTE.emerald : "#a1a1aa",
            meta: `${m.platform} · ${m.arch}`,
          }))}
        />
        <PrismCard className="flex min-h-[380px] flex-1 flex-col overflow-hidden p-5">
          <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto">
            <AnimatePresence mode="wait" initial={false}>
              {selectedMachine ? (
                renderMachineDetailBody(selectedMachine)
              ) : (
                <div className="flex h-full min-h-[260px] flex-col items-center justify-center text-center text-[13px] text-[#8e8e94]">
                  <Monitor className="mb-2 h-8 w-8 opacity-40" />
                  <p>{t("No machines available.", "暂无机器。")}</p>
                </div>
              )}
            </AnimatePresence>
          </div>
        </PrismCard>
      </div>
    )
  }

  return (
    <div className="grid h-[calc(100vh-166px)] min-h-[460px] grid-cols-12 gap-4">
      <PrismCard className="col-span-5 flex h-full flex-col overflow-hidden p-3.5">
        <label className="mb-3 flex h-10 shrink-0 items-center rounded-[14px] bg-[#f4f5f7] px-3 text-[12.5px] focus-within:bg-white focus-within:ring-1 focus-within:ring-black/15">
          <Search className="mr-2 h-3.5 w-3.5 text-[#8e8e94]" />
          <input
            value={machineQuery}
            onChange={(e) => setMachineQuery(e.target.value)}
            placeholder={t("Filter machines by name, OS, IP...", "筛选设备名、系统或 IP...")}
            className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
          />
          {machineQuery && (
            <button type="button" onClick={() => setMachineQuery("")} className="text-[#8e8e94]" aria-label={t("Clear filter", "清除筛选")}>
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </label>

        <div className="no-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
          {filteredMachines.map((m) => {
            const selected = selectedMachine?.id === m.id
            const OsIcon = platformIcon(m.platform)
            return (
              <motion.button
                key={m.id}
                type="button"
                whileTap={{ scale: 0.985 }}
                onClick={() => {
                  onSelectMachineId(m.id)
                  setRenamingId(null)
                }}
                className={`flex w-full items-center justify-between gap-2.5 rounded-[18px] p-3 text-left transition ${
                  selected
                    ? "bg-[#1f7a4c]/[0.09] ring-1 ring-[#1f7a4c]/30"
                    : "bg-[#f4f5f7]/75 hover:bg-[#f4f5f7]"
                }`}
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <span className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px] bg-white text-[#141416] shadow-xs">
                    <OsIcon className="h-4 w-4" />
                    <span
                      className={`absolute -bottom-0.5 -right-0.5 h-2.5 w-2.5 rounded-full ring-2 ring-white ${
                        m.status === "online" ? "bg-[#1f7a4c]" : "bg-[#a1a1aa]"
                      }`}
                    />
                  </span>
                  <div className="min-w-0">
                    <p className="truncate text-[13.5px] font-semibold text-[#141416]">{m.name}</p>
                    <p className="truncate font-mono text-[11px] text-[#71717a]">
                      {m.platform} · {m.arch} · {m.publicIp || m.localIp}
                    </p>
                  </div>
                </div>

                <span
                  className={`shrink-0 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                    m.status === "online" ? "bg-emerald-50 text-[#1f7a4c]" : "bg-black/[0.06] text-[#71717a]"
                  }`}
                >
                  {m.status === "online" ? t("Online", "在线") : t("Offline", "离线")}
                </span>
              </motion.button>
            )
          })}
        </div>
      </PrismCard>

      <PrismCard className="col-span-7 flex h-full flex-col overflow-hidden p-6">
        <div className="no-scrollbar min-h-0 flex-1 overflow-y-auto">
          <AnimatePresence mode="wait" initial={false}>
            {selectedMachine ? (
              renderMachineDetailBody(selectedMachine)
            ) : (
              <div className="flex h-full flex-col items-center justify-center text-center text-[13px] text-[#8e8e94]">
                <Monitor className="mb-2 h-8 w-8 opacity-40" />
                <p>{t("Select a machine to inspect.", "选择一台机器以查看详情。")}</p>
              </div>
            )}
          </AnimatePresence>
        </div>
      </PrismCard>
    </div>
  )
}
