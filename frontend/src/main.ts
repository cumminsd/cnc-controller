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
import { renderAppShell } from './layout';
import {
  VectorOpCard,
  RasterPassCard,
  LayerGroup,
  makeDefaultVectorCard,
  makeDefaultRasterCard,
  renderVectorCards,
  renderRasterCards,
} from './cam-cards';

const sessionId = `ui-${Math.random().toString(36).slice(2, 10)}`;

const app = document.querySelector<HTMLDivElement>('#app')!;
renderAppShell(app);

const designViewport = new Viewport3D(document.getElementById('design-viewport')!);
const simViewport = new Viewport3D(document.getElementById('sim-viewport')!);
const runViewport = new Viewport3D(document.getElementById('run-viewport')!);
const toolsViewport = new Viewport3D(document.getElementById('tools-viewport')!);
const consoleEl = document.getElementById('console-log')!;
const workspaceEl = document.getElementById('workspace')!;

function initPanelSplitters(): void {
  const MIN_PANEL_W = 220;
  const MAX_PANEL_W = 800;
  const MIN_CENTER_W = 320;
  const LEFT_DEFAULT = 290;
  const RIGHT_DEFAULT = 310;
  const TOOLS_DEFAULT = 360;

  const readStoredWidth = (key: string, fallback: number): number => {
    try {
      const raw = localStorage.getItem(key);
      if (!raw) return fallback;
      const n = parseInt(raw, 10);
      return Number.isFinite(n) && n >= MIN_PANEL_W && n <= MAX_PANEL_W ? n : fallback;
    } catch {
      return fallback;
    }
  };

  let leftW = readStoredWidth('cnc_left_panel_w', LEFT_DEFAULT);
  let rightW = readStoredWidth('cnc_right_panel_w', RIGHT_DEFAULT);
  let toolsW = readStoredWidth('cnc_tools_panel_w', TOOLS_DEFAULT);

  const applyWidths = (): void => {
    workspaceEl.style.setProperty('--left-panel-w', `${leftW}px`);
    workspaceEl.style.setProperty('--right-panel-w', `${rightW}px`);
    workspaceEl.style.setProperty('--tools-panel-w', `${toolsW}px`);
  };
  applyWidths();

  const attachSplitter = (el: HTMLElement | null, side: 'left' | 'right'): void => {
    if (!el) return;
    el.addEventListener('dblclick', () => {
      const mode = workspaceEl.getAttribute('data-mode') || 'design';
      if (side === 'left') {
        if (mode === 'tools') {
          toolsW = TOOLS_DEFAULT;
          try { localStorage.removeItem('cnc_tools_panel_w'); } catch {}
        } else {
          leftW = LEFT_DEFAULT;
          try { localStorage.removeItem('cnc_left_panel_w'); } catch {}
        }
      } else {
        rightW = RIGHT_DEFAULT;
        try { localStorage.removeItem('cnc_right_panel_w'); } catch {}
      }
      applyWidths();
    });

    el.addEventListener('pointerdown', (ev: PointerEvent) => {
      if (ev.button !== 0) return;
      ev.preventDefault();
      el.setPointerCapture(ev.pointerId);
      el.classList.add('dragging');
      document.body.style.cursor = 'col-resize';
      document.body.style.userSelect = 'none';

      const rect = workspaceEl.getBoundingClientRect();
      const mode = workspaceEl.getAttribute('data-mode') || 'design';

      const onMove = (moveEv: PointerEvent): void => {
        const availW = rect.width - 20; // padding (10px * 2)
        if (side === 'left') {
          const otherW = mode === 'tools' ? 0 : rightW + 20;
          const maxW = Math.max(MIN_PANEL_W, Math.min(MAX_PANEL_W, availW - otherW - MIN_CENTER_W));
          const next = Math.round(Math.max(MIN_PANEL_W, Math.min(maxW, moveEv.clientX - rect.left - 10)));
          if (mode === 'tools') {
            toolsW = next;
          } else {
            leftW = next;
          }
        } else {
          const otherW = mode === 'sim' ? 10 : leftW + 20;
          const maxW = Math.max(MIN_PANEL_W, Math.min(MAX_PANEL_W, availW - otherW - MIN_CENTER_W));
          const next = Math.round(Math.max(MIN_PANEL_W, Math.min(maxW, rect.right - 10 - moveEv.clientX)));
          rightW = next;
        }
        applyWidths();
      };

      const onUp = (): void => {
        el.classList.remove('dragging');
        document.body.style.cursor = '';
        document.body.style.userSelect = '';
        el.removeEventListener('pointermove', onMove);
        el.removeEventListener('pointerup', onUp);
        el.removeEventListener('pointercancel', onUp);
        try {
          if (side === 'left') {
            if (mode === 'tools') localStorage.setItem('cnc_tools_panel_w', String(toolsW));
            else localStorage.setItem('cnc_left_panel_w', String(leftW));
          } else {
            localStorage.setItem('cnc_right_panel_w', String(rightW));
          }
        } catch {
          // Ignore storage quota errors
        }
      };

      el.addEventListener('pointermove', onMove);
      el.addEventListener('pointerup', onUp);
      el.addEventListener('pointercancel', onUp);
    });
  };

  attachSplitter(document.getElementById('splitter-left'), 'left');
  attachSplitter(document.getElementById('splitter-right'), 'right');
}

initPanelSplitters();

interface DialogOptions {
  title?: string;
  okText?: string;
  cancelText?: string;
  danger?: boolean;
}

function showConfirm(message: string, opts: DialogOptions = {}): Promise<boolean> {
  return new Promise((resolve) => {
    const modal = document.getElementById('app-dialog-modal')!;
    const titleEl = document.getElementById('app-dialog-title')!;
    const msgEl = document.getElementById('app-dialog-message')!;
    const inputEl = document.getElementById('app-dialog-input') as HTMLInputElement;
    const btnOk = document.getElementById('app-dialog-ok') as HTMLButtonElement;
    const btnCancel = document.getElementById('app-dialog-cancel') as HTMLButtonElement;
    const btnX = document.getElementById('app-dialog-x') as HTMLButtonElement;

    titleEl.textContent = opts.title || 'Confirm';
    msgEl.textContent = message;
    inputEl.style.display = 'none';
    btnOk.textContent = opts.okText || 'OK';
    btnCancel.textContent = opts.cancelText || 'Cancel';
    btnOk.className = `btn ${opts.danger ? 'btn-stop' : 'btn-primary'}`;

    const cleanup = (result: boolean) => {
      modal.classList.remove('open');
      btnOk.removeEventListener('click', onOk);
      btnCancel.removeEventListener('click', onCancel);
      btnX.removeEventListener('click', onCancel);
      modal.removeEventListener('click', onBackdrop);
      document.removeEventListener('keydown', onKey);
      resolve(result);
    };
    const onOk = () => cleanup(true);
    const onCancel = () => cleanup(false);
    const onBackdrop = (ev: MouseEvent) => {
      if (ev.target === modal) cleanup(false);
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') cleanup(false);
      else if (ev.key === 'Enter') {
        ev.preventDefault();
        cleanup(true);
      }
    };

    btnOk.addEventListener('click', onOk);
    btnCancel.addEventListener('click', onCancel);
    btnX.addEventListener('click', onCancel);
    modal.addEventListener('click', onBackdrop);
    document.addEventListener('keydown', onKey);
    modal.classList.add('open');
    btnOk.focus();
  });
}

function showPrompt(title: string, defaultValue = '', okText = 'OK'): Promise<string | null> {
  return new Promise((resolve) => {
    const modal = document.getElementById('app-dialog-modal')!;
    const titleEl = document.getElementById('app-dialog-title')!;
    const msgEl = document.getElementById('app-dialog-message')!;
    const inputEl = document.getElementById('app-dialog-input') as HTMLInputElement;
    const btnOk = document.getElementById('app-dialog-ok') as HTMLButtonElement;
    const btnCancel = document.getElementById('app-dialog-cancel') as HTMLButtonElement;
    const btnX = document.getElementById('app-dialog-x') as HTMLButtonElement;

    titleEl.textContent = title;
    msgEl.textContent = '';
    inputEl.style.display = 'block';
    inputEl.value = defaultValue;
    btnOk.textContent = okText;
    btnCancel.textContent = 'Cancel';
    btnOk.className = 'btn btn-primary';

    const cleanup = (result: string | null) => {
      modal.classList.remove('open');
      inputEl.style.display = 'none';
      btnOk.removeEventListener('click', onOk);
      btnCancel.removeEventListener('click', onCancel);
      btnX.removeEventListener('click', onCancel);
      modal.removeEventListener('click', onBackdrop);
      document.removeEventListener('keydown', onKey);
      resolve(result);
    };
    const onOk = () => cleanup(inputEl.value);
    const onCancel = () => cleanup(null);
    const onBackdrop = (ev: MouseEvent) => {
      if (ev.target === modal) cleanup(null);
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') cleanup(null);
      else if (ev.key === 'Enter') {
        ev.preventDefault();
        cleanup(inputEl.value);
      }
    };

    btnOk.addEventListener('click', onOk);
    btnCancel.addEventListener('click', onCancel);
    btnX.addEventListener('click', onCancel);
    modal.addEventListener('click', onBackdrop);
    document.addEventListener('keydown', onKey);
    modal.classList.add('open');
    inputEl.focus();
    inputEl.select();
  });
}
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
  const hasVectorPass = activeVectorCards.some((c) => c.enabled && c.layers.length > 0);
  const hasRasterPass = activeRasterCards.some((c) => c.enabled);
  const canGenerate =
    (kind === 'vector' && importedShapes.length > 0 && hasVectorPass) ||
    (kind === 'raster' && rasterBase64.length > 0 && hasRasterPass) ||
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
  setDisabled('btn-jog-xy0', !connected || running || held);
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
  setDisabled('btn-zero-z-gauge', !connected || running || held);
  setDisabled('btn-set-ref-spot', !connected || running || held);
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
  const selId =
    kind === 'raster'
      ? (activeRasterCards.find((c) => c.enabled && c.role === 'finish') || activeRasterCards.find((c) => c.enabled))?.toolId
      : activeVectorCards.find((c) => c.enabled)?.toolId;
  const t = loadedTools.find((x) => x.id === selId) || loadedTools[0];
  if (t) {
    return { type: t.type, diameterMm: t.diameterMm, angleDeg: t.angleDeg, fluteLengthMm: t.fluteLengthMm };
  }
  return { type: 'flat', diameterMm: 6.35 };
}

function renderToolFilterCheckboxes(containerId: string, viewport: Viewport3D): void {
  const container = document.getElementById(containerId);
  if (!container) return;
  const toolNums = viewport.getToolNumbers();
  if (toolNums.length <= 1) {
    container.innerHTML = '';
    return;
  }
  container.innerHTML = '';
  const updateHidden = () => {
    const hidden = new Set<number>();
    container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]').forEach((chk) => {
      if (!chk.checked) hidden.add(Number(chk.value));
    });
    viewport.setHiddenTools(hidden);
  };
  for (const num of toolNums) {
    const def = loadedTools.find((t) => t.number === num);
    const labelText = def ? `T${num}: ${def.name}` : `T${num}`;
    const lbl = document.createElement('label');
    lbl.className = 'tool-filter-chk';
    const chk = document.createElement('input');
    chk.type = 'checkbox';
    chk.value = String(num);
    chk.checked = true;
    chk.addEventListener('change', updateHidden);
    const dot = document.createElement('span');
    dot.className = 'tool-color-dot';
    dot.style.background = viewport.getToolColor(num);
    const span = document.createElement('span');
    span.textContent = labelText;
    lbl.append(chk, dot, span);
    container.appendChild(lbl);
  }
}

function buildToolsByNumMap(): Record<number, { name?: string; type: string; diameterMm: number; angleDeg?: number; fluteLengthMm?: number; maxCutDepthMm?: number }> {
  const toolsByNum: Record<number, { name?: string; type: string; diameterMm: number; angleDeg?: number; fluteLengthMm?: number; maxCutDepthMm?: number }> = {};
  for (const lt of loadedTools) {
    if (lt.number > 0) {
      toolsByNum[lt.number] = {
        name: lt.name,
        type: lt.type,
        diameterMm: lt.diameterMm,
        angleDeg: lt.angleDeg,
        fluteLengthMm: lt.fluteLengthMm,
        maxCutDepthMm: lt.maxCutDepthMm,
      };
    }
  }
  return toolsByNum;
}

function applyDesignSimulation(sim: SimResult | null, badge: string): void {
  const gouges = sim?.gougeWarnings?.length ?? 0;
  const breakage = sim?.breakageWarnings?.length ?? 0;
  const summary = sim
    ? `Est: ${formatDuration(sim.totalDurationSec ?? 0)} | Gouges: ${gouges} | Breakage Risks: ${breakage}`
    : 'Ready';
  const effectiveBadge = breakage > 0 ? `⚠ ${breakage} Breakage Risk(s)` : badge;
  if (sim) {
    designViewport.renderSimulation(sim, getActiveSimTool(), buildToolsByNumMap());
    if (breakage > 0 && sim.breakageWarnings) {
      notify(`${breakage} breakage risk(s) detected (highlighted in red): ${sim.breakageWarnings[0].message}`, 'warn');
    }
  } else {
    designViewport.clear();
  }
  renderToolFilterCheckboxes('design-tool-filters', designViewport);
  document.getElementById('design-summary')!.textContent = summary;
  document.getElementById('design-bounds-badge')!.textContent = effectiveBadge;
  const p = activeProject();
  if (p) {
    p.designSim = sim;
    p.designSummary = summary;
    p.designBoundsBadge = effectiveBadge;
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
    const toolsByNum = buildToolsByNumMap();
    const data = await postJSON('/api/gcode/parse', {
      gcode,
      stock: getActiveStock(),
      toolRadiusMm: tool.diameterMm * 0.5,
      tool,
      tools: toolsByNum,
      limits: activeProfile?.limits,
    });
    const sim: SimResult = data.simulation;
    simViewport.renderSimulation(sim, tool, toolsByNum);
    renderToolFilterCheckboxes('sim-tool-filters', simViewport);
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
  await postJSON('/api/machine/disconnect', { sessionId });
  setMachineStatusUI('Disconnected');
  log('Disconnected');
});

document.getElementById('btn-go-xy-zero')!.addEventListener('click', () =>
  postJSON('/api/machine/go-xy-zero', { sessionId, safeZ: activeProfile?.safeZ ?? 15 }).catch((e) => log(e.message))
);
document.getElementById('btn-jog-xy0')!.addEventListener('click', () =>
  postJSON('/api/machine/go-xy-zero', { sessionId, safeZ: activeProfile?.safeZ ?? 15 }).catch((e) => log(e.message))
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

  if (
    runQueue.length > 0 &&
    (await showConfirm(`Load the next queued job "${runQueue[0].name}"?`, {
      title: 'Load Next Queued Job',
      okText: 'Load Job',
      cancelText: 'Leave Empty',
    }))
  ) {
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
let m6JogStep = 1;
let refStockMPosZ: number | null = null;
interface ToolRefSpot {
  mposX: number;
  mposY: number;
  mposZ: number;
  gaugeMm: number;
}
let savedRefSpot: ToolRefSpot | null = null;
try {
  const rawSpot = localStorage.getItem('cnc_tool_ref_spot');
  if (rawSpot) savedRefSpot = JSON.parse(rawSpot);
  const rawGauge = localStorage.getItem('cnc_feeler_gauge_mm');
  if (rawGauge) {
    setVal('zero-gauge-mm', rawGauge);
    setVal('m6-gauge', rawGauge);
  }
} catch {
  // Ignore storage errors
}

let m6Method: 'gauge' | 'ref' | 'probe' = 'gauge';
function setM6Method(method: 'gauge' | 'ref' | 'probe'): void {
  m6Method = method;
  document.querySelectorAll<HTMLButtonElement>('.m6-method-tab').forEach((b) => {
    b.classList.toggle('active', b.dataset.m6Method === method);
  });
  document.getElementById('m6-gauge-wrap')!.style.display = method === 'gauge' ? 'flex' : 'none';
  document.getElementById('m6-plate-wrap')!.style.display = method === 'probe' ? 'flex' : 'none';
  document.getElementById('btn-m6-gauge')!.style.display = method === 'gauge' ? 'inline-flex' : 'none';
  document.getElementById('btn-m6-goto-ref')!.style.display = method === 'ref' ? 'inline-flex' : 'none';
  document.getElementById('btn-m6-ref-offset')!.style.display = method === 'ref' ? 'inline-flex' : 'none';
  document.getElementById('btn-m6-rezero')!.style.display = method === 'probe' ? 'inline-flex' : 'none';
  document.getElementById('m6-method-hint')!.textContent =
    method === 'gauge'
      ? '1. Lift Z & swap bit. 2. Jog bit down onto your feeler gauge on an uncut part of the stock. 3. Click Set Z = Gauge & Resume.'
      : method === 'ref'
        ? '1. Lift Z & swap bit. 2. Click Go to Ref Spot, then jog bit down onto your feeler gauge at that spot. 3. Click Apply Offset & Resume.'
        : '1. Lift Z & swap bit. 2. Place your touch plate on the stock under the bit. 3. Click Probe Z & Resume.';
  updateM6LiveReadout();
}

document.querySelectorAll<HTMLButtonElement>('.m6-method-tab').forEach((btn) => {
  btn.addEventListener('click', () => {
    const m = btn.dataset.m6Method;
    setM6Method(m === 'ref' ? 'ref' : m === 'probe' ? 'probe' : 'gauge');
  });
});

function updateRefSpotUI(): void {
  const statusEl = document.getElementById('ref-spot-status');
  if (statusEl) {
    statusEl.textContent = savedRefSpot
      ? `Ref MPos (${savedRefSpot.mposX.toFixed(1)}, ${savedRefSpot.mposY.toFixed(1)}, Z:${savedRefSpot.mposZ.toFixed(2)})`
      : 'No ref spot';
  }
  const hasSpot = savedRefSpot !== null;
  setDisabled('btn-m6-goto-ref', !hasSpot);
  setDisabled('btn-m6-ref-offset', !hasSpot);
  const refTab = document.querySelector<HTMLButtonElement>('.m6-method-tab[data-m6-method="ref"]');
  if (refTab) refTab.disabled = !hasSpot;
  if (!hasSpot && m6Method === 'ref') setM6Method('gauge');
}
updateRefSpotUI();

function updateM6LiveReadout(): void {
  if (!m6Modal.classList.contains('open')) return;
  document.getElementById('m6-wpos-z')!.textContent = lastWPos.z.toFixed(3);
  document.getElementById('m6-mpos-z')!.textContent = lastMPos.z.toFixed(3);
  const deltaEl = document.getElementById('m6-delta-z')!;
  const gauge = Math.max(0, valNum('m6-gauge', 1.0));
  if (m6Method === 'ref' && savedRefSpot !== null) {
    const dz = lastMPos.z - savedRefSpot.mposZ;
    deltaEl.textContent = `${dz >= 0 ? '+' : ''}${dz.toFixed(3)} mm (vs Ref)`;
  } else if (refStockMPosZ !== null) {
    const dz = (lastMPos.z - gauge) - refStockMPosZ;
    deltaEl.textContent = `${dz >= 0 ? '+' : ''}${dz.toFixed(3)} mm (vs Stock)`;
  } else {
    deltaEl.textContent = '—';
  }
}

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
    .then(() => {
      refStockMPosZ = lastMPos.z;
      log(`Zeroed X, Y, Z work coordinates (Ref Stock Z0 MPos=${lastMPos.z.toFixed(3)})`);
    })
    .catch((e) => log(`Zero error: ${e.message}`));
});

document.querySelectorAll<HTMLButtonElement>('[data-zero-axis]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const axis = btn.dataset.zeroAxis!;
    sendMDI(`G10 L20 P0 ${axis}0`)
      .then(() => {
        if (axis === 'Z') refStockMPosZ = lastMPos.z;
        log(`Zeroed ${axis}`);
      })
      .catch((e) => log(`Zero ${axis} error: ${e.message}`));
  });
});

document.getElementById('zero-gauge-mm')!.addEventListener('change', () => {
  const g = Math.max(0, valNum('zero-gauge-mm', 1.0));
  setVal('m6-gauge', g);
  try { localStorage.setItem('cnc_feeler_gauge_mm', String(g)); } catch {}
});

document.getElementById('m6-gauge')!.addEventListener('change', () => {
  const g = Math.max(0, valNum('m6-gauge', 1.0));
  setVal('zero-gauge-mm', g);
  try { localStorage.setItem('cnc_feeler_gauge_mm', String(g)); } catch {}
  updateM6LiveReadout();
});

document.getElementById('btn-zero-z-gauge')!.addEventListener('click', () => {
  const gauge = Math.max(0, valNum('zero-gauge-mm', 1.0));
  sendMDI(`G10 L20 P0 Z${gauge.toFixed(3)}`)
    .then(() => {
      refStockMPosZ = lastMPos.z - gauge;
      log(`Set Z = ${gauge.toFixed(3)}mm (feeler gauge). Stock Z0 MPos=${refStockMPosZ.toFixed(3)}`);
    })
    .catch((e) => log(`Zero Z gauge error: ${e.message}`));
});

document.getElementById('btn-set-ref-spot')!.addEventListener('click', () => {
  const gauge = Math.max(0, valNum('zero-gauge-mm', 1.0));
  savedRefSpot = {
    mposX: lastMPos.x,
    mposY: lastMPos.y,
    mposZ: lastMPos.z,
    gaugeMm: gauge,
  };
  try { localStorage.setItem('cnc_tool_ref_spot', JSON.stringify(savedRefSpot)); } catch {}
  updateRefSpotUI();
  log(`Saved Reference Spot at MPos (${savedRefSpot.mposX.toFixed(2)}, ${savedRefSpot.mposY.toFixed(2)}, Z:${savedRefSpot.mposZ.toFixed(3)})`);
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

document.querySelectorAll<HTMLButtonElement>('.m6-step-btn').forEach((btn) => {
  btn.addEventListener('click', () => {
    document.querySelectorAll('.m6-step-btn').forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
    m6JogStep = parseFloat(btn.dataset.m6Step || '1') || 1;
  });
});

document.querySelectorAll<HTMLButtonElement>('[data-m6-jog]').forEach((btn) => {
  btn.addEventListener('click', () => {
    const [dx, dy, dz] = btn.dataset.m6Jog!.split(',').map((v) => parseFloat(v) * m6JogStep);
    postJSON('/api/machine/jog', { sessionId, dx, dy, dz, feed: 1200 }).catch((e) => {
      document.getElementById('m6-modal-msg')!.textContent = `Jog error: ${e.message}`;
    });
  });
});

document.getElementById('btn-m6-lift')!.addEventListener('click', () => {
  postJSON('/api/machine/jog', { sessionId, dx: 0, dy: 0, dz: 25, feed: 1200 }).catch((e) => {
    document.getElementById('m6-modal-msg')!.textContent = `Lift error: ${e.message}`;
  });
});

document.getElementById('btn-m6-gauge')!.addEventListener('click', async () => {
  const gauge = Math.max(0, valNum('m6-gauge', 1.0));
  const spindleRpm = valNum('m6-rpm', 14000);
  const safeZ = activeProfile?.safeZ ?? 15;
  const newZ0MPos = lastMPos.z - gauge;
  const deltaStr = refStockMPosZ !== null
    ? ` (Bit ΔZ: ${(newZ0MPos - refStockMPosZ) >= 0 ? '+' : ''}${(newZ0MPos - refStockMPosZ).toFixed(3)}mm)`
    : '';
  document.getElementById('m6-modal-msg')!.textContent = `Setting Z=${gauge.toFixed(3)}mm, retracting to SafeZ, returning to XY...`;
  try {
    await postJSON('/api/machine/toolchange/manual', {
      sessionId,
      newWorkZ: gauge,
      safeZ,
      savedXY: m6SavedXY,
      spindleRpm,
    });
    refStockMPosZ = newZ0MPos;
    waitingToolChange = false;
    m6Modal.classList.remove('open');
    updateControlStates();
    log(`Set Z=${gauge.toFixed(3)}mm${deltaStr} and resumed M6 job`);
  } catch (e) {
    document.getElementById('m6-modal-msg')!.textContent = `Resume failed: ${(e as Error).message}`;
  }
});

document.getElementById('btn-m6-goto-ref')!.addEventListener('click', async () => {
  if (!savedRefSpot) return;
  const safeZ = activeProfile?.safeZ ?? 15;
  document.getElementById('m6-modal-msg')!.textContent = 'Moving to saved Reference Spot...';
  try {
    await sendMDI(`G90 G0 Z${safeZ.toFixed(3)}`);
    await sendMDI(`G53 G0 X${savedRefSpot.mposX.toFixed(3)} Y${savedRefSpot.mposY.toFixed(3)}`);
    document.getElementById('m6-modal-msg')!.textContent = 'At Ref Spot. Jog Z down to touch feeler gauge, then click "Apply Ref Offset & Resume".';
  } catch (e) {
    document.getElementById('m6-modal-msg')!.textContent = `Move failed: ${(e as Error).message}`;
  }
});

document.getElementById('btn-m6-ref-offset')!.addEventListener('click', async () => {
  if (!savedRefSpot) return;
  const spindleRpm = valNum('m6-rpm', 14000);
  const safeZ = activeProfile?.safeZ ?? 15;
  const deltaZ = lastMPos.z - savedRefSpot.mposZ;
  const newWorkZ = lastWPos.z - deltaZ;
  document.getElementById('m6-modal-msg')!.textContent = `Applying Bit ΔZ ${deltaZ >= 0 ? '+' : ''}${deltaZ.toFixed(3)}mm and resuming...`;
  try {
    await postJSON('/api/machine/toolchange/manual', {
      sessionId,
      newWorkZ,
      safeZ,
      savedXY: m6SavedXY,
      spindleRpm,
    });
    savedRefSpot.mposZ = lastMPos.z;
    try { localStorage.setItem('cnc_tool_ref_spot', JSON.stringify(savedRefSpot)); } catch {}
    updateRefSpotUI();
    waitingToolChange = false;
    m6Modal.classList.remove('open');
    updateControlStates();
    log(`Applied bit length offset ΔZ=${deltaZ >= 0 ? '+' : ''}${deltaZ.toFixed(3)}mm and resumed M6 job`);
  } catch (e) {
    document.getElementById('m6-modal-msg')!.textContent = `Apply offset failed: ${(e as Error).message}`;
  }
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
      updateM6LiveReadout();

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
      setM6Method(activeProfile?.zeroMethod === 'feeler-gauge' ? 'gauge' : 'probe');
      document.getElementById('m6-modal-desc')!.textContent =
        `Tool T${data.toolNumber} requested at (X=${m6SavedXY.x.toFixed(2)}, Y=${m6SavedXY.y.toFixed(2)}). Swap the bit, then choose how to continue:`;
      document.getElementById('m6-modal-msg')!.textContent = '';
      m6Modal.classList.add('open');
      updateRefSpotUI();
      updateM6LiveReadout();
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
      const normalized = String(d.wsAddr).replace(/^0\.0\.0\.0:/, '127.0.0.1:').replace(/^:/, '127.0.0.1:');
      wsEndpoint = `ws://${normalized}/ws`;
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
  zeroMethod?: 'probe' | 'feeler-gauge';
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
  maxCutDepthMm?: number;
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

let activeVectorCards: VectorOpCard[] = [];
let activeRasterCards: RasterPassCard[] = [];
let expandedCamCardId = '';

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
  const usesGauge = p.zeroMethod === 'feeler-gauge';
  const gaugeCard = document.getElementById('gauge-zero-card');
  if (gaugeCard) gaugeCard.style.display = usesGauge ? 'flex' : 'none';
  const probeBtn = document.getElementById('btn-probe-z');
  if (probeBtn) probeBtn.style.display = usesGauge ? 'none' : 'inline-flex';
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
  setVal('cfg-m-zero-method', p?.zeroMethod === 'feeler-gauge' ? 'feeler-gauge' : 'probe');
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
    zeroMethod: (document.getElementById('cfg-m-zero-method') as HTMLSelectElement).value === 'feeler-gauge' ? 'feeler-gauge' : 'probe',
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
  if (!(await showConfirm(`Delete machine profile "${found?.name || editingMachineId}"?`, {
    title: 'Delete Machine Profile',
    okText: 'Delete',
    danger: true,
  }))) return;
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
    !(await showConfirm(
      'Ensure the work area is clear and limit switches are wired.\n\nThis will home ($H) the machine and slowly step Z, X, and Y to their far limit switches to measure travel.',
      { title: 'Detect Machine Limits', okText: 'Start Detection' }
    ))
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
  setVal('cfg-t-maxcut', t?.maxCutDepthMm ?? 0);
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
  if (!(await showConfirm(`Delete tool "${found?.name || editingToolId}"?`, {
    title: 'Delete Tool',
    okText: 'Delete',
    danger: true,
  }))) return;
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
  syncCamCardsUI();
}

async function refreshTools(): Promise<void> {
  const res = await fetch('/api/tools');
  const d = await res.json();
  loadedTools = d.tools || [];
  renderToolSelects();
}

cfgToolFilter.addEventListener('change', () => renderToolList());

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
  const stepdownMm = valNum('cfg-t-stepdown', 0);
  if (stepdownMm <= 0) {
    document.getElementById('cfg-tool-msg')!.textContent = 'Stepdown must be greater than 0.';
    return;
  }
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
    maxCutDepthMm: Math.max(0, valNum('cfg-t-maxcut', 0)),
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

function shapeLayerKey(sh: ImportedShape): string {
  return `${sh.layer || 'default'}|${sh.color || '#000000'}`;
}

function getLayerGroupsFromShapes(shapes: ImportedShape[]): LayerGroup[] {
  const groups = new Map<string, LayerGroup>();
  for (const sh of shapes) {
    const key = shapeLayerKey(sh);
    const existing = groups.get(key);
    if (existing) {
      existing.count++;
    } else {
      const label = sh.layer ? `${sh.layer} (${sh.color})` : sh.color;
      groups.set(key, { key, label, count: 1, white: isHiddenByDefaultLayer(sh.layer, sh.color) });
    }
  }
  return Array.from(groups.values());
}

function syncCamCardsUI(): void {
  const listEl = document.getElementById('cam-cards-list');
  if (!listEl) return;
  const kind = activeProject()?.sourceKind ?? 'none';
  const cb = {
    onToggleExpand: (id: string) => {
      expandedCamCardId = expandedCamCardId === id ? '' : id;
      syncCamCardsUI();
    },
    onChange: () => {
      markActiveProjectDirty();
      updateControlStates();
    },
    onRerender: () => {
      markActiveProjectDirty();
      syncCamCardsUI();
      updateControlStates();
    },
  };

  if (kind === 'vector') {
    const groups = getLayerGroupsFromShapes(importedShapes);
    if (activeVectorCards.length === 0 && loadedTools.length > 0) {
      const visibleKeys = groups.filter((g) => !g.white).map((g) => g.key);
      activeVectorCards = [makeDefaultVectorCard(loadedTools[0], visibleKeys)];
    }
    renderVectorCards(listEl, activeVectorCards, loadedTools, groups, expandedCamCardId, cb);
  } else if (kind === 'raster') {
    if (activeRasterCards.length === 0 && loadedTools.length > 0) {
      const finishTool = loadedTools.find((t) => t.type === 'ball') || loadedTools[0];
      activeRasterCards = [makeDefaultRasterCard('finish', finishTool)];
    }
    renderRasterCards(listEl, activeRasterCards, loadedTools, expandedCamCardId, cb);
  } else {
    listEl.innerHTML = '';
  }
}

document.getElementById('btn-add-cam-card')?.addEventListener('click', () => {
  const kind = activeProject()?.sourceKind ?? 'none';
  if (kind === 'vector') {
    const groups = getLayerGroupsFromShapes(importedShapes);
    const visibleKeys = groups.filter((g) => !g.white).map((g) => g.key);
    const card = makeDefaultVectorCard(loadedTools[0], visibleKeys);
    activeVectorCards.push(card);
    expandedCamCardId = card.id;
  } else if (kind === 'raster') {
    const flatTool = loadedTools.find((t) => t.type === 'flat') ?? loadedTools[0];
    const card = makeDefaultRasterCard('rough', flatTool);
    const firstFinishIdx = activeRasterCards.findIndex((c) => c.role === 'finish');
    if (firstFinishIdx >= 0) {
      activeRasterCards.splice(firstFinishIdx, 0, card);
    } else {
      activeRasterCards.push(card);
    }
    expandedCamCardId = card.id;
  }
  markActiveProjectDirty();
  syncCamCardsUI();
  updateControlStates();
});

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
    const groups = getLayerGroupsFromShapes(importedShapes);
    const visibleKeys = groups.filter((g) => !g.white).map((g) => g.key);
    activeVectorCards = loadedTools.length > 0 ? [makeDefaultVectorCard(loadedTools[0], visibleKeys)] : [];
    expandedCamCardId = activeVectorCards[0]?.id || '';
    syncCamCardsUI();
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
  if (designInUse && !(await showConfirm('Design / CAM already has a file open. Replace it with the source file?', {
    title: 'Replace Open Design',
    okText: 'Replace',
  }))) {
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
  document.getElementById('cam-transform-card')!.style.display = kind !== 'none' ? 'flex' : 'none';
  document.getElementById('cam-cards-section')!.style.display = (kind === 'vector' || kind === 'raster') ? 'flex' : 'none';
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
  syncCamCardsUI();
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
    const finishTool = loadedTools.find((t) => t.type === 'ball') || loadedTools[0];
    activeRasterCards = finishTool ? [makeDefaultRasterCard('finish', finishTool)] : [];
    expandedCamCardId = activeRasterCards[0]?.id || '';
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
  const enabledCards = activeVectorCards.filter((c) => c.enabled && c.layers.length > 0);
  const activeKeys = new Set<string>();
  for (const c of enabledCards) {
    for (const k of c.layers) activeKeys.add(k);
  }
  let selectedShapes = baseShapes.filter((s) => activeKeys.has(shapeLayerKey(s)));
  if (selectedShapes.length === 0) {
    log('Enable at least one tool operation with at least one layer to cut');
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

  const shapesByLayer = new Map<string, ImportedShape[]>();
  for (const sh of selectedShapes) {
    const k = shapeLayerKey(sh);
    const list = shapesByLayer.get(k);
    if (list) list.push(sh);
    else shapesByLayer.set(k, [sh]);
  }

  const operations: Record<string, any>[] = [];
  for (const card of enabledCards) {
    const layerShapes: ImportedShape[] = [];
    for (const k of card.layers) {
      const list = shapesByLayer.get(k);
      if (list) layerShapes.push(...list);
    }
    if (layerShapes.length === 0) continue;

    const cardTool = loadedTools.find((t) => t.id === card.toolId) ?? loadedTools[0];
    const diam = cardTool?.diameterMm ?? 6.35;
    const depth = Math.max(0.1, card.depthMm || 3);
    const feed = Math.max(10, card.feedMmPerMin || 800);
    const plunge = Math.max(10, card.plungeMmPerMin || 200);
    const stepdown = Math.max(0.1, card.stepdownMm || Math.min(depth, 3));
    const stepoverPct = Math.max(1, Math.min(100, card.stepoverPct || 50));
    const spindleRpm = Math.max(1000, card.spindleRpm || 14000);

    const kind =
      card.op === 'pocket'
        ? 'pocket'
        : card.op === 'facing'
          ? 'facing'
          : card.op === 'drill'
            ? 'drill'
            : card.op === 'vcarve'
              ? 'vcarve'
              : 'profile';
    const profileSide =
      card.op === 'profile-inside' ? 'inside' : card.op === 'profile-on' ? 'on' : 'outside';

    let facingW = 0;
    let facingH = 0;
    if (kind === 'facing') {
      let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
      for (const sh of layerShapes) {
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

    operations.push({
      kind,
      profileSide,
      shapeIds: layerShapes.map((s) => s.id),
      widthMm: facingW,
      heightMm: facingH,
      targetDepthMm: depth,
      rampLengthMm: Math.max(0, card.rampLengthMm || 0),
      climb: Boolean(card.climb),
      restRoughDiamMm: Math.max(0, card.restRoughDiamMm || 0),
      fillet: card.fillet || '',
      tabs: card.tabCount > 0 ? { count: card.tabCount, widthMm: Math.max(0.5, card.tabWidthMm || 4), heightMm: Math.min(depth * 0.5, 2) } : undefined,
      tool: {
        number: cardTool?.number ?? 1,
        name: cardTool?.name ?? `${diam}mm`,
        type: cardTool?.type ?? 'flat',
        diameterMm: diam,
        fluteLengthMm: cardTool?.fluteLengthMm ?? 20,
        maxCutDepthMm: cardTool?.maxCutDepthMm ?? 0,
        angleDeg: cardTool?.angleDeg ?? 0,
        stepdownMm: stepdown,
        stepoverPct,
        feedMmPerMin: feed,
        plungeMmPerMin: plunge,
        spindleRpm,
      },
    });
  }

  const safeZ = activeProfile?.safeZ ?? 10;

  const targetProj = activeProject();
  try {
    const res = await postJSON('/api/cam/generate', {
      sourcePath: currentSourcePath,
      job: {
        safeZ,
        shapes: selectedShapes,
        operations,
      },
      stock: getActiveStock(),
    });
    if (targetProj && activeProjectId !== targetProj.id) {
      targetProj.designGCode = res.gcode;
      targetProj.designSim = res.simulation;
      targetProj.designBoundsBadge = 'Toolpath Ready';
      targetProj.dirty = true;
      renderProjectTabs();
      return;
    }
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = res.gcode;
    applyDesignSimulation(res.simulation, 'Toolpath Ready');
    log(`Generated ${countLines(res.gcode)} lines of G-code (${operations.length} operation${operations.length === 1 ? '' : 's'})`);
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
  const enabledCards = activeRasterCards.filter((c) => c.enabled);
  if (enabledCards.length === 0) {
    log('Enable at least one tool pass in Tool Operations');
    return;
  }
  const widthMm = parseFloat((document.getElementById('raster-width') as HTMLInputElement).value) || 100;
  const heightMm = parseFloat((document.getElementById('raster-height') as HTMLInputElement).value) || widthMm;
  const maxDepthMm = parseFloat((document.getElementById('raster-depth') as HTMLInputElement).value) || 6;
  const invert = (document.getElementById('raster-invert') as HTMLInputElement).checked;
  const smoothRadius = Math.max(0, Math.round(valNum('raster-smooth', 1)));

  const finishCard = [...enabledCards].reverse().find((c) => c.role === 'finish') ?? enabledCards[enabledCards.length - 1];
  const roughCards = enabledCards.filter((c) => c.id !== finishCard.id);

  const finishTool = loadedTools.find((t) => t.id === finishCard.toolId) ?? loadedTools[0];
  const safeZ = activeProfile?.safeZ ?? 10;
  const finishDiam = finishTool?.diameterMm ?? 3.0;
  const stepoverPct = Math.max(1, Math.min(100, finishCard.stepoverPct || 15));
  const stepoverMm = Math.max(0.2, finishDiam * (stepoverPct / 100));
  const feed = Math.max(10, finishCard.feedMmPerMin || 900);
  const plunge = Math.max(10, finishCard.plungeMmPerMin || 250);
  const stepdown = Math.max(0.2, finishCard.stepdownMm || 3.0);
  const skinAllowanceMm = Math.max(0, finishCard.skinMm ?? 0);

  const roughTools = roughCards
    .map((rc) => {
      const rt = loadedTools.find((t) => t.id === rc.toolId);
      if (!rt) return null;
      const rStepover = Math.max(0.3, rt.diameterMm * (Math.max(10, rc.stepoverPct || rt.stepoverPct || 40) / 100));
      return {
        number: rt.number,
        name: rt.name,
        type: rt.type,
        diameterMm: rt.diameterMm,
        maxCutDepthMm: rt.maxCutDepthMm ?? 0,
        stepdownMm: Math.max(0.2, rc.stepdownMm || rt.stepdownMm || stepdown),
        stepoverMm: rStepover,
        feedMmPerMin: Math.max(10, rc.feedMmPerMin || rt.feedMmPerMin || feed),
        plungeMmPerMin: Math.max(10, rc.plungeMmPerMin || rt.plungeMmPerMin || plunge),
        spindleRpm: Math.max(1000, rc.spindleRpm || rt.spindleRpm || 14000),
        skinAllowanceMm: Math.max(0, rc.skinMm ?? 0.5),
      };
    })
    .filter((x): x is NonNullable<typeof x> => x !== null);

  const targetProj = activeProject();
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
      stock: getActiveStock(),
      job: {
        safeZ,
        maxDepthMm,
        skinAllowanceMm,
        roughTools: roughTools.length > 0 ? roughTools : undefined,
        finishTool: {
          number: finishTool?.number ?? 1,
          name: finishTool?.name ?? `${finishDiam}mm`,
          type: finishTool?.type ?? 'ball',
          diameterMm: finishDiam,
          maxCutDepthMm: finishTool?.maxCutDepthMm ?? 0,
          stepdownMm: stepdown,
          stepoverMm,
          feedMmPerMin: feed,
          plungeMmPerMin: plunge,
          spindleRpm: Math.max(1000, finishCard.spindleRpm || finishTool?.spindleRpm || 16000),
        },
      },
    });
    if (targetProj && activeProjectId !== targetProj.id) {
      targetProj.designGCode = res.gcode;
      targetProj.designSim = res.simulation;
      targetProj.designBoundsBadge = 'Relief Ready';
      targetProj.dirty = true;
      renderProjectTabs();
      return;
    }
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
    await fetch(`/api/machine/sd?sessionId=${encodeURIComponent(sessionId)}`);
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
  return {
    vectorCards: activeVectorCards.map((c) => ({ ...c, layers: [...c.layers] })),
    rasterCards: activeRasterCards.map((c) => ({ ...c })),
    trScale: valNum('tr-scale', 1),
    trRot: valNum('tr-rot', 0),
    trTx: valNum('tr-tx', 0),
    trTy: valNum('tr-ty', 0),
    trMirrorX: (document.getElementById('tr-mirrorx') as HTMLInputElement).checked,
    trMirrorY: (document.getElementById('tr-mirrory') as HTMLInputElement).checked,
    trAlign: (document.getElementById('tr-align') as HTMLInputElement).checked,
    rasterWidth: valNum('raster-width', 100),
    rasterHeight: valNum('raster-height', 100),
    rasterDepth: valNum('raster-depth', 6),
    rasterInvert: (document.getElementById('raster-invert') as HTMLInputElement).checked,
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

function migrateLegacyVectorCards(params: Record<string, any>): VectorOpCard[] {
  const defTool = loadedTools.find((t) => t.id === params.camToolId) ?? loadedTools[0];
  const defOp = params.camOp || 'profile-outside';
  const defDepth = Number(params.camDepth) || 3;
  const defFeed = Number(params.camFeed) || defTool?.feedMmPerMin || 800;
  const defPlunge = Number(params.camPlunge) || defTool?.plungeMmPerMin || 200;
  const defStepdown = Math.max(0.1, Number(params.camStepdown) || defTool?.stepdownMm || 3);
  const tabCount = Number(params.camTabCount) || 0;
  const tabWidthMm = Number(params.camTabWidth) || 4;
  const rampLengthMm = Number(params.camRamp) || 0;
  const restRoughDiamMm = Number(params.camRestDiam) || 0;
  const fillet = params.camFillet || '';
  const climb = Boolean(params.camClimb);

  if (Array.isArray(params.layerOps) && params.layerOps.length > 0) {
    const out: VectorOpCard[] = [];
    for (const lo of params.layerOps) {
      if (!lo.enabled) continue;
      const useOverride = Boolean(lo.toolId);
      const t = (useOverride ? loadedTools.find((x) => x.id === lo.toolId) : undefined) ?? defTool;
      const op = lo.op || defOp;
      const depth = parseFloat(lo.depth) > 0 ? parseFloat(lo.depth) : defDepth;
      const prev = out[out.length - 1];
      if (prev && prev.toolId === (t?.id ?? '') && prev.op === op && prev.depthMm === depth) {
        prev.layers.push(lo.key);
        continue;
      }
      const card = makeDefaultVectorCard(t, [lo.key]);
      card.op = op;
      card.depthMm = depth;
      if (!useOverride) {
        card.feedMmPerMin = defFeed;
        card.plungeMmPerMin = defPlunge;
        card.stepdownMm = defStepdown;
      }
      card.tabCount = tabCount;
      card.tabWidthMm = tabWidthMm;
      card.rampLengthMm = rampLengthMm;
      card.restRoughDiamMm = restRoughDiamMm;
      card.fillet = fillet;
      card.climb = climb;
      out.push(card);
    }
    if (out.length > 0) return out;
  }

  const allGroups = getLayerGroupsFromShapes(importedShapes);
  const layers = Array.isArray(params.checkedLayers)
    ? params.checkedLayers
    : allGroups.filter((g) => !g.white).map((g) => g.key);
  const card = makeDefaultVectorCard(defTool, layers);
  card.op = defOp;
  card.depthMm = defDepth;
  card.feedMmPerMin = defFeed;
  card.plungeMmPerMin = defPlunge;
  card.stepdownMm = defStepdown;
  card.tabCount = tabCount;
  card.tabWidthMm = tabWidthMm;
  card.rampLengthMm = rampLengthMm;
  card.restRoughDiamMm = restRoughDiamMm;
  card.fillet = fillet;
  card.climb = climb;
  return [card];
}

function migrateLegacyRasterCards(params: Record<string, any>): RasterPassCard[] {
  const out: RasterPassCard[] = [];
  const defFeed = Number(params.camFeed) || 900;
  const defPlunge = Number(params.camPlunge) || 250;
  const defStepdown = Math.max(0.2, Number(params.camStepdown) || 3);
  const defSkin = params.rasterSkin != null ? Number(params.rasterSkin) : 0.5;
  if (Array.isArray(params.rasterRoughPasses)) {
    for (const rp of params.rasterRoughPasses) {
      const rt = loadedTools.find((t) => t.id === rp.toolId) ?? loadedTools[0];
      const card = makeDefaultRasterCard('rough', rt);
      if (rp.stepdownMm > 0) card.stepdownMm = rp.stepdownMm;
      if (rp.skinMm != null) card.skinMm = rp.skinMm;
      out.push(card);
    }
  }
  const ft = loadedTools.find((t) => t.id === params.rasterToolId) ?? loadedTools.find((t) => t.type === 'ball') ?? loadedTools[0];
  const fCard = makeDefaultRasterCard('finish', ft);
  fCard.feedMmPerMin = defFeed;
  fCard.plungeMmPerMin = defPlunge;
  fCard.stepdownMm = defStepdown;
  if (params.rasterStepoverPct != null) fCard.stepoverPct = Number(params.rasterStepoverPct);
  fCard.skinMm = defSkin;
  out.push(fCard);
  return out;
}

function resetParamInputsToDefaults(): void {
  resetTransformInputs();
  setVal('raster-width', 100);
  setVal('raster-height', 100);
  setVal('raster-depth', 6);
  (document.getElementById('raster-invert') as HTMLInputElement).checked = false;
  setVal('raster-smooth', 1);
  setVal('mesh-strategy', 'dropcutter');
  setVal('mesh-cutter-type', 'spherical');
  setVal('mesh-radius', 3);
  setVal('mesh-corner-r', 1);
  setVal('mesh-stepover', 2);
  setVal('mesh-stepdown', 2);
  setVal('mesh-feed', 1200);
  setVal('mesh-rpm', 14000);
}

function restoreParamsToUI(params?: Record<string, any>): void {
  resetParamInputsToDefaults();
  if (!params || Object.keys(params).length === 0) {
    syncCamCardsUI();
    return;
  }
  if (Array.isArray(params.vectorCards)) {
    activeVectorCards = params.vectorCards.map((c: VectorOpCard) => ({ ...c, layers: [...(c.layers || [])] }));
  } else if (params.camOp || params.camToolId || Array.isArray(params.layerOps)) {
    activeVectorCards = migrateLegacyVectorCards(params);
  }
  if (Array.isArray(params.rasterCards)) {
    activeRasterCards = params.rasterCards.map((c: RasterPassCard) => ({ ...c }));
  } else if (params.rasterToolId || Array.isArray(params.rasterRoughPasses)) {
    activeRasterCards = migrateLegacyRasterCards(params);
  }
  expandedCamCardId = '';
  if (params.trScale != null) setVal('tr-scale', params.trScale);
  if (params.trRot != null) setVal('tr-rot', params.trRot);
  if (params.trTx != null) setVal('tr-tx', params.trTx);
  if (params.trTy != null) setVal('tr-ty', params.trTy);
  (document.getElementById('tr-mirrorx') as HTMLInputElement).checked = Boolean(params.trMirrorX);
  (document.getElementById('tr-mirrory') as HTMLInputElement).checked = Boolean(params.trMirrorY);
  (document.getElementById('tr-align') as HTMLInputElement).checked = Boolean(params.trAlign);
  if (params.rasterWidth != null) setVal('raster-width', params.rasterWidth);
  if (params.rasterHeight != null) setVal('raster-height', params.rasterHeight);
  if (params.rasterDepth != null) setVal('raster-depth', params.rasterDepth);
  (document.getElementById('raster-invert') as HTMLInputElement).checked = Boolean(params.rasterInvert);
  if (params.rasterSmooth != null) setVal('raster-smooth', params.rasterSmooth);
  if (params.meshStrategy) setVal('mesh-strategy', params.meshStrategy);
  if (params.meshCutterType) setVal('mesh-cutter-type', params.meshCutterType);
  if (params.meshRadius != null) setVal('mesh-radius', params.meshRadius);
  if (params.meshCornerR != null) setVal('mesh-corner-r', params.meshCornerR);
  if (params.meshStepover != null) setVal('mesh-stepover', params.meshStepover);
  if (params.meshStepdown != null) setVal('mesh-stepdown', params.meshStepdown);
  if (params.meshFeed != null) setVal('mesh-feed', params.meshFeed);
  if (params.meshRpm != null) setVal('mesh-rpm', params.meshRpm);
  syncCamCardsUI();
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
    label.addEventListener('dblclick', async (ev) => {
      ev.stopPropagation();
      const nextName = await showPrompt('Rename Project', p.name, 'Rename');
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
  designInUse = p.sourceKind !== 'none';
  simInUse = Boolean(p.simGCode && p.simGCode.trim());
  activeVectorCards = [];
  activeRasterCards = [];
  expandedCamCardId = '';
  setDesignFileKind(p.sourceKind);
  restoreParamsToUI(p.params);
  (document.getElementById('design-gcode') as HTMLTextAreaElement).value = p.designGCode || '';
  (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = p.simGCode || '';

  if (p.designSim) {
    designViewport.renderSimulation(p.designSim, getActiveSimTool());
    renderToolFilterCheckboxes('design-tool-filters', designViewport);
    document.getElementById('design-summary')!.textContent = p.designSummary || 'Ready';
    document.getElementById('design-bounds-badge')!.textContent = p.designBoundsBadge || 'Toolpath Ready';
  } else {
    designViewport.clear();
    renderToolFilterCheckboxes('design-tool-filters', designViewport);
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
            tools: buildToolsByNumMap(),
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
    const toolsByNum: Record<number, { type: string; diameterMm: number; angleDeg?: number }> = {};
    for (const lt of loadedTools) {
      if (lt.number > 0) toolsByNum[lt.number] = { type: lt.type, diameterMm: lt.diameterMm, angleDeg: lt.angleDeg };
    }
    simViewport.renderSimulation(p.simSim, getActiveSimTool(), toolsByNum);
    renderToolFilterCheckboxes('sim-tool-filters', simViewport);
    document.getElementById('sim-summary')!.textContent = p.simSummary || 'Ready';
    document.getElementById('sim-bounds-badge')!.textContent = p.simBoundsBadge || 'Bounds OK';
    document.getElementById('sim-preflight')!.textContent =
      p.simPreflight || 'Run Parse & Simulate to inspect bounds and gouge checks.';
  } else {
    simViewport.clear();
    renderToolFilterCheckboxes('sim-tool-filters', simViewport);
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
const designParamsEl = document.getElementById('cam-cards-section');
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
  if (!(await showConfirm(msg, {
    title: 'Discard Changes',
    okText: 'Discard',
    danger: true,
  }))) return;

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
window.addEventListener('app:close-requested', () => openUnsavedCloseModal());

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
  // Set activeProjectId first without triggering background parses, restore UI/tools, then parse once.
  activeProjectId = opened.id;
  renderProjectTabs();
  syncStockInputsFromProject(opened);
  if (opened.sourceName && (opened.sourceContent || opened.rasterBase64)) {
    await loadDesignPayload(opened.sourcePath || opened.sourceName, opened.sourceName, opened.sourceContent, opened.rasterBase64);
    restoreParamsToUI(opened.params);
  } else {
    currentSourcePath = '';
    document.getElementById('design-file-label')!.textContent = 'No file selected';
    importedShapes = [];
    originalShapes = [];
    rasterBase64 = '';
    designInUse = false;
    activeVectorCards = [];
    activeRasterCards = [];
    expandedCamCardId = '';
    setDesignFileKind(opened.sourceKind);
    restoreParamsToUI(opened.params);
  }
  if (opened.designGCode) {
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = opened.designGCode;
    (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = opened.simGCode || opened.designGCode;
    simInUse = true;
    try {
      const tool = getActiveSimTool();
      const parsed = await postJSON('/api/gcode/parse', {
        gcode: opened.designGCode,
        stock: getActiveStock(),
        toolRadiusMm: tool.diameterMm * 0.5,
        tool,
        tools: buildToolsByNumMap(),
        limits: activeProfile?.limits,
      });
      opened.designSim = parsed.simulation;
      opened.simSim = parsed.simulation;
      applyDesignSimulation(parsed.simulation, 'Toolpath Loaded');
      simViewport.renderSimulation(parsed.simulation, tool, buildToolsByNumMap());
      renderToolFilterCheckboxes('sim-tool-filters', simViewport);
    } catch {
      // Ignore preview parse errors on open
    }
  } else {
    (document.getElementById('design-gcode') as HTMLTextAreaElement).value = '';
    (document.getElementById('sim-gcode') as HTMLTextAreaElement).value = '';
    simInUse = false;
    designViewport.clear();
    simViewport.clear();
    renderToolFilterCheckboxes('design-tool-filters', designViewport);
    renderToolFilterCheckboxes('sim-tool-filters', simViewport);
    document.getElementById('design-summary')!.textContent = 'Ready';
    document.getElementById('design-bounds-badge')!.textContent = 'No toolpath';
    document.getElementById('sim-summary')!.textContent = 'Ready';
    document.getElementById('sim-bounds-badge')!.textContent = 'No G-code loaded';
    document.getElementById('sim-preflight')!.textContent = 'Run Parse & Simulate to inspect bounds and gouge checks.';
  }
  setMode(opened.viewMode || 'design');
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
