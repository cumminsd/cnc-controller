package raster

import (
	"fmt"
	"math"
	"strings"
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
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)

	if cfg.RoughTool != nil {
		if cfg.RoughTool.DiameterMM <= 0 || cfg.RoughTool.StepdownMM <= 0 || cfg.RoughTool.StepoverMM <= 0 {
			return "", fmt.Errorf("roughTool diameterMm, stepdownMm, and stepoverMm must be positive")
		}
		emitRoughPass(&b, hm, cfg)
	}

	emitFinishPass(&b, hm, cfg)

	fmt.Fprintf(&b, "G0 Z%.3f\n", cfg.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

func emitRoughPass(b *strings.Builder, hm *HeightMap, cfg JobConfig) {
	t := cfg.RoughTool
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	skin := math.Max(0, cfg.SkinAllowanceMM)
	sampleStepX := math.Max(0.5, t.StepoverMM*0.5)

	for d := t.StepdownMM; d <= cfg.MaxDepthMM+1e-6; d += t.StepdownMM {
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
}

func emitFinishPass(b *strings.Builder, hm *HeightMap, cfg JobConfig) {
	t := cfg.FinishTool
	fmt.Fprintf(b, "T%d M6\n", t.Number)
	if t.SpindleRPM > 0 {
		fmt.Fprintf(b, "S%.0f M3\n", t.SpindleRPM)
	}

	stepX := math.Max(0.25, t.StepoverMM)
	toolR := t.DiameterMM * 0.5

	var passDepths []float64
	if cfg.RoughTool == nil && t.StepdownMM > 0 && t.StepdownMM < cfg.MaxDepthMM-1e-6 {
		for d := t.StepdownMM; d < cfg.MaxDepthMM-1e-6; d += t.StepdownMM {
			passDepths = append(passDepths, d)
		}
	}
	passDepths = append(passDepths, cfg.MaxDepthMM)

	for _, maxPassD := range passDepths {
		dir := 1
		started := false
		for y := 0.0; y <= hm.HeightMM+1e-6; y += t.StepoverMM {
			yy := math.Min(y, hm.HeightMM)
			var rowPts []point3D

			stepsX := int(math.Ceil(hm.WidthMM/stepX)) + 1
			for i := 0; i < stepsX; i++ {
				xx := math.Min(float64(i)*stepX, hm.WidthMM)
				if dir < 0 {
					xx = hm.WidthMM - xx
				}
				z := math.Max(sampleBallNoseZ(hm, xx, yy, toolR, cfg.MaxDepthMM), -maxPassD)
				rowPts = append(rowPts, point3D{x: xx, y: yy, z: z})
			}

			pruned := pruneCollinearZ(rowPts, 0.01)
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
			dir = -dir
		}
	}
}

// sampleBallNoseZ computes the highest Z the ball-nose tip can reach at (x, y)
// without gouging neighboring relief points within toolR.
func sampleBallNoseZ(hm *HeightMap, x, y, toolR, maxDepth float64) float64 {
	bestZ := (hm.SampleNormalized(x, y) - 1.0) * maxDepth
	if toolR <= 0.1 {
		return bestZ
	}
	// Sample 8 perimeter points at 0.5*toolR and 1.0*toolR to prevent side-wall gouging.
	for _, rFrac := range []float64{0.5, 1.0} {
		r := toolR * rFrac
		sphereDrop := toolR - math.Sqrt(math.Max(0, toolR*toolR-r*r))
		for k := 0; k < 8; k++ {
			ang := float64(k) * math.Pi / 4.0
			sx := x + r*math.Cos(ang)
			sy := y + r*math.Sin(ang)
			if sx < 0 || sx > hm.WidthMM || sy < 0 || sy > hm.HeightMM {
				continue
			}
			surfZ := (hm.SampleNormalized(sx, sy) - 1.0) * maxDepth
			tipZ := surfZ - sphereDrop
			if tipZ > bestZ {
				bestZ = tipZ
			}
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
