package gcode_test

import (
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
)

func TestBuildRecoveryHeaderRestoresModalStateAndSafeZ(t *testing.T) {
	src := `G20 G90 G17
G55
S14000 M3
M8
G0 X1.0 Y2.0 Z0.5
G1 Z-0.1 F12.0
G1 X3.0 Y4.0 F24.0
G1 X5.0 Y6.0
`
	// Resume at line 8 ("G1 X5.0 Y6.0")
	plan, err := gcode.BuildRecoveryHeader(strings.NewReader(src), 8, 15.0)
	if err != nil {
		t.Fatalf("BuildRecoveryHeader() error = %v", err)
	}

	joined := strings.Join(plan.Preamble, "\n")
	if !strings.Contains(joined, "G21") {
		t.Fatalf("expected canonical G21 mm preamble, got:\n%s", joined)
	}
	if !strings.Contains(joined, "G55") {
		t.Fatalf("expected G55 WCS restoration, got:\n%s", joined)
	}
	if !strings.Contains(joined, "G0 Z15.000") {
		t.Fatalf("expected safe Z retract before XY rapid, got:\n%s", joined)
	}
	// Last XY before line 8 was X=3in (76.2mm), Y=4in (101.6mm).
	if !strings.Contains(joined, "G0 X76.200 Y101.600") {
		t.Fatalf("expected rapid to last XY (76.200, 101.600), got:\n%s", joined)
	}
	if !strings.Contains(joined, "M3 S14000") || !strings.Contains(joined, "M8") {
		t.Fatalf("expected spindle M3 S14000 and coolant M8, got:\n%s", joined)
	}
	if len(plan.RemainingLines) != 1 || strings.TrimSpace(plan.RemainingLines[0]) != "G1 X5.0 Y6.0" {
		t.Fatalf("unexpected RemainingLines: %+v", plan.RemainingLines)
	}
}

func TestBuildRecoveryHeaderRejectsInvalidTargetLine(t *testing.T) {
	if _, err := gcode.BuildRecoveryHeader(strings.NewReader("G0 X0\n"), 5, 10); err == nil {
		t.Fatal("expected error when targetLine exceeds file length")
	}
	if _, err := gcode.BuildRecoveryHeader(strings.NewReader("G0 X0\n"), 0, 10); err == nil {
		t.Fatal("expected error when targetLine < 1")
	}
}
