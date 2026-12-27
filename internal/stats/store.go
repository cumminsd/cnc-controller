package stats

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// JobEntry records a completed, aborted, or alarmed machine job.
type JobEntry struct {
	Timestamp   time.Time `json:"timestamp"`
	FileName    string    `json:"fileName"`
	Lines       int       `json:"lines"`
	DurationSec float64   `json:"durationSec"`
	Status      string    `json:"status"`
}

// AlarmEntry records a GRBL alarm or error event.
type AlarmEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Code      int       `json:"code"`
	Message   string    `json:"message"`
}

// MaintenanceItem tracks periodic shop maintenance tasks by machine run hours.
type MaintenanceItem struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	IntervalHours float64   `json:"intervalHours"`
	LastResetHrs  float64   `json:"lastResetHours"`
	LastResetAt   time.Time `json:"lastResetAt"`
}

// Snapshot is the persisted state of job history, alarms, and maintenance.
type Snapshot struct {
	TotalJobs     int               `json:"totalJobs"`
	TotalRunHours float64           `json:"totalRunHours"`
	Jobs          []JobEntry        `json:"jobs"`
	Alarms        []AlarmEntry      `json:"alarms"`
	Maintenance   []MaintenanceItem `json:"maintenance"`
}

// Store persists job/alarm history and maintenance logs.
type Store interface {
	Snapshot() Snapshot
	RecordJob(entry JobEntry) error
	RecordAlarm(entry AlarmEntry) error
	ResetMaintenance(id string) error
	Clear() error
}

// FileStore is a JSON-backed Store.
type FileStore struct {
	mu   sync.Mutex
	path string
	data Snapshot
}

func defaultMaintenance() []MaintenanceItem {
	now := time.Now().UTC()
	return []MaintenanceItem{
		{ID: "rails-lube", Name: "Clean & Lubricate Linear Rails / Ballscrews", IntervalHours: 40, LastResetAt: now},
		{ID: "spindle-collet", Name: "Inspect Collet & Spindle Runout", IntervalHours: 25, LastResetAt: now},
		{ID: "gantry-square", Name: "Check Gantry XY Squareness & Belt Tension", IntervalHours: 100, LastResetAt: now},
	}
}

// NewFileStore loads or initializes a FileStore at path.
func NewFileStore(path string) (*FileStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	fs := &FileStore{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if uErr := json.Unmarshal(raw, &fs.data); uErr != nil {
			return nil, fmt.Errorf("parse stats %s: %w", path, uErr)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if len(fs.data.Maintenance) == 0 {
		fs.data.Maintenance = defaultMaintenance()
	}
	return fs, nil
}

func (s *FileStore) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := s.data
	cp.Jobs = append([]JobEntry(nil), s.data.Jobs...)
	cp.Alarms = append([]AlarmEntry(nil), s.data.Alarms...)
	cp.Maintenance = append([]MaintenanceItem(nil), s.data.Maintenance...)
	return cp
}

func (s *FileStore) RecordJob(entry JobEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	s.data.TotalJobs++
	s.data.TotalRunHours += entry.DurationSec / 3600.0
	s.data.Jobs = append([]JobEntry{entry}, s.data.Jobs...)
	if len(s.data.Jobs) > 100 {
		s.data.Jobs = s.data.Jobs[:100]
	}
	return s.saveLocked()
}

func (s *FileStore) RecordAlarm(entry AlarmEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	s.data.Alarms = append([]AlarmEntry{entry}, s.data.Alarms...)
	if len(s.data.Alarms) > 100 {
		s.data.Alarms = s.data.Alarms[:100]
	}
	return s.saveLocked()
}

func (s *FileStore) ResetMaintenance(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.data.Maintenance {
		if s.data.Maintenance[i].ID == id {
			s.data.Maintenance[i].LastResetHrs = s.data.TotalRunHours
			s.data.Maintenance[i].LastResetAt = now
			return s.saveLocked()
		}
	}
	return nil
}

func (s *FileStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Jobs = nil
	s.data.Alarms = nil
	return s.saveLocked()
}

func (s *FileStore) saveLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}
