package raster

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
)

// ToolConfig defines cutter parameters for raster roughing or finishing.
type ToolConfig struct {
	Number          int     `json:"number"`
	Name            string  `json:"name,omitempty"`
	Type            string  `json:"type,omitempty"`
	DiameterMM      float64 `json:"diameterMm"`
	MaxCutDepthMM   float64 `json:"maxCutDepthMm,omitempty"`
	StepdownMM      float64 `json:"stepdownMm"`
	StepoverMM      float64 `json:"stepoverMm"`
	FeedMMMin       float64 `json:"feedMmPerMin"`
	PlungeMMMin     float64 `json:"plungeMmPerMin"`
	SpindleRPM      float64 `json:"spindleRpm"`
	SkinAllowanceMM float64 `json:"skinAllowanceMm,omitempty"`
}

// JobConfig configures 3D relief roughing and finishing passes.
type JobConfig struct {
	SafeZ           float64      `json:"safeZ"`
	MaxDepthMM      float64      `json:"maxDepthMm"`
	SkinAllowanceMM float64      `json:"skinAllowanceMm"`
	RoughTool       *ToolConfig  `json:"roughTool,omitempty"`
	RoughTools      []ToolConfig `json:"roughTools,omitempty"`
	FinishTool      ToolConfig   `json:"finishTool"`
	OffsetXMM       float64      `json:"offsetXMm,omitempty"`
	OffsetYMM       float64      `json:"offsetYMm,omitempty"`
}

type point3D struct {
	x, y, z float64
}

// GenerateGCode emits GRBL/grblHAL G-code for optional roughing and ball-nose finishing passes.
func GenerateGCode(hm *HeightMap, cfg JobConfig) (string, error) {
	return GenerateGCodeContext(context.Background(), hm, cfg)
}

// GenerateGCodeContext emits GRBL/grblHAL G-code and aborts early if ctx is cancelled.
func GenerateGCodeContext(ctx context.Context, hm *HeightMap, cfg JobConfig) (string, error) {
	if hm == nil {
		return "", fmt.Errorf("heightmap is required")
	}
	if cfg.SafeZ <= 0 || cfg.MaxDepthMM <= 0 {
		return "", fmt.Errorf("safeZ and maxDepthMm must be positive")
	}
	if cfg.FinishTool.DiameterMM <= 0 || cfg.FinishTool.StepoverMM <= 0 || cfg.FinishTool.FeedMMMin <= 0 {
		return "", fmt.Errorf("finishTool diameterMm, stepoverMm, and feedMmPerMin must be positive")
	}

	var b strings.Builder
	b.Grow(64 * 1024)
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)

	roughList := cfg.RoughTools
	if len(roughList) == 0 && cfg.RoughTool != nil {
		roughList = []ToolConfig{*cfg.RoughTool}
	}
	var stock *restStockGrid
	if len(roughList) > 0 {
		stock = newRestStockGrid(hm.WidthMM, hm.HeightMM)
	}
	for i := range roughList {
		rt := &roughList[i]
		if rt.DiameterMM <= 0 || rt.StepdownMM <= 0 || rt.StepoverMM <= 0 {
			return "", fmt.Errorf("roughTool[%d] diameterMm, stepdownMm, and stepoverMm must be positive", i)
		}
		if err := emitRoughPass(ctx, &b, hm, cfg, rt, stock); err != nil {
			return "", err
		}
	}

	if err := emitFinishPass(ctx, &b, hm, cfg, stock); err != nil {
		return "", err
	}

	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

type restStockGrid struct {
	res     float64
	cols    int
	rows    int
	heights []float32
}

func newRestStockGrid(widthMM, heightMM float64) *restStockGrid {
	res := math.Max(0.5, math.Max(widthMM, heightMM)/400.0)
	cols := int(math.Ceil(widthMM/res)) + 1
	rows := int(math.Ceil(heightMM/res)) + 1
	return &restStockGrid{
		res:     res,
		cols:    cols,
		rows:    rows,
		heights: make([]float32, cols*rows),
	}
}

func (g *restStockGrid) needsCut(x, y, toolR, layerZ float64) bool {
	if g == nil {
		return true
	}
	cx := int(math.Round(x / g.res))
	cy := int(math.Round(y / g.res))
	rCells := int(math.Ceil(toolR / g.res))
	rSq := toolR*toolR + 1e-6
	thresh := float32(layerZ + 0.05)
	for dy := -rCells; dy <= rCells; dy++ {
		r := cy + dy
		if r < 0 || r >= g.rows {
			continue
		}
		wy := float64(r) * g.res
		ddy := wy - y
		ddySq := ddy * ddy
		if ddySq > rSq {
			continue
		}
		rowOff := r * g.cols
		for dx := -rCells; dx <= rCells; dx++ {
			c := cx + dx
			if c < 0 || c >= g.cols {
				continue
			}
			ddx := float64(c)*g.res - x
			if ddx*ddx+ddySq <= rSq && g.heights[rowOff+c] > thresh {
				return true
			}
		}
	}
	return false
}

func (g *restStockGrid) carve(x, y, toolR, layerZ float64) {
	if g == nil {
		return
	}
	// Shrink carved radius by half a cell so narrow boundary slivers are never marked cleared prematurely.
	effR := math.Max(0.1, toolR-g.res*0.5)
	cx := int(math.Round(x / g.res))
	cy := int(math.Round(y / g.res))
	rCells := int(math.Ceil(effR / g.res))
	rSq := effR * effR
	z32 := float32(layerZ)
	for dy := -rCells; dy <= rCells; dy++ {
		r := cy + dy
		if r < 0 || r >= g.rows {
			continue
		}
		wy := float64(r) * g.res
		rowOff := r * g.cols
		for dx := -rCells; dx <= rCells; dx++ {
			c := cx + dx
			if c < 0 || c >= g.cols {
				continue
			}
			wx := float64(c) * g.res
			if (wx-x)*(wx-x)+(wy-y)*(wy-y) <= rSq+1e-6 {
				if z32 < g.heights[rowOff+c] {
					g.heights[rowOff+c] = z32
				}
			}
		}
	}
}

func emitRoughPass(ctx context.Context, b *strings.Builder, hm *HeightMap, cfg JobConfig, t *ToolConfig, stock *restStockGrid) error {
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	skin := t.SkinAllowanceMM
	if skin <= 0 {
		skin = cfg.SkinAllowanceMM
	}
	skin = math.Max(0, skin)
	toolR := t.DiameterMM * 0.5
	pxStep := math.Min(hm.WidthMM/float64(max(1, hm.Cols-1)), hm.HeightMM/float64(max(1, hm.Rows-1)))
	roughOffsets := buildRoughOffsets(toolR, pxStep)
	sampleStepX := math.Max(0.25, math.Min(0.5, t.StepoverMM*0.5))
	stepsX := int(math.Ceil(hm.WidthMM/sampleStepX)) + 1

	var yVals []float64
	for y := 0.0; y <= hm.HeightMM+1e-6; y += t.StepoverMM {
		yVals = append(yVals, math.Min(y, hm.HeightMM))
	}

	for d := t.StepdownMM; d <= cfg.MaxDepthMM+1e-6; d += t.StepdownMM {
		if err := ctx.Err(); err != nil {
			return err
		}
		layerZ := -math.Min(d, cfg.MaxDepthMM)
		started := false
		prevRowIdx := -1
		lastX := 0.0
		maxXJump := math.Max(sampleStepX, t.StepoverMM) * 2.5
		rowPts := make([]point3D, 0, stepsX)

		for rowIdx, yy := range yVals {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			dir := 1
			if rowIdx%2 == 1 {
				dir = -1
			}
			rowPts = rowPts[:0]
			hasUncutMaterial := false

			for i := 0; i < stepsX; i++ {
				xx := math.Min(float64(i)*sampleStepX, hm.WidthMM)
				if dir < 0 {
					xx = hm.WidthMM - xx
				}
				surfaceZ := sampleRoughMaxZ(hm, xx, yy, toolR, roughOffsets, cfg.MaxDepthMM)
				safeTargetZ := math.Min(0, surfaceZ+skin)
				z := math.Max(safeTargetZ, layerZ)
				if z < -0.001 && stock.needsCut(xx, yy, toolR, z) {
					hasUncutMaterial = true
				}
				rowPts = append(rowPts, point3D{x: xx, y: yy, z: z})
			}

			if !hasUncutMaterial {
				continue
			}

			trimmed := trimRoughRow(rowPts, stock, toolR)
			pruned := pruneCollinearZ(trimmed, 0.02)
			if len(pruned) == 0 {
				continue
			}

			if !started || rowIdx-prevRowIdx > 1 || math.Abs(pruned[0].x-lastX) > maxXJump {
				fmt.Fprintf(b, "G0 Z%.3f\n", cfg.SafeZ)
				fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", pruned[0].x+cfg.OffsetXMM, pruned[0].y+cfg.OffsetYMM)
				fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", pruned[0].z, t.PlungeMMMin)
				started = true
			} else {
				fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pruned[0].x+cfg.OffsetXMM, pruned[0].y+cfg.OffsetYMM, pruned[0].z, t.FeedMMMin)
			}
			for _, pt := range pruned[1:] {
				fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pt.x+cfg.OffsetXMM, pt.y+cfg.OffsetYMM, pt.z, t.FeedMMMin)
			}
			for i := 0; i < len(pruned); i++ {
				if i == 0 {
					stock.carve(pruned[i].x, pruned[i].y, toolR, pruned[i].z)
					continue
				}
				ax, az := pruned[i-1].x, pruned[i-1].z
				bx, bz := pruned[i].x, pruned[i].z
				steps := int(math.Ceil(math.Abs(bx-ax) / math.Max(0.5, stock.res)))
				if steps < 1 {
					steps = 1
				}
				for s := 1; s <= steps; s++ {
					u := float64(s) / float64(steps)
					stock.carve(ax+(bx-ax)*u, yy, toolR, az+(bz-az)*u)
				}
			}
			prevRowIdx = rowIdx
			lastX = pruned[len(pruned)-1].x
		}
	}
	return nil
}

// trimRoughRow trims leading/trailing points that are uncut Z=0 or already cleared by a prior bit.
func trimRoughRow(pts []point3D, stock *restStockGrid, toolR float64) []point3D {
	first := -1
	last := -1
	for i, p := range pts {
		if p.z < -0.001 && stock.needsCut(p.x, p.y, toolR, p.z) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return nil
	}
	return pts[first : last+1]
}

type roughOffset struct {
	dx, dy float64
}

func buildRoughOffsets(toolR, pxStep float64) []roughOffset {
	if toolR <= 0.1 {
		return nil
	}
	step := math.Max(0.25, math.Min(pxStep*0.5, toolR/3.0))
	if step < 0.25 {
		step = 0.25
	}
	n := int(math.Ceil(toolR / step))
	offsets := make([]roughOffset, 0, (2*n+1)*(2*n+1))
	rSq := toolR*toolR + 1e-6
	for iy := -n; iy <= n; iy++ {
		dy := float64(iy) * step
		for ix := -n; ix <= n; ix++ {
			dx := float64(ix) * step
			if dx*dx+dy*dy <= rSq {
				offsets = append(offsets, roughOffset{dx: dx, dy: dy})
			}
		}
	}
	return offsets
}

func sampleRoughMaxZ(hm *HeightMap, x, y, toolR float64, offsets []roughOffset, maxDepthMM float64) float64 {
	// Treat outside the image bounds as uncut Z=0 stock so the cutter never overcuts past the image edge.
	if x-toolR < -1e-6 || x+toolR > hm.WidthMM+1e-6 || y-toolR < -1e-6 || y+toolR > hm.HeightMM+1e-6 {
		return 0
	}
	maxZ := (hm.SampleNormalized(x, y) - 1.0) * maxDepthMM
	for _, off := range offsets {
		if z := (hm.SampleNormalized(x+off.dx, y+off.dy) - 1.0) * maxDepthMM; z > maxZ {
			maxZ = z
		}
	}
	return maxZ
}

type ballNoseOffset struct {
	dx, dy, sphereDrop float64
}

func buildBallNoseOffsets(toolR float64) []ballNoseOffset {
	if toolR <= 0.1 {
		return nil
	}
	offsets := make([]ballNoseOffset, 0, 16)
	for _, rFrac := range []float64{0.5, 1.0} {
		r := toolR * rFrac
		sphereDrop := toolR - math.Sqrt(math.Max(0, toolR*toolR-r*r))
		for k := 0; k < 8; k++ {
			ang := float64(k) * math.Pi / 4.0
			offsets = append(offsets, ballNoseOffset{
				dx:         r * math.Cos(ang),
				dy:         r * math.Sin(ang),
				sphereDrop: sphereDrop,
			})
		}
	}
	return offsets
}

func emitFinishPass(ctx context.Context, b *strings.Builder, hm *HeightMap, cfg JobConfig, stock *restStockGrid) error {
	t := cfg.FinishTool
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	stepX := math.Max(0.25, t.StepoverMM)
	toolR := t.DiameterMM * 0.5
	offsets := buildBallNoseOffsets(toolR)

	hasRoughing := len(cfg.RoughTools) > 0 || cfg.RoughTool != nil
	var passDepths []float64
	if t.StepdownMM > 0 && t.StepdownMM < cfg.MaxDepthMM-1e-6 {
		for d := t.StepdownMM; d < cfg.MaxDepthMM-1e-6; d += t.StepdownMM {
			passDepths = append(passDepths, d)
		}
	}
	passDepths = append(passDepths, cfg.MaxDepthMM)

	var yVals []float64
	for y := 0.0; y <= hm.HeightMM+1e-6; y += t.StepoverMM {
		yVals = append(yVals, math.Min(y, hm.HeightMM))
	}
	stepsX := int(math.Ceil(hm.WidthMM/stepX)) + 1

	for passIdx, maxPassD := range passDepths {
		if err := ctx.Err(); err != nil {
			return err
		}
		isFinalPass := passIdx == len(passDepths)-1
		rowsPruned := make([][]point3D, len(yVals))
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
			go func(start, end int) {
				defer wg.Done()
				rowPts := make([]point3D, 0, stepsX)
				for rowIdx := start; rowIdx < end; rowIdx++ {
					if ctx.Err() != nil {
						return
					}
					yy := yVals[rowIdx]
					dir := 1
					if rowIdx%2 == 1 {
						dir = -1
					}
					rowPts = rowPts[:0]
					hasUnroughed := !hasRoughing || isFinalPass
					for i := 0; i < stepsX; i++ {
						xx := math.Min(float64(i)*stepX, hm.WidthMM)
						if dir < 0 {
							xx = hm.WidthMM - xx
						}
						z := math.Max(sampleBallNoseZFast(hm, xx, yy, offsets, cfg.MaxDepthMM), -maxPassD)
						if hasRoughing && !isFinalPass && stock != nil {
							if stock.needsCut(xx, yy, toolR, z) {
								hasUnroughed = true
							}
						}
						rowPts = append(rowPts, point3D{x: xx, y: yy, z: z})
					}
					if !hasUnroughed {
						continue
					}
					if hasRoughing && !isFinalPass && stock != nil {
						rowsPruned[rowIdx] = pruneCollinearZ(trimRoughRow(rowPts, stock, toolR), 0.02)
					} else {
						rowsPruned[rowIdx] = pruneCollinearZ(trimFlatZeroMargins(rowPts), 0.01)
					}
				}
			}(startRow, endRow)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}

		started := false
		prevRowIdx := -1
		lastX := 0.0
		maxXJump := math.Max(stepX, t.StepoverMM) * 2.5
		for rowIdx, pruned := range rowsPruned {
			if len(pruned) == 0 {
				continue
			}
			if !started || rowIdx-prevRowIdx > 1 || math.Abs(pruned[0].x-lastX) > maxXJump {
				fmt.Fprintf(b, "G0 Z%.3f\n", cfg.SafeZ)
				fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", pruned[0].x+cfg.OffsetXMM, pruned[0].y+cfg.OffsetYMM)
				fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", pruned[0].z, t.PlungeMMMin)
				started = true
			} else {
				fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pruned[0].x+cfg.OffsetXMM, pruned[0].y+cfg.OffsetYMM, pruned[0].z, t.FeedMMMin)
			}
			for _, pt := range pruned[1:] {
				fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", pt.x+cfg.OffsetXMM, pt.y+cfg.OffsetYMM, pt.z, t.FeedMMMin)
			}
			if hasRoughing && !isFinalPass && stock != nil {
				yy := yVals[rowIdx]
				for i := 0; i < len(pruned); i++ {
					if i == 0 {
						stock.carve(pruned[i].x, yy, toolR, pruned[i].z)
						continue
					}
					ax, az := pruned[i-1].x, pruned[i-1].z
					bx, bz := pruned[i].x, pruned[i].z
					steps := int(math.Ceil(math.Abs(bx-ax) / math.Max(0.5, stock.res)))
					if steps < 1 {
						steps = 1
					}
					for s := 1; s <= steps; s++ {
						u := float64(s) / float64(steps)
						stock.carve(ax+(bx-ax)*u, yy, toolR, az+(bz-az)*u)
					}
				}
			}
			prevRowIdx = rowIdx
			lastX = pruned[len(pruned)-1].x
		}
	}
	return nil
}

// trimFlatZeroMargins drops untouched Z=0 border spans while preserving 1 entry/exit boundary point.
func trimFlatZeroMargins(pts []point3D) []point3D {
	const eps = -0.001
	first := -1
	last := -1
	for i, p := range pts {
		if p.z < eps {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return nil
	}
	if first > 0 {
		first--
	}
	if last+1 < len(pts) {
		last++
	}
	return pts[first : last+1]
}

// sampleBallNoseZFast computes the highest Z the ball-nose tip can reach at (x, y)
// without gouging neighboring relief points using precomputed perimeter offsets.
func sampleBallNoseZFast(hm *HeightMap, x, y float64, offsets []ballNoseOffset, maxDepth float64) float64 {
	bestZ := (hm.SampleNormalized(x, y) - 1.0) * maxDepth
	for _, off := range offsets {
		sx := x + off.dx
		sy := y + off.dy
		if sx < 0 || sx > hm.WidthMM || sy < 0 || sy > hm.HeightMM {
			continue
		}
		surfZ := (hm.SampleNormalized(sx, sy) - 1.0) * maxDepth
		tipZ := surfZ - off.sphereDrop
		if tipZ > bestZ {
			bestZ = tipZ
		}
	}
	return math.Max(-maxDepth, math.Min(0, bestZ))
}

func pruneCollinearZ(pts []point3D, tol float64) []point3D {
	if len(pts) <= 2 {
		return pts
	}
	out := []point3D{pts[0]}
	for i := 1; i+1 < len(pts); i++ {
		prev := out[len(out)-1]
		cur := pts[i]
		next := pts[i+1]
		dx := next.x - prev.x
		if math.Abs(dx) < 1e-6 {
			out = append(out, cur)
			continue
		}
		t := (cur.x - prev.x) / dx
		interpZ := prev.z + (next.z-prev.z)*t
		if math.Abs(cur.z-interpZ) > tol {
			out = append(out, cur)
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}
