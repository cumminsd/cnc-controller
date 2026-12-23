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
	if reloaded.Get() != updated {
		t.Fatalf("reloaded = %+v, want %+v", reloaded.Get(), updated)
	}

	if err := store.Update(config.AppSettings{Theme: "neon"}); err == nil {
		t.Fatal("expected error for invalid theme")
	}
	if err := store.Update(config.AppSettings{Theme: config.ThemeDark, Window: config.WindowGeometry{Width: 100, Height: 100}}); err == nil {
		t.Fatal("expected error for too-small window dimensions")
	}
}
