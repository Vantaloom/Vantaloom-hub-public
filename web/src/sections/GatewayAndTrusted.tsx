import { useState } from "react"
import { motion } from "motion/react"
import {
  ArrowRight,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  CircleDot,
  Cpu,
  Eye,
  FolderGit2,
  GitBranch,
  GitPullRequest,
  Inbox,
  Layers,
  Maximize2,
  Minus,
  MoreHorizontal,
  Paperclip,
  Puzzle,
  RotateCcw,
  Scan,
  Search,
  Sparkles,
  SquarePen,
  Star,
  Terminal,
  X,
} from "lucide-react"

import { BlurRevealText, EASE_GALLERY } from "../components/motion/BlurRevealText"
import { VantaloomIcon } from "../components/ui/VantaloomIcon"
import { VantaloomMark } from "../components/ui/VantaloomMark"
import { useLocale } from "../i18n/LocaleContext"

type WorkspaceTab = "session" | "terminal" | "canvas"

/**
 * 底部极简亮色生态标（对齐全站浅灰棉纸画廊调性，展示 Vantaloom 原生支持的真实模型与工作流生态）：
 * Anthropic / OpenAI / Gemini / DeepSeek / Ollama / MCP / GitHub
 */
function EcosystemLogo({ id }: { id: string }) {
  switch (id) {
    case "anthropic":
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="20" height="16" viewBox="0 0 24 18" fill="none" aria-hidden>
            <path d="M14.8 2h2.9l5.3 14h-3l-1.1-3.1h-4.9l-1.1 3.1h-2.9L14.8 2Zm1.4 3.6-1.5 4.4h3l-1.5-4.4ZM6.6 2h2.9l5.2 14h-3L7.9 5.7 4 16H1L6.6 2Z" fill="currentColor" />
          </svg>
          <span className="text-[15.5px] font-semibold tracking-[0.06em]">ANTHROPIC</span>
        </div>
      )
    case "openai":
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden>
            <circle cx="12" cy="12" r="8.5" stroke="currentColor" strokeWidth="1.7" strokeDasharray="4.5 2.4" />
            <path d="M12 6.5 16.8 9.2v5.6L12 17.5l-4.8-2.7V9.2L12 6.5Z" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" />
          </svg>
          <span className="text-[18.5px] font-semibold tracking-[-0.025em]">OpenAI</span>
        </div>
      )
    case "gemini":
      return (
        <div className="inline-flex items-center gap-1.5 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" aria-hidden>
            <path d="M12 2c.7 5.2 4.8 9.3 10 10-5.2.7-9.3 4.8-10 10-.7-5.2-4.8-9.3-10-10 5.2-.7 9.3-4.8 10-10Z" fill="currentColor" />
          </svg>
          <span className="text-[18.5px] font-medium tracking-[-0.02em]">Gemini</span>
        </div>
      )
    case "deepseek":
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden>
            <path d="M4 13.5C4 8.8 7.8 5 12.5 5c4.1 0 7.5 3.1 7.5 7 0 4.2-3.4 7-7.8 7H6.5L4 16.5v-3Z" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" />
            <circle cx="14.5" cy="11" r="1.4" fill="currentColor" />
          </svg>
          <span className="text-[18px] font-semibold tracking-[-0.02em]">deepseek</span>
        </div>
      )
    case "ollama":
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" aria-hidden>
            <path d="M7 9.5V5.5c0-1.1.9-2 2-2s2 .9 2 2V8h2V5.5c0-1.1.9-2 2-2s2 .9 2 2v4a6 6 0 0 1 2 4.5v1.5A4.5 4.5 0 0 1 14.5 20h-5A4.5 4.5 0 0 1 5 15.5V14a6 6 0 0 1 2-4.5Z" stroke="currentColor" strokeWidth="1.65" />
            <circle cx="9.8" cy="13.2" r="1" fill="currentColor" />
            <circle cx="14.2" cy="13.2" r="1" fill="currentColor" />
          </svg>
          <span className="text-[18.5px] font-semibold tracking-[-0.025em]">Ollama</span>
        </div>
      )
    case "mcp":
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden>
            <path d="M5 17V9.5a3.5 3.5 0 0 1 7 0V17m0-7.5a3.5 3.5 0 0 1 7 0V17" stroke="currentColor" strokeWidth="1.85" strokeLinecap="round" />
            <path d="M9 17h6" stroke="currentColor" strokeWidth="1.85" strokeLinecap="round" />
          </svg>
          <span className="text-[16.5px] font-bold tracking-[0.12em]">MCP</span>
        </div>
      )
    case "github":
    default:
      return (
        <div className="inline-flex items-center gap-2 text-[#52525b] transition-colors hover:text-[#18181b]">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" aria-hidden>
            <path d="M12 2.5a9.5 9.5 0 0 0-3 18.5c.48.08.65-.2.65-.46v-1.7c-2.66.58-3.22-1.14-3.22-1.14-.44-1.1-1.06-1.4-1.06-1.4-.87-.6.06-.58.06-.58.96.07 1.46.98 1.46.98.85 1.46 2.24 1.04 2.78.8.08-.62.33-1.04.6-1.28-2.12-.24-4.35-1.06-4.35-4.72 0-1.04.37-1.9.98-2.56-.1-.24-.42-1.22.1-2.54 0 0 .8-.26 2.62.98a9.1 9.1 0 0 1 4.78 0c1.82-1.24 2.62-.98 2.62-.98.52 1.32.2 2.3.1 2.54.61.66.98 1.52.98 2.56 0 3.67-2.24 4.47-4.37 4.7.34.3.65.88.65 1.78v2.64c0 .26.17.55.66.46A9.5 9.5 0 0 0 12 2.5Z" fill="currentColor" />
          </svg>
          <span className="text-[18px] font-semibold tracking-[-0.02em]">GitHub</span>
        </div>
      )
  }
}

const ECOSYSTEM_IDS = [
  "anthropic",
  "openai",
  "gemini",
  "deepseek",
  "ollama",
  "mcp",
  "github",
] as const

const LOOM_NODES = [
  { name: "Mac Studio", mode: "LAN", color: "bg-emerald-500" },
  { name: "Linux Rig", mode: "LAN", color: "bg-emerald-500" },
  { name: "MacBook Pro", mode: "P2P", color: "bg-blue-500" },
  { name: "Android", mode: "P2P", color: "bg-emerald-500" },
]

/**
 * 第 3 屏（借用 Linear 空间框架与层次，全站统一浅灰棉纸亮色设计调性）
 * + 第 4 屏（窗口底部柔影过渡 + 单行极简生态品牌横带）：
 * - 齿轮滚轮第 1 档停在顶部大标题 + 亮色 Vantaloom 工作台窗口上半部；
 * - 齿轮滚轮第 2 档停在窗口下半部 + 悬浮 Agent 浮窗 + 生态品牌带。
 */
export function GatewayAndTrusted() {
  const { isZh, t } = useLocale()
  const [activeTab, setActiveTab] = useState<WorkspaceTab>("session")

  const tabLabels: Record<WorkspaceTab, string> = {
    session: t("Session", "会话"),
    terminal: t("Terminal", "终端"),
    canvas: t("Canvas", "画布"),
  }

  return (
    <div id="gateway" className="relative bg-[#f4f4f4] text-[#1a1a1a]">
      {/* ── 上半展台 + 亮色高保真 Vantaloom 应用窗口 ── */}
      <section className="relative pt-[92px] md:pt-[108px] xl:pt-[118px]">
        {/* 标题与引导行（严格保留 Linear 的布局框架与视觉节奏，融入本页亮色调性） */}
        <div className="relative z-10 mx-auto max-w-[1240px] px-5 md:px-10 xl:px-6">
          <BlurRevealText
            as="h2"
            className={`max-w-[780px] text-[clamp(34px,4.2vw,58px)] font-medium tracking-[-0.032em] text-[#1a1a1a] ${
              isZh ? "leading-[1.14]" : "leading-[1.06]"
            }`}
            tokens={
              isZh
                ? [
                    { text: "为开发者与智能体打造的", breakAfter: true },
                    { text: "本地优先" },
                    { text: "工作台", className: "text-[#8e8e94]" },
                  ]
                : [
                    { text: "The local-first workspace", breakAfter: true },
                    { text: "for builders and" },
                    { text: "agents", className: "text-[#8e8e94]" },
                  ]
            }
          />

          <div className="mt-5 flex flex-col justify-between gap-3 sm:flex-row sm:items-center md:mt-6">
            <p className="text-[13.5px] font-medium leading-[1.55] text-[#6b6b73] md:text-[15px]">
              {t(
                "Purpose-built for running agents locally and weaving every machine over LoomNet.",
                "专为本地运行智能体而生，通过 LoomNet 将你的每一台设备织成一张统一工作网。",
              )}
            </p>
            <a
              href="#vision"
              className="group inline-flex shrink-0 items-center gap-2 text-[13.5px] font-medium transition-colors"
            >
              <span className="text-[#1a1a1a]">{t("New", "新特性")}</span>
              <span className="inline-flex items-center gap-1 text-[#71717a] transition-colors group-hover:text-[#1a1a1a]">
                {t("LoomNet Mesh", "LoomNet 互联网格")}
                <ArrowRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
              </span>
            </a>
          </div>
        </div>

        {/* ── 亮色 Vantaloom 工作台窗口 + 柔和棉纸底部投影 ── */}
        <div className="relative mt-10 pb-[56px] md:mt-12 md:pb-[72px] xl:mt-[50px] xl:pb-[78px]">
          <div className="relative z-10 mx-auto max-w-[1240px] px-5 md:px-10 xl:px-6">
            <motion.div
              initial={{ opacity: 0, y: 24, scale: 0.988 }}
              whileInView={{ opacity: 1, y: 0, scale: 1 }}
              viewport={{ once: true, amount: 0.12 }}
              transition={{ duration: 0.8, ease: EASE_GALLERY }}
              className="relative overflow-hidden rounded-[16px] border border-black/[0.08] bg-white md:rounded-[20px]"
              style={{
                boxShadow:
                  "0 34px 72px -20px rgba(24,24,27,0.14), 0 12px 28px -10px rgba(24,24,27,0.07), inset 0 1px 0 rgba(255,255,255,0.9)",
              }}
            >
              <div className="flex min-h-[520px] flex-col md:min-h-[600px] md:flex-row">
                {/* ── 左侧 Vantaloom 亮色导航栏 ── */}
                <aside className="hidden w-[212px] shrink-0 flex-col border-r border-black/[0.06] bg-[#f8f8fa] p-3.5 text-[12.5px] text-[#52525b] md:flex lg:w-[224px]">
                  {/* 品牌与快捷按钮 */}
                  <div className="mb-4 flex items-center justify-between px-1.5 pt-0.5">
                    <div className="flex items-center gap-2 text-[#1a1a1a]">
                      <span className="inline-flex h-5 w-5 items-center justify-center rounded-[5px] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.08)] ring-1 ring-black/[0.06]">
                        <span className="h-2 w-2 rounded-full bg-emerald-500" />
                      </span>
                      <VantaloomMark className="h-[13px] w-auto text-[#1a1a1a]" />
                      <ChevronDown className="h-3 w-3 text-[#8e8e94]" />
                    </div>
                    <div className="flex items-center gap-1.5 text-[#71717a]">
                      <Search className="h-3.5 w-3.5" />
                      <span className="inline-flex h-5 w-5 items-center justify-center rounded bg-white text-[#3f3f46] shadow-[0_1px_2px_rgba(0,0,0,0.06)] ring-1 ring-black/[0.06]">
                        <SquarePen className="h-3 w-3" />
                      </span>
                    </div>
                  </div>

                  {/* 核心视图入口 */}
                  <div className="space-y-0.5">
                    {[
                      { id: "session" as const, icon: Inbox, label: t("Sessions", "会话") },
                      { id: "terminal" as const, icon: Terminal, label: t("Terminals", "终端") },
                      { id: "canvas" as const, icon: Layers, label: t("Design Canvas", "设计画布") },
                    ].map((item) => {
                      const Icon = item.icon
                      const selected = activeTab === item.id
                      return (
                        <button
                          key={item.id}
                          type="button"
                          onClick={() => setActiveTab(item.id)}
                          className={`flex w-full items-center gap-2.5 rounded-[8px] px-2.5 py-1.5 text-left transition-all ${
                            selected
                              ? "bg-white font-medium text-[#18181b] shadow-[0_1px_3px_rgba(0,0,0,0.06)] ring-1 ring-black/[0.05]"
                              : "text-[#6b6b73] hover:bg-black/[0.035] hover:text-[#18181b]"
                          }`}
                        >
                          <Icon className="h-3.5 w-3.5 shrink-0 opacity-80" />
                          <span>{item.label}</span>
                        </button>
                      )
                    })}
                    <div className="flex items-center gap-2.5 rounded-[8px] px-2.5 py-1.5 text-[#6b6b73]">
                      <Puzzle className="h-3.5 w-3.5 shrink-0 opacity-80" />
                      <span>{t("Extensions", "扩展")}</span>
                    </div>
                  </div>

                  {/* LoomNet 已互联机器 */}
                  <div className="mt-5">
                    <div className="mb-1.5 flex items-center gap-1 px-2 text-[11px] font-medium text-[#8e8e94]">
                      <span>LoomNet</span>
                      <ChevronDown className="h-3 w-3" />
                    </div>
                    <div className="space-y-0.5">
                      {LOOM_NODES.map((node) => (
                        <div
                          key={node.name}
                          className="flex items-center justify-between rounded-[7px] px-2 py-1.5 text-[12px] text-[#3f3f46]"
                        >
                          <span className="inline-flex items-center gap-2 truncate">
                            <span className={`h-1.5 w-1.5 rounded-full ${node.color}`} />
                            <span className="truncate">{node.name}</span>
                          </span>
                          <span className="rounded bg-black/[0.045] px-1.5 py-0.5 font-mono text-[9.5px] font-medium text-[#6b6b73]">
                            {node.mode}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>

                  {/* 常用任务 */}
                  <div className="mt-5">
                    <div className="mb-1.5 flex items-center gap-1 px-2 text-[11px] font-medium text-[#8e8e94]">
                      <span>{t("Active runs", "进行中的任务")}</span>
                      <ChevronDown className="h-3 w-3" />
                    </div>
                    <div className="space-y-0.5">
                      <div className="flex items-center gap-2 rounded-[8px] bg-white px-2.5 py-1.5 font-medium text-[#18181b] shadow-[0_1px_3px_rgba(0,0,0,0.05)] ring-1 ring-black/[0.05]">
                        <CircleDot className="h-3.5 w-3.5 shrink-0 text-amber-500" />
                        <span className="truncate">{t("Multi-node build", "多节点联合构建")}</span>
                      </div>
                      <div className="flex items-center gap-2 rounded-[7px] px-2.5 py-1.5 text-[#6b6b73]">
                        <Cpu className="h-3.5 w-3.5 shrink-0 opacity-75" />
                        <span className="truncate">{t("Agent dispatch", "智能体跨机调度")}</span>
                      </div>
                      <div className="flex items-center gap-2 rounded-[7px] px-2.5 py-1.5 text-[#6b6b73]">
                        <FolderGit2 className="h-3.5 w-3.5 shrink-0 opacity-75" />
                        <span className="truncate">{t("Runtime sync", "运行时同步")}</span>
                      </div>
                    </div>
                  </div>
                </aside>

                {/* ── 中央主工作区（干净白纸质感 + 右下悬浮 Agent 卡片） ── */}
                <div className="relative flex min-w-0 flex-1 flex-col bg-white">
                  {/* 窗口顶栏 */}
                  <div className="flex h-11 items-center justify-between gap-2 border-b border-black/[0.06] px-4 text-[12px] md:px-6">
                    <div className="flex min-w-0 items-center gap-2">
                      <CircleDot className="h-3.5 w-3.5 shrink-0 text-amber-500" />
                      <span className="shrink-0 whitespace-nowrap font-mono text-[11.5px] text-[#8e8e94]">
                        VTL-402
                      </span>
                      <span className="truncate font-medium text-[#18181b]">
                        {t("Multi-node build & live preview", "多节点构建与实时预览")}
                      </span>
                      <Star className="hidden h-3.5 w-3.5 shrink-0 fill-amber-400 text-amber-400 sm:block" />
                      <MoreHorizontal className="hidden h-3.5 w-3.5 shrink-0 text-[#a1a1aa] sm:block" />
                    </div>

                    <div className="flex shrink-0 items-center gap-2">
                      {/* 可点击切换工作台模式 */}
                      <div className="flex items-center rounded-[8px] border border-black/[0.07] bg-[#f4f4f6] p-0.5 text-[11px]">
                        {(["session", "terminal", "canvas"] as WorkspaceTab[]).map((tab) => (
                          <button
                            key={tab}
                            type="button"
                            onClick={() => setActiveTab(tab)}
                            className={`rounded-[6px] px-2.5 py-0.5 transition-all ${
                              activeTab === tab
                                ? "bg-white font-medium text-[#18181b] shadow-[0_1px_2px_rgba(0,0,0,0.08)]"
                                : "text-[#71717a] hover:text-[#18181b]"
                            }`}
                          >
                            {tabLabels[tab]}
                          </button>
                        ))}
                      </div>
                    </div>
                  </div>

                  {/* 主体内容区 */}
                  <div className="relative flex-1 px-5 py-6 md:px-10 md:py-8 lg:pr-[404px]">
                    {activeTab === "session" && (
                      <div>
                        <h3 className="mb-1.5 text-[20px] font-semibold tracking-[-0.022em] text-[#18181b] md:text-[22px]">
                          {t("Multi-node build & live preview", "多节点构建与实时预览")}
                        </h3>
                        <p className="max-w-[500px] text-[13px] leading-[1.65] text-[#52525b]">
                          {isZh ? (
                            <>
                              通过局域网直连将重型编译任务派发至{" "}
                              <code className="rounded-[5px] border border-black/[0.07] bg-[#f4f4f6] px-1.5 py-0.5 font-mono text-[11.5px] text-[#18181b]">
                                linux-rig
                              </code>{" "}
                              ，同时在 Mac Studio 上实时同步本地代码编辑、Git 差异与页面预览。
                            </>
                          ) : (
                            <>
                              Dispatch heavy builds to{" "}
                              <code className="rounded-[5px] border border-black/[0.07] bg-[#f4f4f6] px-1.5 py-0.5 font-mono text-[11.5px] text-[#18181b]">
                                linux-rig
                              </code>{" "}
                              over LAN Direct while keeping local edits, git diffs, and live preview
                              synced on Mac Studio.
                            </>
                          )}
                        </p>

                        <div className="mt-7">
                          <h4 className="mb-4 text-[13px] font-semibold text-[#27272a]">
                            {t("Activity", "动态记录")}
                          </h4>

                          <div className="space-y-3.5 text-[12px] text-[#71717a]">
                            <div className="flex items-center gap-2.5">
                              <span className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[4px] bg-[#1b1b1b] text-[#fafafa]">
                                <VantaloomIcon className="h-auto w-[11px]" />
                              </span>
                              <p className="truncate">
                                {isZh ? (
                                  <>
                                    <span className="font-medium text-[#27272a]">Vantaloom</span> 已通过局域网直连绑定{" "}
                                    <span className="font-medium text-[#18181b]">Linux Rig</span>（1.4 ms）· 2 分钟前
                                  </>
                                ) : (
                                  <>
                                    <span className="font-medium text-[#27272a]">Vantaloom</span> linked{" "}
                                    <span className="font-medium text-[#18181b]">Linux Rig</span> via LAN
                                    Direct (1.4 ms) · 2min ago
                                  </>
                                )}
                              </p>
                            </div>

                            <div className="flex items-center gap-2.5">
                              <Sparkles className="h-3.5 w-3.5 shrink-0 text-[#71717a]" />
                              <p className="truncate">
                                {isZh ? (
                                  <>
                                    <span className="font-medium text-[#27272a]">MCP Sidecar</span> 已挂载{" "}
                                    <span className="text-[#18181b]">conpty-shell</span> 与{" "}
                                    <span className="text-[#18181b]">git-diff</span> · 2 分钟前
                                  </>
                                ) : (
                                  <>
                                    <span className="font-medium text-[#27272a]">MCP Sidecar</span>{" "}
                                    attached <span className="text-[#18181b]">conpty-shell</span> and{" "}
                                    <span className="text-[#18181b]">git-diff</span> · 2min ago
                                  </>
                                )}
                              </p>
                            </div>

                            {/* 用户讨论卡片 */}
                            <div className="rounded-[11px] border border-black/[0.07] bg-[#fafafa] p-3.5">
                              <div className="mb-1.5 flex items-center gap-2 text-[11.5px]">
                                <span className="inline-flex h-4 w-4 items-center justify-center rounded-full bg-blue-100 font-semibold text-blue-700">
                                  A
                                </span>
                                <span className="font-semibold text-[#18181b]">alex</span>
                                <span className="text-[#8e8e94]">{t("4min ago", "4 分钟前")}</span>
                              </div>
                              <p className="text-[12.5px] leading-[1.55] text-[#3f3f46]">
                                {t(
                                  "Android runtime builds peg the laptop CPU. Route compilation to Linux Rig and stream the preview back here.",
                                  "在笔记本上编译 Android 运行时太吃 CPU 了，把编译切到 Linux Rig，预览画面直接回传到这台机器。",
                                )}
                              </p>

                              <div className="mt-3.5 border-t border-black/[0.06] pt-3">
                                <div className="mb-1 flex items-center gap-2 text-[11.5px]">
                                  <span className="inline-flex h-4 w-4 items-center justify-center rounded-full bg-amber-100 font-semibold text-amber-700">
                                    M
                                  </span>
                                  <span className="font-semibold text-[#18181b]">maya</span>
                                  <span className="text-[#8e8e94]">{t("just now", "刚刚")}</span>
                                </div>
                                <p className="text-[12.5px] text-[#27272a]">
                                  <span className="font-semibold text-[#18181b]">@Vantaloom</span>{" "}
                                  {t(
                                    "run the release build on Linux Rig and verify on Android.",
                                    "在 Linux Rig 执行发布构建，并在 Android 端完成验证。",
                                  )}
                                </p>
                              </div>
                            </div>

                            {/* Agent 状态回执卡片 */}
                            <div className="rounded-[11px] border border-black/[0.07] bg-[#fafafa] p-3.5">
                              <div className="flex items-center gap-2 text-[12px]">
                                <span className="inline-flex h-4 w-4 items-center justify-center rounded-[4px] bg-[#1b1b1b] text-[#fafafa]">
                                  <VantaloomIcon className="h-auto w-[11px]" />
                                </span>
                                <span className="font-semibold text-[#18181b]">Vantaloom</span>
                                <span className="text-[#71717a]">
                                  {t("dispatched on Linux Rig · 1min ago", "已派发至 Linux Rig · 1 分钟前")}
                                </span>
                              </div>
                              <div className="mt-2.5 flex items-center gap-2 text-[12px] text-[#52525b]">
                                <GitPullRequest className="h-3.5 w-3.5 text-[#71717a]" />
                                <span className="font-medium text-[#18181b]">
                                  {t("Changed 3 files", "修改 3 个文件")}
                                </span>
                                <span>
                                  {t("Artifact synced to Mac Studio · 1min ago", "构建产物已同步至 Mac Studio · 1 分钟前")}
                                </span>
                              </div>
                            </div>

                            <div className="flex items-center gap-2.5 pt-1">
                              <CircleDot className="h-3.5 w-3.5 shrink-0 text-amber-500" />
                              <p className="truncate text-[#71717a]">
                                {isZh ? (
                                  <>
                                    <span className="font-medium text-[#27272a]">LoomNet</span> 将状态从{" "}
                                    <span className="text-[#52525b]">构建中</span> 切换为{" "}
                                    <span className="font-medium text-[#18181b]">待审查</span> · 刚刚
                                  </>
                                ) : (
                                  <>
                                    <span className="font-medium text-[#27272a]">LoomNet</span> switched
                                    status from <span className="text-[#52525b]">Building</span> to{" "}
                                    <span className="font-medium text-[#18181b]">Ready for Review</span>{" "}
                                    · just now
                                  </>
                                )}
                              </p>
                            </div>
                          </div>
                        </div>
                      </div>
                    )}

                    {activeTab === "terminal" && (
                      <div className="rounded-[11px] border border-black/[0.08] bg-[#16171b] p-4 font-mono text-[12px] leading-[1.7] text-[#d4d4d8] shadow-inner">
                        <div className="mb-3 flex items-center justify-between border-b border-white/[0.08] pb-2 text-[11px] text-[#8a8f98]">
                          <span>conpty://linux-rig/vantaloom-runtime</span>
                          <span className="text-emerald-400">
                            {t("LAN Direct 1.4ms", "局域网直连 1.4ms")}
                          </span>
                        </div>
                        <p className="text-[#a1a1aa]">
                          $ vantaloom exec --node linux-rig &quot;go test ./internal/loomnet/...&quot;
                        </p>
                        <p className="text-emerald-400">ok  vantaloom/internal/loomnet/mesh   0.418s</p>
                        <p className="text-emerald-400">ok  vantaloom/internal/loomnet/relay  0.204s</p>
                        <p className="mt-2 text-[#a1a1aa]">
                          $ vantaloom sync --to mac-studio ./dist/libvantaloom.so
                        </p>
                        <p className="text-white">
                          streaming 14.2 MB over encrypted QUIC... done (112 ms)
                        </p>
                        <p className="text-[#a1a1aa]">
                          verified sha256 match on mac-studio &amp; pixel-9
                        </p>
                      </div>
                    )}

                    {activeTab === "canvas" && (
                      <div className="rounded-[11px] border border-black/[0.07] bg-[#fafafa] p-5">
                        <div className="mb-4 flex items-center justify-between text-[12px]">
                          <span className="font-semibold text-[#18181b]">
                            {t("Live Topology Canvas", "实时拓扑画布")}
                          </span>
                          <span className="font-mono text-[11px] font-medium text-emerald-600">
                            {t("4 nodes active", "4 个节点在线")}
                          </span>
                        </div>
                        <div className="grid grid-cols-2 gap-3 text-[12px]">
                          {LOOM_NODES.map((n) => (
                            <div
                              key={n.name}
                              className="rounded-[10px] border border-black/[0.07] bg-white p-3 shadow-[0_2px_6px_rgba(0,0,0,0.03)]"
                            >
                              <div className="flex items-center justify-between">
                                <span className="font-semibold text-[#18181b]">{n.name}</span>
                                <span className={`h-2 w-2 rounded-full ${n.color}`} />
                              </div>
                              <p className="mt-1.5 font-mono text-[11px] text-[#71717a]">
                                {n.mode} {t("Direct · Agent ready", "直连 · 智能体就绪")}
                              </p>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}

                    {/* ── 右上元信息（置于右下浮窗正上方空旷处，严格保持构图平衡） ── */}
                    <div className="pointer-events-none absolute right-[254px] top-8 hidden text-[11.5px] lg:block">
                      <p className="text-[#8e8e94]">{t("Topology", "链路拓扑")}</p>
                      <p className="mt-1.5 inline-flex items-center gap-1.5 font-medium text-[#3f3f46]">
                        <RotateCcw className="h-3 w-3 text-[#2758e9]" />
                        {t("Auto-fallback", "自动降级回退")}
                      </p>
                    </div>
                  </div>

                  {/* ── 右下角悬浮 Agent 交互浮窗 ── */}
                  <div className="mx-4 mb-5 mt-2 rounded-[14px] border border-black/[0.09] bg-white/95 shadow-[0_22px_54px_-14px_rgba(24,24,27,0.16),0_6px_16px_-6px_rgba(24,24,27,0.07)] backdrop-blur-md lg:absolute lg:bottom-5 lg:right-5 lg:m-0 lg:w-[366px]">
                    {/* 浮窗顶栏 */}
                    <div className="flex items-center justify-between border-b border-black/[0.06] px-3.5 py-2.5 text-[12px]">
                      <div className="flex items-center gap-2">
                        <span className="inline-flex h-4 w-4 items-center justify-center rounded-[4px] bg-[#1b1b1b] text-[#fafafa]">
                          <VantaloomIcon className="h-auto w-[11px]" />
                        </span>
                        <span className="font-semibold text-[#18181b]">Vantaloom</span>
                        <span className="text-[#71717a]">Opus 4.6</span>
                      </div>
                      <div className="flex items-center gap-2 text-[#8e8e94]">
                        <Minus className="h-3 w-3" />
                        <Maximize2 className="h-3 w-3" />
                        <X className="h-3 w-3" />
                      </div>
                    </div>

                    {/* 浮窗正文 */}
                    <div className="space-y-3 p-3.5 text-[12px]">
                      {/* 用户消息块 */}
                      <div className="ml-6 rounded-[10px] bg-[#f3f3f6] px-3 py-2.5 leading-[1.5] text-[#18181b]">
                        {t(
                          "Build the Android runtime on Linux Rig and verify zero regressions",
                          "在 Linux Rig 上编译 Android 运行时，并确认全量测试零回归",
                        )}
                      </div>

                      {/* 上下文附加 */}
                      <div className="flex items-center justify-end gap-1.5 text-[11px] text-[#71717a]">
                        <CircleDot className="h-3 w-3 text-[#52525b]" />
                        <span>
                          {t(
                            "linux-rig + mac-studio added to context",
                            "已将 linux-rig 与 mac-studio 加入上下文",
                          )}
                        </span>
                      </div>

                      {/* Agent 执行进度与摘要 */}
                      <div>
                        <p className="mb-1.5 inline-flex items-center gap-1 text-[11.5px] text-[#71717a]">
                          <span>{t("Worked for 10 sec", "耗时 10 秒")}</span>
                          <ChevronRight className="h-3 w-3" />
                        </p>
                        <p className="leading-[1.55] text-[#27272a]">
                          {isZh ? (
                            <>
                              已在 Linux Rig 编译{" "}
                              <span className="rounded bg-[#f3f3f6] px-1 py-0.5 font-mono text-[11px] text-[#18181b]">
                                libvantaloom.so
                              </span>{" "}
                              并通过局域网直连同步回本机——零告警，全部测试通过。
                            </>
                          ) : (
                            <>
                              Compiled{" "}
                              <span className="rounded bg-[#f3f3f6] px-1 py-0.5 font-mono text-[11px] text-[#18181b]">
                                libvantaloom.so
                              </span>{" "}
                              on Linux Rig and synced over LAN Direct — zero warnings, all tests green.
                            </>
                          )}
                        </p>
                      </div>

                      {/* Diff 卡片 */}
                      <div className="rounded-[10px] border border-black/[0.07] bg-[#fafafa] p-2.5">
                        <div className="flex items-center justify-between text-[11.5px]">
                          <div className="flex items-center gap-2">
                            <span className="font-semibold text-[#18181b]">
                              {t("Changed 3 files", "修改 3 个文件")}
                            </span>
                            <span className="font-mono font-medium text-emerald-600">+84</span>
                            <span className="font-mono font-medium text-rose-600">-19</span>
                          </div>
                          <span className="inline-flex items-center gap-1 rounded bg-white px-2 py-0.5 text-[11px] font-medium text-[#3f3f46] shadow-[0_1px_2px_rgba(0,0,0,0.06)] ring-1 ring-black/[0.06]">
                            <Eye className="h-3 w-3" />
                            {t("Preview", "预览")}
                          </span>
                        </div>
                        <div className="mt-2 flex items-center gap-1.5 text-[11.5px] text-[#27272a]">
                          <GitBranch className="h-3 w-3 text-[#71717a]" />
                          <span className="text-[#71717a]">{t("Draft", "草稿")}</span>
                          <span className="truncate font-medium">
                            {t("Sync runtime across LoomNet", "跨 LoomNet 同步运行时")}
                          </span>
                        </div>
                        <p className="mt-1 truncate font-mono text-[10.5px] text-[#8e8e94]">
                          main ← loomnet/sync-runtime-nodes
                        </p>
                      </div>

                      {/* 底部输入栏 */}
                      <div className="rounded-[10px] border border-black/[0.08] bg-white px-3 py-2.5">
                        <p className="text-[12px] text-[#a1a1aa]">
                          {t("Reply...", "输入后续指令...")}
                        </p>
                        <div className="mt-4 flex items-center justify-between text-[11.5px] text-[#71717a]">
                          <span className="inline-flex items-center gap-1 font-medium text-[#52525b]">
                            <Sparkles className="h-3 w-3" />
                            {t("Skills", "技能")}
                            <ChevronDown className="h-3 w-3 opacity-70" />
                          </span>
                          <div className="flex items-center gap-2.5">
                            <Scan className="h-3.5 w-3.5 text-[#8e8e94]" />
                            <Paperclip className="h-3.5 w-3.5 text-[#8e8e94]" />
                            <span className="inline-flex h-5 w-5 items-center justify-center rounded-full bg-[#18181b] text-white">
                              <ArrowUp className="h-3 w-3" />
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </motion.div>
          </div>
        </div>
      </section>

      {/* ── 下半屏亮色生态品牌横带 ── */}
      <section className="border-t border-black/[0.06] bg-[#f4f4f4] py-14 md:py-[68px]">
        <div className="mx-auto max-w-[1240px] px-5 md:px-10 xl:px-6">
          <div className="flex flex-wrap items-center justify-center gap-x-10 gap-y-7 md:justify-between md:gap-x-8">
            {ECOSYSTEM_IDS.map((id) => (
              <EcosystemLogo key={id} id={id} />
            ))}
          </div>

          <p className="mt-10 font-mono text-[10.5px] tracking-[0.14em] text-[#8e8e94] uppercase md:mt-12">
            {t(
              "WORKS WITH EVERY MODEL AND LOCAL WORKFLOW",
              "原生兼容主流大模型与本地开发工作流",
            )}
          </p>
        </div>
      </section>
    </div>
  )
}
