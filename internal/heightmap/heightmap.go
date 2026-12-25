package heightmap

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Grid stores a 2D surface height-map of Z deviations (mm) over [MinX..MaxX] x [MinY..MaxY].
type Grid struct {
	MinX float64     `json:"minX"`
	MaxX float64     `json:"maxX"`
	MinY float64     `json:"minY"`
	MaxY float64     `json:"maxY"`
	Cols int         `json:"cols"`
	Rows int         `json:"rows"`
	Z    [][]float64 `json:"z"` // Z[row][col]
}

// NewGrid creates a height-map grid with at least 2x2 points.
func NewGrid(minX, maxX, minY, maxY float64, cols, rows int) (*Grid, error) {
	if cols < 2 || rows < 2 {
		return nil, fmt.Errorf("cols and rows must be >= 2, got %dx%d", cols, rows)
	}
	if maxX <= minX || maxY <= minY {
		return nil, fmt.Errorf("invalid grid bounds: X[%.3f..%.3f] Y[%.3f..%.3f]", minX, maxX, minY, maxY)
	}
	z := make([][]float64, rows)
	for r := 0; r < rows; r++ {
		z[r] = make([]float64, cols)
	}
	return &Grid{
		MinX: minX,
		MaxX: maxX,
		MinY: minY,
		MaxY: maxY,
		Cols: cols,
		Rows: rows,
		Z:    z,
	}, nil
}

// Set assigns the Z deviation at grid column c, row r.
func (g *Grid) Set(c, r int, zVal float64) {
	if r >= 0 && r < g.Rows && c >= 0 && c < g.Cols {
		g.Z[r][c] = zVal
	}
}

// CoordAt returns the (X, Y) coordinate for grid column c, row r.
func (g *Grid) CoordAt(c, r int) (float64, float64) {
	x := g.MinX + (g.MaxX-g.MinX)*float64(c)/float64(g.Cols-1)
	y := g.MinY + (g.MaxY-g.MinY)*float64(r)/float64(g.Rows-1)
	return x, y
}

// InterpolateZ computes bilinearly interpolated Z deviation at (x, y), clamped to grid bounds.
func (g *Grid) InterpolateZ(x, y float64) float64 {
	if g == nil || g.Cols < 2 || g.Rows < 2 {
		return 0
	}
	cx := clamp(x, g.MinX, g.MaxX)
	cy := clamp(y, g.MinY, g.MaxY)

	fx := (cx - g.MinX) / (g.MaxX - g.MinX) * float64(g.Cols-1)
	fy := (cy - g.MinY) / (g.MaxY - g.MinY) * float64(g.Rows-1)

	c0 := int(math.Floor(fx))
	r0 := int(math.Floor(fy))
	if c0 >= g.Cols-1 {
		c0 = g.Cols - 2
	}
	if r0 >= g.Rows-1 {
		r0 = g.Rows - 2
	}
	c1 := c0 + 1
	r1 := r0 + 1

	tx := fx - float64(c0)
	ty := fy - float64(r0)

	z00 := g.Z[r0][c0]
	z10 := g.Z[r0][c1]
	z01 := g.Z[r1][c0]
	z11 := g.Z[r1][c1]

	z0 := z00*(1-tx) + z10*tx
	z1 := z01*(1-tx) + z11*tx
	return z0*(1-ty) + z1*ty
}

// FormatXYZ serializes the grid as standard whitespace-separated "X Y Z" lines.
func (g *Grid) FormatXYZ() []byte {
	var b strings.Builder
	for r := 0; r < g.Rows; r++ {
		for c := 0; c < g.Cols; c++ {
			x, y := g.CoordAt(c, r)
			fmt.Fprintf(&b, "%.4f %.4f %.4f\n", x, y, g.Z[r][c])
		}
	}
	return []byte(b.String())
}

// ParseXYZ parses an ".xyz" height-map file into a regular Grid.
func ParseXYZ(data []byte) (*Grid, error) {
	type pt struct{ x, y, z float64 }
	var pts []pt
	xSet := map[float64]struct{}{}
	ySet := map[float64]struct{}{}

	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(strings.ReplaceAll(line, ",", " "))
		if len(fields) < 3 {
			return nil, fmt.Errorf("invalid .xyz line %q", rawLine)
		}
		x, err1 := strconv.ParseFloat(fields[0], 64)
		y, err2 := strconv.ParseFloat(fields[1], 64)
		z, err3 := strconv.ParseFloat(fields[2], 64)
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, fmt.Errorf("invalid numbers in .xyz line %q", rawLine)
		}
		pts = append(pts, pt{x, y, z})
		xSet[math.Round(x*1000)/1000] = struct{}{}
		ySet[math.Round(y*1000)/1000] = struct{}{}
	}
	if len(pts) < 4 {
		return nil, fmt.Errorf("need at least 4 points in .xyz file, got %d", len(pts))
	}

	xs := make([]float64, 0, len(xSet))
	for x := range xSet {
		xs = append(xs, x)
	}
	ys := make([]float64, 0, len(ySet))
	for y := range ySet {
		ys = append(ys, y)
	}
	sort.Float64s(xs)
	sort.Float64s(ys)
	if len(xs) < 2 || len(ys) < 2 {
		return nil, fmt.Errorf("xyz file must form at least a 2x2 grid")
	}

	g, err := NewGrid(xs[0], xs[len(xs)-1], ys[0], ys[len(ys)-1], len(xs), len(ys))
	if err != nil {
		return nil, err
	}
	for _, p := range pts {
		rx := math.Round(p.x*1000) / 1000
		ry := math.Round(p.y*1000) / 1000
		c := sort.SearchFloat64s(xs, rx)
		r := sort.SearchFloat64s(ys, ry)
		g.Set(c, r, p.z)
	}
	return g, nil
}

// ApplyToGCode segments G1 cutting moves to at most segmentMaxMM and offsets Z by grid.InterpolateZ(x, y).
// Rapid (G0) moves are preserved without Z offset so safe clearance is maintained.
func ApplyToGCode(gcodeText string, grid *Grid, segmentMaxMM float64) (string, error) {
	if grid == nil {
		return gcodeText, nil
	}
	if segmentMaxMM <= 0 {
		segmentMaxMM = 3.0
	}

	var out strings.Builder
	absMode := true
	motion := 0 // 0=G0, 1=G1
	curX, curY, curZ := 0.0, 0.0, 0.0

	for _, rawLine := range strings.Split(gcodeText, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "(") || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "%") {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}

		// Strip inline paren comment for parsing, preserve if non-motion.
		codePart := trimmed
		if idx := strings.IndexByte(codePart, '('); idx >= 0 {
			codePart = strings.TrimSpace(codePart[:idx])
		}
		if idx := strings.IndexByte(codePart, ';'); idx >= 0 {
			codePart = strings.TrimSpace(codePart[:idx])
		}

		tokens := strings.Fields(strings.ToUpper(codePart))
		var hasX, hasY, hasZ, hasF, hasNonMotion bool
		var xVal, yVal, zVal, fVal float64
		var otherWords []string

		for _, tok := range tokens {
			if len(tok) < 2 {
				continue
			}
			letter := tok[0]
			val, err := strconv.ParseFloat(tok[1:], 64)
			if err != nil {
				otherWords = append(otherWords, tok)
				hasNonMotion = true
				continue
			}
			switch letter {
			case 'G':
				gNum := int(math.Round(val))
				switch gNum {
				case 0:
					motion = 0
				case 1:
					motion = 1
				case 90:
					absMode = true
					otherWords = append(otherWords, tok)
				case 91:
					absMode = false
					otherWords = append(otherWords, tok)
				default:
					otherWords = append(otherWords, tok)
				}
			case 'X':
				hasX, xVal = true, val
			case 'Y':
				hasY, yVal = true, val
			case 'Z':
				hasZ, zVal = true, val
			case 'F':
				hasF, fVal = true, val
			default:
				hasNonMotion = true
				otherWords = append(otherWords, tok)
			}
		}

		if !hasX && !hasY && !hasZ {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}

		targetX, targetY, targetZ := curX, curY, curZ
		if hasX {
			if absMode {
				targetX = xVal
			} else {
				targetX += xVal
			}
		}
		if hasY {
			if absMode {
				targetY = yVal
			} else {
				targetY += yVal
			}
		}
		if hasZ {
			if absMode {
				targetZ = zVal
			} else {
				targetZ += zVal
			}
		}

		if motion == 0 || hasNonMotion {
			// Preserve G0 rapid without Z-leveling offset.
			out.WriteString(rawLine)
			out.WriteByte('\n')
			curX, curY, curZ = targetX, targetY, targetZ
			continue
		}

		// G1 linear move: segment along XY and apply bilinear Z offset.
		dx := targetX - curX
		dy := targetY - curY
		dz := targetZ - curZ
		distXY := math.Hypot(dx, dy)
		steps := 1
		if distXY > segmentMaxMM {
			steps = int(math.Ceil(distXY / segmentMaxMM))
		}

		prefix := ""
		if len(otherWords) > 0 {
			prefix = strings.Join(otherWords, " ") + " "
		}

		for i := 1; i <= steps; i++ {
			t := float64(i) / float64(steps)
			sx := curX + dx*t
			sy := curY + dy*t
			sz := curZ + dz*t + grid.InterpolateZ(sx, sy)
			var line strings.Builder
			if i == 1 && prefix != "" {
				line.WriteString(prefix)
			}
			fmt.Fprintf(&line, "G1 X%.3f Y%.3f Z%.3f", sx, sy, sz)
			if i == 1 && hasF {
				fmt.Fprintf(&line, " F%.1f", fVal)
			}
			out.WriteString(line.String())
			out.WriteByte('\n')
		}

		curX, curY, curZ = targetX, targetY, targetZ
	}

	return out.String(), nil
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
