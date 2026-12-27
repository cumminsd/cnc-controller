package raster_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/raster"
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
