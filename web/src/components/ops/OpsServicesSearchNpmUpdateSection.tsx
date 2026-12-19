import { useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import { DownloadCloud, Package, RefreshCw, Search, Trash2 } from "lucide-react"

import {
  PRISM_EASE_STANDARD,
  PrismCard,
  PrismConfirmDialog,
  PrismSelect,
  PrismSwitch,
  VTL_PALETTE,
} from "../prism/PrismPrimitives"
import {
  applyOpsUpdate,
  checkOpsUpdate,
  clearOpsNpmMirrorCache,
  fetchOpsOverview,
  testOpsSearch,
  triggerOpsNpmMirrorSync,
  updateOpsNpmMirror,
  updateOpsSearch,
  updateOpsSettings,
  type OpsOverview,
  type OpsReleaseCheck,
} from "../../lib/opsApi"
import { formatBytesText, formatTimeShort, type OpsToastFn } from "./opsFormatters"

const MIRROR_OPTIONS = [
  { value: "", label: "自动（GitHub 直连优先 + 国内镜像回退）" },
  { value: "https://ghfast.top/", label: "国内加速镜像 A (ghfast.top)" },
  { value: "https://gh-proxy.com/", label: "国内加速镜像 B (gh-proxy.com)" },
]

const NPM_INTERVAL_OPTIONS = [
  { value: "15", label: "每 15 分钟检查" },
  { value: "30", label: "每 30 分钟检查（默认推荐）" },
  { value: "60", label: "每 1 小时检查" },
  { value: "360", label: "每 6 小时检查" },
  { value: "1440", label: "每 24 小时检查" },
]

const NPM_SOURCE_OPTIONS = [
  { value: "auto", label: "智能加速（npmjs 强校验 + 国内镜像拉取）" },
  { value: "npmjs", label: "仅 npmjs.org 官方源" },
  { value: "npmmirror", label: "仅 npmmirror 国内镜像" },
]

const NPM_PLATFORM_ITEMS = [
  { id: "win32-x64", label: "Windows x64" },
  { id: "darwin-arm64", label: "macOS Apple Silicon" },
  { id: "linux-x64", label: "Linux x64" },
] as const

interface Props {
  overview: OpsOverview
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

export function OpsServicesSearchNpmUpdateSection({
  overview,
  onOverviewUpdated,
  showToast,
}: Props) {
  const [searchEndpoint, setSearchEndpoint] = useState(
    overview.search?.endpoint || "",
  )
  const [searchApiKey, setSearchApiKey] = useState("")
  const [searchSaveBusy, setSearchSaveBusy] = useState(false)
  const [searchTestBusy, setSearchTestBusy] = useState(false)

  const [npmEnabled, setNpmEnabled] = useState(Boolean(overview.npmMirror?.enabled))
  const [npmInterval, setNpmInterval] = useState(String(overview.npmMirror?.intervalMinutes || 30))
  const [npmSource, setNpmSource] = useState(overview.npmMirror?.upstreamSource || "auto")
  const [npmPlatforms, setNpmPlatforms] = useState<string[]>(
    overview.npmMirror?.platforms?.length
      ? overview.npmMirror.platforms
      : ["win32-x64", "darwin-arm64", "linux-x64"],
  )
  const [npmSaveBusy, setNpmSaveBusy] = useState(false)
  const [npmSyncTriggerBusy, setNpmSyncTriggerBusy] = useState(false)
  const [confirmClearNpmCache, setConfirmClearNpmCache] = useState(false)
  const [npmClearBusy, setNpmClearBusy] = useState(false)

  const [mirrorDraft, setMirrorDraft] = useState(overview.settings.mirrorUrl || "")
  const [releaseCheck, setReleaseCheck] = useState<OpsReleaseCheck | null>(null)
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [applyingUpdate, setApplyingUpdate] = useState(false)

  const handleSaveSearch = async (e: FormEvent) => {
    e.preventDefault()
    setSearchSaveBusy(true)
    try {
      await updateOpsSearch({
        endpoint: searchEndpoint.trim(),
        apiKey: searchApiKey.trim() || undefined,
      })
      setSearchApiKey("")
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "搜索网关上游配置已保存并热生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存搜索网关配置失败")
    } finally {
      setSearchSaveBusy(false)
    }
  }

  const handleProbeSearch = async () => {
    setSearchTestBusy(true)
    try {
      const res = await testOpsSearch({
        endpoint: searchEndpoint.trim(),
        apiKey: searchApiKey.trim() || undefined,
      })
      showToast("ok", `搜索连通成功（${res.count} 条结果，耗时 ${res.latencyMs}ms）`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "搜索连通探测失败")
    } finally {
      setSearchTestBusy(false)
    }
  }

  const toggleNpmPlatform = (id: string) => {
    setNpmPlatforms((prev) =>
      prev.includes(id)
        ? prev.length > 1
          ? prev.filter((x) => x !== id)
          : prev
        : [...prev, id],
    )
  }

  const saveNpmMirrorConfig = async (enabled: boolean) => {
    setNpmSaveBusy(true)
    try {
      await updateOpsNpmMirror({
        enabled,
        intervalMinutes: Number.parseInt(npmInterval, 10) || 30,
        upstreamSource: npmSource,
        platforms: npmPlatforms,
        retainVersions: overview.npmMirror?.retainVersions || 3,
      })
      setNpmEnabled(enabled)
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", enabled ? "npm 更新包镜像已开启" : "npm 更新包镜像已关闭")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "更新 npm 镜像设置失败")
    } finally {
      setNpmSaveBusy(false)
    }
  }

  const handleTriggerNpmSync = async () => {
    setNpmSyncTriggerBusy(true)
    try {
      await triggerOpsNpmMirrorSync()
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "已触发后台 npm 更新包同步任务")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "触发同步失败")
    } finally {
      setNpmSyncTriggerBusy(false)
    }
  }

  const handleConfirmClearNpm = async () => {
    setNpmClearBusy(true)
    try {
      await clearOpsNpmMirrorCache()
      setConfirmClearNpmCache(false)
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "已清空本地缓存的 npm 更新包")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "清空缓存失败")
    } finally {
      setNpmClearBusy(false)
    }
  }

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true)
    try {
      await updateOpsSettings({ mirrorUrl: mirrorDraft })
      const ck = await checkOpsUpdate(mirrorDraft)
      setReleaseCheck(ck)
      showToast("ok", ck.hasUpdate ? `发现新版本 v${ck.latestVersion}` : "当前已是最新版本")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "检查更新失败")
    } finally {
      setCheckingUpdate(false)
    }
  }

  const handleApplyUpdate = async () => {
    setApplyingUpdate(true)
    try {
      const res = await applyOpsUpdate(mirrorDraft)
      showToast("ok", res.targetVersion ? `已下载并准备升级至 v${res.targetVersion}` : `升级状态：${res.status}`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "在线升级失败")
    } finally {
      setApplyingUpdate(false)
    }
  }

  return (
    <>
      <PrismCard className="p-5 sm:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
            <Search className="h-4 w-4 text-[#1f7a4c]" />
            内置计量搜索网关（POST /api/search）
          </h2>
          {overview.search?.hasApiKey && (
            <span className="rounded-full bg-[#1f7a4c]/10 px-2 py-0.5 font-mono text-[10.5px] font-semibold text-[#1f7a4c]">
              密钥已密封 ({overview.search.keyHint || "已配置"})
            </span>
          )}
        </div>

        <form
          onSubmit={(e) => void handleSaveSearch(e)}
          className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-12 sm:items-end"
        >
          <div className="sm:col-span-6">
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">搜索接口地址</label>
            <input
              type="url"
              required
              value={searchEndpoint}
              onChange={(e) => setSearchEndpoint(e.target.value)}
              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="sm:col-span-6">
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">上游 API Key</label>
            <input
              type="password"
              autoComplete="new-password"
              value={searchApiKey}
              onChange={(e) => setSearchApiKey(e.target.value)}
              placeholder={
                overview.search?.hasApiKey ? "已加密保存，留空保持不变" : "输入上游 Bearer / Tavily Key"
              }
              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="flex flex-wrap justify-end gap-2 sm:col-span-12">
            <button
              type="button"
              disabled={searchTestBusy}
              onClick={() => void handleProbeSearch()}
              className="inline-flex h-8.5 items-center gap-1.5 rounded-full border border-black/[0.1] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] disabled:opacity-45"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${searchTestBusy ? "animate-spin" : ""}`} />
              {searchTestBusy ? "探测中…" : "测试搜索连通性"}
            </button>
            <button
              type="submit"
              disabled={searchSaveBusy}
              className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
            >
              {searchSaveBusy ? "保存中…" : "保存搜索配置"}
            </button>
          </div>
        </form>
      </PrismCard>

      <PrismCard className="p-5 sm:p-6">
        <div className="flex items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                <Package className="h-4 w-4 text-[#7c3aed]" />
                Vantaloom 本体 npm 更新包镜像
              </h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  npmEnabled ? "bg-emerald-50 text-emerald-700" : "bg-black/[0.05] text-[#71717a]"
                }`}
              >
                {npmEnabled
                  ? overview.npmMirror?.syncing
                    ? "正在拉取更新包…"
                    : overview.npmMirror?.latestVersion
                      ? `已缓存 v${overview.npmMirror.latestVersion}`
                      : "已开启待拉取"
                  : "默认已关闭"}
              </span>
            </div>
            <p className="mt-0.5 text-[12px] text-[#71717a]">
              开启后定时检测并预拉取 Vantaloom 最新运行时制品包（强校验官方 SHA-512 摘要）。
            </p>
          </div>

          <PrismSwitch
            checked={npmEnabled}
            disabled={npmSaveBusy}
            onChange={(next) => void saveNpmMirrorConfig(next)}
            color={VTL_PALETTE.violet}
            ariaLabel="开启 Vantaloom npm 更新包镜像"
          />
        </div>

        <AnimatePresence initial={false}>
          {npmEnabled && (
            <motion.div
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: "auto", opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.18, ease: PRISM_EASE_STANDARD }}
              className="overflow-hidden"
            >
              <div className="mt-4 space-y-3.5 border-t border-black/[0.05] pt-4">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-12 sm:items-end">
                  <div className="sm:col-span-5">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      定时检测间隔
                    </label>
                    <PrismSelect
                      value={npmInterval}
                      options={NPM_INTERVAL_OPTIONS}
                      onChange={setNpmInterval}
                      fullWidth
                      ariaLabel="选择 npm 检测间隔"
                    />
                  </div>
                  <div className="sm:col-span-5">
                    <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
                      上游拉取源
                    </label>
                    <PrismSelect
                      value={npmSource}
                      options={NPM_SOURCE_OPTIONS}
                      onChange={setNpmSource}
                      fullWidth
                      ariaLabel="选择 npm 上游源"
                    />
                  </div>
                  <div className="sm:col-span-2">
                    <button
                      type="button"
                      disabled={npmSaveBusy}
                      onClick={() => void saveNpmMirrorConfig(true)}
                      className="h-8.5 w-full rounded-[10px] border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#141416] hover:bg-[#f4f5f7] disabled:opacity-45"
                    >
                      保存参数
                    </button>
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2.5">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="mr-1 text-[12px] font-semibold text-[#52525b]">预缓存平台：</span>
                    {NPM_PLATFORM_ITEMS.map((plat) => {
                      const active = npmPlatforms.includes(plat.id)
                      return (
                        <button
                          key={plat.id}
                          type="button"
                          onClick={() => toggleNpmPlatform(plat.id)}
                          className={`h-7 rounded-full border px-2.5 text-[11.5px] font-semibold transition ${
                            active
                              ? "border-[#141416] bg-[#141416] text-white"
                              : "border-black/[0.08] bg-white text-[#71717a]"
                          }`}
                        >
                          {plat.label}
                        </button>
                      )
                    })}
                  </div>

                  <div className="flex items-center gap-2">
                    {(overview.npmMirror?.totalDiskBytes ?? 0) > 0 && (
                      <button
                        type="button"
                        onClick={() => setConfirmClearNpmCache(true)}
                        className="inline-flex h-8 items-center gap-1 rounded-full border border-rose-200 bg-rose-50 px-3 text-[11.5px] font-semibold text-rose-600 hover:bg-rose-100"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        清空缓存
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={npmSyncTriggerBusy || overview.npmMirror?.syncing}
                      onClick={() => void handleTriggerNpmSync()}
                      className="inline-flex h-8 items-center gap-1.5 rounded-full bg-[#141416] px-3.5 text-[11.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
                    >
                      <RefreshCw
                        className={`h-3.5 w-3.5 ${
                          overview.npmMirror?.syncing || npmSyncTriggerBusy ? "animate-spin" : ""
                        }`}
                      />
                      {overview.npmMirror?.syncing ? "正在拉取校验…" : "立即检测拉取"}
                    </button>
                  </div>
                </div>

                <div className="rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] px-3.5 py-3 text-[12px]">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[#52525b]">
                    <span>
                      本地占用：
                      <strong className="ml-1 font-mono text-[#141416]">
                        {formatBytesText(overview.npmMirror?.totalDiskBytes ?? 0)}
                      </strong>
                    </span>
                    <span className="font-mono text-[11px] text-[#8e8e94]">
                      最近检测：
                      {overview.npmMirror?.lastCheckAt
                        ? formatTimeShort(overview.npmMirror.lastCheckAt)
                        : "尚未执行"}
                    </span>
                  </div>
                </div>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </PrismCard>

      <PrismCard className="p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
              <DownloadCloud className="h-4 w-4 text-[#1f7a4c]" />
              Hub 版本与在线自更新
            </h2>
            <p className="mt-0.5 text-[12px] text-[#71717a]">
              当前版本 <code className="font-mono font-semibold text-[#141416]">v{overview.version}</code>
              {" · "}
              {overview.supervised ? "常驻看门狗守护中" : "单进程模式"}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <PrismSelect
              value={mirrorDraft}
              options={MIRROR_OPTIONS}
              onChange={(v) => setMirrorDraft(v)}
              ariaLabel="选择 GitHub 更新源"
            />
            <button
              type="button"
              disabled={checkingUpdate}
              onClick={() => void handleCheckUpdate()}
              className="inline-flex h-8.5 items-center gap-1.5 rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7] disabled:opacity-45"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? "animate-spin" : ""}`} />
              检查更新
            </button>
          </div>
        </div>

        {releaseCheck && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] px-4 py-3">
            <div className="text-[12.5px]">
              <span className="font-semibold text-[#141416]">远端最新：v{releaseCheck.latestVersion}</span>
              <span className="ml-2 text-[#71717a]">
                {releaseCheck.hasUpdate ? "发现可升级新版本（强制校验 SHA-256）" : "已是最新版本"}
              </span>
            </div>
            {releaseCheck.hasUpdate && (
              <button
                type="button"
                disabled={applyingUpdate}
                onClick={() => void handleApplyUpdate()}
                className="h-8.5 rounded-full bg-[#1f7a4c] px-4 text-[12px] font-semibold text-white transition hover:opacity-90 disabled:opacity-45"
              >
                {applyingUpdate ? "正在下载校验…" : `立即升级至 v${releaseCheck.latestVersion}`}
              </button>
            )}
          </div>
        )}
      </PrismCard>

      <PrismConfirmDialog
        open={confirmClearNpmCache}
        title="确认清空本地缓存的 Vantaloom 更新包？"
        description="将移除磁盘上已预拉取的压缩包文件；下次周期检测可重新拉取最新版本。"
        confirmLabel="确认清空"
        tone="warning"
        busy={npmClearBusy}
        onCancel={() => setConfirmClearNpmCache(false)}
        onConfirm={handleConfirmClearNpm}
      />
    </>
  )
}
