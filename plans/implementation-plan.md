# CNC Controller / G-Code Generator — Prioritized Implementation Plan

This plan breaks down the implementation of the CNC Controller, 3D Simulator, and G-Code Generator (CAM) defined in [IDEAS.md](../IDEAS.md) into prioritized, testable phases.

---

## 1. Architecture Overview

The system uses a **decoupled core + web UI** architecture so the exact same Go backend can run embedded inside **Wails v3** (Windows/macOS/Linux desktop) or **headless** on a Raspberry Pi (serving a Chrome Kiosk UI or remote browsers/tablets/Stream Decks over HTTP + WebSocket).

```mermaid
flowchart LR
    subgraph Clients["UI & External Clients"]
        Wails["Wails v3 Desktop<br/>(Multi-Window)"]
        Kiosk["Raspberry Pi<br/>Chrome Kiosk"]
        Remote["Remote Browser /<br/>Future Stream Deck"]
    end

    subgraph Core["Go Backend Core"]
        API["HTTP + WebSocket API<br/>& Session Lock Manager"]
        CAM["CAM Engine<br/>(SVG / DXF / Raster)"]
        Clipper["Clipper2 C/CGo Shim"]
        Parser["G-Code Parser &<br/>Toolpath IR"]
        Ctrl["GRBL / grblHAL<br/>Controller & Streamer"]
        OTA["GitHub Releases<br/>OTA Updater"]
    end

    subgraph Hardware["CNC Hardware"]
        USB["USB Serial<br/>(go.bug.st/serial)"]
        Net["Network<br/>(Telnet / TCP / WS)"]
    end

    Wails <--> API
    Kiosk <--> API
    Remote <--> API

    API --> CAM
    CAM --> Clipper
    CAM --> Parser
    API --> Parser
    API --> Ctrl
    API --> OTA

    Ctrl <--> USB
    Ctrl <--> Net
```

### Key Architectural Invariants
1. **Dependency Injection Everywhere:** Transport (`Serial` vs `TCP/Telnet` vs `FakeGrblTransport`), Geometry (`Clipper2`), Clock, and File/Release Fetchers sit behind Go interfaces wired at the composition root.
2. **Exclusive Machine Lock:** Multiple project windows may be open simultaneously, but only **one** active session may hold the write/control lock to a physical CNC connection at a time.
3. **Generalized Axis & Head Model:** Coordinates, DRO, jogging, and G-code IR support `X, Y, Z, A, B, C` and configurable tool heads (`Spindle` in v1; `Laser`/`Plasma` later) from day one.
4. **Fail Fast Configuration:** Required startup config, invalid machine profiles, or missing Clipper2/asset dependencies fail immediately with clear context.

---

## 2. Testing & Math Verification Strategy (TDD First)

Because CNC software drives physical cutting tools, **every phase follows strict Test-Driven Development (TDD)** with heavy emphasis on mathematical edge cases:

### Math & Geometry Test Categories
- **Table-Driven Unit Tests:** Collinear lines, zero-length segments, degenerate/self-intersecting polygons, tiny `1e-6` gaps, clockwise vs. counter-clockwise winding, acute corners, and full-circle vs. near-zero-radius arcs (`G2`/`G3`).
- **Property-Based & Fuzz Testing (`go test -fuzz`):**
  - Arbitrary SVG Bezier curves flattened within tolerance $\epsilon$ must stay within $\epsilon$ of the analytical curve.
  - Polygon offsetting + boolean operations must never panic or produce `NaN`/`Inf` coordinates.
  - G-code parser round-trip and fuzzing against malformed lines, mixed `G90`/`G91`, `G20`/`G21`, and `G17`/`G18`/`G19` planes.
- **Golden-File Regression Tests:** Known input `SVG`/`DXF`/grayscale PNG fixtures compared against verified G-code output and bounding boxes.
- **Fake GRBL/grblHAL Integration Tests:** An in-memory `FakeGrblMachine` implementing the 128-byte RX buffer, `ok`/`error:`/`ALARM:` responses, `?` real-time status reports, `0x18` soft reset, and `G38.2` probe triggers—testing buffer accounting, `M6` tool-change interception, and disconnect recovery without real hardware.
- **Performance & Load Benchmarks:** Large raster height-maps (e.g., 2000×2000 px), 100k+ line G-code streaming throughput, and WebGL height-field simulation frame times on Raspberry Pi-class budgets.

---

## 3. Prioritized Build Phases

### Phase 0: Repository, Build, & CI Foundation
**Goal:** Establish project scaffolding, versioning, task automation, and CI before writing product logic.
- Create `VERSION` (`0.1.0`), `Taskfile.yml` (default task listing commands, `build` with `-dev` suffix injection unless `RELEASE=true`, `test` running unit/integration/race/lint), and basic Go + TypeScript/Wails v3 project layout.
- Set up the **Clipper2 C/CGo wrapper** (`internal/geometry/clipper2`) with a minimal C ABI (`OffsetPaths`, `BooleanOp`) and cross-compilation verification (Linux amd64/arm64, Windows, macOS).
- **Tests:** CGo memory-safety tests (no leaks under repeated calls), Clipper2 basic union/difference/offset edge-case tests.

### Phase 1: G-Code Parser, Toolpath IR, & Machine State Model
**Goal:** Build a spec-accurate GRBL/grblHAL G-code interpreter and generalized 6-axis machine state model.
- Generalized `Axes` (`X, Y, Z, A, B, C`), modal state (`G0/1/2/3`, `G17/18/19`, `G20/21`, `G54–G59`, `G90/91`, `G93/94`, `M3/4/5/6/7/8/9`), and time/distance estimator.
- Arc (`I, J, K` and `R` format) validation and discretization for simulation.
- Pre-flight bounds checker against machine soft limits (`$130–$132`) and stock envelope.
- **Tests:** Extensive math tests for `G2`/`G3` center computation, `R`-mode shortest/longest arc ambiguity, unit conversion (`G20`↔`G21`), `G90`↔`G91` transitions, `G54–G59` offsets, fuzzing, and time-estimation accuracy.

### Phase 2: GRBL / grblHAL Controller & Streamer Core
**Goal:** Rock-solid machine communication over USB Serial and Network (Telnet/TCP/WebSocket).
- Transport interface with `SerialTransport` (`go.bug.st/serial`) and `TcpTransport` (grblHAL).
- Deterministic character-counting RX buffer streamer (128-byte GRBL buffer tracking), real-time `?` polling, immediate commands (`!`, `~`, `0x18`), and feed/rapid/spindle overrides.
- Plain-English GRBL `ALARM` / `error` translator, `$$` settings parser/backup, and MDI console.
- Exclusive machine lock manager + WebSocket event hub.
- **Tests:** Full suite against `FakeGrblMachine` covering buffer saturation, `error:` mid-stream, `ALARM` halt, `0x18` reset latency, TCP reconnect handling, and concurrent multi-client lock rejection.

```mermaid
sequenceDiagram
    participant UI as UI Client
    participant Lock as Session Lock
    participant Stream as GRBL Streamer
    participant HW as GRBL / grblHAL

    UI->>Lock: Acquire Control Lock
    Lock-->>UI: Lock Granted
    UI->>Stream: Start Job (G-Code)
    loop While Lines Remain
        Stream->>HW: Send Line (fits 128B RX buffer)
        HW-->>Stream: ok / error / ? Status
        Stream-->>UI: WebSocket Telemetry (DRO, Progress)
    end
    Note over UI,HW: On M6 Tool Change -> Pause Stream & Run Tool-Change Routine
```

### Phase 3: Desktop/Kiosk UI Shell & 3D Simulator
**Goal:** Deliver a usable **External G-Code Sender + 3D Simulator** (usable on a real CNC machine right away).
- Wails v3 desktop shell + HTTP/WebSocket static serving for Chrome Kiosk / remote browsers.
- Touch-friendly Controller panel (large Jog, Zero, Pause, Resume, E-Stop, Overrides, `$$` Settings, MDI).
- **Three.js 3D Simulator:**
  - Color-coded toolpaths (`G0` rapids vs `G1/2/3` cuts vs plunges).
  - Height-field / dexel stock material removal (fast on Raspberry Pi).
  - Playback scrubbing, live machine position tracking, and soft-limit / clamp keep-out visualization.
- **Tests:** Frontend unit tests for WebSocket state sync, simulation math/dexel update tests, and end-to-end tests loading external `.nc` files into the simulator and streaming to `FakeGrblMachine`.

### Phase 4: Guided Tool Changes (`M6`), Probing, & Recovery
**Goal:** Make shop-floor multi-tool workflows and error recovery effortless.
- `M6` interception in the streamer supporting:
  1. **Stock Re-Zero Workflow** (remember XY, mark old Z, swap bit, mark new Z, return & adjust).
  2. **Fixed Tool Length Sensor (TLS)** workflow (probe reference & subsequent tools on fixed bed sensor).
- Probing routines (`G38.2`): Z touch plate, XYZ corner probe, and safe-Z "Go to XY Zero".
- **"Start from Line"** recovery: scan G-code up to line $N$ to reconstruct modal state, restore spindle/coolant/units, rapid safely at clearance Z to resume XY, and continue.
- **Tests:** Integration tests with `FakeGrblMachine` verifying exact Z-offset compensation math across multiple `M6` tool changes and modal state restoration on resume.

### Phase 5: 2.5D CAM Engine (`SVG` & `DXF`)
**Goal:** Import 2D vectors and generate safe, multi-tool G-code.
- **Importers:**
  - `SVG`: Path parsing, transforms, DPI/unit scale verification, color/layer-to-depth mapping, adaptive Bezier flattening.
  - `DXF`: Polylines, arcs, circles, splines, unit prompt, duplicate-line deduplication, open-path joining.
- **Tool & Stock Library:** Flat endmill, ball nose, V-bit, surfacing bit, drill; stock dimensions & origin placement; native project save/load.
- **CAM Operations (powered by Clipper2):**
  - Profile (inside/outside/on-line) with **holding tabs** and **ramping/helical lead-ins**.
  - Pocket clearing (offset & raster), Facing/Surfacing, V-Carving, and expanded Drilling/Pecking.
  - Multi-tool roughing + finishing with stock-to-leave and rest machining.
- **Tests:** Heavy geometry & math test suite (Bezier error bounds, Clipper2 self-intersecting pockets, tab placement around corners, ramp angle math, golden-file G-code verification).

### Phase 6: Raster Height-Map CAM
**Goal:** Import grayscale images and generate 3D relief roughing/finishing toolpaths.
- Image decoder (PNG/JPEG/TIFF), grayscale depth mapping, invert, smoothing/Gaussian blur filter.
- Roughing pass (flat endmill, stepdown layers + skin allowance) and finishing pass (ball-nose raster scan with stepover control).
- **Tests:** Pixel-to-mm coordinate mapping tests, boundary clamping, smoothing kernel tests, and benchmark tests for large images.

### Phase 7: Packaging, Branding Artifacts, & GitHub OTA Updates
**Goal:** Complete, polish, and automate distribution across all target platforms.
- App icons (`.png`, `.ico`, `.icns`), `.desktop` file, Windows NSIS/MSI, macOS `.app`/`.dmg`, Linux/Raspberry Pi `.deb`/`.AppImage`, and `systemd` + Chrome Kiosk scripts.
- **GitHub Releases OTA Updater:** Semver check against `BUILD_VERSION`, SHA-256 checksum verification, shop-floor safety guard (refuse update while connected/running), and atomic binary replacement for desktop and headless Pi.
- `.github/workflows/release.yml` multi-platform build & release pipeline.
- **Tests:** Mocked GitHub Releases API tests for version comparison, checksum mismatch rejection, active-job update blocking, and rollback on failed swap.

### Phase 8: Future Milestones (Post-v1)
- **4th-Axis Rotary (`A`):** Rotary wrapping, indexed `3+1`, centerline/surface zeroing, `G93` inverse-time feed.
- **Advanced Probing & CAM:** 2-point skew compensation, surface auto-leveling, dogbone/T-bone fillets, double-sided machining, job tiling, feeds & speeds advisor.
- **Additional Heads & Formats:** Laser (`M4` dynamic power) & Plasma (THC/pierce delay), `STL`/`OBJ`/`STEP`/`IGES`, and Stream Deck / auxiliary touchscreen hardware integrations.
