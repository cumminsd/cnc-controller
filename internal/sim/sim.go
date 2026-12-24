package sim

import (
	"fmt"
	"math"

	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

// Stock defines the workpiece dimensions in mm (top surface at Z=0, bottom at Z=-HeightZ).
type Stock struct {
	WidthX       float64 `json:"widthX"`
	DepthY       float64 `json:"depthY"`
	HeightZ      float64 `json:"heightZ"`
	ResolutionMM float64 `json:"resolutionMm"`
}

// MoveKind classifies toolpath polylines for 3D rendering.
type MoveKind string

const (
	MoveRapid  MoveKind = "rapid"
	MovePlunge MoveKind = "plunge"
	MoveCut    MoveKind = "cut"
)

// Point3D is a compact 3D vertex for frontend rendering.
type Point3D struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	Z float32 `json:"z"`
}

// Polyline represents one G-code segment's rendered path.
type Polyline struct {
	LineNumber  int       `json:"lineNumber"`
	Kind        MoveKind  `json:"kind"`
	DurationSec float64   `json:"durationSec"`
	Points      []Point3D `json:"points"`
}

// GougeWarning flags a segment cutting deeper than the stock thickness.
type GougeWarning struct {
	LineNumber int     `json:"lineNumber"`
	DepthZ     float64 `json:"depthZ"`
	Message    string  `json:"message"`
}

// Result contains the simulated height-field stock and pre-classified toolpaths.
type Result struct {
	Stock            Stock          `json:"stock"`
	Cols             int            `json:"cols"`
	Rows             int            `json:"rows"`
	Heights          []float32      `json:"heights"`
	Toolpaths        []Polyline     `json:"toolpaths"`
	GougeWarnings    []GougeWarning `json:"gougeWarnings,omitempty"`
	TotalDurationSec float64        `json:"totalDurationSec"`
}

// HeightAt returns the remaining stock thickness at (x, y) in mm.
func (r *Result) HeightAt(x, y float64) float64 {
	if r.Cols <= 0 || r.Rows <= 0 || r.Stock.ResolutionMM <= 0 {
		return 0
	}
	col := int(math.Round(x / r.Stock.ResolutionMM))
	row := int(math.Round(y / r.Stock.ResolutionMM))
	if col < 0 || col >= r.Cols || row < 0 || row >= r.Rows {
		return 0
	}
	return float64(r.Heights[row*r.Cols+col])
}

// Simulate executes prog against stock using a cylindrical flat-endmill footprint of toolRadiusMM.
func Simulate(prog gcode.Program, stock Stock, toolRadiusMM float64) (*Result, error) {
	if stock.WidthX <= 0 || stock.DepthY <= 0 || stock.HeightZ <= 0 {
		return nil, fmt.Errorf("stock dimensions must be positive, got %+v", stock)
	}
	if stock.ResolutionMM <= 0 {
		stock.ResolutionMM = 1.0
	}
	if toolRadiusMM <= 0 {
		return nil, fmt.Errorf("toolRadiusMM must be positive, got %v", toolRadiusMM)
	}

	cols := int(math.Ceil(stock.WidthX/stock.ResolutionMM)) + 1
	rows := int(math.Ceil(stock.DepthY/stock.ResolutionMM)) + 1
	// Guard against accidental huge allocations on Raspberry Pi.
	if cols*rows > 4_000_000 {
		return nil, fmt.Errorf("height-field grid too dense (%dx%d cells); increase resolutionMm", cols, rows)
	}

	heights := make([]float32, cols*rows)
	initH := float32(stock.HeightZ)
	for i := range heights {
		heights[i] = initH
	}

	res := &Result{
		Stock:            stock,
		Cols:             cols,
		Rows:             rows,
		Heights:          heights,
		Toolpaths:        make([]Polyline, 0, len(prog.Segments)),
		TotalDurationSec: prog.TotalDuration,
	}

	gougedLines := make(map[int]bool)

	for _, seg := range prog.Segments {
		if seg.Type == gcode.SegToolChange || seg.Type == gcode.SegDwell {
			continue
		}

		kind := classifyMove(seg)
		var pts []machine.Axes
		if seg.Type == gcode.SegArcCW || seg.Type == gcode.SegArcCCW {
			pts = gcode.DiscretizeArc(seg, math.Max(0.05, stock.ResolutionMM*0.25))
		} else {
			pts = []machine.Axes{seg.Start, seg.End}
		}

		poly := Polyline{
			LineNumber:  seg.LineNumber,
			Kind:        kind,
			DurationSec: seg.DurationSec,
			Points:      make([]Point3D, len(pts)),
		}
		for i, p := range pts {
			poly.Points[i] = Point3D{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)}
		}
		res.Toolpaths = append(res.Toolpaths, poly)

		if seg.Type == gcode.SegRapid {
			continue
		}

		for i := 0; i+1 < len(pts); i++ {
			carveSegment(res, pts[i], pts[i+1], toolRadiusMM, &gougedLines, seg.LineNumber)
		}
	}

	return res, nil
}

func classifyMove(seg gcode.Segment) MoveKind {
	if seg.Type == gcode.SegRapid {
		return MoveRapid
	}
	dz := seg.End.Z - seg.Start.Z
	dxy := math.Hypot(seg.End.X-seg.Start.X, seg.End.Y-seg.Start.Y)
	if dz < -1e-6 && dxy <= 1e-6 {
		return MovePlunge
	}
	return MoveCut
}

func carveSegment(res *Result, a, b machine.Axes, toolR float64, gouged *map[int]bool, lineNum int) {
	stepLen := math.Max(0.25, res.Stock.ResolutionMM*0.5)
	dist := a.Distance3D(b)
	steps := int(math.Ceil(dist / stepLen))
	if steps < 1 {
		steps = 1
	}

	rCells := int(math.Ceil(toolR / res.Stock.ResolutionMM))
	rSq := toolR * toolR

	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		x := a.X + (b.X-a.X)*t
		y := a.Y + (b.Y-a.Y)*t
		z := a.Z + (b.Z-a.Z)*t

		if z >= 0 {
			continue
		}
		if z < -res.Stock.HeightZ && !(*gouged)[lineNum] {
			(*gouged)[lineNum] = true
			res.GougeWarnings = append(res.GougeWarnings, GougeWarning{
				LineNumber: lineNum,
				DepthZ:     z,
				Message:    fmt.Sprintf("line %d cuts to Z=%.3fmm below %.3fmm stock", lineNum, z, res.Stock.HeightZ),
			})
		}

		remaining := float32(math.Max(0, res.Stock.HeightZ+z))
		cx := int(math.Round(x / res.Stock.ResolutionMM))
		cy := int(math.Round(y / res.Stock.ResolutionMM))

		for dy := -rCells; dy <= rCells; dy++ {
			row := cy + dy
			if row < 0 || row >= res.Rows {
				continue
			}
			wy := float64(row) * res.Stock.ResolutionMM
			for dx := -rCells; dx <= rCells; dx++ {
				col := cx + dx
				if col < 0 || col >= res.Cols {
					continue
				}
				wx := float64(col) * res.Stock.ResolutionMM
				if (wx-x)*(wx-x)+(wy-y)*(wy-y) <= rSq+1e-9 {
					idx := row*res.Cols + col
					if remaining < res.Heights[idx] {
						res.Heights[idx] = remaining
					}
				}
			}
		}
	}
}
