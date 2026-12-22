# CNC Controller / G-Code Generator

> **Status:** Early Planning & Architecture (Pre-Alpha). See [IDEAS.md](IDEAS.md) and [plans/implementation-plan.md](plans/implementation-plan.md).

An all-in-one **G-Code Generator (CAM)**, **3D Simulator**, and **GRBL / grblHAL Machine Controller** designed for Windows, macOS, Linux, and **Raspberry Pi (ARM64)**.

---

## Core Goals

- **All-in-One + External G-Code:** Import `SVG`, `DXF`, and grayscale `Raster` height-maps to generate multi-toolpaths, or load external `.nc` / `.gcode` / `.tap` files directly into the Simulator and Controller.
- **Decoupled Core + UI:**
  - **Go Backend:** Handles CAM geometry, G-code parsing/streaming, and machine communication. Runs embedded inside **Wails v3** on desktop or **headless** on a Raspberry Pi, serving the UI over HTTP + WebSocket.
  - **TypeScript + Three.js Frontend:** Runs in Wails v3 (multi-window/multi-monitor) or in a browser (e.g., Chrome Kiosk on a 7"–10" Pi touchscreen, remote laptops, or future auxiliary control panels).
  - **2D CAM Geometry:** Upstream C++ **Clipper2** wrapped via a minimal C/CGo shim.
- **Hardware Support:** **GRBL** and **grblHAL** over USB Serial and Network (`Telnet / TCP / WebSocket`), with a generalized 6-axis model (`X, Y, Z, A, B, C`) and configurable tool heads (`Spindle` in v1; `Laser`/`Plasma` later).
- **Shop-Floor Features:** Guided `M6` tool changes (stock re-zero and fixed Tool Length Sensor workflows), `G38.2` probing, real-time feed/rapid/spindle overrides, "Start from Line" recovery, and OTA updates via GitHub Releases.

---

## Documentation

- [IDEAS.md](IDEAS.md) — Product vision, requirements, and future roadmap
- [plans/implementation-plan.md](plans/implementation-plan.md) — Architecture, TDD/math-testing strategy, and prioritized build phases
- [plans/ui-design.md](plans/ui-design.md) — Adaptive UI/UX design for desktop, multi-monitor, and shop-floor touchscreens
- [CONTRIBUTING.md](CONTRIBUTING.md) — Development standards, TDD expectations, and PR workflow

---

## Safety Disclaimer

**CNC machines are inherently dangerous.** Spinning cutters, moving gantries, and high-power spindles/lasers can cause severe personal injury, fire, or property damage.

- Always verify generated and external G-code in the simulator and perform air-cuts before machining stock.
- Software soft-reset (`0x18`) and Feed Hold (`!`) **complement—and never replace—a physical hardware Emergency Stop (E-Stop)** that cuts power to motors and the spindle.
- This software is provided "as is" under the [MIT License](LICENSE), without warranty of any kind. You assume all risk when operating machinery.
