#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
APP_NAME="Myaaw"
PKG_NAME="myaaw-desktop"
ASSETS_INDEX="${ROOT_DIR}/desktop/assets/index.html"
ICON_SRC="${ROOT_DIR}/desktop/build/appicon.png"

if [[ ! -f "${ASSETS_INDEX}" ]]; then
	echo "Error: ${ASSETS_INDEX} not found." >&2
	echo "Run 'make webui-build desktop-sync' before packaging for Linux." >&2
	exit 1
fi

RAW_VERSION="${VERSION:-$(git -C "${ROOT_DIR}" tag --sort=-creatordate | head -n 1 || true)}"
if [[ -z "${RAW_VERSION}" ]]; then
	RAW_VERSION="v0.1.0"
fi
GIT_COMMIT="${COMMIT:-$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || true)}"
GIT_COMMIT="${GIT_COMMIT:0:8}"
# Debian package versions must start with a digit.
DEB_VERSION="${RAW_VERSION#v}"
if [[ ! "${DEB_VERSION}" =~ ^[0-9] ]]; then
	DEB_VERSION="0.1.0"
fi

ARCH="${GOARCH:-$(uname -m)}"
case "${ARCH}" in
	x86_64) ARCH="amd64" ;;
	aarch64) ARCH="arm64" ;;
esac

mkdir -p "${ROOT_DIR}/bin"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

STAGE_DIR="${TMP_DIR}/${PKG_NAME}_${DEB_VERSION}_${ARCH}"
mkdir -p \
	"${STAGE_DIR}/DEBIAN" \
	"${STAGE_DIR}/usr/bin" \
	"${STAGE_DIR}/usr/share/applications" \
	"${STAGE_DIR}/usr/share/icons/hicolor/512x512/apps"

echo "📦 Building ${APP_NAME} Desktop (${RAW_VERSION}, linux/${ARCH})..."
CGO_ENABLED=1 GOOS=linux GOARCH="${ARCH}" go -C "${ROOT_DIR}/desktop" build \
	-tags production,gtk3 \
	-ldflags "-s -w -X main.Version=${RAW_VERSION} -X main.Commit=${GIT_COMMIT}" \
	-o "${STAGE_DIR}/usr/bin/${PKG_NAME}" .
chmod 0755 "${STAGE_DIR}/usr/bin/${PKG_NAME}"

if [[ -f "${ICON_SRC}" ]]; then
	cp "${ICON_SRC}" "${STAGE_DIR}/usr/share/icons/hicolor/512x512/apps/myaaw.png"
fi

cat > "${STAGE_DIR}/usr/share/applications/myaaw.desktop" <<'EOF'
[Desktop Entry]
Name=Myaaw
Comment=Myaaw Desktop
Exec=/usr/bin/myaaw-desktop
Icon=myaaw
Type=Application
Categories=Utility;Development;
StartupWMClass=Myaaw
Terminal=false
EOF

cat > "${STAGE_DIR}/DEBIAN/control" <<EOF
Package: ${PKG_NAME}
Version: ${DEB_VERSION}
Section: utils
Priority: optional
Architecture: ${ARCH}
Maintainer: Myaaw <https://github.com/Shiyinq/myaaw>
Depends: libgtk-3-0 | libgtk-3-0t64, libwebkit2gtk-4.1-0, libx11-6
Description: Myaaw native desktop application
 Native desktop dashboard for managing local and remote Myaaw AI agents.
EOF

DEB_OUT="${ROOT_DIR}/bin/${APP_NAME}-${RAW_VERSION}-linux-${ARCH}.deb"
rm -f "${DEB_OUT}"
dpkg-deb --build --root-owner-group "${STAGE_DIR}" "${DEB_OUT}"

echo "✅ Packaged Debian installer: ${DEB_OUT}"
