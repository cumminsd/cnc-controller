package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Theme identifies the UI color theme.
type Theme string

const (
	ThemeDark  Theme = "dark"
	ThemeLight Theme = "light"
)

// WindowGeometry stores the desktop window size and screen position.
type WindowGeometry struct {
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	X           int  `json:"x"`
	Y           int  `json:"y"`
	HasPosition bool `json:"hasPosition"`
}

// LastConnectionSettings stores the last-connected machine parameters for auto-reconnect.
type LastConnectionSettings struct {
	ProfileID   string `json:"profileId,omitempty"`
	Kind        string `json:"kind"`
	Target      string `json:"target"`
	BaudRate    int    `json:"baudRate"`
	AutoConnect bool   `json:"autoConnect"`
}

// AppSettings holds persisted user preferences and window geometry.
type AppSettings struct {
	Theme          Theme                   `json:"theme"`
	Window         WindowGeometry          `json:"window"`
	LastDirs       map[string]string       `json:"lastDirs,omitempty"`
	LastConnection *LastConnectionSettings `json:"lastConnection,omitempty"`
}

// Store persists AppSettings in an OS-standard configuration file.
type Store struct {
	mu       sync.Mutex
	path     string
	settings AppSettings
}

// DefaultSettings returns initial AppSettings.
func DefaultSettings() AppSettings {
	return AppSettings{
		Theme: ThemeDark,
		Window: WindowGeometry{
			Width:  1280,
			Height: 800,
		},
	}
}

// UserConfigPath returns the OS-standard path for a config file (e.g., ~/.config/cnc-controller/<name>).
func UserConfigPath(filename string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(base, "cnc-controller", filename), nil
}

// NewStore opens or initializes AppSettings at path.
func NewStore(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("settings store path is required")
	}
	s := &Store{
		path:     path,
		settings: DefaultSettings(),
	}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &s.settings); err != nil {
			return nil, fmt.Errorf("parse settings %s: %w", path, err)
		}
		if err := validate(s.settings); err != nil {
			return nil, err
		}
		return s, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read settings %s: %w", path, err)
	}

	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func validate(cfg AppSettings) error {
	if cfg.Theme != ThemeDark && cfg.Theme != ThemeLight {
		return fmt.Errorf("invalid theme %q: must be dark or light", cfg.Theme)
	}
	if cfg.Window.Width < 640 || cfg.Window.Height < 480 {
		return fmt.Errorf("window dimensions %dx%d must be at least 640x480", cfg.Window.Width, cfg.Window.Height)
	}
	return nil
}

// Get returns a snapshot of the current settings.
func (s *Store) Get() AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// Update validates and persists new settings.
func (s *Store) Update(next AppSettings) error {
	if err := validate(next); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if next.LastDirs == nil {
		next.LastDirs = s.settings.LastDirs
	}
	if next.LastConnection == nil {
		next.LastConnection = s.settings.LastConnection
	}
	s.settings = next
	return s.persistLocked()
}

// UpdateLastConnection persists the last-connected machine parameters.
func (s *Store) UpdateLastConnection(conn *LastConnectionSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.LastConnection = conn
	return s.persistLocked()
}

// UpdateLastDir persists the last-used directory for a file category (e.g. "design", "gcode", "eeprom").
func (s *Store) UpdateLastDir(category, dir string) error {
	if category == "" || dir == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.LastDirs == nil {
		s.settings.LastDirs = make(map[string]string)
	}
	s.settings.LastDirs[category] = dir
	return s.persistLocked()
}

func (s *Store) persistLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(s.settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp settings: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp settings: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod temp settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp settings: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename settings: %w", err)
	}
	return nil
}
