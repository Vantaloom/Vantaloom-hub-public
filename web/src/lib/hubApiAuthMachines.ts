import type { Machine, OfficialCatalog, PluginIndex, UsagePoint, User } from "./hubApiTypes"
import { HubApiError } from "./hubApiFormat"
import { clearAuth, getCachedUser, getToken, isDemoSession, saveAuth, tryHubFetch } from "./hubApiCore"
import { currentPlatform } from "./releasePlatform"
import { DEMO_USER, demoStore } from "./hubApiDemo"

export async function fetchPluginIndex(): Promise<{ data: PluginIndex; live: boolean }> {
  const res = await tryHubFetch<PluginIndex>("/api/plugins", { method: "GET" }, false)
  if (res.ok && res.data && Array.isArray(res.data.plugins)) {
    const platform = currentPlatform()
    const plugins = res.data.plugins.map((plugin) => {
      if (!plugin.platformAssets) return plugin
      return { ...plugin, installUrl: plugin.platformAssets[platform] ?? "", sha256: plugin.platformSha256?.[platform] ?? "" }
    })
    return { data: { ...res.data, plugins }, live: true }
  }
  return { data: { count: 0, plugins: [] }, live: false }
}

export async function fetchPluginExamples(): Promise<{ data: PluginIndex; live: boolean }> {
  const res = await tryHubFetch<PluginIndex>("/api/plugin-examples", { method: "GET" }, false)
  if (res.ok && res.data && Array.isArray(res.data.plugins)) {
    return { data: res.data, live: true }
  }
  return { data: { count: 0, plugins: [] }, live: false }
}

// ── Auth APIs (1:1 with Hub server/internal/api/auth_*.go & twofactor.go) ───

export async function sendRegisterCode(email: string): Promise<{
  status: "sent" | "not_required"
  resendAfter?: number
  expiresIn?: number
  demo?: boolean
}> {
  const clean = email.trim().toLowerCase()
  if (!clean || !clean.includes("@")) {
    throw new HubApiError("请输入有效的邮箱地址", 400, "invalid_email")
  }
  if (clean.split("@")[0]?.includes("+")) {
    throw new HubApiError("邮箱地址里不能带「+」别名，请使用邮箱的原始地址", 400, "email_alias_not_allowed")
  }

  const res = await tryHubFetch<{
    status: "sent" | "not_required"
    resendAfter?: number
    expiresIn?: number
  }>(
    "/api/auth/register/code",
    { method: "POST", body: JSON.stringify({ email: clean }) },
    false,
  )
  if (res.ok) return res.data
  if (!res.offline) throw res.error
  return { status: "sent", resendAfter: 60, expiresIn: 600, demo: true }
}

export async function loginHub(payload: {
  email: string
  password: string
  totpCode?: string
}): Promise<{ token: string; user: User; demo: boolean }> {
  const res = await tryHubFetch<{ token: string; user: User }>(
    "/api/auth/login",
    {
      method: "POST",
      body: JSON.stringify({
        email: payload.email.trim(),
        password: payload.password,
        twoFactor: true,
        ...(payload.totpCode ? { totpCode: payload.totpCode.trim() } : {}),
      }),
    },
    false,
  )
  if (res.ok) {
    saveAuth(res.data.token, res.data.user, false)
    return { ...res.data, demo: false }
  }
  if (!res.offline) throw res.error

  // Standalone demo behavior: supports simulating 2FA prompt when email contains "2fa"
  const email = payload.email.trim().toLowerCase()
  if (email.includes("2fa") && !payload.totpCode?.trim()) {
    throw new HubApiError(
      "请输入验证器里的 6 位验证码（或一个恢复码）",
      401,
      "two_factor_required",
    )
  }
  const user: User = {
    ...demoStore.user,
    email: email || demoStore.user.email,
    name: email ? email.split("@")[0]!.slice(0, 24) : demoStore.user.name,
    twoFactorEnabled: email.includes("2fa") ? true : demoStore.twoFactor.enabled,
  }
  demoStore.user = user
  saveAuth("demo-session-token", user, true)
  return { token: "demo-session-token", user, demo: true }
}

export async function registerHub(payload: {
  name: string
  email: string
  password: string
  code: string
}): Promise<{ token: string; user: User; demo: boolean }> {
  const res = await tryHubFetch<{ token: string; user: User }>(
    "/api/auth/register",
    {
      method: "POST",
      body: JSON.stringify({
        name: payload.name.trim(),
        email: payload.email.trim(),
        password: payload.password,
        code: payload.code.trim(),
      }),
    },
    false,
  )
  if (res.ok) {
    saveAuth(res.data.token, res.data.user, false)
    return { ...res.data, demo: false }
  }
  if (!res.offline) throw res.error

  const user: User = {
    id: `usr_${Date.now()}`,
    name: payload.name.trim() || "demo",
    email: payload.email.trim().toLowerCase(),
    isAdmin: false,
    createdAt: new Date().toISOString(),
    twoFactorEnabled: false,
  }
  demoStore.user = user
  saveAuth("demo-session-token", user, true)
  return { token: "demo-session-token", user, demo: true }
}

export function enterDemoSession(): User {
  saveAuth("demo-session-token", demoStore.user, true)
  return demoStore.user
}

export async function fetchMe(): Promise<{ user: User; demo: boolean } | null> {
  const token = getToken()
  if (!token) return null
  if (isDemoSession()) {
    const u = { ...(getCachedUser() ?? demoStore.user), isAdmin: true }
    saveAuth("demo-session-token", u, true)
    return { user: u, demo: true }
  }
  const res = await tryHubFetch<User>("/api/auth/me", { method: "GET" }, true)
  if (res.ok) {
    saveAuth(token, res.data, false)
    return { user: res.data, demo: false }
  }
  if (!res.offline && (res.error.status === 401 || res.error.status === 403 || res.error.status === 404)) {
    clearAuth()
    return null
  }
  const cached = getCachedUser()
  return cached ? { user: cached, demo: Boolean(res.offline && import.meta.env.DEV) } : null
}

// ── User Console APIs ───────────────────────────────────────────────────────

export async function fetchMachines(): Promise<{ machines: Machine[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<Machine[]>("/api/machines", { method: "GET" }, true)
    if (res.ok) return { machines: Array.isArray(res.data) ? res.data : [], live: true }
    if (!res.offline) throw res.error
  }
  return { machines: [...demoStore.machines], live: false }
}

export async function renameMachine(id: string, name: string): Promise<void> {
  const clean = name.trim().slice(0, 64)
  if (!clean) throw new HubApiError("设备名不能为空", 400)
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      `/api/machines/${encodeURIComponent(id)}`,
      { method: "PUT", body: JSON.stringify({ name: clean }) },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.machines = demoStore.machines.map((m) => (m.id === id ? { ...m, name: clean } : m))
}

export async function deleteMachine(id: string): Promise<void> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ status: string }>(
      `/api/machines/${encodeURIComponent(id)}`,
      { method: "DELETE" },
      true,
    )
    if (res.ok) return
    if (!res.offline) throw res.error
  }
  demoStore.machines = demoStore.machines.filter((m) => m.id !== id)
}

export async function fetchOfficialCatalog(): Promise<{ catalog: OfficialCatalog; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<OfficialCatalog>("/api/official/catalog", { method: "GET" }, true)
    if (res.ok) return { catalog: res.data, live: true }
    if (!res.offline) throw res.error
  }
  return { catalog: structuredClone(demoStore.catalog), live: false }
}

export async function fetchBillingUsage(range: "24h" | "7d" | "30d"): Promise<{ points: UsagePoint[]; live: boolean }> {
  if (!isDemoSession()) {
    const res = await tryHubFetch<{ points: UsagePoint[] }>(
      `/api/billing/usage?range=${range}`,
      { method: "GET" },
      true,
    )
    if (res.ok) return { points: res.data.points ?? [], live: true }
    if (!res.offline) throw res.error
  }
  return { points: [...demoStore.usageByRange[range]], live: false }
}

export function formatSpeed(bytesPerSec: number): { value: string; unit: string } {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec < 0) return { value: "0", unit: "B/s" }
  if (bytesPerSec >= 1024 * 1024) {
    return { value: (bytesPerSec / (1024 * 1024)).toFixed(2), unit: "MB/s" }
  }
  if (bytesPerSec >= 1024) {
    return { value: (bytesPerSec / 1024).toFixed(1), unit: "KB/s" }
  }
  return { value: `${Math.round(bytesPerSec)}`, unit: "B/s" }
}

export function formatDataVolume(bytes: number): { value: string; unit: string } {
  if (!Number.isFinite(bytes) || bytes < 0) return { value: "0", unit: "KB" }
  const gb = bytes / (1024 * 1024 * 1024)
  if (gb >= 1) return { value: gb >= 10 ? gb.toFixed(1) : gb.toFixed(2), unit: "GB" }
  const mb = bytes / (1024 * 1024)
  if (mb >= 1) return { value: mb >= 100 ? Math.round(mb).toString() : mb.toFixed(1), unit: "MB" }
  return { value: Math.max(0, Math.round(bytes / 1024)).toString(), unit: "KB" }
}
