package cam

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/importer"
)

// Transform2D configures 2D geometric transforms applied to imported vector shapes.
type Transform2D struct {
	ScaleX      float64 `json:"scaleX"`
	ScaleY      float64 `json:"scaleY"`
	RotateDeg   float64 `json:"rotateDeg"`
	MirrorX     bool    `json:"mirrorX"`
	MirrorY     bool    `json:"mirrorY"`
	AlignOrigin bool    `json:"alignOrigin"`
	TranslateX  float64 `json:"translateX"`
	TranslateY  float64 `json:"translateY"`
}

// TransformShapes returns a transformed copy of shapes.
func TransformShapes(shapes []importer.VectorShape, tr Transform2D) []importer.VectorShape {
	sx := tr.ScaleX
	if sx == 0 {
		sx = 1
	}
	sy := tr.ScaleY
	if sy == 0 {
		sy = 1
	}
	// Clockwise rotation in XY plane
	rad := -tr.RotateDeg * math.Pi / 180.0
	cosA, sinA := math.Cos(rad), math.Sin(rad)

	// Compute scaled bounding box so MirrorX/MirrorY reflect in place without shifting off-stock.
	sMinX, sMaxX := math.Inf(1), math.Inf(-1)
	sMinY, sMaxY := math.Inf(1), math.Inf(-1)
	for _, sh := range shapes {
		for _, p := range sh.Points {
			x, y := p.X*sx, p.Y*sy
			if x < sMinX {
				sMinX = x
			}
			if x > sMaxX {
				sMaxX = x
			}
			if y < sMinY {
				sMinY = y
			}
			if y > sMaxY {
				sMaxY = y
			}
		}
	}

	out := make([]importer.VectorShape, len(shapes))
	minX, minY := math.Inf(1), math.Inf(1)

	cx, cy := 0.0, 0.0
	if !math.IsInf(sMinX, 0) && !math.IsInf(sMinY, 0) {
		cx = (sMinX + sMaxX) * 0.5
		cy = (sMinY + sMaxY) * 0.5
	}

	for i, sh := range shapes {
		pts := make(clipper2.Path, len(sh.Points))
		for j, p := range sh.Points {
			// 1. Scale
			x := p.X * sx
			y := p.Y * sy
			// 2. Mirror in place
			if tr.MirrorX && !math.IsInf(sMinX, 0) {
				x = (sMinX + sMaxX) - x
			}
			if tr.MirrorY && !math.IsInf(sMinY, 0) {
				y = (sMinY + sMaxY) - y
			}
			// 3. Rotate clockwise around artwork center
			dx, dy := x-cx, y-cy
			rx := cx + dx*cosA - dy*sinA
			ry := cy + dx*sinA + dy*cosA
			pts[j] = clipper2.Point{X: rx, Y: ry}
			if rx < minX {
				minX = rx
			}
			if ry < minY {
				minY = ry
			}
		}
		sh.Points = pts
		out[i] = sh
	}

	if tr.AlignOrigin && math.IsInf(minX, 0) == false && math.IsInf(minY, 0) == false {
		for i := range out {
			for j := range out[i].Points {
				out[i].Points[j].X -= minX
				out[i].Points[j].Y -= minY
			}
		}
	}
	if tr.TranslateX != 0 || tr.TranslateY != 0 {
		for i := range out {
			for j := range out[i].Points {
				out[i].Points[j].X += tr.TranslateX
				out[i].Points[j].Y += tr.TranslateY
			}
		}
	}
	return out
}

// CXFFont holds single-line vector glyphs parsed from a QCAD/PyCAM .cxf file.
type CXFFont struct {
	LetterSpacing float64
	WordSpacing   float64
	Glyphs        map[rune][]clipper2.Path
}

// ParseCXF parses a QCAD/PyCAM .cxf single-line font.
func ParseCXF(r io.Reader) (*CXFFont, error) {
	f := &CXFFont{
		LetterSpacing: 2.0,
		WordSpacing:   6.0,
		Glyphs:        make(map[rune][]clipper2.Path),
	}
	var curRune rune
	hasRune := false

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			low := strings.ToLower(line)
			if strings.Contains(low, "letterspacing:") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(strings.SplitN(line, ":", 2)[1]), 64); err == nil {
					f.LetterSpacing = v
				}
			} else if strings.Contains(low, "wordspacing:") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(strings.SplitN(line, ":", 2)[1]), 64); err == nil {
					f.WordSpacing = v
				}
			}
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inner := line[1 : len(line)-1]
			runes := []rune(inner)
			if len(runes) > 0 {
				curRune = runes[0]
				hasRune = true
			}
			continue
		}
		if !hasRune {
			continue
		}
		if strings.HasPrefix(line, "L ") {
			nums := strings.Split(strings.TrimSpace(line[2:]), ",")
			if len(nums) >= 4 {
				x1, e1 := strconv.ParseFloat(strings.TrimSpace(nums[0]), 64)
				y1, e2 := strconv.ParseFloat(strings.TrimSpace(nums[1]), 64)
				x2, e3 := strconv.ParseFloat(strings.TrimSpace(nums[2]), 64)
				y2, e4 := strconv.ParseFloat(strings.TrimSpace(nums[3]), 64)
				if e1 == nil && e2 == nil && e3 == nil && e4 == nil {
					f.Glyphs[curRune] = append(f.Glyphs[curRune], clipper2.Path{{X: x1, Y: y1}, {X: x2, Y: y2}})
				}
			}
		} else if strings.HasPrefix(line, "A ") {
			nums := strings.Split(strings.TrimSpace(line[2:]), ",")
			if len(nums) >= 5 {
				cx, e1 := strconv.ParseFloat(strings.TrimSpace(nums[0]), 64)
				cy, e2 := strconv.ParseFloat(strings.TrimSpace(nums[1]), 64)
				rad, e3 := strconv.ParseFloat(strings.TrimSpace(nums[2]), 64)
				a1, e4 := strconv.ParseFloat(strings.TrimSpace(nums[3]), 64)
				a2, e5 := strconv.ParseFloat(strings.TrimSpace(nums[4]), 64)
				if e1 == nil && e2 == nil && e3 == nil && e4 == nil && e5 == nil {
					for a2 < a1 {
						a2 += 360
					}
					steps := 12
					var p clipper2.Path
					for s := 0; s <= steps; s++ {
						ang := (a1 + (a2-a1)*float64(s)/float64(steps)) * math.Pi / 180.0
						p = append(p, clipper2.Point{X: cx + rad*math.Cos(ang), Y: cy + rad*math.Sin(ang)})
					}
					f.Glyphs[curRune] = append(f.Glyphs[curRune], p)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(f.Glyphs) == 0 {
		return nil, fmt.Errorf("no glyphs found in CXF font")
	}
	return f, nil
}

// LayoutText converts text into open VectorShape strokes scaled to heightMM.
func (f *CXFFont) LayoutText(text string, heightMM float64) []importer.VectorShape {
	if f == nil || heightMM <= 0 {
		return nil
	}
	// Determine nominal cap height across glyphs.
	nomH := 0.0
	for _, strokes := range f.Glyphs {
		for _, st := range strokes {
			for _, pt := range st {
				if pt.Y > nomH {
					nomH = pt.Y
				}
			}
		}
	}
	if nomH <= 0 {
		nomH = 10.0
	}
	scale := heightMM / nomH

	var out []importer.VectorShape
	cursorX := 0.0
	idx := 0
	for _, ch := range text {
		if ch == ' ' {
			cursorX += f.WordSpacing * scale
			continue
		}
		strokes, ok := f.Glyphs[ch]
		if !ok {
			strokes = f.Glyphs[rune(strings.ToUpper(string(ch))[0])]
		}
		if len(strokes) == 0 {
			cursorX += f.WordSpacing * scale * 0.6
			continue
		}
		maxGX := 0.0
		for _, st := range strokes {
			var pts clipper2.Path
			for _, pt := range st {
				if pt.X > maxGX {
					maxGX = pt.X
				}
				pts = append(pts, clipper2.Point{
					X: cursorX + pt.X*scale,
					Y: pt.Y * scale,
				})
			}
			idx++
			out = append(out, importer.VectorShape{
				ID:     fmt.Sprintf("text-%d", idx),
				Layer:  "text",
				Color:  "#22c55e",
				Closed: false,
				Points: pts,
			})
		}
		cursorX += (maxGX + f.LetterSpacing) * scale
	}
	return out
}

// FilletKind selects corner relief style for inside joinery pockets/profiles.
type FilletKind string

const (
	FilletNone    FilletKind = ""
	FilletDogbone FilletKind = "dogbone"
	FilletTBone   FilletKind = "tbone"
)

// ApplyCornerFillets inserts dogbone or T-bone corner reliefs of radius toolDiamMM/2
// into closed polygon corners so square tabs/tenons fit cleanly.
func ApplyCornerFillets(p clipper2.Path, toolDiamMM float64, kind FilletKind) clipper2.Path {
	if kind == FilletNone || toolDiamMM <= 0 || len(p) < 3 {
		return p
	}
	r := toolDiamMM * 0.5
	n := len(p)
	var out clipper2.Path

	for i := 0; i < n; i++ {
		prev := p[(i-1+n)%n]
		cur := p[i]
		next := p[(i+1)%n]

		v1x, v1y := prev.X-cur.X, prev.Y-cur.Y
		v2x, v2y := next.X-cur.X, next.Y-cur.Y
		l1 := math.Hypot(v1x, v1y)
		l2 := math.Hypot(v2x, v2y)
		if l1 < 1e-6 || l2 < 1e-6 {
			out = append(out, cur)
			continue
		}
		u1x, u1y := v1x/l1, v1y/l1
		u2x, u2y := v2x/l2, v2y/l2

		// Only apply to roughly 90° (or acute/right) corners.
		dot := u1x*u2x + u1y*u2y
		if dot > 0.7 || dot < -0.7 {
			out = append(out, cur)
			continue
		}

		var dirX, dirY float64
		if kind == FilletTBone {
			// Extend along the first edge direction into the corner.
			dirX, dirY = -u1x, -u1y
		} else {
			// Dogbone: bisect outward from corner (opposite of u1+u2).
			bx, by := -(u1x + u2x), -(u1y + u2y)
			bl := math.Hypot(bx, by)
			if bl < 1e-6 {
				out = append(out, cur)
				continue
			}
			dirX, dirY = bx/bl, by/bl
		}

		relief := clipper2.Point{X: cur.X + dirX*r, Y: cur.Y + dirY*r}
		out = append(out, cur, relief, cur)
	}
	return out
}

// DefaultSingleLineFont returns a built-in stick font (A-Z, 0-9, -, .) for immediate engraving.
func DefaultSingleLineFont() *CXFFont {
	const raw = `
# LetterSpacing: 2.0
# WordSpacing: 5.0
[A]
L 0,0,3,10
L 3,10,6,0
L 1.2,4,4.8,4
[B]
L 0,0,0,10
L 0,10,4.5,10
L 4.5,10,5.5,9
L 5.5,9,5.5,6
L 5.5,6,4.5,5
L 4.5,5,0,5
L 4.5,5,5.5,4
L 5.5,4,5.5,1
L 5.5,1,4.5,0
L 4.5,0,0,0
[C]
L 6,9,5,10
L 5,10,1,10
L 1,10,0,9
L 0,9,0,1
L 0,1,1,0
L 1,0,5,0
L 5,0,6,1
[D]
L 0,0,0,10
L 0,10,4,10
L 4,10,6,8
L 6,8,6,2
L 6,2,4,0
L 4,0,0,0
[E]
L 5,10,0,10
L 0,10,0,0
L 0,0,5,0
L 0,5,4,5
[F]
L 5,10,0,10
L 0,10,0,0
L 0,5,4,5
[G]
L 6,9,5,10
L 5,10,1,10
L 1,10,0,9
L 0,9,0,1
L 0,1,1,0
L 1,0,5,0
L 5,0,6,1
L 6,1,6,5
L 6,5,3,5
[H]
L 0,0,0,10
L 6,0,6,10
L 0,5,6,5
[I]
L 1,10,5,10
L 3,10,3,0
L 1,0,5,0
[J]
L 5,10,5,1
L 5,1,4,0
L 4,0,1,0
L 1,0,0,1
[K]
L 0,0,0,10
L 6,10,0,4
L 2,6,6,0
[L]
L 0,10,0,0
L 0,0,5,0
[M]
L 0,0,0,10
L 0,10,3,4
L 3,4,6,10
L 6,10,6,0
[N]
L 0,0,0,10
L 0,10,6,0
L 6,0,6,10
[O]
L 1,10,5,10
L 5,10,6,9
L 6,9,6,1
L 6,1,5,0
L 5,0,1,0
L 1,0,0,1
L 0,1,0,9
L 0,9,1,10
[P]
L 0,0,0,10
L 0,10,4.5,10
L 4.5,10,5.5,9
L 5.5,9,5.5,6
L 5.5,6,4.5,5
L 4.5,5,0,5
[Q]
L 1,10,5,10
L 5,10,6,9
L 6,9,6,1
L 6,1,5,0
L 5,0,1,0
L 1,0,0,1
L 0,1,0,9
L 0,9,1,10
L 3.5,2.5,6.5,-0.5
[R]
L 0,0,0,10
L 0,10,4.5,10
L 4.5,10,5.5,9
L 5.5,9,5.5,6
L 5.5,6,4.5,5
L 4.5,5,0,5
L 3,5,6,0
[S]
L 5.5,9,4.5,10
L 4.5,10,1,10
L 1,10,0,9
L 0,9,0,6
L 0,6,1,5
L 1,5,4.5,5
L 4.5,5,5.5,4
L 5.5,4,5.5,1
L 5.5,1,4.5,0
L 4.5,0,1,0
L 1,0,0,1
[T]
L 0,10,6,10
L 3,10,3,0
[U]
L 0,10,0,1
L 0,1,1,0
L 1,0,5,0
L 5,0,6,1
L 6,1,6,10
[V]
L 0,10,3,0
L 3,0,6,10
[W]
L 0,10,1.5,0
L 1.5,0,3,6
L 3,6,4.5,0
L 4.5,0,6,10
[X]
L 0,10,6,0
L 0,0,6,10
[Y]
L 0,10,3,5
L 6,10,3,5
L 3,5,3,0
[Z]
L 0,10,6,10
L 6,10,0,0
L 0,0,6,0
[0]
L 1,10,5,10
L 5,10,6,9
L 6,9,6,1
L 6,1,5,0
L 5,0,1,0
L 1,0,0,1
L 0,1,0,9
L 0,9,1,10
[1]
L 1,8,3,10
L 3,10,3,0
L 1,0,5,0
[2]
L 0,9,1,10
L 1,10,5,10
L 5,10,6,9
L 6,9,6,6
L 6,6,0,0
L 0,0,6,0
[3]
L 0,9,1,10
L 1,10,5,10
L 5,10,6,9
L 6,9,6,6
L 6,6,5,5
L 5,5,2,5
L 5,5,6,4
L 6,4,6,1
L 6,1,5,0
L 5,0,1,0
L 1,0,0,1
[4]
L 0,10,0,5
L 0,5,6,5
L 5,10,5,0
[5]
L 6,10,0,10
L 0,10,0,5
L 0,5,5,5
L 5,5,6,4
L 6,4,6,1
L 6,1,5,0
L 5,0,1,0
L 1,0,0,1
[6]
L 5,10,1,10
L 1,10,0,9
L 0,9,0,1
L 0,1,1,0
L 1,0,5,0
L 5,0,6,1
L 6,1,6,4
L 6,4,5,5
L 5,5,0,5
[7]
L 0,10,6,10
L 6,10,2,0
[8]
L 1,10,5,10
L 5,10,6,9
L 6,9,6,6
L 6,6,5,5
L 5,5,1,5
L 1,5,0,6
L 0,6,0,9
L 0,9,1,10
L 1,5,0,4
L 0,4,0,1
L 0,1,1,0
L 1,0,5,0
L 5,0,6,1
L 6,1,6,4
L 6,4,5,5
[9]
L 6,5,1,5
L 1,5,0,6
L 0,6,0,9
L 0,9,1,10
L 1,10,5,10
L 5,10,6,9
L 6,9,6,1
L 6,1,5,0
L 5,0,1,0
[-]
L 1,5,5,5
[.]
L 2.5,0,3.5,0
L 3.5,0,3.5,1
L 3.5,1,2.5,1
L 2.5,1,2.5,0
`
	f, _ := ParseCXF(strings.NewReader(raw))
	return f
}
