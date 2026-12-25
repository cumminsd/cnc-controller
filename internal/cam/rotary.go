package cam

import (
	"fmt"
	"math"
	"strings"
)

// RotarySurfacingConfig configures 4th-axis (A) cylindrical surfacing using G93 inverse-time feed.
type RotarySurfacingConfig struct {
	LengthXMM    float64 `json:"lengthXMm"`
	StartDiamMM  float64 `json:"startDiamMm"`
	TargetDiamMM float64 `json:"targetDiamMm"`
	StepdownMM   float64 `json:"stepdownMm"`
	StepoverMM   float64 `json:"stepoverMm"`
	ToolDiamMM   float64 `json:"toolDiamMm"`
	FeedMMPerMin float64 `json:"feedMmPerMin"`
	SpindleRPM   float64 `json:"spindleRpm"`
	SafeZ        float64 `json:"safeZ"`
}

// GenerateRotarySurfacing generates a G93 inverse-time helical/indexed rotary surfacing program
// with Z=0 at the rotary centerline.
func GenerateRotarySurfacing(cfg RotarySurfacingConfig) (string, error) {
	if cfg.LengthXMM <= 0 || cfg.StartDiamMM <= 0 || cfg.TargetDiamMM <= 0 {
		return "", fmt.Errorf("lengthXMm, startDiamMm, and targetDiamMm must be positive")
	}
	if cfg.TargetDiamMM > cfg.StartDiamMM {
		return "", fmt.Errorf("targetDiamMm must be <= startDiamMm")
	}
	if cfg.StepdownMM <= 0 {
		cfg.StepdownMM = 1.0
	}
	if cfg.StepoverMM <= 0 {
		cfg.StepoverMM = math.Max(1.0, cfg.ToolDiamMM*0.5)
	}
	if cfg.FeedMMPerMin <= 0 {
		cfg.FeedMMPerMin = 800
	}
	startR := cfg.StartDiamMM * 0.5
	targetR := cfg.TargetDiamMM * 0.5
	safeZ := cfg.SafeZ
	if safeZ <= startR {
		safeZ = startR + 10.0
	}

	var b strings.Builder
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", safeZ)
	if cfg.SpindleRPM > 0 {
		fmt.Fprintf(&b, "S%.0f M3\n", cfg.SpindleRPM)
	}
	b.WriteString("G0 X0.000 Y0.000 A0.000\n")

	for r := startR - cfg.StepdownMM; r >= targetR-1e-6; {
		curR := math.Max(r, targetR)
		circ := math.Max(1.0, 2.0*math.Pi*curR)
		// G93 F = feedrate / path_length_mm (1/min)
		invFeed := cfg.FeedMMPerMin / circ

		fmt.Fprintf(&b, "G94 G0 Z%.3f\n", safeZ)
		fmt.Fprintf(&b, "G0 X0.000 Y0.000 A0.000\n")
		fmt.Fprintf(&b, "G1 Z%.3f F%.1f\n", curR, math.Max(100, cfg.FeedMMPerMin*0.3))
		b.WriteString("G93\n")

		aAccum := 0.0
		for x := 0.0; x <= cfg.LengthXMM+1e-6; x += cfg.StepoverMM {
			xx := math.Min(x, cfg.LengthXMM)
			aAccum += 360.0
			fmt.Fprintf(&b, "G1 X%.3f A%.3f F%.3f\n", xx, aAccum, invFeed)
		}
		b.WriteString("G94\n")
		if curR <= targetR+1e-6 {
			break
		}
		r -= cfg.StepdownMM
	}

	fmt.Fprintf(&b, "G94 G0 Z%.3f\n", safeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}
