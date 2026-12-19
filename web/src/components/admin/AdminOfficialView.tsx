import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  Check,
  Cpu,
  Download,
  Edit3,
  FileText,
  Layers,
  Plus,
  RotateCcw,
  Search,
  SlidersHorizontal,
  Sparkles,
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
import {
  createAdminOfficialModels,
  deleteAdminOfficialModel,
  deleteAdminOfficialProvider,
  fetchAdminJev,
  fetchAdminOfficialModels,
  fetchAdminOfficialPreamble,
  fetchAdminOfficialProviders,
  fetchUpstreamProviderModels,
  microToUsdNum,
  saveAdminJev,
  saveAdminOfficialProvider,
  testAdminJevUpstream,
  updateAdminOfficialModel,
  updateAdminOfficialPreamble,
  type OfficialJevPayload,
  type OfficialJevTestResult,
  type OfficialJevUpstream,
  type OfficialModelAdmin,
  type OfficialPreambleState,
  type OfficialProtocol,
  type OfficialProvider,
  type UpstreamFetchedModel,
} from "../../lib/adminApi"

type SubTab = "providers" | "models" | "jev" | "preamble"

export function AdminOfficialView({ refreshKey }: { refreshKey: number }) {
  const { t } = useLocale()
  const [subTab, setSubTab] = useState<SubTab>("providers")
  const [notice, setNotice] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  const [providers, setProviders] = useState<OfficialProvider[]>([])
  const [models, setModels] = useState<OfficialModelAdmin[]>([])
  const [jevState, setJevState] = useState<OfficialJevPayload | null>(null)
  const [preamble, setPreamble] = useState<OfficialPreambleState | null>(null)

  // Models filters (compact toolbar matching HubUsageAnalytics)
  const [modelProvFilter, setModelProvFilter] = useState("ALL")
  const [modelStatusFilter, setModelStatusFilter] = useState<"all" | "enabled" | "disabled">("all")
  const [modelQuery, setModelQuery] = useState("")

  // Provider Modal
  const [provModalOpen, setProvModalOpen] = useState(false)
  const [editingProvId, setEditingProvId] = useState<string | null>(null)
  const [provName, setProvName] = useState("")
  const [provBaseUrl, setProvBaseUrl] = useState("")
  const [provProtocol, setProvProtocol] = useState<OfficialProtocol>("openai-v1")
  const [provApiKey, setProvApiKey] = useState("")
  const [provEnabled, setProvEnabled] = useState(true)
  const [provBusy, setProvBusy] = useState(false)

  // Upstream fetch-models Modal
  const [fetchProv, setFetchProv] = useState<OfficialProvider | null>(null)
  const [fetchedModels, setFetchedModels] = useState<UpstreamFetchedModel[]>([])
  const [selectedImportIds, setSelectedImportIds] = useState<Set<string>>(new Set())
  const [fetchBusy, setFetchBusy] = useState(false)

  // Model Modal
  const [modelModalOpen, setModelModalOpen] = useState(false)
  const [editingModelPathId, setEditingModelPathId] = useState<string | null>(null)
  const [mId, setMId] = useState("")
  const [mProviderId, setMProviderId] = useState("")
  const [mUpstream, setMUpstream] = useState("")
  const [mDisplay, setMDisplay] = useState("")
  const [mContextK, setMContextK] = useState("200")
  const [mInUsd, setMInUsd] = useState("3")
  const [mOutUsd, setMOutUsd] = useState("15")
  const [mCacheReadUsd, setMCacheReadUsd] = useState("0.3")
  const [mCacheWriteUsd, setMCacheWriteUsd] = useState("3.75")
  const [mSortOrder, setMSortOrder] = useState("10")
  const [mEnabled, setMEnabled] = useState(true)
  const [modelBusy, setModelBusy] = useState(false)

  // Jev Modals & Test State (ZERO always-open naked inputs!)
  const [jevMetaModalOpen, setJevMetaModalOpen] = useState(false)
  const [jevPriceUsd, setJevPriceUsd] = useState("1.5")
  const [jevModel, setJevModel] = useState("")

  const [jevUpModalOpen, setJevUpModalOpen] = useState(false)
  const [editingJevUpId, setEditingJevUpId] = useState<string | null>(null)
  const [jevUpUrl, setJevUpUrl] = useState("")
  const [jevUpKey, setJevUpKey] = useState("")
  const [jevUpEnabled, setJevUpEnabled] = useState(true)
  const [jevBusy, setJevBusy] = useState(false)
  const [jevTestMap, setJevTestMap] = useState<Record<string, OfficialJevTestResult>>({})
  const [jevTestingId, setJevTestingId] = useState<string | null>(null)

  // Preamble
  const [preText, setPreText] = useState("")
  const [preEnabled, setPreEnabled] = useState(true)
  const [preBusy, setPreBusy] = useState(false)

  // Custom confirm dialog
  const [confirmDlg, setConfirmDlg] = useState<{
    title: string
    description: string
    onConfirm: () => Promise<void>
  } | null>(null)
  const [confirmBusy, setConfirmBusy] = useState(false)

  const notify = (tone: "ok" | "err", text: string) => setNotice({ tone, text })

  const loadAll = useCallback(async () => {
    const [pList, mList, jRes, preRes] = await Promise.all([
      fetchAdminOfficialProviders(),
      fetchAdminOfficialModels(),
      fetchAdminJev(),
      fetchAdminOfficialPreamble(),
    ])
    setProviders(pList)
    setModels(mList)
    setJevState(jRes)
    setJevPriceUsd(String(microToUsdNum(jRes.jev.priceInputMicro)))
    setJevModel(jRes.jev.model)
    setPreamble(preRes)
    setPreText(preRes.preamble)
    setPreEnabled(preRes.enabled)
  }, [])

  useEffect(() => {
    void loadAll()
  }, [loadAll, refreshKey])

  const providerNameById = useMemo(() => new Map(providers.map((p) => [p.id, p.name])), [providers])

  const filteredModels = useMemo(() => {
    const q = modelQuery.trim().toLowerCase()
    return models.filter((m) => {
      if (modelProvFilter !== "ALL" && m.providerId !== modelProvFilter) return false
      if (modelStatusFilter === "enabled" && !m.enabled) return false
      if (modelStatusFilter === "disabled" && m.enabled) return false
      if (!q) return true
      return (
        m.id.toLowerCase().includes(q) ||
        m.displayName.toLowerCase().includes(q) ||
        m.upstreamModel.toLowerCase().includes(q)
      )
    })
  }, [models, modelProvFilter, modelStatusFilter, modelQuery])

  // ── Provider Actions ──
  const openNewProvider = () => {
    setEditingProvId(null)
    setProvName("")
    setProvBaseUrl("")
    setProvProtocol("openai-v1")
    setProvApiKey("")
    setProvEnabled(true)
    setProvModalOpen(true)
  }

  const openEditProvider = (p: OfficialProvider) => {
    setEditingProvId(p.id)
    setProvName(p.name)
    setProvBaseUrl(p.baseUrl)
    setProvProtocol(p.protocol)
    setProvApiKey("")
    setProvEnabled(p.enabled)
    setProvModalOpen(true)
  }

  const handleSaveProvider = async (e: FormEvent) => {
    e.preventDefault()
    setProvBusy(true)
    setNotice(null)
    try {
      await saveAdminOfficialProvider(editingProvId, {
        name: provName,
        baseUrl: provBaseUrl,
        protocol: provProtocol,
        apiKey: provApiKey.trim() || undefined,
        enabled: provEnabled,
      })
      setProvModalOpen(false)
      await loadAll()
      notify("ok", t("Provider saved & catalog broadcasted.", "供应商已保存并广播最新目录。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setProvBusy(false)
    }
  }

  const handleToggleProviderEnabled = async (p: OfficialProvider, next: boolean) => {
    await saveAdminOfficialProvider(p.id, {
      name: p.name,
      baseUrl: p.baseUrl,
      protocol: p.protocol,
      enabled: next,
    })
    await loadAll()
  }

  const handleDeleteProvider = (p: OfficialProvider) => {
    const bound = models.filter((m) => m.providerId === p.id).length
    setConfirmDlg({
      title: t("Delete Official Provider", "删除上游供应商"),
      description: t(
        `Delete provider "${p.name}"? This will cascade-delete ${bound} official model(s) and broadcast catalog changes immediately.`,
        `确定删除供应商「${p.name}」？这会级联删除其名下 ${bound} 个官方模型并立即广播目录更新。`,
      ),
      onConfirm: async () => {
        await deleteAdminOfficialProvider(p.id)
        await loadAll()
        notify("ok", t("Provider removed.", "供应商及其下属模型已删除。"))
      },
    })
  }

  const handleFetchUpstream = async (prov: OfficialProvider) => {
    setFetchProv(prov)
    setFetchedModels([])
    setSelectedImportIds(new Set())
    setFetchBusy(true)
    setNotice(null)
    try {
      const list = await fetchUpstreamProviderModels({ providerId: prov.id })
      setFetchedModels(list)
      const existing = new Set(models.map((m) => m.id))
      setSelectedImportIds(new Set(list.filter((m) => !existing.has(m.id)).map((m) => m.id)))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Fetch models failed", "拉取上游模型失败"))
      setFetchProv(null)
    } finally {
      setFetchBusy(false)
    }
  }

  const handleBatchImportModels = async () => {
    if (!fetchProv || selectedImportIds.size === 0) return
    setFetchBusy(true)
    try {
      const toAdd = fetchedModels
        .filter((m) => selectedImportIds.has(m.id))
        .map((m, i) => ({
          id: m.id,
          providerId: fetchProv.id,
          upstreamModel: m.id,
          displayName: m.displayName || m.id,
          contextK: m.contextK || 128,
          priceInput: 2,
          priceOutput: 10,
          priceCacheRead: 0.2,
          priceCacheWrite: 0,
          enabled: true,
          sortOrder: models.length + i + 1,
        }))
      await createAdminOfficialModels(toAdd)
      setFetchProv(null)
      await loadAll()
      notify("ok", t(`Imported ${toAdd.length} models.`, `已批量导入 ${toAdd.length} 个模型，可在「模型与定价」中细调价格。`))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Import failed", "导入失败"))
    } finally {
      setFetchBusy(false)
    }
  }

  // ── Model Actions ──
  const openNewModel = () => {
    setEditingModelPathId(null)
    setMId("")
    setMProviderId(providers[0]?.id ?? "")
    setMUpstream("")
    setMDisplay("")
    setMContextK("200")
    setMInUsd("2.5")
    setMOutUsd("10")
    setMCacheReadUsd("0.25")
    setMCacheWriteUsd("0")
    setMSortOrder(String(models.length + 1))
    setMEnabled(true)
    setModelModalOpen(true)
  }

  const openEditModel = (m: OfficialModelAdmin) => {
    setEditingModelPathId(m.id)
    setMId(m.id)
    setMProviderId(m.providerId)
    setMUpstream(m.upstreamModel)
    setMDisplay(m.displayName)
    setMContextK(String(m.contextK))
    setMInUsd(String(microToUsdNum(m.priceInputMicro)))
    setMOutUsd(String(microToUsdNum(m.priceOutputMicro)))
    setMCacheReadUsd(String(microToUsdNum(m.priceCacheReadMicro)))
    setMCacheWriteUsd(String(microToUsdNum(m.priceCacheWriteMicro)))
    setMSortOrder(String(m.sortOrder))
    setMEnabled(m.enabled)
    setModelModalOpen(true)
  }

  const handleSaveModel = async (e: FormEvent) => {
    e.preventDefault()
    setModelBusy(true)
    setNotice(null)
    const payload = {
      id: mId.trim() || mUpstream.trim(),
      providerId: mProviderId,
      upstreamModel: mUpstream.trim(),
      displayName: mDisplay.trim() || mId.trim() || mUpstream.trim(),
      contextK: Number(mContextK) || 0,
      priceInput: Number(mInUsd) || 0,
      priceOutput: Number(mOutUsd) || 0,
      priceCacheRead: Number(mCacheReadUsd) || 0,
      priceCacheWrite: Number(mCacheWriteUsd) || 0,
      enabled: mEnabled,
      sortOrder: Number(mSortOrder) || 0,
    }
    try {
      if (editingModelPathId) {
        await updateAdminOfficialModel(editingModelPathId, payload)
      } else {
        await createAdminOfficialModels([payload])
      }
      setModelModalOpen(false)
      await loadAll()
      notify("ok", t("Model saved & broadcasted.", "模型配置已保存并广播。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setModelBusy(false)
    }
  }

  const handleToggleModelEnabled = async (m: OfficialModelAdmin, next: boolean) => {
    await updateAdminOfficialModel(m.id, {
      id: m.id,
      providerId: m.providerId,
      upstreamModel: m.upstreamModel,
      displayName: m.displayName,
      contextK: m.contextK,
      priceInput: microToUsdNum(m.priceInputMicro),
      priceOutput: microToUsdNum(m.priceOutputMicro),
      priceCacheRead: microToUsdNum(m.priceCacheReadMicro),
      priceCacheWrite: microToUsdNum(m.priceCacheWriteMicro),
      enabled: next,
      sortOrder: m.sortOrder,
    })
    await loadAll()
  }

  // ── Jev Actions (commit clean mutations without naked input walls) ──
  const commitJevUpstreams = async (
    nextUpstreams: Array<{ id: string; baseUrl: string; apiKey?: string; enabled: boolean }>,
    nextPriceUsd?: number,
    nextModel?: string,
  ): Promise<boolean> => {
    if (!jevState) return false
    setJevBusy(true)
    setNotice(null)
    try {
      const updated = await saveAdminJev({
        priceInputUsd: nextPriceUsd ?? microToUsdNum(jevState.jev.priceInputMicro),
        model: nextModel ?? jevState.jev.model,
        upstreams: nextUpstreams,
      })
      setJevState(updated)
      setJevPriceUsd(String(microToUsdNum(updated.jev.priceInputMicro)))
      setJevModel(updated.jev.model)
      notify("ok", t("Jev config saved & broadcasted.", "Jev 渠道配置已保存并广播。"))
      return true
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
      return false
    } finally {
      setJevBusy(false)
    }
  }

  const handleSaveJevMeta = async (e: FormEvent) => {
    e.preventDefault()
    if (!jevState) return
    const ok = await commitJevUpstreams(
      jevState.jev.upstreams.map((u) => ({ id: u.id, baseUrl: u.baseUrl, enabled: u.enabled })),
      Number(jevPriceUsd) || 0,
      jevModel,
    )
    if (ok) setJevMetaModalOpen(false)
  }

  const openNewJevUpstream = () => {
    setEditingJevUpId(null)
    setJevUpUrl("https://")
    setJevUpKey("")
    setJevUpEnabled(true)
    setJevUpModalOpen(true)
  }

  const openEditJevUpstream = (u: OfficialJevUpstream) => {
    setEditingJevUpId(u.id)
    setJevUpUrl(u.baseUrl)
    setJevUpKey("")
    setJevUpEnabled(u.enabled)
    setJevUpModalOpen(true)
  }

  const handleSaveJevUpstreamModal = async (e: FormEvent) => {
    e.preventDefault()
    if (!jevState) return
    const existing = jevState.jev.upstreams.map((u) => ({
      id: u.id,
      baseUrl: u.baseUrl,
      apiKey: undefined as string | undefined,
      enabled: u.enabled,
    }))
    let ok = false
    if (editingJevUpId) {
      const next = existing.map((u) =>
        u.id === editingJevUpId
          ? { id: u.id, baseUrl: jevUpUrl.trim(), apiKey: jevUpKey.trim() || undefined, enabled: jevUpEnabled }
          : u,
      )
      ok = await commitJevUpstreams(next)
    } else {
      ok = await commitJevUpstreams([
        ...existing,
        { id: "", baseUrl: jevUpUrl.trim(), apiKey: jevUpKey.trim(), enabled: jevUpEnabled },
      ])
    }
    if (ok) setJevUpModalOpen(false)
  }

  const handleMoveJevUpstream = async (idx: number, delta: -1 | 1) => {
    if (!jevState) return
    const target = idx + delta
    if (target < 0 || target >= jevState.jev.upstreams.length) return
    const next = jevState.jev.upstreams.map((u) => ({ id: u.id, baseUrl: u.baseUrl, enabled: u.enabled }))
    const [moved] = next.splice(idx, 1)
    next.splice(target, 0, moved!)
    await commitJevUpstreams(next)
  }

  const handleTestJevUpstream = async (u: OfficialJevUpstream) => {
    setJevTestingId(u.id)
    try {
      const res = await testAdminJevUpstream({ id: u.id, baseUrl: u.baseUrl })
      setJevTestMap((prev) => ({ ...prev, [u.id]: res }))
    } finally {
      setJevTestingId(null)
    }
  }

  const handleSavePreamble = async (e: FormEvent) => {
    e.preventDefault()
    setPreBusy(true)
    setNotice(null)
    try {
      const res = await updateAdminOfficialPreamble({ preamble: preText, enabled: preEnabled })
      setPreamble((cur) => (cur ? { ...cur, preamble: res.preamble, enabled: res.enabled } : cur))
      setPreText(res.preamble)
      notify("ok", t("Cloud preamble saved & broadcasted.", "云端前缀提示词已保存并广播。"))
    } catch (err) {
      notify("err", err instanceof Error ? err.message : t("Save failed", "保存失败"))
    } finally {
      setPreBusy(false)
    }
  }

  const preCharCount = [...preText].length

  return (
    <div className="space-y-4">
      {/* 顶部子标签 + 唯一对应主动作按钮 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="no-scrollbar inline-flex max-w-full overflow-x-auto rounded-full bg-white p-1 shadow-[0_2px_10px_-6px_rgba(20,20,22,0.12)] ring-1 ring-black/[0.06]">
          {(
            [
              { id: "providers", label: t("Providers", "上游供应商"), icon: Layers, count: providers.length },
              { id: "models", label: t("Models", "模型与定价"), icon: Cpu, count: models.length },
              { id: "jev", label: t("Jev Channel", "Jev 渠道"), icon: Sparkles },
              { id: "preamble", label: t("Preamble", "前缀提示词"), icon: FileText },
            ] as Array<{ id: SubTab; label: string; icon: typeof Layers; count?: number }>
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
                    layoutId="admin-official-subtab"
                    transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                    className="absolute inset-0 rounded-full bg-[#1c57e8]"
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

        {subTab === "providers" && (
          <button
            type="button"
            onClick={openNewProvider}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Add Provider", "新增供应商")}</span>
          </button>
        )}
        {subTab === "models" && (
          <button
            type="button"
            onClick={openNewModel}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Add Model", "新增模型")}</span>
          </button>
        )}
        {subTab === "jev" && (
          <button
            type="button"
            onClick={openNewJevUpstream}
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{t("Add Upstream", "添加上游节点")}</span>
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
        {/* ── 1. 上游供应商（全宽紧凑窄行表） ── */}
        {subTab === "providers" && (
          <motion.div
            key="off-prov"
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
                      <th className="whitespace-nowrap px-4 py-2.5 font-medium">{t("Provider", "供应商")}</th>
                      <th className="whitespace-nowrap px-3 py-2.5 font-medium">{t("Protocol", "协议")}</th>
                      <th className="hidden whitespace-nowrap px-3 py-2.5 font-medium lg:table-cell">Base URL</th>
                      <th className="whitespace-nowrap px-3 py-2.5 text-right font-medium">{t("Models", "挂载模型")}</th>
                      <th className="whitespace-nowrap px-3 py-2.5 font-medium">{t("Enabled", "启用")}</th>
                      <th className="whitespace-nowrap px-4 py-2.5 text-right font-medium">{t("Actions", "操作")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {providers.map((p) => {
                      const count = models.filter((m) => m.providerId === p.id).length
                      return (
                        <tr key={p.id} className="hover:bg-[#fafafa]">
                          <td className="px-4 py-3">
                            <div className="font-semibold text-[#141416]">{p.name}</div>
                            <div className="max-w-[200px] truncate font-mono text-[10.5px] text-[#8e8e94] lg:hidden">
                              {p.baseUrl}
                            </div>
                          </td>
                          <td className="whitespace-nowrap px-3 py-3">
                            <span className="rounded-full bg-blue-50 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#1c57e8]">
                              {p.protocol}
                            </span>
                          </td>
                          <td className="hidden max-w-[260px] truncate px-3 py-3 font-mono text-[#52525b] lg:table-cell">
                            {p.baseUrl}
                          </td>
                          <td className="whitespace-nowrap px-3 py-3 text-right font-mono font-semibold text-[#141416]">
                            {count}
                          </td>
                          <td className="whitespace-nowrap px-3 py-3">
                            <PrismSwitch
                              checked={p.enabled}
                              color={VTL_PALETTE.emerald}
                              ariaLabel={`Toggle ${p.name}`}
                              onChange={(next) => void handleToggleProviderEnabled(p, next)}
                            />
                          </td>
                          <td className="whitespace-nowrap px-4 py-3 text-right">
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => void handleFetchUpstream(p)}
                                className="inline-flex h-8 items-center gap-1 rounded-full bg-blue-50 px-3 text-[11.5px] font-semibold text-[#1c57e8] hover:bg-blue-100"
                              >
                                <Download className="h-3 w-3" />
                                <span>{t("Fetch", "拉取模型")}</span>
                              </button>
                              <button
                                type="button"
                                onClick={() => openEditProvider(p)}
                                className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                                aria-label={`Edit ${p.name}`}
                              >
                                <Edit3 className="h-3.5 w-3.5" />
                              </button>
                              <button
                                type="button"
                                onClick={() => handleDeleteProvider(p)}
                                className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100"
                                aria-label={`Delete ${p.name}`}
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

              {/* 手机紧凑行表 */}
              <div className="divide-y divide-black/[0.05] md:hidden">
                {providers.map((p) => {
                  const count = models.filter((m) => m.providerId === p.id).length
                  return (
                    <div key={p.id} className="space-y-2.5 px-4 py-3.5">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <p className="truncate text-[13.5px] font-semibold text-[#141416]">{p.name}</p>
                            <span className="rounded-full bg-blue-50 px-2 py-0.2 font-mono text-[10px] font-semibold text-[#1c57e8]">
                              {p.protocol}
                            </span>
                          </div>
                          <p className="mt-0.5 truncate font-mono text-[11px] text-[#71717a]">{p.baseUrl}</p>
                        </div>
                        <PrismSwitch
                          checked={p.enabled}
                          color={VTL_PALETTE.emerald}
                          ariaLabel={`Toggle ${p.name}`}
                          onChange={(next) => void handleToggleProviderEnabled(p, next)}
                        />
                      </div>
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono text-[11.5px] text-[#71717a]">
                          {count} {t("models", "个模型")}
                        </span>
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => void handleFetchUpstream(p)}
                            className="inline-flex h-7.5 items-center gap-1 rounded-full bg-blue-50 px-2.5 text-[11.5px] font-semibold text-[#1c57e8]"
                          >
                            <Download className="h-3 w-3" />
                            <span>{t("Fetch", "拉取")}</span>
                          </button>
                          <button
                            type="button"
                            onClick={() => openEditProvider(p)}
                            className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b]"
                          >
                            <Edit3 className="h-3.5 w-3.5" />
                          </button>
                          <button
                            type="button"
                            onClick={() => handleDeleteProvider(p)}
                            className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-rose-50 text-rose-600"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      </div>
                    </div>
                  )
                })}
              </div>
            </PrismCard>
          </motion.div>
        )}

        {/* ── 2. 模型与定价（紧凑筛选栏 + 全宽窄行价格表） ── */}
        {subTab === "models" && (
          <motion.div
            key="off-models"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <PrismSelect
                  value={modelProvFilter}
                  onChange={setModelProvFilter}
                  ariaLabel={t("Filter by provider", "按供应商筛选")}
                  options={[
                    { value: "ALL", label: t("All providers", "全部供应商") },
                    ...providers.map((p) => ({ value: p.id, label: p.name, meta: p.protocol })),
                  ]}
                />
                <div className="inline-flex items-center gap-0.5 rounded-[10px] border border-black/[0.08] bg-white p-0.5">
                  {(
                    [
                      { id: "all", label: t("All", "全部") },
                      { id: "enabled", label: t("Listed", "已上架") },
                      { id: "disabled", label: t("Hidden", "已下架") },
                    ] as const
                  ).map((st) => (
                    <button
                      key={st.id}
                      type="button"
                      onClick={() => setModelStatusFilter(st.id)}
                      className={`rounded-[8px] px-2.5 py-1 text-[11.5px] font-semibold transition ${
                        modelStatusFilter === st.id
                          ? "bg-[#f4f4f5] text-[#141416]"
                          : "text-[#71717a] hover:text-[#141416]"
                      }`}
                    >
                      {st.label}
                    </button>
                  ))}
                </div>
              </div>

              <label className="flex h-8.5 min-w-[180px] flex-1 items-center rounded-[10px] border border-black/[0.08] bg-white px-2.5 text-[12px] focus-within:border-black/25 sm:w-[220px] sm:flex-none">
                <Search className="mr-1.5 h-3.5 w-3.5 shrink-0 text-[#9a9aa0]" />
                <input
                  value={modelQuery}
                  onChange={(e) => setModelQuery(e.target.value)}
                  placeholder={t("Search model ID or name...", "搜索模型 ID 或名称...")}
                  className="w-full bg-transparent text-[#141416] outline-none placeholder:text-[#a1a1aa]"
                />
              </label>
            </div>

            <PrismCard className="overflow-hidden">
              <div className="hidden overflow-x-auto md:block">
                <table className="w-full text-left text-[12px]">
                  <thead className="border-b border-black/[0.06] bg-[#fafafa] text-[11px] uppercase tracking-[0.04em] text-[#8e8e94]">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">#</th>
                      <th className="px-3 py-2.5 font-medium">{t("Model", "模型")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Provider", "供应商")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("Ctx", "上下文")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("In $/1M", "输入 $/M")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("Out $/1M", "输出 $/M")}</th>
                      <th className="px-3 py-2.5 text-right font-medium">{t("Cache R/W", "缓存 读/写")}</th>
                      <th className="px-3 py-2.5 font-medium">{t("Listed", "上架")}</th>
                      <th className="px-4 py-2.5 text-right font-medium">{t("Actions", "操作")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-black/[0.05]">
                    {filteredModels.map((m) => (
                      <tr key={m.id} className="hover:bg-[#fafafa]">
                        <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[#8e8e94]">{m.sortOrder}</td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          <p className="font-semibold text-[#141416]">{m.displayName}</p>
                          <p className="font-mono text-[11px] text-[#71717a]">{m.id}</p>
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-[#52525b]">
                          {providerNameById.get(m.providerId) ?? m.providerId}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono text-[#52525b]">
                          {m.contextK}K
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono font-semibold text-[#141416]">
                          ${microToUsdNum(m.priceInputMicro)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono font-semibold text-[#141416]">
                          ${microToUsdNum(m.priceOutputMicro)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 text-right font-mono text-[#71717a]">
                          ${microToUsdNum(m.priceCacheReadMicro)} / ${microToUsdNum(m.priceCacheWriteMicro)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5">
                          <PrismSwitch
                            checked={m.enabled}
                            color={VTL_PALETTE.emerald}
                            ariaLabel={`Toggle ${m.id}`}
                            onChange={(next) => void handleToggleModelEnabled(m, next)}
                          />
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right">
                          <div className="inline-flex items-center gap-1.5">
                            <button
                              type="button"
                              onClick={() => openEditModel(m)}
                              className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                              aria-label={`Edit ${m.id}`}
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                            </button>
                            <button
                              type="button"
                              onClick={() =>
                                setConfirmDlg({
                                  title: t("Delete Official Model", "删除官方模型"),
                                  description: t(
                                    `Remove "${m.displayName}" (${m.id}) from the official catalog?`,
                                    `确定从官方目录删除模型「${m.displayName}」（${m.id}）？`,
                                  ),
                                  onConfirm: async () => {
                                    await deleteAdminOfficialModel(m.id)
                                    await loadAll()
                                  },
                                })
                              }
                              className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100"
                              aria-label={`Delete ${m.id}`}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              <div className="divide-y divide-black/[0.05] md:hidden">
                {filteredModels.map((m) => (
                  <div key={m.id} className="space-y-2 px-4 py-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="truncate text-[13.5px] font-semibold text-[#141416]">{m.displayName}</p>
                        <p className="truncate font-mono text-[11px] text-[#71717a]">
                          {m.id} · {m.contextK}K
                        </p>
                      </div>
                      <PrismSwitch
                        checked={m.enabled}
                        color={VTL_PALETTE.emerald}
                        ariaLabel={`Toggle ${m.id}`}
                        onChange={(next) => void handleToggleModelEnabled(m, next)}
                      />
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono text-[11.5px] text-[#52525b]">
                        In ${microToUsdNum(m.priceInputMicro)} · Out ${microToUsdNum(m.priceOutputMicro)}
                      </span>
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => openEditModel(m)}
                          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b]"
                        >
                          <Edit3 className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setConfirmDlg({
                              title: t("Delete Official Model", "删除官方模型"),
                              description: t(`Remove "${m.displayName}" (${m.id})?`, `确定删除模型「${m.displayName}」（${m.id}）？`),
                              onConfirm: async () => {
                                await deleteAdminOfficialModel(m.id)
                                await loadAll()
                              },
                            })
                          }
                          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-full bg-rose-50 text-rose-600"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </PrismCard>
          </motion.div>
        )}

        {/* ── 3. Jev 渠道（只读参数条 + 优先级节点表，所有编辑走轻量弹窗） ── */}
        {subTab === "jev" && (
          <motion.div
            key="off-jev"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
            className="space-y-4"
          >
            {/* 顶部只读渠道参数摘要条 */}
            <PrismCard className="flex flex-wrap items-center justify-between gap-4 px-5 py-4">
              <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
                <div>
                  <span className="text-[11px] font-semibold text-[#8e8e94]">{t("Status", "渠道状态")}</span>
                  <div className="mt-0.5">
                    <span
                      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11.5px] font-semibold ${
                        jevState?.available ? "bg-emerald-50 text-[#1f7a4c]" : "bg-amber-50 text-amber-700"
                      }`}
                    >
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          jevState?.available ? "bg-[#1f7a4c]" : "bg-amber-600"
                        }`}
                      />
                      {jevState?.available ? t("Available", "服务可用") : t("Unavailable", "未就绪")}
                    </span>
                  </div>
                </div>

                <div>
                  <span className="text-[11px] font-semibold text-[#8e8e94]">{t("Input Price", "输入单价")}</span>
                  <p className="mt-0.5 font-mono text-[15px] font-bold text-[#141416]">
                    ${jevState ? microToUsdNum(jevState.jev.priceInputMicro) : "0"}{" "}
                    <span className="text-[11px] font-normal text-[#8e8e94]">/ 1M</span>
                  </p>
                </div>

                <div>
                  <span className="text-[11px] font-semibold text-[#8e8e94]">{t("Model Override", "指定模型")}</span>
                  <p className="mt-0.5 font-mono text-[14px] font-semibold text-[#141416]">
                    {jevState?.jev.model || t("Upstream Default", "上游默认")}
                  </p>
                </div>
              </div>

              <button
                type="button"
                onClick={() => setJevMetaModalOpen(true)}
                className="inline-flex h-8.5 items-center gap-1.5 rounded-full bg-[#f4f5f7] px-3.5 text-[12px] font-semibold text-[#141416] hover:bg-black/[0.08]"
              >
                <SlidersHorizontal className="h-3.5 w-3.5" />
                <span>{t("Edit Price & Model", "修改单价与模型")}</span>
              </button>
            </PrismCard>

            {/* 优先级上游节点列表 */}
            <PrismCard className="divide-y divide-black/[0.05] overflow-hidden">
              <div className="flex items-center justify-between bg-[#fafafa] px-5 py-2.5 text-[11.5px] font-semibold text-[#71717a]">
                <span>{t("Ordered Upstreams (Top = Highest Priority)", "上游节点列表（越靠上优先级越高）")}</span>
                <span className="font-mono">{jevState?.jev.upstreams.length ?? 0} / 64</span>
              </div>
              {(jevState?.jev.upstreams ?? []).length === 0 ? (
                <div className="px-5 py-10 text-center text-[13px] text-[#8e8e94]">
                  {t("No Jev upstreams configured.", "暂无 Jev 上游节点，请点击右上角添加。")}
                </div>
              ) : (
                (jevState?.jev.upstreams ?? []).map((u, idx, arr) => {
                  const testRes = jevTestMap[u.id]
                  return (
                    <div
                      key={u.id}
                      className="flex flex-col justify-between gap-3 px-5 py-3.5 md:flex-row md:items-center"
                    >
                      <div className="flex min-w-0 flex-1 items-center gap-3">
                        <span className="inline-flex h-6.5 min-w-[28px] shrink-0 items-center justify-center rounded-full bg-violet-50 font-mono text-[11px] font-bold text-[#7c3aed]">
                          #{idx + 1}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <p className="truncate font-mono text-[12.5px] font-semibold text-[#141416]">
                              {u.baseUrl}
                            </p>
                            {u.keyHint && (
                              <span className="rounded-full bg-[#f4f5f7] px-2 py-0.2 font-mono text-[10.5px] text-[#71717a]">
                                Key {u.keyHint}
                              </span>
                            )}
                            {testRes && (
                              <span
                                className={`rounded-full px-2 py-0.2 font-mono text-[10.5px] font-semibold ${
                                  testRes.ok ? "bg-emerald-50 text-[#1f7a4c]" : "bg-rose-50 text-rose-600"
                                }`}
                              >
                                {testRes.ok ? `${t("OK", "连通")} ${testRes.latencyMs}ms` : testRes.error}
                              </span>
                            )}
                          </div>
                        </div>
                      </div>

                      <div className="flex shrink-0 flex-wrap items-center gap-2">
                        <button
                          type="button"
                          disabled={jevTestingId === u.id}
                          onClick={() => void handleTestJevUpstream(u)}
                          className="inline-flex h-8 items-center gap-1 rounded-full bg-[#f4f5f7] px-3 text-[11.5px] font-semibold text-[#141416] hover:bg-black/[0.08] disabled:opacity-45"
                        >
                          <Zap className="h-3 w-3 text-[#e85d2a]" />
                          <span>{jevTestingId === u.id ? "..." : t("Test", "测通")}</span>
                        </button>
                        <PrismSwitch
                          checked={u.enabled}
                          disabled={jevBusy}
                          color={VTL_PALETTE.violet}
                          ariaLabel={`Toggle Jev upstream ${idx + 1}`}
                          onChange={(next) => {
                            if (!jevState) return
                            void commitJevUpstreams(
                              jevState.jev.upstreams.map((row) =>
                                row.id === u.id
                                  ? { id: row.id, baseUrl: row.baseUrl, enabled: next }
                                  : { id: row.id, baseUrl: row.baseUrl, enabled: row.enabled },
                              ),
                            )
                          }}
                        />
                        <div className="inline-flex items-center gap-0.5">
                          <button
                            type="button"
                            disabled={idx === 0 || jevBusy}
                            onClick={() => void handleMoveJevUpstream(idx, -1)}
                            className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-[8px] text-[#71717a] hover:bg-black/[0.06] disabled:opacity-25"
                          >
                            <ArrowUp className="h-3.5 w-3.5" />
                          </button>
                          <button
                            type="button"
                            disabled={idx === arr.length - 1 || jevBusy}
                            onClick={() => void handleMoveJevUpstream(idx, 1)}
                            className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-[8px] text-[#71717a] hover:bg-black/[0.06] disabled:opacity-25"
                          >
                            <ArrowDown className="h-3.5 w-3.5" />
                          </button>
                        </div>
                        <button
                          type="button"
                          onClick={() => openEditJevUpstream(u)}
                          className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#f4f5f7] text-[#52525b] hover:text-[#141416]"
                        >
                          <Edit3 className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setConfirmDlg({
                              title: t("Remove Jev Upstream", "移除 Jev 上游节点"),
                              description: t(`Remove upstream "${u.baseUrl}"?`, `确定移除上游节点「${u.baseUrl}」？`),
                              onConfirm: async () => {
                                if (!jevState) return
                                await commitJevUpstreams(
                                  jevState.jev.upstreams
                                    .filter((row) => row.id !== u.id)
                                    .map((row) => ({ id: row.id, baseUrl: row.baseUrl, enabled: row.enabled })),
                                )
                              },
                            })
                          }
                          className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-rose-50 text-rose-600 hover:bg-rose-100"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  )
                })
              )}
            </PrismCard>
          </motion.div>
        )}

        {/* ── 4. 云端前缀提示词 ── */}
        {subTab === "preamble" && (
          <motion.div
            key="off-preamble"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={{ duration: 0.2, ease: EASE_GALLERY }}
          >
            <PrismCard className="p-5">
              <form onSubmit={handleSavePreamble} className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <h3 className="text-[15px] font-semibold text-[#141416]">
                      {t("Official Cloud Preamble", "官方渠道系统前缀提示词")}
                    </h3>
                    <p className="mt-0.5 text-[12px] text-[#71717a]">
                      {t(
                        "Injected at official gateway level (max 4000 characters; blank resets to default).",
                        "在官方渠道网关层自动注入，最多 4000 字；留空保存即恢复内置默认文本。",
                      )}
                    </p>
                  </div>
                  <div className="flex items-center gap-2.5">
                    <span className="text-[12px] font-medium text-[#52525b]">
                      {preEnabled ? t("Injecting", "已启用注入") : t("Bypassed", "已关闭")}
                    </span>
                    <PrismSwitch
                      checked={preEnabled}
                      color={VTL_PALETTE.vermilion}
                      onChange={setPreEnabled}
                      ariaLabel="Toggle official preamble"
                    />
                  </div>
                </div>

                <textarea
                  rows={8}
                  value={preText}
                  onChange={(e) => setPreText(e.target.value)}
                  className="w-full rounded-[16px] border border-black/[0.08] bg-[#fafafa] p-4 font-mono text-[12.5px] leading-[1.65] text-[#141416] outline-none focus:border-[#141416] focus:bg-white"
                />

                <div className="flex flex-wrap items-center justify-between gap-3">
                  <span
                    className={`font-mono text-[11.5px] ${
                      preCharCount > 4000 ? "font-semibold text-rose-600" : "text-[#8e8e94]"
                    }`}
                  >
                    {preCharCount} / 4000
                  </span>

                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => preamble && setPreText(preamble.default)}
                      className="inline-flex h-9 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3.5 text-[12px] font-medium text-[#52525b] hover:text-[#141416]"
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                      <span>{t("Restore Default", "填入默认文本")}</span>
                    </button>
                    <button
                      type="submit"
                      disabled={preBusy || preCharCount > 4000}
                      className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-40"
                    >
                      {preBusy ? "..." : t("Save & Broadcast", "保存并广播")}
                    </button>
                  </div>
                </div>
              </form>
            </PrismCard>
          </motion.div>
        )}
      </AnimatePresence>

      {/* ── Modals (Provider / Fetch Upstream / Model / Jev Meta / Jev Upstream) ── */}
      <PrismModal
        open={provModalOpen}
        title={editingProvId ? t("Edit Upstream Provider", "编辑上游供应商") : t("New Upstream Provider", "新增上游供应商")}
        onClose={() => setProvModalOpen(false)}
      >
        <form onSubmit={handleSaveProvider} className="space-y-3.5">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Name", "供应商名称")}</label>
            <input
              required
              value={provName}
              onChange={(e) => setProvName(e.target.value)}
              placeholder="Anthropic Direct US"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">{t("Protocol", "接口协议")}</label>
            <PrismSelect
              fullWidth
              value={provProtocol}
              onChange={(v) => setProvProtocol(v as OfficialProtocol)}
              options={[
                { value: "openai-v1", label: "OpenAI Chat (openai-v1)" },
                { value: "openai-responses", label: "OpenAI Responses (openai-responses)" },
                { value: "anthropic", label: "Anthropic Messages (anthropic)" },
              ]}
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">Base URL</label>
            <input
              required
              value={provBaseUrl}
              onChange={(e) => setProvBaseUrl(e.target.value)}
              placeholder="https://api.openai.com/v1"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">API Key</label>
            <input
              type="password"
              required={!editingProvId}
              value={provApiKey}
              onChange={(e) => setProvApiKey(e.target.value)}
              placeholder={editingProvId ? t("Leave blank to keep existing key", "留空则保留现有密钥") : "sk-..."}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex items-center justify-between pt-2">
            <div className="flex items-center gap-2">
              <PrismSwitch checked={provEnabled} color={VTL_PALETTE.cobalt} onChange={setProvEnabled} ariaLabel="Provider enabled" />
              <span className="text-[12.5px] text-[#52525b]">{provEnabled ? t("Enabled", "启用") : t("Disabled", "停用")}</span>
            </div>
            <div className="flex gap-2">
              <button type="button" onClick={() => setProvModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Cancel", "取消")}
              </button>
              <button
                type="submit"
                disabled={provBusy}
                className="h-9 rounded-full bg-[#1c57e8] px-4 text-[12.5px] font-semibold text-white hover:brightness-95 disabled:opacity-45"
              >
                {provBusy ? "..." : t("Save", "保存")}
              </button>
            </div>
          </div>
        </form>
      </PrismModal>

      <PrismModal
        open={Boolean(fetchProv)}
        title={t("Import Upstream Models", "批量拉取并导入上游模型")}
        subtitle={fetchProv ? `${fetchProv.name} · GET ${fetchProv.baseUrl}/models` : undefined}
        maxWidthClass="max-w-[540px]"
        onClose={() => setFetchProv(null)}
      >
        {fetchBusy && fetchedModels.length === 0 ? (
          <p className="py-8 text-center text-[13px] text-[#8e8e94]">
            {t("Fetching upstream model list...", "正在请求上游模型列表...")}
          </p>
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {fetchedModels.map((fm) => {
                const exists = models.some((m) => m.id === fm.id)
                const checked = selectedImportIds.has(fm.id)
                return (
                  <button
                    key={fm.id}
                    type="button"
                    disabled={exists}
                    onClick={() =>
                      setSelectedImportIds((prev) => {
                        const next = new Set(prev)
                        if (next.has(fm.id)) next.delete(fm.id)
                        else next.add(fm.id)
                        return next
                      })
                    }
                    className={`flex items-center justify-between gap-2 rounded-[12px] border px-3 py-2.5 text-left transition ${
                      exists
                        ? "border-black/[0.05] bg-[#fafafa] opacity-55"
                        : checked
                          ? "border-[#1c57e8] bg-blue-50/70"
                          : "border-black/[0.08] bg-white hover:border-black/25"
                    }`}
                  >
                    <div className="min-w-0">
                      <p className="truncate font-mono text-[12px] font-semibold text-[#141416]">{fm.id}</p>
                      <p className="text-[11px] text-[#8e8e94]">
                        {fm.contextK ? `${fm.contextK}K` : t("Context unknown", "上下文未知")}{" "}
                        {exists ? `· ${t("Already added", "已存在")}` : ""}
                      </p>
                    </div>
                    {!exists && checked && <Check className="h-3.5 w-3.5 shrink-0 text-[#1c57e8]" />}
                  </button>
                )
              })}
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setFetchProv(null)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Close", "关闭")}
              </button>
              <button
                type="button"
                disabled={selectedImportIds.size === 0 || fetchBusy}
                onClick={() => void handleBatchImportModels()}
                className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#1c57e8] px-4 text-[12.5px] font-semibold text-white disabled:opacity-40"
              >
                <Download className="h-3.5 w-3.5" />
                <span>{t(`Import (${selectedImportIds.size})`, `导入选中 (${selectedImportIds.size})`)}</span>
              </button>
            </div>
          </div>
        )}
      </PrismModal>

      <PrismModal
        open={modelModalOpen}
        title={editingModelPathId ? t("Edit Official Model", "编辑官方模型与定价") : t("Add Official Model", "新增官方模型")}
        maxWidthClass="max-w-[540px]"
        onClose={() => setModelModalOpen(false)}
      >
        <form onSubmit={handleSaveModel} className="space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Provider", "所属供应商")}</label>
              <PrismSelect
                fullWidth
                value={mProviderId}
                onChange={setMProviderId}
                options={providers.map((p) => ({ value: p.id, label: p.name, meta: p.protocol }))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Public ID", "对外模型 ID")}</label>
              <input
                required
                value={mId}
                onChange={(e) => setMId(e.target.value)}
                placeholder="claude-sonnet-4-6"
                className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Upstream Model", "上游模型名")}</label>
              <input
                required
                value={mUpstream}
                onChange={(e) => setMUpstream(e.target.value)}
                placeholder="claude-sonnet-4-6"
                className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Display Name", "展示名称")}</label>
              <input
                value={mDisplay}
                onChange={(e) => setMDisplay(e.target.value)}
                placeholder="Claude Sonnet 4.6"
                className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3 text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
              />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Ctx (K)", "上下文 K")}</label>
                <input
                  type="number"
                  min={0}
                  value={mContextK}
                  onChange={(e) => setMContextK(e.target.value)}
                  className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-2.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">{t("Sort", "排序")}</label>
                <input
                  type="number"
                  value={mSortOrder}
                  onChange={(e) => setMSortOrder(e.target.value)}
                  className="h-9 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-2.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
                />
              </div>
            </div>
          </div>

          <div className="rounded-[14px] bg-[#fafafa] p-3.5">
            <p className="mb-2.5 text-[11.5px] font-semibold text-[#71717a]">
              {t("Pricing (USD per 1M tokens)", "计费单价（美元 / 百万 tokens）")}
            </p>
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              {[
                { label: "Input", val: mInUsd, set: setMInUsd },
                { label: "Output", val: mOutUsd, set: setMOutUsd },
                { label: "Cache R", val: mCacheReadUsd, set: setMCacheReadUsd },
                { label: "Cache W", val: mCacheWriteUsd, set: setMCacheWriteUsd },
              ].map((f) => (
                <div key={f.label}>
                  <label className="mb-1 block text-[11px] text-[#71717a]">{f.label}</label>
                  <input
                    type="number"
                    step="0.01"
                    min={0}
                    value={f.val}
                    onChange={(e) => f.set(e.target.value)}
                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-2.5 font-mono text-[12px] outline-none focus:border-[#141416]"
                  />
                </div>
              ))}
            </div>
          </div>

          <div className="flex items-center justify-between pt-1">
            <div className="flex items-center gap-2">
              <PrismSwitch checked={mEnabled} color={VTL_PALETTE.emerald} onChange={setMEnabled} ariaLabel="Model listed" />
              <span className="text-[12.5px] text-[#52525b]">{t("Listed in catalog", "上架展示")}</span>
            </div>
            <div className="flex gap-2">
              <button type="button" onClick={() => setModelModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Cancel", "取消")}
              </button>
              <button
                type="submit"
                disabled={modelBusy}
                className="h-9 rounded-full bg-[#1c57e8] px-5 text-[12.5px] font-semibold text-white disabled:opacity-45"
              >
                {modelBusy ? "..." : t("Save Model", "保存模型")}
              </button>
            </div>
          </div>
        </form>
      </PrismModal>

      <PrismModal
        open={jevMetaModalOpen}
        title={t("Jev Channel Parameters", "修改 Jev 单价与默认模型")}
        onClose={() => setJevMetaModalOpen(false)}
      >
        <form onSubmit={handleSaveJevMeta} className="space-y-3.5">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              {t("Input Price (USD / 1M)", "输入单价（美元 / 百万 tokens）")}
            </label>
            <input
              type="number"
              step="0.01"
              min={0}
              required
              value={jevPriceUsd}
              onChange={(e) => setJevPriceUsd(e.target.value)}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              {t("Model Override (blank = upstream default)", "模型名（留空使用上游默认）")}
            </label>
            <input
              value={jevModel}
              onChange={(e) => setJevModel(e.target.value)}
              placeholder="systemone-v2-fast"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button type="button" onClick={() => setJevMetaModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
              {t("Cancel", "取消")}
            </button>
            <button type="submit" disabled={jevBusy} className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white">
              {t("Save", "保存")}
            </button>
          </div>
        </form>
      </PrismModal>

      <PrismModal
        open={jevUpModalOpen}
        title={editingJevUpId ? t("Edit Jev Upstream", "编辑 Jev 上游节点") : t("Add Jev Upstream", "添加 Jev 上游节点")}
        onClose={() => setJevUpModalOpen(false)}
      >
        <form onSubmit={handleSaveJevUpstreamModal} className="space-y-3.5">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              {t("Endpoint URL (must end with /systemone)", "节点地址（必须以 /systemone 结尾）")}
            </label>
            <input
              required
              value={jevUpUrl}
              onChange={(e) => setJevUpUrl(e.target.value)}
              placeholder="https://sg-edge.jev.example.org/api/systemone"
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">API Key</label>
            <input
              type="password"
              required={!editingJevUpId}
              value={jevUpKey}
              onChange={(e) => setJevUpKey(e.target.value)}
              placeholder={editingJevUpId ? t("Leave blank to keep existing key", "留空保留现有密钥") : t("Required", "必填")}
              className="h-9.5 w-full rounded-[11px] border border-black/[0.08] bg-[#fafafa] px-3.5 font-mono text-[12.5px] outline-none focus:border-[#141416] focus:bg-white"
            />
          </div>
          <div className="flex items-center justify-between pt-1">
            <div className="flex items-center gap-2">
              <PrismSwitch checked={jevUpEnabled} color={VTL_PALETTE.violet} onChange={setJevUpEnabled} ariaLabel="Upstream enabled" />
              <span className="text-[12.5px] text-[#52525b]">{t("Enabled", "启用节点")}</span>
            </div>
            <div className="flex gap-2">
              <button type="button" onClick={() => setJevUpModalOpen(false)} className="h-9 rounded-full px-3.5 text-[12px] text-[#71717a]">
                {t("Cancel", "取消")}
              </button>
              <button type="submit" disabled={jevBusy} className="h-9 rounded-full bg-[#141416] px-5 text-[12.5px] font-semibold text-white">
                {t("Save", "保存")}
              </button>
            </div>
          </div>
        </form>
      </PrismModal>

      <PrismConfirmDialog
        open={Boolean(confirmDlg)}
        title={confirmDlg?.title ?? ""}
        description={confirmDlg?.description ?? ""}
        confirmLabel={t("Confirm Delete", "确认删除")}
        cancelLabel={t("Cancel", "取消")}
        tone="danger"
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
