package config_test

import (
	"path/filepath"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/config"
)

func TestSettingsStoreDefaultsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := config.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	got := store.Get()
	if got.Theme != config.ThemeDark || got.Window.Width != 1280 || got.Window.Height != 800 {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	updated := config.AppSettings{
		Theme: config.ThemeLight,
		Window: config.WindowGeometry{
			Width:       1440,
			Height:      900,
			X:           120,
			Y:           80,
			HasPosition: true,
		},
	}
	if err := store.Update(updated); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	reloaded, err := config.NewStore(path)
	if err != nil {
		t.Fatalf("reload NewStore() error = %v", err)
	}
	gotReloaded := reloaded.Get()
	if gotReloaded.Theme != updated.Theme || gotReloaded.Window != updated.Window {
		t.Fatalf("reloaded = %+v, want %+v", gotReloaded, updated)
	}

	if err := store.UpdateLastDir("gcode", "/tmp/cnc-jobs"); err != nil {
		t.Fatalf("UpdateLastDir() error = %v", err)
	}
	if err := store.Update(updated); err != nil {
		t.Fatalf("Update() after UpdateLastDir error = %v", err)
	}
	if gotDir := store.Get().LastDirs["gcode"]; gotDir != "/tmp/cnc-jobs" {
		t.Fatalf("LastDirs[gcode] = %q, want /tmp/cnc-jobs", gotDir)
	}

	if err := store.UpdateLastConnection(&config.LastConnectionSettings{
		ProfileID:   "virtual-grbl-sim",
		Kind:        "tcp",
		Target:      "127.0.0.1:2323",
		BaudRate:    115200,
		AutoConnect: true,
	}); err != nil {
		t.Fatalf("UpdateLastConnection() error = %v", err)
	}
	reloaded2, err := config.NewStore(path)
	if err != nil {
		t.Fatalf("reload2 NewStore() error = %v", err)
	}
	lc := reloaded2.Get().LastConnection
	if lc == nil || !lc.AutoConnect || lc.Target != "127.0.0.1:2323" {
		t.Fatalf("unexpected LastConnection after reload: %+v", lc)
	}

	if err := store.Update(config.AppSettings{Theme: "neon"}); err == nil {
		t.Fatal("expected error for invalid theme")
	}
	if err := store.Update(config.AppSettings{Theme: config.ThemeDark, Window: config.WindowGeometry{Width: 100, Height: 100}}); err == nil {
		t.Fatal("expected error for too-small window dimensions")
	}
}
