package cam3d_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/cam3d"
	"github.com/cumminsd/cnc-controller/internal/mesh3d"
)

func makeBoxMesh() *mesh3d.Mesh {
	// A 20x20x5 raised plateau inside a 40x40x0 base.
	obj := `
v 0 0 -5
v 40 0 -5
v 40 40 -5
v 0 40 -5
v 10 10 0
v 30 10 0
v 30 30 0
v 10 30 0
f 1 2 3 4
f 5 6 7 8
`
	m, err := mesh3d.ParseOBJ(strings.NewReader(obj))
	if err != nil {
		panic(err)
	}
	return m
}

func TestDropCutterCylindricalSphericalToroidal(t *testing.T) {
	m := makeBoxMesh()
	tree := m.BuildKDTree()

	for _, cType := range []cam3d.CutterType{cam3d.CutterCylindrical, cam3d.CutterSpherical, cam3d.CutterToroidal} {
		c := cam3d.Cutter{Type: cType, RadiusMM: 3.0, CornerRadiusMM: 1.0}
		// Over the plateau (20,20), cutter tip must be at Z=0.0
		zTop := cam3d.DropPoint(tree, 20, 20, -10, c)
		if math.Abs(zTop-0.0) > 1e-4 {
			t.Fatalf("%s DropPoint(20,20) = %.4f, want 0.0", cType, zTop)
		}
		// Far from plateau (2,2), cutter tip must drop to base Z=-5.0
		zBase := cam3d.DropPoint(tree, 2, 2, -10, c)
		if math.Abs(zBase-(-5.0)) > 1e-4 {
			t.Fatalf("%s DropPoint(2,2) = %.4f, want -5.0", cType, zBase)
		}
		// Near plateau edge (8,20): radius=3 touches X=10 plateau, so cutter must stay at Z=0 (cyl) or > -5 (ball/torus)!
		zEdge := cam3d.DropPoint(tree, 8, 20, -10, c)
		if zEdge <= -4.9 {
			t.Fatalf("%s DropPoint(8,20) = %.4f, expected collision with plateau edge X=10", cType, zEdge)
		}
	}
}

func TestGenerateDropCutterGridAndSpiral(t *testing.T) {
	m := makeBoxMesh()
	for _, pat := range []cam3d.Pattern{cam3d.PatternGrid, cam3d.PatternSpiral} {
		nc, err := cam3d.GenerateDropCutter(m, cam3d.DropCutterConfig{
			Cutter:       cam3d.Cutter{Type: cam3d.CutterSpherical, RadiusMM: 3.0},
			Pattern:      pat,
			StepoverMM:   4.0,
			SampleStepMM: 4.0,
			SafeZ:        5.0,
			FeedMMPerMin: 1200,
			PlungeMMMin:  300,
			SpindleRPM:   14000,
		})
		if err != nil {
			t.Fatalf("GenerateDropCutter(%s) error: %v", pat, err)
		}
		if !strings.Contains(nc, "G1 ") || !strings.Contains(nc, "Z0.000") || !strings.Contains(nc, "M30") {
			t.Fatalf("unexpected DropCutter(%s) output:\n%s", pat, nc)
		}
	}
}

func TestGenerateWaterline(t *testing.T) {
	// Sloped pyramid from Z=-6 to Z=0
	obj := `
v 0 0 -6
v 20 0 -6
v 20 20 -6
v 0 20 -6
v 10 10 0
f 1 2 5
f 2 3 5
f 3 4 5
f 4 1 5
`
	m, err := mesh3d.ParseOBJ(strings.NewReader(obj))
	if err != nil {
		t.Fatal(err)
	}
	nc, err := cam3d.GenerateWaterline(m, cam3d.WaterlineConfig{
		Cutter:       cam3d.Cutter{Type: cam3d.CutterCylindrical, RadiusMM: 2.0},
		StepdownMM:   2.0,
		SafeZ:        5.0,
		FeedMMPerMin: 1000,
		PlungeMMMin:  250,
		SpindleRPM:   12000,
	})
	if err != nil {
		t.Fatalf("GenerateWaterline error: %v", err)
	}
	if !strings.Contains(nc, "Z-2.000") || !strings.Contains(nc, "Z-4.000") {
		t.Fatalf("expected Z-2.000 and Z-4.000 waterline slices, got:\n%s", nc)
	}
}

func TestGenerateDropCutterHonorsStepdown(t *testing.T) {
	obj := `
v 0 0 0
v 20 0 0
v 20 20 -6
v 0 20 -6
f 1 2 3
f 1 3 4
`
	m, err := mesh3d.ParseOBJ(strings.NewReader(obj))
	if err != nil {
		t.Fatal(err)
	}
	nc, err := cam3d.GenerateDropCutter(m, cam3d.DropCutterConfig{
		Pattern:      cam3d.PatternGrid,
		Cutter:       cam3d.Cutter{Type: cam3d.CutterSpherical, RadiusMM: 2.0},
		StepoverMM:   5.0,
		StepdownMM:   2.0,
		SampleStepMM: 5.0,
		SafeZ:        5.0,
		FeedMMPerMin: 1200,
		PlungeMMMin:  300,
		SpindleRPM:   14000,
	})
	if err != nil {
		t.Fatalf("GenerateDropCutter error: %v", err)
	}
	for _, want := range []string{"Z-2.000", "Z-4.000", "Z-6.000"} {
		if !strings.Contains(nc, want) {
			t.Fatalf("expected DropCutter stepdown %s, got:\n%s", want, nc)
		}
	}
}
