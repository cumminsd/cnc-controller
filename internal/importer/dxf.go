package importer

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
)

// DXFOptions configures unit conversion, deduplication, and open-path joining.
type DXFOptions struct {
	UnitScaleMM     float64 // 1.0 for mm, 25.4 for inches.
	JoinToleranceMM float64 // Defaults to 0.1mm.
}

type dxfSegment struct {
	layer string
	a, b  clipper2.Point
}

// ParseDXF reads an ASCII DXF ENTITIES section, evaluates splines/arcs, deduplicates lines,
// and joins connected segments/polylines into closed shapes.
func ParseDXF(r io.Reader, opts DXFOptions) (Document, error) {
	if opts.UnitScaleMM <= 0 {
		opts.UnitScaleMM = 1.0
	}
	if opts.JoinToleranceMM <= 0 {
		opts.JoinToleranceMM = 0.1
	}

	scanner := bufio.NewScanner(r)
	var (
		inEntities bool
		curType    string
		curLayer   = "0"
		x1, y1     float64
		x2, y2     float64
		cx, cy     float64
		rad        float64
		ang1, ang2 float64
		polyPts    []clipper2.Point
		polyClosed bool
		splineDeg  int
		splineKnots []float64
		splineCtrl []clipper2.Point
		splineClosed bool
		segments   []dxfSegment
		shapes     []VectorShape
		shapeIdx   int
	)

	flushEntity := func() {
		switch curType {
		case "LINE":
			a := clipper2.Point{X: x1 * opts.UnitScaleMM, Y: y1 * opts.UnitScaleMM}
			b := clipper2.Point{X: x2 * opts.UnitScaleMM, Y: y2 * opts.UnitScaleMM}
			if dist(a, b) > 1e-6 {
				segments = append(segments, dxfSegment{layer: curLayer, a: a, b: b})
			}
		case "CIRCLE":
			if rad > 0 {
				shapeIdx++
				shapes = append(shapes, VectorShape{
					ID:     fmt.Sprintf("dxf-%d", shapeIdx),
					Layer:  curLayer,
					Color:  "#000000",
					Closed: true,
					Points: discretizeEllipse(cx*opts.UnitScaleMM, cy*opts.UnitScaleMM, rad*opts.UnitScaleMM, rad*opts.UnitScaleMM, 0.02),
				})
			}
		case "ARC":
			if rad > 0 {
				pts := discretizeArc(cx*opts.UnitScaleMM, cy*opts.UnitScaleMM, rad*opts.UnitScaleMM, ang1, ang2, 0.02)
				for i := 0; i+1 < len(pts); i++ {
					segments = append(segments, dxfSegment{layer: curLayer, a: pts[i], b: pts[i+1]})
				}
			}
		case "LWPOLYLINE":
			if len(polyPts) >= 2 {
				shapeIdx++
				shapes = append(shapes, VectorShape{
					ID:     fmt.Sprintf("dxf-%d", shapeIdx),
					Layer:  curLayer,
					Color:  "#000000",
					Closed: polyClosed,
					Points: polyPts,
				})
			}
		case "SPLINE":
			if len(splineCtrl) >= 2 {
				pts := evaluateBSpline(splineDeg, splineKnots, splineCtrl)
				if len(pts) >= 2 {
					shapeIdx++
					shapes = append(shapes, VectorShape{
						ID:     fmt.Sprintf("dxf-%d", shapeIdx),
						Layer:  curLayer,
						Color:  "#000000",
						Closed: splineClosed,
						Points: pts,
					})
				}
			}
		}
		curType = ""
		curLayer = "0"
		x1, y1, x2, y2, cx, cy, rad, ang1, ang2 = 0, 0, 0, 0, 0, 0, 0, 0, 0
		polyPts = nil
		polyClosed = false
		splineDeg = 3
		splineKnots = nil
		splineCtrl = nil
		splineClosed = false
	}

	for scanner.Scan() {
		codeStr := strings.TrimSpace(scanner.Text())
		if !scanner.Scan() {
			break
		}
		valStr := strings.TrimSpace(scanner.Text())
		code, err := strconv.Atoi(codeStr)
		if err != nil {
			continue
		}

		if code == 2 && valStr == "ENTITIES" {
			inEntities = true
			continue
		}
		if !inEntities {
			continue
		}
		if code == 0 && (valStr == "ENDSEC" || valStr == "EOF") {
			flushEntity()
			break
		}
		if code == 0 {
			flushEntity()
			curType = strings.ToUpper(valStr)
			continue
		}

		val, _ := strconv.ParseFloat(valStr, 64)
		switch code {
		case 8:
			curLayer = valStr
		case 10:
			switch curType {
			case "LWPOLYLINE":
				polyPts = append(polyPts, clipper2.Point{X: val * opts.UnitScaleMM})
			case "SPLINE":
				splineCtrl = append(splineCtrl, clipper2.Point{X: val * opts.UnitScaleMM})
			default:
				x1, cx = val, val
			}
		case 20:
			switch curType {
			case "LWPOLYLINE":
				if len(polyPts) > 0 {
					polyPts[len(polyPts)-1].Y = val * opts.UnitScaleMM
				}
			case "SPLINE":
				if len(splineCtrl) > 0 {
					splineCtrl[len(splineCtrl)-1].Y = val * opts.UnitScaleMM
				}
			default:
				y1, cy = val, val
			}
		case 11:
			x2 = val
		case 21:
			y2 = val
		case 40:
			if curType == "SPLINE" {
				splineKnots = append(splineKnots, val)
			} else {
				rad = val
			}
		case 50:
			ang1 = val
		case 51:
			ang2 = val
		case 70:
			if curType == "LWPOLYLINE" && int(val)&1 != 0 {
				polyClosed = true
			} else if curType == "SPLINE" && int(val)&1 != 0 {
				splineClosed = true
			}
		case 71:
			if curType == "SPLINE" && int(val) > 0 {
				splineDeg = int(val)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Document{}, fmt.Errorf("read DXF: %w", err)
	}

	joined := joinAndDedupeSegments(segments, opts.JoinToleranceMM, &shapeIdx)
	shapes = append(shapes, joined...)
	shapes = joinOpenVectorShapes(shapes, opts.JoinToleranceMM)

	doc := Document{Shapes: shapes}
	if minX, minY, maxX, maxY, ok := computeDocBounds(shapes); ok {
		doc.WidthMM = maxX - minX
		doc.HeightMM = maxY - minY
	}
	analyzeDocument(&doc)
	return doc, nil
}

// evaluateBSpline evaluates a clamped/open B-spline using De Boor's algorithm.
func evaluateBSpline(degree int, knots []float64, ctrl []clipper2.Point) []clipper2.Point {
	n := len(ctrl)
	if n < 2 {
		return ctrl
	}
	if degree < 1 {
		degree = 1
	}
	if degree >= n {
		degree = n - 1
	}
	if len(knots) < n+degree+1 {
		// Fallback to uniform clamped knot vector if missing/malformed.
		knots = make([]float64, n+degree+1)
		maxK := float64(n - degree)
		for i := range knots {
			if i <= degree {
				knots[i] = 0
			} else if i >= n {
				knots[i] = maxK
			} else {
				knots[i] = float64(i - degree)
			}
		}
	}

	tMin := knots[degree]
	tMax := knots[n]
	if tMax <= tMin {
		return ctrl
	}

	steps := n * 6
	if steps < 12 {
		steps = 12
	}
	if steps > 256 {
		steps = 256
	}

	out := make([]clipper2.Point, 0, steps+1)
	d := make([]clipper2.Point, degree+1)
	for s := 0; s <= steps; s++ {
		u := tMin + (tMax-tMin)*float64(s)/float64(steps)
		if s == steps {
			u = tMax - 1e-9
		}
		k := degree
		for k < n-1 && u >= knots[k+1] {
			k++
		}
		for j := 0; j <= degree; j++ {
			d[j] = ctrl[j+k-degree]
		}
		for r := 1; r <= degree; r++ {
			for j := degree; j >= r; j-- {
				idx := j + k - degree
				den := knots[idx+degree+1-r] - knots[idx]
				alpha := 0.0
				if math.Abs(den) > 1e-12 {
					alpha = (u - knots[idx]) / den
				}
				d[j].X = (1-alpha)*d[j-1].X + alpha*d[j].X
				d[j].Y = (1-alpha)*d[j-1].Y + alpha*d[j].Y
			}
		}
		if s == steps {
			out = append(out, ctrl[n-1])
		} else {
			out = append(out, d[degree])
		}
	}
	return out
}

func discretizeArc(cx, cy, r, startDeg, endDeg, tol float64) []clipper2.Point {
	sweep := endDeg - startDeg
	if sweep <= 0 {
		sweep += 360
	}
	steps := int(math.Ceil((sweep * math.Pi / 180) / math.Max(0.05, 2*math.Acos(math.Max(-1, 1-tol/r)))))
	if steps < 4 {
		steps = 4
	}
	pts := make([]clipper2.Point, steps+1)
	for i := 0; i <= steps; i++ {
		ang := (startDeg + sweep*float64(i)/float64(steps)) * math.Pi / 180
		pts[i] = clipper2.Point{X: cx + r*math.Cos(ang), Y: cy + r*math.Sin(ang)}
	}
	return pts
}

func joinAndDedupeSegments(raw []dxfSegment, tol float64, shapeIdx *int) []VectorShape {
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

	dedupGrid := make(map[cellKey][]int, len(raw))
	deduped := make([]dxfSegment, 0, len(raw))
	for _, s := range raw {
		ck := cellOf(s.layer, s.a)
		dup := false
		for dx := int64(-1); dx <= 1 && !dup; dx++ {
			for dy := int64(-1); dy <= 1 && !dup; dy++ {
				for _, idx := range dedupGrid[cellKey{ck.layer, ck.cx + dx, ck.cy + dy}] {
					k := deduped[idx]
					sameDir := dist(s.a, k.a) <= tol && dist(s.b, k.b) <= tol
					revDir := dist(s.a, k.b) <= tol && dist(s.b, k.a) <= tol
					if sameDir || revDir {
						dup = true
						break
					}
				}
			}
		}
		if !dup {
			idx := len(deduped)
			deduped = append(deduped, s)
			dedupGrid[ck] = append(dedupGrid[ck], idx)
			if bk := cellOf(s.layer, s.b); bk != ck {
				dedupGrid[bk] = append(dedupGrid[bk], idx)
			}
		}
	}

	type epRef struct {
		segIdx int
		isEndB bool
	}
	epGrid := make(map[cellKey][]epRef, len(deduped)*2)
	for i, s := range deduped {
		ka := cellOf(s.layer, s.a)
		kb := cellOf(s.layer, s.b)
		epGrid[ka] = append(epGrid[ka], epRef{segIdx: i, isEndB: false})
		epGrid[kb] = append(epGrid[kb], epRef{segIdx: i, isEndB: true})
	}

	used := make([]bool, len(deduped))
	findMatch := func(layer string, tip clipper2.Point) (int, clipper2.Point, bool) {
		ck := cellOf(layer, tip)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, ref := range epGrid[cellKey{ck.layer, ck.cx + dx, ck.cy + dy}] {
					if used[ref.segIdx] {
						continue
					}
					s := deduped[ref.segIdx]
					if !ref.isEndB && dist(tip, s.a) <= tol {
						return ref.segIdx, s.b, true
					}
					if ref.isEndB && dist(tip, s.b) <= tol {
						return ref.segIdx, s.a, true
					}
				}
			}
		}
		return 0, clipper2.Point{}, false
	}

	var out []VectorShape
	for i := range deduped {
		if used[i] {
			continue
		}
		used[i] = true
		layer := deduped[i].layer
		// Grow forward from b and backward from a, then combine without O(K^2) prepends.
		forward := []clipper2.Point{deduped[i].a, deduped[i].b}
		for {
			tail := forward[len(forward)-1]
			j, nextPt, ok := findMatch(layer, tail)
			if !ok {
				break
			}
			used[j] = true
			forward = append(forward, nextPt)
		}
		var backward []clipper2.Point
		head := forward[0]
		for {
			j, prevPt, ok := findMatch(layer, head)
			if !ok {
				break
			}
			used[j] = true
			backward = append(backward, prevPt)
			head = prevPt
		}

		chain := make([]clipper2.Point, 0, len(backward)+len(forward))
		for k := len(backward) - 1; k >= 0; k-- {
			chain = append(chain, backward[k])
		}
		chain = append(chain, forward...)

		closed := len(chain) >= 3 && dist(chain[0], chain[len(chain)-1]) <= tol
		if closed {
			chain = chain[:len(chain)-1]
		}
		*shapeIdx++
		out = append(out, VectorShape{
			ID:     fmt.Sprintf("dxf-%d", *shapeIdx),
			Layer:  layer,
			Color:  "#000000",
			Closed: closed,
			Points: chain,
		})
	}
	return out
}

func dist(a, b clipper2.Point) float64 {
	return math.Hypot(a.X-b.X, a.Y-b.Y)
}
