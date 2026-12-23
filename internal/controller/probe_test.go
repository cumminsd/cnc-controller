package controller_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestProbeZSuccessAndFailure(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()
	fake.probeReply = "[PRB:10.000,20.000,-18.500:1]"

	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = ctrl.AcquireLock("s1")
	ctrl.Start(ctx)

	pos, err := ctrl.ProbeZ(ctx, "s1", controller.ProbeZConfig{
		MaxTravelMM:    30,
		FeedMMPerMin:   100,
		PlateThickness: 12.7,
		RetractMM:      5.0,
	})
	if err != nil {
		t.Fatalf("ProbeZ() error = %v", err)
	}
	if !pos.EqualApprox(machine.Axes{X: 10, Y: 20, Z: -18.5}, 1e-6) {
		t.Fatalf("ProbeZ() pos = %+v", pos)
	}

	fake.mu.Lock()
	cmds := strings.Join(fake.sentCommands, "\n")
	fake.mu.Unlock()
	if !strings.Contains(cmds, "G10 L20 P1 Z12.700") {
		t.Fatalf("expected G10 L20 P1 Z12.700 in commands, got:\n%s", cmds)
	}

	// Failure case: probe did not contact (:0)
	fake.probeReply = "[PRB:10.000,20.000,-30.000:0]"
	if _, err := ctrl.ProbeZ(ctx, "s1", controller.ProbeZConfig{
		MaxTravelMM:    30,
		FeedMMPerMin:   100,
		PlateThickness: 12.7,
		RetractMM:      5.0,
	}); err == nil {
		t.Fatal("expected error when probe reports :0 (no contact)")
	}
}

func TestSafeGoToXYZeroRetractsZFirst(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()

	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = ctrl.AcquireLock("s1")
	ctrl.Start(ctx)

	if err := ctrl.SafeGoToXYZero(ctx, "s1", 15.0); err != nil {
		t.Fatalf("SafeGoToXYZero() error = %v", err)
	}

	fake.mu.Lock()
	cmds := append([]string(nil), fake.sentCommands...)
	fake.mu.Unlock()

	if len(cmds) < 2 {
		t.Fatalf("expected at least 2 commands, got %v", cmds)
	}
	if !strings.Contains(cmds[0], "Z15.000") || !strings.Contains(cmds[1], "X0 Y0") {
		t.Fatalf("expected Z retract before X0 Y0 rapid, got %v", cmds)
	}
}

func TestComputeTLSOffsetMath(t *testing.T) {
	// Stock top at MPos.Z = -30.0 (so initial WCO.Z = -30.0).
	// Tool 1 touched fixed TLS at MPos.Z = -40.0.
	// Tool 2 is 5mm longer -> touches TLS at MPos.Z = -35.0.
	// New WCO.Z must be -25.0 so WPos.Z=0 is still at the stock top.
	delta, newWCOZ := controller.ComputeTLSOffset(-40.0, -35.0, -30.0)
	if math.Abs(delta-5.0) > 1e-6 || math.Abs(newWCOZ-(-25.0)) > 1e-6 {
		t.Fatalf("longer tool: got (delta=%v, newWCOZ=%v), want (5.0, -25.0)", delta, newWCOZ)
	}

	// Tool 3 is 3.5mm shorter -> touches TLS at MPos.Z = -43.5.
	delta2, newWCOZ2 := controller.ComputeTLSOffset(-40.0, -43.5, -30.0)
	if math.Abs(delta2-(-3.5)) > 1e-6 || math.Abs(newWCOZ2-(-33.5)) > 1e-6 {
		t.Fatalf("shorter tool: got (delta=%v, newWCOZ=%v), want (-3.5, -33.5)", delta2, newWCOZ2)
	}
}
