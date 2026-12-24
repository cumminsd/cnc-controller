#!/usr/bin/env bash
set -euo pipefail

# Install binary, desktop entry, icon, and systemd service for Raspberry Pi / Linux.
sudo install -Dm755 bin/cnc-controller /usr/local/bin/cnc-controller
sudo install -Dm644 build/linux/cnc-controller.png /usr/share/icons/hicolor/256x256/apps/cnc-controller.png
sudo install -Dm644 build/linux/cnc-controller.desktop /usr/share/applications/cnc-controller.desktop
sudo install -Dm644 build/linux/cnc-controller-kiosk.service /etc/systemd/system/cnc-controller-kiosk.service

sudo systemctl daemon-reload
sudo systemctl enable --now cnc-controller-kiosk.service

echo "CNC Controller service active on http://127.0.0.1:8080"
echo "For Chrome Kiosk mode, launch: chromium-browser --kiosk http://127.0.0.1:8080"
