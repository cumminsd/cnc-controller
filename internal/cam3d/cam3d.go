package cam3d

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/mesh3d"
)

// CutterType selects the 3D endmill profile.
type CutterType string

const (
	CutterCylindrical CutterType = "cylindrical"
	CutterSpherical   CutterType = "spherical"
	CutterToroidal    CutterType = "toroidal"
)

// Cutter describes a 3D milling tool's geometry.
type Cutter struct {
	Type           CutterType `json:"type"`
	RadiusMM       float64    `json:"radiusMm"`
	CornerRadiusMM float64    `json:"cornerRadiusMm,omitempty"`
}

// Pattern selects the 2D XY sampling pattern for DropCutter.
type Pattern string

const (
	PatternGrid   Pattern = "grid"
	PatternSpiral Pattern = "spiral"
)

// DropCutterConfig configures 3D surface finishing over a mesh.
type DropCutterConfig struct {
	Cutter       Cutter  `json:"cutter"`
	Pattern      Pattern `json:"pattern"`
	StepoverMM   float64 `json:"stepoverMm"`
	StepdownMM   float64 `json:"stepdownMm"`
	SampleStepMM float64 `json:"sampleStepMm"`
	SafeZ        float64 `json:"safeZ"`
	FeedMMPerMin float64 `json:"feedMmPerMin"`
	PlungeMMMin  float64 `json:"plungeMmPerMin"`
	SpindleRPM   float64 `json:"spindleRpm"`
}

// WaterlineConfig configures horizontal Z-slice contour milling.
type WaterlineConfig struct {
	Cutter       Cutter  `json:"cutter"`
	StepdownMM   float64 `json:"stepdownMm"`
	SafeZ        float64 `json:"safeZ"`
	FeedMMPerMin float64 `json:"feedMmPerMin"`
	PlungeMMMin  float64 `json:"plungeMmPerMin"`
	SpindleRPM   float64 `json:"spindleRpm"`
}

// DropPoint computes the lowest collision-free cutter tip Z at (x, y).
func DropPoint(tree *mesh3d.KDTree, x, y, minZ float64, c Cutter) float64 {
	z, _ := dropPointWithBuf(tree, x, y, minZ, c, nil)
	return z
}

func dropPointWithBuf(tree *mesh3d.KDTree, x, y, minZ float64, c Cutter, buf []int) (float64, []int) {
	if tree == nil || c.RadiusMM <= 0 {
		return minZ, buf
	}
	r := c.RadiusMM
	buf = tree.QueryXYInto(x-r, y-r, x+r, y+r, minZ, buf)
	bestZ := minZ
	for _, idx := range buf {
		t := tree.Triangle(idx)
		if t.MaxZ <= bestZ {
			continue
		}
		z := dropTriangle(t, x, y, c)
		if z > bestZ {
			bestZ = z
		}
	}
	return bestZ, buf
}

func cutterTipZ(contactZ, distXY float64, c Cutter) float64 {
	r := c.RadiusMM
	if distXY > r+1e-9 {
		return math.Inf(-1)
	}
	switch c.Type {
	case CutterSpherical:
		dz := r - math.Sqrt(math.Max(0, r*r-distXY*distXY))
		return contactZ - dz
	case CutterToroidal:
		cr := c.CornerRadiusMM
		if cr <= 0 {
			return contactZ
		}
		if cr > r {
			cr = r
		}
		flatR := r - cr
		if distXY <= flatR {
			return contactZ
		}
		dd := distXY - flatR
		dz := cr - math.Sqrt(math.Max(0, cr*cr-dd*dd))
		return contactZ - dz
	default: // CutterCylindrical
		return contactZ
	}
}

func dropTriangle(t mesh3d.Triangle, x, y float64, c Cutter) float64 {
	best := math.Inf(-1)
	r := c.RadiusMM

	// 1. Check triangle vertices
	for _, v := range [3]mesh3d.Vec3{t.V0, t.V1, t.V2} {
		d := math.Hypot(v.X-x, v.Y-y)
		if d <= r {
			if z := cutterTipZ(v.Z, d, c); z > best {
				best = z
			}
		}
	}

	// 2. Check closest points on the 3 triangle edges in XY
	edges := [3][2]mesh3d.Vec3{{t.V0, t.V1}, {t.V1, t.V2}, {t.V2, t.V0}}
	for _, e := range edges {
		ax, ay, az := e[0].X, e[0].Y, e[0].Z
		bx, by, bz := e[1].X, e[1].Y, e[1].Z
		dx, dy := bx-ax, by-ay
		lenSq := dx*dx + dy*dy
		if lenSq < 1e-12 {
			continue
		}
		u := ((x-ax)*dx + (y-ay)*dy) / lenSq
		if u < 0 {
			u = 0
		} else if u > 1 {
			u = 1
		}
		px := ax + u*dx
		py := ay + u*dy
		pz := az + u*(bz-az)
		d := math.Hypot(px-x, py-y)
		if d <= r {
			if z := cutterTipZ(pz, d, c); z > best {
				best = z
			}
		}
	}

	// 3. Check triangle interior directly under (x, y) (or steepest point within R for ball/torus)
	if pointInTriXY(x, y, t.V0, t.V1, t.V2) {
		if zPlane, ok := evalTriZ(t, x, y); ok {
			if z := cutterTipZ(zPlane, 0, c); z > best {
				best = z
			}
		}
	}

	return best
}

func pointInTriXY(px, py float64, a, b, c mesh3d.Vec3) bool {
	d1 := (px-b.X)*(a.Y-b.Y) - (a.X-b.X)*(py-b.Y)
	d2 := (px-c.X)*(b.Y-c.Y) - (b.X-c.X)*(py-c.Y)
	d3 := (px-a.X)*(c.Y-a.Y) - (c.X-a.X)*(py-a.Y)
	hasNeg := (d1 < 0) || (d2 < 0) || (d3 < 0)
	hasPos := (d1 > 0) || (d2 > 0) || (d3 > 0)
	return !(hasNeg && hasPos)
}

func evalTriZ(t mesh3d.Triangle, x, y float64) (float64, bool) {
	if math.Abs(t.Normal.Z) < 1e-9 {
		return 0, false
	}
	// Normal . (P - V0) = 0 => nz*(z - v0.z) = -nx*(x - v0.x) - ny*(y - v0.y)
	z := t.V0.Z - (t.Normal.X*(x-t.V0.X)+t.Normal.Y*(y-t.V0.Y))/t.Normal.Z
	return z, true
}

// GenerateDropCutter generates 3D surfacing G-code over m using grid or spiral pattern.
func GenerateDropCutter(m *mesh3d.Mesh, cfg DropCutterConfig) (string, error) {
	return GenerateDropCutterContext(context.Background(), m, cfg)
}

// GenerateDropCutterContext generates 3D surfacing G-code and aborts early if ctx is cancelled.
func GenerateDropCutterContext(ctx context.Context, m *mesh3d.Mesh, cfg DropCutterConfig) (string, error) {
	if m == nil || len(m.Triangles) == 0 {
		return "", fmt.Errorf("mesh has no triangles")
	}
	if (m.Max.X-m.Min.X) > 10000 || (m.Max.Y-m.Min.Y) > 10000 || (m.Max.Z-m.Min.Z) > 10000 {
		return "", fmt.Errorf("mesh dimensions (%.1fx%.1fx%.1f mm) exceed 10,000mm limit", m.Max.X-m.Min.X, m.Max.Y-m.Min.Y, m.Max.Z-m.Min.Z)
	}
	if cfg.Cutter.RadiusMM <= 0 {
		return "", fmt.Errorf("cutter radius must be positive")
	}
	if cfg.StepoverMM <= 0 {
		cfg.StepoverMM = cfg.Cutter.RadiusMM * 0.5
	}
	if cfg.SampleStepMM <= 0 {
		cfg.SampleStepMM = cfg.StepoverMM
	}
	if cfg.SafeZ <= m.Max.Z {
		cfg.SafeZ = m.Max.Z + 5.0
	}
	if cfg.FeedMMPerMin <= 0 {
		cfg.FeedMMPerMin = 1000
	}
	if cfg.PlungeMMMin <= 0 {
		cfg.PlungeMMMin = 300
	}

	tree := m.BuildKDTree()
	var b strings.Builder
	b.Grow(64 * 1024)
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	if cfg.SpindleRPM > 0 {
		fmt.Fprintf(&b, "S%.0f M3\n", cfg.SpindleRPM)
	}

	minZ := m.Min.Z
	var floorPasses []float64
	if cfg.StepdownMM > 0 && cfg.StepdownMM < (m.Max.Z-m.Min.Z)-1e-6 {
		for fz := m.Max.Z - cfg.StepdownMM; fz > m.Min.Z+1e-6; fz -= cfg.StepdownMM {
			floorPasses = append(floorPasses, fz)
		}
	}
	floorPasses = append(floorPasses, minZ)

	type samplePt struct {
		x, y, z float64
	}

	if cfg.Pattern == PatternSpiral {
		cx := (m.Min.X + m.Max.X) * 0.5
		cy := (m.Min.Y + m.Max.Y) * 0.5
		maxR := math.Hypot(m.Max.X-m.Min.X, m.Max.Y-m.Min.Y) * 0.5

		type xyPt struct{ x, y float64 }
		var pts []xyPt
		theta := 0.0
		bStep := cfg.StepoverMM / (2 * math.Pi)
		for {
			r := bStep * theta
			if r > maxR {
				break
			}
			dTheta := cfg.SampleStepMM / math.Max(cfg.StepoverMM*0.5, r)
			if dTheta > 0.35 {
				dTheta = 0.35
			}
			theta += dTheta
			rNext := bStep * theta
			px := cx + rNext*math.Cos(theta)
			py := cy + rNext*math.Sin(theta)
			if px >= m.Min.X && px <= m.Max.X && py >= m.Min.Y && py <= m.Max.Y {
				pts = append(pts, xyPt{px, py})
			}
		}

		// Evaluate DropPoint once in parallel for all spiral points, then emit floor passes.
		z0, buf := dropPointWithBuf(tree, cx, cy, minZ, cfg.Cutter, nil)
		_ = buf
		zVals := make([]float64, len(pts))
		workers := runtime.GOMAXPROCS(0)
		if workers > len(pts) {
			workers = len(pts)
		}
		if workers < 1 {
			workers = 1
		}
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			start := w * len(pts) / workers
			end := (w + 1) * len(pts) / workers
			go func(s, e int) {
				defer wg.Done()
				var localBuf []int
				for i := s; i < e; i++ {
					if i&63 == 0 && ctx.Err() != nil {
						return
					}
					zVals[i], localBuf = dropPointWithBuf(tree, pts[i].x, pts[i].y, minZ, cfg.Cutter, localBuf)
				}
			}(start, end)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return "", err
		}

		for _, floorZ := range floorPasses {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
			fmt.Fprintf(&b, "G0 X%.3f Y%.3f\n", cx, cy)
			fmt.Fprintf(&b, "G1 Z%.3f F%.1f\n", math.Max(z0, floorZ), cfg.PlungeMMMin)
			for i, pt := range pts {
				fmt.Fprintf(&b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pt.x, pt.y, math.Max(zVals[i], floorZ), cfg.FeedMMPerMin)
			}
		}
	} else {
		// Serpentine grid: evaluate DropPoint once per grid point in parallel across rows.
		var yVals []float64
		for y := m.Min.Y; y <= m.Max.Y+1e-6; y += cfg.StepoverMM {
			yVals = append(yVals, math.Min(y, m.Max.Y))
		}
		rows := make([][]samplePt, len(yVals))
		workers := runtime.GOMAXPROCS(0)
		if workers > len(yVals) {
			workers = len(yVals)
		}
		if workers < 1 {
			workers = 1
		}
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			startRow := w * len(yVals) / workers
			endRow := (w + 1) * len(yVals) / workers
			go func(s, e int) {
				defer wg.Done()
				var localBuf []int
				for rowIdx := s; rowIdx < e; rowIdx++ {
					if ctx.Err() != nil {
						return
					}
					yy := yVals[rowIdx]
					dir := 1
					if rowIdx%2 == 1 {
						dir = -1
					}
					xStart, xEnd, xStep := m.Min.X, m.Max.X, cfg.SampleStepMM
					if dir < 0 {
						xStart, xEnd, xStep = m.Max.X, m.Min.X, -cfg.SampleStepMM
					}
					var row []samplePt
					for step := 0; ; step++ {
						xx := xStart + float64(step)*xStep
						if (dir > 0 && xx > xEnd+1e-6) || (dir < 0 && xx < xEnd-1e-6) {
							break
						}
						if dir > 0 && xx > xEnd {
							xx = xEnd
						}
						if dir < 0 && xx < xEnd {
							xx = xEnd
						}
						var zz float64
						zz, localBuf = dropPointWithBuf(tree, xx, yy, minZ, cfg.Cutter, localBuf)
						row = append(row, samplePt{x: xx, y: yy, z: zz})
					}
					rows[rowIdx] = row
				}
			}(startRow, endRow)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return "", err
		}

		for _, floorZ := range floorPasses {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			first := true
			for _, row := range rows {
				for _, pt := range row {
					zz := math.Max(pt.z, floorZ)
					if first {
						fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
						fmt.Fprintf(&b, "G0 X%.3f Y%.3f\n", pt.x, pt.y)
						fmt.Fprintf(&b, "G1 Z%.3f F%.1f\n", zz, cfg.PlungeMMMin)
						first = false
					} else {
						fmt.Fprintf(&b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pt.x, pt.y, zz, cfg.FeedMMPerMin)
					}
				}
			}
		}
	}

	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

// GenerateWaterline slices the mesh horizontally at StepdownMM intervals and emits contour toolpaths.
func GenerateWaterline(m *mesh3d.Mesh, cfg WaterlineConfig) (string, error) {
	return GenerateWaterlineContext(context.Background(), m, cfg)
}

// GenerateWaterlineContext slices the mesh horizontally and aborts early if ctx is cancelled.
func GenerateWaterlineContext(ctx context.Context, m *mesh3d.Mesh, cfg WaterlineConfig) (string, error) {
	if m == nil || len(m.Triangles) == 0 {
		return "", fmt.Errorf("mesh has no triangles")
	}
	if (m.Max.X-m.Min.X) > 10000 || (m.Max.Y-m.Min.Y) > 10000 || (m.Max.Z-m.Min.Z) > 10000 {
		return "", fmt.Errorf("mesh dimensions (%.1fx%.1fx%.1f mm) exceed 10,000mm limit", m.Max.X-m.Min.X, m.Max.Y-m.Min.Y, m.Max.Z-m.Min.Z)
	}
	if cfg.StepdownMM <= 0 {
		return "", fmt.Errorf("stepdownMm must be positive")
	}
	if cfg.SafeZ <= m.Max.Z {
		cfg.SafeZ = m.Max.Z + 5.0
	}
	if cfg.FeedMMPerMin <= 0 {
		cfg.FeedMMPerMin = 1000
	}
	if cfg.PlungeMMMin <= 0 {
		cfg.PlungeMMMin = 300
	}

	// Build Z-sorted triangle index so each slice skips triangles outside Z via binary search.
	sortedTris := make([]mesh3d.Triangle, len(m.Triangles))
	copy(sortedTris, m.Triangles)
	sort.Slice(sortedTris, func(i, j int) bool {
		return sortedTris[i].MinZ < sortedTris[j].MinZ
	})
	prefixMaxZ := make([]float64, len(sortedTris))
	curMaxZ := math.Inf(-1)
	for i := range sortedTris {
		if sortedTris[i].MaxZ > curMaxZ {
			curMaxZ = sortedTris[i].MaxZ
		}
		prefixMaxZ[i] = curMaxZ
	}

	var b strings.Builder
	b.Grow(64 * 1024)
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	if cfg.SpindleRPM > 0 {
		fmt.Fprintf(&b, "S%.0f M3\n", cfg.SpindleRPM)
	}

	for z := m.Max.Z - cfg.StepdownMM; z >= m.Min.Z-1e-6; z -= cfg.StepdownMM {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		zSlice := math.Max(z, m.Min.Z)
		segs := sliceSortedMeshAtZ(sortedTris, prefixMaxZ, zSlice)
		if len(segs) == 0 {
			continue
		}
		loops := chainSegments(segs)
		for _, loop := range loops {
			if len(loop) < 2 {
				continue
			}
			paths := []clipper2.Path{loop}
			if cfg.Cutter.RadiusMM > 0 && isClosedLoop(loop) {
				if off, err := clipper2.OffsetPaths(paths, cfg.Cutter.RadiusMM, clipper2.JoinRound, clipper2.EndPolygon, 2.0, 1000.0); err == nil && len(off) > 0 {
					paths = off
				}
			}
			for _, p := range paths {
				if len(p) < 2 {
					continue
				}
				fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
				fmt.Fprintf(&b, "G0 X%.3f Y%.3f\n", p[0].X, p[0].Y)
				fmt.Fprintf(&b, "G1 Z%.3f F%.1f\n", zSlice, cfg.PlungeMMMin)
				for _, pt := range p[1:] {
					fmt.Fprintf(&b, "G1 X%.3f Y%.3f F%.1f\n", pt.X, pt.Y, cfg.FeedMMPerMin)
				}
				if isClosedLoop(p) {
					fmt.Fprintf(&b, "G1 X%.3f Y%.3f F%.1f\n", p[0].X, p[0].Y, cfg.FeedMMPerMin)
				}
			}
		}
	}

	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

type seg2D struct {
	a, b clipper2.Point
}

func sliceSortedMeshAtZ(tris []mesh3d.Triangle, prefixMaxZ []float64, z float64) []seg2D {
	// Upper bound: first triangle with MinZ > z; none after that can overlap z.
	hi := sort.Search(len(tris), func(i int) bool { return tris[i].MinZ > z })
	var segs []seg2D
	for i := 0; i < hi; i++ {
		if prefixMaxZ[i] < z {
			continue
		}
		t := tris[i]
		if t.MaxZ < z || t.MinZ > z {
			continue
		}
		var pts [2]clipper2.Point
		nPts := 0
		edges := [3][2]mesh3d.Vec3{{t.V0, t.V1}, {t.V1, t.V2}, {t.V2, t.V0}}
		for _, e := range edges {
			z0, z1 := e[0].Z, e[1].Z
			if (z0 <= z && z1 > z) || (z1 <= z && z0 > z) {
				u := (z - z0) / (z1 - z0)
				if nPts < 2 {
					pts[nPts] = clipper2.Point{
						X: e[0].X + u*(e[1].X-e[0].X),
						Y: e[0].Y + u*(e[1].Y-e[0].Y),
					}
					nPts++
				}
			}
		}
		if nPts == 2 && math.Hypot(pts[1].X-pts[0].X, pts[1].Y-pts[0].Y) > 1e-6 {
			segs = append(segs, seg2D{pts[0], pts[1]})
		}
	}
	return segs
}

func chainSegments(segs []seg2D) []clipper2.Path {
	const eps = 1e-3
	type cellKey struct{ cx, cy int64 }
	cellOf := func(p clipper2.Point) cellKey {
		return cellKey{
			cx: int64(math.Round(p.X / eps)),
			cy: int64(math.Round(p.Y / eps)),
		}
	}
	type epRef struct {
		segIdx int
		isEndB bool
	}
	epGrid := make(map[cellKey][]epRef, len(segs)*2)
	for i, s := range segs {
		ka, kb := cellOf(s.a), cellOf(s.b)
		epGrid[ka] = append(epGrid[ka], epRef{segIdx: i, isEndB: false})
		epGrid[kb] = append(epGrid[kb], epRef{segIdx: i, isEndB: true})
	}

	used := make([]bool, len(segs))
	findMatch := func(tip clipper2.Point) (int, clipper2.Point, bool) {
		ck := cellOf(tip)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, ref := range epGrid[cellKey{ck.cx + dx, ck.cy + dy}] {
					if used[ref.segIdx] {
						continue
					}
					s := segs[ref.segIdx]
					if !ref.isEndB && math.Hypot(s.a.X-tip.X, s.a.Y-tip.Y) < eps {
						return ref.segIdx, s.b, true
					}
					if ref.isEndB && math.Hypot(s.b.X-tip.X, s.b.Y-tip.Y) < eps {
						return ref.segIdx, s.a, true
					}
				}
			}
		}
		return 0, clipper2.Point{}, false
	}

	var out []clipper2.Path
	for i := range segs {
		if used[i] {
			continue
		}
		used[i] = true
		chain := clipper2.Path{segs[i].a, segs[i].b}
		for {
			tail := chain[len(chain)-1]
			j, nextPt, ok := findMatch(tail)
			if !ok {
				break
			}
			used[j] = true
			chain = append(chain, nextPt)
		}
		out = append(out, chain)
	}
	return out
}

func isClosedLoop(p clipper2.Path) bool {
	if len(p) < 3 {
		return false
	}
	return math.Hypot(p[0].X-p[len(p)-1].X, p[0].Y-p[len(p)-1].Y) < 0.05
}
