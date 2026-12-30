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

case "$ARCH" in
  amd64) APPIMAGE_ARCH="x86_64" ;;
  arm64) APPIMAGE_ARCH="aarch64" ;;
  *) echo "Unsupported arch: $ARCH" >&2; exit 1 ;;
esac

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

APPDIR="${WORK_DIR}/AppDir"
mkdir -p \
  "${APPDIR}/usr/bin" \
  "${APPDIR}/usr/lib" \
  "${APPDIR}/usr/libexec/webkitgtk-6.0" \
  "${APPDIR}/usr/share/applications" \
  "${APPDIR}/usr/share/icons/hicolor/256x256/apps" \
  "${OUT_DIR}"

install -m 0755 "${BIN_PATH}" "${APPDIR}/usr/bin/cnc-controller"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.desktop" "${APPDIR}/cnc-controller.desktop"
sed -i 's|^Exec=.*|Exec=cnc-controller|' "${APPDIR}/cnc-controller.desktop"
install -m 0644 "${APPDIR}/cnc-controller.desktop" "${APPDIR}/usr/share/applications/cnc-controller.desktop"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.png" "${APPDIR}/cnc-controller.png"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.png" "${APPDIR}/.DirIcon"
install -m 0644 "${REPO_ROOT}/build/linux/cnc-controller.png" "${APPDIR}/usr/share/icons/hicolor/256x256/apps/cnc-controller.png"

# Copy WebKitGTK 6.0 helper processes (required for WebKit2/WebKitGTK sandboxing/rendering).
WEBKIT_LIBEXEC=""
for cand in /usr/libexec/webkitgtk-6.0 /usr/lib/"${APPIMAGE_ARCH}"-linux-gnu/webkitgtk-6.0; do
  if [ -d "$cand" ]; then
    WEBKIT_LIBEXEC="$cand"
    break
  fi
done
if [ -n "$WEBKIT_LIBEXEC" ]; then
  for helper in WebKitWebProcess WebKitNetworkProcess WebKitGPUProcess; do
    if [ -f "${WEBKIT_LIBEXEC}/${helper}" ]; then
      install -m 0755 "${WEBKIT_LIBEXEC}/${helper}" "${APPDIR}/usr/libexec/webkitgtk-6.0/${helper}"
    fi
  done
  if ls "${WEBKIT_LIBEXEC}"/*.so* >/dev/null 2>&1; then
    cp -a "${WEBKIT_LIBEXEC}"/*.so* "${APPDIR}/usr/libexec/webkitgtk-6.0/" || true
  fi
fi

# Bundle non-core shared libraries (GTK4, WebKitGTK 6.0, etc.) while keeping host glibc/GPU/display drivers.
copy_deps() {
  local target="$1"
  ldd "$target" 2>/dev/null | awk '/=> \// {print $3}' | while read -r lib; do
    local base
    base="$(basename "$lib")"
    case "$base" in
      linux-vdso.so*|ld-linux*|libc.so*|libm.so*|libpthread.so*|libdl.so*|librt.so*|libresolv.so*|libstdc++.so*|libgcc_s.so*|libGL*.so*|libEGL*.so*|libGLX*.so*|libOpenGL*.so*|libvulkan*.so*|libdrm*.so*|libgbm*.so*|libwayland*.so*|libX11*.so*|libxcb*.so*|libXext*.so*|libXi*.so*|libXrandr*.so*|libXfixes*.so*|libXcursor*.so*|libXdamage*.so*|libXrender*.so*|libxkbcommon*.so*|libfontconfig*.so*|libfreetype*.so*|libharfbuzz*.so*)
        continue
        ;;
    esac
    if [ ! -e "${APPDIR}/usr/lib/${base}" ]; then
      cp -L "$lib" "${APPDIR}/usr/lib/${base}" || true
    fi
  done
}

copy_deps "${APPDIR}/usr/bin/cnc-controller"
for helper in "${APPDIR}/usr/libexec/webkitgtk-6.0"/*; do
  if [ -f "$helper" ] && [ -x "$helper" ]; then
    copy_deps "$helper"
  fi
done

# Bundle GIO TLS/network modules if present so HTTPS/WebSocket works inside AppImage.
for giomod in /usr/lib/"${APPIMAGE_ARCH}"-linux-gnu/gio/modules /usr/lib/gio/modules; do
  if [ -d "$giomod" ]; then
    mkdir -p "${APPDIR}/usr/lib/gio/modules"
    cp -a "$giomod"/*.so "${APPDIR}/usr/lib/gio/modules/" 2>/dev/null || true
    break
  fi
done

cat > "${APPDIR}/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
export LD_LIBRARY_PATH="${HERE}/usr/lib:${LD_LIBRARY_PATH:-}"
if [ -d "${HERE}/usr/libexec/webkitgtk-6.0" ]; then
  export WEBKIT_EXEC_PATH="${HERE}/usr/libexec/webkitgtk-6.0"
fi
if [ -d "${HERE}/usr/lib/gio/modules" ]; then
  export GIO_EXTRA_MODULES="${HERE}/usr/lib/gio/modules"
fi
exec "${HERE}/usr/bin/cnc-controller" "$@"
EOF
chmod 0755 "${APPDIR}/AppRun"

APPIMAGETOOL="${WORK_DIR}/appimagetool"
curl -fsSL -o "${APPIMAGETOOL}" "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${APPIMAGE_ARCH}.AppImage"
chmod 0755 "${APPIMAGETOOL}"

APPIMAGE_OUT="${OUT_DIR}/CNC_Controller-${VERSION}-${APPIMAGE_ARCH}.AppImage"
ARCH="${APPIMAGE_ARCH}" "${APPIMAGETOOL}" --appimage-extract-and-run "${APPDIR}" "${APPIMAGE_OUT}"
echo "Built ${APPIMAGE_OUT}"
