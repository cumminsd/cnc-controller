package tool

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/cumminsd/cnc-controller/internal/cam"
)

// ToolDefinition stores a reusable cutter definition for CAM operations.
type ToolDefinition struct {
	ID string `json:"id"`
	cam.Tool
	Flutes   int    `json:"flutes,omitempty"`
	Material string `json:"material,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

// Store abstracts tool library persistence.
type Store interface {
	List() ([]ToolDefinition, error)
	Save(t ToolDefinition) error
	Delete(id string) error
}

// FileStore persists ToolDefinitions in a JSON file.
type FileStore struct {
	mu    sync.Mutex
	path  string
	tools []ToolDefinition
}

// NewFileStore opens or initializes a JSON-backed tool library at path.
func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		return nil, fmt.Errorf("tool store path is required")
	}
	fs := &FileStore{path: path}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &fs.tools); err != nil {
			return nil, fmt.Errorf("parse tools %s: %w", path, err)
		}
		return fs, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read tools %s: %w", path, err)
	}

	fs.tools = defaultTools()
	if err := fs.persistLocked(); err != nil {
		return nil, err
	}
	return fs, nil
}

func isValidToolType(t cam.ToolType) bool {
	switch t {
	case cam.ToolFlat, cam.ToolBall, cam.ToolVBit, cam.ToolDrill, cam.ToolSurfacing:
		return true
	default:
		return false
	}
}

// List returns a copy of all stored tool definitions.
func (s *FileStore) List() ([]ToolDefinition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ToolDefinition, len(s.tools))
	copy(out, s.tools)
	return out, nil
}

// Save validates and upserts a tool definition.
func (s *FileStore) Save(t ToolDefinition) error {
	if t.ID == "" || t.Name == "" {
		return fmt.Errorf("tool id and name are required")
	}
	if t.Type == "" {
		t.Type = cam.ToolFlat
	}
	if !isValidToolType(t.Type) {
		return fmt.Errorf("invalid tool type %q", t.Type)
	}
	if t.DiameterMM <= 0 {
		return fmt.Errorf("tool diameterMm must be > 0")
	}
	if t.MaxCutDepthMM < 0 {
		return fmt.Errorf("tool maxCutDepthMm must be >= 0")
	}
	if t.StepdownMM <= 0 {
		t.StepdownMM = t.DiameterMM * 0.5
	}
	if t.StepoverPct <= 0 || t.StepoverPct > 100 {
		t.StepoverPct = 40
	}
	if t.FeedMMMin <= 0 {
		t.FeedMMMin = 800
	}
	if t.PlungeMMMin <= 0 {
		t.PlungeMMMin = 250
	}
	if t.SpindleRPM <= 0 {
		t.SpindleRPM = 16000
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	replaced := false
	for i := range s.tools {
		if s.tools[i].ID == t.ID {
			s.tools[i] = t
			replaced = true
			break
		}
	}
	if !replaced {
		s.tools = append(s.tools, t)
	}
	return s.persistLocked()
}

// Delete removes a tool definition by ID.
func (s *FileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.tools {
		if s.tools[i].ID == id {
			s.tools = append(s.tools[:i], s.tools[i+1:]...)
			return s.persistLocked()
		}
	}
	return fmt.Errorf("tool %q not found", id)
}

func (s *FileStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create tool dir: %w", err)
	}
	data, err := json.MarshalIndent(s.tools, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal tools: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("write tools: %w", err)
	}
	return nil
}

func defaultTools() []ToolDefinition {
	return []ToolDefinition{
		// Flat Endmills (Imperial & Metric)
		{
			ID:       "flat-025-upcut",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "General purpose hardwood & sheet goods roughing/profiling",
			Tool: cam.Tool{
				Number: 1, Name: `1/4" (6.35mm) 2-Flute Upcut Flat`, Type: cam.ToolFlat,
				DiameterMM: 6.35, FluteLengthMM: 25.4, StepdownMM: 3.0, StepoverPct: 45,
				FeedMMMin: 1800, PlungeMMMin: 450, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-025-downcut",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Clean top edge in plywood, melamine, and veneers",
			Tool: cam.Tool{
				Number: 2, Name: `1/4" (6.35mm) 2-Flute Downcut Flat`, Type: cam.ToolFlat,
				DiameterMM: 6.35, FluteLengthMM: 25.4, StepdownMM: 2.5, StepoverPct: 45,
				FeedMMMin: 1600, PlungeMMMin: 350, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-025-compression",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Tear-out free top and bottom edges on laminated sheet goods",
			Tool: cam.Tool{
				Number: 3, Name: `1/4" (6.35mm) Compression Spiral`, Type: cam.ToolFlat,
				DiameterMM: 6.35, FluteLengthMM: 25.4, StepdownMM: 6.5, StepoverPct: 40,
				FeedMMMin: 2000, PlungeMMMin: 400, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-0125-upcut",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Fine detail profiling, inlays, and small pockets",
			Tool: cam.Tool{
				Number: 4, Name: `1/8" (3.175mm) 2-Flute Upcut Flat`, Type: cam.ToolFlat,
				DiameterMM: 3.175, FluteLengthMM: 12.7, StepdownMM: 1.5, StepoverPct: 40,
				FeedMMMin: 1100, PlungeMMMin: 300, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-0125-downcut",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Clean top surface detail cuts in wood and plastics",
			Tool: cam.Tool{
				Number: 5, Name: `1/8" (3.175mm) 2-Flute Downcut Flat`, Type: cam.ToolFlat,
				DiameterMM: 3.175, FluteLengthMM: 12.7, StepdownMM: 1.5, StepoverPct: 40,
				FeedMMMin: 1000, PlungeMMMin: 250, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-00625-detail",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Fine inlay pockets and small lettering",
			Tool: cam.Tool{
				Number: 6, Name: `1/16" (1.59mm) 2-Flute Detail Flat`, Type: cam.ToolFlat,
				DiameterMM: 1.588, FluteLengthMM: 6.35, StepdownMM: 0.6, StepoverPct: 35,
				FeedMMMin: 600, PlungeMMMin: 150, SpindleRPM: 20000,
			},
		},
		{
			ID:       "flat-1mm",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Micro-milling and PCB isolation routing",
			Tool: cam.Tool{
				Number: 7, Name: "1mm 2-Flute Micro Endmill", Type: cam.ToolFlat,
				DiameterMM: 1.0, FluteLengthMM: 4.0, StepdownMM: 0.4, StepoverPct: 35,
				FeedMMMin: 400, PlungeMMMin: 120, SpindleRPM: 22000,
			},
		},
		{
			ID:       "flat-2mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 8, Name: "2mm 2-Flute Flat Endmill", Type: cam.ToolFlat,
				DiameterMM: 2.0, FluteLengthMM: 8.0, StepdownMM: 0.8, StepoverPct: 40,
				FeedMMMin: 700, PlungeMMMin: 200, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-3mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 9, Name: "3mm 2-Flute Flat Endmill", Type: cam.ToolFlat,
				DiameterMM: 3.0, FluteLengthMM: 12.0, StepdownMM: 1.5, StepoverPct: 40,
				FeedMMMin: 1000, PlungeMMMin: 250, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-4mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 10, Name: "4mm 2-Flute Flat Endmill", Type: cam.ToolFlat,
				DiameterMM: 4.0, FluteLengthMM: 15.0, StepdownMM: 2.0, StepoverPct: 45,
				FeedMMMin: 1300, PlungeMMMin: 300, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-6mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 11, Name: "6mm 2-Flute Flat Endmill", Type: cam.ToolFlat,
				DiameterMM: 6.0, FluteLengthMM: 22.0, StepdownMM: 3.0, StepoverPct: 45,
				FeedMMMin: 1700, PlungeMMMin: 400, SpindleRPM: 18000,
			},
		},
		{
			ID:       "flat-8mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 12, Name: "8mm 2-Flute Flat Endmill", Type: cam.ToolFlat,
				DiameterMM: 8.0, FluteLengthMM: 25.0, StepdownMM: 4.0, StepoverPct: 45,
				FeedMMMin: 2000, PlungeMMMin: 500, SpindleRPM: 16000,
			},
		},

		// Ball Nose Endmills
		{
			ID:       "ball-025",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "3D roughing and large-format relief finishing",
			Tool: cam.Tool{
				Number: 20, Name: `1/4" (6.35mm) 2-Flute Ball Nose`, Type: cam.ToolBall,
				DiameterMM: 6.35, FluteLengthMM: 25.4, StepdownMM: 2.5, StepoverPct: 12,
				FeedMMMin: 1800, PlungeMMMin: 450, SpindleRPM: 18000,
			},
		},
		{
			ID:       "ball-0125",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Medium-detail 3D relief finishing",
			Tool: cam.Tool{
				Number: 21, Name: `1/8" (3.175mm) 2-Flute Ball Nose`, Type: cam.ToolBall,
				DiameterMM: 3.175, FluteLengthMM: 12.7, StepdownMM: 1.5, StepoverPct: 10,
				FeedMMMin: 1200, PlungeMMMin: 300, SpindleRPM: 18000,
			},
		},
		{
			ID:       "ball-00625-tapered",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "High-detail 3D carvings and lithophanes",
			Tool: cam.Tool{
				Number: 22, Name: `1/16" (1.59mm) Tapered Ball Nose`, Type: cam.ToolBall,
				DiameterMM: 1.588, FluteLengthMM: 19.0, StepdownMM: 1.0, StepoverPct: 8,
				FeedMMMin: 900, PlungeMMMin: 250, SpindleRPM: 20000,
			},
		},
		{
			ID:       "ball-6mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 23, Name: "6mm 2-Flute Ball Nose", Type: cam.ToolBall,
				DiameterMM: 6.0, FluteLengthMM: 22.0, StepdownMM: 2.5, StepoverPct: 12,
				FeedMMMin: 1700, PlungeMMMin: 400, SpindleRPM: 18000,
			},
		},
		{
			ID:       "ball-3mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 24, Name: "3mm 2-Flute Ball Nose", Type: cam.ToolBall,
				DiameterMM: 3.0, FluteLengthMM: 12.0, StepdownMM: 1.5, StepoverPct: 10,
				FeedMMMin: 1100, PlungeMMMin: 300, SpindleRPM: 18000,
			},
		},
		{
			ID:       "ball-15mm-tapered",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Fine 3D photo relief finishing",
			Tool: cam.Tool{
				Number: 25, Name: "1.5mm Tapered Ball Nose", Type: cam.ToolBall,
				DiameterMM: 1.5, FluteLengthMM: 18.0, StepdownMM: 1.0, StepoverPct: 8,
				FeedMMMin: 900, PlungeMMMin: 250, SpindleRPM: 20000,
			},
		},

		// V-Bits
		{
			ID:       "vbit-60-025",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Crisp small-to-medium V-carved lettering and inlays",
			Tool: cam.Tool{
				Number: 30, Name: `60° V-Bit (1/4" / 6.35mm)`, Type: cam.ToolVBit,
				DiameterMM: 6.35, FluteLengthMM: 11.0, AngleDeg: 60, StepdownMM: 2.0, StepoverPct: 25,
				FeedMMMin: 1200, PlungeMMMin: 300, SpindleRPM: 18000,
			},
		},
		{
			ID:       "vbit-90-025",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "General V-carving, chamfers, and sign making",
			Tool: cam.Tool{
				Number: 31, Name: `90° V-Bit (1/4" / 6.35mm)`, Type: cam.ToolVBit,
				DiameterMM: 6.35, FluteLengthMM: 6.35, AngleDeg: 90, StepdownMM: 2.5, StepoverPct: 25,
				FeedMMMin: 1400, PlungeMMMin: 350, SpindleRPM: 18000,
			},
		},
		{
			ID:       "vbit-60-050",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Deep V-carving and large signs",
			Tool: cam.Tool{
				Number: 32, Name: `60° V-Bit (1/2" / 12.7mm)`, Type: cam.ToolVBit,
				DiameterMM: 12.7, FluteLengthMM: 14.0, AngleDeg: 60, StepdownMM: 3.0, StepoverPct: 25,
				FeedMMMin: 1500, PlungeMMMin: 350, SpindleRPM: 16000,
			},
		},
		{
			ID:       "vbit-90-050",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Large bevels, V-grooves, and miters",
			Tool: cam.Tool{
				Number: 33, Name: `90° V-Bit (1/2" / 12.7mm)`, Type: cam.ToolVBit,
				DiameterMM: 12.7, FluteLengthMM: 12.7, AngleDeg: 90, StepdownMM: 3.5, StepoverPct: 25,
				FeedMMMin: 1600, PlungeMMMin: 400, SpindleRPM: 16000,
			},
		},
		{
			ID:       "vbit-30-engrave",
			Flutes:   1,
			Material: "Carbide",
			Notes:    "Fine line engraving in wood, brass, and acrylic",
			Tool: cam.Tool{
				Number: 34, Name: `30° Engraving V-Bit (1/8" Shank)`, Type: cam.ToolVBit,
				DiameterMM: 3.175, FluteLengthMM: 10.0, AngleDeg: 30, StepdownMM: 0.8, StepoverPct: 20,
				FeedMMMin: 800, PlungeMMMin: 200, SpindleRPM: 20000,
			},
		},
		{
			ID:       "vbit-45-6mm",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 35, Name: "45° V-Bit (6mm)", Type: cam.ToolVBit,
				DiameterMM: 6.0, FluteLengthMM: 12.0, AngleDeg: 45, StepdownMM: 1.5, StepoverPct: 25,
				FeedMMMin: 1100, PlungeMMMin: 280, SpindleRPM: 18000,
			},
		},

		// Surfacing / Spoilboard Bits
		{
			ID:       "surf-1in",
			Flutes:   3,
			Material: "Carbide Insert",
			Notes:    "Spoilboard flattening and slab surfacing",
			Tool: cam.Tool{
				Number: 40, Name: `1" (25.4mm) 3-Wing Spoilboard Surfacing`, Type: cam.ToolSurfacing,
				DiameterMM: 25.4, FluteLengthMM: 6.35, StepdownMM: 1.0, StepoverPct: 75,
				FeedMMMin: 2400, PlungeMMMin: 300, SpindleRPM: 14000,
			},
		},
		{
			ID:       "surf-15in",
			Flutes:   3,
			Material: "Carbide Insert",
			Notes:    "Wide spoilboard surfacing",
			Tool: cam.Tool{
				Number: 41, Name: `1-1/2" (38.1mm) Spoilboard Surfacing`, Type: cam.ToolSurfacing,
				DiameterMM: 38.1, FluteLengthMM: 6.35, StepdownMM: 0.8, StepoverPct: 75,
				FeedMMMin: 2800, PlungeMMMin: 300, SpindleRPM: 12000,
			},
		},
		{
			ID:       "surf-22mm",
			Flutes:   3,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 42, Name: "22mm Spoilboard Surfacing Bit", Type: cam.ToolSurfacing,
				DiameterMM: 22.0, FluteLengthMM: 6.0, StepdownMM: 1.0, StepoverPct: 75,
				FeedMMMin: 2200, PlungeMMMin: 300, SpindleRPM: 14000,
			},
		},

		// Drills
		{
			ID:       "drill-0125",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 50, Name: `1/8" (3.175mm) Drill Bit`, Type: cam.ToolDrill,
				DiameterMM: 3.175, FluteLengthMM: 20.0, AngleDeg: 118, StepdownMM: 3.0, StepoverPct: 50,
				FeedMMMin: 600, PlungeMMMin: 250, SpindleRPM: 12000,
			},
		},
		{
			ID:       "drill-025",
			Flutes:   2,
			Material: "Carbide",
			Tool: cam.Tool{
				Number: 51, Name: `1/4" (6.35mm) Drill Bit`, Type: cam.ToolDrill,
				DiameterMM: 6.35, FluteLengthMM: 30.0, AngleDeg: 118, StepdownMM: 4.0, StepoverPct: 50,
				FeedMMMin: 600, PlungeMMMin: 250, SpindleRPM: 10000,
			},
		},
		{
			ID:       "drill-3mm",
			Flutes:   2,
			Material: "HSS",
			Tool: cam.Tool{
				Number: 52, Name: "3mm Drill Bit", Type: cam.ToolDrill,
				DiameterMM: 3.0, FluteLengthMM: 20.0, AngleDeg: 118, StepdownMM: 3.0, StepoverPct: 50,
				FeedMMMin: 600, PlungeMMMin: 250, SpindleRPM: 12000,
			},
		},
		{
			ID:       "drill-5mm",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Cabinet shelf-pin boring",
			Tool: cam.Tool{
				Number: 53, Name: "5mm Shelf-Pin Drill Bit", Type: cam.ToolDrill,
				DiameterMM: 5.0, FluteLengthMM: 25.0, AngleDeg: 118, StepdownMM: 4.0, StepoverPct: 50,
				FeedMMMin: 600, PlungeMMMin: 250, SpindleRPM: 12000,
			},
		},
		{
			ID:       "drill-6mm",
			Flutes:   2,
			Material: "Carbide",
			Notes:    "Dowel and wasteboard dog holes",
			Tool: cam.Tool{
				Number: 54, Name: "6mm Dowel Drill Bit", Type: cam.ToolDrill,
				DiameterMM: 6.0, FluteLengthMM: 28.0, AngleDeg: 118, StepdownMM: 4.0, StepoverPct: 50,
				FeedMMMin: 600, PlungeMMMin: 250, SpindleRPM: 10000,
			},
		},
	}
}
