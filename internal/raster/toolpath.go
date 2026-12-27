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
	Number      int     `json:"number"`
	DiameterMM  float64 `json:"diameterMm"`
	StepdownMM  float64 `json:"stepdownMm"`
	StepoverMM  float64 `json:"stepoverMm"`
	FeedMMMin   float64 `json:"feedMmPerMin"`
	PlungeMMMin float64 `json:"plungeMmPerMin"`
	SpindleRPM  float64 `json:"spindleRpm"`
}

// JobConfig configures 3D relief roughing and finishing passes.
type JobConfig struct {
	SafeZ           float64     `json:"safeZ"`
	MaxDepthMM      float64     `json:"maxDepthMm"`
	SkinAllowanceMM float64     `json:"skinAllowanceMm"`
	RoughTool       *ToolConfig `json:"roughTool,omitempty"`
	FinishTool      ToolConfig  `json:"finishTool"`
	OffsetXMM       float64     `json:"offsetXMm,omitempty"`
	OffsetYMM       float64     `json:"offsetYMm,omitempty"`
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

	if cfg.RoughTool != nil {
		if cfg.RoughTool.DiameterMM <= 0 || cfg.RoughTool.StepdownMM <= 0 || cfg.RoughTool.StepoverMM <= 0 {
			return "", fmt.Errorf("roughTool diameterMm, stepdownMm, and stepoverMm must be positive")
		}
		if err := emitRoughPass(ctx, &b, hm, cfg); err != nil {
			return "", err
		}
	}

	if err := emitFinishPass(ctx, &b, hm, cfg); err != nil {
		return "", err
	}

	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

func emitRoughPass(ctx context.Context, b *strings.Builder, hm *HeightMap, cfg JobConfig) error {
	t := cfg.RoughTool
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	skin := math.Max(0, cfg.SkinAllowanceMM)
	sampleStepX := math.Max(0.5, t.StepoverMM*0.5)

	for d := t.StepdownMM; d <= cfg.MaxDepthMM+1e-6; d += t.StepdownMM {
		if err := ctx.Err(); err != nil {
			return err
		}
		layerZ := -math.Min(d, cfg.MaxDepthMM)
		dir := 1
		for y := 0.0; y <= hm.HeightMM+1e-6; y += t.StepoverMM {
			yy := math.Min(y, hm.HeightMM)
			cutting := false
			for i := 0; ; i++ {
				x := float64(i) * sampleStepX
				if x > hm.WidthMM+1e-6 {
					break
				}
				xx := math.Min(x, hm.WidthMM)
				if dir < 0 {
					xx = hm.WidthMM - xx
				}
				surfaceZ := (hm.SampleNormalized(xx, yy) - 1.0) * cfg.MaxDepthMM
				safeTargetZ := math.Min(0, surfaceZ+skin)
				if safeTargetZ < layerZ-0.05 {
					if !cutting {
						fmt.Fprintf(b, "G0 Z%.3f\n", cfg.SafeZ)
						fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", xx+cfg.OffsetXMM, yy+cfg.OffsetYMM)
						fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", layerZ, t.PlungeMMMin)
						cutting = true
					} else {
						fmt.Fprintf(b, "G1 X%.3f Y%.3f F%.1f\n", xx+cfg.OffsetXMM, yy+cfg.OffsetYMM, t.FeedMMMin)
					}
				} else if cutting {
					fmt.Fprintf(b, "G0 Z%.3f\n", cfg.SafeZ)
					cutting = false
				}
			}
			if cutting {
				fmt.Fprintf(b, "G0 Z%.3f\n", cfg.SafeZ)
			}
			dir = -dir
		}
	}
	return nil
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

func emitFinishPass(ctx context.Context, b *strings.Builder, hm *HeightMap, cfg JobConfig) error {
	t := cfg.FinishTool
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	stepX := math.Max(0.25, t.StepoverMM)
	toolR := t.DiameterMM * 0.5
	offsets := buildBallNoseOffsets(toolR)

	var passDepths []float64
	if cfg.RoughTool == nil && t.StepdownMM > 0 && t.StepdownMM < cfg.MaxDepthMM-1e-6 {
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

	for _, maxPassD := range passDepths {
		if err := ctx.Err(); err != nil {
			return err
		}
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
					for i := 0; i < stepsX; i++ {
						xx := math.Min(float64(i)*stepX, hm.WidthMM)
						if dir < 0 {
							xx = hm.WidthMM - xx
						}
						z := math.Max(sampleBallNoseZFast(hm, xx, yy, offsets, cfg.MaxDepthMM), -maxPassD)
						rowPts = append(rowPts, point3D{x: xx, y: yy, z: z})
					}
					rowsPruned[rowIdx] = pruneCollinearZ(rowPts, 0.01)
				}
			}(startRow, endRow)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}

		started := false
		for _, pruned := range rowsPruned {
			if len(pruned) == 0 {
				continue
			}
			if !started {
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
		}
	}
	return nil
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
