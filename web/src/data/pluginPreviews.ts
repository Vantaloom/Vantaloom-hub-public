import type { Locale } from "../i18n/LocaleContext"
import type { HostedPlugin } from "../lib/hubApi"

export type MarketPluginItem = Partial<HostedPlugin> & Pick<HostedPlugin, "id" | "name" | "version"> & {
  license?: string
  repositoryUrl?: string
  releaseTag?: string
  source?: string
  preview?: boolean
}

// Vantaloom-plugins/catalog/open-source at 98c1b81. Preview metadata never supplies a download.
const previews = [
  {
    slug: "context-guardian", permissions: ["network"], group: "agent",
    zh: ["上下文守护", "对话快到长度上限时提醒你，帮 Vantaloom 和 pi 压缩历史消息。"],
    en: ["Context Guardian", "Get a warning before long chats fill up and compress history in Vantaloom and pi."],
  },
  {
    slug: "acp-claude-code", permissions: ["process", "filesystem", "network"], group: "agent",
    zh: ["Claude Code", "在工作台使用 Claude Code，可选官方订阅或自己配置的模型渠道。"],
    en: ["Claude Code", "Use Claude Code with your subscription or your own model channel."],
  },
  {
    slug: "acp-codex", permissions: ["process", "filesystem", "network"], group: "agent",
    zh: ["OpenAI Codex", "在对话里使用 Codex CLI，选择订阅账号或指定模型服务。"],
    en: ["OpenAI Codex", "Use Codex CLI in chats with a subscription or a custom provider."],
  },
  {
    slug: "acp-antigravity", permissions: ["process", "filesystem", "network"], group: "agent",
    zh: ["Antigravity", "在工作台调用 Google Antigravity 和它自带的工具。"],
    en: ["Antigravity", "Work with Google Antigravity and its built-in tools."],
  },
  {
    slug: "acp-pi", permissions: ["process", "filesystem", "network"], group: "agent",
    zh: ["pi", "用 pi 开始对话，选择已配置的模型，也能让它分派子任务。"],
    en: ["pi", "Chat with pi, choose from configured models and delegate tasks."],
  },
  {
    slug: "desktop-shell", permissions: ["process", "filesystem"], group: "desktop",
    zh: ["独立桌面窗口", "从桌面打开独立窗口，同时启动本机的 Vantaloom 服务。"],
    en: ["Desktop window", "Open a standalone window and start the local Vantaloom service."],
  },
  {
    slug: "system-tray", permissions: ["process"], group: "desktop",
    zh: ["系统托盘", "从系统托盘菜单快速控制 Vantaloom。"],
    en: ["System tray", "Control Vantaloom from your system tray."],
  },
  {
    slug: "community", permissions: ["network"], group: "desktop",
    zh: ["社区与问题反馈", "在工作台里提交问题、提建议，随时查看回复。"],
    en: ["Community and feedback", "Report problems, suggest features and track replies in the workbench."],
  },
  {
    slug: "vmh", permissions: ["network", "model"], group: "channel",
    zh: ["VMH 云端服务", "登录 Hub 后使用 VMH 提供的模型、联网搜索和操作风险判断。"],
    en: ["VMH cloud services", "Sign in to use VMH models, web search and action risk checks."],
  },
] as const

export function marketCatalog(live: MarketPluginItem[], locale: Locale): MarketPluginItem[] {
  const groups = locale === "zh"
    ? { agent: "智能体", desktop: "桌面与反馈", channel: "模型渠道" }
    : { agent: "Agents", desktop: "Desktop and feedback", channel: "Model channels" }
  const catalog = new Map(live.map(item => [item.id, item]))
  for (const entry of previews) {
    const id = "official." + entry.slug
    const repositoryUrl = "https://github.com/Vantaloom/plugin-" + entry.slug
    const item = catalog.get(id)
    if (item) {
      // The index lists planned v1.0.0 assets before publication. Keep other
      // builds (including locally hosted packages) available independently.
      const pending = repositoryUrl + "/releases/download/v1.0.0/"
      const platformAssets = Object.fromEntries(
        Object.entries(item.platformAssets ?? {}).filter(([, url]) => url && !url.startsWith(pending)),
      )
      const installUrl = item.installUrl?.startsWith(pending) ? undefined : item.installUrl
      if (item.error || installUrl || Object.keys(platformAssets).length) {
        catalog.set(id, { ...item, platformAssets, installUrl })
        continue
      }
    }
    const [name, summary] = entry[locale]
    catalog.set(id, {
      id, name, summary, repositoryUrl,
      preview: true,
      version: "1.0.0",
      author: "Vantaloom",
      category: groups[entry.group],
      license: "GPL-3.0-or-later",
      platforms: ["Windows x64", "macOS x64 / ARM64", "Linux x64 / ARM64"],
      permissions: [...entry.permissions],
    })
  }
  return Array.from(catalog.values())
}
