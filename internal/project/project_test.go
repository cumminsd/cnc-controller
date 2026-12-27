package project_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/project"
)

func TestProjectSaveLoadAndValidation(t *testing.T) {
	p := project.NewDefault("Test Coaster")
	p.Stock.Shape = project.StockCircle
	p.Stock.WidthX = 100
	p.Stock.DepthY = 100
	p.Stock.ThicknessZ = 12
	p.Stock.Material = "Walnut"
	p.SourceKind = "vector"
	p.SourceName = "coaster.svg"
	p.GeneratedGCode = "G21 G90\nG0 Z5\nM30\n"

	outPath := filepath.Join(t.TempDir(), "coaster.cncproj")
	if err := project.SaveFile(outPath, p); err != nil {
		t.Fatalf("SaveFile error: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "schemaVersion: 1") || !strings.Contains(string(raw), "material: Walnut") {
		t.Fatalf("expected human-readable YAML output, got:\n%s", string(raw))
	}
	if strings.Contains(string(raw), "filePath:") {
		t.Fatalf("filePath should not be serialized into YAML:\n%s", string(raw))
	}

	loaded, err := project.LoadFile(outPath)
	if err != nil {
		t.Fatalf("LoadFile error: %v", err)
	}
	if loaded.Name != "Test Coaster" || loaded.Stock.Shape != project.StockCircle || loaded.Stock.Material != "Walnut" {
		t.Fatalf("unexpected loaded project: %+v", loaded)
	}
	if loaded.GeneratedGCode != p.GeneratedGCode {
		t.Fatalf("GeneratedGCode mismatch")
	}

	// Validation: invalid stock thickness must fail fast
	bad := project.NewDefault("Bad")
	bad.Stock.ThicknessZ = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("expected Validate() error for zero stock thickness")
	}
}
