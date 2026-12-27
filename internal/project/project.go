package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

const CurrentSchemaVersion = 1

// StockShape identifies the physical stock geometry.
type StockShape string

const (
	StockRectangle StockShape = "rectangle"
	StockCircle    StockShape = "circle"
	StockCylinder  StockShape = "cylinder"
)

// StockConfig describes the physical workpiece dimensions and work-zero placement.
type StockConfig struct {
	Shape        StockShape `json:"shape" yaml:"shape"`
	WidthX       float64    `json:"widthX" yaml:"widthX"`
	DepthY       float64    `json:"depthY" yaml:"depthY"`
	ThicknessZ   float64    `json:"thicknessZ" yaml:"thicknessZ"`
	Material     string     `json:"material,omitempty" yaml:"material,omitempty"`
	OriginXY     string     `json:"originXy,omitempty" yaml:"originXy,omitempty"` // "front-left" | "center"
	OriginZ      string     `json:"originZ,omitempty" yaml:"originZ,omitempty"`   // "top" | "bottom"
	ResolutionMM float64    `json:"resolutionMm,omitempty" yaml:"resolutionMm,omitempty"`
}

// Project represents a complete editable CNC project (.cncproj).
type Project struct {
	SchemaVersion  int            `json:"schemaVersion" yaml:"schemaVersion"`
	ID             string         `json:"id" yaml:"id,omitempty"`
	Name           string         `json:"name" yaml:"name"`
	FilePath       string         `json:"filePath,omitempty" yaml:"-"`
	Stock          StockConfig    `json:"stock" yaml:"stock"`
	SourceKind     string         `json:"sourceKind" yaml:"sourceKind"` // "none" | "vector" | "raster" | "mesh"
	SourcePath     string         `json:"sourcePath,omitempty" yaml:"sourcePath,omitempty"`
	SourceName     string         `json:"sourceName,omitempty" yaml:"sourceName,omitempty"`
	SourceContent  string         `json:"sourceContent,omitempty" yaml:"sourceContent,omitempty"`
	SourceBase64   string         `json:"sourceBase64,omitempty" yaml:"sourceBase64,omitempty"`
	Params         map[string]any `json:"params,omitempty" yaml:"params,omitempty"`
	GeneratedGCode string         `json:"generatedGcode,omitempty" yaml:"generatedGcode,omitempty"`
	UpdatedAt      time.Time      `json:"updatedAt" yaml:"updatedAt"`
}

// NewDefault creates a valid starter project.
func NewDefault(name string) Project {
	if name == "" {
		name = "Untitled Project"
	}
	return Project{
		SchemaVersion: CurrentSchemaVersion,
		Name:          name,
		SourceKind:    "none",
		Stock: StockConfig{
			Shape:      StockRectangle,
			WidthX:     200,
			DepthY:     200,
			ThicknessZ: 15,
			Material:   "Plywood / Hardwood",
			OriginXY:   "front-left",
			OriginZ:    "top",
		},
		Params:    map[string]any{},
		UpdatedAt: time.Now().UTC(),
	}
}

// Validate checks required project invariants.
func (p Project) Validate() error {
	if p.Name == "" {
		return fmt.Errorf("project name is required")
	}
	if p.Stock.WidthX <= 0 || p.Stock.DepthY <= 0 || p.Stock.ThicknessZ <= 0 {
		return fmt.Errorf("stock dimensions (widthX, depthY, thicknessZ) must be positive")
	}
	switch p.Stock.Shape {
	case "", StockRectangle, StockCircle, StockCylinder:
	default:
		return fmt.Errorf("unsupported stock shape %q", p.Stock.Shape)
	}
	return nil
}

// MarshalYAML validates and encodes a Project as human-readable YAML.
func MarshalYAML(p Project) ([]byte, error) {
	if p.SchemaVersion == 0 {
		p.SchemaVersion = CurrentSchemaVersion
	}
	if p.Stock.Shape == "" {
		p.Stock.Shape = StockRectangle
	}
	p.UpdatedAt = time.Now().UTC()
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return yaml.Marshal(p)
}

// UnmarshalYAML decodes and validates a YAML (or legacy JSON) .cncproj payload.
func UnmarshalYAML(raw []byte) (Project, error) {
	var p Project
	if err := yaml.Unmarshal(raw, &p); err != nil {
		if jErr := json.Unmarshal(raw, &p); jErr != nil {
			return Project{}, fmt.Errorf("invalid .cncproj file: %w", err)
		}
	}
	if err := p.Validate(); err != nil {
		return Project{}, err
	}
	return p, nil
}

// SaveFile validates and atomically writes a .cncproj YAML file to path.
func SaveFile(path string, p Project) error {
	p.FilePath = path
	b, err := MarshalYAML(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cncproj-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// LoadFile reads and validates a .cncproj YAML file from path.
func LoadFile(path string) (Project, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Project{}, err
	}
	p, err := UnmarshalYAML(raw)
	if err != nil {
		return Project{}, err
	}
	p.FilePath = path
	return p, nil
}
