// Strict real HTTP client for Vantaloom Hub Directional Mesh Topology endpoints.
// Zero silent demo fallback — surfaces real server errors directly.

export interface TopologyHubSummary {
  name: string
  onlineCount: number
  bridgedCount: number
  totalMachines: number
}

export interface TopologyMachineNode {
  public?: {
    Published: boolean
    Relay: boolean
    Expired: boolean
    Verified: number
    Limit: number
    Active: number
    Mbps: number
    Allowed: string[] | null
    Links: { Peer: string; Outbound: boolean; RTT: number; Rate: number; Handshake: number }[] | null
  }
  id: string
  name: string
  platform: string
  arch: string
  publicIp?: string
  localIp?: string
  hubConnected: boolean
  hubViaMachineId?: string
  hubViaMachineName?: string
  hubBridgeRttMs?: number
  lastHeartbeat: string
  spkiFingerprint?: string
}

export type TopologyEdgeAuthState = "pending" | "granted" | "denied"

export interface TopologyDirectionalEdge {
  id: string
  userId: string
  pinnedVia?: string
  fromMachineId: string
  toMachineId: string
  fromMachineName: string
  toMachineName: string
  authState: TopologyEdgeAuthState
  connected: boolean
  transport: string
  viaMachineIds: string[]
  viaMachineNames: string[]
  rttMs: number
  txBytes: number
  rxBytes: number
  txBytesPerSec: number
  rxBytesPerSec: number
  lastHandshakeUnixMs?: number
  diagnostics?: string
  lastError?: string
  createdAt: string
  updatedAt: string
}

export interface TopologySnapshot {
  accountId?: string
  hub: TopologyHubSummary
  machines: TopologyMachineNode[]
  edges: TopologyDirectionalEdge[]
}

function readHubToken(): string {
  if (typeof window === "undefined") return ""
  return window.localStorage.getItem("hub_token") ?? ""
}

async function topologyFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const token = readHubToken()
  const headers = new Headers(init?.headers)
  if (!headers.has("Content-Type") && init?.body) {
    headers.set("Content-Type", "application/json")
  }
  if (token) {
    headers.set("Authorization", `Bearer ${token}`)
  }
  const res = await fetch(path, { ...init, headers })
  const text = await res.text()
  let parsed: Record<string, unknown> = {}
  if (text) {
    try {
      parsed = JSON.parse(text) as Record<string, unknown>
    } catch {
      throw new Error(`HTTP ${res.status}: invalid JSON response`)
    }
  }
  if (!res.ok) {
    const msg = typeof parsed.error === "string" && parsed.error ? parsed.error : `HTTP ${res.status}`
    throw new Error(msg)
  }
  return parsed as unknown as T
}

export async function fetchUserTopology(): Promise<TopologySnapshot> {
  return topologyFetch<TopologySnapshot>("/api/machines/topology", { method: "GET" })
}

export async function createUserTopologyEdge(
  fromMachineId: string,
  toMachineId: string,
  viaMachineIds?: string[],
  pinnedVia?: string,
): Promise<TopologySnapshot> {
  const res = await topologyFetch<{ topology: TopologySnapshot }>("/api/machines/topology/edges", {
    method: "POST",
    body: JSON.stringify({ fromMachineId, toMachineId, viaMachineIds: viaMachineIds ?? [], pinnedVia }),
  })
  return res.topology
}

export async function deleteUserTopologyEdge(
  fromMachineId: string,
  toMachineId: string,
): Promise<TopologySnapshot> {
  const q = new URLSearchParams({ from: fromMachineId, to: toMachineId })
  const res = await topologyFetch<{ topology: TopologySnapshot }>(
    `/api/machines/topology/edges?${q.toString()}`,
    { method: "DELETE" },
  )
  return res.topology
}

export async function fetchAdminUserTopology(userId: string): Promise<TopologySnapshot> {
  return topologyFetch<TopologySnapshot>(`/api/admin/users/${encodeURIComponent(userId)}/topology`, {
    method: "GET",
  })
}

export async function createAdminUserTopologyEdge(
  userId: string,
  fromMachineId: string,
  toMachineId: string,
  viaMachineIds?: string[],
  pinnedVia?: string,
): Promise<TopologySnapshot> {
  const res = await topologyFetch<{ topology: TopologySnapshot }>(
    `/api/admin/users/${encodeURIComponent(userId)}/topology/edges`,
    {
      method: "POST",
      body: JSON.stringify({ fromMachineId, toMachineId, viaMachineIds: viaMachineIds ?? [], pinnedVia }),
    },
  )
  return res.topology
}

export async function deleteAdminUserTopologyEdge(
  userId: string,
  fromMachineId: string,
  toMachineId: string,
): Promise<TopologySnapshot> {
  const q = new URLSearchParams({ from: fromMachineId, to: toMachineId })
  const res = await topologyFetch<{ topology: TopologySnapshot }>(
    `/api/admin/users/${encodeURIComponent(userId)}/topology/edges?${q.toString()}`,
    { method: "DELETE" },
  )
  return res.topology
}

export async function decideUserTopologyEdge(edge: TopologyDirectionalEdge, approve: boolean) {
  return topologyFetch("/api/machines/topology/edges", {
    method: "PUT",
    body: JSON.stringify({
      fromMachineId: edge.fromMachineId,
      toMachineId: edge.toMachineId,
      authState: approve ? "granted" : "denied",
    }),
  })
}
