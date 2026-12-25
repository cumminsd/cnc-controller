import './style.css';
import { Viewport3D, SimResult } from './viewer';

const sessionId = `ui-${Math.random().toString(36).slice(2, 10)}`;

const sampleGcode = `G21 G90 G17
G0 X10 Y10 Z5
G1 Z-2.5 F250
G1 X90 Y10 F800
G1 X90 Y90
G1 X10 Y90
G1 X10 Y10
G0 Z5
G2 X50 Y50 I20 J20 F600`;

const app = document.querySelector<HTMLDivElement>('#app')!;
app.innerHTML = `
  <div class="topbar">
    <div class="tabs">
      <button class="tab-btn active" data-mode="design">Design / CAM</button>
      <button class="tab-btn" data-mode="sim">Simulate</button>
      <button class="tab-btn" data-mode="run">Run / Control</button>
      <button class="tab-btn" data-mode="config">Configure</button>
    </div>
    <div class="status-pill">
      <span id="version-badge" style="color:var(--text-muted);"></span>
    </div>
    <div class="safety">
      <button id="btn-update" class="btn btn-icon" title="Check for OTA Updates">↻ Update</button>
      <button id="btn-theme" class="btn btn-icon" title="Toggle Dark/Light Theme">☀ Light</button>
    </div>
  </div>

  <div class="workspace" id="workspace" data-mode="design">
    <!-- LEFT PANEL -->
    <div class="panel panel-left">
      <div data-modes="design" style="display:flex; flex-direction:column; gap:10px;">
        <strong>Design File</strong>
        <div style="display:flex; gap:8px; align-items:center;">
          <button id="btn-design-choose-file" class="btn">Choose File…</button>
          <span id="design-file-label" style="font-size:12px; color:var(--text-muted); overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">No file selected</span>
        </div>
        <input id="design-file" type="file" accept=".svg,.dxf,.png,.jpg,.jpeg" style="display:none;" />
        <div id="design-hint" style="font-size:12px; color:var(--text-muted);">
          Select an SVG, DXF, PNG, or JPG file to configure toolpath options.
        </div>

        <div id="cam-vector-fields" style="display:none; flex-direction:column; gap:10px;">
          <strong>2.5D CAM (SVG / DXF)</strong>
          <label class="cfg-field">Tool
            <select id="cam-tool-select"></select>
          </label>
          <div id="cam-layers" style="display:flex; flex-direction:column; gap:4px; max-height:140px; overflow-y:auto; font-size:12px;"></div>
          <select id="cam-op">
            <option value="profile-outside">Profile (Outside)</option>
            <option value="profile-inside">Profile (Inside)</option>
            <option value="profile-on">On Path (Engrave / V-Bit)</option>
            <option value="pocket">Pocket</option>
          </select>
          <label class="cfg-field">Target Depth (mm)
            <input id="cam-depth" type="number" step="0.5" value="3.0" title="Target Depth (mm)" placeholder="Depth mm" />
          </label>
          <button id="btn-cam-gen" class="btn btn-primary">Generate Toolpath</button>
        </div>

        <div id="cam-raster-fields" style="display:none; flex-direction:column; gap:10px;">
          <strong>Raster Relief (PNG / JPG)</strong>
          <label class="cfg-field">Finish Tool
            <select id="raster-tool-select"></select>
          </label>
          <div style="display:flex; gap:6px;">
            <input id="raster-width" type="number" step="5" value="100" title="Width (mm)" placeholder="Width mm" />
            <input id="raster-depth" type="number" step="0.5" value="6.0" title="Max Depth (mm)" placeholder="Max Z mm" />
          </div>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
            <input id="raster-invert" type="checkbox" style="width:auto;" /> Invert Height-Map
          </label>
          <button id="btn-raster-gen" class="btn btn-primary">Generate Relief</button>
        </div>
      </div>

      <div data-modes="run" style="display:flex; flex-direction:column; gap:10px;">
        <strong>Work Coordinates (G54)</strong>
        <div class="dro-row"><span class="dro-axis">X</span><span id="dro-x" class="dro-val">0.000</span></div>
        <div class="dro-row"><span class="dro-axis">Y</span><span id="dro-y" class="dro-val">0.000</span></div>
        <div class="dro-row"><span class="dro-axis">Z</span><span id="dro-z" class="dro-val">0.000</span></div>
        <div class="dro-row"><span class="dro-axis">A</span><span id="dro-a" class="dro-val">0.000</span></div>
        <button id="btn-go-xy-zero" class="btn btn-primary">Go to XY Zero (Safe Z)</button>

        <hr style="border-color:var(--border); width:100%;">
        <strong>Machine</strong>
        <select id="profile-select"></select>
        <div id="run-conn-summary" style="font-size:12px; color:var(--text-muted);">Select a machine profile</div>
        <div style="display:flex; gap:8px;">
          <button id="btn-connect" class="btn btn-primary" style="flex:1;">Connect</button>
          <button id="btn-disconnect" class="btn" style="flex:1;">Disconnect</button>
        </div>
      </div>
      <div data-modes="config" style="display:flex; flex-direction:column; gap:10px; flex:1; min-height:0;">
        <div style="display:flex; justify-content:space-between; align-items:center;">
          <strong>Machine Profiles</strong>
          <button id="cfg-machine-new" class="btn btn-primary btn-icon">+ New Machine</button>
        </div>
        <div id="cfg-machine-list" class="cfg-list"></div>
      </div>
    </div>

    <!-- DESIGN CENTER PANEL -->
    <div class="panel" data-modes="design">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Toolpath Preview</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="design-chk-stock" type="checkbox" checked style="width:auto;" /> Show Stock
        </label>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="design-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
        </label>
        <span id="design-summary" style="font-size:13px; color:var(--text-muted);">Ready</span>
      </div>
      <div id="design-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="design-bounds-badge">Import a design file</div>
      </div>
      <textarea id="design-gcode" rows="4" spellcheck="false" placeholder="Generated G-code will appear here..."></textarea>
      <div class="action-bar">
        <button id="btn-save-gcode" class="btn btn-primary">Save G-Code (.nc)</button>
        <div class="action-bar-group">
          <button id="btn-design-to-sim" class="btn">Send to Simulate →</button>
          <button id="btn-design-to-run" class="btn btn-resume">Send to Run →</button>
        </div>
      </div>
    </div>

    <!-- SIMULATE CENTER PANEL -->
    <div class="panel" data-modes="sim">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Simulation &amp; Material Removal</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="sim-chk-stock" type="checkbox" checked style="width:auto;" /> Show Stock
        </label>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="sim-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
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
          </select>
        </label>
        <span id="sim-summary" style="font-size:13px; color:var(--text-muted);">Ready</span>
      </div>
      <div id="sim-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="sim-bounds-badge">No G-code loaded</div>
      </div>
      <textarea id="sim-gcode" rows="4" spellcheck="false">${sampleGcode}</textarea>
      <input id="sim-gcode-file" type="file" accept=".nc,.gcode,.tap,.txt" style="display:none;" />
      <div class="action-bar">
        <button id="btn-load-gcode-sim" class="btn">Load G-Code</button>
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
        <button id="btn-sim-to-run" class="btn btn-resume">Send to Run →</button>
      </div>
    </div>

    <!-- RUN CENTER PANEL -->
    <div class="panel" data-modes="run">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>Live Machine Toolpath</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="run-chk-stock" type="checkbox" checked style="width:auto;" /> Show Stock
        </label>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="run-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
        </label>
        <span id="run-summary" style="font-size:13px; color:var(--text-muted);">No job loaded</span>
      </div>
      <div id="run-viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="run-bounds-badge">No G-code loaded</div>
      </div>
      <textarea id="run-gcode" rows="4" spellcheck="false" placeholder="Load a G-code file or send a job from Design / Simulate..."></textarea>
      <input id="run-gcode-file" type="file" accept=".nc,.gcode,.tap,.txt" style="display:none;" />
      <div class="action-bar">
        <button id="btn-load-gcode-run" class="btn">Load G-Code</button>
        <button id="btn-stream" class="btn btn-resume">Run Job</button>
      </div>
    </div>

    <!-- RIGHT PANEL -->
    <div class="panel">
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
          <label style="font-size:12px;">Holding Tabs (Count / Width mm)
            <div style="display:flex; gap:6px;">
              <input id="cam-tab-count" type="number" min="0" value="0" title="Tab Count" />
              <input id="cam-tab-width" type="number" step="1" value="4" title="Tab Width (mm)" />
            </div>
          </label>
          <label style="font-size:12px;">Ramp Lead-in Length (mm)
            <input id="cam-ramp" type="number" step="1" min="0" value="0" />
          </label>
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
        <div class="step-row">
          <button class="btn step-btn" data-step="0.1">0.1 mm</button>
          <button class="btn step-btn active" data-step="1">1 mm</button>
          <button class="btn step-btn" data-step="10">10 mm</button>
        </div>
        <div style="display:flex; gap:8px;">
          <button id="btn-probe-z" class="btn" style="flex:1;">Probe Z</button>
          <button id="btn-resume-m6" class="btn" style="flex:1;">Resume M6</button>
        </div>
      </div>

      <div data-modes="config" style="display:flex; flex-direction:column; gap:10px; flex:1; min-height:0;">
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

      <strong data-modes="design sim run">Console</strong>
      <div id="console-log" class="console-log" data-modes="design sim run" style="flex:1; min-height:140px;"></div>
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
`;

const designViewport = new Viewport3D(document.getElementById('design-viewport')!);
const simViewport = new Viewport3D(document.getElementById('sim-viewport')!);
const runViewport = new Viewport3D(document.getElementById('run-viewport')!);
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

function setDisabled(id: string, disabled: boolean): void {
  const el = document.getElementById(id) as HTMLButtonElement | HTMLInputElement | HTMLSelectElement | null;
  if (el) el.disabled = disabled;
}

function updateControlStates(): void {
  const designGcode = (document.getElementById('design-gcode') as HTMLTextAreaElement).value.trim();
  const simGcode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value.trim();
  const runGcode = (document.getElementById('run-gcode') as HTMLTextAreaElement).value.trim();

  // Design / CAM
  const checkedLayers = document.querySelectorAll('.cam-layer-chk:checked').length;
  setDisabled('btn-cam-gen', importedShapes.length === 0 || checkedLayers === 0);
  setDisabled('btn-raster-gen', rasterBase64.length === 0);
  setDisabled('btn-save-gcode', !designGcode);
  setDisabled('btn-design-to-sim', !designGcode);
  setDisabled('btn-design-to-run', !designGcode || currentMachineStatus === 'Run' || currentMachineStatus === 'Hold');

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
  setDisabled('btn-hold', !running);
  setDisabled('btn-resume', !held);
  setDisabled('btn-stop', !connected);
  setDisabled('btn-poll', !connected);
  setDisabled('btn-go-xy-zero', !connected || running || held);
  setDisabled('btn-probe-z', !connected || running || held);
  setDisabled('btn-resume-m6', !connected || !waitingToolChange);
  const resumeM6Btn = document.getElementById('btn-resume-m6');
  if (resumeM6Btn) resumeM6Btn.classList.toggle('btn-resume', connected && waitingToolChange);
  document.querySelectorAll<HTMLButtonElement>('.jog-grid [data-jog]').forEach((btn) => {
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
}

function setMode(mode: 'design' | 'sim' | 'run' | 'config'): void {
  workspaceEl.setAttribute('data-mode', mode);
  document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.mode === mode);
  });
  document.querySelectorAll<HTMLElement>('[data-modes]').forEach((el) => {
    const allowed = (el.dataset.modes || '').split(/\s+/);
    el.classList.toggle('hidden-in-mode', !allowed.includes(mode));
  });
  updateControlStates();
}

document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const m = (btn.dataset.mode as 'design' | 'sim' | 'run' | 'config') || 'design';
    setMode(m);
  });
});

function log(msg: string): void {
  consoleEl.textContent += `${msg}\n`;
  consoleEl.scrollTop = consoleEl.scrollHeight;
}

async function postJSON(url: string, body: unknown): Promise<any> {
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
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
    ? `Sim${tagStr}: ${elapsedSec.toFixed(1)}s / ${totalSec.toFixed(1)}s | Gouges: ${lastGouges}`
    : paused
      ? `Paused${tagStr}: ${elapsedSec.toFixed(1)}s / ${totalSec.toFixed(1)}s | Gouges: ${lastGouges}`
      : `Est: ${totalSec.toFixed(1)}s | Gouges: ${lastGouges}`;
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
  const minX = activeProfile?.limits?.min?.x ?? 0;
  const minY = activeProfile?.limits?.min?.y ?? 0;
  const maxX = activeProfile?.limits?.max?.x ?? 300;
  const maxY = activeProfile?.limits?.max?.y ?? 300;
  const widthX = Math.max(50, maxX - minX);
  const depthY = Math.max(50, maxY - minY);
  return {
    widthX,
    depthY,
    heightZ: 12,
    resolutionMm: Math.max(1.0, Math.max(widthX, depthY) / 250),
  };
}

async function parseAndSimulate(play = false): Promise<void> {
  const gcode = (document.getElementById('sim-gcode') as HTMLTextAreaElement).value;
  try {
    const data = await postJSON('/api/gcode/parse', {
      gcode,
      stock: getActiveStock(),
      toolRadiusMm: 3.0,
      limits: activeProfile?.limits,
    });
    const sim: SimResult = data.simulation;
    simViewport.renderSimulation(sim);
    simDirty = false;
    lastGouges = sim.gougeWarnings?.length ?? 0;
    const summary = `Est: ${sim.totalDurationSec.toFixed(1)}s | Gouges: ${lastGouges}`;
    document.getElementById('sim-summary')!.textContent = summary;
    document.getElementById('sim-bounds-badge')!.textContent = data.boundsOk
      ? 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
    document.getElementById('sim-preflight')!.textContent =
      `${summary} | ${data.boundsOk ? 'Soft-limit bounds OK' : data.boundsError}`;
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

document.getElementById('btn-probe-z')!.addEventListener('click', async () => {
  try {
    const res = await postJSON('/api/machine/probe-z', {
      sessionId,
      config: { maxTravelMm: 30, feedMmPerMin: 100, plateThickness: 12.7, retractMm: 5 },
    });
    log(`Probed Z at ${res.probed.z.toFixed(3)}mm`);
  } catch (err) {
    log(`Probe error: ${(err as Error).message}`);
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
  runTotalLines = gcode.split('\n').length;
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
      `Est: ${(data.simulation?.totalDurationSec ?? 0).toFixed(1)}s | Gouges: ${gouges}`;
    document.getElementById('run-bounds-badge')!.textContent = data.boundsOk
      ? 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
  } catch (err) {
    log(`Run load error: ${(err as Error).message}`);
  }
}

async function pushToSimulate(gcode: string): Promise<void> {
  if (!gcode.trim()) {
    log('No G-code to send to Simulate');
    return;
  }
  const simBusy = simViewport.isPlaybackActive() || simViewport.getElapsedSec() > 0 || simInUse;
  if (simBusy && !window.confirm('Simulate already has a job loaded or active. Replace it?')) {
    return;
  }
  simViewport.stopPlayback();
  (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = gcode;
  simInUse = true;
  simDirty = true;
  await inspectGCodeMetadata(gcode);
  await parseAndSimulate(false);
  setMode('sim');
}

async function pushToRun(gcode: string): Promise<void> {
  if (!gcode.trim()) {
    log('No G-code to send to Run');
    return;
  }
  if (currentMachineStatus === 'Run' || currentMachineStatus === 'Hold') {
    log('Cannot replace Run job while machine is running or paused.');
    return;
  }
  if (runInUse && !window.confirm('Run / Control already has a job loaded. Replace it?')) {
    return;
  }
  runInUse = true;
  await loadRunGCode(gcode);
  setMode('run');
}

document.getElementById('btn-design-to-sim')!.addEventListener('click', () => {
  pushToSimulate((document.getElementById('design-gcode') as HTMLTextAreaElement).value);
});

document.getElementById('btn-design-to-run')!.addEventListener('click', () => {
  pushToRun((document.getElementById('design-gcode') as HTMLTextAreaElement).value);
});

document.getElementById('btn-sim-to-run')!.addEventListener('click', () => {
  pushToRun((document.getElementById('sim-gcode') as HTMLTextAreaElement).value);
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
  log(`Loaded Simulate G-code: ${name} (${text.split('\n').length} lines)`);
  await inspectGCodeMetadata(text);
  await parseAndSimulate(false);
}

async function handleLoadedRunGCode(name: string, text: string): Promise<void> {
  runInUse = true;
  log(`Loaded Run G-code: ${name} (${text.split('\n').length} lines)`);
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
  await handleLoadedSimGCode(file.name, await file.text());
  simGcodeFileInput.value = '';
});

const runGcodeFileInput = document.getElementById('run-gcode-file') as HTMLInputElement;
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
  await handleLoadedRunGCode(file.name, await file.text());
  runGcodeFileInput.value = '';
});

document.querySelectorAll<HTMLButtonElement>('[data-step]').forEach((btn) => {
  btn.addEventListener('click', () => {
    jogStep = parseFloat(btn.dataset.step || '1');
    document.querySelectorAll('[data-step]').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
  });
});

document.querySelectorAll<HTMLButtonElement>('[data-jog]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const [dx, dy, dz] = (btn.dataset.jog || '0,0,0').split(',').map(Number);
    postJSON('/api/machine/jog', {
      sessionId,
      x: dx * jogStep,
      y: dy * jogStep,
      z: dz * jogStep,
      feed: 1200,
    }).catch((e) => log(e.message));
  });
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
      document.getElementById('dro-x')!.textContent = x.toFixed(3);
      document.getElementById('dro-y')!.textContent = y.toFixed(3);
      document.getElementById('dro-z')!.textContent = z.toFixed(3);
      document.getElementById('dro-a')!.textContent = a.toFixed(3);
      runViewport.setSpindlePosition(x, y, z);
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
      if (data.state.status === 'Disconnected') waitingToolChange = false;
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
      updateControlStates();
      log(`⚠ Tool Change (M6): Install T${data.toolNumber}, re-zero if needed, and click "Resume M6" to continue.`);
    }
    if (data.type === 'progress' && data.totalLines > 0) {
      runTotalLines = data.totalLines;
      runStreamedLines = data.currentLine;
      runViewport.setStreamLimit(data.currentLine);
    }
    if (data.message) log(`[${data.type}] ${data.message}`);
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

function valNum(id: string, fallback = 0): number {
  const v = parseFloat((document.getElementById(id) as HTMLInputElement).value);
  return Number.isFinite(v) ? v : fallback;
}

function setVal(id: string, val: string | number): void {
  (document.getElementById(id) as HTMLInputElement | HTMLSelectElement).value = String(val);
}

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

    const opts = ports.map((p) => `<option value="${p}">${p}</option>`);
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
      return `<div class="cfg-item cfg-m-row" data-id="${p.id}" title="Double-click to edit">
        <div class="cfg-item-info">
          <div class="cfg-item-title">${p.name}</div>
          <div class="cfg-item-sub">${sub}</div>
        </div>
        <button class="btn btn-icon cfg-m-edit" data-id="${p.id}" title="Edit Machine">✎</button>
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
  const opts = loadedProfiles.map((p) => `<option value="${p.id}">${p.name}</option>`).join('');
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
        <td>${s.name}</td>
        <td style="color:var(--text-muted);">${s.unit || ''}</td>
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
}

function renderToolList(): void {
  const filter = cfgToolFilter.value;
  const filtered = filter === 'all' ? loadedTools : loadedTools.filter((t) => t.type === filter);
  cfgToolList.innerHTML = filtered
    .map((t) => {
      const sub = `${t.type.toUpperCase()} · Ø${t.diameterMm}mm · Stepdown ${t.stepdownMm}mm · ${t.feedMmPerMin} mm/min`;
      return `<div class="cfg-item cfg-t-row" data-id="${t.id}" title="Double-click to edit">
        <div class="cfg-item-info">
          <div class="cfg-item-title">T${t.number}: ${t.name}</div>
          <div class="cfg-item-sub">${sub}</div>
        </div>
        <button class="btn btn-icon cfg-t-edit" data-id="${t.id}" title="Edit Tool">✎</button>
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
    .map((t) => `<option value="${t.id}">T${t.number}: ${t.name} (${t.diameterMm}mm)</option>`)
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
}

let importedShapes: ImportedShape[] = [];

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
        <input type="checkbox" class="cam-layer-chk" value="${g.key}" ${g.white ? '' : 'checked'} style="width:auto;" />
        <span>${g.label} (${g.count})</span>
      </label>`
    )
    .join('');
}

document.getElementById('design-chk-stock')!.addEventListener('change', (ev) => {
  designViewport.setStockVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('design-chk-rapids')!.addEventListener('change', (ev) => {
  designViewport.setRapidsVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('sim-chk-stock')!.addEventListener('change', (ev) => {
  simViewport.setStockVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('sim-chk-rapids')!.addEventListener('change', (ev) => {
  simViewport.setRapidsVisible((ev.target as HTMLInputElement).checked);
});
document.getElementById('run-chk-stock')!.addEventListener('change', (ev) => {
  runViewport.setStockVisible((ev.target as HTMLInputElement).checked);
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
    importedShapes = doc.shapes || [];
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
  setMode('design');
});

function setDesignFileKind(kind: 'none' | 'vector' | 'raster'): void {
  document.getElementById('design-hint')!.style.display = kind === 'none' ? 'block' : 'none';
  document.getElementById('cam-vector-fields')!.style.display = kind === 'vector' ? 'flex' : 'none';
  document.getElementById('cam-vector-params')!.style.display = kind === 'vector' ? 'flex' : 'none';
  document.getElementById('cam-raster-fields')!.style.display = kind === 'raster' ? 'flex' : 'none';
  const paramsHint = document.getElementById('design-params-hint')!;
  if (kind === 'none') {
    paramsHint.textContent = 'Parameters appear here once a design file is selected.';
    paramsHint.style.display = 'block';
  } else if (kind === 'raster') {
    paramsHint.textContent = 'Raster relief uses a 3mm ball-nose finishing pass at 900 mm/min.';
    paramsHint.style.display = 'block';
  } else {
    paramsHint.style.display = 'none';
  }
  updateControlStates();
}

const designFilters: NativeFileFilter[] = [
  { displayName: 'Design Files (*.svg, *.dxf, *.png, *.jpg)', pattern: '*.svg;*.dxf;*.png;*.jpg;*.jpeg' },
  { displayName: 'All Files (*.*)', pattern: '*.*' },
];

async function loadDesignPayload(
  sourcePath: string,
  fileName: string,
  textContent?: string,
  base64Content?: string
): Promise<void> {
  currentSourcePath = sourcePath;
  document.getElementById('design-file-label')!.textContent = fileName;
  const lower = fileName.toLowerCase();
  designViewport.clear();
  (document.getElementById('design-gcode') as HTMLTextAreaElement).value = '';

  if (lower.endsWith('.svg') || lower.endsWith('.dxf')) {
    const format = lower.endsWith('.dxf') ? 'dxf' : 'svg';
    await importVectorContent(format, textContent || '', fileName);
    return;
  }

  if (lower.endsWith('.png') || lower.endsWith('.jpg') || lower.endsWith('.jpeg')) {
    importedShapes = [];
    designInUse = true;
    rasterBase64 = base64Content || '';
    setDesignFileKind('raster');
    document.getElementById('design-summary')!.textContent = 'Loaded image — click Generate Relief';
    log(`Loaded raster image: ${fileName}`);
    updateControlStates();
    return;
  }

  setDesignFileKind('none');
  log(`Unsupported design file type: ${fileName}`);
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
  if (lower.endsWith('.png') || lower.endsWith('.jpg') || lower.endsWith('.jpeg')) {
    const reader = new FileReader();
    reader.onload = async () => {
      const res = String(reader.result || '');
      const comma = res.indexOf(',');
      await loadDesignPayload(sourcePath, file.name, undefined, comma >= 0 ? res.slice(comma + 1) : res);
    };
    reader.readAsDataURL(file);
    return;
  }
  await loadDesignPayload(sourcePath, file.name, await file.text());
});

document.getElementById('btn-cam-gen')!.addEventListener('click', async () => {
  if (importedShapes.length === 0) {
    log('Import an SVG or DXF file first');
    return;
  }
  const activeKeys = new Set(
    Array.from(document.querySelectorAll<HTMLInputElement>('.cam-layer-chk:checked')).map((el) => el.value)
  );
  const selectedShapes = importedShapes.filter((s) =>
    activeKeys.has(`${s.layer || 'default'}|${s.color || '#000000'}`)
  );
  if (selectedShapes.length === 0) {
    log('Select at least one layer/color to cut');
    return;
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
  const kind = opVal === 'pocket' ? 'pocket' : 'profile';
  const profileSide =
    opVal === 'profile-inside' ? 'inside' : opVal === 'profile-on' ? 'on' : 'outside';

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
          targetDepthMm: depth,
          rampLengthMm,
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
    designViewport.renderSimulation(res.simulation);
    const gouges = res.simulation?.gougeWarnings?.length ?? 0;
    document.getElementById('design-summary')!.textContent =
      `Est: ${(res.simulation?.totalDurationSec ?? 0).toFixed(1)}s | Gouges: ${gouges}`;
    document.getElementById('design-bounds-badge')!.textContent = 'Toolpath Ready';
    log(`Generated ${res.gcode.split('\n').length} lines of G-code`);
    updateControlStates();
  } catch (err) {
    log(`CAM error: ${(err as Error).message}`);
  }
});



document.getElementById('btn-raster-gen')!.addEventListener('click', async () => {
  if (!rasterBase64) {
    log('Choose a PNG or JPEG height-map image first');
    return;
  }
  const widthMm = parseFloat((document.getElementById('raster-width') as HTMLInputElement).value) || 100;
  const maxDepthMm = parseFloat((document.getElementById('raster-depth') as HTMLInputElement).value) || 6;
  const invert = (document.getElementById('raster-invert') as HTMLInputElement).checked;

  const finishTool = loadedTools.find((t) => t.id === rasterToolSelect.value);
  const safeZ = activeProfile?.safeZ ?? 10;
  const finishDiam = finishTool?.diameterMm ?? 3.0;
  const stepoverMm = Math.max(0.2, finishDiam * ((finishTool?.stepoverPct ?? 15) / 100));

  try {
    const res = await postJSON('/api/cam/raster', {
      sourcePath: currentSourcePath,
      imageBase64: rasterBase64,
      options: { widthMm, heightMm: widthMm, invert, smoothRadius: 1 },
      job: {
        safeZ,
        maxDepthMm,
        skinAllowanceMm: 0.5,
        finishTool: {
          number: finishTool?.number ?? 1,
          diameterMm: finishDiam,
          stepoverMm,
          feedMmPerMin: finishTool?.feedMmPerMin ?? 900,
          plungeMmPerMin: finishTool?.plungeMmPerMin ?? 250,
          spindleRpm: finishTool?.spindleRpm ?? 16000,
        },
      },
    });
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = res.gcode;
    designViewport.renderSimulation(res.simulation);
    const gouges = res.simulation?.gougeWarnings?.length ?? 0;
    document.getElementById('design-summary')!.textContent =
      `Est: ${(res.simulation?.totalDurationSec ?? 0).toFixed(1)}s | Gouges: ${gouges}`;
    document.getElementById('design-bounds-badge')!.textContent = 'Relief Ready';
    log(`Generated ${res.gcode.split('\n').length} lines of relief G-code`);
    updateControlStates();
  } catch (err) {
    log(`Raster CAM error: ${(err as Error).message}`);
  }
});

setMode('design');
parseAndSimulate();
updateControlStates();
