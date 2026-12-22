# CNC Controller — UI/UX Design & Layout Guide

To balance **beginner-friendly clarity** with **power-user depth** across desktops, multi-monitor setups, and 7"–10" Raspberry Pi touchscreens, the UI borrows proven patterns from leading CNC tools:

- **Progressive Workflow (Carbide Create / Easel):** Clear top-level modes (**Design / CAM** → **Simulate** → **Run / Control**) so users always know where they are.
- **Power When Needed (Fusion 360 / VCarve / bCNC):** Clean defaults up front, with advanced CAM parameters (ramping, climb/conventional, stock-to-leave, rest machining) neatly organized in collapsible **Advanced** sections.
- **Shop-Floor Ergonomics (gSender / OpenBuilds Control):** High-contrast dark theme (reduces glare in garages/shops), large touch targets ($\ge 48\text{px}$), always-accessible **Feed Hold / E-Stop**, and unmistakable **Work vs. Machine Coordinate** readouts.

---

## 1. Adaptive Workspace Modes

```mermaid
flowchart LR
    TopBar["Persistent Top Bar: Machine Status | Active Lock | Mode Switcher | Feed Hold & E-Stop"]
    TopBar --> Design["1. Design & CAM<br/>(Import, Stock, Toolpaths)"]
    TopBar --> Sim["2. Simulate<br/>(3D Removal, Bounds, Time)"]
    TopBar --> Run["3. Run / Control<br/>(DRO, Jog, Probe, Stream)"]
    Run -. "Detachable Window" .-> Kiosk["7-10in Pi Touchscreen /<br/>2nd Monitor Panel"]
```

### Persistent Top Safety Bar (Always Visible)
- **Connection & Exclusive Lock Badge:** Port/IP, firmware (`GRBL` / `grblHAL`), and whether this window holds the active machine control lock.
- **Machine State Pill:** Color-coded state (`IDLE` green, `RUN` blue, `HOLD` amber, `ALARM` red with plain-English tooltip + Unlock `$X` / Home `$H`).
- **Always-On Safety Controls:** **Feed Hold (`!`)**, **Resume (`~`)**, and **Soft Reset / Stop (`0x18`)** pinned in the top-right so you never have to hunt for them across tabs.

### Mode 1: Design & CAM
- **Left Sidebar:** Import queue (`SVG` / `DXF` / `Raster`), layer/color mapping list, and **Toolpath Operation Tree** (drag to reorder, toggle visibility, rough/finish badges).
- **Center Viewport:** Interactive 2D/3D canvas with stock outline, origin marker, and live toolpath preview.
- **Right Inspector:** Context-sensitive settings for the selected vector/raster or operation—showing core fields (Tool, Cut Depth, Tabs) by default, with collapsible **Ramping & Lead-in** and **Advanced** accordions.

### Mode 2: Simulate
- **Center 3D Viewport:** Height-field material removal, color-coded moves (`G0` rapids dashed/cyan, plunges orange, cuts green/blue), and optional clamp keep-out boxes.
- **Bottom Scrubber Bar:** Play/Pause, speed multiplier (`1x`–`50x`), scrub slider, and jump-to-tool-change (`M6`).
- **Pre-Flight Check Card:** Shows estimated cut time, max Z depth, and **Soft-Limit Bounds Check (`$130–$132`)** pass/fail before you ever hit "Run".

### Mode 3: Run / Machine Control (Shop-Floor & Kiosk)
Designed to work seamlessly on a full desktop *or* standalone on a 7"–10" touchscreen:
- **Left/Top — Digital Readout (DRO):** Huge Work Coordinates (`X, Y, Z`, plus `A/B/C` when enabled) with one-tap **Zero Axis** buttons and smaller Machine Coordinates (`MPos`) underneath.
- **Center — Live 3D Toolpath & Progress:** Real-time virtual spindle tracking, line counter, time remaining, and **Feed / Rapid / Spindle Overrides** (`50%–200%`).
- **Right — Touch-Friendly Jog & Utility Tabs:**
  - **Jog Pad:** Directional `X/Y` + `Z` (and `A` if enabled) with large step pills (`0.1`, `1`, `10`, `50 mm` + `Continuous`).
  - **Probe Tab:** Z Touch Plate, XYZ Corner Probe, and Fixed Tool Length Sensor (TLS) setup.
  - **Macros / Console / `$$` Settings Tabs:** One-tap user macros, raw MDI terminal, and plain-English GRBL settings editor.

---

## 2. Screen Mockup: Run / Machine Control View

The embedded HTML mockup below illustrates the high-contrast shop-floor layout for the **Run / Control** mode:

```html
<!DOCTYPE html>
<html lang="en">
<head>
<style>
  * { box-sizing: border-box; font-family: system-ui, sans-serif; }
  body { margin: 0; background: #11161d; color: #e6edf3; }
  .topbar {
    display: flex; align-items: center; justify-content: space-between;
    padding: 10px 16px; background: #1b222c; border-bottom: 1px solid #2d3748;
  }
  .tabs button {
    background: #252f3d; color: #cbd5e1; border: none; padding: 8px 14px;
    border-radius: 6px; margin-right: 6px; cursor: pointer; font-weight: 600;
  }
  .tabs button.active { background: #2563eb; color: #fff; }
  .safety button {
    border: none; padding: 10px 16px; border-radius: 6px; font-weight: 700;
    margin-left: 8px; cursor: pointer;
  }
  .btn-hold { background: #d97706; color: #fff; }
  .btn-stop { background: #dc2626; color: #fff; }
  .grid {
    display: grid; grid-template-columns: 280px 1fr 320px; gap: 12px; padding: 12px;
    height: calc(100vh - 60px);
  }
  .panel {
    background: #18202a; border: 1px solid #2a3441; border-radius: 8px; padding: 12px;
    display: flex; flex-direction: column; gap: 10px;
  }
  .dro-row {
    display: flex; align-items: center; justify-content: space-between;
    background: #0f141a; padding: 10px 12px; border-radius: 6px;
  }
  .dro-axis { font-size: 20px; font-weight: 800; color: #60a5fa; }
  .dro-val { font-family: monospace; font-size: 24px; font-weight: 700; }
  .dro-zero {
    background: #252f3d; color: #e2e8f0; border: 1px solid #3b4758;
    border-radius: 4px; padding: 6px 10px; cursor: pointer;
  }
  .viewport {
    flex: 1; background: #0b0f14; border-radius: 6px; display: flex;
    align-items: center; justify-content: center; color: #64748b; border: 1px dashed #334155;
  }
  .jog-grid {
    display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px;
  }
  .jog-btn {
    height: 52px; background: #243040; color: #fff; border: 1px solid #3b4a5e;
    border-radius: 8px; font-size: 16px; font-weight: 700; cursor: pointer;
  }
</style>
</head>
<body>
  <div class="topbar">
    <div class="tabs">
      <button>1. Design / CAM</button>
      <button>2. Simulate</button>
      <button class="active">3. Run / Control</button>
    </div>
    <div>Status: <strong style="color:#22c55e;">IDLE</strong> | grblHAL (192.168.1.42)</div>
    <div class="safety">
      <button class="btn-hold">PAUSE (!)</button>
      <button class="btn-stop">STOP (0x18)</button>
    </div>
  </div>

  <div class="grid">
    <div class="panel">
      <strong>Work Coordinates (G54)</strong>
      <div class="dro-row"><span class="dro-axis">X</span><span class="dro-val">0.000</span><button class="dro-zero">Zero X</button></div>
      <div class="dro-row"><span class="dro-axis">Y</span><span class="dro-val">0.000</span><button class="dro-zero">Zero Y</button></div>
      <div class="dro-row"><span class="dro-axis">Z</span><span class="dro-val">15.000</span><button class="dro-zero">Zero Z</button></div>
      <button class="jog-btn" style="background:#1d4ed8;">Go to XY Zero (Safe Z)</button>
      <hr style="border-color:#2a3441; width:100%;">
      <strong>Overrides</strong>
      <label>Feed: 100% <input type="range" min="50" max="200" value="100"></label>
      <label>Spindle: 100% <input type="range" min="50" max="200" value="100"></label>
    </div>

    <div class="panel">
      <div style="display:flex; justify-content:space-between;">
        <strong>Job: sign_carve.nc</strong>
        <span>Est. Remaining: <strong>12m 40s</strong> (42%)</span>
      </div>
      <div class="viewport">[ 3D Toolpath &amp; Live Material Removal Viewport ]</div>
      <div style="display:flex; gap:8px;">
        <button class="jog-btn" style="flex:1; background:#16a34a;">Start / Resume</button>
        <button class="jog-btn" style="flex:1;">Load G-Code</button>
      </div>
    </div>

    <div class="panel">
      <div class="tabs">
        <button class="active">Jog</button>
        <button>Probe</button>
        <button>Macros</button>
        <button>Console</button>
      </div>
      <div class="jog-grid">
        <button class="jog-btn">↖</button><button class="jog-btn">Y+</button><button class="jog-btn">Z+</button>
        <button class="jog-btn">X-</button><button class="jog-btn">Home</button><button class="jog-btn">X+</button>
        <button class="jog-btn">↙</button><button class="jog-btn">Y-</button><button class="jog-btn">Z-</button>
      </div>
      <div style="display:flex; gap:6px;">
        <button class="dro-zero" style="flex:1;">0.1 mm</button>
        <button class="dro-zero" style="flex:1; background:#2563eb;">1 mm</button>
        <button class="dro-zero" style="flex:1;">10 mm</button>
      </div>
    </div>
  </div>
</body>
</html>
```
