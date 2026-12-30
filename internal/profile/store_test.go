package profile_test

import (
	"path/filepath"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/profile"
)

func TestFileStoreCRUDAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	store, err := profile.NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	// Default profiles should be seeded automatically on first creation.
	initial, err := store.List()
	if err != nil || len(initial) == 0 {
		t.Fatalf("List() = (%v, %v), want non-empty defaults", initial, err)
	}

	// Save a new profile.
	custom := profile.MachineProfile{
		ID:                  "shapeoko-wood",
		Name:                "Shapeoko 4 (Hardwood)",
		ConnectionKind:      "serial",
		Target:              "/dev/ttyACM0",
		BaudRate:            115200,
		HeadType:            machine.HeadSpindle,
		AxesCount:           3,
		SafeZ:               15,
		MaxFeedMMMin:        2500,
		ProbePlateThickness: 12.7,
		ZeroMethod:          "feeler-gauge",
		Limits: machine.Limits{
			Enabled: true,
			Min:     machine.Axes{X: 0, Y: 0, Z: -95},
			Max:     machine.Axes{X: 440, Y: 440, Z: 0},
		},
	}
	if err := store.Save(custom); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Reload from disk to confirm persistence.
	reloaded, err := profile.NewFileStore(path)
	if err != nil {
		t.Fatalf("reload NewFileStore() error = %v", err)
	}
	list, err := reloaded.List()
	if err != nil {
		t.Fatalf("reloaded List() error = %v", err)
	}
	found := false
	for _, p := range list {
		if p.ID == "shapeoko-wood" && p.SafeZ == 15 && p.ZeroMethod == "feeler-gauge" {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved profile not found after reload: %+v", list)
	}

	// Delete the custom profile.
	if err := reloaded.Delete("shapeoko-wood"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := reloaded.Delete("nonexistent"); err == nil {
		t.Fatal("expected error deleting nonexistent profile")
	}

	// Validation: empty name or invalid axes count fails fast.
	if err := store.Save(profile.MachineProfile{ID: "bad"}); err == nil {
		t.Fatal("expected error for missing Name")
	}
	if err := store.Save(profile.MachineProfile{ID: "bad", Name: "Bad", AxesCount: 2}); err == nil {
		t.Fatal("expected error for AxesCount < 3")
	}
}
