import type { BiText } from "../components/docs/DocPlatformWidget"

export function text(zh: string, en: string): BiText {
  return { zh, en }
}

export interface GuideStep {
  title: BiText
  body: BiText
  tip?: BiText
  shot?: string
  code?: string
  link?: { label: BiText; href: string }
}

export interface Guide {
  slug: string
  title: BiText
  steps: GuideStep[]
  next?: string
}
