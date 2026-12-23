package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

// MachineProfile stores reusable machine geometry, connection, and safety settings.
type MachineProfile struct {
	ID                  string               `json:"id"`
	Name                string               `json:"name"`
	ConnectionKind      string               `json:"connectionKind"` // "serial" or "tcp"
	Target              string               `json:"target"`
	BaudRate            int                  `json:"baudRate"`
	HeadType            machine.ToolHeadType `json:"headType"`
	AxesCount           int                  `json:"axesCount"`
	Limits              machine.Limits       `json:"limits"`
	SafeZ               float64              `json:"safeZ"`
	MaxFeedMMMin        float64              `json:"maxFeedMmPerMin"`
	ProbePlateThickness float64              `json:"probePlateThickness"`
	TLSPosition         machine.Axes         `json:"tlsPosition"`
}

// Store abstracts machine profile persistence.
type Store interface {
	List() ([]MachineProfile, error)
	Save(p MachineProfile) error
	Delete(id string) error
}

// FileStore persists MachineProfiles in a JSON file.
type FileStore struct {
	mu       sync.Mutex
	path     string
	profiles []MachineProfile
}

// NewFileStore opens or initializes a JSON-backed machine profile store at path.
func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		return nil, fmt.Errorf("profile store path is required")
	}
	fs := &FileStore{path: path}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &fs.profiles); err != nil {
			return nil, fmt.Errorf("parse profiles %s: %w", path, err)
		}
		return fs, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read profiles %s: %w", path, err)
	}

	fs.profiles = defaultProfiles()
	if err := fs.persistLocked(); err != nil {
		return nil, err
	}
	return fs, nil
}

func defaultProfiles() []MachineProfile {
	return []MachineProfile{
		{
			ID:                  "virtual-grbl-sim",
			Name:                "Virtual GRBL Simulator (TCP)",
			ConnectionKind:      "tcp",
			Target:              "127.0.0.1:2323",
			BaudRate:            115200,
			HeadType:            machine.HeadSpindle,
			AxesCount:           4,
			SafeZ:               15,
			MaxFeedMMMin:        3000,
			ProbePlateThickness: 12.7,
			Limits: machine.Limits{
				Enabled: true,
				Min:     machine.Axes{X: 0, Y: 0, Z: -100},
				Max:     machine.Axes{X: 300, Y: 300, Z: 50},
			},
		},
		{
			ID:                  "default-3axis-usb",
			Name:                "Default 3-Axis Router (USB)",
			ConnectionKind:      "serial",
			Target:              "/dev/ttyUSB0",
			BaudRate:            115200,
			HeadType:            machine.HeadSpindle,
			AxesCount:           3,
			SafeZ:               15,
			MaxFeedMMMin:        2500,
			ProbePlateThickness: 12.7,
			Limits: machine.Limits{
				Enabled: true,
				Min:     machine.Axes{X: 0, Y: 0, Z: -90},
				Max:     machine.Axes{X: 300, Y: 300, Z: 20},
			},
		},
	}
}

// List returns a copy of all stored profiles.
func (s *FileStore) List() ([]MachineProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]MachineProfile, len(s.profiles))
	copy(out, s.profiles)
	return out, nil
}

// Save validates and upserts p into the store.
func (s *FileStore) Save(p MachineProfile) error {
	if p.ID == "" || p.Name == "" {
		return fmt.Errorf("profile id and name are required")
	}
	if p.AxesCount == 0 {
		p.AxesCount = 3
	}
	if p.AxesCount < 3 || p.AxesCount > 6 {
		return fmt.Errorf("axesCount must be between 3 and 6, got %d", p.AxesCount)
	}
	if p.HeadType == "" {
		p.HeadType = machine.HeadSpindle
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	replaced := false
	for i := range s.profiles {
		if s.profiles[i].ID == p.ID {
			s.profiles[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		s.profiles = append(s.profiles, p)
	}
	return s.persistLocked()
}

// Delete removes a profile by ID.
func (s *FileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.profiles {
		if s.profiles[i].ID == id {
			s.profiles = append(s.profiles[:i], s.profiles[i+1:]...)
			return s.persistLocked()
		}
	}
	return fmt.Errorf("profile %q not found", id)
}

func (s *FileStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create profile dir: %w", err)
	}
	data, err := json.MarshalIndent(s.profiles, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal profiles: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("write profiles: %w", err)
	}
	return nil
}
