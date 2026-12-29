import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';

const STOCK_UNCUT_RGB = [0.68, 0.53, 0.35] as const;
const GRID_LARGE_MM = 800;
const GRID_MED_MM = 350;

export interface SimPoint {
  x: number;
  y: number;
  z: number;
}

export interface SimPolyline {
  lineNumber: number;
  toolNumber?: number;
  kind: 'rapid' | 'plunge' | 'cut';
  durationSec?: number;
  points: SimPoint[];
}

export interface SimResult {
  stock: {
    widthX: number;
    depthY: number;
    heightZ: number;
    resolutionMm: number;
  };
  cols: number;
  rows: number;
  heights?: number[] | Float32Array;
  heightsB64?: string;
  toolpaths: SimPolyline[];
  gougeWarnings?: { lineNumber: number; depthZ: number; message: string }[];
  breakageWarnings?: { lineNumber: number; depthZ: number; message: string }[];
  totalDurationSec: number;
}

function decodeSimHeights(sim: SimResult): Float32Array {
  if (sim.heights instanceof Float32Array) {
    return sim.heights;
  }
  if (sim.heightsB64) {
    const bin = atob(sim.heightsB64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      bytes[i] = bin.charCodeAt(i);
    }
    const f32 = new Float32Array(bytes.buffer);
    sim.heights = f32;
    return f32;
  }
  if (Array.isArray(sim.heights)) {
    const f32 = new Float32Array(sim.heights);
    sim.heights = f32;
    return f32;
  }
  return new Float32Array(0);
}

export interface HeightMapGrid {
  minX: number;
  maxX: number;
  minY: number;
  maxY: number;
  cols: number;
  rows: number;
  z: number[][];
}

export class Viewport3D {
  private scene: THREE.Scene;
  private camera: THREE.PerspectiveCamera;
  private renderer: THREE.WebGLRenderer;
  private controls: OrbitControls;
  private stockGroup = new THREE.Group();
  private rapidGroup = new THREE.Group();
  private pathGroup = new THREE.Group();
  private doneGroup = new THREE.Group();
  private workAreaGroup = new THREE.Group();
  private tableGridGroup = new THREE.Group();
  private stockOutlineGroup = new THREE.Group();
  private tableZ = -15;
  private heightMapGroup = new THREE.Group();
  private spindleMesh: THREE.Mesh;

  private rapidMat = new THREE.LineBasicMaterial({ color: 0x38bdf8 });
  private lastSim: SimResult | null = null;
  private currentDoneLine = 0;
  private maxStreamedLine = 0;
  private actualPolyCursor = 0;
  private workCenter = { x: 150, y: 150, z: 0 };
  private workMaxDim = 300;

  // Flat packed timeline: 9 float64s per segment [ax, ay, az, bx, by, bz, rapid(0/1), startSec, endSec]
  private tlData = new Float64Array(0);
  private tlToolNums = new Int32Array(0);
  private tlCount = 0;
  private timelineTotalSec = 0;
  private isPlaying = false;
  private simElapsedSec = 0;
  private speedMultiplier = 1;
  private direction: 1 | -1 = 1;
  private fastForwardActive = false;
  private lastFrameMs = 0;
  private segCursor = 0;
  private simStockMesh: THREE.Mesh | null = null;
  private simCurrentHeights: Float32Array | null = null;
  private simTool: { type: string; diameterMm: number; angleDeg?: number } = { type: 'flat', diameterMm: 6.35 };
  private simToolsByNum = new Map<number, { type: string; diameterMm: number; angleDeg?: number }>();
  private liveCarveSegIdx = 0;
  private liveCarveT = 0;
  private liveKeyframes: { segIdx: number; heights: Float32Array }[] = [];
  private pathColorAttr: THREE.BufferAttribute | null = null;
  private pathBaseColors: Float32Array | null = null;
  private pathLineVertEnds: { line: number; vertEnd: number }[] = [];
  private pathMat = new THREE.LineBasicMaterial({ vertexColors: true });
  private needsRender = true;
  private rafScheduled = false;
  public onPlaybackProgress?: (
    elapsedSec: number,
    totalSec: number,
    playing: boolean,
    direction: 1 | -1,
    fastForward: boolean
  ) => void;

  constructor(private container: HTMLElement) {
    this.scene = new THREE.Scene();
    this.scene.background = new THREE.Color(0x0b0f14);

    const w = container.clientWidth || 800;
    const h = container.clientHeight || 500;
    this.camera = new THREE.PerspectiveCamera(45, w / h, 0.5, 5000);
    this.camera.position.set(120, -160, 160);
    this.camera.up.set(0, 0, 1);

    this.renderer = new THREE.WebGLRenderer({ antialias: true });
    this.renderer.setSize(w, h);
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    container.appendChild(this.renderer.domElement);

    this.controls = new OrbitControls(this.camera, this.renderer.domElement);
    this.controls.target.set(80, 80, 0);
    this.controls.update();
    this.controls.addEventListener('change', () => this.requestRender());

    const ambient = new THREE.AmbientLight(0xffffff, 0.65);
    const dir = new THREE.DirectionalLight(0xffffff, 0.85);
    dir.position.set(120, -80, 220);
    this.scene.add(ambient, dir);

    const cone = new THREE.ConeGeometry(3, 18, 16);
    cone.rotateX(-Math.PI / 2);
    cone.translate(0, 0, 9);
    this.spindleMesh = new THREE.Mesh(
      cone,
      new THREE.MeshStandardMaterial({ color: 0xf59e0b, roughness: 0.3 })
    );
    this.scene.add(
      this.workAreaGroup,
      this.tableGridGroup,
      this.stockOutlineGroup,
      this.heightMapGroup,
      this.stockGroup,
      this.rapidGroup,
      this.pathGroup,
      this.doneGroup,
      this.spindleMesh
    );
    this.setWorkArea(0, 0, -100, 300, 300, 20);

    const ro = new ResizeObserver(() => this.resize());
    ro.observe(container);
    this.requestRender();
  }

  public requestRender(): void {
    this.needsRender = true;
    if (!this.rafScheduled) {
      this.rafScheduled = true;
      requestAnimationFrame(this.animate);
    }
  }

  private resize(): void {
    const w = this.container.clientWidth;
    const h = this.container.clientHeight;
    if (w <= 0 || h <= 0) return;
    this.camera.aspect = w / h;
    this.camera.updateProjectionMatrix();
    this.renderer.setSize(w, h);
    this.requestRender();
  }

  private emitProgress(): void {
    this.onPlaybackProgress?.(
      this.simElapsedSec,
      this.timelineTotalSec,
      this.isPlaying,
      this.direction,
      this.fastForwardActive
    );
  }

  private updateSpindleAtElapsed(): void {
    if (this.tlCount === 0) return;
    while (
      this.segCursor + 1 < this.tlCount &&
      this.tlData[this.segCursor * 9 + 8] <= this.simElapsedSec
    ) {
      this.segCursor++;
    }
    while (
      this.segCursor > 0 &&
      this.tlData[this.segCursor * 9 + 7] > this.simElapsedSec
    ) {
      this.segCursor--;
    }
    const base = this.segCursor * 9;
    const startSec = this.tlData[base + 7];
    const endSec = this.tlData[base + 8];
    const span = endSec - startSec;
    const t = span > 1e-9 ? Math.max(0, Math.min(1, (this.simElapsedSec - startSec) / span)) : 1;
    this.spindleMesh.position.set(
      this.tlData[base] + (this.tlData[base + 3] - this.tlData[base]) * t,
      this.tlData[base + 1] + (this.tlData[base + 4] - this.tlData[base + 1]) * t,
      this.tlData[base + 2] + (this.tlData[base + 5] - this.tlData[base + 2]) * t
    );
  }

  private animate = (): void => {
    this.rafScheduled = false;
    const visible =
      this.container.offsetParent !== null &&
      this.container.clientWidth > 0 &&
      this.container.clientHeight > 0;
    if (!visible) {
      return;
    }

    if (this.isPlaying && this.tlCount > 0) {
      const now = performance.now();
      const dtSec = this.lastFrameMs > 0 ? Math.min(0.1, (now - this.lastFrameMs) / 1000) : 0;
      this.lastFrameMs = now;
      const effSpeed = this.speedMultiplier * (this.fastForwardActive ? 2.0 : 1.0);
      const prevElapsed = this.simElapsedSec;
      this.simElapsedSec += dtSec * effSpeed * this.direction;

      if (this.direction > 0 && this.simElapsedSec >= this.timelineTotalSec) {
        this.simElapsedSec = this.timelineTotalSec;
        const lastBase = (this.tlCount - 1) * 9;
        this.spindleMesh.position.set(this.tlData[lastBase + 3], this.tlData[lastBase + 4], this.tlData[lastBase + 5]);
        this.advanceLiveCarveForward(this.timelineTotalSec);
        this.isPlaying = false;
        this.emitProgress();
      } else if (this.direction < 0 && this.simElapsedSec <= 0) {
        this.simElapsedSec = 0;
        this.spindleMesh.position.set(this.tlData[0], this.tlData[1], this.tlData[2]);
        this.resetLiveStockToUncut();
        this.isPlaying = false;
        this.direction = 1;
        this.emitProgress();
      } else {
        this.updateSpindleAtElapsed();
        if (this.simElapsedSec >= prevElapsed) {
          this.advanceLiveCarveForward(this.simElapsedSec);
        } else {
          this.rebuildLiveCarveTo(this.simElapsedSec);
        }
        this.emitProgress();
      }
      this.needsRender = true;
    }

    const moved = this.controls.update();
    if (this.needsRender || moved || this.isPlaying) {
      this.renderer.render(this.scene, this.camera);
      this.needsRender = false;
    }
    if (this.isPlaying || moved) {
      this.requestRender();
    }
  };

  setPlaybackSpeed(speedPct: number): void {
    this.speedMultiplier = Math.max(0.05, speedPct / 100);
  }

  startPlayback(speedPct = 100): void {
    this.setPlaybackSpeed(speedPct);
    if (this.tlCount === 0) {
      this.isPlaying = false;
      return;
    }
    this.direction = 1;
    this.simElapsedSec = 0;
    this.segCursor = 0;
    this.lastFrameMs = performance.now();
    this.isPlaying = true;
    this.resetLiveStockToUncut();
    this.spindleMesh.position.set(this.tlData[0], this.tlData[1], this.tlData[2]);
    this.emitProgress();
    this.requestRender();
  }

  private resetLiveStockToUncut(): void {
    this.liveCarveSegIdx = 0;
    this.liveCarveT = 0;
    this.liveKeyframes = [];
    if (!this.lastSim || !this.simStockMesh || !this.simCurrentHeights) return;
    const hZ = this.lastSim.stock.heightZ;
    this.simCurrentHeights.fill(hZ);
    this.syncLiveStockGeometry(0, this.lastSim.cols - 1, 0, this.lastSim.rows - 1, true);
  }

  private restoreFinalStockHeights(): void {
    if (!this.lastSim || !this.simStockMesh || !this.simCurrentHeights) return;
    const finalH = decodeSimHeights(this.lastSim);
    this.simCurrentHeights.set(finalH);
    this.syncLiveStockGeometry(0, this.lastSim.cols - 1, 0, this.lastSim.rows - 1);
    this.simStockMesh.geometry.computeVertexNormals();
  }

  private syncLiveStockGeometry(minCol: number, maxCol: number, minRow: number, maxRow: number, flatUp = false): void {
    if (!this.lastSim || !this.simStockMesh || !this.simCurrentHeights) return;
    const { cols, rows, stock } = this.lastSim;
    const geo = this.simStockMesh.geometry;
    const pos = geo.attributes.position as THREE.BufferAttribute;
    const colAttr = geo.attributes.color as THREE.BufferAttribute;
    const normAttr = geo.attributes.normal as THREE.BufferAttribute;
    const hZ = stock.heightZ;
    const res = stock.resolutionMm;
    const denom = Math.max(1, hZ * 0.6);

    const r0 = Math.max(0, minRow);
    const r1 = Math.min(rows - 1, maxRow);
    const c0 = Math.max(0, minCol);
    const c1 = Math.min(cols - 1, maxCol);

    for (let r = r0; r <= r1; r++) {
      for (let c = c0; c <= c1; c++) {
        const idx = r * cols + c;
        const h = this.simCurrentHeights[idx];
        const vIdx = (rows - 1 - r) * cols + c;
        pos.setZ(vIdx, h - hZ);
        const cutDepth = Math.max(0, hZ - h);
        if (cutDepth < 0.02) {
          colAttr.setXYZ(vIdx, STOCK_UNCUT_RGB[0], STOCK_UNCUT_RGB[1], STOCK_UNCUT_RGB[2]);
        } else {
          const t = Math.min(1, cutDepth / denom);
          colAttr.setXYZ(vIdx, 0.42 - t * 0.2, 0.28 - t * 0.14, 0.17 - t * 0.08);
        }
        if (flatUp) {
          normAttr.setXYZ(vIdx, 0, 0, 1);
        } else {
          const hL = this.simCurrentHeights[r * cols + Math.max(0, c - 1)];
          const hR = this.simCurrentHeights[r * cols + Math.min(cols - 1, c + 1)];
          const hD = this.simCurrentHeights[Math.max(0, r - 1) * cols + c];
          const hU = this.simCurrentHeights[Math.min(rows - 1, r + 1) * cols + c];
          const nx = hL - hR;
          const ny = hD - hU;
          const nz = 2 * res;
          const len = Math.hypot(nx, ny, nz) || 1;
          normAttr.setXYZ(vIdx, nx / len, ny / len, nz / len);
        }
      }
    }
    const vStart = (rows - 1 - r1) * cols;
    const vCount = (r1 - r0 + 1) * cols;
    pos.clearUpdateRanges();
    pos.addUpdateRange(vStart * 3, vCount * 3);
    pos.needsUpdate = true;
    colAttr.clearUpdateRanges();
    colAttr.addUpdateRange(vStart * 3, vCount * 3);
    colAttr.needsUpdate = true;
    normAttr.clearUpdateRanges();
    normAttr.addUpdateRange(vStart * 3, vCount * 3);
    normAttr.needsUpdate = true;
  }

  private carveLiveInterval(
    ax: number, ay: number, az: number,
    bx: number, by: number, bz: number,
    toolNum: number,
    bounds: { minC: number; maxC: number; minR: number; maxR: number }
  ): void {
    if (!this.lastSim || !this.simCurrentHeights) return;
    const { cols, rows, stock } = this.lastSim;
    const res = stock.resolutionMm;
    const hZ = stock.heightZ;
    const activeTool = (toolNum > 0 ? this.simToolsByNum.get(toolNum) : undefined) || this.simTool;
    const toolR = Math.max(0.25, activeTool.diameterMm * 0.5);
    const rCells = Math.ceil(toolR / res);
    const stepLen = Math.max(0.25, res * 0.5);
    const dist = Math.hypot(bx - ax, by - ay, bz - az);
    const steps = Math.max(1, Math.ceil(dist / stepLen));

    let halfTan = 0;
    if (activeTool.type === 'vbit') {
      const ang = activeTool.angleDeg && activeTool.angleDeg > 0 && activeTool.angleDeg < 179 ? activeTool.angleDeg : 60;
      halfTan = Math.tan(((ang * 0.5) * Math.PI) / 180);
    }

    for (let s = 0; s <= steps; s++) {
      const u = s / steps;
      const x = ax + (bx - ax) * u;
      const y = ay + (by - ay) * u;
      const z = az + (bz - az) * u;
      if (z >= 0) continue;

      const cx = Math.round(x / res);
      const cy = Math.round(y / res);
      if (cx - rCells < bounds.minC) bounds.minC = cx - rCells;
      if (cx + rCells > bounds.maxC) bounds.maxC = cx + rCells;
      if (cy - rCells < bounds.minR) bounds.minR = cy - rCells;
      if (cy + rCells > bounds.maxR) bounds.maxR = cy + rCells;

      for (let dy = -rCells; dy <= rCells; dy++) {
        const row = cy + dy;
        if (row < 0 || row >= rows) continue;
        const wy = row * res;
        for (let dx = -rCells; dx <= rCells; dx++) {
          const col = cx + dx;
          if (col < 0 || col >= cols) continue;
          const wx = col * res;
          const d = Math.hypot(wx - x, wy - y);
          if (d > toolR + 1e-6) continue;

          let dzOff = 0;
          if (activeTool.type === 'ball') {
            dzOff = toolR - Math.sqrt(Math.max(0, toolR * toolR - d * d));
          } else if (activeTool.type === 'vbit' && halfTan > 1e-6) {
            dzOff = d / halfTan;
          }
          const rem = Math.max(0, hZ + z + dzOff);
          const idx = row * cols + col;
          if (rem < this.simCurrentHeights[idx]) {
            this.simCurrentHeights[idx] = rem;
          }
        }
      }
    }
  }

  private advanceLiveCarveForward(targetSec: number): void {
    if (!this.lastSim || !this.simCurrentHeights || this.tlCount === 0) return;
    const bounds = { minC: this.lastSim.cols, maxC: -1, minR: this.lastSim.rows, maxR: -1 };
    const keyStride = Math.max(10000, Math.ceil(this.tlCount / 20));
    while (this.liveCarveSegIdx < this.tlCount) {
      const base = this.liveCarveSegIdx * 9;
      const startSec = this.tlData[base + 7];
      const endSec = this.tlData[base + 8];
      if (startSec >= targetSec) break;
      const span = endSec - startSec;
      const endT = span > 1e-9 ? Math.min(1, Math.max(0, (targetSec - startSec) / span)) : 1;
      if (this.tlData[base + 6] === 0 && endT > this.liveCarveT) {
        const ax = this.tlData[base] + (this.tlData[base + 3] - this.tlData[base]) * this.liveCarveT;
        const ay = this.tlData[base + 1] + (this.tlData[base + 4] - this.tlData[base + 1]) * this.liveCarveT;
        const az = this.tlData[base + 2] + (this.tlData[base + 5] - this.tlData[base + 2]) * this.liveCarveT;
        const bx = this.tlData[base] + (this.tlData[base + 3] - this.tlData[base]) * endT;
        const by = this.tlData[base + 1] + (this.tlData[base + 4] - this.tlData[base + 1]) * endT;
        const bz = this.tlData[base + 2] + (this.tlData[base + 5] - this.tlData[base + 2]) * endT;
        this.carveLiveInterval(ax, ay, az, bx, by, bz, this.tlToolNums[this.liveCarveSegIdx], bounds);
      }
      if (endT >= 1 - 1e-9) {
        this.liveCarveSegIdx++;
        this.liveCarveT = 0;
        if (this.liveCarveSegIdx % keyStride === 0 && this.liveKeyframes.length < 24) {
          const lastKf = this.liveKeyframes[this.liveKeyframes.length - 1];
          if (!lastKf || lastKf.segIdx < this.liveCarveSegIdx) {
            this.liveKeyframes.push({
              segIdx: this.liveCarveSegIdx,
              heights: new Float32Array(this.simCurrentHeights),
            });
          }
        }
      } else {
        this.liveCarveT = endT;
        break;
      }
    }
    if (bounds.maxC >= bounds.minC && bounds.maxR >= bounds.minR) {
      this.syncLiveStockGeometry(bounds.minC, bounds.maxC, bounds.minR, bounds.maxR);
    }
  }

  private rebuildLiveCarveTo(targetSec: number): void {
    if (!this.lastSim || !this.simCurrentHeights) return;
    // Restore from nearest earlier keyframe snapshot so reverse scrub is fast on large projects.
    while (
      this.liveKeyframes.length > 0 &&
      this.tlData[this.liveKeyframes[this.liveKeyframes.length - 1].segIdx * 9 + 7] > targetSec
    ) {
      this.liveKeyframes.pop();
    }
    let restoredSeg = 0;
    if (this.liveKeyframes.length > 0) {
      const kf = this.liveKeyframes[this.liveKeyframes.length - 1];
      this.simCurrentHeights.set(kf.heights);
      restoredSeg = kf.segIdx;
    } else {
      this.simCurrentHeights.fill(this.lastSim.stock.heightZ);
    }
    this.liveCarveSegIdx = restoredSeg;
    this.liveCarveT = 0;
    const bounds = { minC: this.lastSim.cols, maxC: -1, minR: this.lastSim.rows, maxR: -1 };
    while (this.liveCarveSegIdx < this.tlCount) {
      const base = this.liveCarveSegIdx * 9;
      const startSec = this.tlData[base + 7];
      const endSec = this.tlData[base + 8];
      if (startSec >= targetSec) break;
      const span = endSec - startSec;
      const endT = span > 1e-9 ? Math.min(1, Math.max(0, (targetSec - startSec) / span)) : 1;
      if (this.tlData[base + 6] === 0 && endT > 0) {
        this.carveLiveInterval(
          this.tlData[base], this.tlData[base + 1], this.tlData[base + 2],
          this.tlData[base] + (this.tlData[base + 3] - this.tlData[base]) * endT,
          this.tlData[base + 1] + (this.tlData[base + 4] - this.tlData[base + 1]) * endT,
          this.tlData[base + 2] + (this.tlData[base + 5] - this.tlData[base + 2]) * endT,
          this.tlToolNums[this.liveCarveSegIdx],
          bounds
        );
      }
      if (endT >= 1 - 1e-9) {
        this.liveCarveSegIdx++;
        this.liveCarveT = 0;
      } else {
        this.liveCarveT = endT;
        break;
      }
    }
    this.syncLiveStockGeometry(0, this.lastSim.cols - 1, 0, this.lastSim.rows - 1);
  }

  pausePlayback(): void {
    if (!this.isPlaying) return;
    this.isPlaying = false;
    this.emitProgress();
  }

  resumePlayback(speedPct?: number): void {
    if (speedPct !== undefined) this.setPlaybackSpeed(speedPct);
    if (this.tlCount === 0) return;
    if (this.direction > 0 && this.simElapsedSec >= this.timelineTotalSec) {
      this.startPlayback(speedPct ?? this.speedMultiplier * 100);
      return;
    }
    this.lastFrameMs = performance.now();
    this.isPlaying = true;
    this.emitProgress();
    this.requestRender();
  }

  toggleReverse(speedPct?: number): void {
    if (speedPct !== undefined) this.setPlaybackSpeed(speedPct);
    if (this.tlCount === 0) return;
    this.direction = this.direction === 1 ? -1 : 1;
    if (this.direction === -1 && this.simElapsedSec <= 0) {
      this.simElapsedSec = this.timelineTotalSec;
    }
    if (!this.isPlaying) {
      this.lastFrameMs = performance.now();
      this.isPlaying = true;
    }
    this.emitProgress();
    this.requestRender();
  }

  toggleFastForward(): void {
    this.fastForwardActive = !this.fastForwardActive;
    this.emitProgress();
  }

  getTotalDurationSec(): number {
    return this.timelineTotalSec;
  }

  hasTimeline(): boolean {
    return this.tlCount > 0;
  }

  getElapsedSec(): number {
    return this.simElapsedSec;
  }

  stopPlayback(): void {
    this.isPlaying = false;
    this.direction = 1;
    this.fastForwardActive = false;
    this.simElapsedSec = 0;
    this.segCursor = 0;
    if (this.tlCount > 0) {
      this.spindleMesh.position.set(this.tlData[0], this.tlData[1], this.tlData[2]);
    }
    this.restoreFinalStockHeights();
    this.emitProgress();
  }

  isPlaybackActive(): boolean {
    return this.isPlaying;
  }

  setSpindlePosition(x: number, y: number, z: number): void {
    this.spindleMesh.position.set(x, y, z);
    this.requestRender();
  }

  setTheme(theme: 'dark' | 'light'): void {
    this.scene.background = new THREE.Color(theme === 'light' ? 0xe2e8f0 : 0x0b0f14);
    this.requestRender();
  }

  setStockVisible(visible: boolean): void {
    this.stockGroup.visible = visible;
    this.requestRender();
  }

  setRapidsVisible(visible: boolean): void {
    this.rapidGroup.visible = visible;
    this.requestRender();
  }

  setPathsVisible(visible: boolean): void {
    this.rapidGroup.visible = visible;
    this.pathGroup.visible = visible;
    this.doneGroup.visible = visible;
    this.requestRender();
  }

  setWorkArea(minX: number, minY: number, _minZ: number, maxX: number, maxY: number, _maxZ: number): void {
    this.disposeGroup(this.workAreaGroup, true);
    this.disposeGroup(this.tableGridGroup, true);

    const w = Math.max(10, maxX - minX);
    const d = Math.max(10, maxY - minY);
    const maxDim = Math.max(w, d);
    const step = maxDim > GRID_LARGE_MM ? 50 : maxDim > GRID_MED_MM ? 25 : 10;

    // Table / spoilboard grid lines across [minX..maxX] x [minY..maxY] at Z = 0 in tableGridGroup
    const gridVerts: number[] = [];
    for (let x = Math.ceil(minX / step) * step; x <= maxX + 1e-6; x += step) {
      gridVerts.push(x, minY, 0, x, maxY, 0);
    }
    for (let y = Math.ceil(minY / step) * step; y <= maxY + 1e-6; y += step) {
      gridVerts.push(minX, y, 0, maxX, y, 0);
    }
    if (gridVerts.length > 0) {
      const geo = new THREE.BufferGeometry();
      geo.setAttribute('position', new THREE.Float32BufferAttribute(gridVerts, 3));
      this.tableGridGroup.add(
        new THREE.LineSegments(geo, new THREE.LineBasicMaterial({ color: 0x1e293b }))
      );
    }

    // Crisp outer boundary rectangle for machine XY travel on the table surface
    const borderVerts = [
      minX, minY, 0, maxX, minY, 0,
      maxX, minY, 0, maxX, maxY, 0,
      maxX, maxY, 0, minX, maxY, 0,
      minX, maxY, 0, minX, minY, 0,
    ];
    const borderGeo = new THREE.BufferGeometry();
    borderGeo.setAttribute('position', new THREE.Float32BufferAttribute(borderVerts, 3));
    this.tableGridGroup.add(
      new THREE.LineSegments(borderGeo, new THREE.LineBasicMaterial({ color: 0x475569 }))
    );
    this.tableGridGroup.position.z = this.tableZ;

    // Origin indicator (X=red, Y=green) at (0,0,0)
    const axisLen = Math.min(40, maxDim * 0.12);
    const xGeo = new THREE.BufferGeometry();
    xGeo.setAttribute('position', new THREE.Float32BufferAttribute([0, 0, 0.1, axisLen, 0, 0.1], 3));
    this.workAreaGroup.add(new THREE.LineSegments(xGeo, new THREE.LineBasicMaterial({ color: 0xef4444 })));
    const yGeo = new THREE.BufferGeometry();
    yGeo.setAttribute('position', new THREE.Float32BufferAttribute([0, 0, 0.1, 0, axisLen, 0.1], 3));
    this.workAreaGroup.add(new THREE.LineSegments(yGeo, new THREE.LineBasicMaterial({ color: 0x22c55e })));

    const cx = (minX + maxX) / 2;
    const cy = (minY + maxY) / 2;
    this.workCenter = { x: cx, y: cy, z: 0 };
    this.workMaxDim = maxDim;

    if (!this.lastSim) {
      this.setCameraPreset('iso');
    }
  }

  setCameraPreset(preset: 'iso' | 'top' | 'front' | 'left'): void {
    const { x: cx, y: cy, z: cz } = this.workCenter;
    const d = Math.max(120, this.workMaxDim);
    this.controls.target.set(cx, cy, cz);
    switch (preset) {
      case 'top':
        this.camera.position.set(cx, cy - 0.01, d * 1.25);
        break;
      case 'front':
        this.camera.position.set(cx, cy - d * 1.25, d * 0.15);
        break;
      case 'left':
        this.camera.position.set(cx - d * 1.25, cy, d * 0.15);
        break;
      default:
        this.camera.position.set(cx, cy - d * 0.9, d * 0.85);
        break;
    }
    this.controls.update();
  }

  private disposeGroup(group: THREE.Group, disposeMaterial: boolean): void {
    for (const child of group.children) {
      const obj = child as THREE.Mesh | THREE.LineSegments;
      if (obj.geometry) {
        obj.geometry.dispose();
      }
      if (disposeMaterial && obj.material) {
        if (Array.isArray(obj.material)) {
          obj.material.forEach((m) => m.dispose());
        } else {
          obj.material.dispose();
        }
      }
    }
    group.clear();
  }

  clear(): void {
    this.stopPlayback();
    this.tlData = new Float64Array(0);
    this.tlCount = 0;
    this.timelineTotalSec = 0;
    this.lastSim = null;
    this.simStockMesh = null;
    this.simCurrentHeights = null;
    this.liveKeyframes = [];
    this.pathColorAttr = null;
    this.pathBaseColors = null;
    this.pathLineVertEnds = [];
    this.currentDoneLine = 0;
    this.maxStreamedLine = 0;
    this.actualPolyCursor = 0;
    this.disposeGroup(this.stockGroup, true);
    this.disposeGroup(this.rapidGroup, false);
    this.disposeGroup(this.pathGroup, false);
    this.disposeGroup(this.doneGroup, false);
    this.requestRender();
  }

  setStreamLimit(maxLine: number): void {
    this.maxStreamedLine = Math.max(this.maxStreamedLine, maxLine);
  }

  advanceProgressToPosition(x: number, y: number, z: number): number {
    if (!this.lastSim || this.maxStreamedLine <= 0) return this.currentDoneLine;
    const polys = this.lastSim.toolpaths;
    const lookAhead = Math.min(polys.length, this.actualPolyCursor + 40);
    let bestIdx = this.actualPolyCursor;
    let bestDist = Infinity;

    for (let i = this.actualPolyCursor; i < lookAhead; i++) {
      const poly = polys[i];
      if (poly.lineNumber > this.maxStreamedLine) break;
      const pts = poly.points;
      if (pts.length === 0) continue;
      const last = pts[pts.length - 1];
      const d = Math.hypot(last.x - x, last.y - y, last.z - z);
      if (d < bestDist) {
        bestDist = d;
        bestIdx = i;
      }
    }

    if (bestDist <= 3.0 && bestIdx >= this.actualPolyCursor) {
      this.actualPolyCursor = bestIdx;
      const line = polys[bestIdx].lineNumber;
      this.setStreamProgress(line);
      return line;
    }
    return this.currentDoneLine;
  }

  setStreamProgress(currentLine: number): void {
    if (!this.lastSim || currentLine === this.currentDoneLine) return;
    if (!this.pathColorAttr || !this.pathBaseColors || this.pathLineVertEnds.length === 0) {
      this.currentDoneLine = currentLine;
      return;
    }

    const findVertEnd = (line: number): number => {
      if (line <= 0) return 0;
      const arr = this.pathLineVertEnds;
      let lo = 0;
      let hi = arr.length - 1;
      let ans = 0;
      while (lo <= hi) {
        const mid = (lo + hi) >> 1;
        if (arr[mid].line <= line) {
          ans = arr[mid].vertEnd;
          lo = mid + 1;
        } else {
          hi = mid - 1;
        }
      }
      return ans;
    };

    const prevEnd = findVertEnd(this.currentDoneLine);
    const nextEnd = findVertEnd(currentLine);
    this.currentDoneLine = currentLine;
    if (prevEnd === nextEnd) return;

    const arr = this.pathColorAttr.array as Float32Array;
    const base = this.pathBaseColors;
    const doneR = 0.392; // 0x64 / 255
    const doneG = 0.455; // 0x74 / 255
    const doneB = 0.545; // 0x8b / 255

    const startV = Math.min(prevEnd, nextEnd);
    const endV = Math.max(prevEnd, nextEnd);
    if (nextEnd > prevEnd) {
      for (let v = startV; v < endV; v++) {
        const off = v * 3;
        arr[off] = doneR;
        arr[off + 1] = doneG;
        arr[off + 2] = doneB;
      }
    } else {
      for (let v = startV; v < endV; v++) {
        const off = v * 3;
        arr[off] = base[off];
        arr[off + 1] = base[off + 1];
        arr[off + 2] = base[off + 2];
      }
    }
    this.pathColorAttr.clearUpdateRanges();
    this.pathColorAttr.addUpdateRange(startV * 3, (endV - startV) * 3);
    this.pathColorAttr.needsUpdate = true;
    this.requestRender();
  }

  renderSimulation(
    sim: SimResult,
    tool?: { type: string; diameterMm: number; angleDeg?: number },
    toolsByNum?: Record<number, { type: string; diameterMm: number; angleDeg?: number }>
  ): void {
    this.clear();
    this.lastSim = sim;
    if (tool) {
      this.simTool = tool;
    }
    this.simToolsByNum.clear();
    if (toolsByNum) {
      for (const [k, v] of Object.entries(toolsByNum)) {
        const num = Number(k);
        if (Number.isFinite(num) && num > 0 && v) {
          this.simToolsByNum.set(num, v);
        }
      }
    }

    const { cols, rows, stock } = sim;
    const heights = decodeSimHeights(sim);
    if (stock && stock.heightZ > 0) {
      this.setTableZ(-stock.heightZ);
    }
    if (cols > 1 && rows > 1 && heights.length === cols * rows) {
      const geo = new THREE.PlaneGeometry(
        (cols - 1) * stock.resolutionMm,
        (rows - 1) * stock.resolutionMm,
        cols - 1,
        rows - 1
      );
      const pos = geo.attributes.position;
      const colors = new Float32Array(rows * cols * 3);
      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const idx = r * cols + c;
          const h = heights[idx];
          const z = h - stock.heightZ;
          const vIdx = (rows - 1 - r) * cols + c;
          pos.setZ(vIdx, z);
          const cutDepth = Math.max(0, stock.heightZ - h);
          if (cutDepth < 0.02) {
            colors[vIdx * 3] = STOCK_UNCUT_RGB[0];
            colors[vIdx * 3 + 1] = STOCK_UNCUT_RGB[1];
            colors[vIdx * 3 + 2] = STOCK_UNCUT_RGB[2];
          } else {
            const t = Math.min(1, cutDepth / Math.max(1, stock.heightZ * 0.6));
            colors[vIdx * 3] = 0.42 - t * 0.2;
            colors[vIdx * 3 + 1] = 0.28 - t * 0.14;
            colors[vIdx * 3 + 2] = 0.17 - t * 0.08;
          }
        }
      }
      geo.setAttribute('color', new THREE.BufferAttribute(colors, 3));
      geo.translate(((cols - 1) * stock.resolutionMm) / 2, ((rows - 1) * stock.resolutionMm) / 2, 0);
      geo.computeVertexNormals();

      const mat = new THREE.MeshStandardMaterial({
        vertexColors: true,
        flatShading: false,
        roughness: 0.78,
        metalness: 0.04,
        transparent: true,
        opacity: 0.95,
        side: THREE.DoubleSide,
      });
      const mesh = new THREE.Mesh(geo, mat);
      this.simStockMesh = mesh;
      this.simCurrentHeights = new Float32Array(heights);
      this.stockGroup.add(mesh);
    }

    // Pre-count segments for flat typed-array timeline and single vertex-colored path batch.
    let rapidSegs = 0;
    let pathSegs = 0;
    for (const poly of sim.toolpaths) {
      if (poly.points.length < 2) continue;
      const n = poly.points.length - 1;
      if (poly.kind === 'rapid') rapidSegs += n;
      else pathSegs += n;
    }

    const totalSegs = rapidSegs + pathSegs;
    this.tlData = new Float64Array(totalSegs * 9);
    this.tlToolNums = new Int32Array(totalSegs);
    this.tlCount = 0;

    const rapidVerts = new Float32Array(rapidSegs * 6);
    const pathVerts = new Float32Array(pathSegs * 6);
    const pathColors = new Float32Array(pathSegs * 6);
    const lineBounds: { line: number; vertEnd: number }[] = [];

    let rOff = 0;
    let pOff = 0;
    let pVertCount = 0;
    let tCursor = 0;

    for (const poly of sim.toolpaths) {
      const pts = poly.points;
      if (pts.length < 2) continue;
      const isRapid = poly.kind === 'rapid';
      const cr = poly.kind === 'plunge' ? 0.976 : 0.133;
      const cg = poly.kind === 'plunge' ? 0.451 : 0.773;
      const cb = poly.kind === 'plunge' ? 0.086 : 0.369;

      let totalLen = 0;
      for (let i = 0; i + 1 < pts.length; i++) {
        const a = pts[i];
        const b = pts[i + 1];
        totalLen += Math.hypot(b.x - a.x, b.y - a.y, b.z - a.z);
        if (isRapid) {
          rapidVerts[rOff++] = a.x;
          rapidVerts[rOff++] = a.y;
          rapidVerts[rOff++] = a.z;
          rapidVerts[rOff++] = b.x;
          rapidVerts[rOff++] = b.y;
          rapidVerts[rOff++] = b.z;
        } else {
          pathVerts[pOff] = a.x;
          pathVerts[pOff + 1] = a.y;
          pathVerts[pOff + 2] = a.z;
          pathVerts[pOff + 3] = b.x;
          pathVerts[pOff + 4] = b.y;
          pathVerts[pOff + 5] = b.z;
          pathColors[pOff] = cr;
          pathColors[pOff + 1] = cg;
          pathColors[pOff + 2] = cb;
          pathColors[pOff + 3] = cr;
          pathColors[pOff + 4] = cg;
          pathColors[pOff + 5] = cb;
          pOff += 6;
          pVertCount += 2;
        }
      }

      if (!isRapid) {
        if (lineBounds.length > 0 && lineBounds[lineBounds.length - 1].line === poly.lineNumber) {
          lineBounds[lineBounds.length - 1].vertEnd = pVertCount;
        } else {
          lineBounds.push({ line: poly.lineNumber, vertEnd: pVertCount });
        }
      }

      const polyDur = Math.max(0.001, poly.durationSec ?? 0);
      for (let i = 0; i + 1 < pts.length; i++) {
        const a = pts[i];
        const b = pts[i + 1];
        const len = Math.hypot(b.x - a.x, b.y - a.y, b.z - a.z);
        const segDur = totalLen > 1e-9 ? polyDur * (len / totalLen) : polyDur / (pts.length - 1);
        const base = this.tlCount * 9;
        this.tlData[base] = a.x;
        this.tlData[base + 1] = a.y;
        this.tlData[base + 2] = a.z;
        this.tlData[base + 3] = b.x;
        this.tlData[base + 4] = b.y;
        this.tlData[base + 5] = b.z;
        this.tlData[base + 6] = isRapid ? 1 : 0;
        this.tlData[base + 7] = tCursor;
        this.tlData[base + 8] = tCursor + segDur;
        this.tlToolNums[this.tlCount] = poly.toolNumber ?? 0;
        this.tlCount++;
        tCursor += segDur;
      }
    }
    this.timelineTotalSec = tCursor;

    if (rapidVerts.length > 0) {
      const rGeo = new THREE.BufferGeometry();
      rGeo.setAttribute('position', new THREE.BufferAttribute(rapidVerts, 3));
      this.rapidGroup.add(new THREE.LineSegments(rGeo, this.rapidMat));
    }
    if (pathVerts.length > 0) {
      const pGeo = new THREE.BufferGeometry();
      pGeo.setAttribute('position', new THREE.BufferAttribute(pathVerts, 3));
      this.pathBaseColors = new Float32Array(pathColors);
      this.pathColorAttr = new THREE.BufferAttribute(pathColors, 3);
      pGeo.setAttribute('color', this.pathColorAttr);
      this.pathLineVertEnds = lineBounds;
      this.pathGroup.add(new THREE.LineSegments(pGeo, this.pathMat));
    }

    this.controls.target.set(stock.widthX / 2, stock.depthY / 2, 0);
    this.controls.update();
    this.requestRender();
  }

  public setHeightMap(grid: HeightMapGrid | null) {
    this.disposeGroup(this.heightMapGroup, true);
    if (!grid || grid.cols < 2 || grid.rows < 2 || !grid.z || grid.z.length < grid.rows) {
      return;
    }
    const width = Math.max(1, grid.maxX - grid.minX);
    const depth = Math.max(1, grid.maxY - grid.minY);
    const geo = new THREE.PlaneGeometry(width, depth, grid.cols - 1, grid.rows - 1);
    const pos = geo.attributes.position;
    let minZ = Infinity;
    let maxZ = -Infinity;
    for (let r = 0; r < grid.rows; r++) {
      for (let c = 0; c < grid.cols; c++) {
        const zv = grid.z[r]?.[c] ?? 0;
        if (zv < minZ) minZ = zv;
        if (zv > maxZ) maxZ = zv;
      }
    }
    const span = Math.max(0.001, maxZ - minZ);
    const colors = new Float32Array(grid.rows * grid.cols * 3);
    for (let r = 0; r < grid.rows; r++) {
      for (let c = 0; c < grid.cols; c++) {
        const zv = grid.z[r]?.[c] ?? 0;
        const vIdx = (grid.rows - 1 - r) * grid.cols + c;
        pos.setZ(vIdx, zv);
        const t = (zv - minZ) / span; // 0 = low (blue), 0.5 = mid (green), 1 = high (red)
        const cr = t > 0.5 ? (t - 0.5) * 2 : 0;
        const cg = 1 - Math.abs(t - 0.5) * 2;
        const cb = t < 0.5 ? (0.5 - t) * 2 : 0;
        colors[vIdx * 3] = cr;
        colors[vIdx * 3 + 1] = cg;
        colors[vIdx * 3 + 2] = cb;
      }
    }
    geo.setAttribute('color', new THREE.BufferAttribute(colors, 3));
    geo.translate(grid.minX + width / 2, grid.minY + depth / 2, 0.05);
    geo.computeVertexNormals();

    const mat = new THREE.MeshBasicMaterial({
      vertexColors: true,
      transparent: true,
      opacity: 0.65,
      side: THREE.DoubleSide,
    });
    const wire = new THREE.MeshBasicMaterial({
      color: 0xffffff,
      wireframe: true,
      transparent: true,
      opacity: 0.25,
    });
    this.heightMapGroup.add(new THREE.Mesh(geo, mat), new THREE.Mesh(geo, wire));
  }

  public setTableZ(z: number): void {
    this.tableZ = z;
    this.tableGridGroup.position.z = z;
    this.requestRender();
  }

  public setStockOutline(
    shape: 'rectangle' | 'circle' | 'cylinder',
    widthX: number,
    depthY: number,
    thicknessZ: number,
    originXy = 'front-left'
  ) {
    this.disposeGroup(this.stockOutlineGroup, true);
    if (widthX <= 0 || depthY <= 0 || thicknessZ <= 0) return;
    this.setTableZ(shape === 'cylinder' ? -depthY * 0.5 : -thicknessZ);

    let geo: THREE.BufferGeometry;
    if (shape === 'circle') {
      const r = Math.min(widthX, depthY) * 0.5;
      geo = new THREE.CylinderGeometry(r, r, thicknessZ, 48);
      geo.rotateX(Math.PI / 2);
    } else if (shape === 'cylinder') {
      const r = depthY * 0.5;
      geo = new THREE.CylinderGeometry(r, r, widthX, 36);
      geo.rotateZ(Math.PI / 2);
    } else {
      geo = new THREE.BoxGeometry(widthX, depthY, thicknessZ);
    }

    const edges = new THREE.EdgesGeometry(geo);
    const lineMat = new THREE.LineBasicMaterial({
      color: 0xf59e0b,
      transparent: true,
      opacity: 0.75,
    });
    const wire = new THREE.LineSegments(edges, lineMat);
    const cx = originXy === 'center' ? 0 : widthX * 0.5;
    const cy = originXy === 'center' ? 0 : depthY * 0.5;
    const cz = shape === 'cylinder' ? 0 : -thicknessZ * 0.5;
    wire.position.set(cx, cy, cz);
    geo.dispose();
    this.stockOutlineGroup.add(wire);
    this.requestRender();
  }
}
