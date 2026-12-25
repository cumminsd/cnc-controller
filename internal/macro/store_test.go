package macro

import (
	"path/filepath"
	"testing"
)

func TestFileStoreDefaultsSaveAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "macros.json")
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	list, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected default macros")
	}

	m := Macro{ID: "custom-zero", Name: "Zero Z Quick", GCode: "G10 L20 P0 Z0"}
	if err := store.Save(m); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	reloaded, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("reload NewFileStore() error = %v", err)
	}
	list2, err := reloaded.List()
	if err != nil {
		t.Fatalf("List() after reload error = %v", err)
	}
	found := false
	for _, item := range list2 {
		if item.ID == m.ID && item.GCode == m.GCode {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved macro %q not found after reload", m.ID)
	}

	if err := reloaded.Delete(m.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := reloaded.Delete("missing"); err == nil {
		t.Fatal("expected error deleting missing macro")
	}
}

func TestFileStoreValidation(t *testing.T) {
	store, err := NewFileStore(filepath.Join(t.TempDir(), "macros.json"))
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	if err := store.Save(Macro{ID: "", Name: "No ID", GCode: "G0 X0"}); err == nil {
		t.Fatal("expected error for missing id")
	}
	if err := store.Save(Macro{ID: "no-code", Name: "No Code", GCode: ""}); err == nil {
		t.Fatal("expected error for missing gcode")
	}
}
