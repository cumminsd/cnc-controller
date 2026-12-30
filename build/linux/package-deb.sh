#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 3 ]; then
  echo "Usage: $0 <version> <arch: amd64|arm64> <binary-path> [output-dir]" >&2
  exit 1
fi

VERSION="$1"
ARCH="$2"
BIN_PATH="$3"
OUT_DIR="${4:-dist}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

PKG_ROOT="$(mktemp -d)"
trap 'rm -rf "$PKG_ROOT"' EXIT

mkdir -p \
  "${PKG_ROOT}/DEBIAN" \
  "${PKG_ROOT}/usr/local/bin" \
  "${PKG_ROOT}/usr/share/applications" \
  "${PKG_ROOT}/usr/share/icons/hicolor/256x256/apps" \
  "${PKG_ROOT}/usr/share/cnc-controller" \
  "${OUT_DIR}"

install -m 0755 "${BIN_PATH}" "${PKG_ROOT}/usr/local/bin/cnc-controller"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.desktop" "${PKG_ROOT}/usr/share/applications/cnc-controller.desktop"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.png" "${PKG_ROOT}/usr/share/icons/hicolor/256x256/apps/cnc-controller.png"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller-kiosk.service" "${PKG_ROOT}/usr/share/cnc-controller/cnc-controller-kiosk.service"
install -m 0755 "${REPO_ROOT}/build/linux/setup-kiosk.sh" "${PKG_ROOT}/usr/share/cnc-controller/setup-kiosk.sh"

cat > "${PKG_ROOT}/DEBIAN/control" <<EOF
Package: cnc-controller
Version: ${VERSION}
Section: electronics
Priority: optional
Architecture: ${ARCH}
Depends: libgtk-4-1, libwebkitgtk-6.0-4
Maintainer: Darin Cummins <cumminsd@users.noreply.github.com>
Homepage: https://github.com/cumminsd/cnc-controller
Description: All-in-one CNC G-Code Generator (CAM), 3D Simulator, and GRBL/grblHAL Controller
EOF

cat > "${PKG_ROOT}/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi
EOF
chmod 0755 "${PKG_ROOT}/DEBIAN/postinst"

DEB_OUT="${OUT_DIR}/cnc-controller_${VERSION}_${ARCH}.deb"
dpkg-deb --root-owner-group --build "${PKG_ROOT}" "${DEB_OUT}"
echo "Built ${DEB_OUT}"
