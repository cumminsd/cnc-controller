# CNC Controller / G-Code Generator

An all-in-one desktop and shop-floor application that imports source files, generates toolpaths and G-code, simulates material removal in 3D, and streams jobs to a CNC machine—while also accepting external G-code files (e.g., from Fusion 360, VCarve, or Estlcam).

## Architecture & Tech Stack

- **Decoupled Core + Web UI:**
  - **Backend (Go):** Handles machine communication (Serial + Network), G-code parsing/streaming, and CAM geometry/toolpath generation. Runs embedded inside **Wails v3** for desktop or **headless** on a Raspberry Pi, serving the UI over HTTP/WebSocket.
  - **Frontend (TypeScript + Three.js/WebGL):** Runs inside Wails v3 (supporting multi-window/multi-monitor setups) or in a browser (e.g., **Chrome Kiosk** on a Raspberry Pi touchscreen, remote laptops, or future secondary control panels/Stream Decks).
  - **2D CAM Geometry:** Wrap upstream C++ **Clipper2** via a minimal C/CGo shim for reliable polygon offsetting and boolean operations.
  - **Machine Safety:** Exclusive machine-connection locking so multiple open project windows cannot accidentally jog or stream to an active machine.
- **Target Platforms:** Windows, macOS, Linux, and **Raspberry Pi (ARM64)**.
- **Machine & Head Abstraction:**
  - Generalized axis model (`X, Y, Z, A, B, C`) from day one: **3-axis** primary, **4th-axis rotary (`A`)** next, **5/6-axis** later.
  - Configurable tool head profiles: **Spindle** for v1; **Laser** and **Plasma** in the future.

---

## 1. Source (Input) Files

### v1 Priority Formats

- **SVG:** Vector paths; map colors or layers to cut depths/operations; explicit unit/DPI scale verification and Bezier-to-arc/line discretization.
- **DXF:** Mechanical/joinery vectors; unit prompt (`mm`/`in`), duplicate-line cleanup, and open-path joining.
- **Raster Image (Grayscale Height-Map):** Depth mapping, invert option, smoothing/denoising to prevent stair-stepping, and paired roughing/finishing passes.
- **External G-Code (`.nc`, `.gcode`, `.tap`):** Direct import into the Simulator and Controller.

### Future Formats

- `STL`, `OBJ`, `STEP`, `IGES` (3D meshes and B-Rep CAD). *(DWG intentionally excluded.)*

---

## 2. G-Code Generator (CAM)

- **Firmware Targets:** Focus on **GRBL** and **grblHAL**
  - [https://www.grbl.org/](https://www.grbl.org/)
  - [https://github.com/grbl/grbl](https://github.com/grbl/grbl)
  - [https://github.com/grblHAL](https://github.com/grblHAL)
  - [https://github.com/grblHAL/core](https://github.com/grblHAL/core)

  - [https://github.com/bdring/FluidNC](https://github.com/bdring/FluidNC)
- **Other GCode Generators**
  - [https://github.com/SebKuzminsky/pycam](https://github.com/SebKuzminsky/pycam)
- **Other GCode Senders**
  - [https://sienci.com/gsender/](https://sienci.com/gsender/)
  - [https://github.com/Sienci-Labs/gsender](https://github.com/Sienci-Labs/gsender)
  - [https://github.com/winder/universal-g-code-sender](https://github.com/winder/universal-g-code-sender)
- **Stock & Setup:** Stock dimensions (`X, Y, Z`), origin/zero placement (corner vs. center, stock top vs. spoilboard), and native project save files.
- **Tool Library & Multi-Tool Workflows:**
  - Flat endmills, ball nose, V-bits, surfacing bits, and drills.
  - Roughing vs. finishing tool pairing (with stock-to-leave and rest-machining awareness).
- **Core 2.5D & Relief Operations:**
  - Profile (inside, outside, on-line) with **holding tabs (bridges)**.
  - Pocket clearing, Facing/Surfacing, V-Carving, and expanded Drilling/Pecking (since vanilla GRBL lacks `G81`/`G83`).
  - **Ramping / Helical Lead-ins** to avoid vertical plunge stress.
  - Climb vs. conventional milling selection.

---

## 3. Simulator

- **3D Viewport:** Pan, rotate, zoom, and live machine-position tracking during cuts.
- **Material Removal:** Height-field / dexel-based stock removal (performant on Raspberry Pi) showing the resulting shape as each tool cuts.
- **Path Visualization:** Color-coded move types (rapids `G0`, plunges, and cutting moves `G1`/`G2`/`G3`) per tool, plus playback scrubbing.
- **Pre-Flight Safety Checks:**
  - Machine envelope / soft-limit bounds check (`$130/$131/$132`) before running.
  - Depth/gouge warnings and optional clamp/fixture keep-out zones.

---

## 4. Controller

- **Connectivity:** USB Serial (pure Go) and Network (**Telnet / TCP / WebSocket** for grblHAL), with proper GRBL RX buffer management.
- **Touch & Shop-Floor Ergonomics:** Large, high-contrast touch-friendly controls for Jogging (step & continuous), Feed Hold (`!`), Resume (`~`), and Soft Reset (`0x18`), adaptable to small monitors.
- **Guided Tool Change (`M6` Interception):**
  - **Stock Re-Zero Workflow:** Remember stopping point → mark current tool Z → swap tool → mark new tool Z → return to XY and resume with adjusted Z.
  - **Fixed Tool Length Sensor (TLS) Workflow:** Automatic Z-offset probing on a fixed bed sensor when the original stock top has been milled away.
- **Probing & Zeroing (`G38.2`):** Z touch plate, XYZ corner probe, safe-Z "Go to XY Zero", and work coordinate offsets (`G54`–`G59`).
- **Real-Time Controls & Telemetry:**
  - Feed rate, rapid, and spindle RPM overrides.
  - Time remaining estimate, line progress, and plain-English GRBL alarm/error translator.
  - Manual Pause, Emergency Stop (`0x18`, noting software stop complements—never replaces—a physical E-stop), and **"Start from Line"** job recovery with modal state restoration.
- **Setup & Utilities:** `$$` GRBL settings viewer/backup, MDI console, and user macros.

---

## 5. Future / Design-in-Mind Ideas

- **Auxiliary Hardware:** Dedicated small touchscreen control panels, USB pendants, and Stream Deck / macro pad integrations via the backend API.
- **Advanced Probing & Alignment:** Center-finding (holes/dowels), 2-point edge skew/rotation compensation, and surface auto-leveling/height-mapping.
- **4th-Axis Rotary:** Centerline/surface zeroing, indexed (`3+1`) jobs, rotary wrapping, and `G93` inverse-time feed support.
- **Advanced CAM Helpers:** Built-in Feeds & Speeds / chipload advisor, Dogbone/T-Bone joinery fillets, V-carve flat-clearing + inlay mode, double-sided machining with alignment pins, and oversized job tiling.
- **Shop Utilities:** Built-in wizards for spoilboard surfacing, wasteboard hole grids, steps/mm calibration, perimeter bounds tracing ("Trace Perimeter"), pre/post-job hooks, and job/bit runtime logging.

---

## 6. Distribution, Packaging & OTA Updates

- **OTA Self-Update via GitHub Releases:**
  - Check GitHub Releases for newer versions, download the matching OS/architecture asset, verify checksums, and apply the update in-place without requiring manual package reinstalls.
  - **Shop-Floor Safety Guard:** Block or defer applying updates while a machine is connected or a job is running.
  - Support both **Wails desktop** self-update and **headless Raspberry Pi** daemon updates (binary swap + service restart).
- **Complete Installers & Branding Artifacts:**
  - Application icons (`.png`, `.ico`, `.icns`) and splash/UI assets.
  - Platform-native packaging:
    - **Windows:** Installer (NSIS/MSI) with Start Menu shortcuts and uninstaller.
    - **macOS:** `.app` bundle and `.dmg` image.
    - **Linux / Raspberry Pi:** `.deb` / `.AppImage`, `.desktop` launcher entry, and `systemd` service + Chromium kiosk setup scripts for dedicated shop controllers.