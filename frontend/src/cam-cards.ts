import { escapeHTML } from './api';

export interface ToolOption {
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
}

export interface LayerGroup {
  key: string;
  label: string;
  count: number;
  white: boolean;
}

export interface VectorOpCard {
  id: string;
  enabled: boolean;
  toolId: string;
  op: string;
  layers: string[];
  depthMm: number;
  stepdownMm: number;
  stepoverPct: number;
  feedMmPerMin: number;
  plungeMmPerMin: number;
  spindleRpm: number;
  tabCount: number;
  tabWidthMm: number;
  rampLengthMm: number;
  restRoughDiamMm: number;
  fillet: string;
  climb: boolean;
}

export interface RasterPassCard {
  id: string;
  enabled: boolean;
  role: 'rough' | 'finish';
  toolId: string;
  stepdownMm: number;
  stepoverPct: number;
  feedMmPerMin: number;
  plungeMmPerMin: number;
  spindleRpm: number;
  skinMm: number;
}

export function nextCardId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`;
}

export function makeDefaultVectorCard(tool: ToolOption | undefined, layers: string[]): VectorOpCard {
  return {
    id: nextCardId('vop'),
    enabled: true,
    toolId: tool?.id ?? '',
    op: 'profile-outside',
    layers: [...layers],
    depthMm: 3,
    stepdownMm: Math.max(0.25, tool?.stepdownMm ?? 3),
    stepoverPct: Math.max(5, tool?.stepoverPct ?? 45),
    feedMmPerMin: tool?.feedMmPerMin ?? 1200,
    plungeMmPerMin: tool?.plungeMmPerMin ?? 300,
    spindleRpm: tool?.spindleRpm ?? 16000,
    tabCount: 0,
    tabWidthMm: 4,
    rampLengthMm: 0,
    restRoughDiamMm: 0,
    fillet: '',
    climb: false,
  };
}

export function makeDefaultRasterCard(role: 'rough' | 'finish', tool: ToolOption | undefined): RasterPassCard {
  return {
    id: nextCardId('rop'),
    enabled: true,
    role,
    toolId: tool?.id ?? '',
    stepdownMm: Math.max(0.5, tool?.stepdownMm ?? (role === 'rough' ? 2.5 : 1.0)),
    stepoverPct: Math.max(5, tool?.stepoverPct ?? (role === 'rough' ? 40 : 15)),
    feedMmPerMin: tool?.feedMmPerMin ?? 1200,
    plungeMmPerMin: tool?.plungeMmPerMin ?? 300,
    spindleRpm: tool?.spindleRpm ?? 16000,
    skinMm: role === 'rough' ? 0.5 : 0,
  };
}

function applyToolDefaultsToCard(card: {
  toolId: string;
  stepdownMm: number;
  stepoverPct: number;
  feedMmPerMin: number;
  plungeMmPerMin: number;
  spindleRpm: number;
}, tool: ToolOption | undefined): void {
  if (!tool) return;
  card.toolId = tool.id;
  if (tool.stepdownMm > 0) card.stepdownMm = tool.stepdownMm;
  if (tool.stepoverPct > 0) card.stepoverPct = tool.stepoverPct;
  if (tool.feedMmPerMin > 0) card.feedMmPerMin = tool.feedMmPerMin;
  if (tool.plungeMmPerMin > 0) card.plungeMmPerMin = tool.plungeMmPerMin;
  if (tool.spindleRpm > 0) card.spindleRpm = tool.spindleRpm;
}

function buildToolOptionsHTML(tools: ToolOption[], selectedId: string): string {
  return tools
    .map(
      (t) =>
        `<option value="${escapeHTML(t.id)}" ${t.id === selectedId ? 'selected' : ''}>T${t.number}: ${escapeHTML(t.name)} (${t.diameterMm}mm)</option>`
    )
    .join('');
}

export interface CardCallbacks {
  onToggleExpand: (id: string) => void;
  onChange: () => void;
  onRerender: () => void;
}

export function renderVectorCards(
  container: HTMLElement,
  cards: VectorOpCard[],
  tools: ToolOption[],
  layerGroups: LayerGroup[],
  expandedId: string,
  cb: CardCallbacks
): void {
  container.innerHTML = '';
  const opLabels: Record<string, string> = {
    'profile-outside': 'Profile (Out)',
    'profile-inside': 'Profile (In)',
    'profile-on': 'On Path',
    pocket: 'Pocket',
    facing: 'Facing',
    drill: 'Drill',
    vcarve: 'V-Carve',
  };

  cards.forEach((card, idx) => {
    const isExpanded = card.id === expandedId;
    const tool = tools.find((t) => t.id === card.toolId) ?? tools[0];
    if (tool && !card.toolId) card.toolId = tool.id;

    const el = document.createElement('div');
    el.className = `cam-card${isExpanded ? ' expanded' : ''}${card.enabled ? '' : ' disabled'}`;

    const visibleKeys = layerGroups.filter((g) => !g.white).map((g) => g.key);
    const defaultAllKeys = visibleKeys.length > 0 ? visibleKeys : layerGroups.map((g) => g.key);
    const isAllSelected =
      defaultAllKeys.length > 0 &&
      card.layers.length === defaultAllKeys.length &&
      defaultAllKeys.every((k) => card.layers.includes(k));
    const singleKey = card.layers.length === 1 && layerGroups.some((g) => g.key === card.layers[0]) ? card.layers[0] : '';
    const selectedLayerVal = isAllSelected ? '__all__' : singleKey ? singleKey : card.layers.length > 1 ? '__custom__' : '__all__';

    const layerOptionsHTML = [
      `<option value="__all__">All Layers (${defaultAllKeys.length})</option>`,
      ...(selectedLayerVal === '__custom__' ? [`<option value="__custom__">${card.layers.length} layers (custom)</option>`] : []),
      ...layerGroups.map(
        (g) => `<option value="${escapeHTML(g.key)}">${escapeHTML(g.label)} (${g.count})</option>`
      ),
    ].join('');

    const layerSummary =
      selectedLayerVal === '__all__'
        ? `All (${defaultAllKeys.length})`
        : singleKey
          ? layerGroups.find((g) => g.key === singleKey)?.label || '1 layer'
          : `${card.layers.length} layer(s)`;

    el.innerHTML = `
      <div class="cam-card-head">
        <label class="cam-card-title" title="Enable/disable pass">
          <input type="checkbox" class="cc-enabled" ${card.enabled ? 'checked' : ''} />
          <span>${tool ? `T${tool.number}` : 'Tool'} · ${escapeHTML(opLabels[card.op] || card.op)} · ${card.depthMm}mm</span>
        </label>
        <div class="cam-card-actions">
          <button type="button" class="btn btn-icon cc-up" title="Move up">↑</button>
          <button type="button" class="btn btn-icon cc-down" title="Move down">↓</button>
          <button type="button" class="btn btn-icon cc-expand" title="${isExpanded ? 'Collapse' : 'Expand all parameters'}">${isExpanded ? '▴' : '▾'}</button>
          <button type="button" class="btn btn-icon cc-del" title="Remove pass">×</button>
        </div>
      </div>
      <div class="cam-card-basic">
        <div class="cfg-grid-2">
          <label class="cfg-field">Layer
            <select class="cc-layer">${layerOptionsHTML}</select>
          </label>
          <label class="cfg-field">Tool
            <select class="cc-tool">${buildToolOptionsHTML(tools, card.toolId)}</select>
          </label>
        </div>
        <div class="cfg-grid-2">
          <label class="cfg-field">Strategy
            <select class="cc-op">
              <option value="profile-outside">Profile (Outside)</option>
              <option value="profile-inside">Profile (Inside)</option>
              <option value="profile-on">On Path (Engrave)</option>
              <option value="pocket">Pocket</option>
              <option value="facing">Facing</option>
              <option value="drill">Drill</option>
              <option value="vcarve">V-Carve</option>
            </select>
          </label>
          <label class="cfg-field">Depth (mm)
            <input type="number" class="cc-depth" step="0.5" min="0.5" value="${card.depthMm}" />
          </label>
        </div>
        <div class="cam-card-meta">${escapeHTML(layerSummary)} · Stepdown ${card.stepdownMm}mm · Feed ${card.feedMmPerMin}</div>
      </div>
      ${
        isExpanded
          ? `<div class="cam-card-details">
              <div class="cfg-grid-2">
                <label class="cfg-field">Stepdown (mm) <input type="number" class="cc-stepdown" step="0.25" min="0.25" value="${card.stepdownMm}" /></label>
                <label class="cfg-field">Stepover (%) <input type="number" class="cc-stepover" step="5" min="5" max="100" value="${card.stepoverPct}" /></label>
              </div>
              <div class="cfg-grid-3">
                <label class="cfg-field">Feed <input type="number" class="cc-feed" step="50" min="50" value="${card.feedMmPerMin}" /></label>
                <label class="cfg-field">Plunge <input type="number" class="cc-plunge" step="25" min="25" value="${card.plungeMmPerMin}" /></label>
                <label class="cfg-field">RPM <input type="number" class="cc-rpm" step="500" min="1000" value="${card.spindleRpm}" /></label>
              </div>
              <div class="cfg-grid-3">
                <label class="cfg-field">Tabs <input type="number" class="cc-tabs" step="1" min="0" value="${card.tabCount}" /></label>
                <label class="cfg-field">Tab W <input type="number" class="cc-tabw" step="1" min="1" value="${card.tabWidthMm}" /></label>
                <label class="cfg-field">Ramp <input type="number" class="cc-ramp" step="1" min="0" value="${card.rampLengthMm}" /></label>
              </div>
              <div class="cfg-grid-2">
                <label class="cfg-field">Fillets
                  <select class="cc-fillet">
                    <option value="">None</option>
                    <option value="dogbone">Dogbone</option>
                    <option value="tbone">T-Bone</option>
                  </select>
                </label>
                <label class="cfg-field">Rest Rough Ø <input type="number" class="cc-rest" step="0.5" min="0" value="${card.restRoughDiamMm}" /></label>
              </div>
              <label style="display:inline-flex; align-items:center; gap:6px; font-size:12px; cursor:pointer; width:auto;">
                <input type="checkbox" class="cc-climb" ${card.climb ? 'checked' : ''} style="width:auto;" /> Climb Milling
              </label>
            </div>`
          : ''
      }
    `;

    (el.querySelector('.cc-layer') as HTMLSelectElement).value = selectedLayerVal;
    (el.querySelector('.cc-op') as HTMLSelectElement).value = card.op;
    const filletSel = el.querySelector('.cc-fillet') as HTMLSelectElement | null;
    if (filletSel) filletSel.value = card.fillet || '';

    el.querySelector('.cc-enabled')!.addEventListener('change', (ev) => {
      card.enabled = (ev.target as HTMLInputElement).checked;
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.cc-expand')!.addEventListener('click', () => cb.onToggleExpand(card.id));
    el.querySelector('.cc-up')!.addEventListener('click', () => {
      if (idx > 0) {
        [cards[idx - 1], cards[idx]] = [cards[idx], cards[idx - 1]];
        cb.onChange();
        cb.onRerender();
      }
    });
    el.querySelector('.cc-down')!.addEventListener('click', () => {
      if (idx + 1 < cards.length) {
        [cards[idx], cards[idx + 1]] = [cards[idx + 1], cards[idx]];
        cb.onChange();
        cb.onRerender();
      }
    });
    el.querySelector('.cc-del')!.addEventListener('click', () => {
      if (cards.length <= 1) return;
      cards.splice(idx, 1);
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.cc-layer')!.addEventListener('change', (ev) => {
      const val = (ev.target as HTMLSelectElement).value;
      if (val === '__all__') {
        card.layers = [...defaultAllKeys];
      } else if (val !== '__custom__') {
        card.layers = [val];
      }
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.cc-tool')!.addEventListener('change', (ev) => {
      const nextTool = tools.find((t) => t.id === (ev.target as HTMLSelectElement).value);
      applyToolDefaultsToCard(card, nextTool);
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.cc-op')!.addEventListener('change', (ev) => {
      card.op = (ev.target as HTMLSelectElement).value;
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.cc-depth')!.addEventListener('change', (ev) => {
      card.depthMm = Math.max(0.5, parseFloat((ev.target as HTMLInputElement).value) || 3);
      cb.onChange();
      cb.onRerender();
    });

    if (isExpanded) {
      const bindNum = (sel: string, minVal: number, apply: (v: number) => void) => {
        el.querySelector(sel)?.addEventListener('change', (ev) => {
          const v = parseFloat((ev.target as HTMLInputElement).value);
          apply(Number.isFinite(v) ? Math.max(minVal, v) : minVal);
          cb.onChange();
        });
      };
      bindNum('.cc-stepdown', 0.25, (v) => (card.stepdownMm = v));
      bindNum('.cc-stepover', 5, (v) => (card.stepoverPct = Math.min(100, v)));
      bindNum('.cc-feed', 50, (v) => (card.feedMmPerMin = v));
      bindNum('.cc-plunge', 25, (v) => (card.plungeMmPerMin = v));
      bindNum('.cc-rpm', 1000, (v) => (card.spindleRpm = v));
      bindNum('.cc-tabs', 0, (v) => (card.tabCount = Math.round(v)));
      bindNum('.cc-tabw', 1, (v) => (card.tabWidthMm = v));
      bindNum('.cc-ramp', 0, (v) => (card.rampLengthMm = v));
      bindNum('.cc-rest', 0, (v) => (card.restRoughDiamMm = v));
      filletSel?.addEventListener('change', (ev) => {
        card.fillet = (ev.target as HTMLSelectElement).value;
        cb.onChange();
      });
      el.querySelector('.cc-climb')?.addEventListener('change', (ev) => {
        card.climb = (ev.target as HTMLInputElement).checked;
        cb.onChange();
      });
    }

    container.appendChild(el);
  });
}

export function renderRasterCards(
  container: HTMLElement,
  cards: RasterPassCard[],
  tools: ToolOption[],
  expandedId: string,
  cb: CardCallbacks
): void {
  container.innerHTML = '';

  cards.forEach((card, idx) => {
    const isExpanded = card.id === expandedId;
    const tool = tools.find((t) => t.id === card.toolId) ?? tools[0];
    if (tool && !card.toolId) card.toolId = tool.id;
    const roleLabel = card.role === 'rough' ? 'Rough' : 'Finish';

    const el = document.createElement('div');
    el.className = `cam-card${isExpanded ? ' expanded' : ''}${card.enabled ? '' : ' disabled'}`;

    el.innerHTML = `
      <div class="cam-card-head">
        <label class="cam-card-title" title="Enable/disable pass">
          <input type="checkbox" class="rc-enabled" ${card.enabled ? 'checked' : ''} />
          <span>${roleLabel} · ${tool ? `T${tool.number} (${tool.diameterMm}mm)` : 'Tool'}</span>
        </label>
        <div class="cam-card-actions">
          <button type="button" class="btn btn-icon rc-up" title="Move up">↑</button>
          <button type="button" class="btn btn-icon rc-down" title="Move down">↓</button>
          <button type="button" class="btn btn-icon rc-expand" title="${isExpanded ? 'Collapse' : 'Expand all parameters'}">${isExpanded ? '▴' : '▾'}</button>
          <button type="button" class="btn btn-icon rc-del" title="Remove pass">×</button>
        </div>
      </div>
      <div class="cam-card-basic">
        <div class="cfg-grid-2">
          <label class="cfg-field">Pass Role
            <select class="rc-role">
              <option value="rough">Roughing</option>
              <option value="finish">Finish</option>
            </select>
          </label>
          <label class="cfg-field">Tool
            <select class="rc-tool">${buildToolOptionsHTML(tools, card.toolId)}</select>
          </label>
        </div>
        <div class="cfg-grid-2">
          <label class="cfg-field">Stepdown (mm)
            <input type="number" class="rc-stepdown" step="0.5" min="0.5" value="${card.stepdownMm}" />
          </label>
          ${
            card.role === 'rough'
              ? `<label class="cfg-field">Skin Leave (mm)
                  <input type="number" class="rc-skin" step="0.1" min="0" value="${card.skinMm}" />
                </label>`
              : `<label class="cfg-field">Stepover (%)
                  <input type="number" class="rc-stepover" step="1" min="1" max="100" value="${card.stepoverPct}" />
                </label>`
          }
        </div>
        <div class="cam-card-meta">Stepover ${card.stepoverPct}% · Feed ${card.feedMmPerMin} · Plunge ${card.plungeMmPerMin}</div>
      </div>
      ${
        isExpanded
          ? `<div class="cam-card-details">
              <div class="cfg-grid-3">
                <label class="cfg-field">Feed <input type="number" class="rc-feed" step="50" min="50" value="${card.feedMmPerMin}" /></label>
                <label class="cfg-field">Plunge <input type="number" class="rc-plunge" step="25" min="25" value="${card.plungeMmPerMin}" /></label>
                <label class="cfg-field">RPM <input type="number" class="rc-rpm" step="500" min="1000" value="${card.spindleRpm}" /></label>
              </div>
              ${
                card.role === 'rough'
                  ? `<label class="cfg-field">Stepover (%) <input type="number" class="rc-stepover" step="5" min="5" max="100" value="${card.stepoverPct}" /></label>`
                  : ''
              }
            </div>`
          : ''
      }
    `;

    (el.querySelector('.rc-role') as HTMLSelectElement).value = card.role;

    el.querySelector('.rc-enabled')!.addEventListener('change', (ev) => {
      card.enabled = (ev.target as HTMLInputElement).checked;
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.rc-expand')!.addEventListener('click', () => cb.onToggleExpand(card.id));
    el.querySelector('.rc-up')!.addEventListener('click', () => {
      if (idx > 0) {
        [cards[idx - 1], cards[idx]] = [cards[idx], cards[idx - 1]];
        cb.onChange();
        cb.onRerender();
      }
    });
    el.querySelector('.rc-down')!.addEventListener('click', () => {
      if (idx + 1 < cards.length) {
        [cards[idx], cards[idx + 1]] = [cards[idx + 1], cards[idx]];
        cb.onChange();
        cb.onRerender();
      }
    });
    el.querySelector('.rc-del')!.addEventListener('click', () => {
      if (cards.length <= 1) return;
      cards.splice(idx, 1);
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.rc-role')!.addEventListener('change', (ev) => {
      card.role = (ev.target as HTMLSelectElement).value === 'rough' ? 'rough' : 'finish';
      if (card.role === 'rough' && card.skinMm <= 0) card.skinMm = 0.5;
      cb.onChange();
      cb.onRerender();
    });
    el.querySelector('.rc-tool')!.addEventListener('change', (ev) => {
      const nextTool = tools.find((t) => t.id === (ev.target as HTMLSelectElement).value);
      applyToolDefaultsToCard(card, nextTool);
      cb.onChange();
      cb.onRerender();
    });

    const bindNum = (sel: string, minVal: number, apply: (v: number) => void) => {
      el.querySelector(sel)?.addEventListener('change', (ev) => {
        const v = parseFloat((ev.target as HTMLInputElement).value);
        apply(Number.isFinite(v) ? Math.max(minVal, v) : minVal);
        cb.onChange();
      });
    };
    bindNum('.rc-stepdown', 0.5, (v) => (card.stepdownMm = v));
    bindNum('.rc-skin', 0, (v) => (card.skinMm = v));
    bindNum('.rc-stepover', 1, (v) => (card.stepoverPct = Math.min(100, v)));
    bindNum('.rc-feed', 50, (v) => (card.feedMmPerMin = v));
    bindNum('.rc-plunge', 25, (v) => (card.plungeMmPerMin = v));
    bindNum('.rc-rpm', 1000, (v) => (card.spindleRpm = v));

    container.appendChild(el);
  });
}
