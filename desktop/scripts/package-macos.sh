#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
APP_NAME="Myaaw"
BUNDLE_ID="com.myaaw.desktop"
APP_DIR="${ROOT_DIR}/bin/${APP_NAME}.app"
CONTENTS_DIR="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"
ICON_SRC="${ROOT_DIR}/desktop/build/appicon.png"

RAW_VERSION="${VERSION:-$(git -C "${ROOT_DIR}" tag --sort=-creatordate | head -n 1 || true)}"
if [[ -z "${RAW_VERSION}" ]]; then
	RAW_VERSION="v0.1.0"
fi
SHORT_VERSION="${RAW_VERSION#v}"
BUILD_NUMBER="${BUILD_NUMBER:-${SHORT_VERSION}}"

echo "📦 Packaging ${APP_NAME}.app (${RAW_VERSION})..."
rm -rf "${APP_DIR}"
mkdir -p "${MACOS_DIR}" "${RESOURCES_DIR}"

# Build native binary named "Myaaw" inside the bundle.
go -C "${ROOT_DIR}/desktop" build \
	-ldflags "-s -w -X main.Version=${RAW_VERSION}" \
	-o "${MACOS_DIR}/${APP_NAME}" .

# Generate macOS .icns from appicon.png using built-in sips + iconutil.
if [[ -f "${ICON_SRC}" ]] && command -v sips >/dev/null 2>&1 && command -v iconutil >/dev/null 2>&1; then
	TMP_ICONSET="$(mktemp -d)/Myaaw.iconset"
	mkdir -p "${TMP_ICONSET}"
	trap 'rm -rf "$(dirname "${TMP_ICONSET}")"' EXIT

	for size in 16 32 128 256 512; do
		sips -z "${size}" "${size}" "${ICON_SRC}" --out "${TMP_ICONSET}/icon_${size}x${size}.png" >/dev/null
		double=$((size * 2))
		sips -z "${double}" "${double}" "${ICON_SRC}" --out "${TMP_ICONSET}/icon_${size}x${size}@2x.png" >/dev/null
	done
	iconutil -c icns "${TMP_ICONSET}" -o "${RESOURCES_DIR}/iconfile.icns"
fi

cat > "${CONTENTS_DIR}/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>${APP_NAME}</string>
	<key>CFBundleExecutable</key>
	<string>${APP_NAME}</string>
	<key>CFBundleIconFile</key>
	<string>iconfile</string>
	<key>CFBundleIdentifier</key>
	<string>${BUNDLE_ID}</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>${APP_NAME}</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>${SHORT_VERSION}</string>
	<key>CFBundleVersion</key>
	<string>${BUILD_NUMBER}</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>Copyright © 2026 Myaaw</string>
</dict>
</plist>
EOF

# Remove stale raw binary if present so there's no confusion.
rm -f "${ROOT_DIR}/bin/myaaw-desktop"

echo "✅ Packaged: ${APP_DIR}"
