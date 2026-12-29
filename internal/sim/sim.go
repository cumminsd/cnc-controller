package sim

import (
	"context"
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
	ToolNumber  int       `json:"toolNumber,omitempty"`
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

// ToolProfile describes the cutting tool geometry for accurate material removal & breakage checks.
type ToolProfile struct {
	Name          string  `json:"name,omitempty"`
	Type          string  `json:"type"` // "flat" | "ball" | "vbit" | "surfacing" | "drill"
	DiameterMM    float64 `json:"diameterMm"`
	AngleDeg      float64 `json:"angleDeg,omitempty"`
	FluteLengthMM float64 `json:"fluteLengthMm,omitempty"`
	MaxCutDepthMM float64 `json:"maxCutDepthMm,omitempty"`
}

// Result contains the simulated height-field stock and pre-classified toolpaths.
type Result struct {
	Stock            Stock          `json:"stock"`
	Cols             int            `json:"cols"`
	Rows             int            `json:"rows"`
	Heights          []float32      `json:"heights"`
	Toolpaths        []Polyline     `json:"toolpaths"`
	GougeWarnings    []GougeWarning `json:"gougeWarnings,omitempty"`
	BreakageWarnings []GougeWarning `json:"breakageWarnings,omitempty"`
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
	return SimulateWithTool(prog, stock, ToolProfile{
		Type:       "flat",
		DiameterMM: toolRadiusMM * 2.0,
	})
}

// SimulateWithTool executes prog against stock using the specified tool geometry and checks for gouge & breakage risks.
func SimulateWithTool(prog gcode.Program, stock Stock, tool ToolProfile) (*Result, error) {
	return SimulateWithToolContext(context.Background(), prog, stock, tool)
}

// SimulateWithToolContext executes prog against stock and aborts early if ctx is cancelled.
func SimulateWithToolContext(ctx context.Context, prog gcode.Program, stock Stock, tool ToolProfile) (*Result, error) {
	return SimulateWithToolsContext(ctx, prog, stock, tool, nil)
}

// SimulateWithToolsContext executes prog against stock, switching tool profiles on T# M6 tool changes.
func SimulateWithToolsContext(ctx context.Context, prog gcode.Program, stock Stock, tool ToolProfile, toolsByNumber map[int]ToolProfile) (*Result, error) {
	if stock.WidthX <= 0 || stock.DepthY <= 0 || stock.HeightZ <= 0 {
		return nil, fmt.Errorf("stock dimensions must be positive, got %+v", stock)
	}
	if stock.ResolutionMM <= 0 {
		stock.ResolutionMM = 1.0
	}
	toolRadiusMM := tool.DiameterMM * 0.5
	if toolRadiusMM <= 0 {
		return nil, fmt.Errorf("tool diameter must be positive, got %v", tool.DiameterMM)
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
	breakageLines := make(map[int]bool)
	activeTool := tool
	activeToolNum := 0

	for i, seg := range prog.Segments {
		if i&255 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if seg.Type == gcode.SegToolChange {
			activeToolNum = seg.ToolNumber
			if next, ok := toolsByNumber[seg.ToolNumber]; ok && next.DiameterMM > 0 {
				activeTool = next
			}
			continue
		}
		if seg.Type == gcode.SegDwell {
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
			ToolNumber:  activeToolNum,
			Kind:        kind,
			DurationSec: seg.DurationSec,
			Points:      make([]Point3D, len(pts)),
		}
		for i, p := range pts {
			poly.Points[i] = Point3D{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)}
		}
		res.Toolpaths = append(res.Toolpaths, poly)

		if seg.Type == gcode.SegRapid {
			if seg.End.Z < -0.05 && seg.End.Z < seg.Start.Z-0.05 && !breakageLines[seg.LineNumber] {
				if h := res.HeightAt(seg.End.X, seg.End.Y); h > stock.HeightZ+seg.End.Z+0.05 {
					breakageLines[seg.LineNumber] = true
					res.BreakageWarnings = append(res.BreakageWarnings, GougeWarning{
						LineNumber: seg.LineNumber,
						DepthZ:     seg.End.Z,
						Message:    fmt.Sprintf("%s at line %d: rapid (G0) plunge into stock at Z=%.2fmm — tool breakage risk", formatToolLabel(activeToolNum, activeTool), seg.LineNumber, seg.End.Z),
					})
				}
			}
			continue
		}

		for i := 0; i+1 < len(pts); i++ {
			carveSegment(res, pts[i], pts[i+1], activeToolNum, activeTool, gougedLines, breakageLines, seg.LineNumber)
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

func cutterOffsetAtRadius(d, toolR float64, tool ToolProfile) (float64, bool) {
	if d > toolR+1e-9 {
		return 0, false
	}
	switch tool.Type {
	case "ball":
		dz := toolR - math.Sqrt(math.Max(0, toolR*toolR-d*d))
		return dz, true
	case "vbit":
		angle := tool.AngleDeg
		if angle <= 0 || angle >= 179 {
			angle = 60
		}
		halfRad := (angle * 0.5) * math.Pi / 180.0
		return d / math.Tan(halfRad), true
	default:
		return 0, true
	}
}

func formatToolLabel(toolNum int, tool ToolProfile) string {
	if toolNum > 0 && tool.Name != "" {
		return fmt.Sprintf("T%d (%s)", toolNum, tool.Name)
	}
	if toolNum > 0 {
		return fmt.Sprintf("T%d", toolNum)
	}
	if tool.Name != "" {
		return tool.Name
	}
	if tool.Type != "" {
		return fmt.Sprintf("%s %.2fmm", tool.Type, tool.DiameterMM)
	}
	return fmt.Sprintf("%.2fmm tool", tool.DiameterMM)
}

func carveSegment(res *Result, a, b machine.Axes, toolNum int, tool ToolProfile, gouged, breakage map[int]bool, lineNum int) {
	toolR := tool.DiameterMM * 0.5
	rSq := toolR * toolR
	resMM := res.Stock.ResolutionMM
	stepLen := math.Max(0.25, resMM*0.5)
	dist := a.Distance3D(b)
	dxy := math.Hypot(b.X-a.X, b.Y-a.Y)
	steps := int(math.Ceil(dist / stepLen))
	if steps < 1 {
		steps = 1
	}

	rCells := int(math.Ceil(toolR / resMM))
	var vbitInvTan float64
	if tool.Type == "vbit" {
		angle := tool.AngleDeg
		if angle <= 0 || angle >= 179 {
			angle = 60
		}
		vbitInvTan = 1.0 / math.Tan((angle*0.5)*math.Pi/180.0)
	}
	lateral := dxy > 0.05

	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		x := a.X + (b.X-a.X)*t
		y := a.Y + (b.Y-a.Y)*t
		z := a.Z + (b.Z-a.Z)*t

		if z >= 0 {
			continue
		}
		if z < -res.Stock.HeightZ && !gouged[lineNum] {
			gouged[lineNum] = true
			res.GougeWarnings = append(res.GougeWarnings, GougeWarning{
				LineNumber: lineNum,
				DepthZ:     z,
				Message:    fmt.Sprintf("line %d cuts to Z=%.3fmm below %.3fmm stock", lineNum, z, res.Stock.HeightZ),
			})
		}

		cx := int(math.Round(x / resMM))
		cy := int(math.Round(y / resMM))
		maxEngaged := 0.0

		for dy := -rCells; dy <= rCells; dy++ {
			row := cy + dy
			if row < 0 || row >= res.Rows {
				continue
			}
			wy := float64(row) * resMM
			ddy := wy - y
			ddySq := ddy * ddy
			if ddySq > rSq {
				continue
			}
			rowOff := row * res.Cols
			for dx := -rCells; dx <= rCells; dx++ {
				col := cx + dx
				if col < 0 || col >= res.Cols {
					continue
				}
				ddx := float64(col)*resMM - x
				dSq := ddx*ddx + ddySq
				if dSq > rSq {
					continue
				}
				var dzOff float64
				switch tool.Type {
				case "ball":
					dzOff = toolR - math.Sqrt(math.Max(0, rSq-dSq))
				case "vbit":
					dzOff = math.Sqrt(dSq) * vbitInvTan
				}
				remaining := float32(math.Max(0, res.Stock.HeightZ+z+dzOff))
				idx := rowOff + col
				if remaining < res.Heights[idx] {
					if engaged := float64(res.Heights[idx] - remaining); engaged > maxEngaged {
						maxEngaged = engaged
					}
					res.Heights[idx] = remaining
				}
			}
		}

		// Tool breakage checks against actual material removed inside the cutter footprint.
		if !breakage[lineNum] && maxEngaged > 0 {
			lateralLimit := tool.MaxCutDepthMM
			if lateralLimit <= 0 {
				if tool.Type == "flat" {
					lateralLimit = tool.DiameterMM * 1.5
				} else {
					lateralLimit = tool.DiameterMM
				}
			}
			if tool.FluteLengthMM > 0 && maxEngaged > tool.FluteLengthMM+0.05 {
				breakage[lineNum] = true
				res.BreakageWarnings = append(res.BreakageWarnings, GougeWarning{
					LineNumber: lineNum,
					DepthZ:     z,
					Message:    fmt.Sprintf("%s at line %d: cut depth %.2fmm exceeds flute length %.2fmm (shank collision/breakage risk)", formatToolLabel(toolNum, tool), lineNum, maxEngaged, tool.FluteLengthMM),
				})
			} else if lateral && lateralLimit > 0 && maxEngaged > lateralLimit+0.05 {
				breakage[lineNum] = true
				res.BreakageWarnings = append(res.BreakageWarnings, GougeWarning{
					LineNumber: lineNum,
					DepthZ:     z,
					Message:    fmt.Sprintf("%s at line %d: lateral cut depth %.2fmm exceeds %.2fmm max cut depth (high breakage risk)", formatToolLabel(toolNum, tool), lineNum, maxEngaged, lateralLimit),
				})
			}
		}
	}
}
