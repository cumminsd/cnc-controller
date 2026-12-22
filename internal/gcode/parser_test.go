package gcode_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestParseBasicModesUnitsAndRotary(t *testing.T) {
	src := `
%
(Header comment)
N10 G20 G90 G17 ; inches, absolute, XY plane
N20 G0 X1.0 Y0.0 Z0.5 A90.0
N30 T2 M6
N40 S12000 M3
N50 G1 Z-0.25 F10.0
N60 G91
N70 X1.0 Y1.0 ; modal G1 incremental
%
`
	prog, err := gcode.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}

	if len(prog.Segments) < 4 {
		t.Fatalf("expected at least 4 segments, got %d", len(prog.Segments))
	}

	// Segment 0: G0 X1in Y0 Z0.5in A90 -> mm (25.4, 0, 12.7, A=90)
	s0 := prog.Segments[0]
	if s0.Type != gcode.SegRapid {
		t.Fatalf("seg[0].Type = %v, want SegRapid", s0.Type)
	}
	want0 := machine.Axes{X: 25.4, Y: 0, Z: 12.7, A: 90}
	if !s0.End.EqualApprox(want0, 1e-6) {
		t.Fatalf("seg[0].End = %+v, want %+v", s0.End, want0)
	}

	// Segment 1: T2 M6
	s1 := prog.Segments[1]
	if s1.Type != gcode.SegToolChange || s1.ToolNumber != 2 {
		t.Fatalf("seg[1] = %+v, want SegToolChange T2", s1)
	}

	// Segment 3: modal G1 incremental X1in Y1in -> (50.8, 25.4, -6.35)
	last := prog.Segments[len(prog.Segments)-1]
	if last.Type != gcode.SegLinear {
		t.Fatalf("last.Type = %v, want SegLinear", last.Type)
	}
	wantLast := machine.Axes{X: 50.8, Y: 25.4, Z: -6.35, A: 90}
	if !last.End.EqualApprox(wantLast, 1e-6) {
		t.Fatalf("last.End = %+v, want %+v", last.End, wantLast)
	}
	if math.Abs(last.FeedMMPerMin-254.0) > 1e-6 {
		t.Fatalf("last.FeedMMPerMin = %v, want 254.0", last.FeedMMPerMin)
	}
}

func TestParseArcsAndEdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		wantLenMM  float64
		wantErr    bool
		wantType   gcode.SegmentType
	}{
		{
			name:      "full circle CW with I J",
			src:       "G21 G90 G17\nG0 X0 Y0\nG2 X0 Y0 I10 J0 F600",
			wantLenMM: 2 * math.Pi * 10,
			wantType:  gcode.SegArcCW,
		},
		{
			name:      "helical arc CCW",
			src:       "G21 G90 G17\nG0 X0 Y0 Z0\nG3 X10 Y0 Z-5 I5 J0 F500",
			wantLenMM: math.Sqrt(math.Pow(math.Pi*5, 2) + 25),
			wantType:  gcode.SegArcCCW,
		},
		{
			name:      "R-mode minor 180 deg arc",
			src:       "G21 G90 G17\nG0 X0 Y0\nG2 X10 Y0 R5 F500",
			wantLenMM: math.Pi * 5,
			wantType:  gcode.SegArcCW,
		},
		{
			name:      "R-mode major >180 deg arc with negative R",
			src:       "G21 G90 G17\nG0 X0 Y0\nG2 X0 Y10 R-10 F500",
			wantLenMM: 1.5 * math.Pi * 10, // chord=10*sqrt(2)? Wait: from (0,0) to (0,10) with R=10: chord=10, halfChord=5, sin(theta/2)=0.5 -> theta=60 deg minor, 300 deg major!
			wantType:  gcode.SegArcCW,
		},
		{
			name:      "G18 ZX plane arc",
			src:       "G21 G90 G18\nG0 X0 Y0 Z0\nG2 X10 Z0 I5 K0 F400",
			wantLenMM: math.Pi * 5,
			wantType:  gcode.SegArcCW,
		},
		{
			name:    "IJK radius mismatch fails",
			src:     "G21 G90 G17\nG0 X0 Y0\nG2 X10 Y0 I1 J0 F500",
			wantErr: true,
		},
		{
			name:    "R smaller than half chord fails",
			src:     "G21 G90 G17\nG0 X0 Y0\nG2 X10 Y0 R4 F500",
			wantErr: true,
		},
		{
			name:    "full circle in R mode fails per GRBL spec",
			src:     "G21 G90 G17\nG0 X0 Y0\nG2 X0 Y0 R5 F500",
			wantErr: true,
		},
		{
			name:    "both IJK and R on same line fails",
			src:     "G21 G90 G17\nG0 X0 Y0\nG2 X10 Y0 I5 J0 R5 F500",
			wantErr: true,
		},
	}

	// Fix expected length for 300-deg major arc: (5/3)*pi*10
	tests[3].wantLenMM = (5.0 / 3.0) * math.Pi * 10.0

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := gcode.Parse(strings.NewReader(tc.src))
			if (err != nil) != tc.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			last := prog.Segments[len(prog.Segments)-1]
			if last.Type != tc.wantType {
				t.Fatalf("arc Type = %v, want %v", last.Type, tc.wantType)
			}
			if math.Abs(last.LengthMM-tc.wantLenMM) > 1e-3 {
				t.Fatalf("arc LengthMM = %v, want %v", last.LengthMM, tc.wantLenMM)
			}
		})
	}
}

func TestParseMalformedInput(t *testing.T) {
	badInputs := []string{
		"G0 X10 (unclosed comment",
		"G0 Xabc",
		"G",
		"G0 X10 Y",
	}
	for _, src := range badInputs {
		if _, err := gcode.Parse(strings.NewReader(src)); err == nil {
			t.Fatalf("expected error for malformed input %q", src)
		}
	}
}

func TestCheckBoundsCatchesBulgingArc(t *testing.T) {
	// Endpoints (10,10) and (10,20) are inside X=[0,15], but a CW arc with center (10,15)
	// or CCW arc? From (10,10) to (10,20) with center (10,15), I=0 J=5:
	// CW (G2) sweeps through X=5 (left side), CCW (G3) sweeps through X=15 (right side).
	// With R=-5? Or center (10,15) radius 5 -> X=15; let's use radius 10:
	// Start (10,0), End (10,20), Center (10,10) -> CCW (G3) sweeps through X=20!
	src := "G21 G90 G17\nG0 X10 Y0\nG3 X10 Y20 I0 J10 F500"
	prog, err := gcode.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	limits := machine.Limits{
		Enabled: true,
		Min:     machine.Axes{X: 0, Y: 0, Z: -50},
		Max:     machine.Axes{X: 15, Y: 25, Z: 0},
	}

	if err := gcode.CheckBounds(prog, limits, machine.Axes{}); err == nil {
		t.Fatal("expected CheckBounds to catch arc bulging to X=20 beyond Max.X=15")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("G21 G90\nG0 X0 Y0 Z5\nG1 Z-1 F300\nG2 X10 Y0 I5 J0 F600")
	f.Add("G20 G91\nG3 X1 Y1 R1 F20")
	f.Add("(comment) ; another\nM3 S10000\nG1 X5.5")

	f.Fuzz(func(t *testing.T, src string) {
		prog, err := gcode.Parse(strings.NewReader(src))
		if err != nil {
			return
		}
		for _, seg := range prog.Segments {
			if !seg.Start.IsFinite() || !seg.End.IsFinite() {
				t.Fatalf("non-finite segment endpoint: %+v", seg)
			}
			if math.IsNaN(seg.LengthMM) || math.IsInf(seg.LengthMM, 0) {
				t.Fatalf("non-finite LengthMM: %+v", seg)
			}
		}
	})
}
