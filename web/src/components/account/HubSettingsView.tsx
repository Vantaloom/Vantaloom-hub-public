import { useEffect, useRef, useState, type FormEvent } from "react"
import { AnimatePresence, Reorder, motion, useDragControls } from "motion/react"
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  Check,
  ChevronRight,
  Copy,
  Globe,
  GripVertical,
  KeyRound,
  Lock,
  LogOut,
  Network,
  Plus,
  RefreshCw,
  ShieldCheck,
  User as UserIcon,
  X,
} from "lucide-react"

import { EASE_GALLERY } from "../motion/BlurRevealText"
import { PRISM_EASE_STANDARD, PrismSwitch, VTL_PALETTE } from "../prism/PrismPrimitives"
import { useLocale } from "../../i18n/LocaleContext"
import {
  ALL_CONNECTION_PATHS,
  changePassword,
  disableTwoFactor,
  enableTwoFactor,
  regenerateRecoveryCodes,
  setupTwoFactor,
  type ConnectionPathKey,
  type ConnectionPrefs,
  type TwoFactorSetupResponse,
  type TwoFactorStatus,
  type User,
} from "../../lib/hubApi"

interface PathMeta {
  key: ConnectionPathKey
  title: string
  desc: string
  color: string
}

function DraggablePathRow({
  item,
  rank,
  total,
  disabled,
  onMove,
  onRemove,
  onDragCommit,
}: {
  item: PathMeta
  rank: number
  total: number
  disabled: boolean
  onMove: (delta: -1 | 1) => void
  onRemove: () => void
  onDragCommit: () => void
}) {
  const { t } = useLocale()
  const dragControls = useDragControls()

  return (
    <Reorder.Item
      value={item.key}
      dragListener={false}
      dragControls={dragControls}
      onDragEnd={onDragCommit}
      layout="position"
      initial={{ opacity: 0, y: -6 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, height: 0, marginBottom: 0 }}
      whileDrag={{
        scale: 1.015,
        boxShadow: "0 16px 36px -12px rgba(20,20,22,0.22)",
        zIndex: 30,
      }}
      transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
      className="relative flex select-none items-center justify-between gap-3 rounded-[16px] border border-black/[0.06] bg-[#fafafa] px-3.5 py-3 transition-colors hover:bg-white"
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        {/* 拖拽手柄 */}
        <button
          type="button"
          onPointerDown={(e) => dragControls.start(e)}
          aria-label={t("Drag to reorder", "拖拽调整优先级")}
          title={t("Drag to reorder", "按住拖拽排序")}
          className="inline-flex h-8 w-7 shrink-0 cursor-grab touch-none items-center justify-center rounded-[8px] text-[#9a9aa0] transition hover:bg-black/[0.05] hover:text-[#141416] active:cursor-grabbing"
        >
          <GripVertical className="h-4 w-4" />
        </button>

        {/* 优先级序位徽标（#1 最高） */}
        <span
          style={{ backgroundColor: `${item.color}16`, color: item.color }}
          className="inline-flex h-7 min-w-[30px] shrink-0 items-center justify-center rounded-full px-2 font-mono text-[11.5px] font-bold"
        >
          #{rank + 1}
        </span>

        {/* 标题与说明（整行文字区也可直接按住拖拽） */}
        <div
          onPointerDown={(e) => dragControls.start(e)}
          className="min-w-0 flex-1 cursor-grab touch-none active:cursor-grabbing"
        >
          <div className="flex items-center gap-2">
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: item.color }}
            />
            <p className="truncate text-[13.5px] font-semibold text-[#141416]">{item.title}</p>
            {rank === 0 && (
              <span className="hidden rounded-full bg-black/[0.05] px-2 py-0.5 text-[10px] font-semibold text-[#52525b] sm:inline">
                {t("Highest", "最高优先")}
              </span>
            )}
          </div>
          <p className="mt-0.5 truncate text-[12px] text-[#71717a]">{item.desc}</p>
        </div>
      </div>

      {/* 右侧快捷微调与移除按钮 */}
      <div className="flex shrink-0 items-center gap-1">
        <button
          type="button"
          disabled={disabled || rank === 0}
          onClick={() => onMove(-1)}
          aria-label={t("Move up", "上移一位")}
          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-[8px] text-[#71717a] transition hover:bg-black/[0.06] hover:text-[#141416] disabled:opacity-25"
        >
          <ArrowUp className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          disabled={disabled || rank === total - 1}
          onClick={() => onMove(1)}
          aria-label={t("Move down", "下移一位")}
          className="inline-flex h-7.5 w-7.5 items-center justify-center rounded-[8px] text-[#71717a] transition hover:bg-black/[0.06] hover:text-[#141416] disabled:opacity-25"
        >
          <ArrowDown className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          disabled={disabled}
          onClick={onRemove}
          aria-label={t(`Remove ${item.title}`, `移除 ${item.title}`)}
          title={t("Remove path", "移除该连接方式")}
          className="ml-0.5 inline-flex h-7.5 w-7.5 items-center justify-center rounded-[8px] text-[#8e8e94] transition hover:bg-rose-50 hover:text-rose-600 disabled:opacity-40"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>
    </Reorder.Item>
  )
}

export function HubSettingsView({
  user,
  prefs,
  prefsSaving,
  prefsWarning,
  twoFactor,
  onUpdatePrefs,
  onRefreshTwoFactor,
  onSignOut,
}: {
  user: User
  prefs: ConnectionPrefs
  prefsSaving: boolean
  prefsWarning: string | null
  twoFactor: TwoFactorStatus
  onUpdatePrefs: (patch: Partial<ConnectionPrefs>) => void
  onRefreshTwoFactor: () => Promise<void>
  onSignOut: () => void
}) {
  const { locale, toggleLocale, t } = useLocale()
  const [expandedPanel, setExpandedPanel] = useState<"password" | "2fa" | null>(null)
  const [localOrder, setLocalOrder] = useState<ConnectionPathKey[]>(prefs.priorityOrder)
  const latestOrderRef = useRef<ConnectionPathKey[]>(prefs.priorityOrder)

  useEffect(() => {
    setLocalOrder(prefs.priorityOrder)
    latestOrderRef.current = prefs.priorityOrder
  }, [prefs.priorityOrder])

  // Password form state (POST /api/auth/password)
  const [curPw, setCurPw] = useState("")
  const [newPw, setNewPw] = useState("")
  const [confirmPw, setConfirmPw] = useState("")
  const [pwBusy, setPwBusy] = useState(false)
  const [pwMsg, setPwMsg] = useState<{ tone: "ok" | "err"; text: string } | null>(null)

  // 2FA state (/api/auth/2fa/*)
  const [tfPassword, setTfPassword] = useState("")
  const [tfSetup, setTfSetup] = useState<TwoFactorSetupResponse | null>(null)
  const [tfCode, setTfCode] = useState("")
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null)
  const [tfBusy, setTfBusy] = useState(false)
  const [tfMsg, setTfMsg] = useState<{ tone: "ok" | "err"; text: string } | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      // ignore
    }
    setCopiedId(id)
    window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1600)
  }

  const handlePasswordSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setPwMsg(null)
    if (newPw.length < 8) {
      setPwMsg({ tone: "err", text: t("New password must be at least 8 characters.", "新密码至少 8 位。") })
      return
    }
    if (newPw !== confirmPw) {
      setPwMsg({ tone: "err", text: t("Passwords do not match.", "两次输入的新密码不一致。") })
      return
    }
    setPwBusy(true)
    try {
      await changePassword(curPw, newPw)
      setCurPw("")
      setNewPw("")
      setConfirmPw("")
      setPwMsg({ tone: "ok", text: t("Password updated successfully.", "登录密码已更新。") })
    } catch (err) {
      setPwMsg({ tone: "err", text: err instanceof Error ? err.message : t("Failed to update password", "修改失败") })
    } finally {
      setPwBusy(false)
    }
  }

  const handleStart2FASetup = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      const setup = await setupTwoFactor(tfPassword)
      setTfSetup(setup)
      setTfPassword("")
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Failed to start setup", "发起绑定失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleEnable2FA = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      const res = await enableTwoFactor(tfCode)
      setRecoveryCodes(res.recoveryCodes)
      setTfSetup(null)
      setTfCode("")
      await onRefreshTwoFactor()
      setTfMsg({
        tone: "ok",
        text: t("Two-factor authentication enabled. Save your 8 recovery codes below.", "双因素认证已开启，请妥善保存下方 8 个一次性恢复码。"),
      })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Verification failed", "验证码校验失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleDisable2FA = async (e: FormEvent) => {
    e.preventDefault()
    setTfMsg(null)
    setTfBusy(true)
    try {
      await disableTwoFactor(tfPassword, tfCode)
      setTfPassword("")
      setTfCode("")
      setRecoveryCodes(null)
      await onRefreshTwoFactor()
      setTfMsg({ tone: "ok", text: t("Two-factor authentication disabled.", "已关闭双因素认证。") })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Disable failed", "关闭失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const handleRegenRecovery = async () => {
    setTfMsg(null)
    setTfBusy(true)
    try {
      const codes = await regenerateRecoveryCodes(tfCode)
      setRecoveryCodes(codes)
      setTfCode("")
      await onRefreshTwoFactor()
      setTfMsg({ tone: "ok", text: t("Generated 8 fresh recovery codes (previous codes invalidated).", "已重新生成 8 个恢复码，旧恢复码已失效。") })
    } catch (err) {
      setTfMsg({ tone: "err", text: err instanceof Error ? err.message : t("Regeneration failed", "重新生成失败") })
    } finally {
      setTfBusy(false)
    }
  }

  const pathMetaMap: Record<ConnectionPathKey, PathMeta> = {
    direct: {
      key: "direct",
      title: t("Direct LAN / Public", "直接连接"),
      desc: t(
        "Direct LAN or public IP sockets with lowest latency and zero relay hop.",
        "同局域网或公网直连，零中转、延迟最低。",
      ),
      color: VTL_PALETTE.emerald,
    },
    p2p: {
      key: "p2p",
      title: t("P2P NAT Punch", "P2P 穿透"),
      desc: t(
        "Peer-to-peer UDP hole punching coordinated by Hub signaling across NAT.",
        "跨网或 NAT 环境下经 Hub 信令协商点对点穿透。",
      ),
      color: VTL_PALETTE.cobalt,
    },
    relay: {
      key: "relay",
      title: t("Hub Relay", "服务器中继"),
      desc: t(
        "Encrypted tunnel through Hub when strict firewalls block direct and P2P.",
        "当对称 NAT 或企业防火墙阻断直连与 P2P 时走 Hub 中继。",
      ),
      color: VTL_PALETTE.violet,
    },
  }

  const removedPaths = ALL_CONNECTION_PATHS.filter((k) => !localOrder.includes(k))

  const handleReorder = (next: ConnectionPathKey[]) => {
    setLocalOrder(next)
    latestOrderRef.current = next
  }

  const commitOrder = (order: ConnectionPathKey[]) => {
    setLocalOrder(order)
    latestOrderRef.current = order
    onUpdatePrefs({ priorityOrder: order })
  }

  const handleMoveItem = (index: number, delta: -1 | 1) => {
    const target = index + delta
    if (target < 0 || target >= localOrder.length) return
    const next = [...localOrder]
    const [moved] = next.splice(index, 1)
    next.splice(target, 0, moved!)
    commitOrder(next)
  }

  const handleRemovePath = (key: ConnectionPathKey) => {
    commitOrder(localOrder.filter((k) => k !== key))
  }

  const handleAddPath = (key: ConnectionPathKey) => {
    if (localOrder.includes(key)) return
    commitOrder([...localOrder, key])
  }

  return (
    <div className="space-y-6">
      {/* 1. 账号信息（FlClash 分组白底列表） */}
      <section>
        <h3 className="mb-2.5 px-1 text-[12px] font-semibold tracking-[0.04em] text-[#71717a]">
          {t("Account", "账号信息")}
        </h3>
        <div className="divide-y divide-black/[0.05] overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
            <div className="flex items-center gap-3">
              <span className="flex h-9 w-9 items-center justify-center rounded-full bg-[#141416] text-[13px] font-semibold text-white">
                {user.name.slice(0, 1).toUpperCase()}
              </span>
              <div>
                <p className="text-[14px] font-semibold text-[#141416]">{user.name}</p>
                <p className="text-[12px] text-[#71717a]">{user.email}</p>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <span className="rounded-full bg-[#f4f4f5] px-2.5 py-0.5 text-[11px] font-medium text-[#52525b]">
                {user.isAdmin ? t("Administrator", "管理员") : t("Standard Member", "普通用户")}
              </span>
              <span className="font-mono text-[11px] text-[#8e8e94]">
                {t("Joined", "注册于")} {new Date(user.createdAt).toLocaleDateString(locale === "zh" ? "zh-CN" : "en-US")}
              </span>
            </div>
          </div>

          <div className="flex items-center justify-between gap-4 px-5 py-3.5">
            <div className="flex items-center gap-3">
              <Globe className="h-4 w-4 text-[#71717a]" />
              <div>
                <p className="text-[13.5px] font-medium text-[#141416]">{t("Interface Language", "界面语言")}</p>
                <p className="text-[12px] text-[#8e8e94]">
                  {t("Switch Hub & docs display language", "实时切换 Hub 与文档中英文显示")}
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={toggleLocale}
              className="rounded-full border border-black/[0.1] bg-[#fafafa] px-3.5 py-1.5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 hover:bg-white"
            >
              {locale === "zh" ? "简体中文 -> English" : "English -> 简体中文"}
            </button>
          </div>
        </div>
      </section>

      {/* 2. 全局连接偏好（拖拽排序决定优先级 + 可移除与重新添加） */}
      <section>
        <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2 px-1">
          <h3 className="flex items-center gap-1.5 text-[12px] font-semibold tracking-[0.04em] text-[#71717a]">
            <Network className="h-3.5 w-3.5 text-[#1f7a4c]" />
            <span>{t("Global Connection Preferences", "全局连接偏好")}</span>
          </h3>
          <span className="text-[11px] text-[#9a9aa0]">
            {t("Drag to reorder priority (top = highest)", "拖拽排序，越靠上优先级越高")}
          </span>
        </div>

        {prefsWarning && (
          <div className="mb-2.5 flex items-center gap-2 rounded-[12px] border border-amber-200 bg-amber-50 px-3.5 py-2 text-[12px] text-amber-900">
            <AlertTriangle className="h-3.5 w-3.5 shrink-0 text-amber-600" />
            <span>{prefsWarning}</span>
          </div>
        )}

        <div className="overflow-hidden rounded-[22px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <div className="p-4">
            {localOrder.length === 0 ? (
              <div className="rounded-[16px] border border-dashed border-black/[0.12] bg-[#fafafa] px-4 py-6 text-center text-[12.5px] text-[#8e8e94]">
                {t(
                  "All connection paths removed. Re-add at least one path below.",
                  "已移除全部连接方式，请在下方重新添加至少一种。",
                )}
              </div>
            ) : (
              <Reorder.Group
                axis="y"
                values={localOrder}
                onReorder={handleReorder}
                className="space-y-2"
              >
                <AnimatePresence initial={false}>
                  {localOrder.map((pathKey, idx) => (
                    <DraggablePathRow
                      key={pathKey}
                      item={pathMetaMap[pathKey]}
                      rank={idx}
                      total={localOrder.length}
                      disabled={prefsSaving}
                      onMove={(delta) => handleMoveItem(idx, delta)}
                      onRemove={() => handleRemovePath(pathKey)}
                      onDragCommit={() => {
                        const cur = latestOrderRef.current
                        if (cur.join(",") !== prefs.priorityOrder.join(",")) {
                          onUpdatePrefs({ priorityOrder: cur })
                        }
                      }}
                    />
                  ))}
                </AnimatePresence>
              </Reorder.Group>
            )}

            {/* 已移除的连接方式：随时点击重新添加 */}
            <AnimatePresence initial={false}>
              {removedPaths.length > 0 && (
                <motion.div
                  initial={{ opacity: 0, height: 0 }}
                  animate={{ opacity: 1, height: "auto" }}
                  exit={{ opacity: 0, height: 0 }}
                  transition={{ duration: 0.22, ease: PRISM_EASE_STANDARD }}
                  className="overflow-hidden"
                >
                  <div className="mt-3 flex flex-wrap items-center gap-2 rounded-[14px] border border-dashed border-black/[0.1] bg-[#fafafa] px-3.5 py-2.5">
                    <span className="text-[11.5px] font-medium text-[#8e8e94]">
                      {t("Re-add:", "重新添加：")}
                    </span>
                    {removedPaths.map((k) => {
                      const meta = pathMetaMap[k]
                      return (
                        <motion.button
                          key={k}
                          type="button"
                          whileTap={{ scale: 0.95 }}
                          disabled={prefsSaving}
                          onClick={() => handleAddPath(k)}
                          className="inline-flex items-center gap-1.5 rounded-full border border-black/[0.08] bg-white px-3 py-1 text-[12px] font-semibold text-[#141416] shadow-xs transition hover:border-black/25 disabled:opacity-45"
                        >
                          <span
                            className="h-2 w-2 rounded-full"
                            style={{ backgroundColor: meta.color }}
                          />
                          <span>{meta.title}</span>
                          <Plus className="h-3 w-3 text-[#71717a]" />
                        </motion.button>
                      )
                    })}
                  </div>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          {/* 同步模型开关独立置于同一卡片底部 */}
          <div className="flex items-center justify-between gap-4 border-t border-black/[0.05] px-5 py-3.5">
            <div className="min-w-0">
              <p className="text-[13.5px] font-medium text-[#141416]">
                {t("Sync Models Across All Machines", "同步模型到所有主机")}
              </p>
              <p className="mt-0.5 text-[12px] leading-[1.5] text-[#71717a]">
                {t(
                  "Synchronize configured model routes and defaults across your paired machines.",
                  "将已配置的模型路由与默认选项自动同步到名下所有已配对主机。",
                )}
              </p>
            </div>
            <PrismSwitch
              checked={prefs.syncModels}
              disabled={prefsSaving}
              activeColor={VTL_PALETTE.vermilion}
              onChange={(next) => onUpdatePrefs({ syncModels: next })}
              label={t("Sync Models Across All Machines", "同步模型到所有主机")}
            />
          </div>
        </div>
      </section>

      {/* 3. 安全（修改密码 + 双因素认证 2FA） */}
      <section>
        <h3 className="mb-2.5 px-1 text-[12px] font-semibold tracking-[0.04em] text-[#71717a]">
          {t("Security", "账号安全")}
        </h3>

        <div className="divide-y divide-black/[0.05] overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          {/* 修改密码可展开行 */}
          <div>
            <button
              type="button"
              onClick={() => setExpandedPanel((cur) => (cur === "password" ? null : "password"))}
              className="flex w-full items-center justify-between gap-3 px-5 py-3.5 text-left transition hover:bg-[#fafafa]"
            >
              <div className="flex items-center gap-3">
                <Lock className="h-4 w-4 text-[#52525b]" />
                <div>
                  <p className="text-[13.5px] font-medium text-[#141416]">{t("Change Password", "修改登录密码")}</p>
                  <p className="text-[12px] text-[#8e8e94]">
                    {t("Minimum 8 characters, encrypted before storage", "最少 8 位字符，修改后即刻生效")}
                  </p>
                </div>
              </div>
              <motion.span
                animate={{ rotate: expandedPanel === "password" ? 90 : 0 }}
                transition={{ duration: 0.2, ease: EASE_GALLERY }}
              >
                <ChevronRight className="h-4 w-4 text-[#8e8e94]" />
              </motion.span>
            </button>

            <AnimatePresence initial={false}>
              {expandedPanel === "password" && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  transition={{ duration: 0.24, ease: EASE_GALLERY }}
                  className="overflow-hidden border-t border-black/[0.05] bg-[#fafafa]"
                >
                  <form onSubmit={handlePasswordSubmit} className="space-y-3 px-5 py-4">
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                      <input
                        type="password"
                        required
                        value={curPw}
                        onChange={(e) => setCurPw(e.target.value)}
                        placeholder={t("Current password", "当前密码")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                      <input
                        type="password"
                        required
                        minLength={8}
                        value={newPw}
                        onChange={(e) => setNewPw(e.target.value)}
                        placeholder={t("New password (>= 8 chars)", "新密码（至少 8 位）")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                      <input
                        type="password"
                        required
                        minLength={8}
                        value={confirmPw}
                        onChange={(e) => setConfirmPw(e.target.value)}
                        placeholder={t("Confirm new password", "再次输入新密码")}
                        className="h-10 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                      />
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      {pwMsg ? (
                        <span
                          className={`text-[12px] font-medium ${
                            pwMsg.tone === "ok" ? "text-emerald-700" : "text-red-600"
                          }`}
                        >
                          {pwMsg.text}
                        </span>
                      ) : (
                        <span />
                      )}
                      <button
                        type="submit"
                        disabled={pwBusy}
                        className="inline-flex h-9 items-center rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                      >
                        {pwBusy ? t("Updating...", "正在更新...") : t("Save Password", "保存新密码")}
                      </button>
                    </div>
                  </form>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          {/* 双因素认证 2FA 可展开行 */}
          <div>
            <button
              type="button"
              onClick={() => setExpandedPanel((cur) => (cur === "2fa" ? null : "2fa"))}
              className="flex w-full items-center justify-between gap-3 px-5 py-3.5 text-left transition hover:bg-[#fafafa]"
            >
              <div className="flex items-center gap-3">
                <ShieldCheck className={`h-4 w-4 ${twoFactor.enabled ? "text-emerald-600" : "text-[#52525b]"}`} />
                <div>
                  <p className="flex items-center gap-2 text-[13.5px] font-medium text-[#141416]">
                    <span>{t("Two-Factor Authentication (TOTP)", "双因素认证（验证器 2FA）")}</span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${
                        twoFactor.enabled
                          ? "bg-emerald-50 text-emerald-700"
                          : "bg-[#f4f4f5] text-[#71717a]"
                      }`}
                    >
                      {twoFactor.enabled ? t("Enabled", "已开启") : t("Off", "未开启")}
                    </span>
                  </p>
                  <p className="text-[12px] text-[#8e8e94]">
                    {twoFactor.enabled
                      ? t(
                          `${twoFactor.recoveryRemaining} recovery codes remaining · requires runtime >= ${twoFactor.minRuntimeVersion}`,
                          `剩余 ${twoFactor.recoveryRemaining} 个恢复码 · 需客户端运行时 >= ${twoFactor.minRuntimeVersion}`,
                        )
                      : t(
                          `Protect Hub login with 6-digit TOTP + 8 recovery codes (requires runtime >= ${twoFactor.minRuntimeVersion}).`,
                          `使用验证器 6 位动态码与 8 个恢复码保护登录（需客户端 >= ${twoFactor.minRuntimeVersion}）。`,
                        )}
                  </p>
                </div>
              </div>
              <motion.span
                animate={{ rotate: expandedPanel === "2fa" ? 90 : 0 }}
                transition={{ duration: 0.2, ease: EASE_GALLERY }}
              >
                <ChevronRight className="h-4 w-4 text-[#8e8e94]" />
              </motion.span>
            </button>

            <AnimatePresence initial={false}>
              {expandedPanel === "2fa" && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  transition={{ duration: 0.24, ease: EASE_GALLERY }}
                  className="overflow-hidden border-t border-black/[0.05] bg-[#fafafa]"
                >
                  <div className="space-y-4 px-5 py-4">
                    {tfMsg && (
                      <div
                        className={`rounded-[11px] border px-3.5 py-2.5 text-[12px] ${
                          tfMsg.tone === "ok"
                            ? "border-emerald-200 bg-emerald-50 text-emerald-900"
                            : "border-red-200 bg-red-50 text-red-800"
                        }`}
                      >
                        {tfMsg.text}
                      </div>
                    )}

                    {/* 刚生成的 8 个恢复码 */}
                    {recoveryCodes && (
                      <div className="rounded-[14px] border border-amber-200 bg-white p-4">
                        <div className="mb-2.5 flex items-center justify-between gap-2">
                          <span className="text-[12.5px] font-semibold text-[#141416]">
                            {t("One-Time Recovery Codes (shown once)", "一次性恢复码（仅展示这一次）")}
                          </span>
                          <button
                            type="button"
                            onClick={() => void copyText("recovery", recoveryCodes.join("\n"))}
                            className="inline-flex items-center gap-1 rounded-full border border-black/[0.1] bg-[#fafafa] px-2.5 py-1 text-[11px] font-medium text-[#141416] hover:border-black/25"
                          >
                            {copiedId === "recovery" ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                            <span>{copiedId === "recovery" ? t("Copied", "已复制") : t("Copy all", "全部复制")}</span>
                          </button>
                        </div>
                        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                          {recoveryCodes.map((c) => (
                            <code
                              key={c}
                              className="rounded-[8px] border border-black/[0.06] bg-[#fafafa] px-2.5 py-1.5 text-center font-mono text-[12px] font-semibold text-[#141416]"
                            >
                              {c}
                            </code>
                          ))}
                        </div>
                      </div>
                    )}

                    {!twoFactor.enabled ? (
                      !tfSetup ? (
                        <form onSubmit={handleStart2FASetup} className="flex flex-wrap items-center gap-2.5">
                          <input
                            type="password"
                            required
                            value={tfPassword}
                            onChange={(e) => setTfPassword(e.target.value)}
                            placeholder={t("Confirm current password to begin setup", "输入当前密码以开始绑定")}
                            className="h-10 min-w-[240px] flex-1 rounded-[10px] border border-black/[0.1] bg-white px-3 text-[13px] outline-none focus:border-[#141416]"
                          />
                          <button
                            type="submit"
                            disabled={tfBusy}
                            className="inline-flex h-10 items-center gap-1.5 rounded-full bg-[#141416] px-4 text-[12.5px] font-semibold text-white transition hover:bg-[#27272a] disabled:opacity-50"
                          >
                            <KeyRound className="h-3.5 w-3.5" />
                            <span>{t("Start 2FA Setup", "生成验证器密钥")}</span>
                          </button>
                        </form>
                      ) : (
                        <div className="flex flex-col gap-4 rounded-[14px] border border-black/[0.07] bg-white p-4 sm:flex-row sm:items-start">
                          {tfSetup.qrPng && (
                            <div className="flex shrink-0 flex-col items-center gap-1.5 self-center sm:self-start">
                              <img
                                src={tfSetup.qrPng}
                                alt="TOTP QR Code"
                                className="h-40 w-40 rounded-[14px] border border-black/[0.08] bg-white p-2 shadow-xs"
                              />
                              <span className="text-[11px] font-medium text-[#8e8e94]">
                                {t("Scan with Authenticator", "用验证器扫码")}
                              </span>
                            </div>
                          )}

                          <div className="min-w-0 flex-1 space-y-3">
                            <p className="text-[12.5px] leading-[1.6] text-[#52525b]">
                              {t(
                                "Scan the QR code with your authenticator app (1Password, Google Authenticator, Bitwarden, Microsoft Authenticator), or enter the key manually, then submit the 6-digit code:",
                                "使用验证器 App（Microsoft Authenticator / Google Authenticator / 1Password / Bitwarden）扫描左侧二维码，或手动复制下方密钥，再输入生成的 6 位动态码：",
                              )}
                            </p>
                            <div className="flex items-center justify-between gap-2 rounded-[10px] border border-black/[0.08] bg-[#fafafa] px-3 py-2 font-mono text-[12px] text-[#141416]">
                              <span className="truncate">{tfSetup.secret}</span>
                              <button
                                type="button"
                                onClick={() => void copyText("totp-secret", tfSetup.secret)}
                                className="inline-flex shrink-0 items-center gap-1 rounded-md bg-white px-2 py-1 text-[11px] font-medium shadow-xs"
                              >
                                {copiedId === "totp-secret" ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                                <span>{copiedId === "totp-secret" ? t("Copied", "已复制") : t("Copy Key", "复制密钥")}</span>
                              </button>
                            </div>
                            <form onSubmit={handleEnable2FA} className="flex flex-wrap items-center gap-2.5 pt-0.5">
                              <input
                                type="text"
                                inputMode="numeric"
                                maxLength={6}
                                required
                                value={tfCode}
                                onChange={(e) => setTfCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                                placeholder={t("6-digit authenticator code", "输入 6 位动态验证码")}
                                className="h-10 w-[196px] rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 font-mono text-[13.5px] tracking-[0.14em] outline-none focus:border-[#141416] focus:bg-white"
                              />
                              <button
                                type="submit"
                                disabled={tfBusy}
                                className="inline-flex h-10 items-center rounded-full bg-emerald-600 px-4 text-[12.5px] font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-50"
                              >
                                {t("Verify & Enable 2FA", "验证并开启 2FA")}
                              </button>
                              <button
                                type="button"
                                onClick={() => {
                                  setTfSetup(null)
                                  setTfCode("")
                                }}
                                className="text-[12px] font-medium text-[#71717a] hover:text-[#141416]"
                              >
                                {t("Cancel", "取消")}
                              </button>
                            </form>
                          </div>
                        </div>
                      )
                    ) : (
                      <form onSubmit={handleDisable2FA} className="space-y-3 rounded-[14px] border border-black/[0.07] bg-white p-4">
                        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                          <input
                            type="password"
                            value={tfPassword}
                            onChange={(e) => setTfPassword(e.target.value)}
                            placeholder={t("Current password (for disabling)", "当前密码（关闭 2FA 时必填）")}
                            className="h-10 rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                          />
                          <input
                            type="text"
                            value={tfCode}
                            onChange={(e) => setTfCode(e.target.value)}
                            placeholder={t("6-digit TOTP code (or recovery code)", "6 位动态码（关闭时可填恢复码）")}
                            className="h-10 rounded-[10px] border border-black/[0.1] bg-[#fafafa] px-3 font-mono text-[13px] outline-none focus:border-[#141416] focus:bg-white"
                          />
                        </div>
                        <div className="flex flex-wrap items-center gap-2.5">
                          <button
                            type="button"
                            disabled={tfBusy}
                            onClick={() => void handleRegenRecovery()}
                            className="inline-flex h-9 items-center gap-1.5 rounded-full border border-black/[0.12] bg-white px-3.5 text-[12px] font-semibold text-[#141416] transition hover:border-black/25 disabled:opacity-50"
                          >
                            <RefreshCw className="h-3.5 w-3.5" />
                            <span>{t("Regenerate Recovery Codes", "重新生成 8 个恢复码")}</span>
                          </button>
                          <button
                            type="submit"
                            disabled={tfBusy}
                            className="inline-flex h-9 items-center rounded-full border border-red-200 bg-red-50 px-3.5 text-[12px] font-semibold text-red-700 transition hover:bg-red-100 disabled:opacity-50"
                          >
                            {t("Disable 2FA", "关闭 2FA")}
                          </button>
                        </div>
                      </form>
                    )}
                  </div>
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        </div>
      </section>

      {/* 4. 会话退出 */}
      <section>
        <div className="overflow-hidden rounded-[20px] border border-black/[0.06] bg-white shadow-[0_8px_22px_-16px_rgba(24,24,27,0.12)]">
          <button
            type="button"
            onClick={onSignOut}
            className="flex w-full items-center justify-between px-5 py-3.5 text-left text-[13.5px] font-semibold text-red-600 transition hover:bg-red-50/50"
          >
            <span className="inline-flex items-center gap-2.5">
              <LogOut className="h-4 w-4" />
              <span>{t("Sign Out of Hub", "退出当前 Hub 会话")}</span>
            </span>
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-normal text-[#8e8e94]">
              <UserIcon className="h-3.5 w-3.5" />
              <span>{user.email}</span>
            </span>
          </button>
        </div>
      </section>
    </div>
  )
}
