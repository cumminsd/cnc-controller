package tool

import (
	"path/filepath"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/cam"
)

func TestFileStoreInitializesDefaultLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	tools, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(tools) < 20 {
		t.Fatalf("expected comprehensive pre-defined tool library (>=20), got %d", len(tools))
	}

	seenTypes := map[cam.ToolType]bool{}
	seenIDs := map[string]bool{}
	for _, tl := range tools {
		if tl.ID == "" || tl.Name == "" {
			t.Fatalf("tool missing id or name: %+v", tl)
		}
		if seenIDs[tl.ID] {
			t.Fatalf("duplicate default tool id %q", tl.ID)
		}
		seenIDs[tl.ID] = true
		if tl.DiameterMM <= 0 {
			t.Fatalf("tool %q has non-positive diameter %.3f", tl.ID, tl.DiameterMM)
		}
		if tl.FeedMMMin <= 0 || tl.PlungeMMMin <= 0 {
			t.Fatalf("tool %q has non-positive feed/plunge: %+v", tl.ID, tl)
		}
		seenTypes[tl.Type] = true
	}

	for _, reqType := range []cam.ToolType{cam.ToolFlat, cam.ToolBall, cam.ToolVBit, cam.ToolSurfacing, cam.ToolDrill} {
		if !seenTypes[reqType] {
			t.Errorf("default tool library missing tool type %q", reqType)
		}
	}
}

func TestFileStoreSaveReloadAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	custom := ToolDefinition{
		ID: "custom-o-flute",
		Tool: cam.Tool{
			Number:        99,
			Name:          "1/4\" Single-O Flute Acrylic",
			Type:          cam.ToolFlat,
			DiameterMM:    6.35,
			FluteLengthMM: 19,
			StepdownMM:    2.0,
			StepoverPct:   40,
			FeedMMMin:     1800,
			PlungeMMMin:   400,
			SpindleRPM:    18000,
		},
		Flutes:   1,
		Material: "Carbide",
	}
	if err := store.Save(custom); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	reloaded, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore(reload) error = %v", err)
	}
	list, err := reloaded.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	found := false
	for _, tl := range list {
		if tl.ID == custom.ID {
			found = true
			if tl.Name != custom.Name || tl.Flutes != 1 {
				t.Fatalf("reloaded tool mismatch: %+v", tl)
			}
		}
	}
	if !found {
		t.Fatalf("saved tool %q not found after reload", custom.ID)
	}

	if err := reloaded.Delete(custom.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := reloaded.Delete("does-not-exist"); err == nil {
		t.Fatalf("expected error deleting non-existent tool")
	}
}

func TestFileStoreValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	if err := store.Save(ToolDefinition{}); err == nil {
		t.Fatalf("expected error for missing id/name")
	}
	if err := store.Save(ToolDefinition{
		ID:   "bad-diam",
		Tool: cam.Tool{Name: "Bad", Type: cam.ToolFlat, DiameterMM: 0},
	}); err == nil {
		t.Fatalf("expected error for non-positive diameter")
	}
	if err := store.Save(ToolDefinition{
		ID:   "bad-type",
		Tool: cam.Tool{Name: "Bad Type", Type: "laser-beam", DiameterMM: 3},
	}); err == nil {
		t.Fatalf("expected error for invalid tool type")
	}
}
