package macro

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Macro represents a user-defined G-code snippet with optional variable placeholders.
type Macro struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	GCode string `json:"gcode"`
}

// Store abstracts macro persistence.
type Store interface {
	List() ([]Macro, error)
	Save(m Macro) error
	Delete(id string) error
}

// FileStore persists Macros in a JSON file.
type FileStore struct {
	mu     sync.Mutex
	path   string
	macros []Macro
}

// NewFileStore opens or initializes a JSON-backed macro store at path.
func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		return nil, fmt.Errorf("macro store path is required")
	}
	fs := &FileStore{path: path}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &fs.macros); err != nil {
			return nil, fmt.Errorf("parse macros %s: %w", path, err)
		}
		return fs, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read macros %s: %w", path, err)
	}

	fs.macros = defaultMacros()
	if err := fs.persistLocked(); err != nil {
		return nil, err
	}
	return fs, nil
}

func defaultMacros() []Macro {
	return []Macro{
		{ID: "home", Name: "Home ($H)", GCode: "$H"},
		{ID: "unlock", Name: "Unlock ($X)", GCode: "$X"},
		{ID: "safe-z-origin", Name: "Safe Z & XY0", GCode: "G90 G0 Z15\nG90 G0 X0 Y0"},
		{ID: "spindle-warmup", Name: "Spindle Warmup (30s)", GCode: "M3 S8000\nG4 P15\nS14000\nG4 P15\nM5"},
	}
}

// List returns a copy of all stored macros.
func (s *FileStore) List() ([]Macro, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Macro, len(s.macros))
	copy(out, s.macros)
	return out, nil
}

// Save validates and upserts a macro.
func (s *FileStore) Save(m Macro) error {
	if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("macro id and name are required")
	}
	if strings.TrimSpace(m.GCode) == "" {
		return fmt.Errorf("macro gcode is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	replaced := false
	for i := range s.macros {
		if s.macros[i].ID == m.ID {
			s.macros[i] = m
			replaced = true
			break
		}
	}
	if !replaced {
		s.macros = append(s.macros, m)
	}
	return s.persistLocked()
}

// Delete removes a macro by ID.
func (s *FileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.macros {
		if s.macros[i].ID == id {
			s.macros = append(s.macros[:i], s.macros[i+1:]...)
			return s.persistLocked()
		}
	}
	return fmt.Errorf("macro %q not found", id)
}

func (s *FileStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create macro dir: %w", err)
	}
	data, err := json.MarshalIndent(s.macros, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal macros: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("write macros: %w", err)
	}
	return nil
}
