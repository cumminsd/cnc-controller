package controller_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
)

func TestDetectLimitsRequiresSessionLock(t *testing.T) {
	tr := newFakeGrbl()
	defer tr.Close()
	ctrl := controller.New(tr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctrl.Start(ctx)

	if err := ctrl.AcquireLock("owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.DetectLimits(ctx, "intruder", controller.LimitDetectConfig{}); err == nil {
		t.Fatal("expected DetectLimits to reject non-owner session")
	}
}

func TestDetectLimitsRestoresLimitsOnHomingFailure(t *testing.T) {
	tr := newFakeGrbl()
	defer tr.Close()
	tr.settingsReply = "$20=1\n$21=1\n$27=2.0\n"
	tr.injectError["$H"] = "error:8"

	ctrl := controller.New(tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.DetectLimits(ctx, "s1", controller.LimitDetectConfig{}); err == nil || !strings.Contains(err.Error(), "homing") {
		t.Fatalf("expected homing failure, got: %v", err)
	}

	tr.mu.Lock()
	cmds := append([]string(nil), tr.sentCommands...)
	tr.mu.Unlock()
	joined := strings.Join(cmds, "\n")
	if !strings.Contains(joined, "$20=0") || !strings.Contains(joined, "$20=1") || !strings.Contains(joined, "$21=1") {
		t.Fatalf("expected $20/$21 to be disabled and restored on failure, got:\n%s", joined)
	}
}

func TestDetectLimitsMeasuresAndWritesTravelSettings(t *testing.T) {
	tr := newFakeGrbl()
	defer tr.Close()
	tr.settingsReply = "$20=1\n$21=0\n$27=2.0\n"

	var posMu sync.Mutex
	var xPos, yPos, zPos float64
	var pins string

	tr.statusHandler = func() string {
		posMu.Lock()
		defer posMu.Unlock()
		if pins != "" {
			return fmt.Sprintf("<Idle|MPos:%.3f,%.3f,%.3f|FS:0,0|Pn:%s>\n", xPos, yPos, zPos, pins)
		}
		return fmt.Sprintf("<Idle|MPos:%.3f,%.3f,%.3f|FS:0,0>\n", xPos, yPos, zPos)
	}

	tr.commandHook = func(cmd string) {
		posMu.Lock()
		defer posMu.Unlock()
		switch {
		case strings.HasPrefix(cmd, "$J=G91 G21 Z-10"):
			zPos -= 10
			if zPos <= -20 {
				pins = "Z"
			}
		case strings.HasPrefix(cmd, "$J=G91 G21 X10"):
			xPos += 10
			if xPos >= 30 {
				pins = "X"
			}
		case strings.HasPrefix(cmd, "$J=G91 G21 Y10"):
			yPos += 10
			if yPos >= 40 {
				pins = "Y"
			}
		case strings.HasPrefix(cmd, "$J=G90 G53"):
			pins = ""
		}
	}

	ctrl := controller.New(tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctrl.Start(ctx)

	if err := ctrl.AcquireLock("s1"); err != nil {
		t.Fatal(err)
	}
	got, err := ctrl.DetectLimits(ctx, "s1", controller.LimitDetectConfig{
		StepMM:      10,
		FeedMMMin:   1000,
		MaxSearchMM: 100,
		PullOffMM:   2,
	})
	if err != nil {
		t.Fatalf("DetectLimits() error = %v", err)
	}
	if got.Z != 18 || got.X != 28 || got.Y != 38 {
		t.Fatalf("unexpected DetectedLimits: %+v (want X:28 Y:38 Z:18)", got)
	}

	tr.mu.Lock()
	joined := strings.Join(tr.sentCommands, "\n")
	tr.mu.Unlock()
	for _, want := range []string{"$130=28", "$131=38", "$132=18", "$20=1", "$21=0"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in sent commands:\n%s", want, joined)
		}
	}
}
