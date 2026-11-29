import type { LucideIcon } from "lucide-react"
import type { BiText } from "../components/docs/DocWidgets"

export interface DocCodeTab {
  label: BiText
  code: string
}

export interface DocSubSection {
  id: string
  heading: BiText
  paragraphs: BiText[]
  code?: {
    title: BiText
    tabs?: DocCodeTab[]
    content?: string
  }
  table?: {
    headers: BiText[]
    rows: BiText[][]
  }
  callout?: {
    tone: "info" | "warn" | "tip"
    title: BiText
    body: BiText
  }
}

export interface DocSection {
  id: string
  heading: BiText
  paragraphs: BiText[]
  /** Optional level-3 nested sub-sections rendered both in content and in the sidebar tree */
  subSections?: DocSubSection[]
  /** Render the interactive multi-platform download & CLI widget */
  platformDownloadWidget?: boolean
  /** Render one or more real Vantaloom UI screenshots with lightbox zoom */
  figures?: {
    src: string
    alt: BiText
    caption: BiText
    badge?: BiText
  }[]
  /** Numbered actionable steps */
  steps?: {
    title: BiText
    detail: BiText
    code?: string
  }[]
  /** Ready-to-copy prompt cards users/developers can paste directly to an Agent */
  agentPrompts?: {
    badge: BiText
    title: BiText
    hint: BiText
    prompt: BiText
  }[]
  /** Quick navigation link cards */
  linkCards?: {
    title: BiText
    desc: BiText
    icon: LucideIcon
    accentBg: string
    targetDocSlug?: string
    openExtensions?: boolean
    href?: string
  }[]
  code?: {
    title: BiText
    tabs?: DocCodeTab[]
    content?: string
  }
  callout?: {
    tone: "info" | "warn" | "tip"
    title: BiText
    body: BiText
  }
  table?: {
    headers: BiText[]
    rows: BiText[][]
  }
}

export interface DocArticle {
  slug: string
  category: BiText
  title: BiText
  description: BiText
  readTime: BiText
  sections: DocSection[]
}
