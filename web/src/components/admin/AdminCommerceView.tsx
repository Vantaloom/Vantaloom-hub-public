import { Fragment, useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertTriangle,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Edit3,
  Globe,
  Package,
  Plus,
  Receipt,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Ticket,
  Trash2,
  X,
  Zap,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismConfirmDialog,
  PrismModal,
  PrismSelect,
  PrismSwitch,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import { formatRelativeTime, microToUsd } from "../../lib/hubApi"
import {
  activateAdminSearchChannel,
  createAdminSearchChannel,
  deleteAdminPlan,
  deleteAdminSearchChannel,
  fetchAdminBillingAudit,
  fetchAdminPlans,
  fetchAdminRedemptionCodes,
  fetchAdminSearchChannels,
  fetchAdminSearchPrice,
  generateAdminRedemptionCodes,
  microToUsdNum,
  resetAdminPlanWeekly,
  saveAdminPlan,
  testAdminSearchChannel,
  updateAdminSearchChannel,
  updateAdminSearchPrice,
  usdToMicro,
  type AdminPlan,
  type BillingAuditEntry,
  type RedemptionCode,
  type SearchChannelItem,
  type SearchChannelsPayload,
  type SearchChannelTestResult,
} from "../../lib/adminApi"

type SubTab = "plans" | "codes" | "search" | "audit"
const PAGE_SIZE = 20

export function AdminCommerceView({ refreshKey }: { refreshKey: number }) {
  const { locale, t } = useLocale()
  const [subTab, setSubTab] = useState<SubTab>("plans")
  const [notice, setNotice] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  // Plans
  const [plans, setPlans] = useState<AdminPlan[]>([])
  const [activeCounts, setActiveCounts] = useState<Record<string, number>>({})
  const [planModalOpen, setPlanModalOpen] = useState(false)
  const [editingPlanId, setEditingPlanId] = useState<string | null>(null)
  const [pName, setPName] = useState("")
  const [pDesc, setPDesc] = useState("")
  const [p5h, setP5h] = useState("15")
  const [p7d, setP7d] = useState("120")
  const [pDays, setPDays] = useState("30")
  const [pSort, setPSort] = useState("1")
  const [pListed, setPListed] = useState(true)
  const [planBusy, setPlanBusy] = useState(false)

  // Redemption Codes
  const [codes, setCodes] = useState<RedemptionCode[]>([])
  const [codeBatchFilter, setCodeBatchFilter] = useState("")
  const [codeUsedFilter, setCodeUsedFilter] = useState<"all" | "false" | "true">("all")
  const [codeKindFilter, setCodeKindFilter] = useState<"all" | "balance" | "plan">("all")
  const [codePage, setCodePage] = useState(1)

  // Batch Generator Modal
  const [genModalOpen, setGenModalOpen] = useState(false)
  const [genKind, setGenKind] = useState<"balance" | "plan">("balance")
  const [genPlanId, setGenPlanId] = useState("")
  const [genValueUsd, setGenValueUsd] = useState("10")
  const [genCount, setGenCount] = useState("5")
  const [genBatch, setGenBatch] = useState("")
  const [justGenerated, setJustGenerated] = useState<string[]>([])
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [codeBusy, setCodeBusy] = useState(false)

  // Search Pricing & Channels
  const [searchPriceMicro, setSearchPriceMicro] = useState(0)
  const [priceModalOpen, setPriceModalOpen] = useState(false)
  const [searchPriceInput, setSearchPriceInput] = useState("0")
  const [searchPayload, setSearchPayload] = useState<SearchChannelsPayload | null>(null)
  const [scModalOpen, setScModalOpen] = useState(false)
  const [editingScId, setEditingScId] = useState<string | null>(null)
  const [scName, setScName] = useState("")
  const [scProvider, setScProvider] = useState("tavily")
  const [scEndpoint, setScEndpoint] = useState("")
  const [scApiKey, setScApiKey] = useState("")
  const [scTestResult, setScTestResult] = useState<{ id: string; res: SearchChannelTestResult } | null>(null)
  const [scBusy, setScBusy] = useState(false)

  // Billing Audit
  const [auditEntries, setAuditEntries] = useState<BillingAuditEntry[]>([])
  const [auditActionFilter, setAuditActionFilter] = useState("all")
  const [auditQuery, setAuditQuery] = useState("")
  const [auditPage, setAuditPage] = useState(1)

  // Custom confirm dialog
  const [confirmDlg, setConfirmDlg] = useState<{
    title: string
    description: string
    confirmLabel: string
    tone: "danger" | "warning"
    onConfirm: () => Promise<void>
  } | null>(null)
  const [confirmBusy, setConfirmBusy] = useState(false)

  const notify = (tone: "ok" | "err", text: string) => setNotice({ tone, text })

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore
    }
    setCopiedId(id)
    window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1500)
  }

  const loadAll = useCallback(async () => {
    const [pRes, cList, sPrice, sChan, bAud] = await Promise.all([
      fetchAdminPlans(),
      fetchAdminRedemptionCodes({ used: codeUsedFilter }),
      fetchAdminSearchPrice(),
      fetchAdminSearchChannels(),
      fetchAdminBillingAudit(),
    ])
    setPlans(pRes.plans)
    setActiveCounts(pRes.activeCounts)
    if (!genPlanId && pRes.plans[0]) setGenPlanId(pRes.plans[0].id)
    setCodes(cList)
    setSearchPriceMicro(sPrice)
    setSearchPriceInput(String(sPrice))
    setSearchPayload(sChan)
    setAuditEntries(bAud)
  }, [codeUsedFilter, genPlanId])

  useEffect(() => {
    void loadAll()
  }, [loadAll, refreshKey])

  const planNameById = useMemo(() => new Map(plans.map((p) => [p.id, p.name])), [plans])

  const filteredCodes = useMemo(() => {
    const q = codeBatchFilter.trim().toLowerCase()
    return codes.filter((c) => {
      if (codeKindFilter !== "all" && c.kind !== codeKindFilter) return false
      if (!q) return true
      return (
        c.code.toLowerCase().includes(q) ||
        c.batch.toLowerCase().includes(q) ||
        (c.redeemedBy ?? "").toLowerCase().includes(q)
      )
    })
  }, [codes, codeKindFilter, codeBatchFilter])

  const codeTotalPages = Math.max(1, Math.ceil(filteredCodes.length / PAGE_SIZE))
  const safeCodePage = Math.min(codePage, codeTotalPages)
  const pagedCodes = useMemo(
    () => filteredCodes.slice((safeCodePage - 1) * PAGE_SIZE, safeCodePage * PAGE_SIZE),
    [filteredCodes, safeCodePage],
  )

  const filteredAudit = useMemo(() => {
    const q = auditQuery.trim().toLowerCase()
    return auditEntries.filter((e) => {
      if (auditActionFilter !== "all" && e.action !== auditActionFilter) return false
      if (!q) return true
      return (
        e.action.toLowerCase().includes(q) ||
        e.targetUser.toLowerCase().includes(q) ||
        e.detail.toLowerCase().includes(q)
      )
    })
  }, [auditEntries, auditActionFilter, auditQuery])

  const auditTotalPages = Math.max(1, Math.ceil(filteredAudit.length / PAGE_SIZE))
  const safeAuditPage = Math.min(auditPage, auditTotalPages)
  const pagedAudit = useMemo(
    () => filteredAudit.slice((safeAuditPage - 1) * PAGE_SIZE, safeAuditPage * PAGE_SIZE),
    [filteredAudit, safeAuditPage],
  )

  // ── Plan Handlers ──
  const openNewPlan = () => {
    setEditingPlanId(null)
    setPName("")
    setPDesc("")
    setP5h("15")
    setP7d("120")
    setPDays("30")
    setPSort(String(plans.length + 1))
    setPListed(true)
    setPlanModalOpen(true)
  }

  const openEditPlan = (p: AdminPlan) => {
    setEditingPlanId(p.id)
    setPName(p.name)
    setPDesc(p.description)
    setP5h(String(microToUsdNum(p.quota5hMicro)))
    setP7d(String(microToUsdNum(p.quota7dMicro)))
    setPDays(String(p.cycleDays))
    setPSort(String(p.sortOrder))
    setPListed(p.listed)
    setPlanModalOpen(true)
  }

  const handleSavePlan = async (e: FormEvent) => {
    e.preventDefault()
    setPlanBusy(true)
    setNotice(null)
    try {
      await saveAdminPlan(editingPlanId, {
        name: pName,
        description: pDesc,
        quota5h: Number(p5h),
        quota7d: Number(p7d),
        cycleDays: Number(pDays),
        listed: pListed,
        sortOrder: Number(pSort) || 0,
      })
      setPlanModalOpen(false)
      await loadAll()
      notify("ok", t("Subscription plan saved & broadcasted.", "套餐配置已保存并广播。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setPlanBusy(false)
    }
  }

  const handleResetWeekly = (p: AdminPlan) => {
    setConfirmDlg({
      title: t("Reset 7-Day Quota", "重置 7 天周额度"),
      description: t(
        `Reset 7-day rolling quota window to $0 used for all active "${p.name}" subscribers?`,
        `确定将所有「${p.name}」活跃订阅用户的 7 天已用额度清零并重启周窗口？`,
      ),
      confirmLabel: t("Reset Quota", "确认重置"),
      tone: "warning",
      onConfirm: async () => {
        const res = await resetAdminPlanWeekly(p.id)
        await loadAll()
        notify("ok", t(`Reset 7d quota for ${res.reset} active subscription(s).`, `已重置 ${res.reset} 位活跃订阅用户的 7 天额度。`))
      },
    })
  }

  const handleDeletePlan = (p: AdminPlan) => {
    setConfirmDlg({
      title: t("Delete Subscription Plan", "删除订阅套餐"),
      description: t(`Delete plan "${p.name}" permanently?`, `确定永久删除套餐「${p.name}」？`),
      confirmLabel: t("Delete Plan", "确认删除"),
      tone: "danger",
      onConfirm: async () => {
        try {
          await deleteAdminPlan(p.id)
          await loadAll()
          notify("ok", t("Plan deleted.", "套餐已删除。"))
        } catch (err) {
          notify("err", err instanceof Error ? err.message : t("Delete failed", "删除失败"))
        }
      },
    })
  }

  // ── Code Generator Handler ──
  const handleGenerateCodes = async (e: FormEvent) => {
    e.preventDefault()
    setCodeBusy(true)
    setNotice(null)
    try {
      const created = await generateAdminRedemptionCodes({
        kind: genKind,
        planId: genKind === "plan" ? genPlanId : undefined,
        valueMicro: genKind === "balance" ? usdToMicro(Number(genValueUsd) || 0) : 0,
        count: Number(genCount) || 1,
        batch: genBatch.trim() || undefined,
      })
      setJustGenerated(created)
      await loadAll()
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Generate failed", "生成失败"))
    } finally {
      setCodeBusy(false)
    }
  }

  // ── Search Handlers ──
  const handleSaveSearchPrice = async (e: FormEvent) => {
    e.preventDefault()
    setScBusy(true)
    setNotice(null)
    try {
      const saved = await updateAdminSearchPrice(Number(searchPriceInput) || 0)
      setSearchPriceMicro(saved)
      setPriceModalOpen(false)
      notify("ok", t("Search flat price updated.", "单次搜索计费单价已保存。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setScBusy(false)
    }
  }

  const openNewSearchChannel = () => {
    setEditingScId(null)
    setScName("")
    setScProvider("tavily")
    setScEndpoint("")
    setScApiKey("")
    setScModalOpen(true)
  }

  const openEditSearchChannel = (c: SearchChannelItem) => {
    setEditingScId(c.id)
    setScName(c.name)
    setScProvider(c.provider)
    setScEndpoint(c.endpoint)
    setScApiKey("")
    setScModalOpen(true)
  }

  const handleSaveSearchChannel = async (e: FormEvent) => {
    e.preventDefault()
    setScBusy(true)
    setNotice(null)
    try {
      const payload = editingScId
        ? await updateAdminSearchChannel(editingScId, {
            name: scName,
            provider: scProvider,
            endpoint: scEndpoint,
            apiKey: scApiKey.trim() || null,
          })
        : await createAdminSearchChannel({
            name: scName,
            provider: scProvider,
            endpoint: scEndpoint,
            apiKey: scApiKey.trim() || null,
          })
      setSearchPayload(payload)
      setScModalOpen(false)
      notify("ok", t("Search channel saved.", "搜索渠道已保存。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setScBusy(false)
    }
  }

  const handleTestSearch = async (c: SearchChannelItem) => {
    setScBusy(true)
    try {
      const res = await testAdminSearchChannel({ id: c.id })
      setScTestResult({ id: c.id, res })
    } finally {
      setScBusy(false)
    }
  }

  const handleActivateSearch = async (c: SearchChannelItem) => {
    setScBusy(true)
    setNotice(null)
    try {
      const payload = await activateAdminSearchChannel(c.id)
      setSearchPayload(payload)
      if (payload.test) setScTestResult({ id: c.id, res: payload.test })
      notify("ok", t(`Activated "${c.name}".`, `已通过探测并切换至「${c.name}」。`))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Activate failed", "切换失败"))
    } finally {
      setScBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="no-scrollbar inline-flex max-w-full overflow-x-auto rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "plans", label: t("Plans", "订阅套餐"), icon: Package, count: plans.length },
              { id: "codes", label: t("Redeem Codes", "兑换码"), icon: Ticket, count: codes.length },
              { id: "search", label: t("Search Channels", "搜索渠道"), icon: Globe },
              { id: "audit", label: t("Billing Audit", "计费审计"), icon: Receipt },
            ] as Array<{ id: SubTab; label: string; icon: typeof Package; count?: number }>
          ).map(({ id, label, icon: Icon, count }) => {
            const active = subTab === id
            return (
              <button
                key={id}
                type="button"
                onClick={() => {
                  setSubTab(id)
                  setNotice(null)
                }}
                className={`relative inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3.5 py-1.5 text-[12.5px] font-semibold transition ${
                  active ? "text-white" : "text-[#52525b] hover:text-[#141416]"
                }`}
              >
                {active && (
                  <motion.span
                    layoutId="admin-commerce-subtab"
                    transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                    className="absolute inset-0 rounded-full bg-[#7c3aed]"
                  />
                )}
                <Icon className="relative z-10 h-3.5 w-3.5" />
                <span className="relative z-10">{label}</span>
                {count !== undefined && (
                  <span
                    className={`relative z-10 rounded-full px-1.5 font-mono text-[10.5px] ${
                      active ? "bg-white/20 text-white" : "bg-black/[0.06] text-[#71717a]"
                    }`}
                  >
                    {count}
                  </span>
                )}
              </button>
            )
          })}
        </div>

        {subTab === "plans" && (
          <button
            type="button"
            onClick={openNewPlan}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("New Plan", "新建套餐")}</span>
          </button>
        )}
        {subTab === "codes" && (
          <button
            type="button"
            onClick={() => {
              setJustGenerated([])
              setGenModalOpen(true)
            }}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Generate Codes", "批量制卡")}</span>
          </button>
        )}
        {subTab === "search" && (
          <button
            type="button"
            onClick={openNewSearchChannel}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Add Channel", "新增搜索渠道")}</span>
          </button>
        )}
      </div>

      {notice && (
        <div
          className={`flex items-center justify-between gap-2 rounded-[14px] px-4 py-2.5 text-[12.5px] font-medium ${
            notice.tone === "ok" ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-50 text-rose-700"
          }`}
        >
          <span className="inline-flex items-center gap-2">
            {notice.tone === "ok" ? <Check className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
            <span>{notice.text}</span>
          </span>
          <button type="button" onClick={() => setNotice(null)}>
            <X className="h-3.5 w-3.5 opacity-60" />
          </button>
        </div>
      )}

      <AnimatePresence mode="wait">
        {/* ── 1. 订阅套餐（全宽紧凑窄行表） ── */}
        {subTab === "plans" && (
          <motion.div
            key="com-plans"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
          >
            <PrismCard className="overflow-hidden">
              <div className="hidden overflow-x-auto md:block">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">{t("Plan", "套餐名称")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("5h Quota", "5 小时额度")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("7d Quota", "7 天额度")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("Cycle", "周期")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("Active Users", "在用人数")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Visibility", "状态")}</th>
                      <th className="px-4 py-2.5 text-right font-medium">{t("Actions", "操作")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {plans.map((p) => {
                      const subCount = activeCounts[p.id] ?? 0
                      return (
                        <tr key={p.id} className="hover:bg-[#fafafa]">
                          <td className="px-4 py-3">
                            <p className="font-semibold text-[#141416]">{p.name}</p>
                            <p className="mt-0.5 max-w-[320px] truncate text-[11.5px] text-[#71717a]">
                              {p.description || p.id}
                            </p>
                          </td>
                          <td className="whitespace-nowrap px-3 py-3 text-right font-mono font-semibold text-[#141416]">
                            {microToUsd(p.quota5hMicro)}
                          </td>
                          <td className="whitespace-nowrap px-3 py-3 text-right font-mono font-semibold text-[#141416]">
                            {microToUsd(p.quota7dMicro)}
                          </td>
                          <td className="whitespace-nowrap px-3 py-3 text-right font-mono text-[#52525b]">
                            {p.cycleDays}d
                          </td>
                          <td className="whitespace-nowrap px-3 py-3 text-right font-mono">
                            <span className="rounded-full bg-violet-50 px-2 py-0.5 font-semibold text-[#7c3aed]">
                              {subCount}
                            </span>
                          </td>
                          <td className="whitespace-nowrap px-3 py-3">
                            <span
                              className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                                p.listed ? "bg-emerald-50 text-[#1f7a4c]" : "bg-amber-50 text-amber-700"
                              }`}
                            >
                              {p.listed ? t("Listed", "已上架") : t("Unlisted", "未上架")}
                            </span>
                          </td>
                          <td className="whitespace-nowrap px-4 py-3 text-right">
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => handleResetWeekly(p)}
                                className="inline-flex h-8 items-center gap-1 rounded-full bg-amber-50 px-2.5 text-[11.5px] font-semibold text-amber-800 hover:bg-amber-100"
                              >
                                <RefreshCw className="h-3 w-3" />
                                <span>{t("Reset 7d", "重置周额度")}</span>
                              </button>
                              <button
                                type="button"
                                onClick={() => openEditPlan(p)}
                                className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                              >
                                <Edit3 className="h-3.5 w-3.5" />
                              </button>
                              <button
                                type="button"
                                disabled={subCount > 0}
                                title={subCount > 0 ? t("Active subscribers exist", "仍有活跃订阅用户") : undefined}
                                onClick={() => handleDeletePlan(p)}
                                className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100 disabled:opacity-30"
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </button>
                            </div>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>

              <div className="divide-y divide-black/[0.05] md:hidden">
                {plans.map((p) => {
                  const subCount = activeCounts[p.id] ?? 0
                  return (
                    <div key={p.id} className="space-y-2 px-4 py-3.5">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <p className="text-[13.5px] font-semibold text-[#141416]">{p.name}</p>
                            <span
                              className={`rounded-full px-2 py-0.2 text-[10px] font-semibold ${
                                p.listed ? "bg-emerald-50 text-[#1f7a4c]" : "bg-amber-50 text-amber-700"
                              }`}
                            >
                              {p.listed ? t("Listed", "上架") : t("Hidden", "隐藏")}
                            </span>
                          </div>
                          <p className="mt-0.5 font-mono text-[11.5px] text-[#52525b]">
                            5h {microToUsd(p.quota5hMicro)} · 7d {microToUsd(p.quota7dMicro)} · {p.cycleDays}d · {subCount}{" "}
                            {t("active", "在用")}
                          </p>
                        </div>
                      </div>
                      <div className="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          onClick={() => handleResetWeekly(p)}
                          className="inline-flex h-7.5 items-center gap-1 rounded-full bg-amber-50 px-2.5 text-[11px] font-semibold text-amber-800"
                        >
                          <RefreshCw className="h-3 w-3" />
                          <span>{t("Reset 7d", "重置周额度")}</span>
                        </button>
                        <button
                          type="button"
                          onClick={() => openEditPlan(p)}
                          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b]"
                        >
                          <Edit3 className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          disabled={subCount > 0}
                          onClick={() => handleDeletePlan(p)}
                          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-rose-50 text-rose-600 disabled:opacity-30"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  )
                })}
              </div>
            </PrismCard>
          </motion.div>
        )}

        {/* ── 2. 兑换码台账（紧凑筛选条 + 全宽分页窄行表；制卡走弹窗） ── */}
        {subTab === "codes" && (
          <motion.div
            key="com-codes"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <PrismSelect
                  value={codeKindFilter}
                  onChange={(v) => {
                    setCodeKindFilter(v as typeof codeKindFilter)
                    setCodePage(1)
                  }}
                  options={[
                    { value: "all", label: t("All types", "全部类型") },
                    { value: "balance", label: t("Balance card", "余额卡"), dotColor: VTL_PALETTE.emerald },
                    { value: "plan", label: t("Plan card", "套餐卡"), dotColor: VTL_PALETTE.violet },
                  ]}
                />
                <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
                  {(
                    [
                      { id: "all", label: t("All", "全部") },
                      { id: "false", label: t("Unused", "未兑换") },
                      { id: "true", label: t("Used", "已兑换") },
                    ] as const
                  ).map((st) => (
                    <button
                      key={st.id}
                      type="button"
                      onClick={() => {
                        setCodeUsedFilter(st.id)
                        setCodePage(1)
                      }}
                      className={`rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition ${
                        codeUsedFilter === st.id
                          ? "bg-[#f4f4f5] text-[#141416]"
                          : "text-[#71717a] hover:text-[#141416]"
                      }`}
                    >
                      {st.label}
                    </button>
                  ))}
                </div>
              </div>

              <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[230px] sm:flex-none">
                <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
                <input
                  value={codeBatchFilter}
                  onChange={(e) => {
                    setCodeBatchFilter(e.target.value)
                    setCodePage(1)
                  }}
                  placeholder={t("Search code, batch or user...", "搜索卡密、批次或兑换人...")}
                  className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                />
              </label>
            </div>

            <PrismCard className="overflow-hidden">
              <div className="overflow-x-auto">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">{t("Code", "兑换码")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Value / Plan", "类型与面值")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Batch", "批次")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Status", "状态")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Time", "创建 / 兑换时间")}</th>
                      <th className="px-4 py-2.5 text-right font-medium">{t("Copy", "复制")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {pagedCodes.length === 0 ? (
                      <tr>
                        <td colSpan={6} className="px-4 py-10 text-center text-[13px] text-[#8e8e94]">
                          {t("No codes match current filter.", "暂无符合条件的兑换码。")}
                        </td>
                      </tr>
                    ) : (
                      pagedCodes.map((c) => (
                        <tr key={c.code} className="hover:bg-[#fafafa]">
                          <td className="whitespace-nowrap px-4 py-2.5 font-mono font-semibold text-[#141416]">
                            {c.code}
                          </td>
                          <td className="whitespace-nowrap px-3 py-2.5">
                            <span
                              className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                                c.kind === "plan" ? "bg-violet-50 text-[#7c3aed]" : "bg-emerald-50 text-[#1f7a4c]"
                              }`}
                            >
                              {c.kind === "plan" ? planNameById.get(c.planId ?? "") ?? c.planId : microToUsd(c.valueMicro)}
                            </span>
                          </td>
                          <td className="whitespace-nowrap px-3 py-2.5 font-mono text-[#52525b]">
                            {c.batch || "—"}
                          </td>
                          <td className="whitespace-nowrap px-3 py-2.5">
                            {c.redeemedBy ? (
                              <span className="font-mono text-[11.5px] text-[#71717a]">
                                {t("Used by", "已兑")} {c.redeemedBy}
                              </span>
                            ) : (
                              <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-[#1f7a4c]">
                                {t("Available", "可用")}
                              </span>
                            )}
                          </td>
                          <td className="whitespace-nowrap px-3 py-2.5 font-mono text-[#71717a]">
                            {formatRelativeTime(c.redeemedAt ?? c.createdAt, locale)}
                          </td>
                          <td className="whitespace-nowrap px-4 py-2.5 text-right">
                            <button
                              type="button"
                              onClick={() => void copyText(c.code, c.code)}
                              className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                              aria-label={`Copy ${c.code}`}
                            >
                              {copiedId === c.code ? (
                                <Check className="h-3.5 w-3.5 text-[#1f7a4c]" />
                              ) : (
                                <Copy className="h-3.5 w-3.5" />
                              )}
                            </button>
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>

              {codeTotalPages > 1 && (
                <div className="flex items-center justify-between border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] text-[#71717a]">
                  <span className="font-mono">
                    {safeCodePage} / {codeTotalPages} · {filteredCodes.length}
                  </span>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={safeCodePage <= 1}
                      onClick={() => setCodePage((p) => Math.max(1, p - 1))}
                      className="inline-flex h-7.5 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-medium text-[#141416] disabled:opacity-40"
                    >
                      <ChevronLeft className="h-3.5 w-3.5" />
                      {t("Prev", "上一页")}
                    </button>
                    <button
                      type="button"
                      disabled={safeCodePage >= codeTotalPages}
                      onClick={() => setCodePage((p) => Math.min(codeTotalPages, p + 1))}
                      className="inline-flex h-7.5 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-medium text-[#141416] disabled:opacity-40"
                    >
                      {t("Next", "下一页")}
                      <ChevronRight className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              )}
            </PrismCard>
          </motion.div>
        )}

        {/* ── 3. 搜索渠道与单价（只读单价条 + 紧凑渠道表，探测结果行内展开） ── */}
        {subTab === "search" && (
          <motion.div
            key="com-search"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-4"
          >
            <PrismCard className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
              <div>
                <p className="text-[11.5px] font-semibold text-[#8e8e94]">
                  {t("Flat Search Pricing", "联网搜索单次计费单价")}
                </p>
                <p className="mt-0.5 font-mono text-[17px] font-bold text-[#141416]">
                  {searchPriceMicro === 0
                    ? "$0.00"
                    : `$${Number((searchPriceMicro / 1_000_000).toFixed(6))}`}
                  <span className="ml-2 text-[12px] font-normal text-[#71717a]">
                    ({searchPriceMicro} micro-USD / {t("search", "次")})
                  </span>
                </p>
              </div>
              <button
                type="button"
                onClick={() => {
                  setSearchPriceInput(String(searchPriceMicro))
                  setPriceModalOpen(true)
                }}
                className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
              >
                <SlidersHorizontal className="h-3.5 w-3.5" />
                <span>{t("Edit Price", "修改单价")}</span>
              </button>
            </PrismCard>

            <PrismCard className="overflow-hidden">
              <div className="overflow-x-auto">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">{t("Channel", "渠道名称")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Provider", "供应商")}</th>
                      <th className="px-3 py-2.5 font-medium">Endpoint</th>
                      <th className="px-3 py-2.5 font-medium">Key</th>
                      <th className="px-4 py-2.5 text-right font-medium">{t("Actions", "操作")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {(searchPayload?.channels ?? []).map((c) => {
                      const testHit = scTestResult?.id === c.id ? scTestResult.res : null
                      return (
                        <Fragment key={c.id}>
                          <tr className={c.active ? "bg-emerald-50/35" : "hover:bg-[#fafafa]"}>
                            <td className="whitespace-nowrap px-4 py-3">
                              <div className="flex items-center gap-2">
                                <span className="font-semibold text-[#141416]">{c.name}</span>
                                {c.active && (
                                  <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[10.5px] font-semibold text-[#1f7a4c]">
                                    {t("Active", "生效中")}
                                  </span>
                                )}
                                {c.builtin && (
                                  <span className="rounded-full bg-amber-50 px-2 py-0.5 text-[10.5px] font-semibold text-amber-700">
                                    {t("Built-in", "内置")}
                                  </span>
                                )}
                              </div>
                            </td>
                            <td className="whitespace-nowrap px-3 py-3 text-[#52525b]">{c.providerLabel}</td>
                            <td className="max-w-[260px] truncate px-3 py-3 font-mono text-[#71717a]">{c.endpoint}</td>
                            <td className="whitespace-nowrap px-3 py-3 font-mono text-[#8e8e94]">{c.keyHint || "—"}</td>
                            <td className="whitespace-nowrap px-4 py-3 text-right">
                              <div className="inline-flex items-center gap-1.5">
                                <button
                                  type="button"
                                  disabled={scBusy}
                                  onClick={() => void handleTestSearch(c)}
                                  className="inline-flex h-8 items-center gap-1 rounded-full bg-[#f4f5f7] px-3 text-[11.5px] font-semibold text-[#141416] hover:bg-black/[0.08]"
                                >
                                  <Zap className="h-3 w-3 text-[#e85d2a]" />
                                  <span>{t("Test", "测试搜索")}</span>
                                </button>
                                {!c.active && (
                                  <button
                                    type="button"
                                    disabled={scBusy}
                                    onClick={() => void handleActivateSearch(c)}
                                    className="inline-flex h-8 items-center gap-1 rounded-full bg-[#1f7a4c] px-3 text-[11.5px] font-semibold text-white hover:brightness-95"
                                  >
                                    <Check className="h-3 w-3" />
                                    <span>{t("Activate", "切换生效")}</span>
                                  </button>
                                )}
                                {!c.builtin && (
                                  <>
                                    <button
                                      type="button"
                                      onClick={() => openEditSearchChannel(c)}
                                      className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                                    >
                                      <Edit3 className="h-3.5 w-3.5" />
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() =>
                                        setConfirmDlg({
                                          title: t("Delete Search Channel", "删除搜索渠道"),
                                          description: t(
                                            `Delete "${c.name}"? If active, Hub falls back to Built-in search.`,
                                            `确定删除「${c.name}」？若当前生效将自动回退到内置搜索。`,
                                          ),
                                          confirmLabel: t("Delete", "确认删除"),
                                          tone: "danger",
                                          onConfirm: async () => {
                                            const payload = await deleteAdminSearchChannel(c.id)
                                            setSearchPayload(payload)
                                          },
                                        })
                                      }
                                      className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100"
                                    >
                                      <Trash2 className="h-3.5 w-3.5" />
                                    </button>
                                  </>
                                )}
                              </div>
                            </td>
                          </tr>
                          {testHit && (
                            <tr>
                              <td colSpan={5} className="bg-[#fafafa] px-5 py-3">
                                <div
                                  className={`rounded-[12px] p-3 text-[12px] ${
                                    testHit.ok ? "bg-emerald-50/80 text-[#141416]" : "bg-rose-50 text-rose-700"
                                  }`}
                                >
                                  <p className="font-mono font-semibold">
                                    {testHit.ok
                                      ? `${t("Test Passed", "探测通过")} · ${testHit.latencyMs}ms · ${testHit.count} ${t("results", "条结果")}`
                                      : testHit.error || t("Test failed", "探测失败")}
                                  </p>
                                  {testHit.ok &&
                                    testHit.sample.slice(0, 2).map((s, i) => (
                                      <p key={i} className="mt-1 truncate text-[11.5px] text-[#52525b]">
                                        · {s.title}
                                      </p>
                                    ))}
                                </div>
                              </td>
                            </tr>
                          )}
                        </Fragment>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </PrismCard>
          </motion.div>
        )}

        {/* ── 4. 计费与配置审计日志（全宽紧凑窄行表） ── */}
        {subTab === "audit" && (
          <motion.div
            key="com-audit"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <PrismSelect
                value={auditActionFilter}
                onChange={(v) => {
                  setAuditActionFilter(v)
                  setAuditPage(1)
                }}
                options={[
                  { value: "all", label: t("All actions", "全部操作类型") },
                  { value: "balance-adjust", label: "balance-adjust" },
                  { value: "plan-grant", label: "plan-grant" },
                  { value: "plan-create", label: "plan-create" },
                  { value: "plan-update", label: "plan-update" },
                  { value: "plan-reset-7d", label: "plan-reset-7d" },
                  { value: "jev-config", label: "jev-config" },
                  { value: "text-set", label: "text-set" },
                ]}
              />
              <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[230px] sm:flex-none">
                <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
                <input
                  value={auditQuery}
                  onChange={(e) => {
                    setAuditQuery(e.target.value)
                    setAuditPage(1)
                  }}
                  placeholder={t("Search user or detail...", "搜索目标用户或详情...")}
                  className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                />
              </label>
            </div>

            <PrismCard className="overflow-hidden">
              <div className="overflow-x-auto">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">{t("Time", "时间")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Action", "操作")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Target", "目标用户")}</th>
                      <th className="px-4 py-2.5 font-medium">{t("Detail", "详情")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05] font-mono">
                    {pagedAudit.map((e) => (
                      <tr key={e.id} className="hover:bg-[#fafafa]">
                        <td className="whitespace-nowrap px-4 py-2.5 text-[#71717a]">
                          {formatRelativeTime(e.at, locale)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          <span className="rounded-full bg-violet-50 px-2 py-0.5 text-[10.5px] font-semibold text-[#7c3aed]">
                            {e.action}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-[#52525b]">{e.targetUser || "—"}</td>
                        <td className="px-4 py-2.5 text-[#141416]">{e.detail}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {auditTotalPages > 1 && (
                <div className="flex items-center justify-between border-t border-black/[0.06] bg-[#fafafa] px-4 py-2.5 text-[12px] text-[#71717a]">
                  <span className="font-mono">
                    {safeAuditPage} / {auditTotalPages}
                  </span>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={safeAuditPage <= 1}
                      onClick={() => setAuditPage((p) => Math.max(1, p - 1))}
                      className="inline-flex h-7.5 items-center rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] text-[#141416] disabled:opacity-40"
                    >
                      {t("Prev", "上一页")}
                    </button>
                    <button
                      type="button"
                      disabled={safeAuditPage >= auditTotalPages}
                      onClick={() => setAuditPage((p) => Math.min(auditTotalPages, p + 1))}
                      className="inline-flex h-7.5 items-center rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] text-[#141416] disabled:opacity-40"
                    >
                      {t("Next", "下一页")}
                    </button>
                  </div>
                </div>
              )}
            </PrismCard>
          </motion.div>
        )}
      </AnimatePresence>

      {/* ── Focused Modals (Plan / Batch Generate Codes / Search Price / Search Channel) ── */}
      <PrismModal
        open={planModalOpen}
        title={editingPlanId ? t("Edit Subscription Plan", "编辑订阅套餐") : t("Create Subscription Plan", "新建订阅套餐")}
        maxWidthClass="max-w-[500px]"
        onClose={() => setPlanModalOpen(false)}
      >
        <form onSubmit={handleSavePlan} className="space-y-3.5">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Plan Name", "套餐名称")}</label>
            <input
              required
              value={pName}
              onChange={(e) => setPName(e.target.value)}
              placeholder="Pro 官方渠道月卡"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Description", "套餐说明")}</label>
            <input
              value={pDesc}
              onChange={(e) => setPDesc(e.target.value)}
              placeholder={t("Brief summary shown to users", "面向用户的简短说明")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("5h Quota ($)", "5 小时额度 ($)")}</label>
              <input
                type="number"
                step="0.01"
                min="0.01"
                required
                value={p5h}
                onChange={(e) => setP5h(e.target.value)}
                className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("7d Quota ($)", "7 天额度 ($)")}</label>
              <input
                type="number"
                step="0.01"
                min="0.01"
                required
                value={p7d}
                onChange={(e) => setP7d(e.target.value)}
                className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Cycle Days", "周期天数")}</label>
              <input
                type="number"
                min={1}
                max={3660}
                required
                value={pDays}
                onChange={(e) => setPDays(e.target.value)}
                className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Sort Order", "排序权重")}</label>
              <input
                type="number"
                value={pSort}
                onChange={(e) => setPSort(e.target.value)}
                className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
          </div>
          <div className="flex items-center justify-between pt-2">
            <div className="flex items-center gap-2">
              <PrismSwitch checked={pListed} color={VTL_PALETTE.violet} onChange={setPListed} ariaLabel="Plan listed" />
              <span className="text-[12.5px] text-[#52525b]">
                {pListed ? t("Listed publicly", "公开展示上架") : t("Unlisted (admin / code only)", "仅限后台直发或卡密")}
              </span>
            </div>
            <div className="flex gap-2">
              <button type="button" onClick={() => setPlanModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Cancel", "取消")}
              </button>
              <button
                type="submit"
                disabled={planBusy}
                className="h-9 rounded-full bg-[#7c3aed] px-5 text-[12.5px] font-semibold text-white hover:brightness-95 disabled:opacity-45"
              >
                {planBusy ? "..." : t("Save Plan", "保存套餐")}
              </button>
            </div>
          </div>
        </form>
      </PrismModal>

      <PrismModal
        open={genModalOpen}
        title={t("Batch Generate Redemption Codes", "批量制卡 / 生成兑换码")}
        maxWidthClass="max-w-[480px]"
        onClose={() => setGenModalOpen(false)}
      >
        {justGenerated.length > 0 ? (
          <div className="space-y-4">
            <div className="flex items-center justify-between rounded-[14px] bg-emerald-50 px-4 py-3 text-[12.5px] font-semibold text-[#1f7a4c]">
              <span>{t(`Generated ${justGenerated.length} code(s)`, `已成功生成 ${justGenerated.length} 张兑换码`)}</span>
              <button
                type="button"
                onClick={() => void copyText("modal-batch-all", justGenerated.join("\n"))}
                className="inline-flex items-center gap-1 rounded-full bg-white px-3 py-1 text-[11.5px] font-semibold text-[#141416] shadow-xs"
              >
                {copiedId === "modal-batch-all" ? <Check className="h-3 w-3 text-[#1f7a4c]" /> : <Copy className="h-3 w-3" />}
                <span>{copiedId === "modal-batch-all" ? t("Copied", "已复制") : t("Copy All", "复制全部")}</span>
              </button>
            </div>
            <pre className="no-scrollbar max-h-[200px] overflow-auto rounded-[14px] bg-[#141416] p-4 font-mono text-[12px] leading-[1.65] text-[#e4e4e7]">
              {justGenerated.join("\n")}
            </pre>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setJustGenerated([])}
                className="h-9 rounded-full border border-black/[0.08] px-4 text-[12px] font-semibold text-[#141416]"
              >
                {t("Generate More", "继续制卡")}
              </button>
              <button
                type="button"
                onClick={() => setGenModalOpen(false)}
                className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white"
              >
                {t("Done", "完成")}
              </button>
            </div>
          </div>
        ) : (
          <form onSubmit={handleGenerateCodes} className="space-y-4">
            <div className="grid grid-cols-2 gap-1.5 rounded-[12px] bg-[#f4f4f5] p-1">
              {(
                [
                  { id: "balance" as const, label: t("Balance Card (vtl_rc_)", "余额卡 (vtl_rc_)") },
                  { id: "plan" as const, label: t("Plan Card (vtl_pc_)", "套餐卡 (vtl_pc_)") },
                ] as const
              ).map((k) => (
                <button
                  key={k.id}
                  type="button"
                  onClick={() => setGenKind(k.id)}
                  className={`h-8.5 rounded-[9px] text-[12px] font-semibold transition ${
                    genKind === k.id ? "bg-[#141416] text-white" : "text-[#52525b] hover:text-[#141416]"
                  }`}
                >
                  {k.label}
                </button>
              ))}
            </div>

            {genKind === "balance" ? (
              <div className="space-y-2">
                <label className="block text-[12px] font-semibold text-[#52525b]">{t("Value per Card (USD)", "单卡面值（美元）")}</label>
                <div className="flex flex-wrap gap-1.5">
                  {["5", "10", "20", "50"].map((v) => (
                    <button
                      key={v}
                      type="button"
                      onClick={() => setGenValueUsd(v)}
                      className={`rounded-full px-3 py-1 font-mono text-[12px] font-semibold transition ${
                        genValueUsd === v
                          ? "bg-[#141416] text-white"
                          : "border border-black/[0.08] bg-[#fafafa] text-[#141416]"
                      }`}
                    >
                      ${v}
                    </button>
                  ))}
                </div>
                <input
                  type="number"
                  step="0.01"
                  min="0.01"
                  required
                  value={genValueUsd}
                  onChange={(e) => setGenValueUsd(e.target.value)}
                  className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>
            ) : (
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">{t("Target Plan", "绑定套餐")}</label>
                <PrismSelect
                  fullWidth
                  value={genPlanId}
                  onChange={setGenPlanId}
                  options={plans.map((p) => ({ value: p.id, label: p.name, meta: `${p.cycleDays}d` }))}
                />
              </div>
            )}

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">{t("Quantity (1-1000)", "生成数量")}</label>
                <div className="mb-2 flex gap-1">
                  {["1", "5", "10", "50"].map((n) => (
                    <button
                      key={n}
                      type="button"
                      onClick={() => setGenCount(n)}
                      className={`h-7 flex-1 rounded-[8px] font-mono text-[11.5px] font-semibold ${
                        genCount === n ? "bg-[#141416] text-white" : "bg-[#f4f5f7] text-[#52525b]"
                      }`}
                    >
                      {n}
                    </button>
                  ))}
                </div>
                <input
                  type="number"
                  min={1}
                  max={1000}
                  required
                  value={genCount}
                  onChange={(e) => setGenCount(e.target.value)}
                  className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>
              <div className="flex flex-col justify-end">
                <label className="mb-1.5 block text-[12px] font-semibold text-[#52525b]">{t("Batch Tag", "批次标签（可选）")}</label>
                <input
                  value={genBatch}
                  onChange={(e) => setGenBatch(e.target.value)}
                  placeholder="2026-11-vip"
                  className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>
            </div>

            <div className="flex justify-end gap-2 pt-1">
              <button type="button" onClick={() => setGenModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Cancel", "取消")}
              </button>
              <button
                type="submit"
                disabled={codeBusy}
                className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white hover:bg-[#27272a] disabled:opacity-45"
              >
                {codeBusy ? "..." : t("Generate Now", "立即制卡")}
              </button>
            </div>
          </form>
        )}
      </PrismModal>

      <PrismModal
        open={priceModalOpen}
        title={t("Flat Search Pricing", "修改单次搜索计费单价")}
        onClose={() => setPriceModalOpen(false)}
      >
        <form onSubmit={handleSaveSearchPrice} className="space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              {t("Price per Search (micro-USD; 1,000 = $0.001)", "单次搜索单价（micro-USD，1000 = $0.001）")}
            </label>
            <input
              type="number"
              min={0}
              required
              autoFocus
              value={searchPriceInput}
              onChange={(e) => setSearchPriceInput(e.target.value)}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => setPriceModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
              {t("Cancel", "取消")}
            </button>
            <button type="submit" disabled={scBusy} className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white">
              {t("Save", "保存")}
            </button>
          </div>
        </form>
      </PrismModal>

      <PrismModal
        open={scModalOpen}
        title={editingScId ? t("Edit Search Channel", "编辑搜索渠道") : t("Add Search Channel", "新增搜索渠道")}
        onClose={() => setScModalOpen(false)}
      >
        <form onSubmit={handleSaveSearchChannel} className="space-y-3.5">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Provider", "搜索供应商")}</label>
            <PrismSelect
              fullWidth
              value={scProvider}
              onChange={setScProvider}
              options={(searchPayload?.providers ?? []).map((p) => ({
                value: p.id,
                label: p.label,
                meta: p.id,
              }))}
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Channel Name", "渠道名称（可选）")}</label>
            <input
              value={scName}
              onChange={(e) => setScName(e.target.value)}
              placeholder={t("Defaults to provider name", "留空默认取供应商名")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">Endpoint URL</label>
            <input
              value={scEndpoint}
              onChange={(e) => setScEndpoint(e.target.value)}
              placeholder={t("Blank = provider default endpoint", "留空使用供应商默认接口")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">API Key</label>
            <input
              type="password"
              value={scApiKey}
              onChange={(e) => setScApiKey(e.target.value)}
              placeholder={editingScId ? t("Leave blank to keep existing key", "留空保留现有密钥") : "API Key"}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button type="button" onClick={() => setScModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
              {t("Cancel", "取消")}
            </button>
            <button type="submit" disabled={scBusy} className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white">
              {t("Save Channel", "保存渠道")}
            </button>
          </div>
        </form>
      </PrismModal>

      <PrismConfirmDialog
        open={Boolean(confirmDlg)}
        title={confirmDlg?.title ?? ""}
        description={confirmDlg?.description ?? ""}
        confirmLabel={confirmDlg?.confirmLabel ?? t("Confirm", "确认")}
        cancelLabel={t("Cancel", "取消")}
        tone={confirmDlg?.tone ?? "danger"}
        busy={confirmBusy}
        onConfirm={async () => {
          if (!confirmDlg) return
          setConfirmBusy(true)
          try {
            await confirmDlg.onConfirm()
            setConfirmDlg(null)
          } finally {
            setConfirmBusy(false)
          }
        }}
        onCancel={() => setConfirmDlg(null)}
      />
    </div>
  )
}
