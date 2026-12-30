package controller_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestProbeCornerBLAndTR(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ft.probeHandler = func(cmd string) string {
		switch {
		case strings.Contains(cmd, "Z-"):
			return "[PRB:0.000,0.000,-10.000:1]"
		case strings.Contains(cmd, "X"):
			return "[PRB:5.000,0.000,-14.000:1]"
		case strings.Contains(cmd, "Y"):
			return "[PRB:0.000,6.000,-14.000:1]"
		default:
			return "[PRB:0.000,0.000,0.000:1]"
		}
	}
	ctrl := controller.New(ft)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	res, err := ctrl.ProbeCorner(ctx, "s1", controller.ProbeCornerConfig{
		Corner:          controller.CornerBL,
		ProbeDiameterMM: 6.0,
		PlateThicknessZ: 15.0,
		PlateThicknessXY: 10.0,
		StepOverXY:      12.0,
		DropZ:           4.0,
		MaxTravelMM:     25.0,
		FeedMMPerMin:    100.0,
		RetractMM:       5.0,
		IncludeZ:        true,
	})
	if err != nil {
		t.Fatalf("ProbeCorner(BL) error = %v", err)
	}
	if math.Abs(res.Z-(-10.0)) > 1e-3 {
		t.Fatalf("expected Z=-10.0, got %.3f", res.Z)
	}
	joined := strings.Join(ft.sentCommands, "\n")
	// BL corner: X probes +X, sets G10 L20 P1 X-(plateXY + probeDiam/2) = -13.000
	if !strings.Contains(joined, "G10 L20 P1 X-13.000") {
		t.Fatalf("expected BL X zeroing G10 L20 P1 X-13.000, got:\n%s", joined)
	}
	if !strings.Contains(joined, "G10 L20 P1 Y-13.000") {
		t.Fatalf("expected BL Y zeroing G10 L20 P1 Y-13.000, got:\n%s", joined)
	}
	if !strings.Contains(joined, "G10 L20 P1 Z15.000") {
		t.Fatalf("expected Z zeroing G10 L20 P1 Z15.000, got:\n%s", joined)
	}
}

func TestProbeBoreCenter(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ft.probeHandler = func(cmd string) string {
		switch {
		case strings.Contains(cmd, "X-"):
			return "[PRB:-9.000,0.000,0.000:1]"
		case strings.Contains(cmd, "X"):
			return "[PRB:11.000,0.000,0.000:1]"
		case strings.Contains(cmd, "Y-"):
			return "[PRB:1.000,-10.000,0.000:1]"
		case strings.Contains(cmd, "Y"):
			return "[PRB:1.000,10.000,0.000:1]"
		default:
			return "[PRB:0.000,0.000,0.000:1]"
		}
	}
	ctrl := controller.New(ft)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	res, err := ctrl.ProbeBoreCenter(ctx, "s1", controller.ProbeBoreConfig{
		ApproxDiameterMM: 25.0,
		ProbeDiameterMM:  4.0,
		MaxTravelMM:      30.0,
		FeedMMPerMin:     120.0,
	})
	if err != nil {
		t.Fatalf("ProbeBoreCenter error = %v", err)
	}
	// Center X = (11 + -9)/2 = 1.0, Center Y = (10 + -10)/2 = 0.0
	if math.Abs(res.Center.X-1.0) > 1e-3 || math.Abs(res.Center.Y-0.0) > 1e-3 {
		t.Fatalf("unexpected bore center: %+v", res.Center)
	}
	// Measured diameter X = (11 - (-9)) + 4.0 = 24.0
	if math.Abs(res.DiameterX-24.0) > 1e-3 || math.Abs(res.DiameterY-24.0) > 1e-3 {
		t.Fatalf("unexpected bore diameter: X=%.3f Y=%.3f", res.DiameterX, res.DiameterY)
	}
	joined := strings.Join(ft.sentCommands, "\n")
	if !strings.Contains(joined, "G10 L20 P1 X0 Y0") {
		t.Fatalf("expected G10 L20 P1 X0 Y0, got:\n%s", joined)
	}
}

func TestTraceOutline(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ctrl := controller.New(ft)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	err := ctrl.TraceOutline(ctx, "s1", controller.TraceOutlineConfig{
		MinX:         10,
		MinY:         20,
		MaxX:         110,
		MaxY:         80,
		SafeZ:        5,
		FeedMMPerMin: 1500,
		LaserPower:   25,
	})
	if err != nil {
		t.Fatalf("TraceOutline error = %v", err)
	}
	joined := strings.Join(ft.sentCommands, "\n")
	for _, want := range []string{
		"G90 G0 Z5.000",
		"G90 G0 X10.000 Y20.000",
		"M3 S25",
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", 110.0, 20.0, 1500.0),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", 110.0, 80.0, 1500.0),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", 10.0, 80.0, 1500.0),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", 10.0, 20.0, 1500.0),
		"M5",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in sent commands:\n%s", want, joined)
		}
	}
}

func TestProbeRotaryCenterline(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ft.probeHandler = func(cmd string) string {
		if strings.Contains(cmd, "Y-") {
			return "[PRB:0.000,27.000,0.000:1]"
		}
		return "[PRB:0.000,-23.000,0.000:1]"
	}
	ctrl := controller.New(ft)
	_ = ctrl.AcquireLock("s1")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	midY, err := ctrl.ProbeRotaryCenterline(ctx, "s1", controller.ProbeRotaryConfig{
		ApproxDiamMM:    44,
		ProbeDiameterMM: 6,
		DropZ:           10,
		MaxTravelMM:     40,
		FeedMMPerMin:    100,
	})
	if err != nil {
		t.Fatalf("ProbeRotaryCenterline error: %v", err)
	}
	if math.Abs(midY-2.0) > 1e-3 {
		t.Fatalf("midY = %.3f, want 2.0", midY)
	}
	joined := strings.Join(ft.sentCommands, "\n")
	if !strings.Contains(joined, "G10 L20 P1 Y0") {
		t.Fatalf("expected G10 L20 P1 Y0 in:\n%s", joined)
	}
}

func TestProbeHeightMapAndTLSReZero(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ft.probeHandler = func(cmd string) string {
		return "[PRB:10.000,10.000,-2.500:1]"
	}
	ctrl := controller.New(ft)
	_ = ctrl.AcquireLock("s1")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	var progressCalls int
	grid, err := ctrl.ProbeHeightMap(ctx, "s1", controller.HeightMapProbeConfig{
		MinX: 0, MaxX: 20, MinY: 0, MaxY: 20,
		Cols: 2, Rows: 2, SafeZ: 5, MaxTravelMM: 20, FeedMMPerMin: 150,
	}, func(done, total int) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("ProbeHeightMap error: %v", err)
	}
	if progressCalls != 4 || grid.Cols != 2 || grid.Rows != 2 {
		t.Fatalf("unexpected heightmap progress/size: calls=%d %dx%d", progressCalls, grid.Cols, grid.Rows)
	}

	delta, newWCOZ := controller.ComputeTLSOffset(-30.0, -32.5, -10.0)
	if math.Abs(delta-(-2.5)) > 1e-6 || math.Abs(newWCOZ-(-12.5)) > 1e-6 {
		t.Fatalf("ComputeTLSOffset got delta=%.3f newWCOZ=%.3f", delta, newWCOZ)
	}

	// SendRealtime overrides and jog cancel
	for _, b := range []byte{
		controller.CmdJogCancel,
		controller.CmdFeedReset,
		controller.CmdFeedCoarseInc,
		controller.CmdSpindleReset,
	} {
		if err := ctrl.SendRealtime("s1", b); err != nil {
			t.Fatalf("SendRealtime(0x%02x) error: %v", b, err)
		}
	}
}

func TestProbeCornerFailureAndCompleteToolChangeReZero(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ft.probeHandler = func(_ string) string {
		return "[PRB:0.000,0.000,0.000:0]"
	}
	ctrl := controller.New(ft)
	_ = ctrl.AcquireLock("s1")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	_, err := ctrl.ProbeCorner(ctx, "s1", controller.ProbeCornerConfig{
		Corner:          controller.CornerTR,
		ProbeDiameterMM: 6.35,
		MaxTravelMM:     20,
		FeedMMPerMin:    100,
	})
	if err == nil {
		t.Fatal("expected ProbeCorner error when [PRB:...:0] reports no contact")
	}

	ft.probeHandler = func(_ string) string {
		return "[PRB:0.000,0.000,-12.500:1]"
	}
	m6Ch := make(chan struct{}, 1)
	ctrl.OnEvent(func(ev controller.Event) {
		if ev.Type == controller.EventToolChange {
			select {
			case m6Ch <- struct{}{}:
			default:
			}
		}
	})
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- ctrl.StreamLines(ctx, "s1", []string{"G0 X10 Y10", "T2 M6", "G1 X20 Y20 F500"})
	}()
	select {
	case <-m6Ch:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for M6 tool change")
	}

	if err := ctrl.CompleteToolChangeReZero(ctx, "s1", controller.ProbeZConfig{
		MaxTravelMM:  25,
		FeedMMPerMin: 100,
		RetractMM:    5,
	}, 15, machine.Axes{X: 40, Y: 50}, 14000); err != nil {
		t.Fatalf("CompleteToolChangeReZero error = %v", err)
	}
	if err := <-streamErr; err != nil {
		t.Fatalf("StreamLines after CompleteToolChangeReZero error = %v", err)
	}
}

func TestCompleteToolChangeManual(t *testing.T) {
	ft := newFakeGrbl()
	defer ft.Close()
	ctrl := controller.New(ft)
	_ = ctrl.AcquireLock("s1")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	m6Ch := make(chan struct{}, 1)
	ctrl.OnEvent(func(ev controller.Event) {
		if ev.Type == controller.EventToolChange {
			select {
			case m6Ch <- struct{}{}:
			default:
			}
		}
	})
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- ctrl.StreamLines(ctx, "s1", []string{"G0 X10 Y10", "T2 M6", "G1 X20 Y20 F500"})
	}()
	select {
	case <-m6Ch:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for M6 tool change")
	}

	if err := ctrl.CompleteToolChangeManual(ctx, "s1", 1.0, 15, machine.Axes{X: 40, Y: 50}, 14000); err != nil {
		t.Fatalf("CompleteToolChangeManual error = %v", err)
	}
	if err := <-streamErr; err != nil {
		t.Fatalf("StreamLines after CompleteToolChangeManual error = %v", err)
	}
	_ = ft
}
