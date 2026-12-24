package controller_test

import (
	"math"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestParseStatusReport(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantStat  machine.Status
		wantMPos  machine.Axes
		wantWCO   machine.Axes
		wantFeed  float64
		wantRPM   float64
		wantAlarm int
		wantErr   bool
	}{
		{
			name:     "3-axis Idle with MPos FS and WCO",
			line:     "<Idle|MPos:10.500,-20.250,5.000|FS:500,12000|WCO:10.000,-20.000,0.000>",
			wantStat: machine.StatusIdle,
			wantMPos: machine.Axes{X: 10.5, Y: -20.25, Z: 5},
			wantWCO:  machine.Axes{X: 10, Y: -20, Z: 0},
			wantFeed: 500,
			wantRPM:  12000,
		},
		{
			name:     "6-axis Run report from grblHAL",
			line:     "<Run|MPos:1.0,2.0,3.0,90.0,45.0,15.0|FS:1200,8000>",
			wantStat: machine.StatusRun,
			wantMPos: machine.Axes{X: 1, Y: 2, Z: 3, A: 90, B: 45, C: 15},
			wantFeed: 1200,
			wantRPM:  8000,
		},
		{
			name:     "Hold with substate Hold:0",
			line:     "<Hold:0|MPos:0,0,0|F:0>",
			wantStat: machine.StatusHold,
			wantMPos: machine.Axes{},
		},
		{
			name:    "not a status report",
			line:    "ok",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := controller.ParseStatusReport(tc.line)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseStatusReport() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if rep.Status != tc.wantStat {
				t.Fatalf("Status = %v, want %v", rep.Status, tc.wantStat)
			}
			if !rep.MPos.EqualApprox(tc.wantMPos, 1e-6) {
				t.Fatalf("MPos = %+v, want %+v", rep.MPos, tc.wantMPos)
			}
			if rep.HasWCO && !rep.WCO.EqualApprox(tc.wantWCO, 1e-6) {
				t.Fatalf("WCO = %+v, want %+v", rep.WCO, tc.wantWCO)
			}
			if math.Abs(rep.FeedRate-tc.wantFeed) > 1e-6 || math.Abs(rep.SpindleRPM-tc.wantRPM) > 1e-6 {
				t.Fatalf("FS = (%v, %v), want (%v, %v)", rep.FeedRate, rep.SpindleRPM, tc.wantFeed, tc.wantRPM)
			}
		})
	}
}

func TestParseSettingAndProbe(t *testing.T) {
	id, val, ok := controller.ParseSetting("$130=300.000")
	if !ok || id != 130 || math.Abs(val-300.0) > 1e-6 {
		t.Fatalf("ParseSetting() = (%d, %v, %v)", id, val, ok)
	}

	pos, success, ok := controller.ParseProbe("[PRB:12.500,-5.000,-18.250:1]")
	if !ok || !success || !pos.EqualApprox(machine.Axes{X: 12.5, Y: -5, Z: -18.25}, 1e-6) {
		t.Fatalf("ParseProbe() = (%+v, %v, %v)", pos, success, ok)
	}

	rep, err := controller.ParseStatusReport("<Idle|MPos:0.000,0.000,0.000|FS:0,0|Pn:XZ>")
	if err != nil || rep.Pins != "XZ" {
		t.Fatalf("ParseStatusReport Pn = (%+v, %v)", rep, err)
	}
}

func TestDescribeAlarmAndError(t *testing.T) {
	if msg := controller.DescribeAlarm(1); msg == "" {
		t.Fatal("expected non-empty alarm 1 description")
	}
	if msg := controller.DescribeError(20); msg == "" {
		t.Fatal("expected non-empty error 20 description")
	}
}
