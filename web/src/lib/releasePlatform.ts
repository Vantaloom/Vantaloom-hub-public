export function currentPlatform(): string {
  if (typeof navigator === "undefined") return ""
  const ua = navigator.userAgent
  const os = /Windows/.test(ua) ? "windows" : /Macintosh/.test(ua) ? "darwin" : "linux"
  return os + (/arm64|aarch64/i.test(ua) ? "-arm64" : "-amd64")
}
