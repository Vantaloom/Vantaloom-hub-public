import { useState, type FormEvent } from "react"
import { Check, Copy, KeyRound, ShieldCheck } from "lucide-react"

import { PrismCard, PrismModal } from "../prism/PrismPrimitives"
import type { OpsSetupPayload } from "../../lib/opsApi"

interface OpsAuthGateProps {
  initialized: boolean
  setupData: OpsSetupPayload | null
  qrImgSrc: string
  codeInput: string
  authBusy: boolean
  authErr: string | null
  onCodeChange: (next: string) => void
  onVerifySetup: (e: FormEvent) => void
  onLogin: (e: FormEvent) => void
}

export function OpsAuthGateView({
  initialized,
  setupData,
  qrImgSrc,
  codeInput,
  authBusy,
  authErr,
  onCodeChange,
  onVerifySetup,
  onLogin,
}: OpsAuthGateProps) {
  const [copiedSecret, setCopiedSecret] = useState(false)

  if (!initialized) {
    return (
      <div className="mx-auto mt-2 max-w-[500px]">
        <PrismCard className="p-6 sm:p-7">
          <div className="flex items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-[12px] bg-[#1f7a4c]/10 text-[#1f7a4c]">
              <ShieldCheck className="h-5 w-5" />
            </span>
            <div>
              <h1 className="text-[17px] font-bold tracking-[-0.02em] text-[#141416]">
                初始化本机 2FA 运维认证
              </h1>
              <p className="text-[12px] text-[#71717a]">
                内部运维台不设密码，仅凭手机验证器 6 位动态码在本机解锁。
              </p>
            </div>
          </div>

          <div className="mt-5 flex flex-col items-center gap-4 rounded-[20px] border border-black/[0.06] bg-[#f8f9fb] p-4 sm:flex-row">
            <div className="flex h-[156px] w-[156px] shrink-0 items-center justify-center overflow-hidden rounded-[16px] border border-black/[0.08] bg-white p-2">
              {qrImgSrc ? (
                <img src={qrImgSrc} alt="Vantaloom Hub Ops 2FA QR" className="h-full w-full object-contain" />
              ) : (
                <span className="text-[12px] text-[#8e8e94]">二维码生成中</span>
              )}
            </div>
            <div className="min-w-0 flex-1 space-y-2.5 text-center sm:text-left">
              <div className="text-[12.5px] leading-[1.6] text-[#52525b]">
                请使用手机验证器扫描左侧二维码。
              </div>
              {setupData?.secret && (
                <div className="flex items-center justify-center gap-1.5 sm:justify-start">
                  <code className="min-w-0 flex-1 truncate rounded-[8px] border border-black/[0.08] bg-white px-2.5 py-1 font-mono text-[12px] font-semibold text-[#141416]">
                    {setupData.secret}
                  </code>
                  <button
                    type="button"
                    onClick={() => {
                      void navigator.clipboard?.writeText(setupData.secret)
                      setCopiedSecret(true)
                      window.setTimeout(() => setCopiedSecret(false), 1800)
                    }}
                    className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] border border-black/[0.08] bg-white px-2.5 text-[11.5px] font-semibold text-[#141416]"
                  >
                    {copiedSecret ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
                    {copiedSecret ? "已复制" : "复制"}
                  </button>
                </div>
              )}
            </div>
          </div>

          <form onSubmit={onVerifySetup} className="mt-5 space-y-3.5">
            <input
              type="text"
              inputMode="numeric"
              autoComplete="one-time-code"
              autoFocus
              maxLength={8}
              value={codeInput}
              onChange={(e) => onCodeChange(e.target.value.replace(/\s+/g, ""))}
              placeholder="000000"
              className="h-11 w-full rounded-[14px] border border-black/[0.1] bg-white px-4 text-center font-mono text-[18px] font-bold tracking-[0.28em] text-[#141416] outline-none focus:border-[#141416]"
            />
            {authErr && (
              <div className="rounded-[12px] border border-rose-200 bg-rose-50 px-3 py-2 text-[12px] font-medium text-rose-700">
                {authErr}
              </div>
            )}
            <button
              type="submit"
              disabled={authBusy || codeInput.trim().length < 6}
              className="h-10 w-full rounded-full bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
            >
              {authBusy ? "校验绑定中…" : "验证并进入本机运维台"}
            </button>
          </form>
        </PrismCard>
      </div>
    )
  }

  return (
    <div className="mx-auto mt-6 max-w-[420px]">
      <PrismCard className="p-6 sm:p-7">
        <div className="flex items-center gap-2.5">
          <span className="flex h-9 w-9 items-center justify-center rounded-[12px] bg-[#141416] text-white">
            <KeyRound className="h-4.5 w-4.5 text-[#e85d2a]" />
          </span>
          <div>
            <h1 className="text-[17px] font-bold tracking-[-0.02em] text-[#141416]">
              本机 2FA 运维认证
            </h1>
            <p className="text-[12px] text-[#71717a]">请输入手机验证器 6 位动态码或一次性恢复码</p>
          </div>
        </div>

        <form onSubmit={onLogin} className="mt-5 space-y-3.5">
          <input
            type="text"
            autoComplete="one-time-code"
            autoFocus
            maxLength={12}
            value={codeInput}
            onChange={(e) => onCodeChange(e.target.value.trim())}
            placeholder="6 位动态码 / 恢复码"
            className="h-11 w-full rounded-[14px] border border-black/[0.1] bg-white px-4 text-center font-mono text-[17px] font-bold tracking-[0.2em] text-[#141416] outline-none focus:border-[#141416]"
          />
          {authErr && (
            <div className="rounded-[12px] border border-rose-200 bg-rose-50 px-3 py-2 text-[12px] font-medium text-rose-700">
              {authErr}
            </div>
          )}
          <button
            type="submit"
            disabled={authBusy || codeInput.trim().length < 6}
            className="h-10 w-full rounded-full bg-[#141416] text-[13px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-45"
          >
            {authBusy ? "验证中…" : "解锁运维台"}
          </button>
        </form>
      </PrismCard>
    </div>
  )
}

export function OpsRecoveryCodesModal({
  codes,
  onClose,
}: {
  codes: string[] | null
  onClose: () => void
}) {
  const [copiedRecovery, setCopiedRecovery] = useState(false)
  return (
    <PrismModal
      open={Boolean(codes)}
      title="请妥善保存 8 个一次性恢复码"
      subtitle="当手机验证器遗失时，每个恢复码可替代动态码解锁一次本机运维台。"
      onClose={onClose}
    >
      <div className="grid grid-cols-2 gap-2 rounded-[16px] border border-black/[0.06] bg-[#f8f9fb] p-3.5 font-mono text-[13px] font-bold text-[#141416]">
        {(codes ?? []).map((c) => (
          <div key={c} className="rounded-[8px] bg-white px-3 py-1.5 text-center shadow-2xs">
            {c}
          </div>
        ))}
      </div>
      <div className="mt-4 flex items-center justify-end gap-2">
        <button
          type="button"
          onClick={() => {
            void navigator.clipboard?.writeText((codes ?? []).join("\n"))
            setCopiedRecovery(true)
            window.setTimeout(() => setCopiedRecovery(false), 1800)
          }}
          className="inline-flex h-9 items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-4 text-[12.5px] font-semibold text-[#141416]"
        >
          {copiedRecovery ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
          {copiedRecovery ? "已复制全部" : "复制全部"}
        </button>
        <button
          type="button"
          onClick={onClose}
          className="h-9 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white"
        >
          我已保存，继续
        </button>
      </div>
    </PrismModal>
  )
}
