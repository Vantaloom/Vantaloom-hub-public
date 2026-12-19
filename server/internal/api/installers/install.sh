#!/usr/bin/env bash
# Vantaloom 1.0.0 Zero-Node.js Portable macOS & Linux Installer (GPL-3.0)
# Usage:
#   curl -fsSL https://hub.example.org/install.sh | bash
#   ./install.sh [--dir "/path/to/vantaloom"] [--version "1.0.0"] [--seed-url "https://.../seed.tar.gz"] [--local-seed "/path/seed.tar.gz"] [--no-start]

set -euo pipefail

INSTALL_DIR=""
VERSION="${VTL_VERSION:-1.0.0}"
LOCAL_SEED=""
SEED_URL=""
EXPECTED_SHA256=""
NO_START=0
SKIP_PATH=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir) INSTALL_DIR="$2"; shift 2 ;;
    --version) VERSION="$2"; shift 2 ;;
    --local-seed) LOCAL_SEED="$2"; shift 2 ;;
    --seed-url) SEED_URL="$2"; shift 2 ;;
    --sha256) EXPECTED_SHA256="$2"; shift 2 ;;
    --no-start) NO_START=1; shift ;;
    --skip-path) SKIP_PATH=1; shift ;;
    *) echo "[Vantaloom] Unknown flag: $1" >&2; exit 2 ;;
  esac
done

OS_RAW="$(uname -s)"
ARCH_RAW="$(uname -m)"

case "$OS_RAW" in
  Darwin) GOOS="darwin"; NPM_OS="darwin" ;;
  Linux)  GOOS="linux";  NPM_OS="linux" ;;
  *) echo "[Vantaloom] Unsupported OS: $OS_RAW" >&2; exit 1 ;;
esac

case "$ARCH_RAW" in
  x86_64|amd64) GOARCH="amd64"; NPM_ARCH="x64" ;;
  arm64|aarch64) GOARCH="arm64"; NPM_ARCH="arm64" ;;
  *) echo "[Vantaloom] Unsupported architecture: $ARCH_RAW" >&2; exit 1 ;;
esac

if [[ -z "$INSTALL_DIR" ]]; then
  if [[ "$GOOS" == "darwin" ]]; then
    INSTALL_DIR="$HOME/Library/Application Support/Vantaloom"
  else
    XDG_BASE="${XDG_DATA_HOME:-$HOME/.local/share}"
    INSTALL_DIR="$XDG_BASE/vantaloom"
  fi
fi

is_legacy_root() {
  local dir="$1"
  [[ -d "$dir" ]] || return 1
  [[ -f "$dir/bin/vantaloom-api" || -f "$dir/bin/vantaloom-agent" || -e "$dir/data/conversation-storage-v1" ]]
}

stop_processes_under_dir() {
  local dir="$1"
  if command -v pgrep >/dev/null 2>&1; then
    local escaped
    escaped="$(printf '%s' "$dir/bin/vantaloom" | sed 's/[.[\*^$()+?{|]/\\&/g')"
    for pid in $(pgrep -f "$escaped" 2>/dev/null || true); do
      if [[ "$pid" != "$$" && "$pid" != "$PPID" ]]; then
        kill "$pid" 2>/dev/null || true
      fi
    done
    sleep 0.4
  fi
}

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

verify_seed_archive() {
  local ARCHIVE_PATH="$1" source="$2" checksum="$EXPECTED_SHA256" GOT WANT
  if [[ -z "$checksum" ]]; then
    if [[ -f "$source" ]]; then
      checksum="$(cat "$source.sha256")" || return 1
    else
      checksum="$(curl -fsSL --max-time 30 "$source.sha256")" || {
        [[ -n "${3:-}" ]] || return 1
        checksum="$(curl -fsSL --max-time 30 "$3.sha256")" || return 1
      }
    fi
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    GOT="$(sha256sum "$ARCHIVE_PATH" | awk '{print tolower($1)}')"
  else
    GOT="$(shasum -a 256 "$ARCHIVE_PATH" | awk '{print tolower($1)}')"
  fi
  WANT="$(echo "$checksum" | awk 'NR==1 {print $1}' | tr '[:upper:]' '[:lower:]')"
  [[ "$GOT" == "$WANT" ]] || { echo "[Vantaloom] SHA256 mismatch: got $GOT, want $WANT" >&2; return 1; }
}

ARCHIVE_PATH=""
if [[ -n "$LOCAL_SEED" ]]; then
  [[ -f "$LOCAL_SEED" ]] || { echo "[Vantaloom] Local seed not found: $LOCAL_SEED" >&2; exit 1; }
  ARCHIVE_PATH="$LOCAL_SEED"
elif [[ -n "$SEED_URL" ]]; then
  if [[ -f "$SEED_URL" ]]; then
    ARCHIVE_PATH="$SEED_URL"
  else
    cand="$TMP_DIR/seed.tar.gz"
    echo "[Vantaloom] Downloading seed from $SEED_URL ..."
    if curl -fsSL --connect-timeout 15 --max-time 90 "$SEED_URL" -o "$cand" && [[ -s "$cand" ]]; then
      ARCHIVE_PATH="$cand"
    else
      echo "[Vantaloom] Explicit --seed-url download failed: $SEED_URL" >&2
      exit 1
    fi
  fi
else
  MIRRORS=(
    "https://github.com/Vantaloom/Vantaloom-releases/releases/download/v${VERSION}/vantaloom-seed-${GOOS}-${GOARCH}.tar.gz"
    "https://registry.npmmirror.com/@vantaloom/seed-${NPM_OS}-${NPM_ARCH}/-/seed-${NPM_OS}-${NPM_ARCH}-${VERSION}.tgz"
    "https://registry.npmjs.org/@vantaloom/seed-${NPM_OS}-${NPM_ARCH}/-/seed-${NPM_OS}-${NPM_ARCH}-${VERSION}.tgz"
  )
  # Each mirror writes a private file. Only complete tarballs enter the race.
  pids=()
  for i in "${!MIRRORS[@]}"; do
    (
      cand="$TMP_DIR/$i.tgz"
      curl -fsSL --connect-timeout 15 --max-time 90 "${MIRRORS[$i]}" -o "$cand" &
      downloader=$!
      trap 'kill "$downloader" 2>/dev/null || true; exit 1' TERM
      digest_source="${MIRRORS[$i]}"
      backup_digest=""
      if [[ "$digest_source" == *.tgz ]]; then
        digest_source="https://github.com/Vantaloom/Vantaloom-releases/releases/download/v${VERSION}/${digest_source##*/}"
      fi
      wait "$downloader" && verify_seed_archive "$cand" "$digest_source" "$backup_digest" &&
        tar -tzf "$cand" >/dev/null && mv "$cand" "$cand.ready"
    ) &
    pids+=("$!")
  done
  while :; do
    active=0
    for i in "${!pids[@]}"; do
      if [[ -e "$TMP_DIR/$i.tgz.ready" ]]; then ARCHIVE_PATH="$TMP_DIR/$i.tgz.ready"; break; fi
      if kill -0 "${pids[$i]}" 2>/dev/null; then active=1; fi
    done
    if [[ -n "$ARCHIVE_PATH" || "$active" == 0 ]]; then break; fi
    sleep 0.2
  done
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait || true
  [[ -n "$ARCHIVE_PATH" ]] || { echo "[Vantaloom] All download mirrors failed for $VERSION ($GOOS/$GOARCH)." >&2; exit 1; }
fi

if [[ -n "$LOCAL_SEED" || -n "$SEED_URL" ]]; then
  verify_seed_archive "$ARCHIVE_PATH" "${LOCAL_SEED:-$SEED_URL}"
fi

UNPACK_DIR="$TMP_DIR/unpack"
mkdir -p "$UNPACK_DIR"
tar -xzf "$ARCHIVE_PATH" -C "$UNPACK_DIR"
SOURCE_DIR="$UNPACK_DIR"
if [[ -d "$UNPACK_DIR/package" ]]; then SOURCE_DIR="$UNPACK_DIR/package"; fi
[[ -s "$SOURCE_DIR/vantaloom" ]] || { echo "[Vantaloom] Missing kernel in seed" >&2; exit 1; }
chmod +x "$SOURCE_DIR/vantaloom"
"$SOURCE_DIR/vantaloom" verify-seed

if is_legacy_root "$INSTALL_DIR"; then
  LEGACY_DIR="${INSTALL_DIR}-legacy"
  if [[ -e "$LEGACY_DIR" ]]; then
    LEGACY_DIR="${INSTALL_DIR}-legacy-$(date +%Y%m%d-%H%M%S)"
  fi
  echo "[Vantaloom] Detected legacy installation at $INSTALL_DIR -> preserving as $LEGACY_DIR..."
  stop_processes_under_dir "$INSTALL_DIR"
  mv "$INSTALL_DIR" "$LEGACY_DIR"

  cat > "$LEGACY_DIR/vantaloom-legacy" <<'EOF'
#!/usr/bin/env bash
LEGACY_DIR="$(cd "$(dirname "$0")" && pwd)"
export VANTALOOM_HOME="$LEGACY_DIR"
export VANTALOOM_DATA_DIR="$LEGACY_DIR/data"
if [[ -x "$LEGACY_DIR/bin/vantaloom-api" ]]; then
  exec "$LEGACY_DIR/bin/vantaloom-api" "$@"
fi
EOF
  chmod +x "$LEGACY_DIR/vantaloom-legacy"
  echo "[Vantaloom] Legacy installation isolated at $LEGACY_DIR (launcher: vantaloom-legacy)."
fi

if [[ -x "$INSTALL_DIR/vantaloom" ]]; then
  "$INSTALL_DIR/vantaloom" stop >/dev/null 2>&1 || stop_processes_under_dir "$INSTALL_DIR"
fi

mkdir -p "$INSTALL_DIR"
cp -R "$SOURCE_DIR/." "$INSTALL_DIR/"
chmod +x "$INSTALL_DIR/vantaloom"
if [[ -d "$INSTALL_DIR/runtime/bin" ]]; then
  chmod +x "$INSTALL_DIR/runtime/bin/"* 2>/dev/null || true
fi

if [[ "$SKIP_PATH" -eq 0 ]]; then
  mkdir -p "$HOME/.local/bin"
  ln -sf "$INSTALL_DIR/vantaloom" "$HOME/.local/bin/vantaloom"
  mkdir -p "$INSTALL_DIR/kernel"
  ESCAPED_INSTALL_DIR="$(printf '%s' "$INSTALL_DIR" | sed 's/\\/\\\\/g; s/"/\\"/g')"
  if [[ ! -f "$INSTALL_DIR/kernel/host-integration.json" ]]; then
  cat > "$INSTALL_DIR/kernel/host-integration.json" <<EOF
{
  "lastKnownRoot": "$ESCAPED_INSTALL_DIR",
  "autostartEnabled": false,
  "pathRegistered": true
}
EOF
  fi
  if [[ "$GOOS" == "darwin" ]]; then
    if [[ ! -f "$HOME/.zprofile" ]] || ! grep -q '\.local/bin' "$HOME/.zprofile" 2>/dev/null; then
      printf '\nexport PATH="$HOME/.local/bin:$PATH"\n' >> "$HOME/.zprofile"
    fi
  fi
fi

echo "[Vantaloom] Installed Vantaloom $VERSION to $INSTALL_DIR"
if [[ "$NO_START" -eq 0 ]]; then
  "$INSTALL_DIR/vantaloom" start --open
fi
