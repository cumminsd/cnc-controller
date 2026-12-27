const htmlEscapeMap: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

export function escapeHTML(s: string | number | null | undefined): string {
  if (s == null) return '';
  return String(s).replace(/[&<>"']/g, (ch) => htmlEscapeMap[ch]);
}

export function countLines(s: string): number {
  if (!s) return 0;
  let n = 1;
  for (let i = 0; i < s.length; i++) {
    if (s.charCodeAt(i) === 10) n++;
  }
  return n;
}

export function formatDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return '0.0s';
  if (sec < 60) return `${sec.toFixed(1)}s`;
  const total = Math.round(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  if (h > 0) return `${h}h ${pad(m)}m ${pad(s)}s`;
  return `${m}m ${pad(s)}s`;
}

export function valNum(id: string, fallback = 0): number {
  const el = document.getElementById(id) as HTMLInputElement | null;
  const v = el ? parseFloat(el.value) : NaN;
  return Number.isFinite(v) ? v : fallback;
}

export function setVal(id: string, val: string | number): void {
  const el = document.getElementById(id) as HTMLInputElement | HTMLSelectElement | null;
  if (el) el.value = String(val);
}

export function setDisabled(id: string, disabled: boolean): void {
  const el = document.getElementById(id) as HTMLButtonElement | HTMLInputElement | HTMLSelectElement | null;
  if (el) el.disabled = disabled;
}

let busyDepth = 0;

export async function withBusy<T>(label: string, fn: () => Promise<T>): Promise<T> {
  const overlay = document.getElementById('busy-overlay');
  const msgEl = document.getElementById('busy-message');
  const prevLabel = msgEl?.textContent || '';
  busyDepth++;
  if (msgEl) msgEl.textContent = label;
  overlay?.classList.add('open');
  if (busyDepth === 1) {
    // Wait two animation frames so Frame 1 is actually painted before heavy sync work starts.
    await new Promise<void>((resolve) =>
      requestAnimationFrame(() => requestAnimationFrame(() => resolve()))
    );
  }
  try {
    return await fn();
  } finally {
    busyDepth = Math.max(0, busyDepth - 1);
    if (busyDepth === 0) {
      overlay?.classList.remove('open');
    } else if (msgEl && prevLabel) {
      msgEl.textContent = prevLabel;
    }
  }
}

export const busyEndpointLabels: Record<string, string> = {
  '/api/cam/import': 'Importing vector design…',
  '/api/cam/generate': 'Generating toolpath…',
  '/api/cam/raster': 'Generating raster relief…',
  '/api/cam/mesh-import': 'Importing 3D mesh…',
  '/api/cam/mesh-generate': 'Generating 3D mesh toolpath…',
  '/api/cam/rotary-surfacing': 'Generating G93 rotary surfacing…',
  '/api/gcode/parse': 'Simulating toolpath…',
  '/api/gcode/tile': 'Splitting G-code into tiles…',
  '/api/gcode/backlash': 'Applying backlash compensation…',
  '/api/heightmap/probe': 'Scanning surface height-map…',
  '/api/heightmap/apply': 'Applying height-map Z-compensation…',
};

export async function postJSON<T = any>(url: string, body: unknown, busyLabel?: string): Promise<T> {
  const label = busyLabel ?? busyEndpointLabels[url];
  const run = async (): Promise<T> => {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    return data as T;
  };
  return label ? withBusy(label, run) : run();
}
