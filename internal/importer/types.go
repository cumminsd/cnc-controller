package importer

import (
	"fmt"
	"math"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
)

// VectorShape represents a 2D polyline or closed polygon in canonical mm (Y-up).
type VectorShape struct {
	ID     string           `json:"id"`
	Layer  string           `json:"layer"`
	Color  string           `json:"color"`
	Closed bool             `json:"closed"`
	Points []clipper2.Point `json:"points"`
}

// Document holds imported 2D vector geometry normalized to mm.
type Document struct {
	WidthMM  float64       `json:"widthMm"`
	HeightMM float64       `json:"heightMm"`
	Shapes   []VectorShape `json:"shapes"`
	Warnings []string      `json:"warnings,omitempty"`
}

func analyzeDocument(doc *Document) {
	if len(doc.Shapes) == 0 {
		doc.Warnings = append(doc.Warnings, "No vector shapes found. Ensure text/objects are converted to paths or polylines.")
		return
	}
	openCount := 0
	for _, sh := range doc.Shapes {
		if !sh.Closed {
			openCount++
		}
	}
	if openCount > 0 {
		doc.Warnings = append(doc.Warnings, fmt.Sprintf(
			"%d of %d shapes are open paths (not closed loops). Join open nodes in your CAD/SVG editor for cleaner pockets and profiles.",
			openCount, len(doc.Shapes),
		))
	}
	if len(doc.Shapes) > 40 && openCount > 10 {
		doc.Warnings = append(doc.Warnings, "Many unjoined segments detected; joining them into continuous loops will eliminate excessive rapid retracts.")
	}
	if minX, minY, _, _, ok := computeDocBounds(doc.Shapes); ok && (minX < -0.5 || minY < -0.5) {
		doc.Warnings = append(doc.Warnings, fmt.Sprintf(
			"Geometry extends into negative coordinates (min X=%.1fmm, min Y=%.1fmm). Verify your work zero or shift origin to bottom-left.",
			minX, minY,
		))
	}

	hasWhiteLayer := false
	for _, sh := range doc.Shapes {
		l := strings.ToLower(sh.Layer)
		c := strings.ToLower(sh.Color)
		if l == "#ffffff" || l == "#ffffffff" || c == "#ffffff" || c == "#ffffffff" {
			hasWhiteLayer = true
			break
		}
	}
	if hasWhiteLayer {
		doc.Warnings = append(doc.Warnings, "Detected a white trace/background layer (#ffffff). For cleanest toolpaths, remove background scans or use native vector text/paths in your SVG editor.")
	}
}

func computeDocBounds(shapes []VectorShape) (minX, minY, maxX, maxY float64, ok bool) {
	for _, sh := range shapes {
		for _, pt := range sh.Points {
			if !ok {
				minX, minY, maxX, maxY = pt.X, pt.Y, pt.X, pt.Y
				ok = true
				continue
			}
			minX = math.Min(minX, pt.X)
			minY = math.Min(minY, pt.Y)
			maxX = math.Max(maxX, pt.X)
			maxY = math.Max(maxY, pt.Y)
		}
	}
	return minX, minY, maxX, maxY, ok
}
