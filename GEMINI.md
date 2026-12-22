# GEMINI.md

Project guidance for AI assistants working in `cnc-controller`.

## Project Overview

An all-in-one CNC **G-Code Generator (CAM)**, **3D Simulator**, and **GRBL / grblHAL Machine Controller** targeting Windows, macOS, Linux, and **Raspberry Pi (ARM64)**.

- **Core Vision & Requirements:** See [IDEAS.md](IDEAS.md)
- **Prioritized Build Plan:** See [plans/implementation-plan.md](plans/implementation-plan.md)

## Tech Stack & Architecture

- **Backend:** Go with **Wails v3** (desktop) and an embedded **HTTP + WebSocket server** (for Raspberry Pi Chrome Kiosk mode, multi-monitor browser windows, and remote/auxiliary control panels).
- **Frontend (UI-Only Boundary):** TypeScript + **Three.js / WebGL** strictly for **UI presentation, user interaction, and 3D rendering**. **All** complex business logic, CAM math, G-code parsing, bounds checking, toolpath generation, and machine control **must live in Go**—never duplicate domain logic in TypeScript.
- **2D CAM Geometry:** Upstream C++ **Clipper2** wrapped via a minimal C ABI / CGo shim.
- **Hardware Transport:** Pure-Go USB Serial (`go.bug.st/serial`) and Network (`Telnet / TCP / WebSocket` for grblHAL).
- **Generalized Model:** Always design motion, DRO, G-code IR, and simulation around generalized axes (`X, Y, Z, A, B, C`) and configurable tool heads (`Spindle` v1; `Laser`/`Plasma` later).

## Engineering Standards

1. **Test-Driven Development (TDD) & Math Rigor:**
   - Write tests **before** implementation.
   - All geometry, CAM, coordinate-transform, arc, Bezier, and G-code parsing code **must** have comprehensive unit, boundary/edge-case, fuzz/property, and golden-file regression tests.
   - Controller streaming, `M6` tool changes, probing (`G38.2`), and error recovery must be tested against an in-memory `FakeGrblMachine` implementing GRBL's 128-byte RX buffer and real-time status protocol.
   - Run the full test suite via `task test` (defined in `Taskfile.yml`).
2. **Dependency Injection & Composition Root:**
   - Keep business logic environment-agnostic. Inject Serial/TCP transports, clocks, file/network fetchers, and geometry engines through interfaces at the composition root.
   - Never add `if env == "test"` or fallback/mock branches inside production logic.
3. **Fail Fast:**
   - Validate required configuration and dependencies at startup; never silently fall back or degrade.
4. **Shop-Floor Safety Invariants:**
   - Enforce an **exclusive machine-connection lock** so only one UI session can control a connected CNC at a time.
   - Always retract Z to a safe clearance height before XY rapid moves in automated routines ("Go to XY Zero", "Start from Line", `M6` resume).
   - Block OTA updates while a machine is connected or a job is active.
   - Software soft-reset (`0x18`) complements—never replaces—a physical hardware E-stop.

## Versioning & Release Rules

- `VERSION` contains only bare `X.Y.Z` (never `v` or `-dev`).
- Local builds via `Taskfile.yml` inject `-dev` automatically; clean release builds only happen when `RELEASE=true` in `.github/workflows/release.yml`.
- Never manually tag releases or bump `VERSION` locally; releases are triggered via `task release` on a clean `main` branch.
- Never run `git commit` or `git push` unless explicitly instructed by the user.

## Parallel Workstreams (Orca Worktrees)

- Utilizing multiple parallel workstreams while building is allowed and encouraged for independent tasks by creating isolated worktrees through the Orca skills (`orca-cli` / `orchestration`).
