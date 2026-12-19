import QRCode from "qrcode"
import type { IssueImage, IssueItem, IssueType, TwoFactorSetupResponse, TwoFactorStatus } from "./hubApiTypes"
import { HubApiError } from "./hubApiFormat"
import { getToken, isDemoSession, saveAuth, tryHubFetch } from "./hubApiCore"
import { demoStore } from "./hubApiDemo"

export async function fetchIssues(): Promise<{ issues: IssueItem[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issues: IssueItem[] }>("/api/issues", { method: "GET" }, true)
    if (res.ok) return { issues: res.data.issues ?? [], live: true }
    if (!res.offline) throw res.error
  }
  return { issues: [...demoStore.issues], live: false }
}

export async function createIssue(payload: {
  title: string
  type: IssueType
  content: string
  files?: File[]
}): Promise<IssueItem> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ issue: IssueItem }>(
      "/api/issues",
      {
        method: "POST",
        body: JSON.stringify({
          title: payload.title.trim(),
          type: payload.type,
          content: payload.content.trim(),
        }),
      },
      true,
    )
    if (res.ok) {
      const created = res.data.issue
      if (payload.files && payload.files.length > 0) {
        const failedNames: string[] = []
        for (const file of payload.files.slice(0, 10)) {
          const fd = new FormData()
          fd.append("image", file)
          const upRes = await tryHubFetch(`/api/issues/${encodeURIComponent(created.id)}/images`, { method: "POST", body: fd }, true)
          if (!upRes.ok) {
            failedNames.push(`${file.name} (${upRes.error.message})`)
          }
        }
        if (failedNames.length > 0) {
          throw new HubApiError(`反馈已提交，但部分附图上传失败：${failedNames.join("、")}`, 207)
        }
      }
      return created
    }
    if (!res.offline) throw res.error
  }
  const item: IssueItem = {
    id: `iss_${Math.floor(200 + Math.random() * 800)}`,
    userId: demoStore.user.id,
    title: payload.title.trim(),
    type: payload.type,
    content: payload.content.trim(),
    status: "pending",
    createdAt: new Date().toISOString(),
    images: payload.files?.map((f, idx) => ({
      id: `img_${idx}`,
      filename: f.name,
      mime: f.type || "image/png",
    })),
  }
  demoStore.issues = [item, ...demoStore.issues]
  return item
}


export async function changePassword(currentPassword: string, newPassword: string): Promise<void> {
  if (newPassword.length < 8) {
    throw new HubApiError("新密码至少需要 8 位字符", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      "/api/auth/password",
      { method: "POST", body: JSON.stringify({ currentPassword, newPassword }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
}

export async function fetchTwoFactorStatus(): Promise<{ status: TwoFactorStatus; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<TwoFactorStatus>("/api/auth/2fa", { method: "GET" }, true)
    if (res.ok) return { status: res.data, live: true }
    if (!res.offline) throw res.error
  }
  return { status: { ...demoStore.twoFactor }, live: false }
}

export async function renderTotpQrDataUrl(otpauthUri: string): Promise<string> {
  try {
    return await QRCode.toDataURL(otpauthUri, {
      width: 240,
      margin: 1,
      errorCorrectionLevel: "M",
      color: { dark: "#141416", light: "#ffffff" },
    })
  } catch {
    return ""
  }
}

export async function setupTwoFactor(password: string): Promise<TwoFactorSetupResponse> {
  if (!password) throw new HubApiError("请先输入当前登录密码", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<TwoFactorSetupResponse>(
      "/api/auth/2fa/setup",
      { method: "POST", body: JSON.stringify({ password }) },
      true,
    )
    if (res.ok) {
      const qrPng = res.data.qrPng || (await renderTotpQrDataUrl(res.data.otpauthUri))
      return { ...res.data, qrPng }
    }
    if (!res.offline) throw res.error
  }
  const secret = "JBSWY3DPEHPK3PXP7VTL4K2M"
  const otpauthUri = `otpauth://totp/Vantaloom:${encodeURIComponent(demoStore.user.email)}?secret=${secret}&issuer=Vantaloom`
  const qrPng = await renderTotpQrDataUrl(otpauthUri)
  return {
    secret,
    otpauthUri,
    qrPng,
  }
}

export async function enableTwoFactor(code: string): Promise<{ recoveryCodes: string[] }> {
  if (!/^\d{6}$/.test(code.trim())) {
    throw new HubApiError("请输入验证器里的 6 位数字验证码", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ enabled: boolean; recoveryCodes: string[] }>(
      "/api/auth/2fa/enable",
      { method: "POST", body: JSON.stringify({ code: code.trim() }) },
      true,
    )
    if (res.ok) return { recoveryCodes: res.data.recoveryCodes }
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor = {
    enabled: true,
    enabledAt: new Date().toISOString(),
    recoveryRemaining: 8,
    minRuntimeVersion: "0.23.12",
  }
  demoStore.user.twoFactorEnabled = true
  saveAuth("demo-session-token", demoStore.user, true)
  return {
    recoveryCodes: [
      "VTL8-4K9P",
      "M2QR-7X3N",
      "H9WT-6B5C",
      "D4ZF-2Y8J",
      "K7LP-5V1R",
      "C3NX-9M6W",
      "T5GB-8H4Q",
      "R1JD-3S7F",
    ],
  }
}

export async function disableTwoFactor(password: string, code: string): Promise<void> {
  if (!password || !code.trim()) {
    throw new HubApiError("请填写当前密码与 6 位验证码（或恢复码）", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ enabled: boolean }>(
      "/api/auth/2fa/disable",
      { method: "POST", body: JSON.stringify({ password, code: code.trim() }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor = {
    enabled: false,
    recoveryRemaining: 0,
    minRuntimeVersion: "0.23.12",
  }
  demoStore.user.twoFactorEnabled = false
  saveAuth("demo-session-token", demoStore.user, true)
}

export async function regenerateRecoveryCodes(code: string): Promise<string[]> {
  if (!/^\d{6}$/.test(code.trim())) {
    throw new HubApiError("请输入验证器里的 6 位动态验证码", 400)
  }
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ recoveryCodes: string[] }>(
      "/api/auth/2fa/recovery-codes",
      { method: "POST", body: JSON.stringify({ code: code.trim() }) },
      true,
    )
    if (res.ok) return res.data.recoveryCodes
    if (!res.offline) throw res.error
  }
  demoStore.twoFactor.recoveryRemaining = 8
  return [
    "N6PK-2W8T",
    "Q4XM-9R1B",
    "F8JL-3C5V",
    "Y2DH-7N4G",
    "W9SV-6K2M",
    "B3RT-1P8X",
    "L5CQ-4Z9J",
    "G7MF-8D3H",
  ]
}
