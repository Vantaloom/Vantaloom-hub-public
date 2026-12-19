import { motion } from "motion/react"
import { ArrowLeft, Check, RefreshCw, Shield } from "lucide-react"

import { PRISM_SPRING_PRESS } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import type { TelemetryReport } from "../../lib/adminApi"
import type { User } from "../../lib/hubApi"

export function AccountConsoleHeader({
  effectiveMode,
  activeTitle,
  drilledAdminUser,
  onClearDrilledUser,
  drilledTelemetryReport,
  onClearDrilledReport,
  refreshing,
  onRefresh,
}: {
  effectiveMode: "user" | "admin"
  activeTitle: string | undefined
  drilledAdminUser: User | null
  onClearDrilledUser: () => void
  drilledTelemetryReport: TelemetryReport | null
  onClearDrilledReport: () => void
  refreshing: boolean
  onRefresh: () => void
}) {
  const { t } = useLocale()

  return (
    <div className="mb-4 flex items-start justify-between gap-3 sm:items-center">
      {drilledAdminUser ? (
        <div className="flex min-w-0 flex-wrap items-center gap-2.5 sm:gap-3">
          <motion.button
            type="button"
            whileTap={{ scale: 0.94 }}
            transition={PRISM_SPRING_PRESS}
            onClick={onClearDrilledUser}
            className="inline-flex h-9.5 shrink-0 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[13px] font-semibold text-white shadow-[0_8px_20px_-8px_rgba(20,20,22,0.45)] transition hover:bg-[#27272a]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>{t("Back to Users", "返回用户列表")}</span>
          </motion.button>
          <div className="min-w-0">
            <h1 className="truncate text-[18px] font-bold leading-tight tracking-[-0.02em] text-[#141416] sm:text-[21px]">
              {drilledAdminUser.name}
            </h1>
            <p className="truncate font-mono text-[11px] text-[#71717a]">{drilledAdminUser.email}</p>
          </div>
        </div>
      ) : drilledTelemetryReport ? (
        <div className="flex min-w-0 flex-wrap items-center gap-2.5 sm:gap-3">
          <motion.button
            type="button"
            whileTap={{ scale: 0.94 }}
            transition={PRISM_SPRING_PRESS}
            onClick={onClearDrilledReport}
            className="inline-flex h-9.5 shrink-0 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[13px] font-semibold text-white shadow-[0_8px_20px_-8px_rgba(20,20,22,0.45)] transition hover:bg-[#27272a]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>{t("Back to Diagnostics", "返回诊断列表")}</span>
          </motion.button>
          <div className="min-w-0">
            <h1 className="truncate font-mono text-[17px] font-bold leading-tight tracking-[-0.02em] text-[#141416] sm:text-[20px]">
              {drilledTelemetryReport.id}
            </h1>
          </div>
        </div>
      ) : (
        <div className="flex min-w-0 items-center gap-2.5">
          <h1 className="truncate text-[22px] font-semibold tracking-[-0.025em] text-[#141416] md:text-[25px]">
            {activeTitle}
          </h1>
          {effectiveMode === "admin" && (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#141416] px-2.5 py-0.5 font-mono text-[10.5px] font-semibold tracking-[0.04em] text-white">
              <Shield className="h-3 w-3 text-[#e85d2a]" />
              <span>{t("Admin", "管理后台")}</span>
            </span>
          )}
        </div>
      )}

      <motion.button
        type="button"
        whileTap={{ scale: 0.9 }}
        transition={PRISM_SPRING_PRESS}
        onClick={onRefresh}
        disabled={refreshing}
        aria-label={t("Sync status", "刷新状态")}
        className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-emerald-100/90 text-[#1f7a4c] shadow-xs transition hover:bg-emerald-100 disabled:opacity-50"
      >
        {refreshing ? (
          <RefreshCw className="h-4 w-4 animate-spin" />
        ) : (
          <Check className="h-4.5 w-4.5" strokeWidth={2.5} />
        )}
      </motion.button>
    </div>
  )
}
