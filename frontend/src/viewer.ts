import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';

export interface SimPoint {
  x: number;
  y: number;
  z: number;
}

export interface SimPolyline {
  lineNumber: number;
  kind: 'rapid' | 'plunge' | 'cut';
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
  heights: number[];
  toolpaths: SimPolyline[];
  gougeWarnings?: { lineNumber: number; depthZ: number; message: string }[];
  totalDurationSec: number;
}

export class Viewport3D {
  private scene: THREE.Scene;
  private camera: THREE.PerspectiveCamera;
  private renderer: THREE.WebGLRenderer;
  private controls: OrbitControls;
  private stockGroup = new THREE.Group();
  private rapidGroup = new THREE.Group();
  private pathGroup = new THREE.Group();
  private spindleMesh: THREE.Mesh;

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

    const ambient = new THREE.AmbientLight(0xffffff, 0.65);
    const dir = new THREE.DirectionalLight(0xffffff, 0.85);
    dir.position.set(120, -80, 220);
    this.scene.add(ambient, dir);

    const grid = new THREE.GridHelper(400, 40, 0x334155, 0x1e293b);
    grid.rotation.x = Math.PI / 2;
    grid.position.set(100, 100, -15);
    this.scene.add(grid);

    const cone = new THREE.ConeGeometry(3, 18, 16);
    cone.rotateX(-Math.PI / 2);
    cone.translate(0, 0, 9);
    this.spindleMesh = new THREE.Mesh(
      cone,
      new THREE.MeshStandardMaterial({ color: 0xf59e0b, roughness: 0.3 })
    );
    this.scene.add(this.stockGroup, this.rapidGroup, this.pathGroup, this.spindleMesh);

    const ro = new ResizeObserver(() => this.resize());
    ro.observe(container);
    this.animate();
  }

  private resize(): void {
    const w = this.container.clientWidth;
    const h = this.container.clientHeight;
    if (w <= 0 || h <= 0) return;
    this.camera.aspect = w / h;
    this.camera.updateProjectionMatrix();
    this.renderer.setSize(w, h);
  }

  private animate = (): void => {
    requestAnimationFrame(this.animate);
    this.controls.update();
    this.renderer.render(this.scene, this.camera);
  };

  setSpindlePosition(x: number, y: number, z: number): void {
    this.spindleMesh.position.set(x, y, z);
  }

  setTheme(theme: 'dark' | 'light'): void {
    this.scene.background = new THREE.Color(theme === 'light' ? 0xe2e8f0 : 0x0b0f14);
  }

  setStockVisible(visible: boolean): void {
    this.stockGroup.visible = visible;
  }

  setRapidsVisible(visible: boolean): void {
    this.rapidGroup.visible = visible;
  }

  clear(): void {
    this.stockGroup.clear();
    this.rapidGroup.clear();
    this.pathGroup.clear();
  }

  renderSimulation(sim: SimResult): void {
    this.stockGroup.clear();
    this.rapidGroup.clear();
    this.pathGroup.clear();

    const { cols, rows, heights, stock } = sim;
    if (cols > 1 && rows > 1 && heights.length === cols * rows) {
      const geo = new THREE.PlaneGeometry(
        (cols - 1) * stock.resolutionMm,
        (rows - 1) * stock.resolutionMm,
        cols - 1,
        rows - 1
      );
      const pos = geo.attributes.position;
      for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
          const idx = r * cols + c;
          // PlaneGeometry rows go top-to-bottom; map Z relative to stock top (Z=0).
          const z = heights[idx] - stock.heightZ;
          const vIdx = (rows - 1 - r) * cols + c;
          pos.setZ(vIdx, z);
        }
      }
      geo.translate(((cols - 1) * stock.resolutionMm) / 2, ((rows - 1) * stock.resolutionMm) / 2, 0);
      geo.computeVertexNormals();

      const mat = new THREE.MeshStandardMaterial({
        color: 0x8b6f47,
        roughness: 0.75,
        metalness: 0.05,
        transparent: true,
        opacity: 0.78,
        side: THREE.DoubleSide,
      });
      this.stockGroup.add(new THREE.Mesh(geo, mat));
    }

    const colors: Record<SimPolyline['kind'], number> = {
      rapid: 0x38bdf8,
      plunge: 0xf97316,
      cut: 0x22c55e,
    };

    for (const poly of sim.toolpaths) {
      if (poly.points.length < 2) continue;
      const pts = poly.points.map((p) => new THREE.Vector3(p.x, p.y, p.z));
      const geo = new THREE.BufferGeometry().setFromPoints(pts);
      const mat = new THREE.LineBasicMaterial({ color: colors[poly.kind] });
      const line = new THREE.Line(geo, mat);
      if (poly.kind === 'rapid') {
        this.rapidGroup.add(line);
      } else {
        this.pathGroup.add(line);
      }
    }

    this.controls.target.set(stock.widthX / 2, stock.depthY / 2, 0);
    this.controls.update();
  }
}
