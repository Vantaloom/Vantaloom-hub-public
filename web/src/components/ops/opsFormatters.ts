import { formatDataVolume } from "../../lib/hubApi"

export type OpsTab = "ingress" | "monitor" | "services" | "rescue"
export type AuditCategory = "all" | "anomaly" | "auth"
export type OpsToastFn = (tone: "ok" | "err", text: string) => void

export function formatUptime(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d}天 ${h}小时 ${m}分`
  if (h > 0) return `${h}小时 ${m}分`
  return `${m}分 ${s % 60}秒`
}

export function formatBytesText(bytes: number): string {
  const v = formatDataVolume(bytes)
  return `${v.value} ${v.unit}`
}

export function formatRateText(bps: number): string {
  const n = Math.max(0, Number(bps) || 0)
  if (n < 1024) return `${Math.round(n)} B/s`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB/s`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(2)} MB/s`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB/s`
}

export function formatTimeShort(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso || "—"
  const mo = String(d.getMonth() + 1).padStart(2, "0")
  const da = String(d.getDate()).padStart(2, "0")
  const hh = String(d.getHours()).padStart(2, "0")
  const mi = String(d.getMinutes()).padStart(2, "0")
  const ss = String(d.getSeconds()).padStart(2, "0")
  return `${mo}-${da} ${hh}:${mi}:${ss}`
}

const AUDIT_EVENT_LABELS: Record<string, string> = {
  net_direct_invalid_token: "直连入口无效令牌拦截",
  net_edge_lane_down: "香港边缘车道中断",
  net_edge_ssh_exit: "边缘 SSH 车道退避重连",
  net_edge_ssh_start_failed: "边缘 SSH 进程启动失败",
  net_official_upstream_error: "官方模型上游异常",
  login_ok: "账号密码登录",
  login_failed: "登录凭据错误",
  login_locked: "登录风控锁定",
  ops_2fa_initialized: "初始化本机 2FA",
  ops_login_ok: "解锁本机运维台",
  ops_login_failed: "运维台 2FA 错误",
  ops_listener_rebound: "热切换对外监听",
  ops_ingress_updated: "更新多源连入配置",
  ops_edge_bridge_updated: "更新香港边缘隧道",
  ops_search_updated: "更新搜索网关上游",
  ops_smtp_updated: "更新内置 SMTP",
  ops_smtp_test: "发送测试邮件",
  ops_npm_mirror_updated: "更新 npm 镜像设置",
  ops_global_revoke: "全站会话应急吊销",
  ops_user_admin_changed: "变更管理员权限",
  ops_user_disabled_changed: "变更账号封禁状态",
  ops_user_password_reset: "强制重置账号密码",
  ops_user_2fa_reset: "强制清除账号 2FA",
  ops_user_revoked: "踢出账号全部会话",
  ops_user_deleted: "永久删除账号",
}

export function formatAuditEventLabel(code: string): string {
  return AUDIT_EVENT_LABELS[code] || code
}
