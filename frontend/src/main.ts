import './style.css';
import { Viewport3D, SimResult } from './viewer';
import {
  escapeHTML,
  countLines,
  formatDuration,
  valNum,
  setVal,
  setDisabled,
  withBusy,
  postJSON,
} from './api';

const sessionId = `ui-${Math.random().toString(36).slice(2, 10)}`;

const app = document.querySelector<HTMLDivElement>('#app')!;
app.innerHTML = `
  <div class="topbar">
    <div style="display:flex; align-items:center; gap:10px;">
      <div class="file-menu-wrap">
        <button id="btn-file-menu" class="btn btn-icon">File ▾</button>
        <div id="file-menu-dropdown" class="file-dropdown">
          <button class="file-menu-item" id="fm-new"><span>New Project</span><kbd>Ctrl+N</kbd></button>
          <button class="file-menu-item" id="fm-open"><span>Open Project (.cncproj)…</span><kbd>Ctrl+O</kbd></button>
          <button class="file-menu-item" id="fm-save"><span>Save Project</span><kbd>Ctrl+S</kbd></button>
          <button class="file-menu-item" id="fm-saveas"><span>Save Project As…</span></button>
          <button class="file-menu-item" id="fm-discard"><span>Discard Changes</span></button>
          <div class="file-menu-sep"></div>
          <button class="file-menu-item" id="fm-export-nc"><span>Export G-Code (.nc)…</span></button>
          <button class="file-menu-item" id="fm-open-nc"><span>Open External G-Code in Simulate…</span></button>
        </div>
      </div>
      <div class="mode-primary">
        <button class="tab-btn active" data-mode="design">✎ Design</button>
        <button class="tab-btn tab-btn-machine" data-mode="run">
          <span id="topbar-machine-dot" class="status-dot"></span>
          <span>⚡ Machine Control</span>
          <span id="topbar-machine-state" style="font-size:11px; opacity:0.85;">(Disconnected)</span>
        </button>
      </div>
    </div>
    <div class="status-pill">
      <span id="version-badge" style="color:var(--text-muted);"></span>
    </div>
    <div class="safety">
      <button class="tab-btn" data-mode="tools">🔧 Wizards</button>
      <button id="btn-settings" class="btn btn-icon" title="Settings (General, Machines, Tools)">⚙ Settings</button>
    </div>
  </div>

  <div id="project-bar" class="project-bar" data-modes="design sim">
    <button id="btn-proj-new" class="btn btn-icon" title="New Project (Ctrl+N)">+</button>
    <div id="proj-tabs" class="proj-tabs"></div>
    <input id="proj-open-input" type="file" accept=".cncproj,.yaml,.yml,.json" style="display:none;" />
  </div>

  <div class="workspace" id="workspace" data-mode="design">
    <!-- LEFT PANEL -->
    <div class="panel panel-left">
      <div data-modes="design" style="display:flex; flex-direction:column; gap:10px; overflow-y:auto; overflow-x:hidden; min-width:0;">
        <div class="ui-section">
          <div style="display:flex; justify-content:space-between; align-items:center; gap:6px;">
            <span class="ui-section-title">Project</span>
            <div style="display:flex; gap:4px;">
              <button id="btn-proj-discard" class="btn btn-icon" title="Discard unsaved changes">Discard</button>
              <button id="btn-proj-quick-save" class="btn btn-primary btn-icon" title="Save Project (Ctrl+S)">Save</button>
            </div>
          </div>
          <label class="cfg-field">Project Name <input id="proj-name-input" placeholder="Project Name" /></label>
          <div style="display:flex; gap:8px; align-items:center;">
            <button id="btn-design-choose-file" class="btn">Choose File…</button>
            <span id="design-file-label" style="font-size:12px; color:var(--text-muted); overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">No file selected</span>
          </div>
          <input id="design-file" type="file" accept=".svg,.dxf,.png,.jpg,.jpeg,.stl,.obj" style="display:none;" />
          <div id="design-hint" style="font-size:12px; color:var(--text-muted);">
            Select an SVG, DXF, PNG, JPG, STL, or OBJ file.
          </div>
        </div>

        <div id="design-stock-card" class="ui-section">
          <span class="ui-section-title">Stock</span>
          <div class="cfg-grid-2">
            <label class="cfg-field">Shape
              <select id="stock-shape">
                <option value="rectangle">Rectangle</option>
                <option value="circle">Circle</option>
                <option value="cylinder">Cylinder (Rotary)</option>
              </select>
            </label>
            <label class="cfg-field">Origin XY
              <select id="stock-origin">
                <option value="front-left">Front-Left (0,0)</option>
                <option value="center">Center (0,0)</option>
              </select>
            </label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Width X <input id="stock-w" type="number" step="5" min="1" value="200" /></label>
            <label class="cfg-field">Depth Y <input id="stock-d" type="number" step="5" min="1" value="200" /></label>
            <label class="cfg-field">Thick Z <input id="stock-z" type="number" step="1" min="0.5" value="15" /></label>
          </div>
          <label class="cfg-field">Material <input id="stock-mat" placeholder="e.g. Walnut, Aluminum 6061" value="Plywood / Hardwood" /></label>
        </div>

        <div id="cam-vector-fields" class="ui-section" style="display:none;">
          <span class="ui-section-title">2.5D CAM (SVG / DXF)</span>
          <label class="cfg-field">Tool
            <select id="cam-tool-select"></select>
          </label>
          <div id="cam-layers" style="display:flex; flex-direction:column; gap:4px; max-height:140px; overflow-y:auto; font-size:12px;"></div>
          <label class="cfg-field">Operation
            <select id="cam-op">
              <option value="profile-outside">Profile (Outside)</option>
              <option value="profile-inside">Profile (Inside)</option>
              <option value="profile-on">On Path (Engrave / V-Bit)</option>
              <option value="pocket">Pocket</option>
              <option value="facing">Facing / Surfacing</option>
              <option value="drill">Drill (Shape Centers)</option>
              <option value="vcarve">V-Carve</option>
            </select>
          </label>
          <label class="cfg-field">Target Depth (mm)
            <input id="cam-depth" type="number" step="0.5" value="3.0" title="Target Depth (mm)" placeholder="Depth mm" />
          </label>
        </div>

        <div id="cam-raster-fields" class="ui-section" style="display:none;">
          <span class="ui-section-title">Raster Relief (PNG / JPG)</span>
          <label class="cfg-field">Finish Tool
            <select id="raster-tool-select"></select>
          </label>
          <div class="cfg-grid-3">
            <label class="cfg-field">Width (mm) <input id="raster-width" type="number" step="5" min="1" value="100" /></label>
            <label class="cfg-field">Height (mm) <input id="raster-height" type="number" step="5" min="1" value="100" /></label>
            <label class="cfg-field">Max Depth <input id="raster-depth" type="number" step="0.5" min="0.1" value="6.0" /></label>
          </div>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
            <input id="raster-invert" type="checkbox" style="width:auto;" /> Invert Height-Map
          </label>
        </div>

        <div id="cam-mesh-fields" class="ui-section" style="display:none;">
          <span class="ui-section-title">3D Mesh CAM (STL / OBJ)</span>
          <div id="mesh-info" style="font-size:12px; color:var(--text-muted);">No mesh loaded</div>
          <label class="cfg-field">Strategy
            <select id="mesh-strategy">
              <option value="drop-grid">DropCutter (Grid)</option>
              <option value="drop-spiral">DropCutter (Spiral)</option>
              <option value="waterline">Waterline (Z-Slices)</option>
            </select>
          </label>
          <label class="cfg-field">Cutter Geometry
            <select id="mesh-cutter-type">
              <option value="spherical">Spherical (Ball-Nose)</option>
              <option value="cylindrical">Cylindrical (Flat)</option>
              <option value="toroidal">Toroidal (Bull-Nose)</option>
            </select>
          </label>
          <div class="cfg-grid-2">
            <label class="cfg-field">Radius (mm) <input id="mesh-radius" type="number" step="0.5" value="3.0" /></label>
            <label class="cfg-field">Corner R (mm) <input id="mesh-corner-r" type="number" step="0.2" value="1.0" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Stepover (mm) <input id="mesh-stepover" type="number" step="0.5" value="2.0" /></label>
            <label class="cfg-field">Stepdown (mm) <input id="mesh-stepdown" type="number" step="0.5" value="2.0" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Feed (mm/min) <input id="mesh-feed" type="number" step="100" value="1200" /></label>
            <label class="cfg-field">RPM <input id="mesh-rpm" type="number" step="500" value="14000" /></label>
          </div>
        </div>

        <div id="cam-transform-card" class="ui-section" style="display:none;">
          <span class="ui-section-title">2D Model Transform (CW)</span>
          <div class="cfg-grid-2">
            <label class="cfg-field">Scale <input id="tr-scale" type="number" step="0.1" value="1" /></label>
            <label class="cfg-field">Rotate CW (°) <input id="tr-rot" type="number" step="15" value="0" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Offset X (mm) <input id="tr-tx" type="number" step="1" value="0" /></label>
            <label class="cfg-field">Offset Y (mm) <input id="tr-ty" type="number" step="1" value="0" /></label>
          </div>
          <div style="display:flex; gap:10px; font-size:12px; flex-wrap:wrap;">
            <label style="display:inline-flex; align-items:center; gap:4px; width:auto;"><input id="tr-mirrorx" type="checkbox" style="width:auto;" /> Mirror X</label>
            <label style="display:inline-flex; align-items:center; gap:4px; width:auto;"><input id="tr-mirrory" type="checkbox" style="width:auto;" /> Mirror Y</label>
            <label style="display:inline-flex; align-items:center; gap:4px; width:auto;"><input id="tr-align" type="checkbox" style="width:auto;" /> Align (0,0)</label>
          </div>
        </div>

        <button id="btn-design-generate" class="btn btn-primary" style="display:none; width:100%;">Generate Toolpath</button>
      </div>

      <div data-modes="tools" style="display:flex; flex-direction:column; gap:10px; overflow-y:auto; overflow-x:hidden; min-width:0;">
        <strong>Shop Wizards</strong>
        <div class="wiz-tabs">
          <button class="btn btn-icon wiz-tab active" data-wiz="surfacing">Surfacing</button>
          <button class="btn btn-icon wiz-tab" data-wiz="calibration">Steps/mm</button>
          <button class="btn btn-icon wiz-tab" data-wiz="squaring">XY Squaring</button>
          <button class="btn btn-icon wiz-tab" data-wiz="leveler">Auto-Leveler</button>
          <button class="btn btn-icon wiz-tab" data-wiz="postproc">Tile / Backlash</button>
          <button class="btn btn-icon wiz-tab" data-wiz="rotary">Rotary (A)</button>
          <button class="btn btn-icon wiz-tab" data-wiz="stats">Stats / Diag</button>
        </div>

        <div id="wiz-pane-surfacing" style="display:flex; flex-direction:column; gap:8px;">
          <div class="cfg-grid-2">
            <label class="cfg-field">Width X (mm) <input id="wiz-surf-w" type="number" step="10" value="300" /></label>
            <label class="cfg-field">Height Y (mm) <input id="wiz-surf-h" type="number" step="10" value="300" /></label>
          </div>
          <label class="cfg-field">Tool <select id="wiz-surf-tool"></select></label>
          <div class="cfg-grid-2">
            <label class="cfg-field">Depth (mm) <input id="wiz-surf-depth" type="number" step="0.2" value="0.5" /></label>
            <label class="cfg-field">Stepover (%) <input id="wiz-surf-stepover" type="number" step="5" min="10" max="90" value="60" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Feed (mm/min) <input id="wiz-surf-feed" type="number" step="100" value="1500" /></label>
            <label class="cfg-field">Spindle RPM <input id="wiz-surf-rpm" type="number" step="500" value="16000" /></label>
          </div>
          <button id="btn-wiz-surf-gen" class="btn btn-primary">Generate Facing Pass</button>
          <div style="display:flex; gap:6px;">
            <button id="btn-wiz-surf-sim" class="btn" style="flex:1;">→ Simulate</button>
            <button id="btn-wiz-surf-run" class="btn btn-resume" style="flex:1;">→ Run</button>
          </div>
        </div>

        <div id="wiz-pane-calibration" style="display:none; flex-direction:column; gap:8px;">
          <div class="cfg-grid-2">
            <label class="cfg-field">Axis
              <select id="wiz-cal-axis">
                <option value="X">X ($100)</option>
                <option value="Y">Y ($101)</option>
                <option value="Z">Z ($102)</option>
              </select>
            </label>
            <label class="cfg-field">Current Steps/mm <input id="wiz-cal-cur" type="number" step="0.001" value="80.000" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Commanded (mm) <input id="wiz-cal-cmd" type="number" step="10" value="100" /></label>
            <label class="cfg-field">Measured (mm) <input id="wiz-cal-meas" type="number" step="0.01" value="100" /></label>
          </div>
          <div style="display:flex; gap:6px;">
            <button id="btn-wiz-cal-read" class="btn" style="flex:1;">Read GRBL</button>
            <button id="btn-wiz-cal-jog" class="btn btn-primary" style="flex:1;">Jog Commanded</button>
          </div>
          <div id="wiz-cal-result" style="font-size:12px; padding:8px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border);">
            New Steps/mm: <strong>80.000</strong>
          </div>
          <button id="btn-wiz-cal-apply" class="btn btn-resume">Write New Steps/mm to GRBL</button>
        </div>

        <div id="wiz-pane-squaring" style="display:none; flex-direction:column; gap:8px;">
          <div style="font-size:12px; color:var(--text-muted);">
            3-4-5 triangle check: mark Origin (0,0), jog +A along X, +B along Y, and measure diagonal C.
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Leg A (X mm) <input id="wiz-sq-a" type="number" step="10" value="300" /></label>
            <label class="cfg-field">Leg B (Y mm) <input id="wiz-sq-b" type="number" step="10" value="400" /></label>
          </div>
          <label class="cfg-field">Measured Diagonal C (mm) <input id="wiz-sq-c" type="number" step="0.1" value="500.0" /></label>
          <div id="wiz-sq-result" style="font-size:12px; padding:8px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border);">
            Expected C: 500.00 mm | Error: 0.00 mm (0.000°) — Square!
          </div>
        </div>

        <div id="wiz-pane-leveler" style="display:none; flex-direction:column; gap:8px;">
          <div style="display:flex; justify-content:space-between; align-items:center;">
            <span style="font-size:12px; color:var(--text-muted);">Grid G38.2 Surface Scan</span>
            <button id="btn-hm-from-gcode" class="btn btn-icon">From Run G-Code</button>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Min X <input id="hm-minx" type="number" step="5" value="0" /></label>
            <label class="cfg-field">Max X <input id="hm-maxx" type="number" step="5" value="100" /></label>
            <label class="cfg-field">Min Y <input id="hm-miny" type="number" step="5" value="0" /></label>
            <label class="cfg-field">Max Y <input id="hm-maxy" type="number" step="5" value="100" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Cols <input id="hm-cols" type="number" min="2" max="50" value="5" /></label>
            <label class="cfg-field">Rows <input id="hm-rows" type="number" min="2" max="50" value="5" /></label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Safe Z <input id="hm-safez" type="number" step="1" value="5" /></label>
            <label class="cfg-field">Travel <input id="hm-travel" type="number" step="5" value="20" /></label>
            <label class="cfg-field">Feed <input id="hm-feed" type="number" step="20" value="100" /></label>
          </div>
          <button id="btn-hm-scan" class="btn btn-primary">Scan Surface (G38.2)</button>
          <div style="display:flex; gap:6px;">
            <button id="btn-hm-load" class="btn" style="flex:1;">Load .xyz</button>
            <button id="btn-hm-save" class="btn" style="flex:1;">Save .xyz</button>
            <button id="btn-hm-clear" class="btn" style="flex:1;">Clear</button>
          </div>
          <input id="hm-file-input" type="file" accept=".xyz,.txt" style="display:none;" />
          <button id="btn-hm-apply" class="btn btn-resume">Apply Height-Map to Run G-Code</button>
          <div id="hm-status" style="font-size:12px; color:var(--text-muted);">No height-map loaded.</div>
        </div>

        <div id="wiz-pane-postproc" style="display:none; flex-direction:column; gap:8px;">
          <strong>G-Code Tiling</strong>
          <div class="cfg-grid-3">
            <label class="cfg-field">Tile W <input id="tile-w" type="number" step="10" value="200" /></label>
            <label class="cfg-field">Tile H <input id="tile-h" type="number" step="10" value="200" /></label>
            <label class="cfg-field">Overlap <input id="tile-overlap" type="number" step="1" value="0" /></label>
          </div>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
            <input id="tile-rezero" type="checkbox" checked style="width:auto;" /> Re-zero each tile to (0, 0)
          </label>
          <button id="btn-tile-run" class="btn btn-primary">Split Run G-Code into Tiles</button>
          <div id="tile-list" style="display:flex; flex-direction:column; gap:4px; max-height:110px; overflow-y:auto;"></div>
          <hr style="border-color:var(--border); width:100%; margin:2px 0;">
          <strong>Backlash Compensation (mm)</strong>
          <div class="cfg-grid-3">
            <label class="cfg-field">X (mm) <input id="bl-x" type="number" step="0.05" value="0" /></label>
            <label class="cfg-field">Y (mm) <input id="bl-y" type="number" step="0.05" value="0" /></label>
            <label class="cfg-field">Z (mm) <input id="bl-z" type="number" step="0.05" value="0" /></label>
          </div>
          <button id="btn-backlash-apply" class="btn btn-resume">Apply Backlash to Run G-Code</button>
          <div id="postproc-status" style="font-size:12px; color:var(--text-muted);"></div>
        </div>

        <div id="wiz-pane-rotary" style="display:none; flex-direction:column; gap:8px;">
          <strong>4th-Axis Rotary Surfacing (G93)</strong>
          <div class="cfg-grid-2">
            <label class="cfg-field">Length X (mm) <input id="rot-len" type="number" step="10" value="120" /></label>
            <label class="cfg-field">Tool Diam (mm) <input id="rot-tool" type="number" step="0.5" value="6.35" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Start Diam (mm) <input id="rot-startd" type="number" step="1" value="54" /></label>
            <label class="cfg-field">Target Diam (mm) <input id="rot-targetd" type="number" step="1" value="50" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Stepdown (mm) <input id="rot-stepdown" type="number" step="0.5" value="2" /></label>
            <label class="cfg-field">Stepover (mm) <input id="rot-stepover" type="number" step="0.5" value="4" /></label>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Feed (mm/min) <input id="rot-feed" type="number" step="50" value="800" /></label>
            <label class="cfg-field">RPM <input id="rot-rpm" type="number" step="500" value="14000" /></label>
          </div>
          <button id="btn-rot-gen" class="btn btn-primary">Generate G93 Rotary Pass</button>
          <div style="display:flex; gap:6px;">
            <button id="btn-rot-sim" class="btn" style="flex:1;">→ Simulate</button>
            <button id="btn-rot-run" class="btn btn-resume" style="flex:1;">→ Run</button>
          </div>
        </div>

        <div id="wiz-pane-stats" style="display:none; flex-direction:column; gap:8px;">
          <strong>Machine Stats &amp; Diagnostics</strong>
          <div id="stats-summary" style="font-size:12px; padding:8px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border);">Loading stats...</div>
          <div style="display:flex; gap:6px;">
            <button id="btn-stats-refresh" class="btn" style="flex:1;">Refresh</button>
            <button id="btn-diag-export" class="btn btn-primary" style="flex:1;">Export Diagnostics</button>
          </div>
          <strong>Maintenance Schedule</strong>
          <div id="stats-maint-list" style="display:flex; flex-direction:column; gap:4px; font-size:12px;"></div>
          <strong>Recent Jobs &amp; Alarms</strong>
          <div id="stats-history-list" style="display:flex; flex-direction:column; gap:4px; max-height:140px; overflow-y:auto; font-size:11px;"></div>
          <button id="btn-stats-clear" class="btn btn-stop">Clear Job &amp; Alarm History</button>
        </div>
      </div>

      <div data-modes="run" style="display:flex; flex-direction:column; gap:8px;">
        <div style="display:flex; justify-content:space-between; align-items:center; gap:6px;">
          <strong>Work Coordinates</strong>
          <div style="display:flex; gap:6px; align-items:center;">
            <select id="wcs-select" style="width:auto; padding:3px 24px 3px 8px; font-size:12px;">
              <option value="G54">G54</option>
              <option value="G55">G55</option>
              <option value="G56">G56</option>
              <option value="G57">G57</option>
              <option value="G58">G58</option>
              <option value="G59">G59</option>
            </select>
            <button id="btn-zero-all" class="btn btn-zero" title="Zero X, Y, Z">Zero All</button>
          </div>
        </div>
        <div class="dro-row"><span class="dro-axis">X</span><span id="dro-x" class="dro-val">0.000</span><button class="btn btn-zero" data-zero-axis="X">0</button></div>
        <div class="dro-row"><span class="dro-axis">Y</span><span id="dro-y" class="dro-val">0.000</span><button class="btn btn-zero" data-zero-axis="Y">0</button></div>
        <div class="dro-row"><span class="dro-axis">Z</span><span id="dro-z" class="dro-val">0.000</span><button class="btn btn-zero" data-zero-axis="Z">0</button></div>
        <div class="dro-row"><span class="dro-axis">A</span><span id="dro-a" class="dro-val">0.000</span><button class="btn btn-zero" data-zero-axis="A">0</button></div>
        <button id="btn-go-xy-zero" class="btn btn-primary">Go to XY Zero (Safe Z)</button>
        <div class="pin-row">
          <span style="color:var(--text-muted);">Pins:</span>
          <span id="pin-x" class="pin-badge">X</span>
          <span id="pin-y" class="pin-badge">Y</span>
          <span id="pin-z" class="pin-badge">Z</span>
          <span id="pin-p" class="pin-badge">P</span>
        </div>

        <hr style="border-color:var(--border); width:100%;">
        <strong>Machine</strong>
        <select id="profile-select"></select>
        <div id="run-conn-summary" style="font-size:12px; color:var(--text-muted);">Select a machine profile</div>
        <div style="display:flex; gap:8px;">
          <button id="btn-connect" class="btn btn-primary" style="flex:1;">Connect</button>
          <button id="btn-disconnect" class="btn" style="flex:1;">Disconnect</button>
        </div>
      </div>
    </div>

    <!-- DESIGN CENTER PANEL -->
    <div class="panel" data-modes="design">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Toolpath Preview</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="design-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
        </label>
        <span id="design-summary" style="font-size:13px; color:var(--text-muted);">Ready</span>
      </div>
      <div id="design-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="design-bounds-badge">Import a design file</div>
        <div class="cam-presets">
          <button class="btn" data-cam-vp="design" data-cam-preset="top">Top</button>
          <button class="btn" data-cam-vp="design" data-cam-preset="front">Front</button>
          <button class="btn" data-cam-vp="design" data-cam-preset="left">Left</button>
          <button class="btn" data-cam-vp="design" data-cam-preset="iso">Iso</button>
        </div>
      </div>
      <textarea id="design-gcode" rows="4" spellcheck="false" placeholder="Generated G-code will appear here..."></textarea>
      <div class="action-bar">
        <button id="btn-save-gcode" class="btn">Export G-Code (.nc)</button>
        <div class="action-bar-group">
          <button id="btn-design-to-sim" class="btn btn-primary">Simulate →</button>
          <button id="btn-design-to-run" class="btn btn-resume">Queue for Machine →</button>
        </div>
      </div>
    </div>

    <!-- SIMULATE CENTER PANEL -->
    <div class="panel" data-modes="sim">
      <div style="display:flex; align-items:center; gap:14px;">
        <strong>Simulation &amp; Material Removal</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="sim-chk-rapids" type="checkbox" style="width:auto;" /> Show Paths
        </label>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; width:auto;">
          Speed
          <select id="sim-speed" style="width:auto; padding:4px 26px 4px 8px; font-size:12px;">
            <option value="25">25%</option>
            <option value="50">50%</option>
            <option value="100" selected>100%</option>
            <option value="200">200%</option>
            <option value="500">500%</option>
            <option value="1000">1000%</option>
            <option value="2500">2500%</option>
            <option value="5000">5000%</option>
            <option value="10000">10000%</option>
          </select>
        </label>
        <span id="sim-summary" style="margin-left:auto; font-size:13px; color:var(--text-muted); font-variant-numeric:tabular-nums; white-space:nowrap; text-align:right;">Ready</span>
      </div>
      <div id="sim-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="sim-bounds-badge">No G-code loaded</div>
        <div class="cam-presets">
          <button class="btn" data-cam-vp="sim" data-cam-preset="top">Top</button>
          <button class="btn" data-cam-vp="sim" data-cam-preset="front">Front</button>
          <button class="btn" data-cam-vp="sim" data-cam-preset="left">Left</button>
          <button class="btn" data-cam-vp="sim" data-cam-preset="iso">Iso</button>
        </div>
      </div>
      <textarea id="sim-gcode" rows="4" spellcheck="false" placeholder="Load a G-code file or send a job from Design / Wizards..."></textarea>
      <input id="sim-gcode-file" type="file" accept=".nc,.gcode,.tap,.txt" style="display:none;" />
      <div class="action-bar">
        <div class="action-bar-group">
          <button id="btn-sim-back-design" class="btn">← Back to Design</button>
          <button id="btn-load-gcode-sim" class="btn">Load G-Code</button>
        </div>
        <div class="tape-bar">
          <button id="btn-sim-rew" class="btn btn-tape" title="Reverse / Forward">
            <svg viewBox="0 0 24 24"><path d="M11 18V6l-8.5 6 8.5 6zm.5-6l8.5 6V6l-8.5 6z"/></svg>
          </button>
          <button id="btn-simulate" class="btn btn-resume btn-tape" title="Play Simulation">
            <svg viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg>
          </button>
          <button id="btn-sim-pause" class="btn btn-hold btn-tape" title="Pause Simulation">
            <svg viewBox="0 0 24 24"><path d="M6 19h4V5H6v14zm8-14v14h4V5h-4z"/></svg>
          </button>
          <button id="btn-sim-ff" class="btn btn-tape" title="Fast Forward (2x Speed)">
            <svg viewBox="0 0 24 24"><path d="M4 18l8.5-6L4 6v12zm9-12v12l8.5-6L13 6z"/></svg>
          </button>
        </div>
        <button id="btn-sim-to-run" class="btn btn-resume">Queue for Machine →</button>
      </div>
    </div>

    <!-- RUN CENTER PANEL -->
    <div class="panel" data-modes="run">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Live Machine Toolpath</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="run-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
        </label>
        <span id="run-summary" style="font-size:13px; color:var(--text-muted);">No job loaded</span>
      </div>
      <div id="run-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="run-bounds-badge">No G-code loaded</div>
        <div class="cam-presets">
          <button class="btn" data-cam-vp="run" data-cam-preset="top">Top</button>
          <button class="btn" data-cam-vp="run" data-cam-preset="front">Front</button>
          <button class="btn" data-cam-vp="run" data-cam-preset="left">Left</button>
          <button class="btn" data-cam-vp="run" data-cam-preset="iso">Iso</button>
        </div>
      </div>
      <textarea id="run-gcode" rows="4" spellcheck="false" placeholder="Load a G-code file or send a job from Design / Simulate..."></textarea>
      <input id="run-gcode-file" type="file" accept=".nc,.gcode,.tap,.txt" style="display:none;" />
      <div class="action-bar">
        <div class="action-bar-group">
          <button id="btn-load-gcode-run" class="btn">Load G-Code</button>
          <button id="btn-clear-run" class="btn" title="Clear current job">Clear Job</button>
          <button id="btn-trace-outline" class="btn" title="Rapid/trace XY bounding box of loaded G-code">Trace Outline</button>
          <label style="display:inline-flex; align-items:center; gap:4px; font-size:12px; width:auto;" title="Optional low-power laser S-value during outline (0 = off)">
            Laser S <input id="outline-laser" type="number" min="0" max="1000" step="10" value="0" style="width:60px; padding:4px 6px;" />
          </label>
        </div>
        <button id="btn-stream" class="btn btn-resume">Run Job</button>
      </div>
      <div style="display:flex; flex-direction:column; gap:4px; margin-top:4px;">
        <div style="display:flex; justify-content:space-between; align-items:center;">
          <strong style="font-size:12px;">Machine Job Queue</strong>
          <span id="run-queue-count" style="font-size:11px; color:var(--text-muted);">0 queued</span>
        </div>
        <div id="run-queue-list" class="queue-list"></div>
      </div>
    </div>

    <!-- TOOLS / WIZARDS CENTER PANEL -->
    <div class="panel" data-modes="tools">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Wizard &amp; Height-Map 3D Preview</strong>
        <span id="tools-summary" style="font-size:13px; color:var(--text-muted);">Ready</span>
      </div>
      <div id="tools-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="tools-overlay">Tools / Wizards</div>
        <div class="cam-presets">
          <button class="btn" data-cam-vp="tools" data-cam-preset="top">Top</button>
          <button class="btn" data-cam-vp="tools" data-cam-preset="front">Front</button>
          <button class="btn" data-cam-vp="tools" data-cam-preset="left">Left</button>
          <button class="btn" data-cam-vp="tools" data-cam-preset="iso">Iso</button>
        </div>
      </div>
      <textarea id="tools-gcode" rows="4" spellcheck="false" readonly placeholder="Generated wizard G-code appears here..."></textarea>
    </div>

    <!-- RIGHT PANEL -->
    <div class="panel panel-right">
      <div data-modes="design" style="display:flex; flex-direction:column; gap:10px;">
        <div id="cam-vector-params" style="display:none; flex-direction:column; gap:10px;">
          <strong>CAM Parameters</strong>
          <label style="font-size:12px;">Feed Rate (mm/min)
            <input id="cam-feed" type="number" step="50" value="800" />
          </label>
          <label style="font-size:12px;">Plunge Rate (mm/min)
            <input id="cam-plunge" type="number" step="25" value="200" />
          </label>
          <label style="font-size:12px;">Stepdown (mm)
            <input id="cam-stepdown" type="number" step="0.5" value="3.0" />
          </label>
          <label style="font-size:12px;">Roughing / Rest Tool (mm, 0 = off)
            <input id="cam-rest-diam" type="number" step="0.5" min="0" value="0" />
          </label>
          <div id="cam-vector-only-params" style="display:flex; flex-direction:column; gap:10px;">
            <label style="font-size:12px;">Holding Tabs (Count / Width mm)
              <div style="display:flex; gap:6px;">
                <input id="cam-tab-count" type="number" min="0" value="0" title="Tab Count" />
                <input id="cam-tab-width" type="number" step="1" value="4" title="Tab Width (mm)" />
              </div>
            </label>
            <label style="font-size:12px;">Ramp Lead-in Length (mm)
              <input id="cam-ramp" type="number" step="1" min="0" value="0" />
            </label>
            <label style="font-size:12px;">Joinery Corner Fillets
              <select id="cam-fillet">
                <option value="">None</option>
                <option value="dogbone">Dogbone</option>
                <option value="tbone">T-Bone</option>
              </select>
            </label>
            <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
              <input id="cam-climb" type="checkbox" style="width:auto;" /> Climb Milling
            </label>
          </div>
          <div id="cam-raster-only-params" style="display:none; flex-direction:column; gap:10px;">
            <label style="font-size:12px;">Finish Stepover (%)
              <input id="raster-stepover-pct" type="number" step="1" min="1" max="100" value="15" />
            </label>
            <label style="font-size:12px;">Roughing Skin Allowance (mm)
              <input id="raster-skin" type="number" step="0.1" min="0" value="0.5" />
            </label>
            <label style="font-size:12px;">Height-Map Smooth Radius (px)
              <input id="raster-smooth" type="number" step="1" min="0" max="10" value="1" />
            </label>
          </div>
        </div>
        <div id="design-params-hint" style="font-size:12px; color:var(--text-muted);">
          Parameters appear here once a design file is selected.
        </div>
      </div>

      <div data-modes="sim" style="display:flex; flex-direction:column; gap:10px;">
        <strong>Pre-Flight &amp; Recovery</strong>
        <div id="sim-preflight" style="font-size:13px; color:var(--text-secondary);">Run Parse &amp; Simulate to inspect bounds and gouge checks.</div>
        <div id="gcode-meta-banner" style="display:none; flex-direction:column; gap:6px; padding:8px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border); font-size:12px;">
          <span id="gcode-meta-text"></span>
          <button id="btn-reload-source" class="btn btn-icon" style="display:none;">↻ Reload Source in Design</button>
        </div>
        <hr style="border-color:var(--border); width:100%;">
        <strong>Start from Line</strong>
        <div style="display:flex; gap:6px;">
          <input id="recover-line" type="number" min="1" value="1" title="Target Line #" />
          <input id="recover-safez" type="number" step="1" value="15" title="Safe Z (mm)" />
        </div>
        <button id="btn-recover" class="btn btn-primary">Build Recovery Header</button>
      </div>

      <div data-modes="run" style="display:flex; flex-direction:column; gap:10px;">
        <div class="status-pill" style="text-align:center;">
          Status: <span id="machine-status" class="status-Disconnected">Disconnected</span>
        </div>
        <div class="run-safety">
          <button id="btn-hold" class="btn btn-hold">PAUSE (!)</button>
          <button id="btn-resume" class="btn btn-resume">RESUME (~)</button>
          <button id="btn-stop" class="btn btn-stop">STOP (0x18)</button>
        </div>
        <div style="display:flex; flex-direction:column; gap:4px; font-size:12px;">
          <div style="display:flex; justify-content:space-between;">
            <strong>Cut Progress</strong>
            <span id="run-progress-text" style="color:var(--text-muted);">Idle (0%)</span>
          </div>
          <progress id="run-progress-bar" max="100" value="0" style="width:100%; height:10px;"></progress>
        </div>
        <strong>Jog Pad</strong>
        <div class="jog-grid">
          <button class="btn" data-jog="-1,1,0">↖</button>
          <button class="btn" data-jog="0,1,0">Y+</button>
          <button class="btn" data-jog="0,0,1">Z+</button>
          <button class="btn" data-jog="-1,0,0">X-</button>
          <button class="btn" id="btn-poll">?</button>
          <button class="btn" data-jog="1,0,0">X+</button>
          <button class="btn" data-jog="-1,-1,0">↙</button>
          <button class="btn" data-jog="0,-1,0">Y-</button>
          <button class="btn" data-jog="0,0,-1">Z-</button>
        </div>
        <div style="display:flex; gap:6px; align-items:center;">
          <button class="btn" data-jog-a="-1" style="flex:1;">A- (15°)</button>
          <button class="btn" data-jog-a="1" style="flex:1;">A+ (15°)</button>
          <label style="display:inline-flex; align-items:center; gap:4px; font-size:11px; cursor:pointer; width:auto;" title="Poll USB/Bluetooth Gamepad for XYZA Jogging">
            <input id="chk-gamepad" type="checkbox" style="width:auto;" /> Gamepad
          </label>
        </div>
        <div class="step-row">
          <button class="btn step-btn" data-step="0.1">0.1 mm</button>
          <button class="btn step-btn active" data-step="1">1 mm</button>
          <button class="btn step-btn" data-step="10">10 mm</button>
        </div>
        <div style="display:flex; gap:8px;">
          <button id="btn-probe-z" class="btn" style="flex:1;">Probe…</button>
          <button id="btn-resume-m6" class="btn" style="flex:1;">Resume M6</button>
          <button id="btn-sd-list" class="btn" title="Query grblHAL SD Card Files ($F)">SD ($F)</button>
        </div>

        <hr style="border-color:var(--border); width:100%; margin:2px 0;">
        <strong>Overrides</strong>
        <div class="ov-row">
          <span>Feed</span>
          <div style="display:flex; gap:4px; align-items:center;">
            <button class="btn" data-ov="feed-10">-10%</button>
            <button class="btn" data-ov="feed-reset"><span id="ov-feed" class="ov-val">100%</span></button>
            <button class="btn" data-ov="feed+10">+10%</button>
          </div>
        </div>
        <div class="ov-row">
          <span>Rapid</span>
          <div style="display:flex; gap:4px; align-items:center;">
            <button class="btn" data-ov="rapid-25">25%</button>
            <button class="btn" data-ov="rapid-50">50%</button>
            <button class="btn" data-ov="rapid-100"><span id="ov-rapid" class="ov-val">100%</span></button>
          </div>
        </div>
        <div class="ov-row">
          <span>Spindle</span>
          <div style="display:flex; gap:4px; align-items:center;">
            <button class="btn" data-ov="spindle-10">-10%</button>
            <button class="btn" data-ov="spindle-reset"><span id="ov-spindle" class="ov-val">100%</span></button>
            <button class="btn" data-ov="spindle+10">+10%</button>
          </div>
        </div>

        <hr style="border-color:var(--border); width:100%; margin:2px 0;">
        <strong>Spindle &amp; Coolant</strong>
        <div style="display:flex; gap:6px; align-items:center;">
          <input id="manual-rpm" type="number" step="500" min="0" value="12000" title="Spindle RPM" style="width:90px;" />
          <button id="btn-spindle-on" class="btn btn-icon" style="flex:1; justify-content:center;">M3 On</button>
          <button id="btn-spindle-off" class="btn btn-icon" style="flex:1; justify-content:center;">M5 Off</button>
        </div>
        <div style="display:flex; gap:6px;">
          <button id="btn-coolant-mist" class="btn btn-icon" style="flex:1; justify-content:center;">M7 Mist</button>
          <button id="btn-coolant-flood" class="btn btn-icon" style="flex:1; justify-content:center;">M8 Flood</button>
          <button id="btn-coolant-off" class="btn btn-icon" style="flex:1; justify-content:center;">M9 Off</button>
        </div>

        <hr style="border-color:var(--border); width:100%; margin:2px 0;">
        <div style="display:flex; justify-content:space-between; align-items:center;">
          <strong>Macros</strong>
          <button id="btn-macro-new" class="btn btn-icon">+ Macro</button>
        </div>
        <div id="macro-list" class="macro-grid"></div>
      </div>

      <strong data-modes="design sim run">Console</strong>
      <div id="console-log" class="console-log" data-modes="design sim run" style="flex:1; min-height:110px;"></div>
      <div data-modes="run" style="display:flex; gap:6px;">
        <input id="mdi-input" placeholder="MDI command (e.g. G0 X10 Y10, $X, $H)" spellcheck="false" />
        <button id="btn-mdi-send" class="btn btn-primary btn-icon">Send</button>
      </div>
    </div>
  </div>

  <!-- MACRO EDIT MODAL -->
  <div id="macro-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(480px,100%);">
      <div class="modal-header">
        <strong id="macro-modal-title">New Macro</strong>
        <button id="macro-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <label class="cfg-field">Name <input id="macro-name" placeholder="e.g. Park Back-Right" /></label>
        <label class="cfg-field">G-Code (supports {work_x}, {work_y}, {work_z}, {mpos_x}, {mpos_y}, {mpos_z})
          <textarea id="macro-gcode" rows="5" spellcheck="false" placeholder="G90 G0 Z15&#10;G90 G0 X0 Y0"></textarea>
        </label>
        <div id="macro-msg" style="font-size:12px; color:var(--text-muted);"></div>
      </div>
      <div class="modal-footer" style="justify-content:space-between;">
        <button id="btn-macro-del" class="btn btn-stop">Delete</button>
        <div style="display:flex; gap:8px;">
          <button id="btn-macro-cancel" class="btn">Cancel</button>
          <button id="btn-macro-save" class="btn btn-primary">Save Macro</button>
        </div>
      </div>
    </div>
  </div>

  <!-- GUIDED M6 TOOL CHANGE MODAL -->
  <div id="m6-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(480px,100%);">
      <div class="modal-header">
        <strong id="m6-modal-title">Tool Change Requested (M6)</strong>
        <button id="m6-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <div id="m6-modal-desc" style="font-size:13px;">Install the requested tool, then choose how to continue:</div>
        <div class="cfg-grid-2">
          <label class="cfg-field">Touch Plate (mm) <input id="m6-plate" type="number" step="0.1" value="12.7" /></label>
          <label class="cfg-field">Resume Spindle RPM <input id="m6-rpm" type="number" step="500" value="14000" /></label>
        </div>
        <div id="m6-modal-msg" style="font-size:12px; color:var(--text-muted);"></div>
      </div>
      <div class="modal-footer" style="justify-content:space-between;">
        <button id="btn-m6-abort" class="btn btn-stop">Abort (0x18)</button>
        <div style="display:flex; gap:8px;">
          <button id="btn-m6-rezero" class="btn btn-primary">Probe Z &amp; Resume</button>
          <button id="btn-m6-simple" class="btn btn-resume">Resume Now</button>
        </div>
      </div>
    </div>
  </div>

  <!-- EXPANDED PROBE MODAL -->
  <div id="probe-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(520px,100%);">
      <div class="modal-header">
        <div style="display:flex; align-items:center; gap:10px;">
          <strong>G38.2 Probing</strong>
          <span id="probe-continuity-pill" class="pin-badge">Probe: Open</span>
        </div>
        <button id="probe-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <div class="wiz-tabs">
          <button class="btn btn-icon probe-tab active" data-ptab="z">Z Touch Plate</button>
          <button class="btn btn-icon probe-tab" data-ptab="corner">XYZ Corner</button>
          <button class="btn btn-icon probe-tab" data-ptab="bore">Hole / Bore Center</button>
          <button class="btn btn-icon probe-tab" data-ptab="rotary">Rotary Center</button>
        </div>

        <div id="probe-pane-z" style="display:flex; flex-direction:column; gap:8px;">
          <div class="cfg-grid-3">
            <label class="cfg-field">Plate Z (mm) <input id="prb-z-plate" type="number" step="0.1" value="12.7" /></label>
            <label class="cfg-field">Max Travel (mm) <input id="prb-z-travel" type="number" step="5" value="30" /></label>
            <label class="cfg-field">Feed (mm/min) <input id="prb-z-feed" type="number" step="20" value="100" /></label>
          </div>
          <button id="btn-run-probe-z" class="btn btn-primary">Run Z Probe</button>
        </div>

        <div id="probe-pane-corner" style="display:none; flex-direction:column; gap:8px;">
          <div class="cfg-grid-2">
            <label class="cfg-field">Corner
              <select id="prb-c-corner">
                <option value="BL">Bottom-Left (BL)</option>
                <option value="TL">Top-Left (TL)</option>
                <option value="TR">Top-Right (TR)</option>
                <option value="BR">Bottom-Right (BR)</option>
              </select>
            </label>
            <label class="cfg-field">3D Probe / Bit Diam (mm) <input id="prb-c-diam" type="number" step="0.1" value="6.35" /></label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Plate XY (mm) <input id="prb-c-platexy" type="number" step="0.1" value="10.0" /></label>
            <label class="cfg-field">Plate Z (mm) <input id="prb-c-platez" type="number" step="0.1" value="12.7" /></label>
            <label class="cfg-field">Feed (mm/min) <input id="prb-c-feed" type="number" step="20" value="100" /></label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Step Over XY (mm) <input id="prb-c-step" type="number" step="1" value="15" /></label>
            <label class="cfg-field">Drop Z (mm) <input id="prb-c-drop" type="number" step="1" value="5" /></label>
            <label class="cfg-field">Max Travel (mm) <input id="prb-c-travel" type="number" step="5" value="25" /></label>
          </div>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
            <input id="prb-c-incz" type="checkbox" checked style="width:auto;" /> Probe Z first
          </label>
          <button id="btn-run-probe-corner" class="btn btn-primary">Run XYZ Corner Probe</button>
        </div>

        <div id="probe-pane-bore" style="display:none; flex-direction:column; gap:8px;">
          <div class="cfg-grid-3">
            <label class="cfg-field">Approx Diam (mm) <input id="prb-b-approx" type="number" step="1" value="25" /></label>
            <label class="cfg-field">Probe Diam (mm) <input id="prb-b-diam" type="number" step="0.1" value="6.35" /></label>
            <label class="cfg-field">Feed (mm/min) <input id="prb-b-feed" type="number" step="20" value="120" /></label>
          </div>
          <button id="btn-run-probe-bore" class="btn btn-primary">Find Bore Center &amp; Zero XY</button>
        </div>

        <div id="probe-pane-rotary" style="display:none; flex-direction:column; gap:8px;">
          <div class="cfg-grid-3">
            <label class="cfg-field">Stock Diam (mm) <input id="prb-r-diam" type="number" step="1" value="50" /></label>
            <label class="cfg-field">Probe Diam (mm) <input id="prb-r-probe" type="number" step="0.1" value="6.35" /></label>
            <label class="cfg-field">Drop Z (mm) <input id="prb-r-drop" type="number" step="1" value="10" /></label>
          </div>
          <button id="btn-run-probe-rotary" class="btn btn-primary">Probe Rotary Y Centerline</button>
        </div>

        <div id="probe-modal-msg" style="font-size:12px; color:var(--text-muted);"></div>
      </div>
      <div class="modal-footer">
        <button id="probe-modal-done" class="btn">Close</button>
      </div>
    </div>
  </div>

  <!-- SETTINGS MODAL (General, Machines, Tools) -->
  <div id="settings-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(860px,94vw);">
      <div class="modal-header">
        <strong>Settings</strong>
        <button id="settings-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <div class="settings-layout">
          <div class="settings-nav">
            <button class="settings-nav-btn active" data-stab="general">General</button>
            <button class="settings-nav-btn" data-stab="machines">Machines</button>
            <button class="settings-nav-btn" data-stab="tools">Tools</button>
          </div>
          <div id="settings-pane-general" class="settings-pane">
            <div class="ui-section">
              <span class="ui-section-title">Appearance</span>
              <div style="display:flex; justify-content:space-between; align-items:center;">
                <span style="font-size:13px;">Color Theme</span>
                <button id="btn-theme" class="btn btn-icon" title="Toggle Dark/Light Theme">☀ Light</button>
              </div>
            </div>
            <div class="ui-section">
              <span class="ui-section-title">Remote &amp; Companion</span>
              <div style="display:flex; justify-content:space-between; align-items:center;">
                <span style="font-size:13px;">Mobile Remote &amp; Stream Deck Pairing</span>
                <button id="btn-remote-qr" class="btn btn-icon">📱 Open Pairing</button>
              </div>
            </div>
            <div class="ui-section">
              <span class="ui-section-title">Software Updates</span>
              <div style="display:flex; justify-content:space-between; align-items:center;">
                <span style="font-size:13px;">Check GitHub Releases for OTA Updates</span>
                <button id="btn-update" class="btn btn-icon">↻ Check for Updates</button>
              </div>
            </div>
          </div>
          <div id="settings-pane-machines" class="settings-pane" style="display:none;">
            <div style="display:flex; justify-content:space-between; align-items:center;">
              <strong>Machine Profiles</strong>
              <button id="cfg-machine-new" class="btn btn-primary btn-icon">+ New Machine</button>
            </div>
            <div id="cfg-machine-list" class="cfg-list"></div>
          </div>
          <div id="settings-pane-tools" class="settings-pane" style="display:none;">
            <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
              <strong>Tool Library</strong>
              <div style="display:flex; gap:6px; align-items:center;">
                <select id="cfg-tool-filter" style="width:auto; padding:4px 26px 4px 8px; font-size:12px;">
                  <option value="all">All Types</option>
                  <option value="flat">Flat Endmills</option>
                  <option value="ball">Ball Nose</option>
                  <option value="vbit">V-Bits</option>
                  <option value="surfacing">Surfacing</option>
                  <option value="drill">Drills</option>
                </select>
                <button id="cfg-tool-new" class="btn btn-primary btn-icon">+ New Tool</button>
              </div>
            </div>
            <div id="cfg-tool-list" class="cfg-list"></div>
          </div>
        </div>
      </div>
      <div class="modal-footer">
        <button id="settings-modal-done" class="btn">Close</button>
      </div>
    </div>
  </div>

  <!-- REMOTE / STREAM DECK PAIRING MODAL -->
  <div id="remote-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(500px,100%);">
      <div class="modal-header">
        <strong>Mobile Remote &amp; Stream Deck Pairing</strong>
        <button id="remote-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <div style="font-size:12px; color:var(--text-muted);">
          Open this URL on a phone, tablet, or secondary browser on the same network to control the machine remotely:
        </div>
        <div id="remote-url-box" style="padding:10px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border); font-family:monospace; font-size:13px; word-break:break-all;">Loading...</div>
        <div id="remote-qr-svg" style="display:flex; justify-content:center; padding:8px; background:#fff; border-radius:6px; align-self:center;"></div>
        <div style="font-size:12px; color:var(--text-secondary);">
          <strong>Stream Deck / Companion HTTP Endpoint:</strong><br/>
          <code>POST /api/remote/action</code> with <code>{"action":"hold|resume|stop|home|unlock|zero-all|jog-x+|..."}</code>
        </div>
      </div>
      <div class="modal-footer">
        <button id="remote-modal-done" class="btn">Close</button>
      </div>
    </div>
  </div>

  <!-- MACHINE EDIT MODAL -->
  <div id="machine-modal" class="modal-backdrop">
    <div class="modal-card">
      <div class="modal-header">
        <strong id="machine-modal-title">Edit Machine Profile</strong>
        <div style="display:flex; gap:6px;">
          <button id="m-tab-profile" class="btn btn-icon btn-primary">Profile</button>
          <button id="m-tab-grbl" class="btn btn-icon">GRBL Settings ($$)</button>
          <button id="machine-modal-close" class="btn btn-icon">✕</button>
        </div>
      </div>
      <div class="modal-body">
        <div id="m-pane-profile" style="display:flex; flex-direction:column; gap:10px;">
          <div class="cfg-grid-2">
            <label class="cfg-field">Name <input id="cfg-m-name" /></label>
            <label class="cfg-field">Connection
              <select id="cfg-m-conn">
                <option value="serial">USB Serial</option>
                <option value="tcp">Network (TCP / grblHAL)</option>
              </select>
            </label>
          </div>
          <div style="display:grid; grid-template-columns: 1fr 110px auto; gap:8px; align-items:end;">
            <label class="cfg-field"><span id="cfg-m-target-label">USB Serial Port</span>
              <div id="cfg-m-serial-wrap" style="display:flex; gap:6px; align-items:center;">
                <select id="cfg-m-serial-port" style="flex:1;"></select>
                <button id="cfg-m-refresh-ports" class="btn btn-icon" type="button" title="Refresh USB Serial Ports">↻</button>
              </div>
              <input id="cfg-m-target" placeholder="/dev/ttyUSB0 or 127.0.0.1:2323" />
            </label>
            <label id="cfg-m-baud-wrap" class="cfg-field">Baud Rate <input id="cfg-m-baud" type="number" value="115200" /></label>
            <button id="cfg-m-test-conn" class="btn btn-icon" type="button" style="height:33px;">Test Connection</button>
          </div>
          <div class="cfg-grid-2">
            <label class="cfg-field">Tool Head
              <select id="cfg-m-head">
                <option value="spindle">Spindle</option>
                <option value="laser">Laser</option>
                <option value="plasma">Plasma</option>
              </select>
            </label>
            <label class="cfg-field">Axes Count <input id="cfg-m-axes" type="number" min="3" max="6" value="3" /></label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Safe Z (mm) <input id="cfg-m-safez" type="number" step="1" /></label>
            <label class="cfg-field">Max Feed (mm/min) <input id="cfg-m-maxfeed" type="number" step="100" /></label>
            <label class="cfg-field">Probe Plate (mm) <input id="cfg-m-probe" type="number" step="0.1" /></label>
          </div>
          <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
            <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
              <input id="cfg-m-limits-en" type="checkbox" style="width:auto;" checked /> Enable Soft-Limit Envelope
            </label>
            <button id="cfg-m-detect-limits" class="btn btn-icon" title="Home ($H) and measure limit switches">Auto-Detect Limits</button>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Min X (mm) <input id="cfg-m-minx" type="number" step="1" /></label>
            <label class="cfg-field">Min Y (mm) <input id="cfg-m-miny" type="number" step="1" /></label>
            <label class="cfg-field">Min Z (mm) <input id="cfg-m-minz" type="number" step="1" /></label>
          </div>
          <div class="cfg-grid-3">
            <label class="cfg-field">Max X (mm) <input id="cfg-m-maxx" type="number" step="1" /></label>
            <label class="cfg-field">Max Y (mm) <input id="cfg-m-maxy" type="number" step="1" /></label>
            <label class="cfg-field">Max Z (mm) <input id="cfg-m-maxz" type="number" step="1" /></label>
          </div>
        </div>

        <div id="m-pane-grbl" style="display:none; flex-direction:column; gap:10px;">
          <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
            <button id="cfg-grbl-read" class="btn btn-primary btn-icon">Read ($$)</button>
            <button id="cfg-grbl-write" class="btn btn-resume btn-icon">Write Changed</button>
            <button id="cfg-grbl-import-limits" class="btn btn-icon">Import $130–$132</button>
            <button id="cfg-grbl-backup" class="btn btn-icon">Export Backup</button>
            <button id="cfg-grbl-restore" class="btn btn-icon">Import Backup</button>
            <input id="cfg-grbl-restore-file" type="file" accept=".grbl,.txt,.nc,.json" style="display:none;" />
          </div>
          <div id="cfg-grbl-msg" style="font-size:12px; color:var(--text-muted);">
            Connect to a machine in Run / Control to read and update GRBL EEPROM settings.
          </div>
          <div style="flex:1; min-height:290px; max-height:330px; overflow-y:auto; border:1px solid var(--border); border-radius:6px;">
            <table class="grbl-table">
              <thead>
                <tr><th>$</th><th>Setting</th><th>Unit</th><th>Value</th></tr>
              </thead>
              <tbody id="cfg-grbl-tbody"></tbody>
            </table>
          </div>
        </div>
        <div id="cfg-machine-msg" style="font-size:12px; color:var(--text-muted);"></div>
      </div>
      <div class="modal-footer" style="justify-content:space-between;">
        <button id="cfg-machine-del" class="btn btn-stop">Delete</button>
        <div style="display:flex; gap:8px;">
          <button id="cfg-machine-cancel" class="btn">Cancel</button>
          <button id="cfg-machine-save" class="btn btn-primary">Save Machine</button>
        </div>
      </div>
    </div>
  </div>

  <!-- TOOL EDIT MODAL -->
  <div id="tool-modal" class="modal-backdrop">
    <div class="modal-card">
      <div class="modal-header">
        <strong id="tool-modal-title">Edit Tool</strong>
        <button id="tool-modal-close" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body">
        <div class="cfg-grid-2">
          <label class="cfg-field">Name <input id="cfg-t-name" /></label>
          <label class="cfg-field">Type
            <select id="cfg-t-type">
              <option value="flat">Flat Endmill</option>
              <option value="ball">Ball Nose</option>
              <option value="vbit">V-Bit</option>
              <option value="surfacing">Surfacing</option>
              <option value="drill">Drill</option>
            </select>
          </label>
        </div>
        <div class="cfg-grid-3">
          <label class="cfg-field">Tool # <input id="cfg-t-num" type="number" min="1" /></label>
          <label class="cfg-field">Diameter (mm) <input id="cfg-t-diam" type="number" step="0.1" /></label>
          <label class="cfg-field">Flute Len (mm) <input id="cfg-t-flute" type="number" step="0.5" /></label>
        </div>
        <div class="cfg-grid-3">
          <label class="cfg-field">Angle (deg) <input id="cfg-t-angle" type="number" step="1" /></label>
          <label class="cfg-field">Flutes <input id="cfg-t-flutes" type="number" min="1" /></label>
          <label class="cfg-field">Material <input id="cfg-t-material" placeholder="Carbide" /></label>
        </div>
        <div class="cfg-grid-2">
          <label class="cfg-field">Stepdown (mm) <input id="cfg-t-stepdown" type="number" step="0.25" /></label>
          <label class="cfg-field">Stepover (%) <input id="cfg-t-stepover" type="number" step="5" /></label>
        </div>
        <div class="cfg-grid-3">
          <label class="cfg-field">Feed (mm/min) <input id="cfg-t-feed" type="number" step="50" /></label>
          <label class="cfg-field">Plunge (mm/min) <input id="cfg-t-plunge" type="number" step="25" /></label>
          <label class="cfg-field">Spindle RPM <input id="cfg-t-rpm" type="number" step="500" /></label>
        </div>
        <label class="cfg-field">Notes <input id="cfg-t-notes" /></label>
        <div id="cfg-tool-msg" style="font-size:12px; color:var(--text-muted);"></div>
      </div>
      <div class="modal-footer" style="justify-content:space-between;">
        <button id="cfg-tool-del" class="btn btn-stop">Delete</button>
        <div style="display:flex; gap:8px;">
          <button id="cfg-tool-cancel" class="btn">Cancel</button>
          <button id="cfg-tool-save" class="btn btn-primary">Save Tool</button>
        </div>
      </div>
    </div>
  </div>
  <div id="unsaved-close-modal" class="modal-backdrop">
    <div class="modal-card" style="width:min(460px,100%);">
      <div class="modal-header">
        <strong>Unsaved Projects</strong>
        <button id="unsaved-close-x" class="btn btn-icon">✕</button>
      </div>
      <div class="modal-body" style="min-height:auto;">
        <div style="font-size:13px; color:var(--text-secondary);">
          The following project(s) have unsaved changes:
        </div>
        <ul id="unsaved-close-list" style="margin:0; padding-left:18px; font-size:13px; color:var(--text-primary); display:flex; flex-direction:column; gap:4px;"></ul>
        <div style="display:flex; gap:8px; justify-content:flex-end; flex-wrap:wrap; margin-top:6px;">
          <button id="btn-close-cancel" class="btn">Cancel</button>
          <button id="btn-close-discard" class="btn btn-stop">Close Without Saving</button>
          <button id="btn-close-save-all" class="btn btn-primary">Save All &amp; Close</button>
        </div>
      </div>
    </div>
  </div>
  <div id="busy-overlay" class="busy-overlay" role="status" aria-live="assertive">
    <div class="busy-card">
      <div class="busy-spinner"></div>
      <span id="busy-message">Working…</span>
    </div>
  </div>
  <div id="toast-container" class="toast-container" aria-live="polite"></div>
`;

const designViewport = new Viewport3D(document.getElementById('design-viewport')!);
const simViewport = new Viewport3D(document.getElementById('sim-viewport')!);
const runViewport = new Viewport3D(document.getElementById('run-viewport')!);
const toolsViewport = new Viewport3D(document.getElementById('tools-viewport')!);
const consoleEl = document.getElementById('console-log')!;
const workspaceEl = document.getElementById('workspace')!;
let jogStep = 1;
let designInUse = false;
let simInUse = false;
let runInUse = false;
let currentMachineStatus = 'Disconnected';
let waitingToolChange = false;
let wantAutoReconnect = false;
let reconnectInFlight = false;
let runTotalLines = 0;
let runStreamedLines = 0;
let getActiveProjectDirty = (): boolean => false;

function updateControlStates(): void {
  const designGcode = (document.getElementById('design-gcode') as HTMLTextAreaElement).value.length > 0;
  const simGcode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value.length > 0;
  const runGcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.length > 0;

  // Design / CAM
  const kind = activeProject()?.sourceKind ?? 'none';
  const checkedLayers = document.querySelectorAll('.cam-layer-chk:checked').length;
  const canGenerate =
    (kind === 'vector' && importedShapes.length > 0 && checkedLayers > 0) ||
    (kind === 'raster' && rasterBase64.length > 0) ||
    kind === 'mesh';
  setDisabled('btn-design-generate', !canGenerate);
  setDisabled('btn-save-gcode', !designGcode);
  setDisabled('btn-design-to-sim', !designGcode);
  setDisabled('btn-design-to-run', !designGcode || currentMachineStatus === 'Run' || currentMachineStatus === 'Hold');
  const dirty = getActiveProjectDirty();
  setDisabled('btn-proj-quick-save', !dirty);
  setDisabled('btn-proj-discard', !dirty);
  setDisabled('fm-discard', !dirty);

  // Simulate
  const simPlaying = simViewport.isPlaybackActive();
  const simPaused = !simPlaying && simViewport.hasTimeline() && simViewport.getElapsedSec() > 0 && simViewport.getElapsedSec() < simViewport.getTotalDurationSec();
  setDisabled('btn-simulate', !simGcode);
  setDisabled('btn-sim-pause', !simPlaying && !simPaused);
  setDisabled('btn-sim-rew', !simGcode);
  setDisabled('btn-sim-ff', !simGcode);
  setDisabled('sim-speed', !simGcode);
  setDisabled('btn-recover', !simGcode);
  setDisabled('btn-sim-to-run', !simGcode || currentMachineStatus === 'Run' || currentMachineStatus === 'Hold');

  // Run / Control
  const connected = currentMachineStatus !== 'Disconnected';
  const running = currentMachineStatus === 'Run';
  const held = currentMachineStatus === 'Hold';
  const hasTarget = Boolean(activeProfile?.target?.trim());
  setDisabled('btn-connect', connected || !hasTarget);
  setDisabled('btn-disconnect', !connected);
  setDisabled('profile-select', connected);

  setDisabled('btn-stream', currentMachineStatus !== 'Idle' || !runGcode);
  setDisabled('btn-load-gcode-run', running || held);
  setDisabled('btn-clear-run', running || held || !runGcode);
  setDisabled('btn-hold', !running);
  setDisabled('btn-resume', !held);
  setDisabled('btn-stop', !connected);
  setDisabled('btn-poll', !connected);
  setDisabled('btn-go-xy-zero', !connected || running || held);
  setDisabled('btn-probe-z', !connected || running || held);
  setDisabled('btn-sd-list', !connected || running || held);
  document.querySelectorAll<HTMLButtonElement>('[data-jog-a]').forEach((btn) => {
    btn.disabled = !connected || running || held;
  });
  setDisabled('btn-trace-outline', !connected || running || held || !runGcode);
  setDisabled('btn-hm-scan', !connected || running || held);
  setDisabled('btn-hm-from-gcode', !runGcode);
  setDisabled('btn-hm-apply', !runGcode || !hasHeightMap);
  setDisabled('btn-hm-save', !hasHeightMap);
  setDisabled('btn-hm-clear', !hasHeightMap);
  setDisabled('btn-tile-run', !runGcode);
  setDisabled('btn-backlash-apply', !runGcode);
  setDisabled('btn-wiz-cal-jog', !connected || running || held);
  setDisabled('btn-wiz-cal-read', !connected || running || held);
  setDisabled('btn-wiz-cal-apply', !connected || running || held);
  setDisabled('btn-resume-m6', !connected || !waitingToolChange);
  const resumeM6Btn = document.getElementById('btn-resume-m6');
  if (resumeM6Btn) resumeM6Btn.classList.toggle('btn-resume', connected && waitingToolChange);
  document.querySelectorAll<HTMLButtonElement>('.jog-grid [data-jog]').forEach((btn) => {
    btn.disabled = !connected || running || held;
  });
  setDisabled('wcs-select', !connected || running || held);
  setDisabled('btn-zero-all', !connected || running || held);
  document.querySelectorAll<HTMLButtonElement>('[data-zero-axis]').forEach((btn) => {
    btn.disabled = !connected || running || held;
  });
  document.querySelectorAll<HTMLButtonElement>('[data-ov]').forEach((btn) => {
    btn.disabled = !connected;
  });
  setDisabled('btn-spindle-on', !connected || running);
  setDisabled('btn-spindle-off', !connected);
  setDisabled('btn-coolant-mist', !connected);
  setDisabled('btn-coolant-flood', !connected);
  setDisabled('btn-coolant-off', !connected);
  setDisabled('mdi-input', !connected || running);
  setDisabled('btn-mdi-send', !connected || running);
  document.querySelectorAll<HTMLButtonElement>('.macro-run-btn').forEach((btn) => {
    btn.disabled = !connected || running || held;
  });

  // Topbar OTA guard
  setDisabled('btn-update', connected);

  // GRBL $$ settings & modal delete guards
  setDisabled('cfg-grbl-read', !connected);
  setDisabled('cfg-grbl-write', !connected || loadedGrblSettings.length === 0);
  setDisabled('cfg-grbl-import-limits', loadedGrblSettings.length === 0);
  setDisabled('cfg-grbl-backup', loadedGrblSettings.length === 0);
  setDisabled('cfg-m-detect-limits', !connected || running || held);
  setDisabled('cfg-machine-del', !editingMachineId || loadedProfiles.length <= 1);
  setDisabled('cfg-tool-del', !editingToolId);

  const topDot = document.getElementById('topbar-machine-dot');
  const topState = document.getElementById('topbar-machine-state');
  if (topDot && topState) {
    topDot.className = 'status-dot';
    if (currentMachineStatus === 'Alarm') topDot.classList.add('alarm');
    else if (currentMachineStatus === 'Run' || currentMachineStatus === 'Hold') topDot.classList.add('running');
    else if (currentMachineStatus !== 'Disconnected') topDot.classList.add('connected');
    topState.textContent = `(${currentMachineStatus})`;
  }
}

function setMode(mode: 'design' | 'sim' | 'run' | 'tools' | 'config'): void {
  workspaceEl.setAttribute('data-mode', mode);
  if ((mode === 'design' || mode === 'sim') && typeof projects !== 'undefined') {
    const p = activeProject();
    if (p) p.viewMode = mode;
  }
  const topbarMode = mode === 'sim' ? 'design' : mode;
  document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.mode === topbarMode);
  });
  document.querySelectorAll<HTMLElement>('[data-modes]').forEach((el) => {
    const allowed = (el.dataset.modes || '').split(/\s+/);
    el.classList.toggle('hidden-in-mode', !allowed.includes(mode));
  });
  if (mode === 'design') designViewport.requestRender();
  else if (mode === 'sim') simViewport.requestRender();
  else if (mode === 'run') runViewport.requestRender();
  else if (mode === 'tools') toolsViewport.requestRender();
  updateControlStates();
}

document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const m = (btn.dataset.mode as 'design' | 'sim' | 'run' | 'tools' | 'config') || 'design';
    if (m === 'design') {
      setMode(activeProject()?.viewMode || 'design');
      return;
    }
    setMode(m);
  });
});

type ToastKind = 'error' | 'warn' | 'success' | 'info';

function notify(msg: string, kind: ToastKind = 'info'): void {
  const container = document.getElementById('toast-container');
  if (!container) return;
  const toast = document.createElement('div');
  toast.className = `toast toast-${kind}`;
  const iconMap: Record<ToastKind, string> = {
    error: '⛔',
    warn: '⚠',
    success: '✓',
    info: 'ℹ',
  };
  const icon = document.createElement('span');
  icon.className = 'toast-icon';
  icon.textContent = iconMap[kind];

  const text = document.createElement('span');
  text.className = 'toast-msg';
  text.textContent = msg;

  const closeBtn = document.createElement('button');
  closeBtn.className = 'toast-close';
  const requiresAck = kind === 'error' || kind === 'warn';
  closeBtn.textContent = requiresAck ? 'OK' : '×';
  closeBtn.title = requiresAck ? 'Acknowledge and dismiss' : 'Dismiss';
  const dismiss = () => toast.remove();
  closeBtn.addEventListener('click', dismiss);

  toast.append(icon, text, closeBtn);
  container.appendChild(toast);

  if (!requiresAck) {
    setTimeout(dismiss, 4000);
  }

  while (container.children.length > 8) {
    container.firstElementChild?.remove();
  }
}

function log(msg: string): void {
  consoleEl.textContent += `${msg}\n`;
  consoleEl.scrollTop = consoleEl.scrollHeight;

  const trimmed = msg.trim();
  if (!trimmed || trimmed.startsWith('[console]')) return;
  const low = trimmed.toLowerCase();
  if (
    low.includes('error') ||
    low.includes('failed') ||
    low.includes('alarm') ||
    low.includes('cannot ') ||
    low.includes('unsupported') ||
    low.includes('invalid')
  ) {
    notify(trimmed, 'error');
  } else if (trimmed.startsWith('⚠') || low.includes('warning')) {
    notify(trimmed.replace(/^⚠\s*/, ''), 'warn');
  }
}

let lastGouges = 0;
let simDirty = true;

document.getElementById('design-gcode')!.addEventListener('input', () => {
  designInUse = true;
  updateControlStates();
});

document.getElementById('sim-gcode')!.addEventListener('input', () => {
  simDirty = true;
  simInUse = true;
  updateControlStates();
});

document.getElementById('run-gcode')!.addEventListener('input', () => {
  runInUse = true;
  updateControlStates();
});

document.getElementById('cam-layers')!.addEventListener('change', updateControlStates);

function getSimSpeedPct(): number {
  return parseFloat((document.getElementById('sim-speed') as HTMLSelectElement).value) || 100;
}

const svgPlay = '<svg viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg>';
const svgStop = '<svg viewBox="0 0 24 24"><path d="M6 6h12v12H6z"/></svg>';
const svgPause = '<svg viewBox="0 0 24 24"><path d="M6 19h4V5H6v14zm8-14v14h4V5h-4z"/></svg>';
const svgResume = '<svg viewBox="0 0 24 24"><path d="M6 18l8.5-6L6 6v12zM16 6v12h2V6h-2z"/></svg>';

let lastTapeUiKey = '';

simViewport.onPlaybackProgress = (elapsedSec, totalSec, playing, direction, fastForward) => {
  const el = document.getElementById('sim-summary')!;
  const paused = !playing && elapsedSec > 0 && elapsedSec < totalSec;
  const active = playing || paused;
  const uiKey = `${active ? 1 : 0}:${paused ? 1 : 0}:${direction}:${fastForward ? 1 : 0}`;

  if (uiKey !== lastTapeUiKey) {
    lastTapeUiKey = uiKey;
    const playStopBtn = document.getElementById('btn-simulate') as HTMLButtonElement | null;
    const pauseBtn = document.getElementById('btn-sim-pause') as HTMLButtonElement | null;
    const rewBtn = document.getElementById('btn-sim-rew') as HTMLButtonElement | null;
    const ffBtn = document.getElementById('btn-sim-ff') as HTMLButtonElement | null;

    if (playStopBtn) {
      playStopBtn.innerHTML = active ? svgStop : svgPlay;
      playStopBtn.title = active ? 'Stop & Rewind to Start' : 'Play Simulation';
      playStopBtn.classList.toggle('btn-stop', active);
      playStopBtn.classList.toggle('btn-resume', !active);
    }
    if (pauseBtn) {
      pauseBtn.innerHTML = paused ? svgResume : svgPause;
      pauseBtn.title = paused ? 'Resume Simulation' : 'Pause Simulation';
      pauseBtn.classList.toggle('btn-resume', paused);
      pauseBtn.classList.toggle('btn-hold', !paused);
    }
    if (rewBtn) rewBtn.classList.toggle('active', direction === -1);
    if (ffBtn) ffBtn.classList.toggle('active', fastForward);
    updateControlStates();
  }

  const tags: string[] = [];
  if (direction === -1) tags.push('REV');
  if (fastForward) tags.push('2x');
  const tagStr = tags.length > 0 ? ` [${tags.join(' ')}]` : '';

  el.textContent = playing
    ? `Sim${tagStr}: ${formatDuration(elapsedSec)} / ${formatDuration(totalSec)} | Gouges: ${lastGouges}`
    : paused
      ? `Paused${tagStr}: ${formatDuration(elapsedSec)} / ${formatDuration(totalSec)} | Gouges: ${lastGouges}`
      : `Est: ${formatDuration(totalSec)} | Gouges: ${lastGouges}`;
};

document.getElementById('sim-speed')!.addEventListener('change', () => {
  simViewport.setPlaybackSpeed(getSimSpeedPct());
});

document.getElementById('btn-sim-pause')!.addEventListener('click', () => {
  if (simViewport.isPlaybackActive()) {
    simViewport.pausePlayback();
  } else if (!simDirty && simViewport.hasTimeline() && simViewport.getElapsedSec() > 0 && simViewport.getElapsedSec() < simViewport.getTotalDurationSec()) {
    simViewport.resumePlayback(getSimSpeedPct());
  } else {
    parseAndSimulate(true);
  }
});

document.getElementById('btn-sim-rew')!.addEventListener('click', () => {
  simViewport.toggleReverse(getSimSpeedPct());
});

document.getElementById('btn-sim-ff')!.addEventListener('click', () => {
  simViewport.toggleFastForward();
});

function getActiveStock(): { widthX: number; depthY: number; heightZ: number; resolutionMm: number } {
  const st = activeProject()?.stock;
  const widthX = Math.max(10, st?.widthX ?? 200);
  const depthY = Math.max(10, st?.depthY ?? 200);
  const heightZ = Math.max(1, st?.thicknessZ ?? 15);
  return {
    widthX,
    depthY,
    heightZ,
    resolutionMm: Math.max(0.15, Math.max(widthX, depthY) / 900),
  };
}

function getActiveSimTool(): { type: string; diameterMm: number; angleDeg?: number; fluteLengthMm?: number } {
  const kind = activeProject()?.sourceKind ?? 'vector';
  if (kind === 'mesh') {
    const cType = (document.getElementById('mesh-cutter-type') as HTMLSelectElement | null)?.value || 'spherical';
    const r = valNum('mesh-radius', 3);
    return { type: cType === 'spherical' ? 'ball' : 'flat', diameterMm: r * 2 };
  }
  const selId = kind === 'raster' ? rasterToolSelect?.value : camToolSelect?.value;
  const t = loadedTools.find((x) => x.id === selId);
  if (t) {
    return { type: t.type, diameterMm: t.diameterMm, angleDeg: t.angleDeg, fluteLengthMm: t.fluteLengthMm };
  }
  return { type: 'flat', diameterMm: 6.35 };
}

function applyDesignSimulation(sim: SimResult | null, badge: string): void {
  const summary = sim
    ? `Est: ${formatDuration(sim.totalDurationSec ?? 0)} | Gouges: ${sim.gougeWarnings?.length ?? 0}`
    : 'Ready';
  if (sim) {
    designViewport.renderSimulation(sim, getActiveSimTool());
  } else {
    designViewport.clear();
  }
  document.getElementById('design-summary')!.textContent = summary;
  document.getElementById('design-bounds-badge')!.textContent = badge;
  const p = activeProject();
  if (p) {
    p.designSim = sim;
    p.designSummary = summary;
    p.designBoundsBadge = badge;
  }
}

async function parseAndSimulate(play = false): Promise<void> {
  const gcode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value;
  if (!gcode.trim()) {
    simViewport.clear();
    const summary = 'Ready';
    const badge = 'No G-code loaded';
    const preflight = 'Run Parse & Simulate to inspect bounds and gouge checks.';
    document.getElementById('sim-summary')!.textContent = summary;
    document.getElementById('sim-bounds-badge')!.textContent = badge;
    document.getElementById('sim-preflight')!.textContent = preflight;
    const p = activeProject();
    if (p) {
      p.simSim = null;
      p.simSummary = summary;
      p.simBoundsBadge = badge;
      p.simPreflight = preflight;
    }
    return;
  }
  try {
    const tool = getActiveSimTool();
    const data = await postJSON('/api/gcode/parse', {
      gcode,
      stock: getActiveStock(),
      toolRadiusMm: tool.diameterMm * 0.5,
      tool,
      limits: activeProfile?.limits,
    });
    const sim: SimResult = data.simulation;
    simViewport.renderSimulation(sim, tool);
    simDirty = false;
    lastGouges = sim.gougeWarnings?.length ?? 0;
    const breakage = sim.breakageWarnings?.length ?? 0;
    const summary = `Est: ${formatDuration(sim.totalDurationSec)} | Gouges: ${lastGouges} | Breakage Risks: ${breakage}`;
    const badge = data.boundsOk
      ? breakage > 0
        ? `⚠ ${breakage} Breakage Risk(s)`
        : 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
    document.getElementById('sim-summary')!.textContent = summary;
    document.getElementById('sim-bounds-badge')!.textContent = badge;
    let preflight = `${summary} | ${data.boundsOk ? 'Soft-limit bounds OK' : data.boundsError}`;
    if (breakage > 0 && sim.breakageWarnings) {
      preflight += `\n⚠ ${sim.breakageWarnings[0].message}`;
      notify(sim.breakageWarnings[0].message, 'warn');
    }
    document.getElementById('sim-preflight')!.textContent = preflight;
    const p = activeProject();
    if (p) {
      p.simSim = sim;
      p.simSummary = summary;
      p.simBoundsBadge = badge;
      p.simPreflight = preflight;
    }
    if (play) {
      simViewport.startPlayback(getSimSpeedPct());
    }
  } catch (err) {
    log(`Simulate error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-simulate')!.addEventListener('click', () => {
  const active =
    simViewport.isPlaybackActive() ||
    (simViewport.hasTimeline() && simViewport.getElapsedSec() > 0 && simViewport.getElapsedSec() < simViewport.getTotalDurationSec());
  if (active) {
    simViewport.stopPlayback();
    return;
  }
  parseAndSimulate(true);
});

document.getElementById('btn-hold')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '!' }).catch((e) => log(e.message))
);
document.getElementById('btn-resume')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '~' }).catch((e) => log(e.message))
);
document.getElementById('btn-stop')!.addEventListener('click', async () => {
  try {
    await postJSON('/api/machine/realtime', { sessionId, cmd: 'reset' });
    waitingToolChange = false;
    updateControlStates();
  } catch (e) {
    log((e as Error).message);
  }
});
document.getElementById('btn-poll')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '?' }).catch((e) => log(e.message))
);

function setMachineStatusUI(status: string): void {
  currentMachineStatus = status;
  const stEl = document.getElementById('machine-status')!;
  stEl.textContent = status;
  stEl.className = `status-${status}`;
  updateControlStates();
}

document.getElementById('btn-connect')!.addEventListener('click', async () => {
  if (!activeProfile) return;
  const kind = activeProfile.connectionKind || 'serial';
  const target = activeProfile.target;
  const baudRate = activeProfile.baudRate || 115200;
  try {
    const res = await postJSON('/api/machine/connect', {
      sessionId,
      profileId: activeProfile.id,
      kind,
      target,
      baudRate,
    });
    setMachineStatusUI(res.state?.status || 'Idle');
    wantAutoReconnect = true;
    log(`Connected to ${activeProfile.name} (${kind}: ${target})`);
  } catch (err) {
    log(`Connect failed: ${(err as Error).message}`);
  }
});

document.getElementById('btn-disconnect')!.addEventListener('click', async () => {
  wantAutoReconnect = false;
  await postJSON('/api/machine/disconnect', {});
  setMachineStatusUI('Disconnected');
  log('Disconnected');
});

document.getElementById('btn-go-xy-zero')!.addEventListener('click', () =>
  postJSON('/api/machine/go-xy-zero', { sessionId, safeZ: 15 }).catch((e) => log(e.message))
);

const probeModal = document.getElementById('probe-modal')!;
document.getElementById('btn-probe-z')!.addEventListener('click', () => {
  const plateZ = activeProfile?.probePlateThickness ?? 12.7;
  setVal('prb-z-plate', plateZ);
  setVal('prb-c-platez', plateZ);
  document.getElementById('probe-modal-msg')!.textContent = '';
  probeModal.classList.add('open');
});
['probe-modal-close', 'probe-modal-done'].forEach((id) =>
  document.getElementById(id)!.addEventListener('click', () => probeModal.classList.remove('open'))
);
document.querySelectorAll<HTMLButtonElement>('.probe-tab').forEach((btn) => {
  btn.addEventListener('click', () => {
    const tab = btn.dataset.ptab!;
    document.querySelectorAll('.probe-tab').forEach((b) => b.classList.toggle('active', b === btn));
    ['z', 'corner', 'bore', 'rotary'].forEach((p) => {
      document.getElementById(`probe-pane-${p}`)!.style.display = p === tab ? 'flex' : 'none';
    });
  });
});

document.getElementById('btn-run-probe-z')!.addEventListener('click', async () => {
  const msg = document.getElementById('probe-modal-msg')!;
  msg.textContent = 'Probing Z...';
  try {
    const res = await postJSON('/api/machine/probe-z', {
      sessionId,
      config: {
        maxTravelMm: valNum('prb-z-travel', 30),
        feedMmPerMin: valNum('prb-z-feed', 100),
        plateThickness: valNum('prb-z-plate', 12.7),
        retractMm: 5,
      },
    });
    msg.textContent = `Z probed at ${res.probed.z.toFixed(3)}mm and G54 Z zeroed.`;
    log(`Probed Z at ${res.probed.z.toFixed(3)}mm`);
  } catch (err) {
    msg.textContent = `Probe error: ${(err as Error).message}`;
    log(msg.textContent);
  }
});

document.getElementById('btn-run-probe-corner')!.addEventListener('click', async () => {
  const msg = document.getElementById('probe-modal-msg')!;
  msg.textContent = 'Probing XYZ corner...';
  try {
    const res = await postJSON('/api/machine/probe-corner', {
      sessionId,
      config: {
        corner: (document.getElementById('prb-c-corner') as HTMLSelectElement).value,
        probeDiameterMm: valNum('prb-c-diam', 6.35),
        plateThicknessXy: valNum('prb-c-platexy', 10),
        plateThicknessZ: valNum('prb-c-platez', 12.7),
        stepOverXy: valNum('prb-c-step', 15),
        dropZ: valNum('prb-c-drop', 5),
        maxTravelMm: valNum('prb-c-travel', 25),
        feedMmPerMin: valNum('prb-c-feed', 100),
        retractMm: 5,
        includeZ: (document.getElementById('prb-c-incz') as HTMLInputElement).checked,
      },
    });
    msg.textContent = `Corner probed (X:${res.probed.x.toFixed(2)}, Y:${res.probed.y.toFixed(2)}, Z:${res.probed.z.toFixed(2)}). G54 zeroed.`;
    log(msg.textContent);
  } catch (err) {
    msg.textContent = `Corner probe error: ${(err as Error).message}`;
    log(msg.textContent);
  }
});

document.getElementById('btn-run-probe-bore')!.addEventListener('click', async () => {
  const msg = document.getElementById('probe-modal-msg')!;
  msg.textContent = 'Finding bore center...';
  try {
    const res = await postJSON('/api/machine/probe-bore', {
      sessionId,
      config: {
        approxDiameterMm: valNum('prb-b-approx', 25),
        probeDiameterMm: valNum('prb-b-diam', 6.35),
        maxTravelMm: valNum('prb-b-approx', 25) + 10,
        feedMmPerMin: valNum('prb-b-feed', 120),
      },
    });
    msg.textContent = `Bore centered & G54 XY zeroed! Measured Dia X:${res.diameterX.toFixed(2)}mm, Y:${res.diameterY.toFixed(2)}mm`;
    log(msg.textContent);
  } catch (err) {
    msg.textContent = `Bore probe error: ${(err as Error).message}`;
    log(msg.textContent);
  }
});

document.getElementById('btn-trace-outline')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) return;
  try {
    const insp = await postJSON('/api/gcode/inspect', { gcode, stock: getActiveStock() });
    const b = insp.bounds;
    if (!b || b.maxX <= b.minX || b.maxY <= b.minY) {
      log('Cannot trace outline: G-code has no XY extent');
      return;
    }
    const safeZ = activeProfile?.safeZ ?? 10;
    const laserPower = valNum('outline-laser', 0);
    await postJSON('/api/machine/trace-outline', {
      sessionId,
      config: {
        minX: b.minX,
        minY: b.minY,
        maxX: b.maxX,
        maxY: b.maxY,
        safeZ,
        feedMmPerMin: 1500,
        laserPower,
      },
    });
    log(`Tracing outline X[${b.minX.toFixed(1)}..${b.maxX.toFixed(1)}] Y[${b.minY.toFixed(1)}..${b.maxY.toFixed(1)}]`);
  } catch (err) {
    log(`Trace outline error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-resume-m6')!.addEventListener('click', async () => {
  try {
    await postJSON('/api/machine/toolchange/resume', { sessionId });
    waitingToolChange = false;
    updateControlStates();
    log('Resumed after M6 tool change');
  } catch (e) {
    log((e as Error).message);
  }
});

document.getElementById('btn-recover')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value;
  const targetLine = parseInt((document.getElementById('recover-line') as HTMLInputElement).value, 10) || 1;
  const safeZ = parseFloat((document.getElementById('recover-safez') as HTMLInputElement).value) || 15;
  try {
    const plan = await postJSON('/api/gcode/recover', { gcode, targetLine, safeZ });
    const recovered = [...plan.preamble, ...plan.remainingLines].join('\n');
    (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = recovered;
    simInUse = true;
    log(`Built recovery header from line ${targetLine} (${plan.preamble.length} preamble lines)`);
    parseAndSimulate(false);
  } catch (err) {
    log(`Recovery error: ${(err as Error).message}`);
  }
});

async function loadRunGCode(gcode: string): Promise<void> {
  (document.getElementById('run-gcode') as HTMLTextAreaElement).value = gcode;
  runTotalLines = countLines(gcode);
  runStreamedLines = 0;
  document.getElementById('run-progress-text')!.textContent = 'Idle (0%)';
  (document.getElementById('run-progress-bar') as HTMLProgressElement).value = 0;
  try {
    const data = await postJSON('/api/gcode/parse', {
      gcode,
      stock: getActiveStock(),
      toolRadiusMm: 3.0,
      limits: activeProfile?.limits,
    });
    runViewport.renderSimulation(data.simulation);
    const gouges = data.simulation?.gougeWarnings?.length ?? 0;
    document.getElementById('run-summary')!.textContent =
      `Est: ${formatDuration(data.simulation?.totalDurationSec ?? 0)} | Gouges: ${gouges}`;
    document.getElementById('run-bounds-badge')!.textContent = data.boundsOk
      ? 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
  } catch (err) {
    log(`Run load error: ${(err as Error).message}`);
  }
}

async function pushToSimulate(gcode: string): Promise<void> {
  if (!gcode.trim()) {
    log('No G-code to simulate');
    return;
  }
  simViewport.stopPlayback();
  (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = gcode;
  const ap = activeProject();
  if (ap) {
    ap.simGCode = gcode;
  }
  simInUse = true;
  simDirty = true;
  await inspectGCodeMetadata(gcode);
  await parseAndSimulate(false);
  setMode('sim');
}

interface QueuedJob {
  id: string;
  name: string;
  gcode: string;
}
const runQueue: QueuedJob[] = [];

function renderRunQueue(): void {
  const list = document.getElementById('run-queue-list');
  const count = document.getElementById('run-queue-count');
  if (!list || !count) return;
  count.textContent = `${runQueue.length} queued`;
  list.innerHTML = '';
  for (const q of runQueue) {
    const row = document.createElement('div');
    row.className = 'queue-item';
    const nameEl = document.createElement('span');
    nameEl.textContent = q.name;
    const actions = document.createElement('div');
    actions.style.display = 'flex';
    actions.style.gap = '4px';

    const loadBtn = document.createElement('button');
    loadBtn.className = 'btn btn-icon';
    loadBtn.textContent = 'Load';
    loadBtn.disabled = currentMachineStatus === 'Run' || currentMachineStatus === 'Hold';
    loadBtn.addEventListener('click', async () => {
      const idx = runQueue.findIndex((x) => x.id === q.id);
      if (idx >= 0) runQueue.splice(idx, 1);
      renderRunQueue();
      runInUse = true;
      await loadRunGCode(q.gcode);
    });

    const delBtn = document.createElement('button');
    delBtn.className = 'btn btn-icon';
    delBtn.textContent = '×';
    delBtn.title = 'Remove from queue';
    delBtn.addEventListener('click', () => {
      const idx = runQueue.findIndex((x) => x.id === q.id);
      if (idx >= 0) runQueue.splice(idx, 1);
      renderRunQueue();
    });

    actions.append(loadBtn, delBtn);
    row.append(nameEl, actions);
    list.appendChild(row);
  }
}

async function pushToRun(gcode: string, jobName?: string): Promise<void> {
  if (!gcode.trim()) {
    log('No G-code to queue for Machine Control');
    return;
  }
  const name = jobName || activeProject()?.name || 'Job';
  const busy = currentMachineStatus === 'Run' || currentMachineStatus === 'Hold' || runInUse;
  if (!busy) {
    runInUse = true;
    await loadRunGCode(gcode);
    setMode('run');
    return;
  }
  runQueue.push({ id: `q-${Math.random().toString(36).slice(2, 8)}`, name, gcode });
  renderRunQueue();
  notify(`Queued "${name}" for Machine Control (${runQueue.length} in queue)`, 'success');
}

document.getElementById('btn-sim-back-design')!.addEventListener('click', () => {
  setMode('design');
});

document.getElementById('btn-design-to-sim')!.addEventListener('click', () => {
  pushToSimulate((document.getElementById('design-gcode') as HTMLTextAreaElement).value);
});

document.getElementById('btn-design-to-run')!.addEventListener('click', () => {
  void pushToRun((document.getElementById('design-gcode') as HTMLTextAreaElement).value);
});

document.getElementById('btn-sim-to-run')!.addEventListener('click', () => {
  void pushToRun((document.getElementById('sim-gcode') as HTMLTextAreaElement).value);
});

document.getElementById('btn-stream')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value;
  if (!gcode.trim()) {
    log('Load a G-code file or send a job to Run first');
    return;
  }
  const lines = gcode.split('\n');
  try {
    await loadRunGCode(gcode);
    await postJSON('/api/machine/stream', { sessionId, lines });
    log('Job stream started');
  } catch (err) {
    log(`Stream error: ${(err as Error).message}`);
  }
});

let inspectedSourceData: { format: string; fileName: string; content?: string; imageBase64?: string; sourcePath?: string } | null = null;

async function inspectGCodeMetadata(gcode: string): Promise<void> {
  const banner = document.getElementById('gcode-meta-banner')!;
  const textEl = document.getElementById('gcode-meta-text')!;
  const reloadBtn = document.getElementById('btn-reload-source') as HTMLButtonElement;
  try {
    const res = await postJSON('/api/gcode/inspect', { gcode });
    const meta = res.metadata || {};
    if (!meta.generatedByMe) {
      banner.style.display = 'none';
      inspectedSourceData = null;
      return;
    }
    banner.style.display = 'flex';
    textEl.textContent = meta.sourcePath
      ? `Created by ${meta.generator} | Source: ${meta.sourcePath}`
      : `Created by ${meta.generator}`;
    if (res.sourceExists) {
      inspectedSourceData = {
        format: res.format,
        fileName: res.fileName,
        content: res.content,
        imageBase64: res.imageBase64,
        sourcePath: meta.sourcePath,
      };
      reloadBtn.style.display = 'inline-flex';
    } else {
      inspectedSourceData = null;
      reloadBtn.style.display = 'none';
    }
  } catch {
    banner.style.display = 'none';
  }
}

interface NativeFileFilter {
  displayName: string;
  pattern: string;
}

async function openNativeFile(
  category: 'design' | 'gcode' | 'eeprom',
  title: string,
  filters: NativeFileFilter[]
): Promise<{ supported: boolean; canceled?: boolean; path?: string; fileName?: string; ext?: string; content?: string; base64?: string }> {
  const res = await fetch('/api/files/open', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, title, filters }),
  });
  if (res.status === 501) return { supported: false };
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return { supported: true, ...data };
}

async function saveNativeFile(
  category: 'gcode' | 'eeprom',
  title: string,
  defaultFilename: string,
  filters: NativeFileFilter[],
  content: string
): Promise<{ supported: boolean; canceled?: boolean; path?: string; fileName?: string }> {
  const res = await fetch('/api/files/save', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, title, defaultFilename, filters, content }),
  });
  if (res.status === 501) return { supported: false };
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return { supported: true, ...data };
}

function downloadFallback(filename: string, content: string): void {
  const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

const gcodeFilters: NativeFileFilter[] = [
  { displayName: 'G-Code Files (*.nc, *.gcode, *.tap)', pattern: '*.nc;*.gcode;*.tap;*.txt' },
  { displayName: 'All Files (*.*)', pattern: '*.*' },
];

document.getElementById('btn-save-gcode')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('design-gcode') as HTMLTextAreaElement).value;
  if (!gcode.trim()) {
    log('No G-code to save');
    return;
  }
  const defaultName = currentSourcePath
    ? `${currentSourcePath.replace(/^.*[\\/]/, '').replace(/\.[^.]+$/, '')}.nc`
    : 'toolpath.nc';
  try {
    const res = await saveNativeFile('gcode', 'Save G-Code', defaultName, gcodeFilters, gcode);
    if (!res.supported) {
      downloadFallback(defaultName, gcode);
      log(`Saved G-code as ${defaultName}`);
      return;
    }
    if (!res.canceled) {
      log(`Saved G-code to ${res.path}`);
    }
  } catch (err) {
    log(`Save G-code failed: ${(err as Error).message}`);
  }
});

async function handleLoadedSimGCode(name: string, text: string): Promise<void> {
  simViewport.stopPlayback();
  (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = text;
  simInUse = true;
  simDirty = true;
  log(`Loaded Simulate G-code: ${name} (${countLines(text)} lines)`);
  await inspectGCodeMetadata(text);
  await parseAndSimulate(false);
}

async function handleLoadedRunGCode(name: string, text: string): Promise<void> {
  runInUse = true;
  log(`Loaded Run G-code: ${name} (${countLines(text)} lines)`);
  await loadRunGCode(text);
}

const simGcodeFileInput = document.getElementById('sim-gcode-file') as HTMLInputElement;
document.getElementById('btn-load-gcode-sim')!.addEventListener('click', async () => {
  try {
    const res = await openNativeFile('gcode', 'Open G-Code for Simulation', gcodeFilters);
    if (!res.supported) {
      simGcodeFileInput.click();
      return;
    }
    if (!res.canceled && res.content !== undefined) {
      await handleLoadedSimGCode(res.path || res.fileName || 'job.nc', res.content);
    }
  } catch (err) {
    log(`Open G-code failed: ${(err as Error).message}`);
  }
});
simGcodeFileInput.addEventListener('change', async () => {
  const file = simGcodeFileInput.files?.[0];
  if (!file) return;
  await withBusy(`Loading ${file.name}…`, async () => {
    await handleLoadedSimGCode(file.name, await file.text());
  });
  simGcodeFileInput.value = '';
});

const runGcodeFileInput = document.getElementById('run-gcode-file') as HTMLInputElement;
document.getElementById('btn-clear-run')!.addEventListener('click', async () => {
  if (currentMachineStatus === 'Run' || currentMachineStatus === 'Hold') {
    log('Cannot clear job while machine is running or paused.');
    return;
  }
  runInUse = false;
  (document.getElementById('run-gcode') as HTMLTextAreaElement).value = '';
  runViewport.clear();
  document.getElementById('run-summary')!.textContent = 'No job loaded';
  document.getElementById('run-bounds-badge')!.textContent = 'No G-code loaded';
  document.getElementById('run-progress-text')!.textContent = 'Idle (0%)';
  (document.getElementById('run-progress-bar') as HTMLProgressElement).value = 0;

  if (runQueue.length > 0 && window.confirm(`Load the next queued job "${runQueue[0].name}"?\nClick Cancel to leave Machine Control empty.`)) {
    const next = runQueue.shift()!;
    renderRunQueue();
    runInUse = true;
    await loadRunGCode(next.gcode);
    return;
  }
  updateControlStates();
});
document.getElementById('btn-load-gcode-run')!.addEventListener('click', async () => {
  if (currentMachineStatus === 'Run' || currentMachineStatus === 'Hold') {
    log('Cannot load a new Run job while machine is running or paused.');
    return;
  }
  try {
    const res = await openNativeFile('gcode', 'Open G-Code to Run', gcodeFilters);
    if (!res.supported) {
      runGcodeFileInput.click();
      return;
    }
    if (!res.canceled && res.content !== undefined) {
      await handleLoadedRunGCode(res.path || res.fileName || 'job.nc', res.content);
    }
  } catch (err) {
    log(`Open G-code failed: ${(err as Error).message}`);
  }
});
runGcodeFileInput.addEventListener('change', async () => {
  const file = runGcodeFileInput.files?.[0];
  if (!file) return;
  await withBusy(`Loading ${file.name}…`, async () => {
    await handleLoadedRunGCode(file.name, await file.text());
  });
  runGcodeFileInput.value = '';
});

document.querySelectorAll<HTMLButtonElement>('[data-step]').forEach((btn) => {
  btn.addEventListener('click', () => {
    jogStep = parseFloat(btn.dataset.step || '1');
    document.querySelectorAll('[data-step]').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
  });
});

let lastWPos = { x: 0, y: 0, z: 0, a: 0 };
let lastMPos = { x: 0, y: 0, z: 0, a: 0 };
let m6SavedXY = { x: 0, y: 0, z: 0 };

// Camera view presets across all 3 viewports
document.querySelectorAll<HTMLButtonElement>('[data-cam-vp]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const vp = btn.dataset.camVp;
    const preset = (btn.dataset.camPreset as 'top' | 'front' | 'left' | 'iso') || 'iso';
    if (vp === 'design') designViewport.setCameraPreset(preset);
    else if (vp === 'sim') simViewport.setCameraPreset(preset);
    else if (vp === 'run') runViewport.setCameraPreset(preset);
    else if (vp === 'tools') toolsViewport.setCameraPreset(preset);
  });
});

// DRO zeroing & WCS (G54-G59)
async function sendMDI(command: string): Promise<void> {
  await postJSON('/api/machine/mdi', { sessionId, command });
}

document.getElementById('wcs-select')!.addEventListener('change', (ev) => {
  const wcs = (ev.target as HTMLSelectElement).value;
  sendMDI(wcs)
    .then(() => log(`Switched coordinate system to ${wcs}`))
    .catch((e) => log(`WCS error: ${e.message}`));
});

document.getElementById('btn-zero-all')!.addEventListener('click', () => {
  sendMDI('G10 L20 P0 X0 Y0 Z0')
    .then(() => log('Zeroed X, Y, Z work coordinates'))
    .catch((e) => log(`Zero error: ${e.message}`));
});

document.querySelectorAll<HTMLButtonElement>('[data-zero-axis]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const axis = btn.dataset.zeroAxis!;
    sendMDI(`G10 L20 P0 ${axis}0`)
      .then(() => log(`Zeroed ${axis}`))
      .catch((e) => log(`Zero ${axis} error: ${e.message}`));
  });
});

// Continuous hold-to-jog (>180ms) & single-step tap (<180ms)
document.querySelectorAll<HTMLButtonElement>('[data-jog]').forEach((btn) => {
  let holdTimer: number | null = null;
  let continuousActive = false;
  const [dx, dy, dz] = (btn.dataset.jog || '0,0,0').split(',').map(Number);

  const stopContinuous = () => {
    if (holdTimer !== null) {
      window.clearTimeout(holdTimer);
      holdTimer = null;
    }
    if (continuousActive) {
      continuousActive = false;
      postJSON('/api/machine/realtime', { sessionId, cmd: 'jog-cancel' }).catch(() => {});
    }
  };

  btn.addEventListener('pointerdown', () => {
    if (btn.disabled) return;
    continuousActive = false;
    holdTimer = window.setTimeout(() => {
      holdTimer = null;
      continuousActive = true;
      const dist = 500;
      const feed = activeProfile?.maxFeedMmPerMin || 1800;
      postJSON('/api/machine/jog', {
        sessionId,
        x: dx * dist,
        y: dy * dist,
        z: dz * dist,
        feed,
      }).catch((e) => log(e.message));
    }, 180);
  });

  btn.addEventListener('pointerup', () => {
    if (continuousActive) {
      stopContinuous();
      return;
    }
    stopContinuous();
    if (!btn.disabled) {
      postJSON('/api/machine/jog', {
        sessionId,
        x: dx * jogStep,
        y: dy * jogStep,
        z: dz * jogStep,
        feed: 1200,
      }).catch((e) => log(e.message));
    }
  });

  btn.addEventListener('pointerleave', stopContinuous);
  btn.addEventListener('pointercancel', stopContinuous);
});

// Keyboard jogging shortcuts in Run / Control
window.addEventListener('keydown', (ev) => {
  if (workspaceEl.getAttribute('data-mode') !== 'run') return;
  if (currentMachineStatus !== 'Idle' && currentMachineStatus !== 'Jog') return;
  const tag = (ev.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;

  let dx = 0, dy = 0, dz = 0;
  if (ev.key === 'ArrowLeft') dx = -1;
  else if (ev.key === 'ArrowRight') dx = 1;
  else if (ev.key === 'ArrowUp') dy = 1;
  else if (ev.key === 'ArrowDown') dy = -1;
  else if (ev.key === 'PageUp') dz = 1;
  else if (ev.key === 'PageDown') dz = -1;
  else return;

  ev.preventDefault();
  postJSON('/api/machine/jog', {
    sessionId,
    x: dx * jogStep,
    y: dy * jogStep,
    z: dz * jogStep,
    feed: 1200,
  }).catch((e) => log(e.message));
});

// Overrides (Feed, Rapid, Spindle)
document.querySelectorAll<HTMLButtonElement>('[data-ov]').forEach((btn) => {
  btn.addEventListener('click', () => {
    postJSON('/api/machine/realtime', { sessionId, cmd: btn.dataset.ov! }).catch((e) => log(e.message));
  });
});

// Manual Spindle & Coolant
document.getElementById('btn-spindle-on')!.addEventListener('click', () => {
  const rpm = Math.max(0, Math.round(valNum('manual-rpm', 12000)));
  sendMDI(`M3 S${rpm}`)
    .then(() => log(`Spindle ON (${rpm} RPM)`))
    .catch((e) => log(`Spindle error: ${e.message}`));
});
document.getElementById('btn-spindle-off')!.addEventListener('click', () => {
  sendMDI('M5')
    .then(() => log('Spindle OFF'))
    .catch((e) => log(`Spindle error: ${e.message}`));
});
document.getElementById('btn-coolant-mist')!.addEventListener('click', () => {
  sendMDI('M7').then(() => log('Mist coolant ON (M7)')).catch((e) => log(e.message));
});
document.getElementById('btn-coolant-flood')!.addEventListener('click', () => {
  sendMDI('M8').then(() => log('Flood coolant ON (M8)')).catch((e) => log(e.message));
});
document.getElementById('btn-coolant-off')!.addEventListener('click', () => {
  sendMDI('M9').then(() => log('Coolant OFF (M9)')).catch((e) => log(e.message));
});

// Interactive MDI Console with command history
const mdiInput = document.getElementById('mdi-input') as HTMLInputElement;
const mdiHistory: string[] = [];
let mdiHistIdx = -1;

async function submitMDI(): Promise<void> {
  const cmd = mdiInput.value.trim();
  if (!cmd) return;
  mdiHistory.unshift(cmd);
  if (mdiHistory.length > 50) mdiHistory.pop();
  mdiHistIdx = -1;
  mdiInput.value = '';
  log(`> ${cmd}`);
  try {
    await sendMDI(cmd);
  } catch (err) {
    log(`MDI error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-mdi-send')!.addEventListener('click', submitMDI);
mdiInput.addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter') {
    ev.preventDefault();
    submitMDI();
  } else if (ev.key === 'ArrowUp' && mdiHistory.length > 0) {
    ev.preventDefault();
    mdiHistIdx = Math.min(mdiHistory.length - 1, mdiHistIdx + 1);
    mdiInput.value = mdiHistory[mdiHistIdx];
  } else if (ev.key === 'ArrowDown') {
    ev.preventDefault();
    if (mdiHistIdx > 0) {
      mdiHistIdx--;
      mdiInput.value = mdiHistory[mdiHistIdx];
    } else {
      mdiHistIdx = -1;
      mdiInput.value = '';
    }
  }
});

// User Macros
interface UserMacro {
  id: string;
  name: string;
  gcode: string;
}

let loadedMacros: UserMacro[] = [];
let editingMacroId = '';
const macroModal = document.getElementById('macro-modal')!;

function expandMacroVars(gcode: string): string {
  return gcode
    .replace(/\{work_x\}/gi, lastWPos.x.toFixed(3))
    .replace(/\{work_y\}/gi, lastWPos.y.toFixed(3))
    .replace(/\{work_z\}/gi, lastWPos.z.toFixed(3))
    .replace(/\{mpos_x\}/gi, lastMPos.x.toFixed(3))
    .replace(/\{mpos_y\}/gi, lastMPos.y.toFixed(3))
    .replace(/\{mpos_z\}/gi, lastMPos.z.toFixed(3));
}

function renderMacros(): void {
  const listEl = document.getElementById('macro-list')!;
  listEl.innerHTML = loadedMacros
    .map(
      (m) => `<button class="btn macro-run-btn" data-id="${escapeHTML(m.id)}" title="Click to run · Right-click to edit">${escapeHTML(m.name)}</button>`
    )
    .join('');

  listEl.querySelectorAll<HTMLButtonElement>('.macro-run-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const m = loadedMacros.find((x) => x.id === btn.dataset.id);
      if (!m) return;
      const expanded = expandMacroVars(m.gcode);
      log(`Running macro "${m.name}"`);
      sendMDI(expanded).catch((e) => log(`Macro error: ${e.message}`));
    });
    btn.addEventListener('contextmenu', (ev) => {
      ev.preventDefault();
      const m = loadedMacros.find((x) => x.id === btn.dataset.id);
      if (m) openMacroModal(m);
    });
  });
  updateControlStates();
}

async function refreshMacros(): Promise<void> {
  const res = await fetch('/api/macros');
  const d = await res.json();
  loadedMacros = d.macros || [];
  renderMacros();
}

function openMacroModal(m: UserMacro | null): void {
  editingMacroId = m?.id ?? '';
  document.getElementById('macro-modal-title')!.textContent = m ? `Edit Macro: ${m.name}` : 'New Macro';
  document.getElementById('macro-msg')!.textContent = '';
  setVal('macro-name', m?.name ?? '');
  (document.getElementById('macro-gcode') as HTMLTextAreaElement).value = m?.gcode ?? '';
  setDisabled('btn-macro-del', !editingMacroId);
  macroModal.classList.add('open');
}

document.getElementById('btn-macro-new')!.addEventListener('click', () => openMacroModal(null));
document.getElementById('macro-modal-close')!.addEventListener('click', () => macroModal.classList.remove('open'));
document.getElementById('btn-macro-cancel')!.addEventListener('click', () => macroModal.classList.remove('open'));

document.getElementById('btn-macro-save')!.addEventListener('click', async () => {
  const name = (document.getElementById('macro-name') as HTMLInputElement).value.trim();
  const gcode = (document.getElementById('macro-gcode') as HTMLTextAreaElement).value.trim();
  if (!name || !gcode) {
    document.getElementById('macro-msg')!.textContent = 'Name and G-code are required.';
    return;
  }
  const id = editingMacroId || name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || `macro-${Date.now()}`;
  try {
    await postJSON('/api/macros', { id, name, gcode });
    await refreshMacros();
    macroModal.classList.remove('open');
  } catch (err) {
    document.getElementById('macro-msg')!.textContent = `Save failed: ${(err as Error).message}`;
  }
});

document.getElementById('btn-macro-del')!.addEventListener('click', async () => {
  if (!editingMacroId) return;
  try {
    const res = await fetch(`/api/macros/${encodeURIComponent(editingMacroId)}`, { method: 'DELETE' });
    if (!res.ok) throw new Error(res.statusText);
    await refreshMacros();
    macroModal.classList.remove('open');
  } catch (err) {
    document.getElementById('macro-msg')!.textContent = `Delete failed: ${(err as Error).message}`;
  }
});

refreshMacros().catch(() => {});

// Guided M6 Tool Change Modal
const m6Modal = document.getElementById('m6-modal')!;
document.getElementById('m6-modal-close')!.addEventListener('click', () => m6Modal.classList.remove('open'));
document.getElementById('btn-m6-simple')!.addEventListener('click', async () => {
  try {
    await postJSON('/api/machine/toolchange/resume', { sessionId });
    waitingToolChange = false;
    m6Modal.classList.remove('open');
    updateControlStates();
    log('Resumed after M6 tool change');
  } catch (e) {
    document.getElementById('m6-modal-msg')!.textContent = (e as Error).message;
  }
});
document.getElementById('btn-m6-rezero')!.addEventListener('click', async () => {
  const plateThickness = valNum('m6-plate', activeProfile?.probePlateThickness ?? 12.7);
  const spindleRpm = valNum('m6-rpm', 14000);
  const safeZ = activeProfile?.safeZ ?? 15;
  document.getElementById('m6-modal-msg')!.textContent = 'Probing Z and returning to saved XY...';
  try {
    await postJSON('/api/machine/toolchange/rezero', {
      sessionId,
      config: { maxTravelMm: 30, feedMmPerMin: 100, plateThickness, retractMm: 5 },
      safeZ,
      savedXY: m6SavedXY,
      spindleRpm,
    });
    waitingToolChange = false;
    m6Modal.classList.remove('open');
    updateControlStates();
    log('Re-zeroed Z and resumed M6 job');
  } catch (e) {
    document.getElementById('m6-modal-msg')!.textContent = `Re-zero failed: ${(e as Error).message}`;
  }
});
document.getElementById('btn-m6-abort')!.addEventListener('click', async () => {
  await postJSON('/api/machine/realtime', { sessionId, cmd: 'reset' }).catch(() => {});
  waitingToolChange = false;
  m6Modal.classList.remove('open');
  updateControlStates();
});

let wsEndpoint = '';

function connectWS(): void {
  let url = wsEndpoint;
  if (!url) {
    if (location.protocol === 'http:' || location.protocol === 'https:') {
      const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
      url = `${proto}//${location.host}/ws`;
    } else {
      url = 'ws://127.0.0.1:8080/ws';
    }
  }
  const ws = new WebSocket(url);
  ws.onmessage = (ev) => {
    const data = JSON.parse(ev.data);
    if (data.type === 'status' && data.state?.wpos) {
      const { x, y, z, a } = data.state.wpos;
      lastWPos = { x, y, z, a: a || 0 };
      if (data.state.mpos) {
        lastMPos = {
          x: data.state.mpos.x || 0,
          y: data.state.mpos.y || 0,
          z: data.state.mpos.z || 0,
          a: data.state.mpos.a || 0,
        };
      }
      document.getElementById('dro-x')!.textContent = x.toFixed(3);
      document.getElementById('dro-y')!.textContent = y.toFixed(3);
      document.getElementById('dro-z')!.textContent = z.toFixed(3);
      document.getElementById('dro-a')!.textContent = a.toFixed(3);
      runViewport.setSpindlePosition(x, y, z);

      const pins = String(data.state.pins || '');
      document.getElementById('pin-x')?.classList.toggle('active', pins.includes('X'));
      document.getElementById('pin-y')?.classList.toggle('active', pins.includes('Y'));
      document.getElementById('pin-z')?.classList.toggle('active', pins.includes('Z'));
      document.getElementById('pin-p')?.classList.toggle('active', pins.includes('P'));
      const prbPill = document.getElementById('probe-continuity-pill');
      if (prbPill) {
        const triggered = pins.includes('P');
        prbPill.classList.toggle('active', triggered);
        prbPill.textContent = triggered ? 'Probe: CONTACT (Pn:P)' : 'Probe: Open';
      }

      if (data.state.feedOv) document.getElementById('ov-feed')!.textContent = `${data.state.feedOv}%`;
      if (data.state.rapidOv) document.getElementById('ov-rapid')!.textContent = `${data.state.rapidOv}%`;
      if (data.state.spindleOv) document.getElementById('ov-spindle')!.textContent = `${data.state.spindleOv}%`;

      if (data.state.status === 'Run' && runTotalLines > 0) {
        const actualLine = runViewport.advanceProgressToPosition(x, y, z);
        if (actualLine > 0) {
          const pct = Math.min(100, Math.round((actualLine / runTotalLines) * 100));
          document.getElementById('run-progress-text')!.textContent =
            `Line ${actualLine} / ${runTotalLines} (${pct}%)`;
          (document.getElementById('run-progress-bar') as HTMLProgressElement).value = pct;
        }
      }
    }
    if ((data.type === 'status' || data.type === 'tool_change') && data.state?.status) {
      const prevStatus = currentMachineStatus;
      if (data.state.status === 'Disconnected') {
        waitingToolChange = false;
        m6Modal.classList.remove('open');
      }
      setMachineStatusUI(data.state.status);
      if (prevStatus === 'Run' && data.state.status === 'Idle' && runTotalLines > 0 && runStreamedLines >= runTotalLines) {
        runViewport.setStreamProgress(runTotalLines);
        document.getElementById('run-progress-text')!.textContent =
          `Line ${runTotalLines} / ${runTotalLines} (100%)`;
        (document.getElementById('run-progress-bar') as HTMLProgressElement).value = 100;
      }
    }
    if (data.type === 'tool_change') {
      waitingToolChange = true;
      m6SavedXY = { x: lastWPos.x, y: lastWPos.y, z: lastWPos.z };
      setVal('m6-plate', activeProfile?.probePlateThickness ?? 12.7);
      document.getElementById('m6-modal-desc')!.textContent =
        `Tool T${data.toolNumber} requested at (X=${m6SavedXY.x.toFixed(2)}, Y=${m6SavedXY.y.toFixed(2)}). Swap the bit, then choose how to continue:`;
      document.getElementById('m6-modal-msg')!.textContent = '';
      m6Modal.classList.add('open');
      updateControlStates();
      log(`⚠ Tool Change (M6): Install T${data.toolNumber}, re-zero if needed, and resume.`);
    }
    if (data.type === 'progress' && data.totalLines > 0) {
      runTotalLines = data.totalLines;
      runStreamedLines = data.currentLine;
      runViewport.setStreamLimit(data.currentLine);
    }
    if (data.type === 'heightmap_progress') {
      document.getElementById('hm-status')!.textContent = `Scanning surface: ${data.done}/${data.total} points…`;
      return;
    }
    if (data.type === 'confirm_close') {
      openUnsavedCloseModal();
      return;
    }
    if (data.message) {
      log(`[${data.type}] ${data.message}`);
      if (data.type === 'alarm' || data.type === 'error') {
        notify(data.message, 'error');
      }
    }
  };
  ws.onclose = () => setTimeout(connectWS, 2000);
}

fetch('/api/health')
  .then((r) => r.json())
  .then((d) => {
    document.getElementById('version-badge')!.textContent = `v${d.version}`;
    if (location.protocol !== 'http:' && location.protocol !== 'https:' && d.wsAddr) {
      wsEndpoint = `ws://${d.wsAddr}/ws`;
    }
  })
  .catch(() => {})
  .finally(() => connectWS());

interface Axes {
  x: number;
  y: number;
  z: number;
  a?: number;
  b?: number;
  c?: number;
}

interface MachineProfile {
  id: string;
  name: string;
  connectionKind: string;
  target: string;
  baudRate: number;
  headType: string;
  axesCount: number;
  safeZ: number;
  maxFeedMmPerMin: number;
  probePlateThickness: number;
  limits: {
    enabled: boolean;
    min: Axes;
    max: Axes;
  };
}

interface ToolDefinition {
  id: string;
  number: number;
  name: string;
  type: string;
  diameterMm: number;
  fluteLengthMm: number;
  angleDeg: number;
  stepdownMm: number;
  stepoverPct: number;
  feedMmPerMin: number;
  plungeMmPerMin: number;
  spindleRpm: number;
  flutes?: number;
  material?: string;
  notes?: string;
}

interface GrblSettingRow {
  id: number;
  value: number;
  name: string;
  unit?: string;
}

const profileSelect = document.getElementById('profile-select') as HTMLSelectElement;
const cfgMachineList = document.getElementById('cfg-machine-list')!;
const cfgToolFilter = document.getElementById('cfg-tool-filter') as HTMLSelectElement;
const cfgToolList = document.getElementById('cfg-tool-list')!;
const camToolSelect = document.getElementById('cam-tool-select') as HTMLSelectElement;
const rasterToolSelect = document.getElementById('raster-tool-select') as HTMLSelectElement;

const machineModal = document.getElementById('machine-modal')!;
const toolModal = document.getElementById('tool-modal')!;

let loadedProfiles: MachineProfile[] = [];
let activeProfile: MachineProfile | null = null;
let loadedTools: ToolDefinition[] = [];
let loadedGrblSettings: GrblSettingRow[] = [];
let editingMachineId = '';
let editingToolId = '';

function applyProfile(p: MachineProfile): void {
  activeProfile = p;
  const summary = document.getElementById('run-conn-summary');
  if (summary) {
    summary.textContent = `${(p.connectionKind || 'serial').toUpperCase()} · ${p.target} (${p.baudRate || 115200})`;
  }
  if (profileSelect.value !== p.id) profileSelect.value = p.id;
  if (p.limits?.max) {
    const minX = p.limits.min?.x ?? 0;
    const minY = p.limits.min?.y ?? 0;
    const minZ = p.limits.min?.z ?? -100;
    const maxX = p.limits.max.x || 300;
    const maxY = p.limits.max.y || 300;
    const maxZ = p.limits.max.z ?? 0;
    designViewport.setWorkArea(minX, minY, minZ, maxX, maxY, maxZ);
    simViewport.setWorkArea(minX, minY, minZ, maxX, maxY, maxZ);
    runViewport.setWorkArea(minX, minY, minZ, maxX, maxY, maxZ);
    toolsViewport.setWorkArea(minX, minY, minZ, maxX, maxY, maxZ);
  }
  if (!simInUse) {
    parseAndSimulate(false);
  }
  updateControlStates();
}

function setMachineModalTab(tab: 'profile' | 'grbl'): void {
  document.getElementById('m-pane-profile')!.style.display = tab === 'profile' ? 'flex' : 'none';
  document.getElementById('m-pane-grbl')!.style.display = tab === 'grbl' ? 'flex' : 'none';
  document.getElementById('m-tab-profile')!.classList.toggle('btn-primary', tab === 'profile');
  document.getElementById('m-tab-grbl')!.classList.toggle('btn-primary', tab === 'grbl');
}

async function syncMachineConnFields(isKindSwitch: boolean): Promise<void> {
  const kind = (document.getElementById('cfg-m-conn') as HTMLSelectElement).value;
  const serialWrap = document.getElementById('cfg-m-serial-wrap')!;
  const serialSel = document.getElementById('cfg-m-serial-port') as HTMLSelectElement;
  const targetInput = document.getElementById('cfg-m-target') as HTMLInputElement;
  const targetLabel = document.getElementById('cfg-m-target-label')!;
  const baudWrap = document.getElementById('cfg-m-baud-wrap')!;

  if (kind === 'serial') {
    targetLabel.textContent = 'USB Serial Port';
    serialWrap.style.display = 'flex';
    baudWrap.style.display = 'flex';

    let ports: string[] = [];
    try {
      const res = await fetch('/api/ports');
      const d = await res.json();
      ports = Array.isArray(d.ports) ? d.ports : [];
    } catch {
      ports = [];
    }

    const cur = targetInput.value.trim();
    const looksLikeTcp = cur === '' || (cur.includes(':') && !cur.startsWith('/dev/') && !/^COM\d+/i.test(cur));
    const nextVal = isKindSwitch && looksLikeTcp ? (ports[0] || '/dev/ttyUSB0') : (cur || ports[0] || '/dev/ttyUSB0');
    targetInput.value = nextVal;

    const opts = ports.map((p) => `<option value="${escapeHTML(p)}">${escapeHTML(p)}</option>`);
    opts.push('<option value="__custom__">Custom path…</option>');
    serialSel.innerHTML = opts.join('');

    if (ports.includes(nextVal)) {
      serialSel.value = nextVal;
      targetInput.style.display = 'none';
    } else {
      serialSel.value = '__custom__';
      targetInput.style.display = 'block';
    }
  } else {
    targetLabel.textContent = 'Host : Port';
    serialWrap.style.display = 'none';
    baudWrap.style.display = 'none';
    targetInput.style.display = 'block';

    const cur = targetInput.value.trim();
    const looksLikeSerial = cur === '' || cur.startsWith('/dev/') || /^COM\d+/i.test(cur);
    if (isKindSwitch && looksLikeSerial) {
      targetInput.value = '127.0.0.1:2323';
    }
  }
}

document.getElementById('cfg-m-conn')!.addEventListener('change', () => {
  syncMachineConnFields(true);
});

document.getElementById('cfg-m-refresh-ports')!.addEventListener('click', () => {
  syncMachineConnFields(false);
});

document.getElementById('cfg-m-serial-port')!.addEventListener('change', () => {
  const serialSel = document.getElementById('cfg-m-serial-port') as HTMLSelectElement;
  const targetInput = document.getElementById('cfg-m-target') as HTMLInputElement;
  if (serialSel.value === '__custom__') {
    targetInput.style.display = 'block';
    targetInput.focus();
  } else {
    targetInput.value = serialSel.value;
    targetInput.style.display = 'none';
  }
});

function openMachineModal(p: MachineProfile | null): void {
  editingMachineId = p?.id ?? '';
  document.getElementById('machine-modal-title')!.textContent = p ? `Edit Machine: ${p.name}` : 'New Machine Profile';
  document.getElementById('cfg-machine-msg')!.textContent = '';
  setVal('cfg-m-name', p?.name ?? '');
  setVal('cfg-m-conn', p?.connectionKind ?? 'serial');
  setVal('cfg-m-target', p?.target ?? '/dev/ttyUSB0');
  setVal('cfg-m-baud', p?.baudRate ?? 115200);
  setVal('cfg-m-head', p?.headType ?? 'spindle');
  setVal('cfg-m-axes', p?.axesCount ?? 3);
  setVal('cfg-m-safez', p?.safeZ ?? 15);
  setVal('cfg-m-maxfeed', p?.maxFeedMmPerMin ?? 3000);
  setVal('cfg-m-probe', p?.probePlateThickness ?? 12.7);
  (document.getElementById('cfg-m-limits-en') as HTMLInputElement).checked = p?.limits?.enabled ?? true;
  setVal('cfg-m-minx', p?.limits?.min?.x ?? 0);
  setVal('cfg-m-miny', p?.limits?.min?.y ?? 0);
  setVal('cfg-m-minz', p?.limits?.min?.z ?? -100);
  setVal('cfg-m-maxx', p?.limits?.max?.x ?? 300);
  setVal('cfg-m-maxy', p?.limits?.max?.y ?? 300);
  setVal('cfg-m-maxz', p?.limits?.max?.z ?? 0);
  setMachineModalTab('profile');
  machineModal.classList.add('open');
  syncMachineConnFields(false);
  updateControlStates();
}

function closeMachineModal(): void {
  machineModal.classList.remove('open');
}

function renderMachineList(): void {
  cfgMachineList.innerHTML = loadedProfiles
    .map((p) => {
      const spanX = (p.limits?.max?.x ?? 0) - (p.limits?.min?.x ?? 0);
      const spanY = (p.limits?.max?.y ?? 0) - (p.limits?.min?.y ?? 0);
      const spanZ = (p.limits?.max?.z ?? 0) - (p.limits?.min?.z ?? 0);
      const sub = `${p.connectionKind.toUpperCase()} (${p.target}) · ${spanX}×${spanY}×${spanZ}mm · ${p.axesCount}A`;
      return `<div class="cfg-item cfg-m-row" data-id="${escapeHTML(p.id)}" title="Double-click to edit">
        <div class="cfg-item-info">
          <div class="cfg-item-title">${escapeHTML(p.name)}</div>
          <div class="cfg-item-sub">${escapeHTML(sub)}</div>
        </div>
        <button class="btn btn-icon cfg-m-edit" data-id="${escapeHTML(p.id)}" title="Edit Machine">✎</button>
      </div>`;
    })
    .join('');

  cfgMachineList.querySelectorAll<HTMLElement>('.cfg-m-row').forEach((row) => {
    row.addEventListener('dblclick', () => {
      const found = loadedProfiles.find((p) => p.id === row.dataset.id);
      if (found) openMachineModal(found);
    });
  });
  cfgMachineList.querySelectorAll<HTMLButtonElement>('.cfg-m-edit').forEach((btn) => {
    btn.addEventListener('click', (ev) => {
      ev.stopPropagation();
      const found = loadedProfiles.find((p) => p.id === btn.dataset.id);
      if (found) openMachineModal(found);
    });
  });
}

function renderProfileSelects(selectId?: string): void {
  const opts = loadedProfiles.map((p) => `<option value="${escapeHTML(p.id)}">${escapeHTML(p.name)}</option>`).join('');
  profileSelect.innerHTML = opts;
  const targetId = selectId && loadedProfiles.some((p) => p.id === selectId)
    ? selectId
    : loadedProfiles[0]?.id;
  if (targetId) {
    const found = loadedProfiles.find((p) => p.id === targetId)!;
    profileSelect.value = found.id;
    applyProfile(found);
  }
  renderMachineList();
  updateControlStates();
}

async function refreshProfiles(selectId?: string): Promise<void> {
  const res = await fetch('/api/profiles');
  const d = await res.json();
  loadedProfiles = d.profiles || [];
  renderProfileSelects(selectId);
}

profileSelect.addEventListener('change', () => {
  const found = loadedProfiles.find((p) => p.id === profileSelect.value);
  if (found) applyProfile(found);
});

document.getElementById('cfg-machine-new')!.addEventListener('click', () => openMachineModal(null));
document.getElementById('machine-modal-close')!.addEventListener('click', closeMachineModal);
document.getElementById('cfg-machine-cancel')!.addEventListener('click', closeMachineModal);
document.getElementById('m-tab-profile')!.addEventListener('click', () => setMachineModalTab('profile'));
document.getElementById('m-tab-grbl')!.addEventListener('click', () => setMachineModalTab('grbl'));

document.getElementById('cfg-machine-save')!.addEventListener('click', async () => {
  const name = (document.getElementById('cfg-m-name') as HTMLInputElement).value.trim();
  if (!name) {
    document.getElementById('cfg-machine-msg')!.textContent = 'Machine name is required.';
    return;
  }
  const id = editingMachineId || name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || `machine-${Date.now()}`;
  const payload: MachineProfile = {
    id,
    name,
    connectionKind: (document.getElementById('cfg-m-conn') as HTMLSelectElement).value,
    target: (document.getElementById('cfg-m-target') as HTMLInputElement).value.trim(),
    baudRate: valNum('cfg-m-baud', 115200),
    headType: (document.getElementById('cfg-m-head') as HTMLSelectElement).value,
    axesCount: Math.max(3, Math.min(6, Math.round(valNum('cfg-m-axes', 3)))),
    safeZ: valNum('cfg-m-safez', 15),
    maxFeedMmPerMin: valNum('cfg-m-maxfeed', 3000),
    probePlateThickness: valNum('cfg-m-probe', 12.7),
    limits: {
      enabled: (document.getElementById('cfg-m-limits-en') as HTMLInputElement).checked,
      min: { x: valNum('cfg-m-minx', 0), y: valNum('cfg-m-miny', 0), z: valNum('cfg-m-minz', -100) },
      max: { x: valNum('cfg-m-maxx', 300), y: valNum('cfg-m-maxy', 300), z: valNum('cfg-m-maxz', 0) },
    },
  };
  try {
    await postJSON('/api/profiles', payload);
    await refreshProfiles(id);
    closeMachineModal();
    log(`Saved machine "${name}".`);
  } catch (err) {
    document.getElementById('cfg-machine-msg')!.textContent = `Save failed: ${(err as Error).message}`;
  }
});

document.getElementById('cfg-machine-del')!.addEventListener('click', async () => {
  if (!editingMachineId) return;
  const found = loadedProfiles.find((p) => p.id === editingMachineId);
  if (!window.confirm(`Delete machine profile "${found?.name || editingMachineId}"?`)) return;
  try {
    const res = await fetch(`/api/profiles/${encodeURIComponent(editingMachineId)}`, { method: 'DELETE' });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    await refreshProfiles();
    closeMachineModal();
    log(`Deleted machine "${found?.name || editingMachineId}".`);
  } catch (err) {
    document.getElementById('cfg-machine-msg')!.textContent = `Delete failed: ${(err as Error).message}`;
  }
});

function renderGrblTable(): void {
  const tbody = document.getElementById('cfg-grbl-tbody')!;
  tbody.innerHTML = loadedGrblSettings
    .map(
      (s) => `<tr>
        <td><strong>$${s.id}</strong></td>
        <td>${escapeHTML(s.name)}</td>
        <td style="color:var(--text-muted);">${escapeHTML(s.unit || '')}</td>
        <td><input type="number" step="any" class="grbl-val-input" data-id="${s.id}" data-orig="${s.value}" value="${s.value}" /></td>
      </tr>`
    )
    .join('');
}

document.getElementById('cfg-grbl-read')!.addEventListener('click', async () => {
  const msgEl = document.getElementById('cfg-grbl-msg')!;
  msgEl.textContent = 'Reading $$ from machine...';
  try {
    const res = await fetch('/api/machine/settings');
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    loadedGrblSettings = data.settings || [];
    renderGrblTable();
    msgEl.textContent = `Loaded ${loadedGrblSettings.length} GRBL settings.`;
    updateControlStates();
  } catch (err) {
    msgEl.textContent = `Read failed: ${(err as Error).message}`;
  }
});

document.getElementById('cfg-grbl-import-limits')!.addEventListener('click', () => {
  const byId = new Map(loadedGrblSettings.map((s) => [s.id, s.value]));
  const x = byId.get(130);
  const y = byId.get(131);
  const z = byId.get(132);
  if (x !== undefined) {
    setVal('cfg-m-minx', 0);
    setVal('cfg-m-maxx', x);
  }
  if (y !== undefined) {
    setVal('cfg-m-miny', 0);
    setVal('cfg-m-maxy', y);
  }
  if (z !== undefined) {
    setVal('cfg-m-minz', -Math.abs(z));
    setVal('cfg-m-maxz', 0);
  }
  document.getElementById('cfg-grbl-msg')!.textContent =
    `Imported travel limits from GRBL ($130=${x ?? '?'}, $131=${y ?? '?'}, $132=${z ?? '?'}). Click Save Machine to keep.`;
  setMachineModalTab('profile');
});

document.getElementById('cfg-m-test-conn')!.addEventListener('click', async () => {
  const kind = (document.getElementById('cfg-m-conn') as HTMLSelectElement).value;
  const target = (document.getElementById('cfg-m-target') as HTMLInputElement).value.trim();
  const baudRate = valNum('cfg-m-baud', 115200);
  const msgEl = document.getElementById('cfg-machine-msg')!;
  msgEl.textContent = `Testing connection to ${target}...`;
  try {
    const res = await postJSON('/api/machine/test-connection', { kind, target, baudRate });
    msgEl.textContent = res.message || `Connection succeeded (${target})`;
  } catch (err) {
    msgEl.textContent = `Connection test failed: ${(err as Error).message}`;
  }
});

document.getElementById('cfg-m-detect-limits')!.addEventListener('click', async () => {
  if (
    !window.confirm(
      'Ensure the work area is clear and limit switches are wired.\n\nThis will home ($H) the machine and slowly step Z, X, and Y to their far limit switches to measure travel.'
    )
  ) {
    return;
  }
  const msgEl = document.getElementById('cfg-machine-msg')!;
  msgEl.textContent = 'Detecting limits (homing and probing switches)...';
  try {
    const res = await postJSON('/api/machine/detect-limits', {
      sessionId,
      config: { stepMm: 2, feedMmPerMin: 600, maxSearchMm: 2000 },
    });
    const lim = res.limits;
    setVal('cfg-m-minx', 0);
    setVal('cfg-m-maxx', lim.x);
    setVal('cfg-m-miny', 0);
    setVal('cfg-m-maxy', lim.y);
    setVal('cfg-m-minz', -Math.abs(lim.z));
    setVal('cfg-m-maxz', 0);
    msgEl.textContent = `Detected limits: X=${lim.x}mm, Y=${lim.y}mm, Z=${lim.z}mm (saved to GRBL $130-$132). Click Save Machine to update profile.`;
  } catch (err) {
    msgEl.textContent = `Auto-detect failed: ${(err as Error).message}`;
  }
});

const eepromFilters: NativeFileFilter[] = [
  { displayName: 'GRBL EEPROM Backup (*.grbl, *.txt, *.json)', pattern: '*.grbl;*.txt;*.nc;*.json' },
  { displayName: 'All Files (*.*)', pattern: '*.*' },
];

document.getElementById('cfg-grbl-backup')!.addEventListener('click', async () => {
  const rows: string[] = [];
  const name = (document.getElementById('cfg-m-name') as HTMLInputElement).value.trim() || 'cnc-machine';
  rows.push(`; GRBL EEPROM Backup for ${name}`);
  rows.push(`; Exported ${new Date().toISOString()}`);
  document.querySelectorAll<HTMLInputElement>('.grbl-val-input').forEach((inp) => {
    rows.push(`$${inp.dataset.id}=${inp.value}`);
  });
  const content = rows.join('\n') + '\n';
  const defaultName = `${name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}-eeprom.grbl`;
  try {
    const res = await saveNativeFile('eeprom', 'Export GRBL EEPROM Backup', defaultName, eepromFilters, content);
    if (!res.supported) {
      downloadFallback(defaultName, content);
      document.getElementById('cfg-grbl-msg')!.textContent = `Exported EEPROM backup as ${defaultName}.`;
      return;
    }
    if (!res.canceled) {
      document.getElementById('cfg-grbl-msg')!.textContent = `Exported EEPROM backup to ${res.path}.`;
    }
  } catch (err) {
    document.getElementById('cfg-grbl-msg')!.textContent = `Backup failed: ${(err as Error).message}`;
  }
});

function applyEepromBackupText(fileName: string, text: string): void {
  const parsed = new Map<number, number>();
  if (fileName.toLowerCase().endsWith('.json')) {
    try {
      const obj = JSON.parse(text);
      const list = Array.isArray(obj) ? obj : obj.settings || obj;
      if (Array.isArray(list)) {
        for (const item of list) {
          if (typeof item.id === 'number' && typeof item.value === 'number') parsed.set(item.id, item.value);
        }
      } else if (list && typeof list === 'object') {
        for (const [k, v] of Object.entries(list)) {
          const id = parseInt(k.replace(/^\$/, ''), 10);
          const val = Number(v);
          if (Number.isFinite(id) && Number.isFinite(val)) parsed.set(id, val);
        }
      }
    } catch (err) {
      document.getElementById('cfg-grbl-msg')!.textContent = `Invalid JSON backup: ${(err as Error).message}`;
      return;
    }
  } else {
    for (const raw of text.split(/\r?\n/)) {
      const m = raw.trim().match(/^\$(\d+)\s*=\s*([+-]?\d+(?:\.\d+)?)/);
      if (m) parsed.set(parseInt(m[1], 10), parseFloat(m[2]));
    }
  }

  if (parsed.size === 0) {
    document.getElementById('cfg-grbl-msg')!.textContent = 'No valid $id=value settings found in backup file.';
    return;
  }

  const existingById = new Map(loadedGrblSettings.map((s) => [s.id, s]));
  for (const [id, value] of parsed.entries()) {
    const existing = existingById.get(id);
    if (existing) {
      existing.value = value;
    } else {
      loadedGrblSettings.push({ id, value, name: `Setting $${id}` });
    }
  }
  loadedGrblSettings.sort((a, b) => a.id - b.id);
  renderGrblTable();
  document.querySelectorAll<HTMLInputElement>('.grbl-val-input').forEach((inp) => {
    const id = parseInt(inp.dataset.id || '-1', 10);
    if (parsed.has(id)) {
      inp.dataset.orig = '';
    }
  });
  updateControlStates();
  document.getElementById('cfg-grbl-msg')!.textContent =
    `Imported ${parsed.size} settings from ${fileName}. Review and click "Write Changed" to flash EEPROM.`;
}

const grblRestoreInput = document.getElementById('cfg-grbl-restore-file') as HTMLInputElement;
document.getElementById('cfg-grbl-restore')!.addEventListener('click', async () => {
  try {
    const res = await openNativeFile('eeprom', 'Import GRBL EEPROM Backup', eepromFilters);
    if (!res.supported) {
      grblRestoreInput.click();
      return;
    }
    if (!res.canceled && res.content !== undefined) {
      applyEepromBackupText(res.fileName || 'backup.grbl', res.content);
    }
  } catch (err) {
    document.getElementById('cfg-grbl-msg')!.textContent = `Import failed: ${(err as Error).message}`;
  }
});

grblRestoreInput.addEventListener('change', async () => {
  const file = grblRestoreInput.files?.[0];
  if (!file) return;
  const text = await file.text();
  grblRestoreInput.value = '';
  applyEepromBackupText(file.name, text);
});

document.getElementById('cfg-grbl-write')!.addEventListener('click', async () => {
  const msgEl = document.getElementById('cfg-grbl-msg')!;
  const changed: Record<string, number> = {};
  document.querySelectorAll<HTMLInputElement>('.grbl-val-input').forEach((inp) => {
    const val = parseFloat(inp.value);
    const orig = inp.dataset.orig === '' ? NaN : parseFloat(inp.dataset.orig ?? '');
    if (Number.isFinite(val) && (!Number.isFinite(orig) || Math.abs(val - orig) > 1e-9)) {
      changed[inp.dataset.id!] = val;
    }
  });
  const count = Object.keys(changed).length;
  if (count === 0) {
    msgEl.textContent = 'No modified GRBL settings to write.';
    return;
  }
  msgEl.textContent = `Writing ${count} setting(s) to GRBL...`;
  try {
    const res = await fetch('/api/machine/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId, settings: changed }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    document.querySelectorAll<HTMLInputElement>('.grbl-val-input').forEach((inp) => {
      if (changed[inp.dataset.id!] !== undefined) {
        inp.dataset.orig = String(changed[inp.dataset.id!]);
      }
    });
    msgEl.textContent = `Updated ${data.updated} GRBL setting(s) in EEPROM.`;
  } catch (err) {
    msgEl.textContent = `Write failed: ${(err as Error).message}`;
  }
});

function openToolModal(t: ToolDefinition | null): void {
  editingToolId = t?.id ?? '';
  document.getElementById('tool-modal-title')!.textContent = t ? `Edit Tool: T${t.number} ${t.name}` : 'New Tool';
  document.getElementById('cfg-tool-msg')!.textContent = '';
  setVal('cfg-t-name', t?.name ?? '');
  setVal('cfg-t-type', t?.type ?? 'flat');
  setVal('cfg-t-num', t?.number ?? 1);
  setVal('cfg-t-diam', t?.diameterMm ?? 6.35);
  setVal('cfg-t-flute', t?.fluteLengthMm ?? 20);
  setVal('cfg-t-angle', t?.angleDeg ?? 0);
  setVal('cfg-t-flutes', t?.flutes ?? 2);
  setVal('cfg-t-material', t?.material ?? 'Carbide');
  setVal('cfg-t-stepdown', t?.stepdownMm ?? 3.0);
  setVal('cfg-t-stepover', t?.stepoverPct ?? 45);
  setVal('cfg-t-feed', t?.feedMmPerMin ?? 1500);
  setVal('cfg-t-plunge', t?.plungeMmPerMin ?? 350);
  setVal('cfg-t-rpm', t?.spindleRpm ?? 18000);
  setVal('cfg-t-notes', t?.notes ?? '');
  toolModal.classList.add('open');
  updateControlStates();
}

function closeToolModal(): void {
  toolModal.classList.remove('open');
}

function applyCamTool(t: ToolDefinition): void {
  setVal('cam-stepdown', t.stepdownMm);
  setVal('cam-feed', t.feedMmPerMin);
  setVal('cam-plunge', t.plungeMmPerMin);
  if (t.stepoverPct > 0) setVal('raster-stepover-pct', t.stepoverPct);
}

function renderToolList(): void {
  const filter = cfgToolFilter.value;
  const filtered = filter === 'all' ? loadedTools : loadedTools.filter((t) => t.type === filter);
  cfgToolList.innerHTML = filtered
    .map((t) => {
      const sub = `${t.type.toUpperCase()} · Ø${t.diameterMm}mm · Stepdown ${t.stepdownMm}mm · ${t.feedMmPerMin} mm/min`;
      return `<div class="cfg-item cfg-t-row" data-id="${escapeHTML(t.id)}" title="Double-click to edit">
        <div class="cfg-item-info">
          <div class="cfg-item-title">T${t.number}: ${escapeHTML(t.name)}</div>
          <div class="cfg-item-sub">${escapeHTML(sub)}</div>
        </div>
        <button class="btn btn-icon cfg-t-edit" data-id="${escapeHTML(t.id)}" title="Edit Tool">✎</button>
      </div>`;
    })
    .join('');

  cfgToolList.querySelectorAll<HTMLElement>('.cfg-t-row').forEach((row) => {
    row.addEventListener('dblclick', () => {
      const found = loadedTools.find((t) => t.id === row.dataset.id);
      if (found) openToolModal(found);
    });
  });
  cfgToolList.querySelectorAll<HTMLButtonElement>('.cfg-t-edit').forEach((btn) => {
    btn.addEventListener('click', (ev) => {
      ev.stopPropagation();
      const found = loadedTools.find((t) => t.id === btn.dataset.id);
      if (found) openToolModal(found);
    });
  });
}

document.getElementById('cfg-tool-del')!.addEventListener('click', async () => {
  if (!editingToolId) return;
  const found = loadedTools.find((t) => t.id === editingToolId);
  if (!window.confirm(`Delete tool "${found?.name || editingToolId}"?`)) return;
  try {
    const res = await fetch(`/api/tools/${encodeURIComponent(editingToolId)}`, { method: 'DELETE' });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    await refreshTools();
    closeToolModal();
    log(`Deleted tool "${found?.name || editingToolId}".`);
  } catch (err) {
    document.getElementById('cfg-tool-msg')!.textContent = `Delete failed: ${(err as Error).message}`;
  }
});

function renderToolSelects(): void {
  const allOpts = loadedTools
    .map((t) => `<option value="${escapeHTML(t.id)}">T${t.number}: ${escapeHTML(t.name)} (${t.diameterMm}mm)</option>`)
    .join('');
  const prevCam = camToolSelect.value;
  camToolSelect.innerHTML = allOpts;
  if (prevCam && loadedTools.some((t) => t.id === prevCam)) {
    camToolSelect.value = prevCam;
  } else if (loadedTools.length > 0) {
    camToolSelect.value = loadedTools[0].id;
    applyCamTool(loadedTools[0]);
  }

  const prevRaster = rasterToolSelect.value;
  rasterToolSelect.innerHTML = allOpts;
  if (prevRaster && loadedTools.some((t) => t.id === prevRaster)) {
    rasterToolSelect.value = prevRaster;
  } else {
    const ball = loadedTools.find((t) => t.type === 'ball') || loadedTools[0];
    if (ball) rasterToolSelect.value = ball.id;
  }

  const surfSel = document.getElementById('wiz-surf-tool') as HTMLSelectElement | null;
  if (surfSel) {
    const prevSurf = surfSel.value;
    surfSel.innerHTML = allOpts;
    if (prevSurf && loadedTools.some((t) => t.id === prevSurf)) {
      surfSel.value = prevSurf;
    } else {
      const surfTool = loadedTools.find((t) => t.type === 'surfacing') ?? loadedTools[0];
      if (surfTool) surfSel.value = surfTool.id;
    }
  }

  renderToolList();
}

async function refreshTools(): Promise<void> {
  const res = await fetch('/api/tools');
  const d = await res.json();
  loadedTools = d.tools || [];
  renderToolSelects();
}

cfgToolFilter.addEventListener('change', () => renderToolList());
camToolSelect.addEventListener('change', () => {
  const found = loadedTools.find((t) => t.id === camToolSelect.value);
  if (found) applyCamTool(found);
});
rasterToolSelect.addEventListener('change', () => {
  const found = loadedTools.find((t) => t.id === rasterToolSelect.value);
  if (found) applyCamTool(found);
});

document.getElementById('cfg-tool-new')!.addEventListener('click', () => openToolModal(null));
document.getElementById('tool-modal-close')!.addEventListener('click', closeToolModal);
document.getElementById('cfg-tool-cancel')!.addEventListener('click', closeToolModal);

document.getElementById('cfg-tool-save')!.addEventListener('click', async () => {
  const name = (document.getElementById('cfg-t-name') as HTMLInputElement).value.trim();
  if (!name) {
    document.getElementById('cfg-tool-msg')!.textContent = 'Tool name is required.';
    return;
  }
  const id = editingToolId || name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || `tool-${Date.now()}`;
  const payload: ToolDefinition = {
    id,
    name,
    type: (document.getElementById('cfg-t-type') as HTMLSelectElement).value,
    number: Math.max(1, Math.round(valNum('cfg-t-num', 1))),
    diameterMm: valNum('cfg-t-diam', 6.35),
    fluteLengthMm: valNum('cfg-t-flute', 20),
    angleDeg: valNum('cfg-t-angle', 0),
    flutes: Math.max(1, Math.round(valNum('cfg-t-flutes', 2))),
    material: (document.getElementById('cfg-t-material') as HTMLInputElement).value.trim(),
    stepdownMm: valNum('cfg-t-stepdown', 3),
    stepoverPct: valNum('cfg-t-stepover', 45),
    feedMmPerMin: valNum('cfg-t-feed', 1200),
    plungeMmPerMin: valNum('cfg-t-plunge', 300),
    spindleRpm: valNum('cfg-t-rpm', 18000),
    notes: (document.getElementById('cfg-t-notes') as HTMLInputElement).value.trim(),
  };
  try {
    await postJSON('/api/tools', payload);
    await refreshTools();
    closeToolModal();
    log(`Saved tool "${name}".`);
  } catch (err) {
    document.getElementById('cfg-tool-msg')!.textContent = `Save failed: ${(err as Error).message}`;
  }
});

refreshTools().catch(() => {});

const themeBtn = document.getElementById('btn-theme') as HTMLButtonElement;
let currentTheme: 'dark' | 'light' = 'dark';

function applyTheme(theme: 'dark' | 'light'): void {
  currentTheme = theme;
  if (theme === 'light') {
    document.documentElement.setAttribute('data-theme', 'light');
    themeBtn.textContent = '🌙 Dark';
  } else {
    document.documentElement.removeAttribute('data-theme');
    themeBtn.textContent = '☀ Light';
  }
  designViewport.setTheme(theme);
  simViewport.setTheme(theme);
  runViewport.setTheme(theme);
  toolsViewport.setTheme(theme);
}

themeBtn.addEventListener('click', () => {
  const next: 'dark' | 'light' = currentTheme === 'dark' ? 'light' : 'dark';
  applyTheme(next);
  fetch('/api/settings', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ theme: next }),
  }).catch(() => {});
});

document.getElementById('btn-update')!.addEventListener('click', async () => {
  try {
    const res = await fetch('/api/updater/check');
    const info = await res.json();
    if (!res.ok) throw new Error(info.error || res.statusText);
    if (!info.updateAvailable) {
      log(`Up to date (current: ${info.currentVersion}, latest: ${info.latestVersion})`);
      return;
    }
    log(`Update available: v${info.latestVersion} (${info.assetName}). Applying...`);
    const applyRes = await postJSON('/api/updater/apply', {});
    if (applyRes.updated) {
      log(`Updated to v${info.latestVersion}! Restart the application to use the new version.`);
    }
  } catch (err) {
    log(`Update check: ${(err as Error).message}`);
  }
});

Promise.all([
  refreshProfiles().catch(() => {}),
  fetch('/api/settings').then((r) => r.json()).catch(() => ({})),
]).then(async ([, s]) => {
  if (s.theme === 'light' || s.theme === 'dark') {
    applyTheme(s.theme);
  }
  const lc = s.lastConnection;
  if (lc && lc.target) {
    if (lc.profileId && loadedProfiles.some((p) => p.id === lc.profileId)) {
      const prof = loadedProfiles.find((p) => p.id === lc.profileId)!;
      applyProfile(prof);
    }
    updateControlStates();
    if (lc.autoConnect) {
      wantAutoReconnect = true;
      try {
        const res = await postJSON('/api/machine/connect', {
          sessionId,
          profileId: lc.profileId || profileSelect.value,
          kind: lc.kind || activeProfile?.connectionKind || 'serial',
          target: lc.target || activeProfile?.target || '',
          baudRate: lc.baudRate || activeProfile?.baudRate || 115200,
        });
        setMachineStatusUI(res.state?.status || 'Idle');
        log(`Auto-connected (${lc.kind}: ${lc.target})`);
      } catch (err) {
        log(`Auto-connect skipped (${lc.target}): ${(err as Error).message}`);
      }
    }
  }
});

setInterval(async () => {
  if (!wantAutoReconnect || currentMachineStatus !== 'Disconnected' || reconnectInFlight || !activeProfile?.target) {
    return;
  }
  const kind = activeProfile.connectionKind || 'serial';
  const target = activeProfile.target.trim();
  if (!target) return;
  reconnectInFlight = true;
  try {
    const res = await postJSON('/api/machine/connect', {
      sessionId,
      profileId: activeProfile.id,
      kind,
      target,
      baudRate: activeProfile.baudRate || 115200,
    });
    setMachineStatusUI(res.state?.status || 'Idle');
    log(`Reconnected to ${activeProfile.name} (${kind}: ${target})`);
  } catch {
    // Machine still offline; try again on next interval.
  } finally {
    reconnectInFlight = false;
  }
}, 5000);

interface ImportedShape {
  id: string;
  layer: string;
  color: string;
  points?: { x: number; y: number }[];
}

let importedShapes: ImportedShape[] = [];
let originalShapes: ImportedShape[] = [];

function resetTransformInputs(): void {
  setVal('tr-scale', 1);
  setVal('tr-rot', 0);
  setVal('tr-tx', 0);
  setVal('tr-ty', 0);
  (document.getElementById('tr-mirrorx') as HTMLInputElement).checked = false;
  (document.getElementById('tr-mirrory') as HTMLInputElement).checked = false;
  (document.getElementById('tr-align') as HTMLInputElement).checked = false;
}

function isHiddenByDefaultLayer(layer: string, color: string): boolean {
  const l = (layer || '').toLowerCase();
  const c = (color || '').toLowerCase();
  if (l === '#ffffff' || l === '#ffffffff' || c === '#ffffff' || c === '#ffffffff') {
    return true;
  }
  if (/^#[0-9a-f]{8}$/.test(l)) {
    const alpha = parseInt(l.slice(7, 9), 16);
    if (alpha < 0x40) return true;
  }
  return false;
}

function renderLayerCheckboxes(shapes: ImportedShape[]): void {
  const container = document.getElementById('cam-layers')!;
  const groups = new Map<string, { key: string; label: string; count: number; white: boolean }>();
  for (const sh of shapes) {
    const key = `${sh.layer || 'default'}|${sh.color || '#000000'}`;
    const existing = groups.get(key);
    if (existing) {
      existing.count++;
    } else {
      const label = sh.layer ? `${sh.layer} (${sh.color})` : sh.color;
      groups.set(key, { key, label, count: 1, white: isHiddenByDefaultLayer(sh.layer, sh.color) });
    }
  }
  container.innerHTML = Array.from(groups.values())
    .map(
      (g) => `<label style="display:flex; align-items:center; gap:6px; cursor:pointer;">
        <input type="checkbox" class="cam-layer-chk" value="${escapeHTML(g.key)}" ${g.white ? '' : 'checked'} style="width:auto;" />
        <span>${escapeHTML(g.label)} (${g.count})</span>
      </label>`
    )
    .join('');
}

designViewport.setStockVisible(false);
runViewport.setStockVisible(false);
simViewport.setPathsVisible(false);
document.getElementById('design-chk-rapids')!.addEventListener('change', (ev) => {
  designViewport.setRapidsVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('sim-chk-rapids')!.addEventListener('change', (ev) => {
  simViewport.setPathsVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('run-chk-rapids')!.addEventListener('change', (ev) => {
  runViewport.setRapidsVisible((ev.target as HTMLInputElement).checked);
});

let rasterBase64 = '';
let currentSourcePath = '';

async function importVectorContent(format: 'svg' | 'dxf', content: string, label: string): Promise<void> {
  rasterBase64 = '';
  designInUse = true;
  setDesignFileKind('vector');
  document.getElementById('design-summary')!.textContent = 'Imported — click Generate Toolpath';
  try {
    const doc = await postJSON('/api/cam/import', { format, content, dpi: 96, unitScaleMm: 1 });
    originalShapes = doc.shapes || [];
    importedShapes = originalShapes;
    resetTransformInputs();
    renderLayerCheckboxes(importedShapes);
    log(`Imported ${importedShapes.length} shapes from ${label} (${doc.widthMm.toFixed(1)}x${doc.heightMm.toFixed(1)}mm)`);
    if (Array.isArray(doc.warnings)) {
      for (const w of doc.warnings) log(`⚠ Warning: ${w}`);
      document.getElementById('design-bounds-badge')!.textContent =
        doc.warnings.length > 0 ? `⚠ ${doc.warnings[0]}` : 'Import OK';
    }
  } catch (err) {
    log(`Import error: ${(err as Error).message}`);
  }
  updateControlStates();
}

document.getElementById('btn-reload-source')!.addEventListener('click', async () => {
  if (!inspectedSourceData) return;
  if (designInUse && !window.confirm('Design / CAM already has a file open. Replace it with the source file?')) {
    return;
  }
  currentSourcePath = inspectedSourceData.sourcePath || inspectedSourceData.fileName;
  designViewport.clear();
  if (inspectedSourceData.format === 'svg' || inspectedSourceData.format === 'dxf') {
    await importVectorContent(
      inspectedSourceData.format as 'svg' | 'dxf',
      inspectedSourceData.content || '',
      inspectedSourceData.fileName
    );
  } else if (inspectedSourceData.format === 'raster') {
    importedShapes = [];
    rasterBase64 = inspectedSourceData.imageBase64 || '';
    designInUse = true;
    setDesignFileKind('raster');
    document.getElementById('design-summary')!.textContent = 'Loaded image — click Generate Relief';
    log(`Reloaded raster source: ${inspectedSourceData.fileName}`);
  }
});

function setDesignFileKind(kind: 'none' | 'vector' | 'raster' | 'mesh'): void {
  document.getElementById('design-hint')!.style.display = kind === 'none' ? 'block' : 'none';
  document.getElementById('cam-vector-fields')!.style.display = kind === 'vector' ? 'flex' : 'none';
  document.getElementById('cam-transform-card')!.style.display = kind !== 'none' ? 'flex' : 'none';
  document.getElementById('cam-vector-params')!.style.display = (kind === 'vector' || kind === 'raster') ? 'flex' : 'none';
  document.getElementById('cam-vector-only-params')!.style.display = kind === 'vector' ? 'flex' : 'none';
  document.getElementById('cam-raster-only-params')!.style.display = kind === 'raster' ? 'flex' : 'none';
  document.getElementById('cam-raster-fields')!.style.display = kind === 'raster' ? 'flex' : 'none';
  document.getElementById('cam-mesh-fields')!.style.display = kind === 'mesh' ? 'flex' : 'none';
  document.getElementById('btn-design-generate')!.style.display = kind !== 'none' ? 'block' : 'none';
  const paramsHint = document.getElementById('design-params-hint')!;
  if (kind === 'none') {
    paramsHint.textContent = 'Parameters appear here once a design file is selected.';
    paramsHint.style.display = 'block';
  } else if (kind === 'mesh') {
    paramsHint.textContent = 'Configure 3D cutter geometry & DropCutter/Waterline parameters on the left.';
    paramsHint.style.display = 'block';
  } else {
    paramsHint.style.display = 'none';
  }
  updateControlStates();
}

const designFilters: NativeFileFilter[] = [
  { displayName: 'Design Files (*.svg, *.dxf, *.png, *.jpg, *.stl, *.obj)', pattern: '*.svg;*.dxf;*.png;*.jpg;*.jpeg;*.stl;*.obj' },
  { displayName: 'All Files (*.*)', pattern: '*.*' },
];

async function loadDesignPayload(
  sourcePath: string,
  fileName: string,
  textContent?: string,
  base64Content?: string
): Promise<void> {
  if (!fileName || fileName === 'No file selected') {
    setDesignFileKind('none');
    return;
  }
  await withBusy(`Loading ${fileName}…`, async () => {
    currentSourcePath = sourcePath;
  document.getElementById('design-file-label')!.textContent = fileName;
  const lower = fileName.toLowerCase();
  designViewport.clear();
  (document.getElementById('design-gcode') as HTMLTextAreaElement).value = '';
  const ap = activeProject();
  if (ap) {
    ap.sourceName = fileName;
    ap.sourcePath = sourcePath;
    ap.sourceContent = textContent || '';
    ap.rasterBase64 = base64Content || '';
    ap.dirty = true;
  }

  if (lower.endsWith('.svg') || lower.endsWith('.dxf')) {
    if (ap) ap.sourceKind = 'vector';
    renderProjectTabs();
    const format = lower.endsWith('.dxf') ? 'dxf' : 'svg';
    await importVectorContent(format, textContent || '', fileName);
    return;
  }

  if (lower.endsWith('.png') || lower.endsWith('.jpg') || lower.endsWith('.jpeg')) {
    if (ap) ap.sourceKind = 'raster';
    renderProjectTabs();
    importedShapes = [];
    designInUse = true;
    rasterBase64 = base64Content || '';
    if (rasterBase64) {
      const img = new Image();
      img.onload = () => {
        if (img.naturalWidth > 0 && img.naturalHeight > 0) {
          const w = valNum('raster-width', 100);
          setVal('raster-height', Math.max(1, Math.round(w * (img.naturalHeight / img.naturalWidth))));
        }
      };
      img.src = `data:image/png;base64,${rasterBase64}`;
    }
    const finishTool = loadedTools.find((t) => t.id === rasterToolSelect.value);
    if (finishTool) applyCamTool(finishTool);
    setDesignFileKind('raster');
    document.getElementById('design-summary')!.textContent = 'Loaded image — click Generate Relief';
    log(`Loaded raster image: ${fileName}`);
    updateControlStates();
    return;
  }

  if (lower.endsWith('.stl') || lower.endsWith('.obj')) {
    if (ap) ap.sourceKind = 'mesh';
    renderProjectTabs();
    importedShapes = [];
    designInUse = true;
    setDesignFileKind('mesh');
    try {
      const res = await postJSON('/api/cam/mesh-import', {
        fileName,
        dataBase64: base64Content || '',
        textContent: textContent || '',
        scale: 1,
      });
      const dx = (res.max.x - res.min.x).toFixed(1);
      const dy = (res.max.y - res.min.y).toFixed(1);
      const dz = (res.max.z - res.min.z).toFixed(1);
      document.getElementById('mesh-info')!.textContent = `${res.triangleCount} triangles (${dx}x${dy}x${dz}mm)`;
      document.getElementById('design-summary')!.textContent = `Loaded 3D mesh — click Generate 3D Toolpath`;
      document.getElementById('design-bounds-badge')!.textContent = `Mesh ${dx}x${dy}x${dz}mm`;
      log(`Loaded 3D mesh ${fileName}: ${res.triangleCount} triangles (${dx}x${dy}x${dz}mm)`);
    } catch (err) {
      log(`3D mesh import error: ${(err as Error).message}`);
    }
    updateControlStates();
    return;
  }

  setDesignFileKind('none');
  log(`Unsupported design file type: ${fileName}`);
  });
}

const designFileInput = document.getElementById('design-file') as HTMLInputElement;
document.getElementById('btn-design-choose-file')!.addEventListener('click', async () => {
  try {
    const res = await openNativeFile('design', 'Open Design File', designFilters);
    if (!res.supported) {
      designFileInput.click();
      return;
    }
    if (!res.canceled) {
      await loadDesignPayload(
        res.path || res.fileName || '',
        res.fileName || 'design',
        res.content,
        res.base64
      );
    }
  } catch (err) {
    log(`Open design failed: ${(err as Error).message}`);
  }
});

designFileInput.addEventListener('change', async (ev) => {
  const file = (ev.target as HTMLInputElement).files?.[0];
  if (!file) {
    currentSourcePath = '';
    document.getElementById('design-file-label')!.textContent = 'No file selected';
    setDesignFileKind('none');
    return;
  }
  const sourcePath = (file as File & { path?: string }).path || file.name;
  const lower = file.name.toLowerCase();
  await withBusy(`Loading ${file.name}…`, async () => {
    if (lower.endsWith('.png') || lower.endsWith('.jpg') || lower.endsWith('.jpeg') || lower.endsWith('.stl')) {
      const b64 = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          const res = String(reader.result || '');
          const comma = res.indexOf(',');
          resolve(comma >= 0 ? res.slice(comma + 1) : res);
        };
        reader.onerror = () => reject(reader.error || new Error('Failed to read file'));
        reader.readAsDataURL(file);
      });
      await loadDesignPayload(sourcePath, file.name, undefined, b64);
      return;
    }
    await loadDesignPayload(sourcePath, file.name, await file.text());
  });
});

async function generateVectorToolpath(): Promise<void> {
  const baseShapes = originalShapes.length > 0 ? originalShapes : importedShapes;
  if (baseShapes.length === 0) {
    log('Import an SVG or DXF file first');
    return;
  }
  const activeKeys = new Set(
    Array.from(document.querySelectorAll<HTMLInputElement>('.cam-layer-chk:checked')).map((el) => el.value)
  );
  let selectedShapes = baseShapes.filter((s) =>
    activeKeys.has(`${s.layer || 'default'}|${s.color || '#000000'}`)
  );
  if (selectedShapes.length === 0) {
    log('Select at least one layer/color to cut');
    return;
  }

  const trScale = valNum('tr-scale', 1);
  const trRot = valNum('tr-rot', 0);
  const trTx = valNum('tr-tx', 0);
  const trTy = valNum('tr-ty', 0);
  const trMirrorX = (document.getElementById('tr-mirrorx') as HTMLInputElement).checked;
  const trMirrorY = (document.getElementById('tr-mirrory') as HTMLInputElement).checked;
  const trAlign = (document.getElementById('tr-align') as HTMLInputElement).checked;

  if (trScale !== 1 || trRot !== 0 || trTx !== 0 || trTy !== 0 || trMirrorX || trMirrorY || trAlign) {
    try {
      const tRes = await postJSON('/api/cam/transform', {
        shapes: selectedShapes,
        transform: {
          scaleX: trScale,
          scaleY: trScale,
          rotateDeg: trRot,
          translateX: trTx,
          translateY: trTy,
          mirrorX: trMirrorX,
          mirrorY: trMirrorY,
          alignOrigin: trAlign,
        },
      }, 'Transforming vector model…');
      selectedShapes = tRes.shapes || selectedShapes;
    } catch (err) {
      log(`Transform error: ${(err as Error).message}`);
      return;
    }
  }
  const opVal = (document.getElementById('cam-op') as HTMLSelectElement).value;
  const depth = parseFloat((document.getElementById('cam-depth') as HTMLInputElement).value) || 3;
  const selectedTool = loadedTools.find((t) => t.id === camToolSelect.value);
  const diam = selectedTool?.diameterMm ?? 6.35;
  const feed = parseFloat((document.getElementById('cam-feed') as HTMLInputElement).value) || 800;
  const plunge = parseFloat((document.getElementById('cam-plunge') as HTMLInputElement).value) || 200;
  const stepdown = parseFloat((document.getElementById('cam-stepdown') as HTMLInputElement).value) || Math.min(depth, 3);
  const tabCount = parseInt((document.getElementById('cam-tab-count') as HTMLInputElement).value, 10) || 0;
  const tabWidth = parseFloat((document.getElementById('cam-tab-width') as HTMLInputElement).value) || 4;
  const rampLengthMm = parseFloat((document.getElementById('cam-ramp') as HTMLInputElement).value) || 0;

  const shapeIds = selectedShapes.map((s) => s.id);
  const kind =
    opVal === 'pocket'
      ? 'pocket'
      : opVal === 'facing'
        ? 'facing'
        : opVal === 'drill'
          ? 'drill'
          : opVal === 'vcarve'
            ? 'vcarve'
            : 'profile';
  const profileSide =
    opVal === 'profile-inside' ? 'inside' : opVal === 'profile-on' ? 'on' : 'outside';
  const climb = (document.getElementById('cam-climb') as HTMLInputElement).checked;
  const restRoughDiamMm = parseFloat((document.getElementById('cam-rest-diam') as HTMLInputElement).value) || 0;
  const fillet = (document.getElementById('cam-fillet') as HTMLSelectElement).value;

  let facingW = 0;
  let facingH = 0;
  if (kind === 'facing') {
    let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
    for (const sh of selectedShapes) {
      for (const p of sh.points || []) {
        if (p.x < minX) minX = p.x;
        if (p.x > maxX) maxX = p.x;
        if (p.y < minY) minY = p.y;
        if (p.y > maxY) maxY = p.y;
      }
    }
    if (Number.isFinite(minX) && maxX > minX && maxY > minY) {
      facingW = maxX - minX;
      facingH = maxY - minY;
    } else {
      facingW = getActiveStock().widthX;
      facingH = getActiveStock().depthY;
    }
  }

  const safeZ = activeProfile?.safeZ ?? 10;

  try {
    const res = await postJSON('/api/cam/generate', {
      sourcePath: currentSourcePath,
      job: {
        safeZ,
        shapes: selectedShapes,
        operations: [{
          kind,
          profileSide,
          shapeIds,
          widthMm: facingW,
          heightMm: facingH,
          targetDepthMm: depth,
          rampLengthMm,
          climb,
          restRoughDiamMm,
          fillet,
          tabs: tabCount > 0 ? { count: tabCount, widthMm: tabWidth, heightMm: Math.min(depth * 0.5, 2) } : undefined,
          tool: {
            number: selectedTool?.number ?? 1,
            name: selectedTool?.name ?? `${diam}mm`,
            type: selectedTool?.type ?? 'flat',
            diameterMm: diam,
            fluteLengthMm: selectedTool?.fluteLengthMm ?? 20,
            angleDeg: selectedTool?.angleDeg ?? 0,
            stepdownMm: stepdown,
            stepoverPct: selectedTool?.stepoverPct ?? 50,
            feedMmPerMin: feed,
            plungeMmPerMin: plunge,
            spindleRpm: selectedTool?.spindleRpm ?? 14000,
          },
        }],
      },
      stock: getActiveStock(),
    });
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = res.gcode;
    applyDesignSimulation(res.simulation, 'Toolpath Ready');
    log(`Generated ${countLines(res.gcode)} lines of G-code`);
    markActiveProjectDirty();
    updateControlStates();
  } catch (err) {
    log(`CAM error: ${(err as Error).message}`);
  }
}

async function generateRasterToolpath(): Promise<void> {
  if (!rasterBase64) {
    log('Choose a PNG or JPEG height-map image first');
    return;
  }
  const widthMm = parseFloat((document.getElementById('raster-width') as HTMLInputElement).value) || 100;
  const heightMm = parseFloat((document.getElementById('raster-height') as HTMLInputElement).value) || widthMm;
  const maxDepthMm = parseFloat((document.getElementById('raster-depth') as HTMLInputElement).value) || 6;
  const invert = (document.getElementById('raster-invert') as HTMLInputElement).checked;

  const finishTool = loadedTools.find((t) => t.id === rasterToolSelect.value);
  const safeZ = activeProfile?.safeZ ?? 10;
  const finishDiam = finishTool?.diameterMm ?? 3.0;
  const stepoverPct = Math.max(1, Math.min(100, valNum('raster-stepover-pct', finishTool?.stepoverPct ?? 15)));
  const stepoverMm = Math.max(0.2, finishDiam * (stepoverPct / 100));
  const feed = valNum('cam-feed', finishTool?.feedMmPerMin ?? 900);
  const plunge = valNum('cam-plunge', finishTool?.plungeMmPerMin ?? 250);
  const stepdown = Math.max(0.2, valNum('cam-stepdown', 3.0));
  const restDiam = Math.max(0, valNum('cam-rest-diam', 0));
  const skinAllowanceMm = Math.max(0, valNum('raster-skin', 0.5));
  const smoothRadius = Math.max(0, Math.round(valNum('raster-smooth', 1)));

  try {
    const res = await postJSON('/api/cam/raster', {
      sourcePath: currentSourcePath,
      imageBase64: rasterBase64,
      transform: {
        scaleX: valNum('tr-scale', 1),
        scaleY: valNum('tr-scale', 1),
        rotateDeg: valNum('tr-rot', 0),
        translateX: valNum('tr-tx', 0),
        translateY: valNum('tr-ty', 0),
        mirrorX: (document.getElementById('tr-mirrorx') as HTMLInputElement).checked,
        mirrorY: (document.getElementById('tr-mirrory') as HTMLInputElement).checked,
        alignOrigin: (document.getElementById('tr-align') as HTMLInputElement).checked,
      },
      options: { widthMm, heightMm, invert, smoothRadius },
      job: {
        safeZ,
        maxDepthMm,
        skinAllowanceMm,
        roughTool: restDiam > 0 ? {
          number: 2,
          diameterMm: restDiam,
          stepdownMm: stepdown,
          stepoverMm: Math.max(0.5, restDiam * 0.4),
          feedMmPerMin: feed,
          plungeMmPerMin: plunge,
          spindleRpm: finishTool?.spindleRpm ?? 16000,
        } : undefined,
        finishTool: {
          number: finishTool?.number ?? 1,
          diameterMm: finishDiam,
          stepdownMm: stepdown,
          stepoverMm,
          feedMmPerMin: feed,
          plungeMmPerMin: plunge,
          spindleRpm: finishTool?.spindleRpm ?? 16000,
        },
      },
    });
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = res.gcode;
    applyDesignSimulation(res.simulation, 'Relief Ready');
    log(`Generated ${countLines(res.gcode)} lines of relief G-code`);
    markActiveProjectDirty();
    updateControlStates();
  } catch (err) {
    log(`Raster CAM error: ${(err as Error).message}`);
  }
}

// --- TOOLS / WIZARDS ---
document.querySelectorAll<HTMLButtonElement>('.wiz-tab').forEach((btn) => {
  btn.addEventListener('click', () => {
    const wiz = btn.dataset.wiz!;
    document.querySelectorAll('.wiz-tab').forEach((b) => b.classList.toggle('active', b === btn));
    ['surfacing', 'calibration', 'squaring', 'leveler', 'postproc', 'rotary', 'stats'].forEach((p) => {
      document.getElementById(`wiz-pane-${p}`)!.style.display = p === wiz ? 'flex' : 'none';
    });
    if (wiz === 'stats') {
      void refreshStats();
    }
    toolsViewport.clear();
    toolsViewport.setHeightMap(null);
    document.getElementById('tools-summary')!.textContent = 'Ready';
    document.getElementById('tools-overlay')!.textContent = 'Tools / Wizards';
    (document.getElementById('tools-gcode') as HTMLTextAreaElement).value = '';
  });
});

// 1. Wasteboard Surfacing Wizard
document.getElementById('btn-wiz-surf-gen')!.addEventListener('click', async () => {
  const w = valNum('wiz-surf-w', 300);
  const h = valNum('wiz-surf-h', 300);
  const depth = valNum('wiz-surf-depth', 0.5);
  const stepover = valNum('wiz-surf-stepover', 60);
  const feed = valNum('wiz-surf-feed', 1500);
  const rpm = valNum('wiz-surf-rpm', 16000);
  const toolId = (document.getElementById('wiz-surf-tool') as HTMLSelectElement).value;
  const t = loadedTools.find((x) => x.id === toolId);
  const diam = t?.diameterMm ?? 25.4;
  const safeZ = activeProfile?.safeZ ?? 10;
  try {
    const res = await postJSON('/api/cam/generate', {
      job: {
        safeZ,
        shapes: [],
        operations: [{
          kind: 'facing',
          widthMm: w,
          heightMm: h,
          targetDepthMm: depth,
          tool: {
            number: t?.number ?? 1,
            name: t?.name ?? `Surfacing ${diam}mm`,
            type: t?.type ?? 'surfacing',
            diameterMm: diam,
            fluteLengthMm: t?.fluteLengthMm ?? 12,
            angleDeg: 0,
            stepdownMm: depth,
            stepoverPct: stepover,
            feedMmPerMin: feed,
            plungeMmPerMin: Math.max(100, feed * 0.25),
            spindleRpm: rpm,
          },
        }],
      },
      stock: { widthX: w, depthY: h, heightZ: Math.max(12, depth + 5), resolutionMm: Math.max(1, Math.max(w, h) / 150) },
    });
    (document.getElementById('tools-gcode') as HTMLTextAreaElement).value = res.gcode;
    toolsViewport.renderSimulation(res.simulation);
    document.getElementById('tools-summary')!.textContent = `Surfacing ${w}x${h}mm | Est: ${formatDuration(res.simulation?.totalDurationSec ?? 0)}`;
    document.getElementById('tools-overlay')!.textContent = 'Surfacing Pass Ready';
    log(`Generated wasteboard surfacing pass (${countLines(res.gcode)} lines)`);
  } catch (err) {
    log(`Surfacing wizard error: ${(err as Error).message}`);
  }
});

async function pushToolsGCode(target: 'sim' | 'run'): Promise<void> {
  const gcode = (document.getElementById('tools-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) return;
  if (target === 'sim') {
    await pushToSimulate(gcode);
  } else {
    await loadRunGCode(gcode);
    setMode('run');
  }
}

document.getElementById('btn-wiz-surf-sim')!.addEventListener('click', () => void pushToolsGCode('sim'));
document.getElementById('btn-wiz-surf-run')!.addEventListener('click', () => void pushToolsGCode('run'));

// 2. Steps/mm Calibration Wizard
function updateCalibrationCalc(): void {
  const cur = valNum('wiz-cal-cur', 80);
  const cmd = valNum('wiz-cal-cmd', 100);
  const meas = valNum('wiz-cal-meas', 100);
  const next = meas > 0 ? cur * (cmd / meas) : cur;
  document.getElementById('wiz-cal-result')!.innerHTML = `New Steps/mm: <strong>${next.toFixed(3)}</strong>`;
}
['wiz-cal-cur', 'wiz-cal-cmd', 'wiz-cal-meas'].forEach((id) =>
  document.getElementById(id)!.addEventListener('input', updateCalibrationCalc)
);

document.getElementById('btn-wiz-cal-read')!.addEventListener('click', async () => {
  const axis = (document.getElementById('wiz-cal-axis') as HTMLSelectElement).value;
  const settingId = axis === 'X' ? 100 : axis === 'Y' ? 101 : 102;
  try {
    const res = await fetch('/api/machine/settings');
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    const row = (data.settings as GrblSettingRow[]).find((r) => r.id === settingId);
    if (row) {
      setVal('wiz-cal-cur', row.value);
      updateCalibrationCalc();
      log(`Read $${settingId} = ${row.value}`);
    }
  } catch (err) {
    log(`Read steps/mm failed: ${(err as Error).message}`);
  }
});

document.getElementById('btn-wiz-cal-jog')!.addEventListener('click', async () => {
  const axis = (document.getElementById('wiz-cal-axis') as HTMLSelectElement).value;
  const cmd = valNum('wiz-cal-cmd', 100);
  try {
    await postJSON('/api/machine/jog', {
      sessionId,
      x: axis === 'X' ? cmd : 0,
      y: axis === 'Y' ? cmd : 0,
      z: axis === 'Z' ? cmd : 0,
      feed: 1200,
    });
    log(`Jogged ${axis} by ${cmd}mm`);
  } catch (err) {
    log(`Calibration jog error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-wiz-cal-apply')!.addEventListener('click', async () => {
  const axis = (document.getElementById('wiz-cal-axis') as HTMLSelectElement).value;
  const settingId = axis === 'X' ? 100 : axis === 'Y' ? 101 : 102;
  const cur = valNum('wiz-cal-cur', 80);
  const cmd = valNum('wiz-cal-cmd', 100);
  const meas = valNum('wiz-cal-meas', 100);
  if (meas <= 0) return;
  const next = Number((cur * (cmd / meas)).toFixed(3));
  try {
    const res = await fetch('/api/machine/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId, settings: { [String(settingId)]: next } }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    setVal('wiz-cal-cur', next);
    updateCalibrationCalc();
    log(`Updated $${settingId} = ${next} steps/mm`);
  } catch (err) {
    log(`Write steps/mm failed: ${(err as Error).message}`);
  }
});

// 3. Gantry XY Squaring Wizard
function updateSquaringCalc(): void {
  const a = valNum('wiz-sq-a', 300);
  const b = valNum('wiz-sq-b', 400);
  const c = valNum('wiz-sq-c', 500);
  const expected = Math.hypot(a, b);
  const errMM = c - expected;
  const cosTheta = Math.max(-1, Math.min(1, (a * a + b * b - c * c) / (2 * Math.max(1, a * b))));
  const angleDeg = (Math.acos(cosTheta) * 180) / Math.PI - 90;
  const advice =
    Math.abs(errMM) < 0.2
      ? 'Square!'
      : errMM > 0
        ? 'Angle > 90°: shift right Y-rail forward or left Y-rail back.'
        : 'Angle < 90°: shift right Y-rail back or left Y-rail forward.';
  document.getElementById('wiz-sq-result')!.textContent =
    `Expected C: ${expected.toFixed(2)} mm | Delta: ${errMM >= 0 ? '+' : ''}${errMM.toFixed(2)} mm (${angleDeg >= 0 ? '+' : ''}${angleDeg.toFixed(3)}°) — ${advice}`;
}
['wiz-sq-a', 'wiz-sq-b', 'wiz-sq-c'].forEach((id) =>
  document.getElementById(id)!.addEventListener('input', updateSquaringCalc)
);

// 4. Surface Height-Map Auto-Leveler
let hasHeightMap = false;
document.getElementById('btn-hm-from-gcode')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) {
    log('Load G-code in Run / Control first');
    return;
  }
  try {
    const insp = await postJSON('/api/gcode/inspect', { gcode, stock: getActiveStock() });
    const b = insp.bounds;
    if (b && b.maxX > b.minX && b.maxY > b.minY) {
      setVal('hm-minx', b.minX.toFixed(1));
      setVal('hm-maxx', b.maxX.toFixed(1));
      setVal('hm-miny', b.minY.toFixed(1));
      setVal('hm-maxy', b.maxY.toFixed(1));
    }
  } catch (err) {
    log(`Inspect error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-hm-scan')!.addEventListener('click', async () => {
  const statusEl = document.getElementById('hm-status')!;
  statusEl.textContent = 'Starting height-map scan...';
  try {
    const res = await postJSON('/api/heightmap/probe', {
      sessionId,
      config: {
        minX: valNum('hm-minx', 0),
        maxX: valNum('hm-maxx', 100),
        minY: valNum('hm-miny', 0),
        maxY: valNum('hm-maxy', 100),
        cols: Math.max(2, Math.round(valNum('hm-cols', 5))),
        rows: Math.max(2, Math.round(valNum('hm-rows', 5))),
        safeZ: valNum('hm-safez', 5),
        maxTravelMm: valNum('hm-travel', 20),
        feedMmPerMin: valNum('hm-feed', 100),
      },
    });
    toolsViewport.setHeightMap(res.grid);
    hasHeightMap = true;
    updateControlStates();
    statusEl.textContent = `Scanned ${res.grid.cols}x${res.grid.rows} height-map.`;
    document.getElementById('tools-overlay')!.textContent = `Height-Map (${res.grid.cols}x${res.grid.rows})`;
    log(statusEl.textContent);
  } catch (err) {
    statusEl.textContent = `Scan failed: ${(err as Error).message}`;
    log(statusEl.textContent);
  }
});

document.getElementById('btn-hm-load')!.addEventListener('click', () => {
  (document.getElementById('hm-file-input') as HTMLInputElement).click();
});
document.getElementById('hm-file-input')!.addEventListener('change', async (ev) => {
  const file = (ev.target as HTMLInputElement).files?.[0];
  if (!file) return;
  try {
    await withBusy(`Loading ${file.name}…`, async () => {
      const xyz = await file.text();
      const res = await postJSON('/api/heightmap/import', { xyz }, 'Importing height-map…');
      toolsViewport.setHeightMap(res.grid);
      hasHeightMap = true;
      updateControlStates();
      document.getElementById('hm-status')!.textContent = `Loaded ${file.name} (${res.grid.cols}x${res.grid.rows}).`;
      document.getElementById('tools-overlay')!.textContent = `Height-Map (${res.grid.cols}x${res.grid.rows})`;
    });
  } catch (err) {
    log(`Height-map load error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-hm-save')!.addEventListener('click', async () => {
  try {
    const res = await fetch('/api/heightmap/export');
    if (!res.ok) throw new Error('No height-map loaded');
    const txt = await res.text();
    downloadFallback('heightmap.xyz', txt);
  } catch (err) {
    log(`Height-map export error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-hm-clear')!.addEventListener('click', async () => {
  await fetch('/api/heightmap', { method: 'DELETE' });
  toolsViewport.setHeightMap(null);
  hasHeightMap = false;
  updateControlStates();
  document.getElementById('hm-status')!.textContent = 'Height-map cleared.';
});

document.getElementById('btn-hm-apply')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) {
    log('Load G-code in Run / Control first');
    return;
  }
  try {
    const res = await postJSON('/api/heightmap/apply', { gcode, segmentMaxMm: 3.0 });
    await loadRunGCode(res.gcode);
    document.getElementById('hm-status')!.textContent = 'Applied height-map Z-compensation to Run G-Code.';
    log('Applied height-map Z-compensation to Run G-Code.');
    setMode('run');
  } catch (err) {
    log(`Apply height-map error: ${(err as Error).message}`);
  }
});

// --- 3D MESH CAM, TEXT, TRANSFORM & POST-PROCESSING ---
async function generateMeshToolpath(): Promise<void> {
  try {
    const res = await postJSON('/api/cam/mesh-generate', {
      sourcePath: currentSourcePath,
      transform: {
        scaleX: valNum('tr-scale', 1),
        scaleY: valNum('tr-scale', 1),
        rotateDeg: valNum('tr-rot', 0),
        translateX: valNum('tr-tx', 0),
        translateY: valNum('tr-ty', 0),
        mirrorX: (document.getElementById('tr-mirrorx') as HTMLInputElement).checked,
        mirrorY: (document.getElementById('tr-mirrory') as HTMLInputElement).checked,
        alignOrigin: (document.getElementById('tr-align') as HTMLInputElement).checked,
      },
      strategy: (document.getElementById('mesh-strategy') as HTMLSelectElement).value,
      cutter: {
        type: (document.getElementById('mesh-cutter-type') as HTMLSelectElement).value,
        radiusMm: valNum('mesh-radius', 3),
        cornerRadiusMm: valNum('mesh-corner-r', 1),
      },
      stepoverMm: valNum('mesh-stepover', 2),
      stepdownMm: valNum('mesh-stepdown', 2),
      safeZ: activeProfile?.safeZ ?? 10,
      feedMmPerMin: valNum('mesh-feed', 1200),
      plungeMmPerMin: Math.max(150, valNum('mesh-feed', 1200) * 0.25),
      spindleRpm: valNum('mesh-rpm', 14000),
    });
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = res.gcode;
    applyDesignSimulation(res.simulation, '3D Toolpath Ready');
    log(`Generated ${countLines(res.gcode)} lines of 3D mesh G-code`);
    markActiveProjectDirty();
    updateControlStates();
  } catch (err) {
    log(`3D mesh CAM error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-design-generate')!.addEventListener('click', async () => {
  const kind = activeProject()?.sourceKind ?? 'none';
  if (kind === 'vector') {
    await generateVectorToolpath();
  } else if (kind === 'raster') {
    await generateRasterToolpath();
  } else if (kind === 'mesh') {
    await generateMeshToolpath();
  }
});

document.getElementById('btn-tile-run')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) return;
  try {
    const res = await postJSON('/api/gcode/tile', {
      gcode,
      config: {
        tileWidthMm: valNum('tile-w', 200),
        tileHeightMm: valNum('tile-h', 200),
        overlapMm: valNum('tile-overlap', 0),
        safeZ: activeProfile?.safeZ ?? 10,
        rezeroOrigin: (document.getElementById('tile-rezero') as HTMLInputElement).checked,
      },
    });
    const tiles = res.tiles as { col: number; row: number; gcode: string }[];
    const list = document.getElementById('tile-list')!;
    list.innerHTML = '';
    tiles.forEach((tile, idx) => {
      const btn = document.createElement('button');
      btn.className = 'btn btn-icon';
      btn.textContent = `Load Tile ${idx + 1} (C${tile.col}, R${tile.row})`;
      btn.addEventListener('click', async () => {
        await loadRunGCode(tile.gcode);
        setMode('run');
      });
      list.appendChild(btn);
    });
    document.getElementById('postproc-status')!.textContent = `Split into ${tiles.length} non-empty tile(s).`;
    log(`Tiled Run G-code into ${tiles.length} tile(s).`);
  } catch (err) {
    log(`Tiling error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-backlash-apply')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();
  if (!gcode) return;
  try {
    const res = await postJSON('/api/gcode/backlash', {
      gcode,
      config: {
        xMm: valNum('bl-x', 0),
        yMm: valNum('bl-y', 0),
        zMm: valNum('bl-z', 0),
      },
    });
    await loadRunGCode(res.gcode);
    document.getElementById('postproc-status')!.textContent = 'Applied backlash compensation to Run G-Code.';
    log('Applied backlash compensation to Run G-Code.');
    setMode('run');
  } catch (err) {
    log(`Backlash error: ${(err as Error).message}`);
  }
});

// --- PRIORITY 4: ROTARY, GAMEPAD, REMOTE, SD CARD, STATS & DIAGNOSTICS ---
document.querySelectorAll<HTMLButtonElement>('[data-jog-a]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const dir = parseFloat(btn.dataset.jogA || '1');
    postJSON('/api/machine/jog', { sessionId, a: dir * 15, feed: 1200 }).catch((e) => log(e.message));
  });
});

document.getElementById('btn-run-probe-rotary')!.addEventListener('click', async () => {
  const msg = document.getElementById('probe-modal-msg')!;
  msg.textContent = 'Probing rotary Y centerline...';
  try {
    const res = await postJSON('/api/machine/probe-rotary', {
      sessionId,
      config: {
        approxDiamMm: valNum('prb-r-diam', 50),
        probeDiameterMm: valNum('prb-r-probe', 6.35),
        dropZ: valNum('prb-r-drop', 10),
        feedMmPerMin: 100,
      },
    });
    msg.textContent = `Rotary Y centerline zeroed at MPos Y=${res.midY.toFixed(3)}mm.`;
    log(msg.textContent);
  } catch (err) {
    msg.textContent = `Rotary probe error: ${(err as Error).message}`;
    log(msg.textContent);
  }
});

document.getElementById('btn-sd-list')!.addEventListener('click', async () => {
  try {
    await fetch('/api/machine/sd');
    log('Requested grblHAL SD file list ($F) — check console output.');
  } catch (err) {
    log(`SD query error: ${(err as Error).message}`);
  }
});

// Gamepad polling (10Hz) for XYZA jogging & Hold/Resume
let gamepadTimer: number | null = null;
document.getElementById('chk-gamepad')!.addEventListener('change', (ev) => {
  const on = (ev.target as HTMLInputElement).checked;
  if (on && gamepadTimer === null) {
    gamepadTimer = window.setInterval(() => {
      if (currentMachineStatus !== 'Idle') return;
      const pads = navigator.getGamepads ? navigator.getGamepads() : [];
      const pad = pads?.[0];
      if (!pad) return;
      const dz = 0.25;
      const ax = Math.abs(pad.axes[0] || 0) > dz ? pad.axes[0] : 0;
      const ay = Math.abs(pad.axes[1] || 0) > dz ? -(pad.axes[1] || 0) : 0;
      const az = Math.abs(pad.axes[3] || 0) > dz ? -(pad.axes[3] || 0) : 0;
      if (ax !== 0 || ay !== 0 || az !== 0) {
        void postJSON('/api/machine/jog', {
          sessionId,
          x: ax * jogStep,
          y: ay * jogStep,
          z: az * jogStep,
          feed: 1200,
        }).catch(() => {});
      }
      if (pad.buttons[8]?.pressed) {
        void postJSON('/api/machine/realtime', { sessionId, cmd: 'hold' }).catch(() => {});
      } else if (pad.buttons[9]?.pressed) {
        void postJSON('/api/machine/realtime', { sessionId, cmd: 'resume' }).catch(() => {});
      }
    }, 120);
    log('Gamepad jog polling enabled (Left stick: XY, Right stick Y: Z).');
  } else if (!on && gamepadTimer !== null) {
    clearInterval(gamepadTimer);
    gamepadTimer = null;
    log('Gamepad jog polling disabled.');
  }
});

// Remote / Stream Deck Pairing Modal
const remoteModal = document.getElementById('remote-modal')!;
document.getElementById('btn-remote-qr')!.addEventListener('click', async () => {
  remoteModal.classList.add('open');
  try {
    const res = await fetch('/api/remote/info');
    const data = await res.json();
    const urls = (data.urls as string[]) || [];
    document.getElementById('remote-url-box')!.innerHTML = urls
      .map((u) => `<div><a href="${escapeHTML(u)}" target="_blank" style="color:var(--accent);">${escapeHTML(u)}</a></div>`)
      .join('');
    document.getElementById('remote-qr-svg')!.innerHTML =
      `<div style="padding:8px 14px; color:#111; font-size:12px; font-weight:600;">Scan / Open: ${escapeHTML(data.primaryUrl)}</div>`;
  } catch (err) {
    document.getElementById('remote-url-box')!.textContent = `Error: ${(err as Error).message}`;
  }
});
['remote-modal-close', 'remote-modal-done'].forEach((id) =>
  document.getElementById(id)!.addEventListener('click', () => remoteModal.classList.remove('open'))
);

// Rotary Surfacing Wizard
document.getElementById('btn-rot-gen')!.addEventListener('click', async () => {
  try {
    const res = await postJSON('/api/cam/rotary-surfacing', {
      config: {
        lengthXMm: valNum('rot-len', 120),
        startDiamMm: valNum('rot-startd', 54),
        targetDiamMm: valNum('rot-targetd', 50),
        stepdownMm: valNum('rot-stepdown', 2),
        stepoverMm: valNum('rot-stepover', 4),
        toolDiamMm: valNum('rot-tool', 6.35),
        feedMmPerMin: valNum('rot-feed', 800),
        spindleRpm: valNum('rot-rpm', 14000),
        safeZ: activeProfile?.safeZ ?? 35,
      },
    });
    (document.getElementById('tools-gcode') as HTMLTextAreaElement).value = res.gcode;
    toolsViewport.renderSimulation(res.simulation);
    document.getElementById('tools-summary')!.textContent = `G93 Rotary Surfacing | Est: ${formatDuration(res.simulation?.totalDurationSec ?? 0)}`;
    document.getElementById('tools-overlay')!.textContent = 'Rotary Surfacing Ready';
    log(`Generated G93 rotary surfacing (${countLines(res.gcode)} lines)`);
  } catch (err) {
    log(`Rotary surfacing error: ${(err as Error).message}`);
  }
});
document.getElementById('btn-rot-sim')!.addEventListener('click', () => void pushToolsGCode('sim'));
document.getElementById('btn-rot-run')!.addEventListener('click', () => void pushToolsGCode('run'));

// Stats & Diagnostics
async function refreshStats(): Promise<void> {
  try {
    const res = await fetch('/api/stats');
    const s = await res.json();
    document.getElementById('stats-summary')!.innerHTML =
      `Total Jobs: <strong>${s.totalJobs ?? 0}</strong> | Total Run Hours: <strong>${(s.totalRunHours ?? 0).toFixed(2)} hrs</strong>`;

    const maintEl = document.getElementById('stats-maint-list')!;
    maintEl.innerHTML = '';
    for (const m of s.maintenance || []) {
      const dueIn = m.intervalHours - ((s.totalRunHours || 0) - (m.lastResetHours || 0));
      const row = document.createElement('div');
      row.className = 'cfg-item';
      row.innerHTML = `<span>${escapeHTML(m.name)} (${dueIn <= 0 ? '<strong style="color:#ef4444">DUE</strong>' : `${dueIn.toFixed(1)}h left`})</span>`;
      const btn = document.createElement('button');
      btn.className = 'btn btn-icon';
      btn.textContent = 'Reset';
      btn.addEventListener('click', async () => {
        await postJSON('/api/stats/maintenance', { id: m.id });
        await refreshStats();
      });
      row.appendChild(btn);
      maintEl.appendChild(row);
    }

    const histEl = document.getElementById('stats-history-list')!;
    const lines: string[] = [];
    for (const j of (s.jobs || []).slice(0, 15)) {
      lines.push(`[Job] ${j.fileName} (${j.status}, ${j.durationSec.toFixed(1)}s)`);
    }
    for (const a of (s.alarms || []).slice(0, 15)) {
      lines.push(`[Alarm:${a.code}] ${a.message}`);
    }
    histEl.textContent = lines.length > 0 ? lines.join('\n') : 'No job or alarm history yet.';
  } catch (err) {
    log(`Stats load error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-stats-refresh')!.addEventListener('click', () => void refreshStats());
document.getElementById('btn-diag-export')!.addEventListener('click', async () => {
  try {
    const res = await fetch('/api/diagnostics/export');
    const txt = await res.text();
    downloadFallback('cnc-diagnostics.json', txt);
    log('Exported cnc-diagnostics.json');
  } catch (err) {
    log(`Diagnostics export error: ${(err as Error).message}`);
  }
});
document.getElementById('btn-stats-clear')!.addEventListener('click', async () => {
  await fetch('/api/stats', { method: 'DELETE' });
  await refreshStats();
});

// --- MULTI-PROJECT WORKSPACE (.cncproj) ---
interface ProjectStock {
  shape: 'rectangle' | 'circle' | 'cylinder';
  widthX: number;
  depthY: number;
  thicknessZ: number;
  material: string;
  originXy: string;
  originZ: string;
}

interface ProjectWorkspace {
  id: string;
  name: string;
  filePath: string;
  dirty: boolean;
  stock: ProjectStock;
  sourceKind: 'none' | 'vector' | 'raster' | 'mesh';
  sourcePath: string;
  sourceName: string;
  sourceContent: string;
  rasterBase64: string;
  shapes: ImportedShape[];
  originalShapes: ImportedShape[];
  params: Record<string, any>;
  designGCode: string;
  simGCode: string;
  viewMode?: 'design' | 'sim';
  designSim?: SimResult | null;
  designSummary?: string;
  designBoundsBadge?: string;
  simSim?: SimResult | null;
  simSummary?: string;
  simBoundsBadge?: string;
  simPreflight?: string;
}

function makeDefaultProject(name = 'Untitled 1'): ProjectWorkspace {
  return {
    id: `proj-${Math.random().toString(36).slice(2, 9)}`,
    name,
    filePath: '',
    dirty: false,
    stock: {
      shape: 'rectangle',
      widthX: 200,
      depthY: 200,
      thicknessZ: 15,
      material: 'Plywood / Hardwood',
      originXy: 'front-left',
      originZ: 'top',
    },
    sourceKind: 'none',
    sourcePath: '',
    sourceName: '',
    sourceContent: '',
    rasterBase64: '',
    shapes: [],
    originalShapes: [],
    params: {},
    designGCode: '',
    simGCode: '',
    viewMode: 'design',
  };
}

let projects: ProjectWorkspace[] = [makeDefaultProject('Project 1')];
let activeProjectId = projects[0].id;
getActiveProjectDirty = () => Boolean(activeProject()?.dirty);

const initialMode = new URLSearchParams(location.search).get('remote') === '1' ? 'run' : 'design';
setMode(initialMode);
updateControlStates();

function activeProject(): ProjectWorkspace {
  return projects.find((p) => p.id === activeProjectId) || projects[0];
}

function applyStockOutlineToViewports(st: ProjectStock): void {
  designViewport.setStockOutline(st.shape, st.widthX, st.depthY, st.thicknessZ, st.originXy);
  simViewport.setStockOutline(st.shape, st.widthX, st.depthY, st.thicknessZ, st.originXy);
}

function syncStockInputsFromProject(p: ProjectWorkspace): void {
  setVal('proj-name-input', p.name || '');
  setVal('stock-shape', p.stock.shape);
  setVal('stock-origin', p.stock.originXy || 'front-left');
  setVal('stock-w', p.stock.widthX);
  setVal('stock-d', p.stock.depthY);
  setVal('stock-z', p.stock.thicknessZ);
  setVal('stock-mat', p.stock.material || '');
  applyStockOutlineToViewports(p.stock);
}

function captureParamsFromUI(): Record<string, any> {
  const checkedLayers = Array.from(document.querySelectorAll<HTMLInputElement>('.cam-layer-chk:checked')).map((el) => el.value);
  return {
    camToolId: camToolSelect.value,
    camOp: (document.getElementById('cam-op') as HTMLSelectElement).value,
    camDepth: valNum('cam-depth', 3),
    camFeed: valNum('cam-feed', 800),
    camPlunge: valNum('cam-plunge', 200),
    camStepdown: valNum('cam-stepdown', 3),
    camTabCount: valNum('cam-tab-count', 0),
    camTabWidth: valNum('cam-tab-width', 4),
    camRamp: valNum('cam-ramp', 0),
    camRestDiam: valNum('cam-rest-diam', 0),
    camFillet: (document.getElementById('cam-fillet') as HTMLSelectElement).value,
    camClimb: (document.getElementById('cam-climb') as HTMLInputElement).checked,
    checkedLayers,
    trScale: valNum('tr-scale', 1),
    trRot: valNum('tr-rot', 0),
    trTx: valNum('tr-tx', 0),
    trTy: valNum('tr-ty', 0),
    trMirrorX: (document.getElementById('tr-mirrorx') as HTMLInputElement).checked,
    trMirrorY: (document.getElementById('tr-mirrory') as HTMLInputElement).checked,
    trAlign: (document.getElementById('tr-align') as HTMLInputElement).checked,
    rasterToolId: rasterToolSelect.value,
    rasterWidth: valNum('raster-width', 100),
    rasterHeight: valNum('raster-height', 100),
    rasterDepth: valNum('raster-depth', 6),
    rasterInvert: (document.getElementById('raster-invert') as HTMLInputElement).checked,
    rasterStepoverPct: valNum('raster-stepover-pct', 15),
    rasterSkin: valNum('raster-skin', 0.5),
    rasterSmooth: valNum('raster-smooth', 1),
    meshStrategy: (document.getElementById('mesh-strategy') as HTMLSelectElement).value,
    meshCutterType: (document.getElementById('mesh-cutter-type') as HTMLSelectElement).value,
    meshRadius: valNum('mesh-radius', 3),
    meshCornerR: valNum('mesh-corner-r', 1),
    meshStepover: valNum('mesh-stepover', 2),
    meshStepdown: valNum('mesh-stepdown', 2),
    meshFeed: valNum('mesh-feed', 1200),
    meshRpm: valNum('mesh-rpm', 14000),
  };
}

function restoreParamsToUI(params?: Record<string, any>): void {
  if (!params || Object.keys(params).length === 0) return;
  if (params.camToolId && loadedTools.some((t) => t.id === params.camToolId)) setVal('cam-tool-select', params.camToolId);
  if (params.camOp) setVal('cam-op', params.camOp);
  if (params.camDepth != null) setVal('cam-depth', params.camDepth);
  if (params.camFeed != null) setVal('cam-feed', params.camFeed);
  if (params.camPlunge != null) setVal('cam-plunge', params.camPlunge);
  if (params.camStepdown != null) setVal('cam-stepdown', params.camStepdown);
  if (params.camTabCount != null) setVal('cam-tab-count', params.camTabCount);
  if (params.camTabWidth != null) setVal('cam-tab-width', params.camTabWidth);
  if (params.camRamp != null) setVal('cam-ramp', params.camRamp);
  if (params.camRestDiam != null) setVal('cam-rest-diam', params.camRestDiam);
  if (params.camFillet != null) setVal('cam-fillet', params.camFillet);
  (document.getElementById('cam-climb') as HTMLInputElement).checked = Boolean(params.camClimb);
  if (Array.isArray(params.checkedLayers)) {
    const allowed = new Set<string>(params.checkedLayers);
    document.querySelectorAll<HTMLInputElement>('.cam-layer-chk').forEach((chk) => {
      chk.checked = allowed.has(chk.value);
    });
  }
  if (params.trScale != null) setVal('tr-scale', params.trScale);
  if (params.trRot != null) setVal('tr-rot', params.trRot);
  if (params.trTx != null) setVal('tr-tx', params.trTx);
  if (params.trTy != null) setVal('tr-ty', params.trTy);
  (document.getElementById('tr-mirrorx') as HTMLInputElement).checked = Boolean(params.trMirrorX);
  (document.getElementById('tr-mirrory') as HTMLInputElement).checked = Boolean(params.trMirrorY);
  (document.getElementById('tr-align') as HTMLInputElement).checked = Boolean(params.trAlign);
  if (params.rasterToolId && loadedTools.some((t) => t.id === params.rasterToolId)) setVal('raster-tool-select', params.rasterToolId);
  if (params.rasterWidth != null) setVal('raster-width', params.rasterWidth);
  if (params.rasterHeight != null) setVal('raster-height', params.rasterHeight);
  if (params.rasterDepth != null) setVal('raster-depth', params.rasterDepth);
  (document.getElementById('raster-invert') as HTMLInputElement).checked = Boolean(params.rasterInvert);
  if (params.rasterStepoverPct != null) setVal('raster-stepover-pct', params.rasterStepoverPct);
  if (params.rasterSkin != null) setVal('raster-skin', params.rasterSkin);
  if (params.rasterSmooth != null) setVal('raster-smooth', params.rasterSmooth);
  if (params.meshStrategy) setVal('mesh-strategy', params.meshStrategy);
  if (params.meshCutterType) setVal('mesh-cutter-type', params.meshCutterType);
  if (params.meshRadius != null) setVal('mesh-radius', params.meshRadius);
  if (params.meshCornerR != null) setVal('mesh-corner-r', params.meshCornerR);
  if (params.meshStepover != null) setVal('mesh-stepover', params.meshStepover);
  if (params.meshStepdown != null) setVal('mesh-stepdown', params.meshStepdown);
  if (params.meshFeed != null) setVal('mesh-feed', params.meshFeed);
  if (params.meshRpm != null) setVal('mesh-rpm', params.meshRpm);
}

function saveActiveProjectFromUI(): void {
  const p = activeProject();
  if (!p) return;
  const typedName = (document.getElementById('proj-name-input') as HTMLInputElement).value.trim();
  if (typedName) p.name = typedName;
  p.stock = {
    shape: ((document.getElementById('stock-shape') as HTMLSelectElement).value as ProjectStock['shape']) || 'rectangle',
    originXy: (document.getElementById('stock-origin') as HTMLSelectElement).value || 'front-left',
    originZ: 'top',
    widthX: Math.max(1, valNum('stock-w', 200)),
    depthY: Math.max(1, valNum('stock-d', 200)),
    thicknessZ: Math.max(0.5, valNum('stock-z', 15)),
    material: (document.getElementById('stock-mat') as HTMLInputElement).value.trim(),
  };
  p.sourcePath = currentSourcePath;
  const rawLabel = document.getElementById('design-file-label')!.textContent || '';
  p.sourceName = rawLabel === 'No file selected' ? '' : rawLabel;
  p.shapes = importedShapes;
  p.originalShapes = originalShapes;
  p.rasterBase64 = rasterBase64;
  p.params = captureParamsFromUI();
  p.designGCode = (document.getElementById('design-gcode') as HTMLTextAreaElement).value;
  p.simGCode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value;
}

let lastSyncedDirty: boolean | null = null;
function syncDirtyStateToServer(): void {
  const anyDirty = projects.some((p) => p.dirty);
  if (anyDirty === lastSyncedDirty) return;
  lastSyncedDirty = anyDirty;
  void fetch('/api/projects/dirty', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ dirty: anyDirty }),
  }).catch(() => {});
}

function renderProjectTabs(): void {
  const bar = document.getElementById('proj-tabs')!;
  bar.innerHTML = '';
  for (const p of projects) {
    const tab = document.createElement('div');
    tab.className = `proj-tab${p.id === activeProjectId ? ' active' : ''}`;
    tab.title = p.filePath ? p.filePath : 'Unsaved project (no file yet)';
    const label = document.createElement('span');
    label.textContent = `${p.name}${p.dirty ? '*' : ''}`;
    label.addEventListener('dblclick', (ev) => {
      ev.stopPropagation();
      const nextName = window.prompt('Rename project:', p.name);
      if (nextName && nextName.trim()) {
        p.name = nextName.trim();
        p.dirty = true;
        if (p.id === activeProjectId) setVal('proj-name-input', p.name);
        renderProjectTabs();
      }
    });
    tab.appendChild(label);
    tab.addEventListener('click', () => activateProject(p.id));
    if (projects.length > 1) {
      const closeBtn = document.createElement('button');
      closeBtn.className = 'proj-tab-close';
      closeBtn.textContent = '×';
      closeBtn.title = 'Close project';
      closeBtn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        closeProject(p.id);
      });
      tab.appendChild(closeBtn);
    }
    bar.appendChild(tab);
  }
  syncDirtyStateToServer();
  updateControlStates();
}

function activateProject(id: string, skipSave = false): void {
  if (id === activeProjectId) return;
  if (!skipSave) saveActiveProjectFromUI();
  activeProjectId = id;
  const p = activeProject();
  syncStockInputsFromProject(p);

  currentSourcePath = p.sourcePath;
  document.getElementById('design-file-label')!.textContent = p.sourceName || 'No file selected';
  importedShapes = p.shapes || [];
  originalShapes = p.originalShapes || p.shapes || [];
  rasterBase64 = p.rasterBase64 || '';
  setDesignFileKind(p.sourceKind);
  if (p.sourceKind === 'vector') {
    renderLayerCheckboxes(importedShapes);
  }
  restoreParamsToUI(p.params);
  (document.getElementById('design-gcode') as HTMLTextAreaElement).value = p.designGCode || '';
  (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = p.simGCode || '';

  if (p.designSim) {
    designViewport.renderSimulation(p.designSim, getActiveSimTool());
    document.getElementById('design-summary')!.textContent = p.designSummary || 'Ready';
    document.getElementById('design-bounds-badge')!.textContent = p.designBoundsBadge || 'Toolpath Ready';
  } else {
    designViewport.clear();
    document.getElementById('design-summary')!.textContent = 'Ready';
    document.getElementById('design-bounds-badge')!.textContent = p.designGCode.trim() ? 'Toolpath Loaded' : 'No toolpath';
    if (p.designGCode.trim()) {
      void (async () => {
        try {
          const tool = getActiveSimTool();
          const parsed = await postJSON('/api/gcode/parse', {
            gcode: p.designGCode,
            stock: getActiveStock(),
            toolRadiusMm: tool.diameterMm * 0.5,
            tool,
            limits: activeProfile?.limits,
          });
          if (activeProjectId === p.id) {
            applyDesignSimulation(parsed.simulation, 'Toolpath Ready');
          } else {
            p.designSim = parsed.simulation;
          }
        } catch {
          // Ignore preview parse errors on project switch
        }
      })();
    }
  }

  if (p.simSim) {
    simViewport.renderSimulation(p.simSim, getActiveSimTool());
    document.getElementById('sim-summary')!.textContent = p.simSummary || 'Ready';
    document.getElementById('sim-bounds-badge')!.textContent = p.simBoundsBadge || 'Bounds OK';
    document.getElementById('sim-preflight')!.textContent =
      p.simPreflight || 'Run Parse & Simulate to inspect bounds and gouge checks.';
  } else {
    simViewport.clear();
    if (p.simGCode.trim()) {
      void parseAndSimulate(false);
    } else {
      document.getElementById('sim-summary')!.textContent = 'Ready';
      document.getElementById('sim-bounds-badge')!.textContent = 'No G-code loaded';
      document.getElementById('sim-preflight')!.textContent = 'Run Parse & Simulate to inspect bounds and gouge checks.';
    }
  }
  const targetView = p.viewMode || 'design';
  setMode(targetView);
  renderProjectTabs();
  updateControlStates();
}

function closeProject(id: string): void {
  if (projects.length <= 1) return;
  const idx = projects.findIndex((p) => p.id === id);
  if (idx < 0) return;
  projects.splice(idx, 1);
  if (activeProjectId === id) {
    const next = projects[Math.max(0, idx - 1)];
    activeProjectId = '';
    activateProject(next.id);
  } else {
    renderProjectTabs();
  }
}

function markActiveProjectDirty(): void {
  const p = activeProject();
  if (!p) return;
  p.dirty = true;
  renderProjectTabs();
}

const designPanelEl = document.querySelector<HTMLElement>('.panel-left [data-modes="design"]');
if (designPanelEl) {
  const onDesignEdit = () => {
    saveActiveProjectFromUI();
    const p = activeProject();
    if (!p) return;
    p.dirty = true;
    applyStockOutlineToViewports(p.stock);
    renderProjectTabs();
  };
  designPanelEl.addEventListener('input', onDesignEdit);
  designPanelEl.addEventListener('change', onDesignEdit);
}
const designParamsEl = document.getElementById('cam-vector-params');
if (designParamsEl) {
  designParamsEl.addEventListener('input', markActiveProjectDirty);
  designParamsEl.addEventListener('change', markActiveProjectDirty);
}
document.getElementById('design-gcode')!.addEventListener('input', markActiveProjectDirty);

// File dropdown & keyboard shortcuts
const fileMenuDropdown = document.getElementById('file-menu-dropdown')!;
document.getElementById('btn-file-menu')!.addEventListener('click', (ev) => {
  ev.stopPropagation();
  fileMenuDropdown.classList.toggle('open');
});
document.addEventListener('click', () => fileMenuDropdown.classList.remove('open'));

function createNewProject(): void {
  saveActiveProjectFromUI();
  const next = makeDefaultProject(`Project ${projects.length + 1}`);
  projects.push(next);
  activateProject(next.id);
}

async function openProjectFlow(): Promise<void> {
  try {
    const res = await postJSON('/api/projects/open', {});
    if (res.supported === false) {
      projOpenInput.click();
      return;
    }
    if (!res.canceled && res.project) {
      await loadOpenedProject(res.project);
    }
  } catch (err) {
    log(`Open project error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-proj-new')!.addEventListener('click', createNewProject);
document.getElementById('btn-proj-quick-save')!.addEventListener('click', () => void saveActiveProject(false));

async function discardActiveProjectChanges(): Promise<void> {
  const p = activeProject();
  if (!p || !p.dirty) return;
  const msg = p.filePath
    ? `Discard all unsaved changes to "${p.name}" and reload from disk?`
    : `Discard all unsaved changes to "${p.name}" and reset to blank?`;
  if (!window.confirm(msg)) return;

  const idx = projects.findIndex((x) => x.id === p.id);
  if (idx < 0) return;

  if (!p.filePath) {
    const fresh = makeDefaultProject(p.name);
    fresh.id = p.id;
    projects[idx] = fresh;
    activeProjectId = '';
    activateProject(fresh.id, true);
    return;
  }

  try {
    const res = await postJSON('/api/projects/open', { path: p.filePath });
    if (res.project) {
      const reloaded = buildProjectWorkspace(res.project);
      reloaded.id = p.id;
      projects[idx] = reloaded;
      activeProjectId = '';
      await applyOpenedProjectToTab(reloaded);
    }
  } catch (err) {
    log(`Discard changes error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-proj-discard')!.addEventListener('click', () => void discardActiveProjectChanges());
document.getElementById('fm-discard')!.addEventListener('click', () => void discardActiveProjectChanges());

// Settings Modal
const settingsModal = document.getElementById('settings-modal')!;
document.getElementById('btn-settings')!.addEventListener('click', () => settingsModal.classList.add('open'));
['settings-modal-close', 'settings-modal-done'].forEach((id) =>
  document.getElementById(id)!.addEventListener('click', () => settingsModal.classList.remove('open'))
);
document.querySelectorAll<HTMLButtonElement>('.settings-nav-btn').forEach((btn) => {
  btn.addEventListener('click', () => {
    const tab = btn.dataset.stab!;
    document.querySelectorAll('.settings-nav-btn').forEach((b) => b.classList.toggle('active', b === btn));
    ['general', 'machines', 'tools'].forEach((p) => {
      document.getElementById(`settings-pane-${p}`)!.style.display = p === tab ? 'flex' : 'none';
    });
  });
});
document.getElementById('fm-new')!.addEventListener('click', createNewProject);
document.getElementById('fm-open')!.addEventListener('click', () => void openProjectFlow());
document.getElementById('fm-save')!.addEventListener('click', () => void saveActiveProject(false));
document.getElementById('fm-saveas')!.addEventListener('click', () => void saveActiveProject(true));
document.getElementById('fm-export-nc')!.addEventListener('click', () => {
  document.getElementById('btn-save-gcode')!.click();
});
document.getElementById('fm-open-nc')!.addEventListener('click', () => {
  setMode('sim');
  document.getElementById('btn-load-gcode-sim')!.click();
});

window.addEventListener('keydown', (ev) => {
  if (!(ev.ctrlKey || ev.metaKey)) return;
  const k = ev.key.toLowerCase();
  if (k === 's') {
    ev.preventDefault();
    void saveActiveProject(ev.shiftKey);
  } else if (k === 'o') {
    ev.preventDefault();
    void openProjectFlow();
  } else if (k === 'n') {
    ev.preventDefault();
    createNewProject();
  }
});

async function saveProject(p: ProjectWorkspace, saveAs: boolean): Promise<boolean> {
  if (p.id === activeProjectId) {
    saveActiveProjectFromUI();
  }
  const payload = {
    schemaVersion: 1,
    id: p.id,
    name: p.name,
    filePath: p.filePath,
    stock: p.stock,
    sourceKind: p.sourceKind,
    sourcePath: p.sourcePath,
    sourceName: p.sourceName,
    sourceContent: p.sourceContent,
    sourceBase64: p.rasterBase64,
    params: p.params,
    generatedGcode: p.designGCode || p.simGCode,
  };
  try {
    const res = await postJSON('/api/projects/save', { project: payload, saveAs });
    if (res.supported === false) {
      const slug = p.name.toLowerCase().replace(/[^a-z0-9]+/g, '-') || 'project';
      downloadFallback(`${slug}.cncproj`, res.yaml || '');
      p.dirty = false;
      renderProjectTabs();
      return true;
    }
    if (!res.canceled && res.project) {
      p.filePath = res.path || res.project.filePath || p.filePath;
      p.dirty = false;
      renderProjectTabs();
      return true;
    }
    return false;
  } catch (err) {
    log(`Save project error: ${(err as Error).message}`);
    return false;
  }
}

async function saveActiveProject(saveAs: boolean): Promise<void> {
  await saveProject(activeProject(), saveAs);
}

const unsavedCloseModal = document.getElementById('unsaved-close-modal')!;
function openUnsavedCloseModal(): void {
  const dirty = projects.filter((p) => p.dirty);
  if (dirty.length === 0) {
    void postJSON('/api/app/confirm-close', {});
    return;
  }
  const listEl = document.getElementById('unsaved-close-list')!;
  listEl.innerHTML = dirty.map((p) => `<li>${escapeHTML(p.name)}</li>`).join('');
  unsavedCloseModal.classList.add('open');
}

['unsaved-close-x', 'btn-close-cancel'].forEach((id) =>
  document.getElementById(id)!.addEventListener('click', () => unsavedCloseModal.classList.remove('open'))
);

document.getElementById('btn-close-discard')!.addEventListener('click', async () => {
  unsavedCloseModal.classList.remove('open');
  for (const p of projects) p.dirty = false;
  lastSyncedDirty = false;
  await postJSON('/api/app/confirm-close', {});
});

document.getElementById('btn-close-save-all')!.addEventListener('click', async () => {
  const dirty = projects.filter((p) => p.dirty);
  for (const p of dirty) {
    const ok = await saveProject(p, false);
    if (!ok) return;
  }
  unsavedCloseModal.classList.remove('open');
  await postJSON('/api/app/confirm-close', {});
});

window.addEventListener('beforeunload', (ev) => {
  if (projects.some((p) => p.dirty)) {
    ev.preventDefault();
    ev.returnValue = '';
  }
});

// Save/SaveAs handled via File menu & Ctrl+S

function buildProjectWorkspace(proj: any): ProjectWorkspace {
  return {
    id: proj.id || `proj-${Math.random().toString(36).slice(2, 9)}`,
    name: proj.name || 'Opened Project',
    filePath: proj.filePath || '',
    dirty: false,
    stock: {
      shape: proj.stock?.shape || 'rectangle',
      widthX: proj.stock?.widthX || 200,
      depthY: proj.stock?.depthY || 200,
      thicknessZ: proj.stock?.thicknessZ || 15,
      material: proj.stock?.material || '',
      originXy: proj.stock?.originXy || 'front-left',
      originZ: proj.stock?.originZ || 'top',
    },
    sourceKind: proj.sourceKind || 'none',
    sourcePath: proj.sourcePath || '',
    sourceName: proj.sourceName || '',
    sourceContent: proj.sourceContent || '',
    rasterBase64: proj.sourceBase64 || '',
    shapes: [],
    originalShapes: [],
    params: proj.params || {},
    designGCode: proj.generatedGcode || '',
    simGCode: proj.generatedGcode || '',
  };
}

async function applyOpenedProjectToTab(opened: ProjectWorkspace): Promise<void> {
  activateProject(opened.id, true);
  if (opened.sourceName && (opened.sourceContent || opened.rasterBase64)) {
    await loadDesignPayload(opened.sourcePath || opened.sourceName, opened.sourceName, opened.sourceContent, opened.rasterBase64);
    restoreParamsToUI(opened.params);
  } else {
    restoreParamsToUI(opened.params);
  }
  if (opened.designGCode) {
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = opened.designGCode;
    try {
      const parsed = await postJSON('/api/gcode/parse', {
        gcode: opened.designGCode,
        stock: getActiveStock(),
        toolRadiusMm: 3.0,
        limits: activeProfile?.limits,
      });
      applyDesignSimulation(parsed.simulation, 'Toolpath Loaded');
    } catch {
      // Ignore preview parse errors on open
    }
  }
  updateControlStates();
  opened.dirty = false;
  renderProjectTabs();
}

async function loadOpenedProject(proj: any): Promise<void> {
  await withBusy('Opening project…', async () => {
    saveActiveProjectFromUI();
    const opened = buildProjectWorkspace(proj);
    const replaceBlank =
      projects.length === 1 &&
      !projects[0].dirty &&
      !projects[0].filePath &&
      projects[0].sourceKind === 'none' &&
      !projects[0].designGCode.trim() &&
      !projects[0].simGCode.trim();
    if (replaceBlank) {
      projects[0] = opened;
      activeProjectId = '';
    } else {
      projects.push(opened);
    }
    await applyOpenedProjectToTab(opened);
    log(`Opened project "${opened.name}"`);
  });
}

const projOpenInput = document.getElementById('proj-open-input') as HTMLInputElement;
// Open Project handled via File menu & Ctrl+O

projOpenInput.addEventListener('change', async (ev) => {
  const file = (ev.target as HTMLInputElement).files?.[0];
  if (!file) return;
  try {
    await withBusy(`Opening ${file.name}…`, async () => {
      const res = await postJSON('/api/projects/open', { content: await file.text() }, `Opening ${file.name}…`);
      if (res.project) {
        await loadOpenedProject(res.project);
      }
    });
  } catch (err) {
    log(`Open project error: ${(err as Error).message}`);
  }
});

syncStockInputsFromProject(activeProject());
renderProjectTabs();
