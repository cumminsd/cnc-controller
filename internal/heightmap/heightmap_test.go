package heightmap_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/heightmap"
)

func TestGridBilinearInterpolation(t *testing.T) {
	g, err := heightmap.NewGrid(0, 100, 0, 100, 2, 2)
	if err != nil {
		t.Fatalf("NewGrid error: %v", err)
	}
	// Z(0,0)=0, Z(100,0)=1, Z(0,100)=2, Z(100,100)=3
	g.Set(0, 0, 0.0)
	g.Set(1, 0, 1.0)
	g.Set(0, 1, 2.0)
	g.Set(1, 1, 3.0)

	if z := g.InterpolateZ(50, 50); math.Abs(z-1.5) > 1e-6 {
		t.Fatalf("InterpolateZ(50,50) = %.6f, want 1.5", z)
	}
	if z := g.InterpolateZ(25, 0); math.Abs(z-0.25) > 1e-6 {
		t.Fatalf("InterpolateZ(25,0) = %.6f, want 0.25", z)
	}
	// Clamped outside bounds
	if z := g.InterpolateZ(-10, 150); math.Abs(z-2.0) > 1e-6 {
		t.Fatalf("InterpolateZ(-10,150) = %.6f, want 2.0", z)
	}
}

func TestXYZRoundTrip(t *testing.T) {
	g, err := heightmap.NewGrid(10, 30, 20, 60, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			g.Set(c, r, float64(r*3+c)*0.1)
		}
	}
	raw := g.FormatXYZ()
	parsed, err := heightmap.ParseXYZ(raw)
	if err != nil {
		t.Fatalf("ParseXYZ error: %v", err)
	}
	if parsed.Cols != 3 || parsed.Rows != 3 {
		t.Fatalf("got %dx%d, want 3x3", parsed.Cols, parsed.Rows)
	}
	if math.Abs(parsed.InterpolateZ(20, 40)-0.4) > 1e-4 {
		t.Fatalf("center Z = %.4f, want 0.4", parsed.InterpolateZ(20, 40))
	}
}

func TestApplyToGCodeSplitsAndOffsets(t *testing.T) {
	g, err := heightmap.NewGrid(0, 100, 0, 100, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Linear ramp along X: Z=0 at X=0, Z=2 at X=100
	g.Set(0, 0, 0.0)
	g.Set(1, 0, 2.0)
	g.Set(0, 1, 0.0)
	g.Set(1, 1, 2.0)

	nc := "G21 G90\nG0 Z5.000\nG0 X0.000 Y0.000\nG1 Z-1.000 F200\nG1 X100.000 Y0.000 F800\nG0 Z5.000\nM30\n"
	leveled, err := heightmap.ApplyToGCode(nc, g, 25.0)
	if err != nil {
		t.Fatalf("ApplyToGCode error: %v", err)
	}
	// Expect 100mm move split into 4 segments of 25mm (X25, X50, X75, X100)
	// with Z = -1 + 0.5 = -0.5, -1 + 1.0 = 0.0, -1 + 1.5 = 0.5, -1 + 2.0 = 1.0
	for _, want := range []string{
		"G0 Z5.000", // G0 rapid must NOT be offset
		"X25.000 Y0.000 Z-0.500",
		"X50.000 Y0.000 Z0.000",
		"X75.000 Y0.000 Z0.500",
		"X100.000 Y0.000 Z1.000",
	} {
		if !strings.Contains(leveled, want) {
			t.Fatalf("missing %q in leveled G-code:\n%s", want, leveled)
		}
	}
}
