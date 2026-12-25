# Feature Comparison: `cnc-controller` vs. gSender, PyCAM, and UGS

This document provides a complete feature-by-feature comparison between **`cnc-controller`** and the three reference projects in `../3rdParty`:
- **`gSender` (v1.6.6)** — Electron + Node.js + React/Three.js CNC sender for GRBL/grblHAL
- **`PyCAM`** — Python + GTK/OpenGL 2D/3D CAM toolpath generator
- **`Universal G-Code Sender (UGS)`** — Java/NetBeans multi-firmware CNC sender & plugin platform

---

## 1. High-Level Positioning & Parity Overview

```mermaid
flowchart LR
    subgraph Today["cnc-controller (Current)"]
        A1["2.5D CAM (SVG/DXF + Clipper2)"]
        A2["Raster Relief CAM (Rough + Ball Finish)"]
        A3["3D Material Removal Sim + Tape Playback"]
        A4["GRBL/grblHAL Sender + Probing + M6 + EEPROM $$"]
        A5["Wails v3 Desktop + Headless Web/WS + OTA"]
    end

    subgraph Gaps["Remaining Parity Gaps"]
        G1["Sender Core: F/S/R Overrides, MDI, Macros, WCS G54-G59"]
        G2["Probing & Leveling: XYZ Corner, Hole Center, AutoLeveler Mesh"]
        G3["Shop Wizards: Surfacing, Steps/mm Tuning, Squaring, Outline"]
        G4["3D Mesh CAM: STL/OBJ DropCutter & Waterline (from PyCAM)"]
        G5["Hardware & Remotes: Gamepad/MPG, SD Card, QR Remote, Diagnostics"]
    end

    Today --> Gaps
```

| Dimension | `cnc-controller` | `gSender` (v1.6.6) | `PyCAM` | `UGS` (Platform) |
| :--- | :--- | :--- | :--- | :--- |
| **Primary Role** | All-in-One CAM + 3D Sim + Controller | CNC Sender & Shop Wizards | 2D/3D Mesh CAM Generator | Multi-Firmware CNC Sender & Plugins |
| **Tech Stack** | Go + Wails v3 + HTTP/WS + Three.js + C++ Clipper2 | Electron + Node/Express + Socket.IO + React + Three.js | Python + GTK + OpenGL/GLUT | Java + NetBeans Platform + JOGL + React Pendant |
| **Target Platforms** | Windows, Linux, Raspberry Pi (ARM64), *(macOS ready)* | Windows, macOS, Linux | Linux / Desktop (Python 2/3 legacy GTK) | Windows, macOS, Linux |
| **Headless / Kiosk Web UI** | Built-in (`--headless` + shared HTTP/WS) | `/remote/*` mobile web UI + QR | No | `ugs-pendant` React web UI + QR |

---

## 2. Complete Feature Matrix

Legend: **✅ Implemented** · **🟡 Partial / Backend-Only** · **❌ Missing**

### A. Architecture, Deployment & Connectivity

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| Native Desktop + Web/Kiosk Mode | ✅ Wails v3 + `--headless` HTTP/WS | ✅ Electron + `/remote/*` | ❌ GTK Desktop only | ✅ NetBeans + `ugs-pendant` |
| USB Serial Transport | ✅ Pure Go (`go.bug.st/serial`) | ✅ `serialport` + RTS/CTS | ❌ | ✅ `jSerialComm` |
| Network TCP / Telnet Transport | ✅ TCP (grblHAL + `grbl-sim`) | ✅ IPv4 Ethernet (port 23) | ❌ | ✅ TCP + mDNS discovery |
| WebSocket Hardware Transport | ❌ (WS used for UI telemetry only) | ❌ | ❌ | ✅ `ws://` controller transport |
| Firmware Auto-Detection | ❌ (User selects GRBL/grblHAL) | ✅ Probes `0x87`, `?`, `0x18` | ❌ | ✅ Firmware configs |
| GRBL / grblHAL Support | ✅ | ✅ | ❌ (LinuxCNC G-code out) | ✅ |
| FluidNC / TinyG / g2core / Smoothieware | ❌ | ❌ | ❌ | ✅ |
| Multi-Window Exclusive Machine Lock | ✅ `SessionLock` | ❌ | ❌ | ❌ |
| Auto-Reconnect on Startup & Drop | ✅ Startup + 5s drop-recovery loop | ✅ Startup `autoReconnect` | ❌ | ❌ |
| Native OS File Dialogs + Last-Dir Memory | ✅ Wails dialogs + `lastDirs` | ✅ Electron dialogs | ✅ GTK dialogs | ✅ Swing/NetBeans dialogs |
| OTA Self-Updater (GitHub Releases) | ✅ SHA-256 verified + machine-active guard | ✅ Electron updater | ❌ | ✅ NetBeans plugin updates |
| Built-in Virtual Machine Simulator | ✅ `grbl-sim` (15-block planner, `--speed`, `Pn:`, `G38.2`) | ❌ | ❌ | ❌ |

---

### B. CAM, Importers & Toolpath Generation

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| SVG Import & Bezier/Arc Flattening | ✅ Full `<path>`, shapes, transforms, layer/color filter | ✅ Visualizer only | ✅ `SVGDirectImporter` | ✅ `ugs-designer` |
| DXF Import (Lines, Arcs, Polylines, Splines) | ✅ + De Boor splines & dedup | ❌ | ✅ + `TEXT`/`MTEXT` via `.cxf` | ✅ `ugs-designer` |
| PS / EPS Import | ❌ | ❌ | ✅ via `pstoedit` | ❌ |
| Single-Line Font Text Engraving | ❌ | ❌ | ✅ QCAD `.cxf` fonts | ❌ |
| 3D Mesh Import (`STL` / `OBJ`) | ❌ | ❌ | ✅ Binary/ASCII STL | ❌ |
| Raster Grayscale Height-Map Relief | ✅ PNG/JPEG + smoothing + ball-nose rough/finish | ❌ | ❌ | ❌ |
| 2D Geometry Transforms (Scale/Rotate/Mirror/Align) | ❌ (Auto-normalized on import) | ❌ | ✅ Scale, 90° rotate, mirror, extrude | ✅ `ugs-designer` |
| 2.5D Profile (Outside, Inside, On-Line) | ✅ Clipper2 + orientation normalization | ❌ | ✅ `EngraveCutter` | ✅ `ugs-designer` |
| 2.5D Pocket Clearing | ✅ Clipper2 concentric inward offsets | ❌ | ✅ Grid / experimental OpenVoronoi | ✅ `ugs-designer` |
| Holding Tabs / Support Bridges | ✅ Final-pass tabs on profiles | ❌ | ✅ Grid & distributed 3D bridges | ✅ |
| Ramp / Helical Lead-Ins | ✅ Linear ramp lead-in | ❌ | ❌ | ❌ |
| V-Carving | ✅ Constant-depth miter inset | ❌ | ❌ | ❌ |
| Multi-Pass Peck Drilling | ✅ Backend `OpDrill` *(no UI trigger yet)* | ❌ | ❌ | ❌ |
| Facing / Surfacing Operation | ✅ Backend `OpFacing` *(no dedicated UI wizard yet)* | ✅ Wasteboard Surfacing Tool | ❌ | ✅ `Surfacer` module |
| Rest Machining | 🟡 `cam.RestArea` helper *(not wired to UI)* | ❌ | ❌ | ❌ |
| Climb vs. Conventional Milling Toggle | 🟡 `Operation.Climb` field *(not exposed in UI)* | ❌ | ✅ `climb` / `conventional` | ❌ |
| Tool Geometries | ✅ Flat, Ball, V-Bit, Surfacing, Drill (30 presets) | 🟡 Tool table in ATC | ✅ Cylindrical, Ball, Toroidal (Bull) | 🟡 Basic tool ref |
| 3D Mesh Slice / DropCutter / Waterline | ❌ | ❌ | ✅ `PushCutter`, `DropCutter`, `ContourFollow` | ❌ |
| G-Code Tiling (Oversized Jobs) | ❌ | ❌ | ✅ `ToolpathGrid` clone | ✅ `GcodeTiler` |
| Backlash Compensation (G-Code Processor) | ❌ | ❌ | ❌ | ✅ `BacklashCompensator` |
| Provenance Comments & Source Reload | ✅ `(cnc-controller:source=...)` + Reload in Design | ❌ | ❌ | ❌ |

---

### C. 3D Simulation, Visualization & G-Code Editing

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| 3D Viewport (Pan/Rotate/Zoom) | ✅ Three.js WebGL | ✅ Three.js | ✅ OpenGL/GLUT | ✅ JOGL/OpenGL |
| Camera View Presets (Top/Front/Left/Reset) | ❌ (Orbit only) | ✅ Camera presets | ✅ 7 presets | ✅ 4 presets + Orientation Cube |
| 3D Material Removal (Stock Simulation) | ✅ Height-field dexel carving | ❌ | ❌ (Path animation only) | ❌ |
| Color-Coded Move Types (Rapid/Plunge/Cut) | ✅ + Completed slate highlighting | ✅ + Tool-based coloring | ✅ | ✅ + Feed/RPM gradient |
| Tape-Recorder Playback (Play/Pause/Rev/2x/Speed%) | ✅ | ❌ | ✅ Start/Pause/Stop/Scrubber | ❌ |
| Soft-Limit Bounds & Gouge Pre-Flight | ✅ `CheckBounds` + `GougeWarning` | ✅ `SoftLimitsWarningArea` | ✅ Boundary margins | ✅ `MachineBoundries` + `SizeDisplay` |
| Lightweight / Low-Power Render Mode | ✅ Batched `LineSegments` (Pi-friendly) | ✅ Lite mode toggle | ❌ | ❌ |
| Built-in G-Code Editor + Syntax Highlighting | 🟡 Plain `<textarea>` | ✅ `GcodeEditor` | ❌ | ✅ NetBeans Lexer + Error Parser |
| Visualizer Click-to-Jog / Set Zero Here | ❌ | ❌ | ❌ | ✅ Right-click `MouseOver` menu |

---

### D. Machine Control, Jogging, Probing & Zeroing

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| Step & Diagonal XY / Z Jogging | ✅ `0.1 / 1 / 10 mm` | ✅ + `Rapid / Normal / Precise` presets | ❌ | ✅ Step increase/decrease/divide |
| Continuous Hold-to-Jog (`$J=` + `0x85`) | ❌ (Single-step only) | ✅ + Soft-limit jog clamping | ❌ | ✅ `ContinuousActionExecutor` |
| 4th-Axis Rotary (`A`) Jog & Mode | 🟡 `A` in DRO & profiles *(no `A` jog buttons)* | ✅ Rotary mode + surfacing + Y-axis hijack | ❌ | ✅ `A/B/C` axes |
| Keyboard Shortcuts & Printable Map | ❌ | ✅ Fully customizable + overlay + print | ❌ | ✅ NetBeans keymap |
| Gamepad / Joystick / MPG Control | ❌ | ✅ Profiles, deadzone, rotary MPG | ❌ | ✅ `JoystickService` |
| Work Coordinate Systems (`G54`–`G59`) | 🟡 G54 only in UI *(recovery supports G54–59)* | ✅ `G54`–`G59` selector + manual DRO edit | ❌ | ✅ `G54`–`G59` |
| Per-Axis Zero (`Zero X/Y/Z/All`) | ❌ (Only `Probe Z` & `Go XY Zero`) | ✅ + Zero-confirm warning | ❌ | ✅ Per-axis zero |
| Safe-Z `Go to XY Zero` & Corner Rapids | ✅ `SafeGoToXYZero` | ✅ `GoTo` (WCS/Inc/MCS) + 4 corners + Park | ❌ | ✅ `ReturnToZero` |
| Z Touch Plate Probing (`G38.2`) | ✅ `ProbeZ` | ✅ `Standard`, `AutoZero`, `Z`, `3D`, `BitZero` | ❌ | ✅ `Z` |
| XYZ Corner Probing | ❌ | ✅ BL/TL/TR/BR corners | ❌ | ✅ `OUTSIDE_XY`, `OUTSIDE_XYZ` |
| Bore / Hole Center Finding | ❌ | ❌ | ❌ | ✅ `ProbeHoleCenterAction` |
| Live Probe Pin Continuity Indicator | 🟡 `Pn:` parsed in backend *(not shown in probe UI)* | ✅ `ProbeCircuitStatus` | ❌ | ✅ |
| Tool Length Sensor (TLS) Workflow | 🟡 `ComputeTLSOffset` in backend *(no UI wizard)* | ✅ TLS Wizard + `automaticToolchange` | ❌ | ❌ |
| Surface Height-Map Auto-Leveler (`G38.2` Mesh) | ❌ | ❌ | ❌ | ✅ `SurfaceScanner` + `MeshLeveler` |

---

### E. Job Execution, Overrides, Recovery, Macros & Console

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| 128-Byte Character-Counting Streaming | ✅ | ✅ | ❌ | ✅ |
| Feed Hold (`!`), Resume (`~`), Soft Reset (`0x18`) | ✅ | ✅ | ❌ | ✅ + Hard Reset + Open Door |
| Feed / Rapid / Spindle Overrides (Live Sliders) | 🟡 Constants in `protocol.go` *(no HTTP/UI)* | ✅ Feed & Spindle sliders | ❌ | ✅ Feed, Rapid, Spindle `IOverrideManager` |
| Start from Line (Modal State Recovery) | ✅ `BuildRecoveryHeader` | ✅ `StartFromLine` (auto `lastLine-10`) | ❌ | ✅ `RunFromProcessor` |
| `M6` Tool Change Strategies | 🟡 Pause + `Resume M6` *(re-zero helper not wired)* | ✅ 6 modes (Ignore, Pause, Re-zero, TLS, Code, ATC) | ❌ | ✅ `ToolChangeInterceptor` dialog + jog |
| User Macros (with Variables & Prompts) | ❌ | ✅ Reorderable + vars + shortcuts | ❌ | ✅ `{prompt\|...}` + `{work_x}` + keypress |
| Interactive MDI Console | 🟡 Read-only console log *(no command input)* | ✅ Terminal input + popout window | ❌ | ✅ `ConsolePanel` + verbose toggle |
| Check Mode (`$C`) | ❌ | ✅ Optional auto-check on load | ❌ | ✅ `CheckModeAction` |
| Multi-File Job Queue / Workflow | ❌ | ❌ | ❌ | ✅ `ugs-platform-plugin-workflow` |

---

### F. Firmware, EEPROM, Diagnostics & Shop Utilities

| Feature | `cnc-controller` | `gSender` | `PyCAM` | `UGS` |
| :--- | :--- | :--- | :--- | :--- |
| EEPROM `$$` Read / Edit / Write | ✅ With human-readable labels & units | ✅ + search + non-default filter | ❌ | ✅ + grblHAL groups/details |
| EEPROM Backup & Restore (File) | ✅ Export `.grbl` / Import `.grbl,.json` | ✅ Scheduled backups + restore defaults | ❌ | ✅ Import/Export |
| Auto-Detect Machine Limits (Switches) | ✅ `$H` + `Pn:` stepping + `grbl-sim` | ❌ *(Manual + LimitSwitchIndicators)* | ❌ | 🟡 Setup Wizard hard/soft limits |
| Live Pin-State & Modal Telemetry Flyout | 🟡 `Pins` in `machine.State` *(not shown in UI)* | ✅ `MachineInfoDisplay` (`PinRow`) | ❌ | ✅ `StateTopComponent` + `Diagnostics` |
| Plain-English Alarm & Error Translator | ✅ | ✅ | ❌ | ✅ |
| Spindle / Laser Manual Toggle & Coolant (`M7/M8`) | ❌ | ✅ Manual RPM/Power + Laser Test + M7/M8 | ❌ | ✅ |
| Outline / Trace Perimeter on Machine | ❌ | ✅ + laser-on-during-outline | ❌ | ✅ `OutlineAction` |
| Wasteboard Surfacing Wizard | 🟡 `OpFacing` in CAM *(no dedicated wizard)* | ✅ Full UI + 3D preview | ❌ | ✅ `Surfacer` |
| Steps/mm Calibration Wizard | ❌ | ✅ `MovementTuning` | ❌ | ✅ `WizardPanelStepCalibration` |
| Gantry XY Squaring Wizard | ❌ | ✅ `Squaring` | ❌ | ❌ |
| SD Card File Manager (YModem / FTP) | ❌ | ✅ YModem USB + grblHAL FTP | ❌ | ✅ `FileBrowser` (FluidNC) |
| Firmware Flasher (AVR / STM32 / UF2) | ❌ | ✅ `avrgirl`, DFU, UF2 | ❌ | ❌ |
| Job History, Runtime Stats & Maintenance Log | ❌ | ✅ Stats, alarms, maintenance, PDF export | ❌ | ❌ |
| Audio Cues & Accessibility | ❌ | ✅ Audio alerts, scale, screen reader | ❌ | ❌ |

---

## 3. Where `cnc-controller` Already Leads

1. **Unified CAM + 3D Material Removal + Machine Controller in One Native Binary:** Unlike `gSender` and `UGS` (senders only, except UGS's basic Designer) and `PyCAM` (CAM only), `cnc-controller` handles SVG/DXF/Raster CAM, height-field stock removal, and GRBL streaming in one lightweight Go binary.
2. **Exact 2D Boolean Offsetting via C++ Clipper2:** Reliable polygon offsetting, compound hole orientation, and mitered V-carving out of the box.
3. **G-Code Provenance & Source Reload:** Embedded `(cnc-controller:source=...)` headers let you jump directly from a `.nc` file in Simulate back to the original SVG/DXF/image in Design.
4. **Built-in `grbl-sim` with Real-Time Planner Backpressure & Limit Switches:** Enables safe end-to-end testing of `M6`, `G38.2`, `PAUSE/RESUME/STOP`, `$$` EEPROM edits, and `Auto-Detect Limits` without hardware.
5. **OTA Self-Updater with Shop-Floor Safety Guard + Exclusive `SessionLock`:** Prevents multi-window conflicts and blocks updates while a machine is connected.

---

## 4. Prioritized Gap Roadmap (To Reach Zero Feature Parity)

### Priority 1 — High-Impact Sender & Core Workflow Gaps
1. **Live Overrides (Feed, Rapid, Spindle):** Wire `protocol.go` override byte constants (`0x90–0x9F`) to `/api/machine/realtime` and add Feed/Rapid/Spindle `%` sliders in **Run / Control**.
2. **Manual DRO Zeroing & WCS (`G54`–`G59`):** Add `Zero X`, `Zero Y`, `Zero Z`, `Zero All` (`G10 L20 P0 ...`), manual coordinate entry, and a `G54–G59` selector in **Run / Control**.
3. **MDI Console Input:** Turn the console panel in **Run / Control** into an interactive MDI prompt (`POST /api/machine/mdi`) with command history.
4. **Continuous Jogging (`$J=` + `0x85` Jog Cancel):** Add hold-to-jog on Jog Pad buttons and **keyboard shortcuts** (with soft-limit jog clamping).
5. **User Macros:** Persistent macro library (`macros.json`) with variable substitution (`{work_x}`, `{mpos_z}`, `{prompt|...}`) and quick-run buttons.
6. **Spindle / Laser Manual Control & Coolant (`M7` / `M8` / `M9`):** Manual spindle on/off, RPM/power slider, and coolant toggles in **Run / Control**.
7. **Complete `M6` Re-Zero & TLS UI Workflows:** Wire `CompleteToolChangeReZero` and `ComputeTLSOffset` (already in `internal/controller/probe.go`) into a guided `M6` modal/wizard.
8. **Camera View Presets & Live Pin/Modal Indicators:** Add Top/Front/Side/Iso camera buttons to `Viewport3D` and display live `Pn:` limit/probe pin indicators + modal state (`G90/G21/G54/M3`) in **Run / Control**.

### Priority 2 — Probing, Surface Leveling & Shop Wizards
1. **Expanded Probing (`G38.2`):** Add **XYZ Corner Probing** (`BL/TL/TR/BR`), **Hole/Bore Center Finding** (from UGS), **3D Probe** diameter offset, and a live **Probe Continuity (`Pn:P`)** indicator before probing.
2. **Surface Height-Map Auto-Leveler (from UGS):** Grid `G38.2` probe scan, 3D mesh preview, `.xyz` save/load, and bilinear Z-compensation pre-processor for warped stock/PCBs.
3. **Trace Perimeter ("Outline"):** One-click rapid outline of G-code XY bounds on the machine (with optional low-power laser pointer).
4. **Shop Wizards in a Dedicated Tools/Wizards View:**
   - **Wasteboard Surfacing Wizard** (exposing `OpFacing` + 3D preview)
   - **Steps/mm Calibration Wizard** (measure commanded vs. actual travel → update `$100/$101/$102`)
   - **Gantry XY Squaring Wizard** (3-4-5 triangle check + adjustment)
5. **Expose Existing CAM Backend Features in UI:** Wire `OpFacing`, `OpDrill`, `OpVCarve`, `RestArea` (rest machining), and `Climb` milling toggle into **Design / CAM**.

### Priority 3 — 3D Mesh CAM & Advanced CAM (PyCAM Parity)
1. **3D Mesh Importer (`STL` / `OBJ`):** Binary/ASCII STL triangle mesh loader + `TriangleKdtree` spatial index.
2. **3D Toolpath Strategies (from PyCAM):**
   - `DropCutter` (3D surfacing in grid & spiral patterns)
   - `PushCutter` & `Waterline` (3D horizontal slicing & contour following)
   - **Bull-nose / Toroidal** cutter geometry (`Cylindrical`, `Spherical`, `Toroidal`)
   - 2D model transforms (scale, rotate, mirror, align) & single-line font (`.cxf`) text engraving.
3. **G-Code Post-Processing & Tiling:** Oversized job **Tiling** (`GcodeTiler`), **Dogbone/T-Bone** joinery fillets, and optional **Backlash Compensation**.

### Priority 4 — Hardware, Remotes & Ecosystem (gSender / UGS Parity)
1. **Gamepad / Pendant / Stream Deck Support:** Gamepad polling / MPG rotary jogging and dedicated compact touch/Stream Deck profile endpoints.
2. **4th-Axis Rotary (`A`) UI & CAM:** `A+`/`A-` jog buttons, rotary centerline probing, rotary surfacing wizard, and `G93` inverse-time feed.
3. **QR-Code Mobile Remote UI & Diagnostics:** QR pairing modal for headless/remote browser panels, job/alarm history + maintenance log (`Stats`), SD card file browser (grblHAL FTP / YModem), and firmware flasher / `Diagnostic` export.
