package sim_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/sim"
)

func TestSimulateCarvesSlotAndDetectsGouge(t *testing.T) {
	// Stock: 40x40x10mm, top at Z=0, bottom at Z=-10mm.
	stock := sim.Stock{
		WidthX:       40,
		DepthY:       40,
		HeightZ:      10,
		ResolutionMM: 1.0,
	}

	src := `
G21 G90
G0 X5 Y20 Z5
G1 Z-3 F200
G1 X35 F600
G0 Z5
`
	prog, err := gcode.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	res, err := sim.Simulate(prog, stock, 3.0) // 6mm diameter flat endmill (radius=3mm)
	if err != nil {
		t.Fatalf("Simulate() error = %v", err)
	}

	if len(res.Toolpaths) != 4 {
		t.Fatalf("expected 4 toolpath polylines, got %d", len(res.Toolpaths))
	}
	if len(res.GougeWarnings) != 0 {
		t.Fatalf("unexpected gouge warnings: %+v", res.GougeWarnings)
	}

	// Verify centerline (X=20, Y=20) was carved to Z=-3.0 (thickness remaining = 7.0mm).
	hCenter := res.HeightAt(20, 20)
	if math.Abs(hCenter-7.0) > 1e-3 {
		t.Fatalf("HeightAt(20,20) = %v, want 7.0", hCenter)
	}

	// Verify point 2mm off centerline (X=20, Y=22) is within 3mm tool radius -> carved to 7.0mm.
	hEdge := res.HeightAt(20, 22)
	if math.Abs(hEdge-7.0) > 1e-3 {
		t.Fatalf("HeightAt(20,22) = %v, want 7.0", hEdge)
	}

	// Verify point outside tool radius (X=20, Y=25) is untouched at 10.0mm.
	hOutside := res.HeightAt(20, 25)
	if math.Abs(hOutside-10.0) > 1e-3 {
		t.Fatalf("HeightAt(20,25) = %v, want 10.0", hOutside)
	}
}

func TestSimulateDetectsSpoilboardGougeAndInvalidConfig(t *testing.T) {
	if _, err := sim.Simulate(gcode.Program{}, sim.Stock{WidthX: 0, DepthY: 10, HeightZ: 10, ResolutionMM: 1}, 2); err == nil {
		t.Fatal("expected error for zero WidthX")
	}

	stock := sim.Stock{WidthX: 20, DepthY: 20, HeightZ: 5, ResolutionMM: 1.0}
	prog, err := gcode.Parse(strings.NewReader("G21 G90\nG0 X10 Y10 Z2\nG1 Z-6.5 F200\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	res, err := sim.Simulate(prog, stock, 1.5)
	if err != nil {
		t.Fatalf("Simulate: %v", err)
	}
	if len(res.GougeWarnings) == 0 {
		t.Fatal("expected spoilboard gouge warning when cutting Z=-6.5 on 5mm stock")
	}
	if h := res.HeightAt(10, 10); h != 0 {
		t.Fatalf("HeightAt(10,10) = %v, want clamped at 0", h)
	}
}

func TestSimulateBallAndVBitProfilesAndBreakageDetection(t *testing.T) {
	// Plunge 5mm deep with a 3.175mm ball bit (> 1x diameter) and move laterally -> breakage risk!
	nc := "G21 G90\nG0 X10 Y10 Z5\nG1 Z-5.0 F200\nG1 X30 Y10 F800\n"
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatal(err)
	}
	stock := sim.Stock{WidthX: 40, DepthY: 20, HeightZ: 10, ResolutionMM: 0.5}
	res, err := sim.SimulateWithTool(prog, stock, sim.ToolProfile{
		Type:          "ball",
		DiameterMM:    3.175,
		FluteLengthMM: 12,
	})
	if err != nil {
		t.Fatalf("SimulateWithTool(ball) error: %v", err)
	}
	if len(res.BreakageWarnings) == 0 {
		t.Fatal("expected breakage warning when moving laterally at 5.0mm depth with 3.175mm bit")
	}

	// Shallow 0.5mm pass with 1.5mm ball nose on a 1.0mm grid must NOT produce false breakage warnings.
	shallowProg, err := gcode.Parse(strings.NewReader("G21 G90\nG0 X2 Y2 Z5\nG1 Z-0.5 F200\nG1 X18 F800\nM30\n"))
	if err != nil {
		t.Fatal(err)
	}
	shallowRes, err := sim.SimulateWithTool(shallowProg, sim.Stock{WidthX: 20, DepthY: 10, HeightZ: 10, ResolutionMM: 1.0}, sim.ToolProfile{
		Type: "ball", DiameterMM: 1.5, FluteLengthMM: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(shallowRes.BreakageWarnings) != 0 {
		t.Fatalf("unexpected false breakage warning on shallow pass: %+v", shallowRes.BreakageWarnings)
	}

	// Tool with explicit MaxCutDepthMM: 4.0 allows a 3.0mm cut on a 2.0mm flat bit, but rejects 5.0mm.
	deepFlatProg, err := gcode.Parse(strings.NewReader("G21 G90\nG0 X2 Y5 Z5\nG1 Z-3.0 F200\nG1 X18 F800\nM30\n"))
	if err != nil {
		t.Fatal(err)
	}
	okRes, err := sim.SimulateWithTool(deepFlatProg, sim.Stock{WidthX: 20, DepthY: 10, HeightZ: 10, ResolutionMM: 0.5}, sim.ToolProfile{
		Type: "flat", DiameterMM: 2.0, FluteLengthMM: 12, MaxCutDepthMM: 4.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(okRes.BreakageWarnings) != 0 {
		t.Fatalf("expected 0 breakage warnings within MaxCutDepthMM=4.0, got %+v", okRes.BreakageWarnings)
	}
	tooDeepProg, _ := gcode.Parse(strings.NewReader("G21 G90\nG0 X2 Y5 Z5\nG1 Z-4.5 F200\nG1 X18 F800\nM30\n"))
	badRes, _ := sim.SimulateWithTool(tooDeepProg, sim.Stock{WidthX: 20, DepthY: 10, HeightZ: 10, ResolutionMM: 0.5}, sim.ToolProfile{
		Type: "flat", DiameterMM: 2.0, FluteLengthMM: 12, MaxCutDepthMM: 4.0,
	})
	if len(badRes.BreakageWarnings) == 0 {
		t.Fatal("expected breakage warning when cut exceeds MaxCutDepthMM=4.0")
	}
	// At centerline (20,10), height should be 10 - 5 = 5.0
	if h := res.HeightAt(20, 10); h < 4.9 || h > 5.1 {
		t.Fatalf("ball centerline height = %.3f, want ~5.0", h)
	}
	// 1mm off-center on a 1.5875mm radius ball bit should be higher than centerline (curved wall)
	if hOff := res.HeightAt(20, 11); hOff <= res.HeightAt(20, 10) {
		t.Fatalf("expected ball wall height (%.3f) > centerline (%.3f)", hOff, res.HeightAt(20, 10))
	}

	// V-bit 60 deg at 3mm depth: top width = 2 * 3 * tan(30) ~= 3.46mm
	ncV := "G21 G90\nG0 X10 Y10 Z5\nG1 Z-3.0 F200\nG1 X30 Y10 F800\n"
	progV, _ := gcode.Parse(strings.NewReader(ncV))
	resV, err := sim.SimulateWithTool(progV, stock, sim.ToolProfile{
		Type:       "vbit",
		DiameterMM: 6.35,
		AngleDeg:   60,
	})
	if err != nil {
		t.Fatalf("SimulateWithTool(vbit) error: %v", err)
	}
	if hCenter, hEdge := resV.HeightAt(20, 10), resV.HeightAt(20, 11); hEdge <= hCenter {
		t.Fatalf("expected V-bit wall (%.3f) > center (%.3f)", hEdge, hCenter)
	}
}

func BenchmarkSimulateLargeGrid(b *testing.B) {
	stock := sim.Stock{WidthX: 200, DepthY: 200, HeightZ: 15, ResolutionMM: 1.0}
	prog, _ := gcode.Parse(strings.NewReader("G21 G90\nG0 X10 Y10 Z5\nG1 Z-3 F300\nG2 X190 Y10 I90 J0 F1000\n"))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sim.Simulate(prog, stock, 3.175); err != nil {
			b.Fatal(err)
		}
	}
}
