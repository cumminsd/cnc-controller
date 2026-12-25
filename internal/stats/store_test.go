package stats_test

import (
	"path/filepath"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/stats"
)

func TestStatsStoreRoundTripAndMaintenance(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stats.json")
	st, err := stats.NewFileStore(p)
	if err != nil {
		t.Fatalf("NewFileStore error: %v", err)
	}
	if err := st.RecordJob(stats.JobEntry{
		FileName:    "test.nc",
		Lines:       120,
		DurationSec: 45.5,
		Status:      "completed",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordAlarm(stats.AlarmEntry{Code: 1, Message: "Hard limit"}); err != nil {
		t.Fatal(err)
	}
	if err := st.ResetMaintenance("spindle-bearings"); err != nil {
		t.Fatal(err)
	}

	st2, err := stats.NewFileStore(p)
	if err != nil {
		t.Fatal(err)
	}
	snap := st2.Snapshot()
	if len(snap.Jobs) != 1 || snap.Jobs[0].FileName != "test.nc" {
		t.Fatalf("unexpected jobs: %+v", snap.Jobs)
	}
	if len(snap.Alarms) != 1 || snap.Alarms[0].Code != 1 {
		t.Fatalf("unexpected alarms: %+v", snap.Alarms)
	}
	if snap.TotalRunHours <= 0 {
		t.Fatalf("expected positive TotalRunHours, got %v", snap.TotalRunHours)
	}
}
