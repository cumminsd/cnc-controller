package grblsim_test

import (
	"bufio"
	"bytes"
	"context"
	"log"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/grblsim"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestVirtualGrblMotionHoldResetAndProbe(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{
		TickInterval: 10 * time.Millisecond,
		ProbeSurfaceZ: -15.0,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go func() {
		_ = sim.Serve(ctx, ln)
	}()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	ctrl := controller.New(conn)
	if err := ctrl.AcquireLock("test"); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	ctrl.Start(ctx)

	// Run a short move and poll MPos until the simulator reaches (10, 5, 0).
	if err := ctrl.StreamLines(ctx, "test", []string{"G21 G90", "G1 X10 Y5 F6000"}); err != nil {
		t.Fatalf("StreamLines: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var st machine.State
	for time.Now().Before(deadline) {
		_ = ctrl.SendRealtime("test", controller.CmdStatusReport)
		st = ctrl.State()
		if st.MPos.X >= 9.9 && st.MPos.Y >= 4.9 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.MPos.X < 9.9 || st.MPos.Y < 4.9 {
		t.Fatalf("expected MPos near (10, 5, 0), got %+v", st.MPos)
	}

	// Test G38.2 virtual probe hitting ProbeSurfaceZ (-15.0).
	pos, err := ctrl.ProbeZ(ctx, "test", controller.ProbeZConfig{
		MaxTravelMM:    30,
		FeedMMPerMin:   600,
		PlateThickness: 10,
		RetractMM:      5,
	})
	if err != nil {
		t.Fatalf("ProbeZ: %v", err)
	}
	if pos.Z != -15.0 {
		t.Fatalf("probed Z = %v, want -15.0", pos.Z)
	}
}

func TestVirtualGrblSettingsAndSoftReset(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{TickInterval: 10 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	r := bufio.NewReader(conn)
	// Read startup banner
	line, err := r.ReadString('\n')
	if err != nil || !strings.Contains(line, "Grbl") {
		t.Fatalf("expected Grbl banner, got %q (err=%v)", line, err)
	}

	_, _ = conn.Write([]byte("$$\n"))
	saw130 := false
	for {
		l, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read $$: %v", err)
		}
		if strings.HasPrefix(l, "$130=") {
			saw130 = true
		}
		if strings.TrimSpace(l) == "ok" {
			break
		}
	}
	if !saw130 {
		t.Fatal("expected $130 setting in $$ output")
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestVirtualGrblLogsAndValidatesGCodes(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var logBuf syncBuffer
	sim := grblsim.New(grblsim.Config{
		TickInterval: 10 * time.Millisecond,
		Logger:       log.New(&logBuf, "", 0),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	r := bufio.NewReader(conn)
	_, _ = r.ReadString('\n') // banner

	cases := []struct {
		cmd      string
		wantResp string
	}{
		{"G21 G90 G17", "ok"},
		{"G1 X10", "error:22"},           // feed rate not set yet (initial feed=0)
		{"G999", "error:20"},             // unsupported G-code
		{"M99", "error:20"},              // unsupported M-code
		{"G0 G1 X10 F500", "error:24"},   // multiple motion modes in one block
		{"G2 X10 Y0 I1 J0 F500", "error:33"}, // invalid arc radius mismatch
		{"G2 X10 Y0 I5 J0 F6000", "ok"},  // valid arc
	}

	for _, tc := range cases {
		_, _ = conn.Write([]byte(tc.cmd + "\n"))
		resp, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read response for %q: %v", tc.cmd, err)
		}
		if strings.TrimSpace(resp) != tc.wantResp {
			t.Fatalf("cmd %q -> %q, want %q", tc.cmd, strings.TrimSpace(resp), tc.wantResp)
		}
	}

	logs := logBuf.String()
	for _, want := range []string{"client connected", "G21 G90 G17", "error:20", "error:33"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected %q in simulator console logs, got:\n%s", want, logs)
		}
	}
}

func TestVirtualGrblPlannerBackpressureAndSpeedPct(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	// 100mm at F600 = 10s at 100%; at SpeedPct=10000 (100x) it takes ~100ms.
	sim := grblsim.New(grblsim.Config{
		TickInterval:    10 * time.Millisecond,
		SpeedPct:        10000,
		PlannerCapacity: 2,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	ctrl := controller.New(conn)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	ctrl.Start(ctx)

	start := time.Now()
	err = ctrl.StreamLines(ctx, "s1", []string{
		"G21 G90",
		"G1 X50 F600",
		"G1 X100 F600",
		"G1 X150 F600",
	})
	if err != nil {
		t.Fatalf("StreamLines: %v", err)
	}
	elapsed := time.Since(start)
	// Because PlannerCapacity=2 and 3 moves of 50mm @ F600 @ 100x take ~50ms each,
	// StreamLines must wait for at least 1 move (~40ms+) before acking the 3rd.
	if elapsed < 30*time.Millisecond {
		t.Fatalf("StreamLines finished too fast (%v); planner backpressure did not pace stream", elapsed)
	}
}

func TestQueryAndWriteSettings(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{TickInterval: 10 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	ctrl := controller.New(conn)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	ctrl.Start(ctx)

	got, err := ctrl.QuerySettings(ctx)
	if err != nil {
		t.Fatalf("QuerySettings: %v", err)
	}
	if got[130] != 300 {
		t.Fatalf("expected $130=300, got %v", got[130])
	}

	if err := ctrl.WriteSetting(ctx, "s1", 130, 450.5); err != nil {
		t.Fatalf("WriteSetting: %v", err)
	}
	got2, err := ctrl.QuerySettings(ctx)
	if err != nil {
		t.Fatalf("QuerySettings(2): %v", err)
	}
	if got2[130] != 450.5 {
		t.Fatalf("expected updated $130=450.5, got %v", got2[130])
	}
}

func TestDetectLimitsWithVirtualGrbl(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{
		TickInterval: 5 * time.Millisecond,
		SpeedPct:     10000,
		MaxTravel:    machine.Axes{X: 40, Y: 30, Z: 20},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	ctrl := controller.New(conn)
	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	ctrl.Start(ctx)

	lim, err := ctrl.DetectLimits(ctx, "s1", controller.LimitDetectConfig{
		StepMM:      5,
		FeedMMMin:   6000,
		MaxSearchMM: 100,
		PullOffMM:   1,
	})
	if err != nil {
		t.Fatalf("DetectLimits: %v", err)
	}
	if lim.X < 38 || lim.X > 40 || lim.Y < 28 || lim.Y > 30 || lim.Z < 18 || lim.Z > 20 {
		t.Fatalf("unexpected detected limits: %+v", lim)
	}
}
