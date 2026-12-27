package cam_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/cam"
	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/importer"
)

func squareShape(id string, x, y, size float64) importer.VectorShape {
	return importer.VectorShape{
		ID:     id,
		Closed: true,
		Points: []clipper2.Point{
			{X: x, Y: y},
			{X: x + size, Y: y},
			{X: x + size, Y: y + size},
			{X: x, Y: y + size},
		},
	}
}

func TestProfileOutsideInsideAndTabs(t *testing.T) {
	tool6 := cam.Tool{
		Number:     1,
		Name:       "6mm Flat",
		Type:       cam.ToolFlat,
		DiameterMM: 6.0,
		StepdownMM: 3.0,
		StepoverPct: 50,
		FeedMMMin:  800,
		PlungeMMMin: 200,
		SpindleRPM: 14000,
	}

	// 1. Outside profile on 20x20 square -> [-3..23, -3..23]
	outJob := cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{squareShape("sq", 0, 0, 20)},
		Operations: []cam.Operation{
			{
				Kind:          cam.OpProfile,
				ProfileSide:   cam.SideOutside,
				ShapeIDs:      []string{"sq"},
				Tool:          tool6,
				TargetDepthMM: 6.0,
				Tabs:          cam.TabConfig{Count: 4, WidthMM: 4, HeightMM: 2},
				RampLengthMM:  10,
			},
		},
	}

	outNC, err := cam.GenerateGCode(outJob)
	if err != nil {
		t.Fatalf("GenerateGCode(outside) error = %v", err)
	}
	prog, err := gcode.Parse(strings.NewReader(outNC))
	if err != nil {
		t.Fatalf("Parse(outside) error = %v", err)
	}
	if math.Abs(prog.MinBounds.X-(-3.0)) > 0.1 || math.Abs(prog.MaxBounds.X-23.0) > 0.1 {
		t.Fatalf("outside profile X bounds = [%.3f, %.3f], want [-3, 23]", prog.MinBounds.X, prog.MaxBounds.X)
	}
	// Verify tab lift occurred (at least one cutting segment above -6.0 and <= -4.0 on final pass).
	sawTabLift := false
	for _, seg := range prog.Segments {
		if seg.Type == gcode.SegLinear && seg.End.Z > -5.5 && seg.End.Z <= -3.9 {
			sawTabLift = true
			break
		}
	}
	if !sawTabLift {
		t.Fatalf("expected holding tab Z lift in generated G-code:\n%s", outNC)
	}

	// 2. Inside profile on 20x20 square -> [3..17, 3..17]
	inJob := outJob
	inJob.Operations = []cam.Operation{
		{
			Kind:          cam.OpProfile,
			ProfileSide:   cam.SideInside,
			ShapeIDs:      []string{"sq"},
			Tool:          tool6,
			TargetDepthMM: 3.0,
		},
	}
	inNC, err := cam.GenerateGCode(inJob)
	if err != nil {
		t.Fatalf("GenerateGCode(inside) error = %v", err)
	}
	inProg, err := gcode.Parse(strings.NewReader(inNC))
	if err != nil {
		t.Fatalf("Parse(inside) error = %v", err)
	}
	minCutX, maxCutX := math.Inf(1), math.Inf(-1)
	for _, seg := range inProg.Segments {
		if seg.Type == gcode.SegLinear {
			minCutX = math.Min(minCutX, math.Min(seg.Start.X, seg.End.X))
			maxCutX = math.Max(maxCutX, math.Max(seg.Start.X, seg.End.X))
		}
	}
	if math.Abs(minCutX-3.0) > 0.1 || math.Abs(maxCutX-17.0) > 0.1 {
		t.Fatalf("inside profile cutting X bounds = [%.3f, %.3f], want [3, 17]", minCutX, maxCutX)
	}

	// 3. On-path profile (e.g. V-bit engraving) -> [0..20, 0..20] with zero offset
	onJob := outJob
	onJob.Operations = []cam.Operation{
		{
			Kind:          cam.OpProfile,
			ProfileSide:   cam.SideOn,
			ShapeIDs:      []string{"sq"},
			Tool:          tool6,
			TargetDepthMM: 1.5,
		},
	}
	onNC, err := cam.GenerateGCode(onJob)
	if err != nil {
		t.Fatalf("GenerateGCode(on) error = %v", err)
	}
	onProg, err := gcode.Parse(strings.NewReader(onNC))
	if err != nil {
		t.Fatalf("Parse(on) error = %v", err)
	}
	minOnX, maxOnX := math.Inf(1), math.Inf(-1)
	for _, seg := range onProg.Segments {
		if seg.Type == gcode.SegLinear {
			minOnX = math.Min(minOnX, math.Min(seg.Start.X, seg.End.X))
			maxOnX = math.Max(maxOnX, math.Max(seg.Start.X, seg.End.X))
		}
	}
	if math.Abs(minOnX-0.0) > 0.1 || math.Abs(maxOnX-20.0) > 0.1 {
		t.Fatalf("on-path profile cutting X bounds = [%.3f, %.3f], want [0, 20]", minOnX, maxOnX)
	}
}

func TestPocketRestAreaFacingDrillAndMultiTool(t *testing.T) {
	roughTool := cam.Tool{
		Number: 1, Name: "12mm Rough", Type: cam.ToolFlat,
		DiameterMM: 12, StepdownMM: 5, StepoverPct: 50, FeedMMMin: 1200, PlungeMMMin: 300, SpindleRPM: 12000,
	}
	finishTool := cam.Tool{
		Number: 2, Name: "3mm Finish", Type: cam.ToolFlat,
		DiameterMM: 3, StepdownMM: 2, StepoverPct: 40, FeedMMMin: 600, PlungeMMMin: 150, SpindleRPM: 18000,
	}

	// Rest machining: 12mm tool cannot reach corners of a 30x30 square.
	rest, err := cam.RestArea([]clipper2.Path{squareShape("p", 0, 0, 30).Points}, 12.0, 3.0)
	if err != nil {
		t.Fatalf("RestArea() error = %v", err)
	}
	if len(rest) == 0 {
		t.Fatal("expected non-empty rest-machining corner regions")
	}

	job := cam.Job{
		SafeZ:  12,
		Shapes: []importer.VectorShape{squareShape("pkt", 0, 0, 40)},
		Operations: []cam.Operation{
			{Kind: cam.OpFacing, WidthMM: 40, HeightMM: 40, Tool: roughTool, TargetDepthMM: 1.0},
			{Kind: cam.OpPocket, ShapeIDs: []string{"pkt"}, Tool: roughTool, TargetDepthMM: 4.0, StockToLeaveMM: 0.3},
			{Kind: cam.OpDrill, DrillPoints: []clipper2.Point{{X: 10, Y: 10}}, Tool: finishTool, TargetDepthMM: 6.0},
		},
	}

	nc, err := cam.GenerateGCode(job)
	if err != nil {
		t.Fatalf("GenerateGCode() error = %v", err)
	}
	if !strings.Contains(nc, "T1 M6") || !strings.Contains(nc, "T2 M6") {
		t.Fatalf("expected multi-tool T1 M6 and T2 M6 in G-code")
	}
	if strings.Contains(nc, "G81") || strings.Contains(nc, "G83") {
		t.Fatalf("vanilla GRBL does not support canned cycles G81/G83")
	}
	if _, err := gcode.Parse(strings.NewReader(nc)); err != nil {
		t.Fatalf("generated multi-tool G-code failed Parse(): %v", err)
	}
}

func TestGenerateGCodeValidation(t *testing.T) {
	if _, err := cam.GenerateGCode(cam.Job{SafeZ: 0}); err == nil {
		t.Fatal("expected error for SafeZ <= 0")
	}
}

func TestClockwisePolygonNormalizesForOutsideAndPocket(t *testing.T) {
	// Clockwise square (opposite of standard CCW)
	cwSquare := importer.VectorShape{
		ID:     "cw",
		Closed: true,
		Points: []clipper2.Point{
			{X: 10, Y: 10},
			{X: 10, Y: 30},
			{X: 30, Y: 30},
			{X: 30, Y: 10},
		},
	}
	tool := cam.Tool{
		Number: 1, Name: "6mm", Type: cam.ToolFlat,
		DiameterMM: 6, StepdownMM: 3, StepoverPct: 50, FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 12000,
	}

	// Outside profile on [10..30] with 6mm bit must expand to [7..33], NOT shrink!
	nc, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{cwSquare},
		Operations: []cam.Operation{
			{Kind: cam.OpProfile, ProfileSide: cam.SideOutside, ShapeIDs: []string{"cw"}, Tool: tool, TargetDepthMM: 3},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode: %v", err)
	}
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, seg := range prog.Segments {
		if seg.Type == gcode.SegLinear {
			minX = math.Min(minX, math.Min(seg.Start.X, seg.End.X))
			maxX = math.Max(maxX, math.Max(seg.Start.X, seg.End.X))
		}
	}
	if math.Abs(minX-7.0) > 0.1 || math.Abs(maxX-33.0) > 0.1 {
		t.Fatalf("CW polygon outside profile X bounds = [%.3f, %.3f], want [7, 33]", minX, maxX)
	}
}

func TestLargePocketWithSmallToolCompletesFast(t *testing.T) {
	// 200x200mm polygon with 1.0mm tool -> must terminate quickly without hanging.
	poly := squareShape("big", 0, 0, 200)
	tool := cam.Tool{
		Number: 1, Name: "1mm", Type: cam.ToolFlat,
		DiameterMM: 1.0, StepdownMM: 2.0, StepoverPct: 50, FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 14000,
	}
	if _, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{poly},
		Operations: []cam.Operation{
			{Kind: cam.OpPocket, ShapeIDs: []string{"big"}, Tool: tool, TargetDepthMM: 2.0},
		},
	}); err != nil {
		t.Fatalf("GenerateGCode(large pocket) error = %v", err)
	}
}

func TestEnclosedHolePreservedInPocketAndProfile(t *testing.T) {
	// Simulate a letter like "O" or "D": 40x40 outer square + 20x20 inner hole [10..30, 10..30].
	// Both given CCW initially (worst-case from importer).
	outer := squareShape("outer", 0, 0, 40)
	hole := squareShape("hole", 10, 10, 20)
	tool := cam.Tool{
		Number: 1, Name: "4mm", Type: cam.ToolFlat,
		DiameterMM: 4.0, StepdownMM: 3.0, StepoverPct: 50, FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 14000,
	}

	// 1. Pocket must clear between outer and hole, NEVER cutting inside the center island [12..28].
	pktNC, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{outer, hole},
		Operations: []cam.Operation{
			{Kind: cam.OpPocket, ShapeIDs: []string{"outer", "hole"}, Tool: tool, TargetDepthMM: 2.0},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode(pocket with hole) error = %v", err)
	}
	pktProg, err := gcode.Parse(strings.NewReader(pktNC))
	if err != nil {
		t.Fatalf("Parse(pocket): %v", err)
	}
	for _, seg := range pktProg.Segments {
		if seg.Type != gcode.SegLinear || seg.End.Z >= 0 {
			continue
		}
		if seg.End.X > 12.1 && seg.End.X < 27.9 && seg.End.Y > 12.1 && seg.End.Y < 27.9 {
			t.Fatalf("pocket cut into protected inner island at (%.2f, %.2f)", seg.End.X, seg.End.Y)
		}
	}

	// 2. Profile Outside must offset outer to [-2..42] and hole inward to [12..28].
	profNC, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{outer, hole},
		Operations: []cam.Operation{
			{Kind: cam.OpProfile, ProfileSide: cam.SideOutside, ShapeIDs: []string{"outer", "hole"}, Tool: tool, TargetDepthMM: 2.0},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode(profile with hole) error = %v", err)
	}
	profProg, err := gcode.Parse(strings.NewReader(profNC))
	if err != nil {
		t.Fatalf("Parse(profile): %v", err)
	}
	sawInnerHoleOffset := false
	for _, seg := range profProg.Segments {
		if seg.Type == gcode.SegLinear && math.Abs(seg.End.X-12.0) < 0.2 && seg.End.Y >= 11.8 && seg.End.Y <= 28.2 {
			sawInnerHoleOffset = true
			break
		}
	}
	if !sawInnerHoleOffset {
		t.Fatalf("expected inner hole offset inward to X=12.0, got G-code:\n%s", profNC)
	}
}

func TestProfileOrdersLoopsByNearestNeighbor(t *testing.T) {
	// Scrambled order: X=100, X=0, X=110, X=10.
	// Nearest-neighbor from (0,0) should visit 0 -> 10 -> 100 -> 110.
	shapes := []importer.VectorShape{
		squareShape("s100", 100, 0, 4),
		squareShape("s0", 0, 0, 4),
		squareShape("s110", 110, 0, 4),
		squareShape("s10", 10, 0, 4),
	}
	tool := cam.Tool{
		Number: 1, Name: "2mm", Type: cam.ToolFlat,
		DiameterMM: 2, StepdownMM: 5, StepoverPct: 50, FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 14000,
	}
	nc, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: shapes,
		Operations: []cam.Operation{
			{Kind: cam.OpProfile, ProfileSide: cam.SideOn, ShapeIDs: []string{"s100", "s0", "s110", "s10"}, Tool: tool, TargetDepthMM: 2},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode: %v", err)
	}
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rapidXY := 0.0
	for _, seg := range prog.Segments {
		if seg.Type == gcode.SegRapid {
			rapidXY += math.Hypot(seg.End.X-seg.Start.X, seg.End.Y-seg.Start.Y)
		}
	}
	// Optimal XY rapid distance from (0,0) -> (0,0) -> (10,0) -> (100,0) -> (110,0) is ~110mm.
	// Unordered would be >300mm.
	if rapidXY > 130.0 {
		t.Fatalf("expected nearest-neighbor rapid XY <= 130mm, got %.1fmm", rapidXY)
	}
}

func TestClosedLoopMultiPassDoesNotRetractBetweenDepthPasses(t *testing.T) {
	tool := cam.Tool{
		Number: 1, Name: "4mm", Type: cam.ToolFlat,
		DiameterMM: 4, StepdownMM: 2.0, StepoverPct: 50, FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 14000,
	}
	nc, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{squareShape("sq", 0, 0, 20)},
		Operations: []cam.Operation{
			{Kind: cam.OpProfile, ProfileSide: cam.SideOn, ShapeIDs: []string{"sq"}, Tool: tool, TargetDepthMM: 6.0},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode: %v", err)
	}
	// 3 passes (-2, -4, -6): header, loop start, loop end, footer = 4 SafeZ lines (0 between passes).
	retractCount := strings.Count(nc, "G0 Z10.000")
	if retractCount > 4 {
		t.Fatalf("expected <=4 SafeZ retracts (header, loop start, loop end, footer), got %d:\n%s", retractCount, nc)
	}
}

func TestVCarveHonorsStepdown(t *testing.T) {
	vbit := cam.Tool{
		Number: 3, Name: "60deg V-Bit", Type: cam.ToolVBit,
		DiameterMM: 12, AngleDeg: 60, StepdownMM: 2.0, StepoverPct: 50,
		FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 14000,
	}
	nc, err := cam.GenerateGCode(cam.Job{
		SafeZ:  10,
		Shapes: []importer.VectorShape{squareShape("sq", 0, 0, 30)},
		Operations: []cam.Operation{
			{Kind: cam.OpVCarve, ShapeIDs: []string{"sq"}, Tool: vbit, TargetDepthMM: 6.0},
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode(VCarve): %v", err)
	}
	for _, want := range []string{"Z-2.000", "Z-4.000", "Z-6.000"} {
		if !strings.Contains(nc, want) {
			t.Fatalf("expected V-carve stepdown pass %s, got:\n%s", want, nc)
		}
	}
}
