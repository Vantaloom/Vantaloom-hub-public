#!/bin/sh
# Vantaloom Hub — Linux / macOS 一键安装脚本
# 用法:
#   curl -fsSL https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.sh | sh
# 国内服务器加速:
#   curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/Vantaloom/Vantaloom-hub-public/main/scripts/install.sh | VANTALOOM_HUB_MIRROR=https://ghfast.top/ sh

set -eu

REPO="Vantaloom/Vantaloom-hub-public"
BIN_NAME="vantaloom-hub"
MIRROR="${VANTALOOM_HUB_MIRROR:-}"

log() {
  printf "[vantaloom-hub] %s\n" "$*"
}

fail() {
  printf "[vantaloom-hub] ERROR: %s\n" "$*" >&2
  exit 1
}

UNAME_S="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$UNAME_S" in
  linux*)  GOOS="linux" ;;
  darwin*) GOOS="darwin" ;;
  *)       fail "不支持的操作系统: $UNAME_S (Windows 请使用 install.ps1)" ;;
esac

UNAME_M="$(uname -m)"
case "$UNAME_M" in
  x86_64|amd64)  GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *)             fail "不支持的 CPU 架构: $UNAME_M" ;;
esac

ASSET="${BIN_NAME}_${GOOS}_${GOARCH}.tar.gz"

fetch_url() {
  target_url="$1"
  dest="$2"
  for prefix in "$MIRROR" "" "https://ghfast.top/" "https://gh-proxy.com/"; do
    if [ -n "$prefix" ]; then
      p="${prefix%/}/"
      full_url="${p}${target_url}"
    else
      full_url="$target_url"
    fi
    if curl -fsSL --connect-timeout 8 --max-time 180 "$full_url" -o "$dest" 2>/dev/null; then
      return 0
    fi
  done
  return 1
}

resolve_tag() {
  if [ -n "${VANTALOOM_HUB_VERSION:-}" ]; then
    v="${VANTALOOM_HUB_VERSION#v}"
    printf "v%s" "$v"
    return 0
  fi
  tmp_json="$TMP_DIR/latest.json"
  if fetch_url "https://api.github.com/repos/${REPO}/releases/latest" "$tmp_json"; then
    tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp_json" | head -n 1)"
    if [ -n "$tag" ]; then
      printf "%s" "$tag"
      return 0
    fi
  fi
  for prefix in "$MIRROR" "" "https://ghfast.top/" "https://gh-proxy.com/"; do
    p=""
    [ -n "$prefix" ] && p="${prefix%/}/"
    loc="$(curl -fsSI --connect-timeout 8 "${p}https://github.com/${REPO}/releases/latest" 2>/dev/null | tr -d '\r' | sed -n 's/^[Ll]ocation:[[:space:]]*//p' | tail -n 1)"
    case "$loc" in
      */releases/tag/*)
        printf "%s" "${loc##*/releases/tag/}"
        return 0
        ;;
    esac
  done
  return 1
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    openssl dgst -sha256 "$1" | awk '{print $NF}'
  fi
}

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

log "正在查询 ${REPO} 最新版本 (${GOOS}/${GOARCH})..."
TAG="$(resolve_tag)" || fail "无法获取最新 Release 版本号，请检查网络或指定 VANTALOOM_HUB_MIRROR"
log "准备安装版本: ${TAG}"

BASE_DL="https://github.com/${REPO}/releases/download/${TAG}"
ARCHIVE_PATH="$TMP_DIR/$ASSET"
CHECKSUM_PATH="$TMP_DIR/checksums.txt"

fetch_url "${BASE_DL}/checksums.txt" "$CHECKSUM_PATH" || fail "下载 checksums.txt 失败"
fetch_url "${BASE_DL}/${ASSET}" "$ARCHIVE_PATH" || fail "下载安装包 ${ASSET} 失败"

EXPECTED_HASH="$(awk -v name="$ASSET" '$2 == name || $2 == "*"name {print tolower($1)}' "$CHECKSUM_PATH" | head -n 1)"
[ -n "$EXPECTED_HASH" ] || fail "checksums.txt 中未找到 ${ASSET} 的校验条目"

ACTUAL_HASH="$(sha256_file "$ARCHIVE_PATH" | tr '[:upper:]' '[:lower:]')"
if [ "$EXPECTED_HASH" != "$ACTUAL_HASH" ]; then
  fail "SHA-256 校验失败（期望 ${EXPECTED_HASH}，实际 ${ACTUAL_HASH}），已终止安装"
fi
log "SHA-256 完整性校验通过"

tar -xzf "$ARCHIVE_PATH" -C "$TMP_DIR"
[ -f "$TMP_DIR/$BIN_NAME" ] || fail "压缩包中未找到 ${BIN_NAME}"
chmod 0755 "$TMP_DIR/$BIN_NAME"

INSTALL_DIR="${VANTALOOM_HUB_INSTALL_DIR:-}"
if [ -z "$INSTALL_DIR" ]; then
  if [ -w "/usr/local/bin" ]; then
    INSTALL_DIR="/usr/local/bin"
  elif command -v sudo >/dev/null 2>&1 && [ "$(id -u)" != "0" ]; then
    INSTALL_DIR="/usr/local/bin"
    USE_SUDO=1
  else
    INSTALL_DIR="$HOME/.local/bin"
    mkdir -p "$INSTALL_DIR"
  fi
fi

if [ "${USE_SUDO:-0}" = "1" ]; then
  sudo mv -f "$TMP_DIR/$BIN_NAME" "$INSTALL_DIR/$BIN_NAME"
else
  mkdir -p "$INSTALL_DIR"
  mv -f "$TMP_DIR/$BIN_NAME" "$INSTALL_DIR/$BIN_NAME"
fi

log "已成功安装至 ${INSTALL_DIR}/${BIN_NAME}"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) log "提示: 请将 ${INSTALL_DIR} 加入 PATH: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac

cat <<EOF

下一步:
  1. 启动常驻服务:        vantaloom-hub          (或指定内部管理端口: vantaloom-hub --port 9800)
  2. 本机扫码初始化 2FA:  访问 http://127.0.0.1:9800
     (远程云服务器可通过 SSH 隧道转发: ssh -L 9800:127.0.0.1:9800 user@your-server)
  3. 查看状态 / 自更新:   vantaloom-hub status   |   vantaloom-hub update
EOF
