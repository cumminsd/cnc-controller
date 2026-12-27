package importer

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
)

// SVGOptions configures unit conversion and Bezier discretization for SVG imports.
type SVGOptions struct {
	DPI         float64 // Defaults to 96.
	ToleranceMM float64 // Defaults to 0.02mm.
}

type matrix2D [6]float64 // [a, b, c, d, e, f] -> x' = a*x + c*y + e, y' = b*x + d*y + f

func identityMatrix() matrix2D {
	return matrix2D{1, 0, 0, 1, 0, 0}
}

func (m matrix2D) mul(n matrix2D) matrix2D {
	return matrix2D{
		m[0]*n[0] + m[2]*n[1],
		m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3],
		m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4],
		m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m matrix2D) apply(p clipper2.Point) clipper2.Point {
	return clipper2.Point{
		X: m[0]*p.X + m[2]*p.Y + m[4],
		Y: m[1]*p.X + m[3]*p.Y + m[5],
	}
}

// ParseSVG reads an SVG document and converts its paths/primitives into mm-scaled VectorShapes.
func ParseSVG(r io.Reader, opts SVGOptions) (Document, error) {
	if opts.DPI <= 0 {
		opts.DPI = 96
	}
	if opts.ToleranceMM <= 0 {
		opts.ToleranceMM = 0.02
	}

	dec := xml.NewDecoder(r)
	var (
		doc        Document
		vbX, vbY   float64
		vbW, vbH   float64
		hasViewBox bool
		scaleX     = 25.4 / opts.DPI
		scaleY     = 25.4 / opts.DPI
		layerStack []string
		xformStack = []matrix2D{identityMatrix()}
		skipDepth  int
		shapeIdx   int
	)

	isNonRenderContainer := func(name string) bool {
		switch name {
		case "defs", "marker", "pattern", "symbol", "clipPath", "mask":
			return true
		}
		return false
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Document{}, fmt.Errorf("parse SVG XML: %w", err)
		}

		switch el := tok.(type) {
		case xml.StartElement:
			if skipDepth > 0 || isNonRenderContainer(el.Name.Local) {
				skipDepth++
				continue
			}

			attrs := attrMap(el.Attr)
			parentXform := xformStack[len(xformStack)-1]
			curXform := parentXform.mul(parseTransform(attrs["transform"]))

			layer := ""
			if len(layerStack) > 0 {
				layer = layerStack[len(layerStack)-1]
			}
			if el.Name.Local == "g" {
				if lbl := attrs["label"]; lbl != "" {
					layer = lbl
				} else if id := attrs["id"]; id != "" {
					layer = id
				}
				layerStack = append(layerStack, layer)
				xformStack = append(xformStack, curXform)
			}

			addShape := func(pts []clipper2.Point, closed bool) {
				if len(pts) < 2 {
					return
				}
				for k := range pts {
					pts[k] = curXform.apply(pts[k])
				}
				shapeIdx++
				doc.Shapes = append(doc.Shapes, VectorShape{
					ID:     shapeID(attrs["id"], shapeIdx),
					Layer:  layer,
					Color:  extractColor(attrs),
					Closed: closed,
					Points: pts,
				})
			}

			switch el.Name.Local {
			case "svg":
				wMM, hasW := parseSVGLengthMM(attrs["width"], opts.DPI)
				hMM, hasH := parseSVGLengthMM(attrs["height"], opts.DPI)
				if vb := strings.Fields(strings.ReplaceAll(attrs["viewBox"], ",", " ")); len(vb) == 4 {
					vbX, _ = strconv.ParseFloat(vb[0], 64)
					vbY, _ = strconv.ParseFloat(vb[1], 64)
					vbW, _ = strconv.ParseFloat(vb[2], 64)
					vbH, _ = strconv.ParseFloat(vb[3], 64)
					if vbW > 0 && vbH > 0 {
						hasViewBox = true
					}
				}
				if hasW && hasH {
					doc.WidthMM, doc.HeightMM = wMM, hMM
					if hasViewBox {
						scaleX = wMM / vbW
						scaleY = hMM / vbH
					}
				} else if hasViewBox {
					doc.WidthMM = vbW * scaleX
					doc.HeightMM = vbH * scaleY
				}

			case "rect":
				x, _ := strconv.ParseFloat(attrs["x"], 64)
				y, _ := strconv.ParseFloat(attrs["y"], 64)
				w, _ := strconv.ParseFloat(attrs["width"], 64)
				h, _ := strconv.ParseFloat(attrs["height"], 64)
				if w > 0 && h > 0 {
					addShape([]clipper2.Point{
						{X: x, Y: y},
						{X: x + w, Y: y},
						{X: x + w, Y: y + h},
						{X: x, Y: y + h},
					}, true)
				}

			case "circle":
				cx, _ := strconv.ParseFloat(attrs["cx"], 64)
				cy, _ := strconv.ParseFloat(attrs["cy"], 64)
				rad, _ := strconv.ParseFloat(attrs["r"], 64)
				if rad > 0 {
					addShape(discretizeEllipse(cx, cy, rad, rad, opts.ToleranceMM/math.Max(scaleX, 1e-6)), true)
				}

			case "ellipse":
				cx, _ := strconv.ParseFloat(attrs["cx"], 64)
				cy, _ := strconv.ParseFloat(attrs["cy"], 64)
				rx, _ := strconv.ParseFloat(attrs["rx"], 64)
				ry, _ := strconv.ParseFloat(attrs["ry"], 64)
				if rx > 0 && ry > 0 {
					addShape(discretizeEllipse(cx, cy, rx, ry, opts.ToleranceMM/math.Max(scaleX, 1e-6)), true)
				}

			case "line":
				x1, _ := strconv.ParseFloat(attrs["x1"], 64)
				y1, _ := strconv.ParseFloat(attrs["y1"], 64)
				x2, _ := strconv.ParseFloat(attrs["x2"], 64)
				y2, _ := strconv.ParseFloat(attrs["y2"], 64)
				addShape([]clipper2.Point{{X: x1, Y: y1}, {X: x2, Y: y2}}, false)

			case "polygon", "polyline":
				if pts := parsePointList(attrs["points"]); len(pts) >= 2 {
					addShape(pts, el.Name.Local == "polygon")
				}

			case "path":
				subpaths, err := parseSVGPath(attrs["d"], opts.ToleranceMM/math.Max(scaleX, 1e-6))
				if err != nil {
					return Document{}, err
				}
				for _, sp := range subpaths {
					addShape(sp.points, sp.closed)
				}
			}

		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			if el.Name.Local == "g" {
				if len(layerStack) > 0 {
					layerStack = layerStack[:len(layerStack)-1]
				}
				if len(xformStack) > 1 {
					xformStack = xformStack[:len(xformStack)-1]
				}
			}
		}
	}

	// Transform coordinates to canonical mm with Y pointing up.
	for i := range doc.Shapes {
		for j := range doc.Shapes[i].Points {
			pt := doc.Shapes[i].Points[j]
			xMM := (pt.X - vbX) * scaleX
			yMM := (pt.Y - vbY) * scaleY
			if doc.HeightMM > 0 {
				yMM = doc.HeightMM - yMM
			}
			doc.Shapes[i].Points[j] = clipper2.Point{X: xMM, Y: yMM}
		}
	}

	// Join open SVG paths (common when exported from CAD/DXF) into closed loops.
	doc.Shapes = joinOpenVectorShapes(doc.Shapes, 0.05)

	if doc.WidthMM == 0 || doc.HeightMM == 0 {
		if minX, minY, maxX, maxY, ok := computeDocBounds(doc.Shapes); ok {
			doc.WidthMM = maxX - minX
			doc.HeightMM = maxY - minY
		}
	}
	analyzeDocument(&doc)
	return doc, nil
}

func parseTransform(raw string) matrix2D {
	if strings.TrimSpace(raw) == "" {
		return identityMatrix()
	}
	res := identityMatrix()
	rest := raw
	for {
		openIdx := strings.IndexByte(rest, '(')
		if openIdx < 0 {
			break
		}
		closeIdx := strings.IndexByte(rest[openIdx:], ')')
		if closeIdx < 0 {
			break
		}
		fn := strings.TrimSpace(strings.ToLower(rest[:openIdx]))
		argsRaw := rest[openIdx+1 : openIdx+closeIdx]
		rest = rest[openIdx+closeIdx+1:]

		fields := strings.Fields(strings.ReplaceAll(argsRaw, ",", " "))
		vals := make([]float64, 0, len(fields))
		for _, f := range fields {
			if v, err := strconv.ParseFloat(f, 64); err == nil {
				vals = append(vals, v)
			}
		}
		switch fn {
		case "translate":
			if len(vals) >= 1 {
				ty := 0.0
				if len(vals) >= 2 {
					ty = vals[1]
				}
				res = res.mul(matrix2D{1, 0, 0, 1, vals[0], ty})
			}
		case "scale":
			if len(vals) >= 1 {
				sy := vals[0]
				if len(vals) >= 2 {
					sy = vals[1]
				}
				res = res.mul(matrix2D{vals[0], 0, 0, sy, 0, 0})
			}
		case "rotate":
			if len(vals) >= 1 {
				rad := vals[0] * math.Pi / 180.0
				c, s := math.Cos(rad), math.Sin(rad)
				if len(vals) >= 3 {
					cx, cy := vals[1], vals[2]
					res = res.mul(matrix2D{1, 0, 0, 1, cx, cy}).
						mul(matrix2D{c, s, -s, c, 0, 0}).
						mul(matrix2D{1, 0, 0, 1, -cx, -cy})
				} else {
					res = res.mul(matrix2D{c, s, -s, c, 0, 0})
				}
			}
		case "matrix":
			if len(vals) == 6 {
				res = res.mul(matrix2D{vals[0], vals[1], vals[2], vals[3], vals[4], vals[5]})
			}
		}
	}
	return res
}

func joinOpenVectorShapes(shapes []VectorShape, tol float64) []VectorShape {
	var closed []VectorShape
	var open []VectorShape
	for _, sh := range shapes {
		if len(sh.Points) < 2 {
			continue
		}
		if sh.Closed || (len(sh.Points) >= 3 && dist(sh.Points[0], sh.Points[len(sh.Points)-1]) <= tol) {
			sh.Closed = true
			if len(sh.Points) >= 3 && dist(sh.Points[0], sh.Points[len(sh.Points)-1]) <= tol {
				sh.Points = sh.Points[:len(sh.Points)-1]
			}
			closed = append(closed, sh)
		} else {
			open = append(open, sh)
		}
	}

	cellSize := math.Max(tol, 1e-4)
	type cellKey struct {
		layer string
		cx    int64
		cy    int64
	}
	cellOf := func(layer string, p clipper2.Point) cellKey {
		return cellKey{
			layer: layer,
			cx:    int64(math.Round(p.X / cellSize)),
			cy:    int64(math.Round(p.Y / cellSize)),
		}
	}
	type epRef struct {
		idx   int
		atEnd bool
	}
	epGrid := make(map[cellKey][]epRef, len(open)*2)
	for i, sh := range open {
		pts := sh.Points
		epGrid[cellOf(sh.Layer, pts[0])] = append(epGrid[cellOf(sh.Layer, pts[0])], epRef{idx: i, atEnd: false})
		epGrid[cellOf(sh.Layer, pts[len(pts)-1])] = append(epGrid[cellOf(sh.Layer, pts[len(pts)-1])], epRef{idx: i, atEnd: true})
	}

	used := make([]bool, len(open))
	findMatch := func(layer string, tip clipper2.Point) (int, bool, bool) {
		ck := cellOf(layer, tip)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, ref := range epGrid[cellKey{ck.layer, ck.cx + dx, ck.cy + dy}] {
					if used[ref.idx] {
						continue
					}
					cand := open[ref.idx].Points
					pt := cand[0]
					if ref.atEnd {
						pt = cand[len(cand)-1]
					}
					if dist(tip, pt) <= tol {
						return ref.idx, ref.atEnd, true
					}
				}
			}
		}
		return 0, false, false
	}

	for i := range open {
		if used[i] {
			continue
		}
		used[i] = true
		base := open[i]
		forward := append([]clipper2.Point{}, base.Points...)
		for {
			tail := forward[len(forward)-1]
			j, atEnd, ok := findMatch(base.Layer, tail)
			if !ok {
				break
			}
			used[j] = true
			cand := open[j].Points
			if !atEnd {
				forward = append(forward, cand[1:]...)
			} else {
				for k := len(cand) - 2; k >= 0; k-- {
					forward = append(forward, cand[k])
				}
			}
		}

		var backward []clipper2.Point
		head := forward[0]
		for {
			j, atEnd, ok := findMatch(base.Layer, head)
			if !ok {
				break
			}
			used[j] = true
			cand := open[j].Points
			if atEnd {
				for k := len(cand) - 2; k >= 0; k-- {
					backward = append(backward, cand[k])
				}
				head = cand[0]
			} else {
				for k := 1; k < len(cand); k++ {
					backward = append(backward, cand[k])
				}
				head = cand[len(cand)-1]
			}
		}

		chain := make([]clipper2.Point, 0, len(backward)+len(forward))
		for k := len(backward) - 1; k >= 0; k-- {
			chain = append(chain, backward[k])
		}
		chain = append(chain, forward...)

		isClosed := len(chain) >= 3 && dist(chain[0], chain[len(chain)-1]) <= tol
		if isClosed {
			chain = chain[:len(chain)-1]
		}
		base.Closed = isClosed
		base.Points = chain
		closed = append(closed, base)
	}
	return closed
}

func attrMap(attrs []xml.Attr) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		m[a.Name.Local] = a.Value
	}
	return m
}

func shapeID(explicit string, idx int) string {
	if explicit != "" {
		return fmt.Sprintf("%s-%d", explicit, idx)
	}
	return fmt.Sprintf("shape-%d", idx)
}

func extractColor(attrs map[string]string) string {
	for _, k := range []string{"stroke", "fill"} {
		v := strings.TrimSpace(strings.ToLower(attrs[k]))
		if v != "" && v != "none" && v != "transparent" {
			return v
		}
	}
	if style := attrs["style"]; style != "" {
		for _, decl := range strings.Split(style, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			k = strings.TrimSpace(strings.ToLower(k))
			v = strings.TrimSpace(strings.ToLower(v))
			if (k == "stroke" || k == "fill") && v != "" && v != "none" {
				return v
			}
		}
	}
	return "#000000"
}

func parseSVGLengthMM(raw string, dpi float64) (float64, bool) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return 0, false
	}
	unitScale := 25.4 / dpi
	for _, u := range []struct {
		suffix string
		scale  float64
	}{
		{"mm", 1.0},
		{"cm", 10.0},
		{"in", 25.4},
		{"px", 25.4 / dpi},
	} {
		if strings.HasSuffix(raw, u.suffix) {
			raw = strings.TrimSuffix(raw, u.suffix)
			unitScale = u.scale
			break
		}
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, false
	}
	return v * unitScale, true
}

func parsePointList(raw string) []clipper2.Point {
	fields := strings.Fields(strings.ReplaceAll(raw, ",", " "))
	var pts []clipper2.Point
	for i := 0; i+1 < len(fields); i += 2 {
		x, err1 := strconv.ParseFloat(fields[i], 64)
		y, err2 := strconv.ParseFloat(fields[i+1], 64)
		if err1 == nil && err2 == nil {
			pts = append(pts, clipper2.Point{X: x, Y: y})
		}
	}
	return pts
}

func discretizeEllipse(cx, cy, rx, ry, tol float64) []clipper2.Point {
	rMax := math.Max(rx, ry)
	if tol <= 0 {
		tol = 0.02
	}
	steps := int(math.Ceil(2 * math.Pi / math.Max(0.05, 2*math.Acos(math.Max(-1, 1-tol/rMax)))))
	if steps < 16 {
		steps = 16
	}
	if steps > 512 {
		steps = 512
	}
	pts := make([]clipper2.Point, steps)
	for i := 0; i < steps; i++ {
		ang := 2 * math.Pi * float64(i) / float64(steps)
		pts[i] = clipper2.Point{X: cx + rx*math.Cos(ang), Y: cy + ry*math.Sin(ang)}
	}
	return pts
}

type svgSubpath struct {
	points []clipper2.Point
	closed bool
}

func parseSVGPath(d string, tol float64) ([]svgSubpath, error) {
	if tol <= 0 {
		tol = 0.02
	}
	tokens := tokenizeSVGPath(d)
	var (
		subpaths []svgSubpath
		cur      []clipper2.Point
		start    clipper2.Point
		pos      clipper2.Point
		lastCtrl clipper2.Point
		lastCmd  byte
		cmd      byte
		i        int
	)

	flush := func(closed bool) {
		if len(cur) > 0 {
			subpaths = append(subpaths, svgSubpath{points: cur, closed: closed})
			cur = nil
		}
	}
	nextNum := func() (float64, bool) {
		if i >= len(tokens) {
			return 0, false
		}
		v, err := strconv.ParseFloat(tokens[i], 64)
		if err != nil {
			return 0, false
		}
		i++
		return v, true
	}

	for i < len(tokens) {
		if len(tokens[i]) == 1 && unicode.IsLetter(rune(tokens[i][0])) {
			cmd = tokens[i][0]
			i++
		} else if cmd == 0 {
			return nil, fmt.Errorf("unexpected SVG path token %q", tokens[i])
		}

		rel := cmd >= 'a' && cmd <= 'z'
		upper := byte(unicode.ToUpper(rune(cmd)))

		switch upper {
		case 'Z':
			flush(true)
			pos = start
			lastCmd = 'Z'
		case 'M':
			x, ok1 := nextNum()
			y, ok2 := nextNum()
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("invalid SVG M command")
			}
			if rel {
				x += pos.X
				y += pos.Y
			}
			flush(false)
			pos = clipper2.Point{X: x, Y: y}
			start = pos
			cur = append(cur, pos)
			cmd = 'L'
			if rel {
				cmd = 'l'
			}
			lastCmd = 'M'
		case 'L':
			x, ok1 := nextNum()
			y, ok2 := nextNum()
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("invalid SVG L command")
			}
			if rel {
				x += pos.X
				y += pos.Y
			}
			pos = clipper2.Point{X: x, Y: y}
			cur = append(cur, pos)
			lastCmd = 'L'
		case 'H':
			x, ok := nextNum()
			if !ok {
				return nil, fmt.Errorf("invalid SVG H command")
			}
			if rel {
				x += pos.X
			}
			pos.X = x
			cur = append(cur, pos)
			lastCmd = 'H'
		case 'V':
			y, ok := nextNum()
			if !ok {
				return nil, fmt.Errorf("invalid SVG V command")
			}
			if rel {
				y += pos.Y
			}
			pos.Y = y
			cur = append(cur, pos)
			lastCmd = 'V'
		case 'C':
			x1, ok1 := nextNum()
			y1, ok2 := nextNum()
			x2, ok3 := nextNum()
			y2, ok4 := nextNum()
			x, ok5 := nextNum()
			y, ok6 := nextNum()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
				return nil, fmt.Errorf("invalid SVG C command")
			}
			if rel {
				x1 += pos.X
				y1 += pos.Y
				x2 += pos.X
				y2 += pos.Y
				x += pos.X
				y += pos.Y
			}
			p1 := clipper2.Point{X: x1, Y: y1}
			p2 := clipper2.Point{X: x2, Y: y2}
			p3 := clipper2.Point{X: x, Y: y}
			flattenCubic(pos, p1, p2, p3, tol, &cur)
			lastCtrl = p2
			pos = p3
			lastCmd = 'C'
		case 'S':
			x2, ok1 := nextNum()
			y2, ok2 := nextNum()
			x, ok3 := nextNum()
			y, ok4 := nextNum()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return nil, fmt.Errorf("invalid SVG S command")
			}
			if rel {
				x2 += pos.X
				y2 += pos.Y
				x += pos.X
				y += pos.Y
			}
			p1 := pos
			if lastCmd == 'C' || lastCmd == 'S' {
				p1 = clipper2.Point{X: 2*pos.X - lastCtrl.X, Y: 2*pos.Y - lastCtrl.Y}
			}
			p2 := clipper2.Point{X: x2, Y: y2}
			p3 := clipper2.Point{X: x, Y: y}
			flattenCubic(pos, p1, p2, p3, tol, &cur)
			lastCtrl = p2
			pos = p3
			lastCmd = 'S'
		case 'Q':
			x1, ok1 := nextNum()
			y1, ok2 := nextNum()
			x, ok3 := nextNum()
			y, ok4 := nextNum()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return nil, fmt.Errorf("invalid SVG Q command")
			}
			if rel {
				x1 += pos.X
				y1 += pos.Y
				x += pos.X
				y += pos.Y
			}
			p1 := clipper2.Point{X: x1, Y: y1}
			p2 := clipper2.Point{X: x, Y: y}
			flattenQuad(pos, p1, p2, tol, &cur)
			lastCtrl = p1
			pos = p2
			lastCmd = 'Q'
		case 'T':
			x, ok1 := nextNum()
			y, ok2 := nextNum()
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("invalid SVG T command")
			}
			if rel {
				x += pos.X
				y += pos.Y
			}
			p1 := pos
			if lastCmd == 'Q' || lastCmd == 'T' {
				p1 = clipper2.Point{X: 2*pos.X - lastCtrl.X, Y: 2*pos.Y - lastCtrl.Y}
			}
			p2 := clipper2.Point{X: x, Y: y}
			flattenQuad(pos, p1, p2, tol, &cur)
			lastCtrl = p1
			pos = p2
			lastCmd = 'T'
		case 'A':
			rx, ok1 := nextNum()
			ry, ok2 := nextNum()
			rotDeg, ok3 := nextNum()
			largeArc, ok4 := nextNum()
			sweep, ok5 := nextNum()
			x, ok6 := nextNum()
			y, ok7 := nextNum()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
				return nil, fmt.Errorf("invalid SVG A command")
			}
			if rel {
				x += pos.X
				y += pos.Y
			}
			endPt := clipper2.Point{X: x, Y: y}
			flattenSVGArc(pos, endPt, rx, ry, rotDeg, largeArc != 0, sweep != 0, &cur)
			pos = endPt
			lastCmd = 'A'
		default:
			return nil, fmt.Errorf("unsupported SVG path command %q", string(cmd))
		}
	}
	flush(false)
	return subpaths, nil
}

func flattenSVGArc(p0, p1 clipper2.Point, rx, ry, rotDeg float64, largeArc, sweep bool, out *[]clipper2.Point) {
	if p0 == p1 || rx == 0 || ry == 0 {
		*out = append(*out, p1)
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	phi := rotDeg * math.Pi / 180.0
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx2 := (p0.X - p1.X) * 0.5
	dy2 := (p0.Y - p1.Y) * 0.5
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2

	lambda := (x1p*x1p)/(rx*rx) + (y1p*y1p)/(ry*ry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
	}
	num := math.Max(0, rx*rx*ry*ry-rx*rx*y1p*y1p-ry*ry*x1p*x1p)
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	coef := 0.0
	if den > 1e-12 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx
	cx := cosPhi*cxp - sinPhi*cyp + (p0.X+p1.X)*0.5
	cy := sinPhi*cxp + cosPhi*cyp + (p0.Y+p1.Y)*0.5

	vecAngle := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		lenProd := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if lenProd <= 1e-12 {
			return 0
		}
		ang := math.Acos(math.Max(-1, math.Min(1, dot/lenProd)))
		if ux*vy-uy*vx < 0 {
			ang = -ang
		}
		return ang
	}

	theta1 := vecAngle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dTheta := vecAngle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dTheta > 0 {
		dTheta -= 2 * math.Pi
	} else if sweep && dTheta < 0 {
		dTheta += 2 * math.Pi
	}

	steps := int(math.Max(8, math.Ceil(math.Abs(dTheta)*16/math.Pi)))
	for i := 1; i <= steps; i++ {
		t := theta1 + dTheta*float64(i)/float64(steps)
		px := cx + cosPhi*rx*math.Cos(t) - sinPhi*ry*math.Sin(t)
		py := cy + sinPhi*rx*math.Cos(t) + cosPhi*ry*math.Sin(t)
		*out = append(*out, clipper2.Point{X: px, Y: py})
	}
}

func tokenizeSVGPath(d string) []string {
	var out []string
	i := 0
	for i < len(d) {
		ch := d[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ',' {
			i++
			continue
		}
		if unicode.IsLetter(rune(ch)) {
			out = append(out, string(ch))
			i++
			continue
		}
		start := i
		if d[i] == '+' || d[i] == '-' {
			i++
		}
		sawDot := false
		for i < len(d) {
			c := d[i]
			if c >= '0' && c <= '9' {
				i++
			} else if c == '.' && !sawDot {
				sawDot = true
				i++
			} else if (c == 'e' || c == 'E') && i > start {
				i++
				if i < len(d) && (d[i] == '+' || d[i] == '-') {
					i++
				}
			} else {
				break
			}
		}
		if i > start {
			out = append(out, d[start:i])
		} else {
			i++
		}
	}
	return out
}

func flattenCubic(p0, p1, p2, p3 clipper2.Point, tol float64, out *[]clipper2.Point) {
	flattenCubicDepth(p0, p1, p2, p3, tol*tol, 0, out)
}

func flattenCubicDepth(p0, p1, p2, p3 clipper2.Point, tolSq float64, depth int, out *[]clipper2.Point) {
	dx := p3.X - p0.X
	dy := p3.Y - p0.Y
	d1 := pointLineDistSq(p1, p0, dx, dy)
	d2 := pointLineDistSq(p2, p0, dx, dy)
	if (d1 <= tolSq && d2 <= tolSq) || depth >= 12 {
		*out = append(*out, p3)
		return
	}
	m01 := mid(p0, p1)
	m12 := mid(p1, p2)
	m23 := mid(p2, p3)
	m012 := mid(m01, m12)
	m123 := mid(m12, m23)
	m0123 := mid(m012, m123)
	flattenCubicDepth(p0, m01, m012, m0123, tolSq, depth+1, out)
	flattenCubicDepth(m0123, m123, m23, p3, tolSq, depth+1, out)
}

func flattenQuad(p0, p1, p2 clipper2.Point, tol float64, out *[]clipper2.Point) {
	flattenQuadDepth(p0, p1, p2, tol*tol, 0, out)
}

func flattenQuadDepth(p0, p1, p2 clipper2.Point, tolSq float64, depth int, out *[]clipper2.Point) {
	dx := p2.X - p0.X
	dy := p2.Y - p0.Y
	if pointLineDistSq(p1, p0, dx, dy) <= tolSq || depth >= 12 {
		*out = append(*out, p2)
		return
	}
	m01 := mid(p0, p1)
	m12 := mid(p1, p2)
	m012 := mid(m01, m12)
	flattenQuadDepth(p0, m01, m012, tolSq, depth+1, out)
	flattenQuadDepth(m012, m12, p2, tolSq, depth+1, out)
}

func mid(a, b clipper2.Point) clipper2.Point {
	return clipper2.Point{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5}
}

func pointLineDistSq(p, a clipper2.Point, dx, dy float64) float64 {
	lenSq := dx*dx + dy*dy
	if lenSq <= 1e-12 {
		return (p.X-a.X)*(p.X-a.X) + (p.Y-a.Y)*(p.Y-a.Y)
	}
	cross := (p.X-a.X)*dy - (p.Y-a.Y)*dx
	return (cross * cross) / lenSq
}
