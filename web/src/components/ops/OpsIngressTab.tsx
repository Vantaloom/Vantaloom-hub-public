import { useEffect, useState, type FormEvent } from "react"
import { Check, ChevronDown, Copy, Globe, Network } from "lucide-react"

import { PrismCard, PrismSelect, PrismSwitch, VTL_PALETTE } from "../prism/PrismPrimitives"
import {
  fetchOpsOverview,
  updateOpsIngress,
  updateOpsListener,
  type OpsEdgeBridgeInfo,
  type OpsOverview,
} from "../../lib/opsApi"
import { OpsEdgeBridgeCard } from "./OpsEdgeBridgeCard"
import type { OpsToastFn } from "./opsFormatters"

interface Props {
  overview: OpsOverview
  activeEdge: OpsEdgeBridgeInfo | null
  onOverviewUpdated: (ov: OpsOverview) => void
  showToast: OpsToastFn
}

const DEFAULT_STUN = "stun.miwifi.com:3478, stun.cloudflare.com:3478, stun.chat.bilibili.com:3478"

export function OpsIngressTab({ overview, activeEdge, onOverviewUpdated, showToast }: Props) {
  const [hostDraft, setHostDraft] = useState(overview.listener.publicHost || "0.0.0.0")
  const [portDraft, setPortDraft] = useState(String(overview.listener.publicPort || 6050))
  const [rebindBusy, setRebindBusy] = useState(false)

  const [publicUrlDraft, setPublicUrlDraft] = useState(overview.settings.publicUrl || "")
  const [directEnabled, setDirectEnabled] = useState(Boolean(overview.ingress?.directEnabled))
  const [directPublicAddr, setDirectPublicAddr] = useState(overview.ingress?.directPublicAddr || "")
  const [directListenPort, setDirectListenPort] = useState(
    overview.ingress && overview.ingress.directListenPort > 0
      ? String(overview.ingress.directListenPort)
      : "",
  )
  const [stunAddrs, setStunAddrs] = useState(overview.ingress?.stunAddrs || DEFAULT_STUN)
  const [allowedOrigins, setAllowedOrigins] = useState(overview.ingress?.allowedOrigins || "")
  const [ingressAdvancedOpen, setIngressAdvancedOpen] = useState(false)
  const [ingressBusy, setIngressBusy] = useState(false)
  const [copiedSpki, setCopiedSpki] = useState(false)

  useEffect(() => {
    setHostDraft(overview.listener.publicHost || "0.0.0.0")
    setPortDraft(String(overview.listener.publicPort || 6050))
  }, [overview.listener.publicHost, overview.listener.publicPort])

  const handleApplyListener = async (e: FormEvent) => {
    e.preventDefault()
    const portNum = Number.parseInt(portDraft.trim(), 10)
    if (!Number.isFinite(portNum) || portNum < 1 || portNum > 65535) {
      showToast("err", "端口必须在 1 到 65535 之间")
      return
    }
    setRebindBusy(true)
    try {
      const snap = await updateOpsListener(hostDraft.trim() || "0.0.0.0", portNum)
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      setHostDraft(snap.publicHost)
      setPortDraft(String(snap.publicPort))
      showToast("ok", `对外监听已立即切换至 ${snap.publicAddr}`)
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "切换监听端口失败")
    } finally {
      setRebindBusy(false)
    }
  }

  const handleSaveIngress = async (e: FormEvent) => {
    e.preventDefault()
    const listenPortNum = Number.parseInt(directListenPort.trim(), 10) || 0
    setIngressBusy(true)
    try {
      await updateOpsIngress({
        publicUrl: publicUrlDraft.trim(),
        directEnabled,
        directPublicAddr: directPublicAddr.trim(),
        directListenPort: listenPortNum,
        stunAddrs: stunAddrs.trim(),
        allowedOrigins: allowedOrigins.trim(),
      })
      const ov = await fetchOpsOverview()
      onOverviewUpdated(ov)
      showToast("ok", "多源连入与直连 TLS 配置已保存并热生效")
    } catch (err) {
      showToast("err", err instanceof Error ? err.message : "保存多源连入配置失败")
    } finally {
      setIngressBusy(false)
    }
  }

  return (
    <div className="space-y-4">
      <PrismCard className="p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
              <Network className="h-4 w-4 text-[#1c57e8]" />
              对外 HTTP 服务网卡与端口热修改
            </h2>
            <p className="mt-0.5 text-[12px] text-[#71717a]">
              绑定成功后平滑排空旧连接，无需重启 Hub 进程；若端口被占用则自动回退至原端口。
            </p>
          </div>
          {overview.listener.publicLastError && (
            <span className="rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-semibold text-rose-600">
              {overview.listener.publicLastError}
            </span>
          )}
        </div>

        <form
          onSubmit={(e) => void handleApplyListener(e)}
          className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-12 sm:items-end"
        >
          <div className="sm:col-span-6">
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">监听网卡地址</label>
            <PrismSelect
              value={hostDraft}
              options={(overview.listener.interfaces ?? []).map((it) => ({
                value: it.value,
                label: it.label,
              }))}
              onChange={setHostDraft}
              fullWidth
              ariaLabel="选择对外监听网卡"
            />
          </div>
          <div className="sm:col-span-3">
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">监听端口</label>
            <input
              type="number"
              min={1}
              max={65535}
              value={portDraft}
              onChange={(e) => setPortDraft(e.target.value)}
              className="h-9 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[13px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>
          <div className="sm:col-span-3">
            <button
              type="submit"
              disabled={rebindBusy}
              className="h-9 w-full rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
            >
              {rebindBusy ? "热切换中…" : "立即热切换"}
            </button>
          </div>
        </form>
      </PrismCard>

      <PrismCard className="p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="flex items-center gap-2 text-[15px] font-bold text-[#141416]">
                <Globe className="h-4 w-4 text-[#1f7a4c]" />
                多源连入与直连 TLS 加速配置
              </h2>
              <span
                className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                  overview.ingress?.directRunning
                    ? "bg-emerald-50 text-emerald-700"
                    : "bg-black/[0.05] text-[#71717a]"
                }`}
              >
                {overview.ingress?.directRunning
                  ? `直连监听中 (${overview.ingress.directBoundAddr})`
                  : "直连入口未开启"}
              </span>
            </div>
            <p className="mt-0.5 text-[12px] text-[#71717a]">
              统一管理 Cloudflare / 反代主域名、免经 CF 的公网 TLS 443 直连加速入口与 P2P STUN 打洞坐标。
            </p>
          </div>
        </div>

        <form onSubmit={(e) => void handleSaveIngress(e)} className="mt-4 space-y-4">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              主站对外域名 URL（CF / Nginx 入口）
            </label>
            <input
              type="url"
              value={publicUrlDraft}
              onChange={(e) => setPublicUrlDraft(e.target.value)}
              placeholder="https://hub.example.org"
              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>

          <div className="rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] p-4">
            <div className="flex items-center justify-between gap-4">
              <div>
                <div className="text-[13px] font-bold text-[#141416]">
                  启用公网 TLS 直连加速入口（免经 Cloudflare）
                </div>
                <div className="mt-0.5 text-[12px] text-[#71717a]">
                  直接在本机公网 TCP 端口（推荐 443）承载 VMH 官方模型网关与 Hub API，将国内连接延迟压回几十毫秒。
                </div>
              </div>
              <PrismSwitch
                checked={directEnabled}
                onChange={setDirectEnabled}
                color={VTL_PALETTE.emerald}
                ariaLabel="启用公网直连加速入口"
              />
            </div>

            {directEnabled && (
              <div className="mt-3.5 grid grid-cols-1 gap-3 sm:grid-cols-12">
                <div className="sm:col-span-8">
                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                    公网直连坐标（客户端拨号用的 IP或域名:端口）
                  </label>
                  <input
                    type="text"
                    required={directEnabled}
                    value={directPublicAddr}
                    onChange={(e) => setDirectPublicAddr(e.target.value)}
                    placeholder="例如 203.0.113.10:443"
                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                  />
                </div>
                <div className="sm:col-span-4">
                  <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                    本机监听端口（留空同上）
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={65535}
                    value={directListenPort}
                    onChange={(e) => setDirectListenPort(e.target.value)}
                    placeholder="默认自动提取"
                    className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12.5px] text-[#141416] outline-none focus:border-[#141416]"
                  />
                </div>
              </div>
            )}

            {overview.ingress?.directSpki && (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-[10px] border border-black/[0.06] bg-white px-3 py-2 text-[11.5px]">
                <div className="min-w-0 flex-1">
                  <span className="font-semibold text-[#52525b]">直连证书钉扎指纹 (Direct SPKI)：</span>
                  <code className="ml-1 break-all font-mono text-[#141416]">
                    {overview.ingress.directSpki}
                  </code>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    void navigator.clipboard?.writeText(overview.ingress.directSpki)
                    setCopiedSpki(true)
                    window.setTimeout(() => setCopiedSpki(false), 1800)
                  }}
                  className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-[#f8f9fb] px-2.5 text-[11px] font-semibold text-[#141416] hover:bg-black/[0.05]"
                >
                  {copiedSpki ? (
                    <Check className="h-3 w-3 text-emerald-600" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  {copiedSpki ? "已复制" : "复制指纹"}
                </button>
              </div>
            )}
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#52525b]">
              公共 STUN 打洞观测服务器（逗号分隔）
            </label>
            <input
              type="text"
              value={stunAddrs}
              onChange={(e) => setStunAddrs(e.target.value)}
              placeholder={DEFAULT_STUN}
              className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
            />
          </div>

          <div>
            <button
              type="button"
              onClick={() => setIngressAdvancedOpen((v) => !v)}
              className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#52525b] hover:text-[#141416]"
            >
              <ChevronDown
                className={`h-3.5 w-3.5 transition-transform ${
                  ingressAdvancedOpen ? "rotate-180" : ""
                }`}
              />
              跨域白名单（高级可选）
            </button>

            {ingressAdvancedOpen && (
              <div className="mt-3 rounded-[14px] border border-black/[0.06] bg-[#f8f9fb] p-3.5">
                <label className="mb-1 block text-[11.5px] font-semibold text-[#52525b]">
                  额外允许的浏览器 WSS Origin（逗号分隔，默认留空即可）
                </label>
                <input
                  type="text"
                  value={allowedOrigins}
                  onChange={(e) => setAllowedOrigins(e.target.value)}
                  placeholder="https://console.example.com"
                  className="h-8.5 w-full rounded-[10px] border border-black/[0.08] bg-white px-3 font-mono text-[12px] text-[#141416] outline-none focus:border-[#141416]"
                />
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <span className="text-[11.5px] text-[#71717a]">
              当前生效信令 WSS：
              <code className="ml-1 font-mono text-[#141416]">
                {overview.ingress?.effectiveWssUrl || "未配置域名"}
              </code>
            </span>
            <button
              type="submit"
              disabled={ingressBusy}
              className="h-8.5 rounded-full bg-[#141416] px-4 text-[12px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
            >
              {ingressBusy ? "应用中…" : "保存并热应用"}
            </button>
          </div>
        </form>
      </PrismCard>

      <OpsEdgeBridgeCard
        overview={overview}
        activeEdge={activeEdge}
        onOverviewUpdated={onOverviewUpdated}
        showToast={showToast}
      />
    </div>
  )
}
