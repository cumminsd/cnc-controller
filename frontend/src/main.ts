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
      <button class="tab-btn" data-mode="design">1. Design / CAM</button>
      <button class="tab-btn" data-mode="sim">2. Simulate</button>
      <button class="tab-btn active" data-mode="run">3. Run / Control</button>
    </div>
    <div class="status-pill">
      Status: <span id="machine-status" class="status-Idle">Disconnected</span>
      <span id="version-badge" style="color:#94a3b8; margin-left:8px;"></span>
    </div>
    <div class="safety">
      <button id="btn-theme" class="btn btn-icon" title="Toggle Dark/Light Theme">☀ Light</button>
      <button id="btn-hold" class="btn btn-hold">PAUSE (!)</button>
      <button id="btn-resume" class="btn btn-resume">RESUME (~)</button>
      <button id="btn-stop" class="btn btn-stop">STOP (0x18)</button>
    </div>
  </div>

  <div class="workspace">
    <div class="panel">
      <strong>Work Coordinates (G54)</strong>
      <div class="dro-row"><span class="dro-axis">X</span><span id="dro-x" class="dro-val">0.000</span></div>
      <div class="dro-row"><span class="dro-axis">Y</span><span id="dro-y" class="dro-val">0.000</span></div>
      <div class="dro-row"><span class="dro-axis">Z</span><span id="dro-z" class="dro-val">0.000</span></div>
      <div class="dro-row"><span class="dro-axis">A</span><span id="dro-a" class="dro-val">0.000</span></div>

      <hr style="border-color:#2a3441; width:100%;">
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

    <div class="panel">
      <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
        <strong>3D Toolpath &amp; Material Removal</strong>
        <span id="sim-summary" style="font-size:13px; color:#94a3b8;">Ready</span>
      </div>
      <div id="viewport" class="viewport-wrap">
        <div class="viewport-overlay" id="bounds-badge">No G-code loaded</div>
      </div>
      <textarea id="gcode-input" rows="4" spellcheck="false">${sampleGcode}</textarea>
      <div style="display:flex; gap:8px;">
        <button id="btn-simulate" class="btn btn-primary" style="flex:1;">Parse &amp; Simulate</button>
        <button id="btn-stream" class="btn btn-resume" style="flex:1;">Run Job</button>
      </div>
    </div>

    <div class="panel">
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
      <strong>Console</strong>
      <div id="console-log" class="console-log"></div>
    </div>
  </div>
`;

const viewport = new Viewport3D(document.getElementById('viewport')!);
const consoleEl = document.getElementById('console-log')!;
let jogStep = 1;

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
    document.getElementById('sim-summary')!.textContent =
      `Est: ${sim.totalDurationSec.toFixed(1)}s | Gouges: ${gouges}`;
    document.getElementById('bounds-badge')!.textContent = data.boundsOk
      ? 'Bounds OK'
      : `Bounds Warning: ${data.boundsError}`;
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

fetch('/api/settings')
  .then((r) => r.json())
  .then((s) => {
    if (s.theme === 'light' || s.theme === 'dark') {
      applyTheme(s.theme);
    }
  })
  .catch(() => {});

connectWS();
parseAndSimulate();
