package gcode

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

// RecoveryPlan contains a safe modal-restoration preamble and remaining lines from targetLine.
type RecoveryPlan struct {
	TargetLine     int      `json:"targetLine"`
	Preamble       []string `json:"preamble"`
	RemainingLines []string `json:"remainingLines"`
}

// BuildRecoveryHeader scans src up to targetLine-1 to reconstruct modal state,
// retracts Z to safeZ before moving to the last known XY, and returns the resume plan.
func BuildRecoveryHeader(src io.Reader, targetLine int, safeZ float64) (RecoveryPlan, error) {
	if targetLine < 1 {
		return RecoveryPlan{}, fmt.Errorf("targetLine must be >= 1, got %d", targetLine)
	}
	if math.IsNaN(safeZ) || math.IsInf(safeZ, 0) {
		return RecoveryPlan{}, fmt.Errorf("safeZ must be finite, got %v", safeZ)
	}

	var allLines []string
	scanner := bufio.NewScanner(src)
	for scanner.Scan() {
		allLines = append(allLines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return RecoveryPlan{}, fmt.Errorf("read gcode: %w", err)
	}
	if targetLine > len(allLines) {
		return RecoveryPlan{}, fmt.Errorf("targetLine %d exceeds total lines %d", targetLine, len(allLines))
	}

	state := modalState{
		motion:    SegRapid,
		plane:     PlaneXY,
		unitScale: 1.0,
		absolute:  true,
	}
	wcs := "G54"
	spindleCmd := "" // "", "M3", "M4"
	coolantCmd := "" // "", "M7", "M8"

	for idx := 0; idx < targetLine-1; idx++ {
		raw := allLines[idx]
		cleaned, err := stripComments(raw)
		if err != nil {
			return RecoveryPlan{}, fmt.Errorf("line %d: %w", idx+1, err)
		}
		if cleaned == "" || cleaned == "%" {
			continue
		}
		words, err := tokenizeWords(cleaned)
		if err != nil {
			return RecoveryPlan{}, fmt.Errorf("line %d: %w", idx+1, err)
		}
		for _, w := range words {
			switch w.letter {
			case 'G':
				code := int(math.Round(w.value))
				if code >= 54 && code <= 59 {
					wcs = fmt.Sprintf("G%d", code)
				}
			case 'M':
				code := int(math.Round(w.value))
				switch code {
				case 3:
					spindleCmd = "M3"
				case 4:
					spindleCmd = "M4"
				case 5:
					spindleCmd = ""
				case 7:
					coolantCmd = "M7"
				case 8:
					coolantCmd = "M8"
				case 9:
					coolantCmd = ""
				}
			}
		}
		if _, err := applyLine(&state, idx+1, raw, words); err != nil {
			return RecoveryPlan{}, fmt.Errorf("line %d: %w", idx+1, err)
		}
	}

	preamble := []string{
		fmt.Sprintf("G21 G90 %s %s", state.plane, wcs),
		fmt.Sprintf("G0 Z%.3f", safeZ),
		fmt.Sprintf("G0 X%.3f Y%.3f", state.pos.X, state.pos.Y),
	}
	if spindleCmd != "" {
		preamble = append(preamble, fmt.Sprintf("%s S%.0f", spindleCmd, state.spindleRPM))
	}
	if coolantCmd != "" {
		preamble = append(preamble, coolantCmd)
	}
	if state.feedMMMin > 0 {
		preamble = append(preamble, fmt.Sprintf("F%.3f", state.feedMMMin))
	}
	if state.unitScale == mmPerInch {
		preamble = append(preamble, "G20")
	}
	if !state.absolute {
		preamble = append(preamble, "G91")
	}
	_ = machine.Axes{}

	var remaining []string
	for _, l := range allLines[targetLine-1:] {
		if strings.TrimSpace(l) != "" {
			remaining = append(remaining, l)
		}
	}

	return RecoveryPlan{
		TargetLine:     targetLine,
		Preamble:       preamble,
		RemainingLines: remaining,
	}, nil
}
