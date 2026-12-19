import type { User } from "./hubApiTypes"
import { HubApiError } from "./hubApiFormat"

const TOKEN_KEY = "hub_token"
const USER_KEY = "hub_user"
const DEMO_MODE_KEY = "hub_demo_mode"

// ── Token & Session Storage (1:1 with Hub localStorage keys) ────────────────

export function getToken(): string | null {
  try {
    return localStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}

export function getCachedUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    return raw ? (JSON.parse(raw) as User) : null
  } catch {
    return null
  }
}

export function saveAuth(token: string, user: User, isDemo = false) {
  try {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(USER_KEY, JSON.stringify(user))
    if (isDemo) localStorage.setItem(DEMO_MODE_KEY, "1")
    else localStorage.removeItem(DEMO_MODE_KEY)
  } catch {
    // ignore
  }
}

export function clearAuth() {
  try {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(USER_KEY)
    localStorage.removeItem(DEMO_MODE_KEY)
  } catch {
    // ignore
  }
}

export function isDemoSession(): boolean {
  try {
    return localStorage.getItem(DEMO_MODE_KEY) === "1"
  } catch {
    return false
  }
}

// ── Low-level HTTP Fetch (Same-Origin Hub `/api/*`) ─────────────────────────

export async function tryHubFetch<T>(
  path: string,
  init: RequestInit = {},
  auth = true,
): Promise<{ ok: true; data: T } | { ok: false; offline: boolean; error: HubApiError }> {
  const headers = new Headers(init.headers)
  if (!headers.has("Content-Type") && init.body && !(init.body instanceof FormData)) {
    headers.set("Content-Type", "application/json")
  }
  if (auth) {
    const token = getToken()
    if (token && token !== "demo-session-token") {
      headers.set("Authorization", `Bearer ${token}`)
    }
  }

  try {
    const res = await fetch(path, { ...init, headers })
    const contentType = res.headers.get("content-type") ?? ""
    const isJson = contentType.includes("application/json")

    const isStandaloneDev = import.meta.env.DEV
    // When running standalone on Vite dev (`127.0.0.1:5178`), `/api/*` returns 404 text/html
    if (!isJson && (res.status === 404 || res.status === 502 || res.status === 503)) {
      return {
        ok: false,
        offline: isStandaloneDev,
        error: new HubApiError(
          isStandaloneDev
            ? "Hub API unavailable in standalone preview"
            : `服务暂时不可用（HTTP ${res.status}），请稍后重试`,
          res.status,
        ),
      }
    }

    const body = isJson ? ((await res.json()) as Record<string, unknown>) : null
    if (!res.ok) {
      const errObj =
        body && body.error && typeof body.error === "object"
          ? (body.error as Record<string, unknown>)
          : null
      const msg =
        (body && typeof body.error === "string" && body.error) ||
        (errObj && typeof errObj.message === "string" && errObj.message) ||
        `HTTP ${res.status}`
      const code =
        (body && typeof body.code === "string" && body.code) ||
        (errObj && typeof errObj.code === "string" ? errObj.code : undefined)
      const retryAfter =
        body && typeof body.retryAfter === "number" ? body.retryAfter : undefined
      return {
        ok: false,
        offline: false,
        error: new HubApiError(msg, res.status, code, retryAfter),
      }
    }

    return { ok: true, data: body as T }
  } catch {
    return {
      ok: false,
      offline: import.meta.env.DEV,
      error: new HubApiError("网络连接失败，请稍后重试", 0),
    }
  }
}

// ── Real Published Vantaloom `.vtlx` Fallback Catalog (exact Hub plugins.go data) ──
