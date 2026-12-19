import { useEffect, useState } from "react"
import { currentPlatform } from "./releasePlatform"
import { useLocale } from "../i18n/LocaleContext"

interface DownloadAsset {
  url: string
  size: number
  tag: string
  page: string
}

interface DownloadsInfo {
  seeds?: Record<string, DownloadAsset>
}

export type InstallPlatform = "windows" | "macos" | "linux"

function initialPlatform(): InstallPlatform {
  const os = currentPlatform().split("-")[0]
  if (os === "darwin") return "macos"
  return os === "linux" ? "linux" : "windows"
}

export function useDownloads() {
  const [platform, setPlatform] = useState(initialPlatform)
  const [arch, setArch] = useState(() => currentPlatform().split("-")[1] ?? "amd64")
  const { t } = useLocale()
  const [downloads, setDownloads] = useState<DownloadsInfo | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    fetch("/api/downloads/latest", { signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error(String(response.status))
        return response.json()
      })
      .then((data: DownloadsInfo) => {
        if (!controller.signal.aborted) setDownloads(data)
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true)
      })
    return () => controller.abort()
  }, [])

  const os = platform === "macos" ? "darwin" : platform
  const seed = downloads?.seeds?.[`${os}-${arch}`]
  let status = ""
  if (!seed?.url) {
    if (failed) status = t("Could not load downloads", "下载列表加载失败")
    else if (!downloads) status = t("Checking availability…", "正在查询安装包…")
    else status = t("Package unavailable for this architecture", "该架构的安装包暂不可用")
  }
  const origin = window.location.origin
  const command = platform === "windows" ? `irm ${origin}/install.ps1 | iex` : `curl -fsSL ${origin}/install.sh | bash`
  return { platform, setPlatform, arch, setArch, seed, status, command }
}
