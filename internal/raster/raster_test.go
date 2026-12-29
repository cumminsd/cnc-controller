package raster_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/raster"
	"github.com/cumminsd/cnc-controller/internal/sim"
)

func encodeTestPNG(w, h int, fn func(x, y int) uint8) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: fn(x, y)})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestLoadHeightMapBilinearInvertAndSmooth(t *testing.T) {
	// 4x4 image: top half white (255), bottom half black (0).
	data := encodeTestPNG(4, 4, func(x, y int) uint8 {
		if y < 2 {
			return 255
		}
		return 0
	})

	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{
		WidthMM:  40,
		HeightMM: 40,
	})
	if err != nil {
		t.Fatalf("LoadHeightMap() error = %v", err)
	}

	// CNC Y-up: y=40 is image top (white=1.0), y=0 is image bottom (black=0.0).
	if got := hm.SampleNormalized(20, 40); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("top sample = %v, want 1.0", got)
	}
	if got := hm.SampleNormalized(20, 0); math.Abs(got-0.0) > 1e-6 {
		t.Fatalf("bottom sample = %v, want 0.0", got)
	}

	// Inverted: white becomes 0.0, black becomes 1.0.
	hmInv, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{
		WidthMM:  40,
		HeightMM: 40,
		Invert:   true,
	})
	if err != nil {
		t.Fatalf("LoadHeightMap(invert) error = %v", err)
	}
	if got := hmInv.SampleNormalized(20, 40); math.Abs(got-0.0) > 1e-6 {
		t.Fatalf("inverted top sample = %v, want 0.0", got)
	}

	// Smoothing should blend the sharp step at the middle.
	hmSmooth, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{
		WidthMM:      40,
		HeightMM:     40,
		SmoothRadius: 1,
	})
	if err != nil {
		t.Fatalf("LoadHeightMap(smooth) error = %v", err)
	}
	midVal := hmSmooth.SampleNormalized(20, 20)
	if midVal <= 0.05 || midVal >= 0.95 {
		t.Fatalf("expected smoothed midpoint between 0.05 and 0.95, got %v", midVal)
	}
}

func TestGenerateReliefRoughingAndFinishingGCode(t *testing.T) {
	// 20x20 gradient with a raised center plateau (white=255 -> Z=0) and low border (black=0 -> Z=-8).
	data := encodeTestPNG(20, 20, func(x, y int) uint8 {
		if x >= 6 && x <= 13 && y >= 6 && y <= 13 {
			return 255
		}
		return 0
	})

	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{
		WidthMM:  40,
		HeightMM: 40,
	})
	if err != nil {
		t.Fatalf("LoadHeightMap() error = %v", err)
	}

	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      8.0,
		SkinAllowanceMM: 0.5,
		RoughTool: &raster.ToolConfig{
			Number: 1, DiameterMM: 6.0, StepdownMM: 4.0, StepoverMM: 3.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 14000,
		},
		FinishTool: raster.ToolConfig{
			Number: 2, DiameterMM: 3.0, StepoverMM: 2.0, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode() error = %v", err)
	}
	if !strings.Contains(nc, "T1 M6") || !strings.Contains(nc, "T2 M6") {
		t.Fatalf("expected both roughing T1 M6 and finishing T2 M6")
	}

	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatalf("Parse() generated relief G-code failed: %v", err)
	}
	// Verify deepest cut never exceeds -MaxDepthMM (-8.0mm).
	if prog.MinBounds.Z < -8.001 {
		t.Fatalf("relief cut deeper than -8.0mm: MinBounds.Z = %v", prog.MinBounds.Z)
	}
}

func TestRasterValidationFailsFast(t *testing.T) {
	data := encodeTestPNG(4, 4, func(x, y int) uint8 { return 128 })
	if _, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 0, HeightMM: 10}); err == nil {
		t.Fatal("expected error for WidthMM <= 0")
	}
}

func TestRasterFinishHonorsStepdownWithoutRoughTool(t *testing.T) {
	data := encodeTestPNG(8, 8, func(x, y int) uint8 { return 0 }) // black = full depth
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{
		WidthMM: 10, HeightMM: 10, SmoothRadius: 0,
	})
	if err != nil {
		t.Fatalf("LoadHeightMap() error = %v", err)
	}

	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:      10,
		MaxDepthMM: 6.0,
		FinishTool: raster.ToolConfig{
			Number: 1, DiameterMM: 3.0, StepdownMM: 2.0, StepoverMM: 2.0,
			FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode() error = %v", err)
	}
	for _, want := range []string{"Z-2.000", "Z-4.000", "Z-6.000"} {
		if !strings.Contains(nc, want) {
			t.Fatalf("expected finish pass stepdown %s, got:\n%s", want, nc)
		}
	}
}

func TestRasterMultipleRoughTools(t *testing.T) {
	data := encodeTestPNG(20, 20, func(x, y int) uint8 { return 0 })
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 40, HeightMM: 40})
	if err != nil {
		t.Fatal(err)
	}
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      6.0,
		SkinAllowanceMM: 0.5,
		RoughTools: []raster.ToolConfig{
			{Number: 1, DiameterMM: 12.0, StepdownMM: 3.0, StepoverMM: 6.0, FeedMMMin: 1200, PlungeMMMin: 300, SpindleRPM: 14000, SkinAllowanceMM: 1.0},
			{Number: 2, DiameterMM: 6.0, StepdownMM: 3.0, StepoverMM: 3.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 15000, SkinAllowanceMM: 0.4},
		},
		FinishTool: raster.ToolConfig{
			Number: 3, DiameterMM: 3.0, StepoverMM: 1.5, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatalf("GenerateGCode() error = %v", err)
	}
	i1 := strings.Index(nc, "T1 M6")
	i2 := strings.Index(nc, "T2 M6")
	i3 := strings.Index(nc, "T3 M6")
	if i1 < 0 || i2 <= i1 || i3 <= i2 {
		t.Fatalf("expected ordered T1 M6 -> T2 M6 -> T3 M6, got indices %d, %d, %d", i1, i2, i3)
	}

	// Finish pass (after T3 M6) must not repeat multi-pass stepdowns when RoughTools are provided.
	finishSection := nc[i3:]
	if strings.Contains(finishSection, "Z-2.000") || strings.Contains(finishSection, "Z-4.000") {
		t.Fatalf("expected finish pass to skip stepdowns when RoughTools are present, got:\n%s", finishSection)
	}

	// Second roughing bit (T2) must skip the interior already cleared by T1 (far fewer moves than running T2 alone).
	t2Section := nc[i2:i3]
	ncT2Only, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      6.0,
		SkinAllowanceMM: 0.4,
		RoughTools: []raster.ToolConfig{
			{Number: 2, DiameterMM: 6.0, StepdownMM: 3.0, StepoverMM: 3.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 15000, SkinAllowanceMM: 0.4},
		},
		FinishTool: raster.ToolConfig{
			Number: 3, DiameterMM: 3.0, StepoverMM: 1.5, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(t2Section, "G1 ") >= strings.Count(ncT2Only, "G1 ") {
		t.Fatalf("expected T2 rest-roughing to have fewer G1 moves than T2 alone (rest=%d, alone=%d)",
			strings.Count(t2Section, "G1 "), strings.Count(ncT2Only, "G1 "))
	}
}

func TestRasterFinishSkipsFlatZeroMargins(t *testing.T) {
	// 40x40mm stock with only a small 10x10mm carved pocket in the center; outer margin is Z=0.
	data := encodeTestPNG(40, 40, func(x, y int) uint8 {
		if x >= 15 && x <= 25 && y >= 15 && y <= 25 {
			return 0
		}
		return 255
	})
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 40, HeightMM: 40, SmoothRadius: 0})
	if err != nil {
		t.Fatal(err)
	}
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:      10,
		MaxDepthMM: 4.0,
		FinishTool: raster.ToolConfig{
			Number: 1, DiameterMM: 2.0, StepdownMM: 4.0, StepoverMM: 2.0,
			FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(nc, "Y0.000") || strings.Contains(nc, "Y40.000") {
		t.Fatalf("expected finish pass to skip flat Z=0 outer margins, got:\n%s", nc)
	}
}

func TestRasterMultiRoughDoesNotGougeAcrossRaisedCenter(t *testing.T) {
	// 40x20mm relief: left pocket (x<10) and right pocket (x>30) are deep (Z=-6),
	// while the center (10<=x<=30) is a raised face at Z=0.
	data := encodeTestPNG(40, 20, func(x, y int) uint8 {
		if x < 10 || x > 30 {
			return 0
		}
		return 255
	})
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 40, HeightMM: 20, SmoothRadius: 0})
	if err != nil {
		t.Fatal(err)
	}
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      6.0,
		SkinAllowanceMM: 0.5,
		RoughTools: []raster.ToolConfig{
			{Number: 1, DiameterMM: 6.0, StepdownMM: 3.0, StepoverMM: 3.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 14000, SkinAllowanceMM: 0.5},
			{Number: 2, DiameterMM: 2.0, StepdownMM: 3.0, StepoverMM: 1.0, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000, SkinAllowanceMM: 0.3},
		},
		FinishTool: raster.ToolConfig{
			Number: 3, DiameterMM: 1.5, StepdownMM: 3.0, StepoverMM: 1.0, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatal(err)
	}
	// No cutting move may pass through the center (x=20) below Z=-0.1.
	for _, seg := range prog.Segments {
		if seg.Type != gcode.SegLinear {
			continue
		}
		minX := seg.Start.X
		maxX := seg.End.X
		if maxX < minX {
			minX, maxX = maxX, minX
		}
		if minX < 18 && maxX > 22 {
			minZ := seg.Start.Z
			if seg.End.Z < minZ {
				minZ = seg.End.Z
			}
			if minZ < -0.1 {
				t.Fatalf("cutting segment gouged across raised center at line %d: (%.2f,%.2f,%.2f)->(%.2f,%.2f,%.2f)",
					seg.LineNumber, seg.Start.X, seg.Start.Y, seg.Start.Z, seg.End.X, seg.End.Y, seg.End.Z)
			}
		}
	}
}

func TestRasterRoughStaysInsideImageBoundsAndRespectsThinRidge(t *testing.T) {
	// 40x20mm deep pocket (Z=-6) with a thin 1mm raised ridge at x=20 (Z=0).
	data := encodeTestPNG(41, 21, func(x, y int) uint8 {
		if x == 20 {
			return 255
		}
		return 0
	})
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 40, HeightMM: 20, SmoothRadius: 0})
	if err != nil {
		t.Fatal(err)
	}
	toolR := 3.0 // 6mm roughing bit
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      6.0,
		SkinAllowanceMM: 0.5,
		RoughTools: []raster.ToolConfig{
			{Number: 1, DiameterMM: toolR * 2, StepdownMM: 3.0, StepoverMM: 2.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 14000, SkinAllowanceMM: 0.5},
		},
		FinishTool: raster.ToolConfig{
			Number: 2, DiameterMM: 1.5, StepdownMM: 6.0, StepoverMM: 1.5, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Inspect only the roughing pass (between T1 M6 and T2 M6).
	i1 := strings.Index(nc, "T1 M6")
	i2 := strings.Index(nc, "T2 M6")
	roughProg, err := gcode.Parse(strings.NewReader(nc[i1:i2]))
	if err != nil {
		t.Fatal(err)
	}
	for _, seg := range roughProg.Segments {
		if seg.Type != gcode.SegLinear {
			continue
		}
		if seg.Start.Z < -0.1 || seg.End.Z < -0.1 {
			// Tool center must stay >= toolR away from image borders (0..40, 0..20).
			if seg.Start.X < toolR-0.01 || seg.Start.X > 40-toolR+0.01 ||
				seg.End.X < toolR-0.01 || seg.End.X > 40-toolR+0.01 ||
				seg.Start.Y < toolR-0.01 || seg.Start.Y > 20-toolR+0.01 ||
				seg.End.Y < toolR-0.01 || seg.End.Y > 20-toolR+0.01 {
				t.Fatalf("roughing cut extended past image boundary at line %d: (%.2f,%.2f,%.2f)->(%.2f,%.2f,%.2f)",
					seg.LineNumber, seg.Start.X, seg.Start.Y, seg.Start.Z, seg.End.X, seg.End.Y, seg.End.Z)
			}
			// Tool center must stay >= toolR away from the thin Z=0 ridge at x=20.
			if (seg.Start.X > 20-toolR+0.01 && seg.Start.X < 20+toolR-0.01) ||
				(seg.End.X > 20-toolR+0.01 && seg.End.X < 20+toolR-0.01) {
				t.Fatalf("roughing cut clipped thin ridge at x=20 at line %d: (%.2f,%.2f,%.2f)->(%.2f,%.2f,%.2f)",
					seg.LineNumber, seg.Start.X, seg.Start.Y, seg.Start.Z, seg.End.X, seg.End.Y, seg.End.Z)
			}
		}
	}
}

func TestRasterFinishStepsDownUnroughedPerimeter(t *testing.T) {
	// 30x20mm deep pocket (Z=-6). T1 (6mm rough bit) cannot reach within 3mm of borders.
	// T2 (1.5mm finish bit, stepdown=2.0) must step down incrementally on the un-roughed border.
	data := encodeTestPNG(31, 21, func(x, y int) uint8 { return 0 })
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 30, HeightMM: 20, SmoothRadius: 0})
	if err != nil {
		t.Fatal(err)
	}
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      6.0,
		SkinAllowanceMM: 0.5,
		RoughTools: []raster.ToolConfig{
			{Number: 1, DiameterMM: 6.0, StepdownMM: 3.0, StepoverMM: 3.0, FeedMMMin: 1000, PlungeMMMin: 300, SpindleRPM: 14000, SkinAllowanceMM: 0.5},
		},
		FinishTool: raster.ToolConfig{
			Number: 2, DiameterMM: 1.5, StepdownMM: 2.0, StepoverMM: 1.5, FeedMMMin: 800, PlungeMMMin: 250, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	i2 := strings.Index(nc, "T2 M6")
	finishSec := nc[i2:]
	if !strings.Contains(finishSec, "Z-2.000") || !strings.Contains(finishSec, "Z-4.000") || !strings.Contains(finishSec, "Z-6.000") {
		t.Fatalf("expected finish pass to step down un-roughed perimeter (-2, -4, -6), got:\n%s", finishSec)
	}
}

func TestRasterMultiRoughZeroBreakageOnPerimeterStepdown(t *testing.T) {
	// Reproduces 4mm rough bit (2mm stepdown) -> 2mm rough bit (0.5mm stepdown) -> 1.5mm ball finish (1mm stepdown).
	data := encodeTestPNG(30, 30, func(x, y int) uint8 { return 0 })
	hm, err := raster.LoadHeightMap(bytes.NewReader(data), raster.Options{WidthMM: 30, HeightMM: 30, SmoothRadius: 0})
	if err != nil {
		t.Fatal(err)
	}
	nc, err := raster.GenerateGCode(hm, raster.JobConfig{
		SafeZ:           10,
		MaxDepthMM:      5.0,
		SkinAllowanceMM: 0.5,
		RoughTools: []raster.ToolConfig{
			{Number: 10, Type: "flat", DiameterMM: 4.0, StepdownMM: 2.0, StepoverMM: 1.6, FeedMMMin: 1800, PlungeMMMin: 450, SpindleRPM: 14000, SkinAllowanceMM: 0.5},
			{Number: 8, Type: "flat", DiameterMM: 2.0, StepdownMM: 0.5, StepoverMM: 0.8, FeedMMMin: 1800, PlungeMMMin: 450, SpindleRPM: 16000, SkinAllowanceMM: 0.25},
		},
		FinishTool: raster.ToolConfig{
			Number: 25, Type: "ball", DiameterMM: 1.5, StepdownMM: 1.0, StepoverMM: 0.5, FeedMMMin: 1800, PlungeMMMin: 450, SpindleRPM: 16000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		t.Fatal(err)
	}
	tools := map[int]sim.ToolProfile{
		10: {Type: "flat", DiameterMM: 4.0, FluteLengthMM: 20},
		8:  {Type: "flat", DiameterMM: 2.0, FluteLengthMM: 20},
		25: {Type: "ball", DiameterMM: 1.5, FluteLengthMM: 20},
	}
	res, err := sim.SimulateWithToolsContext(context.Background(), prog, sim.Stock{WidthX: 30, DepthY: 30, HeightZ: 15, ResolutionMM: 0.5}, tools[25], tools)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BreakageWarnings) != 0 {
		t.Fatalf("expected 0 breakage warnings with proper stepdowns, got %d (first: %s)",
			len(res.BreakageWarnings), res.BreakageWarnings[0].Message)
	}
}
