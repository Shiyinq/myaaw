#!/usr/bin/env bash
# Install and start the Myaaw WebUI (static PWA served by Go, no Node.js required).
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.sh | bash
#   curl -fsSL ... | bash -s -- --connect https://abc.ngrok-free.app
#
# Options:
#   --version <tag>   Install a specific release tag (default: latest)
#   --port <port>     WebUI port (default: 6369)
#   --api-url <url>   Control-plane URL (default: http://localhost:16369)
#   --connect <url>   Alias for --api-url (remote control plane)
#   --public          Public hosting: disable /setup and hide host hints
#   -h, --help        Show this help

set -euo pipefail

REPO="Shiyinq/myaaw"
WEBUI_DIR="$HOME/.myaaw/webui"
BIN_DIR="$HOME/.local/bin"
PORT="6369"
API_URL="http://localhost:16369"
VERSION=""
PUBLIC=0

while [ "$#" -gt 0 ]; do
	case "$1" in
		--version) VERSION="$2"; shift 2 ;;
		--port) PORT="$2"; shift 2 ;;
		--api-url) API_URL="$2"; shift 2 ;;
		--connect) API_URL="$2"; shift 2 ;;
		--public) PUBLIC=1; shift ;;
		-h|--help)
			echo "Usage: webui-install.sh [--version TAG] [--port PORT] [--api-url URL] [--connect URL] [--public]"
			exit 0
			;;
		*)
			echo "Error: Unknown option: $1" >&2
			exit 1
			;;
	esac
done

echo "================================================="
echo "Welcome to Myaaw WebUI Setup"
echo "================================================="

for tool in curl tar; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		echo "Error: '$tool' is required but was not found in PATH." >&2
		exit 1
	fi
done

detect_platform() {
	local os arch
	os="$(uname -s | tr '[:upper:]' '[:lower:]')"
	case "$os" in
		darwin|linux) ;;
		*) echo "Error: Unsupported OS: $os" >&2; exit 1 ;;
	esac
	arch="$(uname -m)"
	case "$arch" in
		x86_64|amd64) arch="amd64" ;;
		arm64|aarch64) arch="arm64" ;;
		*) echo "Error: Unsupported architecture: $arch" >&2; exit 1 ;;
	esac
	printf '%s %s\n' "$os" "$arch"
}

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print tolower($1)}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{print tolower($1)}'
	else
		echo ""
	fi
}

verify_checksum() {
	local file="$1"
	local sums_file="$2"
	local asset="$3"
	[ -f "$sums_file" ] || return 0

	local expected actual
	expected="$(awk -v name="$asset" '{sub(/^\*/, "", $2); if ($2 == name) {print tolower($1); exit}}' "$sums_file")"
	if [ -z "$expected" ]; then
		echo "Error: SHA256SUMS does not list ${asset}" >&2
		exit 1
	fi
	actual="$(sha256_file "$file")"
	if [ -z "$actual" ]; then
		echo "Warning: sha256sum/shasum not found; skipping checksum verification." >&2
		return 0
	fi
	if [ "$actual" != "$expected" ]; then
		echo "Error: Checksum mismatch for ${asset}" >&2
		exit 1
	fi
}

json_escape() {
	printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

if [ -n "$VERSION" ]; then
	RELEASE_URL="https://api.github.com/repos/${REPO}/releases/tags/${VERSION}"
else
	RELEASE_URL="https://api.github.com/repos/${REPO}/releases/latest"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Fetching release metadata..."
RELEASE_JSON="$TMP_DIR/release.json"
curl -fsSL -H "Accept: application/vnd.github+json" -H "User-Agent: myaaw-webui-install" "$RELEASE_URL" -o "$RELEASE_JSON"

RELEASE_TAG="$(grep -oE '"tag_name"[[:space:]]*:[[:space:]]*"[^"]+"' "$RELEASE_JSON" | head -n 1 | sed -E 's/.*"([^"]+)"$/\1/')"
DOWNLOAD_URL="$(grep -oE '"browser_download_url"[[:space:]]*:[[:space:]]*"https://[^"]*/[Mm]yaaw-webui-[^"]+\.tar\.gz"' "$RELEASE_JSON" | head -n 1 | sed -E 's/.*"([^"]+)"$/\1/')"
CHECKSUM_URL="$(grep -oE '"browser_download_url"[[:space:]]*:[[:space:]]*"https://[^"]*/SHA256SUMS"' "$RELEASE_JSON" | head -n 1 | sed -E 's/.*"([^"]+)"$/\1/')"
ASSET_NAME="${DOWNLOAD_URL##*/}"

if [ -z "$RELEASE_TAG" ] || [ -z "$DOWNLOAD_URL" ]; then
	echo "Error: Could not find a WebUI bundle in the release." >&2
	echo "   Check https://github.com/${REPO}/releases" >&2
	exit 1
fi

CHECKSUM_FILE="$TMP_DIR/SHA256SUMS"
if [ -n "$CHECKSUM_URL" ]; then
	curl -fsSL -o "$CHECKSUM_FILE" "$CHECKSUM_URL"
fi

# Resolve or install the prebuilt myaaw CLI binary (zero Go/Node runtime needed).
MYAAW_BIN=""
if command -v myaaw >/dev/null 2>&1; then
	MYAAW_BIN="$(command -v myaaw)"
elif [ -x "$BIN_DIR/myaaw" ]; then
	MYAAW_BIN="$BIN_DIR/myaaw"
else
	read -r OS ARCH < <(detect_platform)
	CLI_ASSET="myaaw-${OS}-${ARCH}"
	CLI_URL="$(grep -oE "\"browser_download_url\"[[:space:]]*:[[:space:]]*\"https://[^\"]*/${CLI_ASSET}\"" "$RELEASE_JSON" | head -n 1 | sed -E 's/.*"([^"]+)"$/\1/')"
	if [ -z "$CLI_URL" ]; then
		echo "Error: Could not find ${CLI_ASSET} in release ${RELEASE_TAG}." >&2
		echo "   Install myaaw manually or use the Myaaw Desktop app." >&2
		exit 1
	fi
	echo "Downloading ${CLI_ASSET}..."
	curl -fsSL -o "$TMP_DIR/$CLI_ASSET" "$CLI_URL"
	verify_checksum "$TMP_DIR/$CLI_ASSET" "$CHECKSUM_FILE" "$CLI_ASSET"
	mkdir -p "$BIN_DIR"
	chmod 0755 "$TMP_DIR/$CLI_ASSET"
	mv "$TMP_DIR/$CLI_ASSET" "$BIN_DIR/myaaw"
	MYAAW_BIN="$BIN_DIR/myaaw"
	echo "Installed myaaw to ${MYAAW_BIN}"
fi

echo "Downloading ${ASSET_NAME}..."
curl -fsSL -o "$TMP_DIR/webui.tar.gz" "$DOWNLOAD_URL"
verify_checksum "$TMP_DIR/webui.tar.gz" "$CHECKSUM_FILE" "$ASSET_NAME"

echo "Installing WebUI to ${WEBUI_DIR}/current..."
mkdir -p "$WEBUI_DIR"
rm -rf "$WEBUI_DIR/current"
mkdir -p "$WEBUI_DIR/current"
tar -xzf "$TMP_DIR/webui.tar.gz" -C "$WEBUI_DIR/current"

PUBLIC_JSON="false"
if [ "$PUBLIC" -eq 1 ]; then
	PUBLIC_JSON="true"
fi

cat > "$WEBUI_DIR/config.json" <<EOF
{
  "port": "$(json_escape "$PORT")",
  "api_url": "$(json_escape "$API_URL")",
  "version": "$(json_escape "$RELEASE_TAG")",
  "public": ${PUBLIC_JSON}
}
EOF

echo "WebUI installed at ${WEBUI_DIR}/current (${RELEASE_TAG})"
echo "Starting on http://127.0.0.1:${PORT} (control plane: ${API_URL})"

START_ARGS=(webui start --port "$PORT" --api-url "$API_URL")
RUN_ARGS=(webui run --port "$PORT" --api-url "$API_URL")
if [ "$PUBLIC" -eq 1 ]; then
	START_ARGS+=(--public)
	RUN_ARGS+=(--public)
fi

if "$MYAAW_BIN" "${START_ARGS[@]}"; then
	echo ""
	echo "Manage the service anytime with:"
	echo "   myaaw webui status | restart | stop"
else
	echo "Daemon manager unavailable; starting in background..."
	nohup "$MYAAW_BIN" "${RUN_ARGS[@]}" > "$WEBUI_DIR/webui.log" 2>&1 &
	echo "WebUI started (PID: $!)"
	echo "Logs: ${WEBUI_DIR}/webui.log"
fi

echo ""
echo "Open http://127.0.0.1:${PORT} in your browser."
if [ "$PUBLIC" -eq 1 ]; then
	echo "Public hosting: /setup and the login host hints are disabled."
	echo "   Visitors only need the tunnel URL, username, and password."
fi
