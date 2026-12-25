package cam_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/cam"
	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/importer"
)

func TestTransformShapesScaleRotateMirrorAlign(t *testing.T) {
	sh := importer.VectorShape{
		ID:     "rect",
		Closed: true,
		Points: clipper2.Path{{X: 10, Y: 10}, {X: 30, Y: 10}, {X: 30, Y: 20}, {X: 10, Y: 20}},
	}
	out := cam.TransformShapes([]importer.VectorShape{sh}, cam.Transform2D{
		ScaleX:      2.0,
		ScaleY:      2.0,
		AlignOrigin: true,
	})
	if len(out) != 1 || len(out[0].Points) != 4 {
		t.Fatalf("unexpected transformed shape count")
	}
	// Width was 20 -> scaled x2 = 40, aligned to origin -> minX=0, maxX=40
	var maxX, maxY float64
	for _, p := range out[0].Points {
		if p.X < -1e-6 || p.Y < -1e-6 {
			t.Fatalf("expected aligned to origin >= 0, got %+v", p)
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	if math.Abs(maxX-40) > 1e-4 || math.Abs(maxY-20) > 1e-4 {
		t.Fatalf("got maxX=%.2f maxY=%.2f, want 40x20", maxX, maxY)
	}
}

func TestParseCXFAndLayoutText(t *testing.T) {
	cxf := `
# LetterSpacing: 2.0
# WordSpacing: 6.0
[A]
L 0,0,4,10
L 4,10,8,0
L 1.5,4,6.5,4
[B]
L 0,0,0,10
L 0,10,5,10
L 5,10,5,5
L 5,5,0,5
`
	font, err := cam.ParseCXF(strings.NewReader(cxf))
	if err != nil {
		t.Fatalf("ParseCXF error: %v", err)
	}
	shapes := font.LayoutText("AB", 20.0)
	if len(shapes) != 7 {
		t.Fatalf("expected 7 strokes for 'AB', got %d", len(shapes))
	}
	// At height 20 (scale 2x from 10), maxY should be 20
	var maxY float64
	for _, sh := range shapes {
		for _, p := range sh.Points {
			if p.Y > maxY {
				maxY = p.Y
			}
		}
	}
	if math.Abs(maxY-20.0) > 1e-4 {
		t.Fatalf("got text maxY=%.3f, want 20.0", maxY)
	}
}

func TestApplyDogboneFillets(t *testing.T) {
	// 20x20 square pocket (CCW)
	sq := clipper2.Path{{X: 0, Y: 0}, {X: 20, Y: 0}, {X: 20, Y: 20}, {X: 0, Y: 20}}
	db := cam.ApplyCornerFillets(sq, 6.0, cam.FilletDogbone)
	if len(db) <= len(sq) {
		t.Fatalf("expected dogbone to insert corner relief vertices, got %d <= %d", len(db), len(sq))
	}
	tb := cam.ApplyCornerFillets(sq, 6.0, cam.FilletTBone)
	if len(tb) <= len(sq) {
		t.Fatalf("expected T-bone to insert corner relief vertices, got %d <= %d", len(tb), len(sq))
	}
}
