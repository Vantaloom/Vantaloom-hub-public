import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { AnimatePresence, motion } from "motion/react"
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Check,
  Lock,
  LogOut,
  Network,
  RefreshCw,
  Shield,
  ShieldAlert,
  SlidersHorizontal,
  Zap,
} from "lucide-react"

import { OpsAuthGateView, OpsRecoveryCodesModal } from "../components/ops/OpsAuthGateView"
import { OpsIngressTab } from "../components/ops/OpsIngressTab"
import { OpsMonitorTab } from "../components/ops/OpsMonitorTab"
import { OpsRescueTab } from "../components/ops/OpsRescueTab"
import { OpsServicesSearchNpmUpdateSection } from "../components/ops/OpsServicesSearchNpmUpdateSection"
import { OpsServicesSmtpSection } from "../components/ops/OpsServicesSmtpSection"
import type { OpsTab } from "../components/ops/opsFormatters"
import { renderTotpQrDataUrl } from "../lib/hubApi"
import {
  fetchOpsAuthStatus,
  fetchOpsOverview,
  loginOps2FA,
  logoutOps,
  startOps2FASetup,
  verifyOps2FASetup,
  type OpsOverview,
  type OpsSetupPayload,
  type OpsTrafficSnapshot,
} from "../lib/opsApi"

export function LocalOpsPage() {
  const [bootLoading, setBootLoading] = useState(true)
  const [initialized, setInitialized] = useState(false)
  const [authenticated, setAuthenticated] = useState(false)
  const [version, setVersion] = useState("1.0.0")

  const [setupData, setSetupData] = useState<OpsSetupPayload | null>(null)
  const [qrImgSrc, setQrImgSrc] = useState("")
  const [codeInput, setCodeInput] = useState("")
  const [authBusy, setAuthBusy] = useState(false)
  const [authErr, setAuthErr] = useState<string | null>(null)
  const [recoveryModalCodes, setRecoveryModalCodes] = useState<string[] | null>(null)

  const [activeTab, setActiveTab] = useState<OpsTab>("ingress")
  const [overview, setOverview] = useState<OpsOverview | null>(null)
  const [trafficLive, setTrafficLive] = useState<OpsTrafficSnapshot | null>(null)
  const [toast, setToast] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  const showToast = useCallback((tone: "ok" | "err", text: string) => {
    setToast({ tone, text })
  }, [])

  useEffect(() => {
    if (!toast) return
    const timer = window.setTimeout(() => setToast(null), 4200)
    return () => window.clearTimeout(timer)
  }, [toast])

  const handleOverviewUpdated = useCallback((ov: OpsOverview) => {
    setOverview(ov)
    if (ov.traffic) setTrafficLive(ov.traffic)
  }, [])

  const bootstrap = useCallback(async () => {
    setBootLoading(true)
    setAuthErr(null)
    try {
      const st = await fetchOpsAuthStatus()
      setInitialized(st.initialized)
      setAuthenticated(st.authenticated)
      if (st.version) setVersion(st.version)

      if (!st.initialized) {
        const s = await startOps2FASetup()
        setSetupData(s)
        if (s.qrPng) {
          setQrImgSrc(s.qrPng)
        } else if (s.otpauthUri) {
          setQrImgSrc(await renderTotpQrDataUrl(s.otpauthUri))
        }
      } else if (st.authenticated) {
        const ov = await fetchOpsOverview()
        handleOverviewUpdated(ov)
      }
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "连接本机运维服务失败")
    } finally {
      setBootLoading(false)
    }
  }, [handleOverviewUpdated])

  useEffect(() => {
    void bootstrap()
  }, [bootstrap])

  useEffect(() => {
    if (!authenticated || !overview?.npmMirror?.syncing) return
    const timer = window.setInterval(() => {
      void fetchOpsOverview()
        .then((ov) => handleOverviewUpdated(ov))
        .catch(() => {})
    }, 2200)
    return () => window.clearInterval(timer)
  }, [authenticated, overview?.npmMirror?.syncing, handleOverviewUpdated])

  const handleVerifySetup = async (e: FormEvent) => {
    e.preventDefault()
    if (!codeInput.trim()) return
    setAuthBusy(true)
    setAuthErr(null)
    try {
      const res = await verifyOps2FASetup(codeInput.trim())
      setInitialized(true)
      setAuthenticated(true)
      setCodeInput("")
      setRecoveryModalCodes(res.recoveryCodes)
      const ov = await fetchOpsOverview()
      handleOverviewUpdated(ov)
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "验证码校验失败")
    } finally {
      setAuthBusy(false)
    }
  }

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault()
    if (!codeInput.trim()) return
    setAuthBusy(true)
    setAuthErr(null)
    try {
      await loginOps2FA(codeInput.trim())
      setAuthenticated(true)
      setCodeInput("")
      const ov = await fetchOpsOverview()
      handleOverviewUpdated(ov)
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : "2FA 验证失败")
    } finally {
      setAuthBusy(false)
    }
  }

  const handleLogout = async () => {
    await logoutOps()
    setAuthenticated(false)
    setOverview(null)
    setTrafficLive(null)
    setCodeInput("")
  }

  const publicPanelHref = useMemo(() => {
    if (!overview) return ""
    if (overview.settings.publicUrl) return overview.settings.publicUrl
    if (overview.listener.publicRunning) {
      const host =
        overview.listener.publicHost === "0.0.0.0" || overview.listener.publicHost === "::"
          ? "127.0.0.1"
          : overview.listener.publicHost
      return `http://${host}:${overview.listener.publicPort}`
    }
    return ""
  }, [overview])

  const activeTraffic = trafficLive ?? overview?.traffic ?? null
  const activeEdge = activeTraffic?.edgeBridge ?? overview?.edgeBridge ?? null

  return (
    <div className="min-h-screen bg-[#f4f5f7] text-[#141416] selection:bg-[#141416] selection:text-white">
      <header className="sticky top-0 z-30 border-b border-black/[0.06] bg-white/88 backdrop-blur-xl">
        <div className="mx-auto flex h-14 max-w-[980px] items-center justify-between gap-3 px-4 sm:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px] bg-[#141416] text-white">
              <Shield className="h-4 w-4 text-[#e85d2a]" strokeWidth={2.3} />
            </span>
            <div className="flex items-center gap-2">
              <span className="truncate text-[14px] font-bold tracking-[-0.02em] text-[#141416]">
                Vantaloom Hub
              </span>
              <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#141416]/[0.06] px-2 py-0.5 text-[11px] font-semibold text-[#141416]">
                <Lock className="h-3 w-3 text-[#1f7a4c]" />
                本机运维 · 127.0.0.1
              </span>
              <span className="hidden rounded-full border border-black/[0.08] px-2 py-0.5 font-mono text-[11px] text-[#71717a] sm:inline-block">
                v{overview?.version ?? version}
              </span>
            </div>
          </div>

          {authenticated && (
            <div className="flex shrink-0 items-center gap-2">
              {publicPanelHref && (
                <a
                  href={publicPanelHref}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex h-8 items-center gap-1 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#141416] transition hover:bg-[#f4f5f7]"
                >
                  <span className="hidden sm:inline">打开对外面板</span>
                  <span className="sm:hidden">对外面板</span>
                  <ArrowUpRight className="h-3.5 w-3.5 text-[#71717a]" />
                </a>
              )}
              <button
                type="button"
                onClick={() => void handleLogout()}
                className="inline-flex h-8 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3 text-[12px] font-semibold text-[#52525b] transition hover:bg-[#f4f5f7] hover:text-[#141416]"
              >
                <LogOut className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">锁定离开</span>
              </button>
            </div>
          )}
        </div>
      </header>

      <AnimatePresence>
        {toast && (
          <motion.div
            initial={{ opacity: 0, y: -12 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -12 }}
            className="fixed left-1/2 top-16 z-50 w-[calc(100%-2rem)] max-w-[480px] -translate-x-1/2"
          >
            <div
              className={`flex items-center gap-2.5 rounded-[16px] border px-4 py-2.5 text-[12.5px] font-semibold shadow-[0_16px_38px_-12px_rgba(20,20,22,0.22)] ${
                toast.tone === "ok"
                  ? "border-emerald-200 bg-emerald-50/95 text-emerald-900"
                  : "border-rose-200 bg-rose-50/95 text-rose-900"
              }`}
            >
              {toast.tone === "ok" ? (
                <Check className="h-4 w-4 shrink-0 text-emerald-600" />
              ) : (
                <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
              )}
              <span className="min-w-0 flex-1">{toast.text}</span>
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      <main className="mx-auto max-w-[980px] px-4 py-6 sm:px-6 sm:py-8">
        {bootLoading ? (
          <div className="flex min-h-[55vh] items-center justify-center">
            <div className="flex items-center gap-2.5 text-[13px] font-medium text-[#71717a]">
              <RefreshCw className="h-4 w-4 animate-spin text-[#141416]" />
              正在连接本机内部运维服务…
            </div>
          </div>
        ) : !initialized || !authenticated ? (
          <OpsAuthGateView
            initialized={initialized}
            setupData={setupData}
            qrImgSrc={qrImgSrc}
            codeInput={codeInput}
            authBusy={authBusy}
            authErr={authErr}
            onCodeChange={setCodeInput}
            onVerifySetup={(e) => void handleVerifySetup(e)}
            onLogin={(e) => void handleLogin(e)}
          />
        ) : (
          <div className="space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="inline-flex w-full rounded-full border border-black/[0.07] bg-white p-1 shadow-[0_2px_8px_rgba(0,0,0,0.03)] sm:w-auto">
                {(
                  [
                    { id: "ingress", label: "监听与多源接入", mobileLabel: "监听接入", icon: Network },
                    { id: "monitor", label: "渠道流量与审计", mobileLabel: "流量审计", icon: Activity },
                    { id: "services", label: "发信、搜索与镜像", mobileLabel: "服务镜像", icon: SlidersHorizontal },
                    { id: "rescue", label: "应急账号接管", mobileLabel: "账号接管", icon: ShieldAlert },
                  ] as const
                ).map((tab) => {
                  const Icon = tab.icon
                  const active = activeTab === tab.id
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setActiveTab(tab.id)}
                      className={`relative flex min-w-0 flex-1 items-center justify-center gap-1 rounded-full px-2 py-2 text-[11.5px] font-semibold transition sm:flex-initial sm:gap-1.5 sm:px-3.5 sm:text-[12.5px] ${
                        active ? "bg-[#141416] text-white shadow-sm" : "text-[#52525b] hover:text-[#141416]"
                      }`}
                    >
                      <Icon className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate sm:hidden">{tab.mobileLabel}</span>
                      <span className="hidden truncate sm:inline">{tab.label}</span>
                    </button>
                  )
                })}
              </div>

              {overview && (
                <div className="flex flex-wrap items-center gap-2 text-[12px]">
                  <span
                    className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 font-semibold ${
                      overview.listener.publicRunning
                        ? "bg-emerald-50 text-emerald-700"
                        : "bg-rose-50 text-rose-700"
                    }`}
                  >
                    <span
                      className={`h-2 w-2 rounded-full ${
                        overview.listener.publicRunning ? "bg-emerald-500" : "bg-rose-500"
                      }`}
                    />
                    HTTP {overview.listener.publicRunning ? overview.listener.publicAddr : "异常"}
                  </span>
                  {overview.ingress?.directRunning && (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-[#1c57e8]/10 px-3 py-1 font-semibold text-[#1c57e8]">
                      <Zap className="h-3 w-3" />
                      直连 {overview.ingress.directPublicAddr}
                    </span>
                  )}
                </div>
              )}
            </div>

            {activeTab === "ingress" && overview && (
              <OpsIngressTab
                overview={overview}
                activeEdge={activeEdge}
                onOverviewUpdated={handleOverviewUpdated}
                showToast={showToast}
              />
            )}
            {activeTab === "monitor" && overview && (
              <OpsMonitorTab
                overview={overview}
                activeTraffic={activeTraffic}
                activeEdge={activeEdge}
                onTrafficUpdated={setTrafficLive}
                onOverviewUpdated={handleOverviewUpdated}
                showToast={showToast}
              />
            )}
            {activeTab === "services" && overview && (
              <div className="space-y-4">
                <OpsServicesSmtpSection
                  overview={overview}
                  onOverviewUpdated={handleOverviewUpdated}
                  showToast={showToast}
                />
                <OpsServicesSearchNpmUpdateSection
                  overview={overview}
                  onOverviewUpdated={handleOverviewUpdated}
                  showToast={showToast}
                />
              </div>
            )}
            {activeTab === "rescue" && (
              <OpsRescueTab onOverviewUpdated={handleOverviewUpdated} showToast={showToast} />
            )}
          </div>
        )}
      </main>

      <OpsRecoveryCodesModal
        codes={recoveryModalCodes}
        onClose={() => setRecoveryModalCodes(null)}
      />
    </div>
  )
}
