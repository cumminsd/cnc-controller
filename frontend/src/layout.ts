export function renderAppShell(app: HTMLElement): void {
  app.innerHTML = `
    <div class="topbar">
      <div style="display:flex; align-items:center; gap:10px;">
        <img src="/appicon.png" alt="CNC Controller" width="22" height="22" style="display:block; flex-shrink:0;" />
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
              <label class="cfg-field">Width X <input id="stock-w" type="number" step="5" min="5" value="200" /></label>
              <label class="cfg-field">Depth Y <input id="stock-d" type="number" step="5" min="5" value="200" /></label>
              <label class="cfg-field">Thick Z <input id="stock-z" type="number" step="1" min="1" value="15" /></label>
            </div>
            <label class="cfg-field">Material <input id="stock-mat" placeholder="e.g. Walnut, Aluminum 6061" value="Plywood / Hardwood" /></label>
          </div>
  
          <div id="cam-raster-fields" class="ui-section" style="display:none;">
            <span class="ui-section-title">Raster Relief (PNG / JPG)</span>
            <div class="cfg-grid-3">
              <label class="cfg-field">Width (mm) <input id="raster-width" type="number" step="5" min="5" value="100" /></label>
              <label class="cfg-field">Height (mm) <input id="raster-height" type="number" step="5" min="5" value="100" /></label>
              <label class="cfg-field">Max Depth <input id="raster-depth" type="number" step="0.5" min="0.5" value="6.0" /></label>
            </div>
            <label class="cfg-field">Smooth Radius (px)
              <input id="raster-smooth" type="number" step="1" min="0" max="10" value="1" />
            </label>
            <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
              <input id="raster-invert" type="checkbox" style="width:auto;" /> Invert Height-Map
            </label>
            <div style="font-size:11px; color:var(--text-muted);">Configure roughing &amp; finishing tools in the Tool Operations panel on the right.</div>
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
              <label class="cfg-field">Stepdown (mm) <input id="mesh-stepdown" type="number" step="0.5" min="0.5" value="2.0" /></label>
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
          <div id="gauge-zero-card" style="display:flex; flex-direction:column; gap:6px; padding:8px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border);">
            <div style="display:flex; gap:6px; align-items:flex-end;">
              <label class="cfg-field" style="flex:1;">Feeler Gauge (mm)
                <input id="zero-gauge-mm" type="number" step="0.1" min="0" value="1.0" />
              </label>
              <button id="btn-zero-z-gauge" class="btn btn-primary" style="flex:1;" title="Set current bit tip as Z = Gauge thickness">Set Z = Gauge</button>
            </div>
            <div style="display:flex; gap:6px; align-items:center;">
              <button id="btn-set-ref-spot" class="btn btn-icon" style="flex:1;" title="Save current XY & Z as fixed reference spot for tool changes">Save Ref Spot</button>
              <span id="ref-spot-status" style="font-size:11px; color:var(--text-muted); flex:1; text-align:right;">No ref spot</span>
            </div>
          </div>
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
      <div id="splitter-left" class="panel-splitter" title="Drag to resize left panel (double-click to reset)"></div>
  
      <!-- DESIGN CENTER PANEL -->
      <div class="panel" data-modes="design">
        <div style="display:flex; justify-content:space-between; align-items:center; gap:8px; flex-wrap:wrap;">
          <strong>Toolpath Preview</strong>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
            <input id="design-chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
          </label>
          <div id="design-tool-filters" class="tool-filter-bar"></div>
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
        <div style="display:flex; align-items:center; gap:14px; flex-wrap:wrap;">
          <strong>Simulation &amp; Material Removal</strong>
          <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
            <input id="sim-chk-rapids" type="checkbox" style="width:auto;" /> Show Paths
          </label>
          <div id="sim-tool-filters" class="tool-filter-bar"></div>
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
      <div id="splitter-right" class="panel-splitter" title="Drag to resize right panel (double-click to reset)"></div>
  
      <!-- RIGHT PANEL -->
      <div class="panel panel-right">
        <div data-modes="design" style="display:flex; flex-direction:column; gap:10px;">
          <div id="cam-cards-section" style="display:none; flex-direction:column; gap:8px;">
            <div style="display:flex; justify-content:space-between; align-items:center; gap:6px;">
              <strong>Tool Operations</strong>
              <button type="button" id="btn-add-cam-card" class="btn" style="font-size:11px; padding:3px 8px;">+ Add Tool</button>
            </div>
            <div id="cam-cards-list" class="cam-cards-list"></div>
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
            <button id="btn-hold" class="btn btn-hold" title="Feed Hold: pause motion immediately (!)">PAUSE (!)</button>
            <button id="btn-resume" class="btn btn-resume" title="Cycle Start: resume from feed hold (~)">RESUME (~)</button>
            <button id="btn-stop" class="btn btn-stop" title="Soft Reset: abort motion &amp; clear queue (Ctrl+X / 0x18)">STOP (0x18)</button>
          </div>
          <div style="display:flex; flex-direction:column; gap:4px; font-size:12px;">
            <div style="display:flex; justify-content:space-between;">
              <strong>Cut Progress</strong>
              <span id="run-progress-text" style="color:var(--text-muted);">Idle (0%)</span>
            </div>
            <progress id="run-progress-bar" max="100" value="0" style="width:100%; height:10px;"></progress>
          </div>
          <strong>Jog Pad</strong>
          <div class="jog-cluster">
            <div class="jog-grid">
              <button class="btn" data-jog="-1,1,0" title="Jog X- Y+">↖</button>
              <button class="btn" data-jog="0,1,0" title="Jog Y+">Y+</button>
              <button class="btn" data-jog="1,1,0" title="Jog X+ Y+">↗</button>
              <button class="btn" data-jog="-1,0,0" title="Jog X-">X-</button>
              <button class="btn" id="btn-jog-xy0" title="Go to XY Zero (Safe Z)">XY0</button>
              <button class="btn" data-jog="1,0,0" title="Jog X+">X+</button>
              <button class="btn" data-jog="-1,-1,0" title="Jog X- Y-">↙</button>
              <button class="btn" data-jog="0,-1,0" title="Jog Y-">Y-</button>
              <button class="btn" data-jog="1,-1,0" title="Jog X+ Y-">↘</button>
            </div>
            <div class="jog-z-col">
              <button class="btn" data-jog="0,0,1" title="Jog Z+">Z+</button>
              <button class="btn" id="btn-poll" title="Query Machine Status (?)">?</button>
              <button class="btn" data-jog="0,0,-1" title="Jog Z-">Z-</button>
            </div>
          </div>
          <div style="display:flex; gap:6px; align-items:center;">
            <button class="btn" data-jog-a="-1" style="flex:1;" title="Jog 4th-axis rotary chuck -15°">A- (15°)</button>
            <button class="btn" data-jog-a="1" style="flex:1;" title="Jog 4th-axis rotary chuck +15°">A+ (15°)</button>
            <label style="display:inline-flex; align-items:center; gap:4px; font-size:11px; cursor:pointer; width:auto;" title="Poll USB/Bluetooth Gamepad for XYZA Jogging">
              <input id="chk-gamepad" type="checkbox" style="width:auto;" /> Gamepad
            </label>
          </div>
          <div class="step-row">
            <button class="btn step-btn" data-step="0.1" title="Set jog step to 0.1 mm">0.1 mm</button>
            <button class="btn step-btn active" data-step="1" title="Set jog step to 1 mm">1 mm</button>
            <button class="btn step-btn" data-step="10" title="Set jog step to 10 mm">10 mm</button>
          </div>
          <div style="display:flex; gap:8px;">
            <button id="btn-probe-z" class="btn" style="flex:1;" title="Open G38.2 touch-plate / corner / bore probing dialog">Probe…</button>
            <button id="btn-resume-m6" class="btn" style="flex:1;" title="Resume stream paused at an M6 tool change">Resume M6</button>
            <button id="btn-sd-list" class="btn" title="Query grblHAL SD Card Files ($F)">SD ($F)</button>
          </div>
  
          <hr style="border-color:var(--border); width:100%; margin:2px 0;">
          <strong>Overrides</strong>
          <div class="ov-row">
            <span>Feed</span>
            <div style="display:flex; gap:4px; align-items:center;">
              <button class="btn" data-ov="feed-10" title="Decrease feed rate override by 10%">-10%</button>
              <button class="btn" data-ov="feed-reset" title="Reset feed rate override to 100%"><span id="ov-feed" class="ov-val">100%</span></button>
              <button class="btn" data-ov="feed+10" title="Increase feed rate override by 10%">+10%</button>
            </div>
          </div>
          <div class="ov-row">
            <span>Rapid</span>
            <div style="display:flex; gap:4px; align-items:center;">
              <button class="btn" data-ov="rapid-25" title="Set rapid speed override to 25%">25%</button>
              <button class="btn" data-ov="rapid-50" title="Set rapid speed override to 50%">50%</button>
              <button class="btn" data-ov="rapid-100" title="Reset rapid speed override to 100%"><span id="ov-rapid" class="ov-val">100%</span></button>
            </div>
          </div>
          <div class="ov-row">
            <span>Spindle</span>
            <div style="display:flex; gap:4px; align-items:center;">
              <button class="btn" data-ov="spindle-10" title="Decrease spindle speed override by 10%">-10%</button>
              <button class="btn" data-ov="spindle-reset" title="Reset spindle speed override to 100%"><span id="ov-spindle" class="ov-val">100%</span></button>
              <button class="btn" data-ov="spindle+10" title="Increase spindle speed override by 10%">+10%</button>
            </div>
          </div>
  
          <hr style="border-color:var(--border); width:100%; margin:2px 0;">
          <strong>Spindle &amp; Coolant</strong>
          <div style="display:flex; gap:6px; align-items:center;">
            <input id="manual-rpm" type="number" step="500" min="0" value="12000" title="Spindle RPM" style="width:90px;" />
            <button id="btn-spindle-on" class="btn btn-icon" style="flex:1; justify-content:center;" title="Start spindle clockwise at entered RPM (M3)">M3 On</button>
            <button id="btn-spindle-off" class="btn btn-icon" style="flex:1; justify-content:center;" title="Stop spindle (M5)">M5 Off</button>
          </div>
          <div style="display:flex; gap:6px;">
            <button id="btn-coolant-mist" class="btn btn-icon" style="flex:1; justify-content:center;" title="Enable mist coolant / air blast (M7)">M7 Mist</button>
            <button id="btn-coolant-flood" class="btn btn-icon" style="flex:1; justify-content:center;" title="Enable flood coolant (M8)">M8 Flood</button>
            <button id="btn-coolant-off" class="btn btn-icon" style="flex:1; justify-content:center;" title="Turn off all coolant (M9)">M9 Off</button>
          </div>
  
          <hr style="border-color:var(--border); width:100%; margin:2px 0;">
          <div style="display:flex; justify-content:space-between; align-items:center;">
            <strong>Macros</strong>
            <button id="btn-macro-new" class="btn btn-icon" title="Create a new custom G-code macro">+ Macro</button>
          </div>
          <div id="macro-list" class="macro-grid"></div>
        </div>
  
        <strong data-modes="design sim run">Console</strong>
        <div id="console-log" class="console-log" data-modes="design sim run" style="flex:1; min-height:110px;"></div>
        <div data-modes="run" style="display:flex; gap:6px;">
          <input id="mdi-input" placeholder="MDI command (e.g. G0 X10 Y10, $X, $H)" spellcheck="false" />
          <button id="btn-mdi-send" class="btn btn-primary btn-icon" title="Send manual G-code / GRBL command (Enter)">Send</button>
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
      <div class="modal-card" style="width:min(540px,100%);">
        <div class="modal-header">
          <strong id="m6-modal-title">Tool Change Requested (M6)</strong>
          <button id="m6-modal-close" class="btn btn-icon">✕</button>
        </div>
        <div class="modal-body" style="min-height:auto;">
          <div id="m6-modal-desc" style="font-size:13px;">Install the requested tool, then choose how to zero the new bit:</div>
          <div class="wiz-tabs">
            <button type="button" class="btn btn-icon m6-method-tab active" data-m6-method="gauge">Stock Top (Gauge)</button>
            <button type="button" class="btn btn-icon m6-method-tab" data-m6-method="ref">Saved Ref Spot</button>
            <button type="button" class="btn btn-icon m6-method-tab" data-m6-method="probe">Touch Plate (Probe)</button>
          </div>
          <div id="m6-method-hint" style="font-size:12px; color:var(--text-secondary);">
            1. Lift Z &amp; swap bit. 2. Jog bit down onto your feeler gauge on an uncut part of the stock. 3. Click Set Z = Gauge &amp; Resume.
          </div>
          <div style="display:flex; justify-content:space-between; gap:8px; padding:6px 10px; border-radius:6px; background:var(--bg-input); border:1px solid var(--border); font-size:12px;">
            <span>WPos Z: <strong id="m6-wpos-z">0.000</strong></span>
            <span>MPos Z: <strong id="m6-mpos-z">0.000</strong></span>
            <span>Bit ΔZ: <strong id="m6-delta-z">—</strong></span>
          </div>
          <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
            <div class="jog-cluster" style="flex:1; min-width:220px;">
              <div class="jog-grid">
                <button class="btn" data-m6-jog="-1,1,0" title="Jog X- Y+">↖</button>
                <button class="btn" data-m6-jog="0,1,0" title="Jog Y+">Y+</button>
                <button class="btn" data-m6-jog="1,1,0" title="Jog X+ Y+">↗</button>
                <button class="btn" data-m6-jog="-1,0,0" title="Jog X-">X-</button>
                <button class="btn" id="btn-m6-lift" title="Lift Z +25mm for tool swap">Z+25</button>
                <button class="btn" data-m6-jog="1,0,0" title="Jog X+">X+</button>
                <button class="btn" data-m6-jog="-1,-1,0" title="Jog X- Y-">↙</button>
                <button class="btn" data-m6-jog="0,-1,0" title="Jog Y-">Y-</button>
                <button class="btn" data-m6-jog="1,-1,0" title="Jog X+ Y-">↘</button>
              </div>
              <div class="jog-z-col">
                <button class="btn" data-m6-jog="0,0,1" title="Jog Z+">Z+</button>
                <div style="flex:1;"></div>
                <button class="btn" data-m6-jog="0,0,-1" title="Jog Z-">Z-</button>
              </div>
            </div>
            <div style="display:flex; flex-direction:column; gap:6px; flex:1; min-width:170px;">
              <div class="step-row">
                <button class="btn m6-step-btn" data-m6-step="0.1">0.1</button>
                <button class="btn m6-step-btn active" data-m6-step="1">1</button>
                <button class="btn m6-step-btn" data-m6-step="10">10</button>
              </div>
              <label id="m6-gauge-wrap" class="cfg-field">Feeler Gauge (mm) <input id="m6-gauge" type="number" step="0.1" min="0" value="1.0" /></label>
              <label id="m6-plate-wrap" class="cfg-field" style="display:none;">Touch Plate (mm) <input id="m6-plate" type="number" step="0.1" value="12.7" /></label>
              <button id="btn-m6-goto-ref" class="btn" style="display:none;" title="Move to saved Reference Spot at Safe Z">Go to Ref Spot</button>
              <label class="cfg-field">Resume Spindle RPM <input id="m6-rpm" type="number" step="500" value="14000" /></label>
            </div>
          </div>
          <div id="m6-modal-msg" style="font-size:12px; color:var(--text-muted);"></div>
        </div>
        <div class="modal-footer" style="justify-content:space-between; flex-wrap:wrap;">
          <button id="btn-m6-abort" class="btn btn-stop">Abort (0x18)</button>
          <div style="display:flex; gap:8px;">
            <button id="btn-m6-simple" class="btn" title="Resume without changing Z zero">Resume Without Re-Zero</button>
            <button id="btn-m6-gauge" class="btn btn-resume">Set Z = Gauge &amp; Resume</button>
            <button id="btn-m6-ref-offset" class="btn btn-resume" style="display:none;" title="Compute bit length difference from Ref Spot &amp; resume">Apply Offset &amp; Resume</button>
            <button id="btn-m6-rezero" class="btn btn-resume" style="display:none;">Probe Z &amp; Resume</button>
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
            <div class="cfg-grid-2">
              <label class="cfg-field">Safe Z (mm) <input id="cfg-m-safez" type="number" step="1" /></label>
              <label class="cfg-field">Max Feed (mm/min) <input id="cfg-m-maxfeed" type="number" step="100" /></label>
            </div>
            <div class="cfg-grid-2">
              <label class="cfg-field">Z Zero / Tool Change Method
                <select id="cfg-m-zero-method">
                  <option value="probe">Touch Plate / Z Probe</option>
                  <option value="feeler-gauge">Manual Feeler Gauge</option>
                </select>
              </label>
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
          <div class="cfg-grid-3">
            <label class="cfg-field">Stepdown (mm) <input id="cfg-t-stepdown" type="number" step="0.25" min="0.25" /></label>
            <label class="cfg-field">Max Cut Depth (mm) <input id="cfg-t-maxcut" type="number" step="0.5" min="0" placeholder="Auto" title="Max lateral cut depth before breakage warning (0 = Auto)" /></label>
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
            <button id="btn-close-discard" class="btn btn-stop">Discard and Close</button>
            <button id="btn-close-save-all" class="btn btn-primary">Save All &amp; Close</button>
          </div>
        </div>
      </div>
    </div>
    <div id="app-dialog-modal" class="modal-backdrop" style="z-index:2500;">
      <div class="modal-card" style="width:min(440px,100%);">
        <div class="modal-header">
          <strong id="app-dialog-title">Confirm</strong>
          <button id="app-dialog-x" class="btn btn-icon">✕</button>
        </div>
        <div class="modal-body" style="min-height:auto;">
          <div id="app-dialog-message" style="font-size:13px; color:var(--text-secondary); white-space:pre-line; line-height:1.45;"></div>
          <input id="app-dialog-input" type="text" style="display:none;" />
          <div style="display:flex; gap:8px; justify-content:flex-end; margin-top:6px;">
            <button id="app-dialog-cancel" class="btn">Cancel</button>
            <button id="app-dialog-ok" class="btn btn-primary">OK</button>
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
}
