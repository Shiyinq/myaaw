#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
APP_NAME="Myaaw"
BUNDLE_ID="com.myaaw.desktop"
APP_DIR="${ROOT_DIR}/bin/${APP_NAME}.app"
CONTENTS_DIR="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"
ICON_SRC="${ROOT_DIR}/desktop/build/appicon-macos.png"
if [[ ! -f "${ICON_SRC}" ]]; then
	ICON_SRC="${ROOT_DIR}/desktop/build/appicon.png"
fi
ASSETS_INDEX="${ROOT_DIR}/desktop/assets/index.html"

CREATE_DMG=0
for arg in "$@"; do
	case "$arg" in
		--dmg) CREATE_DMG=1 ;;
		-h|--help)
			echo "Usage: package-macos.sh [--dmg]"
			exit 0
			;;
		*)
			echo "Error: unknown option: $arg" >&2
			exit 1
			;;
	esac
done

if [[ ! -f "${ASSETS_INDEX}" ]]; then
	echo "Error: ${ASSETS_INDEX} not found." >&2
	echo "Run 'make webui-build desktop-sync' before packaging Myaaw.app." >&2
	exit 1
fi

RAW_VERSION="${VERSION:-$(git -C "${ROOT_DIR}" tag --sort=-creatordate | head -n 1 || true)}"
if [[ -z "${RAW_VERSION}" ]]; then
	RAW_VERSION="v0.1.0"
fi
SHORT_VERSION="${RAW_VERSION#v}"
GIT_COMMIT="${COMMIT:-$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || true)}"
GIT_COMMIT="${GIT_COMMIT:0:8}"
BUILD_NUMBER="${BUILD_NUMBER:-${GIT_COMMIT:-${SHORT_VERSION}}}"

ARCH="${GOARCH:-$(uname -m)}"
case "${ARCH}" in
	x86_64) ARCH="amd64" ;;
	aarch64) ARCH="arm64" ;;
esac

echo "📦 Packaging ${APP_NAME}.app (${RAW_VERSION}, darwin/${ARCH})..."
rm -rf "${APP_DIR}"
mkdir -p "${MACOS_DIR}" "${RESOURCES_DIR}"

# Build native binary named "Myaaw" inside the bundle.
CGO_ENABLED=1 GOOS=darwin GOARCH="${ARCH}" go -C "${ROOT_DIR}/desktop" build \
	-tags production \
	-ldflags "-s -w -X main.Version=${RAW_VERSION} -X main.Commit=${GIT_COMMIT}" \
	-o "${MACOS_DIR}/${APP_NAME}" .

TMP_WORKDIR="$(mktemp -d)"
trap 'rm -rf "${TMP_WORKDIR}"' EXIT

# Generate macOS .icns from appicon.png using built-in sips + iconutil.
if [[ -f "${ICON_SRC}" ]] && command -v sips >/dev/null 2>&1 && command -v iconutil >/dev/null 2>&1; then
	TMP_ICONSET="${TMP_WORKDIR}/Myaaw.iconset"
	mkdir -p "${TMP_ICONSET}"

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

# Sign the bundle: use Developer ID if configured and present in keychain,
# otherwise ad-hoc sign so Apple Silicon macOS does not report the bundle as "damaged".
if command -v codesign >/dev/null 2>&1; then
	if [[ -n "${MACOS_CERT_IDENTITY:-}" ]] && security find-identity -v -p codesigning 2>/dev/null | grep -qF "${MACOS_CERT_IDENTITY}"; then
		echo "🔏 Signing ${APP_NAME}.app with '${MACOS_CERT_IDENTITY}'..."
		codesign --force --deep --options runtime --timestamp \
			--identifier "${BUNDLE_ID}" \
			--sign "${MACOS_CERT_IDENTITY}" "${APP_DIR}"
	else
		if [[ -n "${MACOS_CERT_IDENTITY:-}" ]]; then
			echo "⚠️  Signing identity '${MACOS_CERT_IDENTITY}' not found in keychain; falling back to ad-hoc signing."
		else
			echo "🔏 Ad-hoc signing ${APP_NAME}.app..."
		fi
		codesign --force --deep --identifier "${BUNDLE_ID}" --sign - "${APP_DIR}"
	fi
fi

# Remove stale raw binary if present so there's no confusion.
rm -f "${ROOT_DIR}/bin/myaaw-desktop"

echo "✅ Packaged app bundle: ${APP_DIR}"

if [[ "${CREATE_DMG}" -eq 1 ]]; then
	DMG_PATH="${ROOT_DIR}/bin/${APP_NAME}-${RAW_VERSION}-darwin-${ARCH}.dmg"
	DMG_STAGE="${TMP_WORKDIR}/dmg-stage"
	mkdir -p "${DMG_STAGE}"
	cp -R "${APP_DIR}" "${DMG_STAGE}/"
	ln -s /Applications "${DMG_STAGE}/Applications"

	rm -f "${DMG_PATH}"
	DMG_SIZE_MB="$(du -sm "${DMG_STAGE}" | awk '{print $1 + 32}')"
	echo "💿 Creating DMG (${DMG_SIZE_MB}m): ${DMG_PATH}..."
	hdiutil create -volname "${APP_NAME}" \
		-srcfolder "${DMG_STAGE}" \
		-fs HFS+ \
		-size "${DMG_SIZE_MB}m" \
		-ov -format UDZO \
		"${DMG_PATH}" >/dev/null
	echo "✅ Packaged DMG: ${DMG_PATH}"
fi
