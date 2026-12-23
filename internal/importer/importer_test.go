package importer_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/importer"
)

func TestImportSVGUnitsColorsLayersAndBeziers(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100mm" height="50mm" viewBox="0 0 100 50">
  <g id="pockets">
    <rect x="10" y="10" width="20" height="10" stroke="#ff0000" fill="none"/>
  </g>
  <g id="curves">
    <path d="M 40 10 C 40 30, 80 30, 80 10 Z" stroke="#0000ff" fill="none"/>
  </g>
</svg>`

	doc, err := importer.ParseSVG(strings.NewReader(svg), importer.SVGOptions{DPI: 96})
	if err != nil {
		t.Fatalf("ParseSVG() error = %v", err)
	}
	if math.Abs(doc.WidthMM-100) > 1e-6 || math.Abs(doc.HeightMM-50) > 1e-6 {
		t.Fatalf("doc size = (%v, %v), want (100, 50)", doc.WidthMM, doc.HeightMM)
	}
	if len(doc.Shapes) != 2 {
		t.Fatalf("expected 2 shapes, got %d", len(doc.Shapes))
	}

	rect := doc.Shapes[0]
	if rect.Layer != "pockets" || rect.Color != "#ff0000" || !rect.Closed {
		t.Fatalf("unexpected rect metadata: %+v", rect)
	}
	if len(rect.Points) != 4 {
		t.Fatalf("rect points = %d, want 4", len(rect.Points))
	}

	curve := doc.Shapes[1]
	if curve.Layer != "curves" || curve.Color != "#0000ff" || !curve.Closed {
		t.Fatalf("unexpected curve metadata: %+v", curve)
	}
	// Adaptive Bezier flattening should produce more than 4 points for a smooth curve.
	if len(curve.Points) < 8 {
		t.Fatalf("expected smooth flattened curve (>=8 pts), got %d", len(curve.Points))
	}
}

func TestImportSVGSkipsDefsAppliesTransformAndJoinsOpenPaths(t *testing.T) {
	svg := `<svg viewBox="0 0 100 100" width="100mm" height="100mm">
  <defs>
    <pattern id="Hatch" width="8" height="8">
      <path d="M 0 0 L 8 8" stroke="#000000"/>
    </pattern>
  </defs>
  <g id="Layer_1" transform="translate(-10, 50)">
    <path d="M 20 -40 L 40 -40" stroke="#000000"/>
    <path d="M 40 -40 L 40 -20" stroke="#000000"/>
    <path d="M 40 -20 L 20 -20" stroke="#000000"/>
    <path d="M 20 -20 L 20 -40" stroke="#000000"/>
  </g>
</svg>`

	doc, err := importer.ParseSVG(strings.NewReader(svg), importer.SVGOptions{DPI: 96})
	if err != nil {
		t.Fatalf("ParseSVG() error = %v", err)
	}
	if len(doc.Shapes) != 1 {
		t.Fatalf("expected defs skipped and 4 open paths joined into 1 closed shape, got %d: %+v", len(doc.Shapes), doc.Shapes)
	}
	sh := doc.Shapes[0]
	if !sh.Closed {
		t.Fatalf("expected joined shape to be closed, got %+v", sh)
	}
	// After translate(-10, 50), X=[10..30], SVG Y=[10..30] -> CNC Y=[70..90].
	for _, pt := range sh.Points {
		if pt.X < 9.9 || pt.X > 30.1 || pt.Y < 69.9 || pt.Y > 90.1 {
			t.Fatalf("transformed point out of expected [10..30, 70..90] bounds: %+v", pt)
		}
	}
}

func TestImportDXFWarnsOnOpenPathsAndNegativeOrigin(t *testing.T) {
	dxf := `0
SECTION
2
ENTITIES
0
LINE
8
0
10
-10.0
20
-5.0
11
10.0
21
-5.0
0
ENDSEC
0
EOF`

	doc, err := importer.ParseDXF(strings.NewReader(dxf), importer.DXFOptions{UnitScaleMM: 1})
	if err != nil {
		t.Fatalf("ParseDXF() error = %v", err)
	}
	if len(doc.Warnings) < 2 {
		t.Fatalf("expected warnings for open path and negative origin, got %+v", doc.Warnings)
	}
}

func TestImportDXFSplineAndPolylineJoin(t *testing.T) {
	// Cubic B-spline (degree 3, 8 knots, 4 control points) from (0,0) to (10,0)
	// closed by a LINE from (10,0) back to (0,0).
	dxf := `0
SECTION
2
ENTITIES
0
SPLINE
8
Layer_1
70
8
71
3
72
8
73
4
40
0
40
0
40
0
40
0
40
1
40
1
40
1
40
1
10
0
20
0
10
3
20
10
10
7
20
10
10
10
20
0
0
LINE
8
Layer_1
10
10
20
0
11
0
21
0
0
ENDSEC
0
EOF`

	doc, err := importer.ParseDXF(strings.NewReader(dxf), importer.DXFOptions{UnitScaleMM: 1, JoinToleranceMM: 0.1})
	if err != nil {
		t.Fatalf("ParseDXF() error = %v", err)
	}
	if len(doc.Shapes) != 1 || !doc.Shapes[0].Closed {
		t.Fatalf("expected SPLINE + LINE to join into 1 closed shape, got %+v", doc.Shapes)
	}
	if len(doc.Shapes[0].Points) < 8 {
		t.Fatalf("expected smooth evaluated spline (>=8 pts), got %d", len(doc.Shapes[0].Points))
	}
}

func TestImportSVGCompoundPathProducesUniqueShapeIDs(t *testing.T) {
	svg := `<svg viewBox="0 0 100 100" width="100mm" height="100mm">
  <path id="letter-O" d="M 10 10 L 50 10 L 50 50 L 10 50 Z M 20 20 L 20 40 L 40 40 L 40 20 Z" fill="#000000"/>
</svg>`

	doc, err := importer.ParseSVG(strings.NewReader(svg), importer.SVGOptions{DPI: 96})
	if err != nil {
		t.Fatalf("ParseSVG() error = %v", err)
	}
	if len(doc.Shapes) != 2 {
		t.Fatalf("expected 2 subpaths, got %d", len(doc.Shapes))
	}
	if doc.Shapes[0].ID == doc.Shapes[1].ID {
		t.Fatalf("compound subpaths must have unique IDs, both got %q", doc.Shapes[0].ID)
	}
}

func TestImportDXFJoinsOpenLinesAndDedupes(t *testing.T) {
	// Square made of 4 individual LINE entities + 1 duplicate line, in inches.
	dxf := `0
SECTION
2
ENTITIES
0
LINE
8
cutout
10
0.0
20
0.0
11
1.0
21
0.0
0
LINE
8
cutout
10
1.0
20
0.0
11
0.0
21
0.0
0
LINE
8
cutout
10
1.0
20
0.0
11
1.0
21
1.0
0
LINE
8
cutout
10
1.0
20
1.0
11
0.0
21
1.0
0
LINE
8
cutout
10
0.0
20
1.0
11
0.0
21
0.0
0
ENDSEC
0
EOF`

	doc, err := importer.ParseDXF(strings.NewReader(dxf), importer.DXFOptions{
		UnitScaleMM:     25.4, // inches -> mm
		JoinToleranceMM: 0.01,
	})
	if err != nil {
		t.Fatalf("ParseDXF() error = %v", err)
	}
	if len(doc.Shapes) != 1 {
		t.Fatalf("expected 4 joined lines (with duplicate removed) -> 1 closed shape, got %d: %+v", len(doc.Shapes), doc.Shapes)
	}
	sh := doc.Shapes[0]
	if !sh.Closed || sh.Layer != "cutout" {
		t.Fatalf("unexpected DXF shape: %+v", sh)
	}
	if len(sh.Points) != 4 {
		t.Fatalf("expected 4 corner vertices, got %d: %+v", len(sh.Points), sh.Points)
	}
	if math.Abs(doc.WidthMM-25.4) > 1e-4 || math.Abs(doc.HeightMM-25.4) > 1e-4 {
		t.Fatalf("doc size = (%v, %v), want (25.4, 25.4)", doc.WidthMM, doc.HeightMM)
	}
}
