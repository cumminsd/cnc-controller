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
      <button class="tab-btn active" data-mode="design">1. Design / CAM</button>
      <button class="tab-btn" data-mode="sim">2. Simulate</button>
      <button class="tab-btn" data-mode="run">3. Run / Control</button>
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
        <input id="design-file" type="file" accept=".svg,.dxf,.png,.jpg,.jpeg" />
        <div id="design-hint" style="font-size:12px; color:var(--text-muted);">
          Select an SVG, DXF, PNG, or JPG file to configure toolpath options.
        </div>

        <div id="cam-vector-fields" style="display:none; flex-direction:column; gap:10px;">
          <strong>2.5D CAM (SVG / DXF)</strong>
          <div id="cam-layers" style="display:flex; flex-direction:column; gap:4px; max-height:140px; overflow-y:auto; font-size:12px;"></div>
          <select id="cam-op">
            <option value="profile-outside">Profile (Outside)</option>
            <option value="profile-inside">Profile (Inside)</option>
            <option value="profile-on">On Path (Engrave / V-Bit)</option>
            <option value="pocket">Pocket</option>
          </select>
          <div style="display:flex; gap:6px;">
            <input id="cam-depth" type="number" step="0.5" value="3.0" title="Target Depth (mm)" placeholder="Depth mm" />
            <input id="cam-diam" type="number" step="0.5" value="6.0" title="Tool Diameter (mm)" placeholder="Bit mm" />
          </div>
          <button id="btn-cam-gen" class="btn btn-primary">Generate Toolpath</button>
        </div>

        <div id="cam-raster-fields" style="display:none; flex-direction:column; gap:10px;">
          <strong>Raster Relief (PNG / JPG)</strong>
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
        <strong>Machine Profile</strong>
        <select id="profile-select"></select>
        <strong>Connection</strong>
        <select id="conn-kind">
          <option value="serial">USB Serial</option>
          <option value="tcp">Network (TCP / grblHAL)</option>
        </select>
        <input id="conn-target" placeholder="/dev/ttyUSB0 or 127.0.0.1:2323" value="/dev/ttyUSB0" />
        <div style="display:flex; gap:8px;">
          <button id="btn-connect" class="btn btn-primary" style="flex:1;">Connect</button>
          <button id="btn-disconnect" class="btn" style="flex:1;">Disconnect</button>
        </div>
      </div>
    </div>

    <!-- CENTER VIEWPORT (SHARED ACROSS ALL MODES) -->
    <div class="panel">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>3D Toolpath &amp; Material Removal</strong>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="chk-stock" type="checkbox" checked style="width:auto;" /> Show Stock
        </label>
        <label style="display:inline-flex; align-items:center; gap:6px; font-size:13px; cursor:pointer; width:auto;">
          <input id="chk-rapids" type="checkbox" checked style="width:auto;" /> Show Rapids
        </label>
        <span id="sim-summary" style="font-size:13px; color:var(--text-muted);">Ready</span>
      </div>
      <div id="viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="bounds-badge">No G-code loaded</div>
      </div>
      <textarea id="gcode-input" rows="4" spellcheck="false">${sampleGcode}</textarea>
      <div style="display:flex; gap:8px;">
        <button id="btn-simulate" class="btn btn-primary" style="flex:1;">Parse &amp; Simulate</button>
        <button id="btn-stream" class="btn btn-resume" style="flex:1;" data-modes="run">Run Job</button>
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
          Status: <span id="machine-status" class="status-Idle">Disconnected</span>
        </div>
        <div class="run-safety">
          <button id="btn-hold" class="btn btn-hold">PAUSE (!)</button>
          <button id="btn-resume" class="btn btn-resume">RESUME (~)</button>
          <button id="btn-stop" class="btn btn-stop">STOP (0x18)</button>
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

      <strong>Console</strong>
      <div id="console-log" class="console-log" style="flex:1; min-height:140px;"></div>
    </div>
  </div>
`;

const viewport = new Viewport3D(document.getElementById('viewport')!);
const consoleEl = document.getElementById('console-log')!;
const workspaceEl = document.getElementById('workspace')!;
let jogStep = 1;

function setMode(mode: 'design' | 'sim' | 'run'): void {
  workspaceEl.setAttribute('data-mode', mode);
  document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.mode === mode);
  });
  document.querySelectorAll<HTMLElement>('[data-modes]').forEach((el) => {
    const allowed = (el.dataset.modes || '').split(/\s+/);
    el.classList.toggle('hidden-in-mode', !allowed.includes(mode));
  });
}

document.querySelectorAll<HTMLButtonElement>('.tab-btn[data-mode]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const m = (btn.dataset.mode as 'design' | 'sim' | 'run') || 'design';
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

async function parseAndSimulate(): Promise<void> {
  const gcode = (document.getElementById('gcode-input') as HTMLTextAreaElement).value;
  try {
    const data = await postJSON('/api/gcode/parse', {
      gcode,
      stock: { widthX: 120, depthY: 120, heightZ: 12, resolutionMm: 1.0 },
      toolRadiusMm: 3.0,
    });
    const sim: SimResult = data.simulation;
    viewport.renderSimulation(sim);
    const gouges = sim.gougeWarnings?.length ?? 0;
    const summary = `Est: ${sim.totalDurationSec.toFixed(1)}s | Gouges: ${gouges}`;
    document.getElementById('sim-summary')!.textContent = summary;
    document.getElementById('bounds-badge')!.textContent = data.boundsOk
      ? 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
    document.getElementById('sim-preflight')!.textContent =
      `${summary} | ${data.boundsOk ? 'Soft-limit bounds OK' : data.boundsError}`;
  } catch (err) {
    log(`Simulate error: ${(err as Error).message}`);
  }
}

document.getElementById('btn-simulate')!.addEventListener('click', parseAndSimulate);

document.getElementById('btn-hold')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '!' }).catch((e) => log(e.message))
);
document.getElementById('btn-resume')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '~' }).catch((e) => log(e.message))
);
document.getElementById('btn-stop')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: 'reset' }).catch((e) => log(e.message))
);
document.getElementById('btn-poll')!.addEventListener('click', () =>
  postJSON('/api/machine/realtime', { sessionId, cmd: '?' }).catch((e) => log(e.message))
);

document.getElementById('btn-connect')!.addEventListener('click', async () => {
  const kind = (document.getElementById('conn-kind') as HTMLSelectElement).value;
  const target = (document.getElementById('conn-target') as HTMLInputElement).value;
  try {
    await postJSON('/api/machine/connect', { sessionId, kind, target, baudRate: 115200 });
    log(`Connected (${kind}: ${target})`);
  } catch (err) {
    log(`Connect failed: ${(err as Error).message}`);
  }
});

document.getElementById('btn-disconnect')!.addEventListener('click', async () => {
  await postJSON('/api/machine/disconnect', {});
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

document.getElementById('btn-resume-m6')!.addEventListener('click', () =>
  postJSON('/api/machine/toolchange/resume', { sessionId }).catch((e) => log(e.message))
);

document.getElementById('btn-recover')!.addEventListener('click', async () => {
  const gcode = (document.getElementById('gcode-input') as HTMLTextAreaElement).value;
  const targetLine = parseInt((document.getElementById('recover-line') as HTMLInputElement).value, 10) || 1;
  const safeZ = parseFloat((document.getElementById('recover-safez') as HTMLInputElement).value) || 15;
  try {
    const plan = await postJSON('/api/gcode/recover', { gcode, targetLine, safeZ });
    const recovered = [...plan.preamble, ...plan.remainingLines].join('\n');
    (document.getElementById('gcode-input') as HTMLTextAreaElement).value = recovered;
    log(`Built recovery header from line ${targetLine} (${plan.preamble.length} preamble lines)`);
    parseAndSimulate();
  } catch (err) {
    log(`Recovery error: ${(err as Error).message}`);
  }
});

document.getElementById('btn-stream')!.addEventListener('click', async () => {
  const lines = (document.getElementById('gcode-input') as HTMLTextAreaElement).value.split('\n');
  try {
    await postJSON('/api/machine/stream', { sessionId, lines });
    log('Job stream started');
  } catch (err) {
    log(`Stream error: ${(err as Error).message}`);
  }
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

function connectWS(): void {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${proto}//${location.host}/ws`);
  ws.onmessage = (ev) => {
    const data = JSON.parse(ev.data);
    if (data.state?.wpos) {
      document.getElementById('dro-x')!.textContent = data.state.wpos.x.toFixed(3);
      document.getElementById('dro-y')!.textContent = data.state.wpos.y.toFixed(3);
      document.getElementById('dro-z')!.textContent = data.state.wpos.z.toFixed(3);
      document.getElementById('dro-a')!.textContent = data.state.wpos.a.toFixed(3);
      viewport.setSpindlePosition(data.state.wpos.x, data.state.wpos.y, data.state.wpos.z);
    }
    if (data.state?.status) {
      const stEl = document.getElementById('machine-status')!;
      stEl.textContent = data.state.status;
      stEl.className = `status-${data.state.status}`;
    }
    if (data.message) log(`[${data.type}] ${data.message}`);
  };
  ws.onclose = () => setTimeout(connectWS, 2000);
}

fetch('/api/health')
  .then((r) => r.json())
  .then((d) => {
    document.getElementById('version-badge')!.textContent = `v${d.version}`;
  })
  .catch(() => {});

interface MachineProfile {
  id: string;
  name: string;
  connectionKind: string;
  target: string;
}

const profileSelect = document.getElementById('profile-select') as HTMLSelectElement;
let loadedProfiles: MachineProfile[] = [];

function applyProfile(p: MachineProfile): void {
  (document.getElementById('conn-kind') as HTMLSelectElement).value = p.connectionKind || 'serial';
  (document.getElementById('conn-target') as HTMLInputElement).value = p.target || '';
}

profileSelect.addEventListener('change', () => {
  const found = loadedProfiles.find((p) => p.id === profileSelect.value);
  if (found) applyProfile(found);
});

fetch('/api/profiles')
  .then((r) => r.json())
  .then((d) => {
    loadedProfiles = d.profiles || [];
    profileSelect.innerHTML = loadedProfiles
      .map((p) => `<option value="${p.id}">${p.name}</option>`)
      .join('');
    if (loadedProfiles.length > 0) applyProfile(loadedProfiles[0]);
  })
  .catch(() => {});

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
  viewport.setTheme(theme);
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

fetch('/api/settings')
  .then((r) => r.json())
  .then((s) => {
    if (s.theme === 'light' || s.theme === 'dark') {
      applyTheme(s.theme);
    }
  })
  .catch(() => {});

interface ImportedShape {
  id: string;
  layer: string;
  color: string;
}

let importedShapes: ImportedShape[] = [];
let importedDocWidth = 120;
let importedDocHeight = 120;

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

document.getElementById('chk-stock')!.addEventListener('change', (ev) => {
  viewport.setStockVisible((ev.target as HTMLInputElement).checked);
});

document.getElementById('chk-rapids')!.addEventListener('change', (ev) => {
  viewport.setRapidsVisible((ev.target as HTMLInputElement).checked);
});

let rasterBase64 = '';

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
}

document.getElementById('design-file')!.addEventListener('change', async (ev) => {
  const file = (ev.target as HTMLInputElement).files?.[0];
  if (!file) {
    setDesignFileKind('none');
    return;
  }
  const lower = file.name.toLowerCase();
  viewport.clear();
  (document.getElementById('gcode-input') as HTMLTextAreaElement).value = '';

  if (lower.endsWith('.svg') || lower.endsWith('.dxf')) {
    rasterBase64 = '';
    setDesignFileKind('vector');
    document.getElementById('sim-summary')!.textContent = 'Imported — click Generate Toolpath';
    const content = await file.text();
    const format = lower.endsWith('.dxf') ? 'dxf' : 'svg';
    try {
      const doc = await postJSON('/api/cam/import', { format, content, dpi: 96, unitScaleMm: 1 });
      importedShapes = doc.shapes || [];
      importedDocWidth = Math.max(120, Math.ceil((doc.widthMm || 100) + 20));
      importedDocHeight = Math.max(120, Math.ceil((doc.heightMm || 100) + 20));
      renderLayerCheckboxes(importedShapes);
      log(`Imported ${importedShapes.length} shapes from ${file.name} (${doc.widthMm.toFixed(1)}x${doc.heightMm.toFixed(1)}mm)`);
      if (Array.isArray(doc.warnings)) {
        for (const w of doc.warnings) log(`⚠ Warning: ${w}`);
        document.getElementById('bounds-badge')!.textContent =
          doc.warnings.length > 0 ? `⚠ ${doc.warnings[0]}` : 'Import OK';
      }
    } catch (err) {
      log(`Import error: ${(err as Error).message}`);
    }
    return;
  }

  if (lower.endsWith('.png') || lower.endsWith('.jpg') || lower.endsWith('.jpeg')) {
    importedShapes = [];
    setDesignFileKind('raster');
    document.getElementById('sim-summary')!.textContent = 'Loaded image — click Generate Relief';
    const reader = new FileReader();
    reader.onload = () => {
      const res = String(reader.result || '');
      const comma = res.indexOf(',');
      rasterBase64 = comma >= 0 ? res.slice(comma + 1) : res;
      log(`Loaded raster image: ${file.name}`);
    };
    reader.readAsDataURL(file);
    return;
  }

  setDesignFileKind('none');
  log(`Unsupported design file type: ${file.name}`);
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
  const diam = parseFloat((document.getElementById('cam-diam') as HTMLInputElement).value) || 6;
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

  try {
    const res = await postJSON('/api/cam/generate', {
      job: {
        safeZ: 10,
        shapes: selectedShapes,
        operations: [{
          kind,
          profileSide,
          shapeIds,
          targetDepthMm: depth,
          rampLengthMm,
          tabs: tabCount > 0 ? { count: tabCount, widthMm: tabWidth, heightMm: Math.min(depth * 0.5, 2) } : undefined,
          tool: {
            number: 1, name: `${diam}mm Flat`, type: 'flat',
            diameterMm: diam, stepdownMm: stepdown, stepoverPct: 50,
            feedMmPerMin: feed, plungeMmPerMin: plunge, spindleRpm: 14000,
          },
        }],
      },
      stock: {
        widthX: importedDocWidth,
        depthY: importedDocHeight,
        heightZ: 12,
        resolutionMm: Math.max(0.5, Math.min(1.0, Math.max(importedDocWidth, importedDocHeight) / 300)),
      },
    });
    (document.getElementById('gcode-input') as HTMLTextAreaElement).value = res.gcode;
    viewport.renderSimulation(res.simulation);
    const gouges = res.simulation?.gougeWarnings?.length ?? 0;
    document.getElementById('sim-summary')!.textContent =
      `Est: ${(res.simulation?.totalDurationSec ?? 0).toFixed(1)}s | Gouges: ${gouges}`;
    log(`Generated ${res.gcode.split('\n').length} lines of G-code`);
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

  try {
    const res = await postJSON('/api/cam/raster', {
      imageBase64: rasterBase64,
      options: { widthMm, heightMm: widthMm, invert, smoothRadius: 1 },
      job: {
        safeZ: 10,
        maxDepthMm,
        skinAllowanceMm: 0.5,
        finishTool: {
          number: 1, diameterMm: 3.0, stepoverMm: 1.5, feedMmPerMin: 900, plungeMmPerMin: 250, spindleRpm: 16000,
        },
      },
    });
    (document.getElementById('gcode-input') as HTMLTextAreaElement).value = res.gcode;
    viewport.renderSimulation(res.simulation);
    const gouges = res.simulation?.gougeWarnings?.length ?? 0;
    document.getElementById('sim-summary')!.textContent =
      `Est: ${(res.simulation?.totalDurationSec ?? 0).toFixed(1)}s | Gouges: ${gouges}`;
    log(`Generated ${res.gcode.split('\n').length} lines of relief G-code`);
  } catch (err) {
    log(`Raster CAM error: ${(err as Error).message}`);
  }
});

setMode('design');
connectWS();
parseAndSimulate();
