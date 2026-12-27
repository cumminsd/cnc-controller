package cam

import (
	"fmt"
	"math"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/importer"
)

const clipperScale = 1000.0

// GenerateGCode compiles a 2.5D CAM Job into GRBL/grblHAL-compatible G-code.
func GenerateGCode(job Job) (string, error) {
	if job.SafeZ <= 0 {
		return "", fmt.Errorf("safeZ must be positive, got %v", job.SafeZ)
	}
	if len(job.Operations) == 0 {
		return "", fmt.Errorf("at least one CAM operation is required")
	}

	shapeMap := make(map[string]importer.VectorShape, len(job.Shapes))
	for _, sh := range job.Shapes {
		shapeMap[sh.ID] = sh
	}

	var b strings.Builder
	b.WriteString("G21 G90 G17\n")
	fmt.Fprintf(&b, "G0 Z%.3f\n", job.SafeZ)

	lastTool := -1
	for idx, op := range job.Operations {
		if err := validateOperation(op); err != nil {
			return "", fmt.Errorf("operation[%d]: %w", idx, err)
		}
		if op.Tool.Number != lastTool {
			fmt.Fprintf(&b, "T%d M6\n", op.Tool.Number)
			if op.Tool.SpindleRPM > 0 {
				fmt.Fprintf(&b, "S%.0f M3\n", op.Tool.SpindleRPM)
			}
			lastTool = op.Tool.Number
		}

		switch op.Kind {
		case OpProfile:
			if err := emitProfile(&b, job.SafeZ, op, shapeMap); err != nil {
				return "", err
			}
		case OpPocket:
			if err := emitPocket(&b, job.SafeZ, op, shapeMap); err != nil {
				return "", err
			}
		case OpFacing:
			emitFacing(&b, job.SafeZ, op)
		case OpDrill:
			emitDrill(&b, job.SafeZ, op, shapeMap)
		case OpVCarve:
			if err := emitVCarve(&b, job.SafeZ, op, shapeMap); err != nil {
				return "", err
			}
		default:
			return "", fmt.Errorf("unsupported operation kind %q", op.Kind)
		}
	}

	fmt.Fprintf(&b, "G0 Z%.3f\n", job.SafeZ)
	b.WriteString("M5\nM30\n")
	return b.String(), nil
}

// RestArea computes regions inside shapes that roughDiamMM cannot reach,
// returning areas to be cleaned up by finishDiamMM.
func RestArea(shapes []clipper2.Path, roughDiamMM, finishDiamMM float64) ([]clipper2.Path, error) {
	if roughDiamMM <= finishDiamMM || finishDiamMM <= 0 {
		return nil, fmt.Errorf("roughDiamMM (%.3f) must be > finishDiamMM (%.3f) > 0", roughDiamMM, finishDiamMM)
	}
	eroded, err := clipper2.OffsetPaths(shapes, -roughDiamMM*0.5, clipper2.JoinRound, clipper2.EndPolygon, 2.0, clipperScale)
	if err != nil {
		return nil, err
	}
	reachable, err := clipper2.OffsetPaths(eroded, roughDiamMM*0.5, clipper2.JoinRound, clipper2.EndPolygon, 2.0, clipperScale)
	if err != nil {
		return nil, err
	}
	return clipper2.BooleanOp(clipper2.ClipDifference, clipper2.FillNonZero, shapes, reachable, clipperScale)
}

func validateOperation(op Operation) error {
	if op.Tool.DiameterMM <= 0 {
		return fmt.Errorf("tool diameter must be positive")
	}
	if op.Tool.StepdownMM <= 0 {
		return fmt.Errorf("tool stepdown must be positive")
	}
	if op.Tool.FeedMMMin <= 0 || op.Tool.PlungeMMMin <= 0 {
		return fmt.Errorf("feed and plunge rates must be positive")
	}
	if op.TargetDepthMM <= 0 {
		return fmt.Errorf("targetDepthMm must be positive")
	}
	return nil
}

func selectShapes(op Operation, shapeMap map[string]importer.VectorShape) ([]importer.VectorShape, error) {
	var out []importer.VectorShape
	for _, id := range op.ShapeIDs {
		sh, ok := shapeMap[id]
		if !ok {
			return nil, fmt.Errorf("shape %q not found", id)
		}
		out = append(out, sh)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no shapes selected for %s operation", op.Kind)
	}
	return out, nil
}

func depthPasses(targetDepth, stepdown float64) []float64 {
	var depths []float64
	for d := stepdown; d < targetDepth-1e-6; d += stepdown {
		depths = append(depths, -d)
	}
	depths = append(depths, -targetDepth)
	return depths
}

func signedArea(p clipper2.Path) float64 {
	if len(p) < 3 {
		return 0
	}
	var sum float64
	for i := range p {
		j := (i + 1) % len(p)
		sum += p[i].X*p[j].Y - p[j].X*p[i].Y
	}
	return sum * 0.5
}

func reversePath(p clipper2.Path) clipper2.Path {
	rev := make(clipper2.Path, len(p))
	for i := range p {
		rev[i] = p[len(p)-1-i]
	}
	return rev
}

func pointInPolygon(pt clipper2.Point, poly clipper2.Path) bool {
	inside := false
	n := len(poly)
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if ((yi > pt.Y) != (yj > pt.Y)) && (pt.X < (xj-xi)*(pt.Y-yi)/(yj-yi+1e-18)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

// normalizeCompoundOrientation orients outer boundaries CCW (even nesting depth)
// and enclosed holes CW (odd nesting depth) so Clipper2 preserves islands.
func normalizeCompoundOrientation(polys []clipper2.Path) []clipper2.Path {
	type aabb struct {
		minX, minY, maxX, maxY float64
		valid                  bool
	}
	boxes := make([]aabb, len(polys))
	for i, p := range polys {
		if len(p) < 3 {
			continue
		}
		b := aabb{minX: p[0].X, minY: p[0].Y, maxX: p[0].X, maxY: p[0].Y, valid: true}
		for _, pt := range p[1:] {
			if pt.X < b.minX {
				b.minX = pt.X
			}
			if pt.X > b.maxX {
				b.maxX = pt.X
			}
			if pt.Y < b.minY {
				b.minY = pt.Y
			}
			if pt.Y > b.maxY {
				b.maxY = pt.Y
			}
		}
		boxes[i] = b
	}

	out := make([]clipper2.Path, len(polys))
	for i, p := range polys {
		if len(p) < 3 {
			out[i] = p
			continue
		}
		depth := 0
		probe := p[0]
		for j, other := range polys {
			if i == j || !boxes[j].valid {
				continue
			}
			b := boxes[j]
			if probe.X < b.minX || probe.X > b.maxX || probe.Y < b.minY || probe.Y > b.maxY {
				continue
			}
			if pointInPolygon(probe, other) {
				depth++
			}
		}
		area := signedArea(p)
		wantCCW := depth%2 == 0
		if (wantCCW && area < 0) || (!wantCCW && area > 0) {
			out[i] = reversePath(p)
		} else {
			out[i] = p
		}
	}
	return out
}

func pathsAbsArea(paths []clipper2.Path) float64 {
	var total float64
	for _, p := range paths {
		total += signedArea(p)
	}
	return math.Abs(total)
}

func emitProfile(b *strings.Builder, safeZ float64, op Operation, shapeMap map[string]importer.VectorShape) error {
	shapes, err := selectShapes(op, shapeMap)
	if err != nil {
		return err
	}

	delta := 0.0
	switch op.ProfileSide {
	case SideOutside:
		delta = op.Tool.DiameterMM*0.5 + op.StockToLeaveMM
	case SideInside:
		delta = -(op.Tool.DiameterMM*0.5 + op.StockToLeaveMM)
	case SideOn, "":
		delta = 0
	default:
		return fmt.Errorf("invalid profileSide %q", op.ProfileSide)
	}

	depths := depthPasses(op.TargetDepthMM, op.Tool.StepdownMM)

	var closedPolys []clipper2.Path
	var openShapes []importer.VectorShape
	for _, sh := range shapes {
		if sh.Closed && len(sh.Points) >= 3 {
			closedPolys = append(closedPolys, sh.Points)
		} else if len(sh.Points) >= 2 {
			openShapes = append(openShapes, sh)
		}
	}

	type profileLoop struct {
		pts    clipper2.Path
		closed bool
	}
	var allLoops []profileLoop

	if len(closedPolys) > 0 {
		norm := normalizeCompoundOrientation(closedPolys)
		var res []clipper2.Path
		if delta == 0 {
			res = norm
		} else {
			res, err = clipper2.OffsetPaths(norm, delta, clipper2.JoinRound, clipper2.EndPolygon, 2.0, clipperScale)
			if err != nil {
				return err
			}
		}
		for _, p := range res {
			if len(p) >= 2 {
				allLoops = append(allLoops, profileLoop{pts: p, closed: true})
			}
		}
	}

	for _, sh := range openShapes {
		var res []clipper2.Path
		if delta == 0 {
			res = []clipper2.Path{sh.Points}
		} else {
			res, err = clipper2.OffsetPaths([]clipper2.Path{sh.Points}, delta, clipper2.JoinRound, clipper2.EndRound, 2.0, clipperScale)
			if err != nil {
				return err
			}
		}
		for _, p := range res {
			if len(p) >= 2 {
				allLoops = append(allLoops, profileLoop{pts: p, closed: delta != 0})
			}
		}
	}

	// Order loops by greedy nearest-neighbor from (0,0) to minimize rapid jumps.
	ordered := make([]profileLoop, 0, len(allLoops))
	used := make([]bool, len(allLoops))
	curPos := clipper2.Point{X: 0, Y: 0}
	for range allLoops {
		bestIdx := -1
		bestDist := math.Inf(1)
		for i, lp := range allLoops {
			if used[i] {
				continue
			}
			d := math.Hypot(lp.pts[0].X-curPos.X, lp.pts[0].Y-curPos.Y)
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		used[bestIdx] = true
		chosen := allLoops[bestIdx]
		ordered = append(ordered, chosen)
		if chosen.closed {
			curPos = chosen.pts[0]
		} else {
			curPos = chosen.pts[len(chosen.pts)-1]
		}
	}

	for _, lp := range ordered {
		pts := lp.pts
		if lp.closed && op.Fillet != FilletNone {
			pts = ApplyCornerFillets(pts, op.Tool.DiameterMM, op.Fillet)
		}
		if op.Climb {
			pts = reversePath(pts)
		}
		for passIdx, z := range depths {
			isFirst := passIdx == 0
			isFinal := passIdx == len(depths)-1
			tabs := TabConfig{}
			if isFinal && lp.closed && op.Tabs.Count > 0 && op.Tabs.WidthMM > 0 && op.Tabs.HeightMM > 0 {
				tabs = op.Tabs
			}
			// On closed loops without tabs, stay down at the start XY between consecutive depth passes.
			retractBefore := isFirst || !lp.closed
			retractAfter := isFinal || !lp.closed
			emitLoopPass(b, safeZ, pts, lp.closed, z, op.Tool, op.RampLengthMM, tabs, retractBefore, retractAfter)
		}
	}
	return nil
}

func emitPocket(b *strings.Builder, safeZ float64, op Operation, shapeMap map[string]importer.VectorShape) error {
	shapes, err := selectShapes(op, shapeMap)
	if err != nil {
		return err
	}
	stepoverPct := op.Tool.StepoverPct
	if stepoverPct <= 0 || stepoverPct > 95 {
		stepoverPct = 50
	}
	stepoverMM := op.Tool.DiameterMM * (stepoverPct / 100.0)

	var rawPolys []clipper2.Path
	for _, sh := range shapes {
		if !sh.Closed || len(sh.Points) < 3 {
			continue
		}
		rawPolys = append(rawPolys, sh.Points)
	}
	if len(rawPolys) == 0 {
		return fmt.Errorf("pocket requires at least one closed shape")
	}
	region := normalizeCompoundOrientation(rawPolys)
	if op.RestRoughDiamMM > op.Tool.DiameterMM {
		rest, err := RestArea(region, op.RestRoughDiamMM, op.Tool.DiameterMM)
		if err != nil {
			return err
		}
		if len(rest) == 0 {
			return nil
		}
		region = rest
	}

	// Build concentric inward offset rings from outer boundary inward.
	var rings [][]clipper2.Path
	firstOffset := -(op.Tool.DiameterMM*0.5 + op.StockToLeaveMM)
	cur, err := clipper2.OffsetPaths(region, firstOffset, clipper2.JoinBevel, clipper2.EndPolygon, 2.0, clipperScale)
	if err != nil {
		return err
	}
	const maxPocketRings = 250
	prevArea := math.Inf(1)
	for len(cur) > 0 && len(rings) < maxPocketRings {
		area := pathsAbsArea(cur)
		if area < 1e-3 || area >= prevArea*0.9999 {
			break
		}
		prevArea = area
		rings = append(rings, cur)
		cur, err = clipper2.OffsetPaths(cur, -math.Max(0.1, stepoverMM), clipper2.JoinBevel, clipper2.EndPolygon, 2.0, clipperScale)
		if err != nil {
			return err
		}
	}

	for _, z := range depthPasses(op.TargetDepthMM, op.Tool.StepdownMM) {
		for _, layerRings := range rings {
			for _, ring := range layerRings {
				if len(ring) >= 3 {
					pts := ring
					if op.Fillet != FilletNone {
						pts = ApplyCornerFillets(pts, op.Tool.DiameterMM, op.Fillet)
					}
					if op.Climb {
						pts = reversePath(pts)
					}
					emitLoopWithRampAndTabs(b, safeZ, pts, true, z, op.Tool, op.RampLengthMM, TabConfig{})
				}
			}
		}
	}
	return nil
}

func emitFacing(b *strings.Builder, safeZ float64, op Operation) {
	if op.WidthMM <= 0 || op.HeightMM <= 0 {
		return
	}
	stepoverPct := op.Tool.StepoverPct
	if stepoverPct <= 0 || stepoverPct > 95 {
		stepoverPct = 60
	}
	stepY := op.Tool.DiameterMM * (stepoverPct / 100.0)
	r := op.Tool.DiameterMM * 0.5

	for _, z := range depthPasses(op.TargetDepthMM, op.Tool.StepdownMM) {
		fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
		fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", -r, 0.0)
		fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", z, op.Tool.PlungeMMMin)
		dir := 1
		for y := 0.0; y <= op.HeightMM+1e-6; y += stepY {
			xTarget := op.WidthMM + r
			if dir < 0 {
				xTarget = -r
			}
			fmt.Fprintf(b, "G1 Y%.3f F%.1f\n", math.Min(y, op.HeightMM), op.Tool.FeedMMMin)
			fmt.Fprintf(b, "G1 X%.3f F%.1f\n", xTarget, op.Tool.FeedMMMin)
			dir = -dir
		}
	}
	fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
}

func emitDrill(b *strings.Builder, safeZ float64, op Operation, shapeMap map[string]importer.VectorShape) {
	pts := op.DrillPoints
	if len(pts) == 0 && len(op.ShapeIDs) > 0 {
		for _, id := range op.ShapeIDs {
			sh, ok := shapeMap[id]
			if !ok || len(sh.Points) == 0 {
				continue
			}
			minX, maxX := sh.Points[0].X, sh.Points[0].X
			minY, maxY := sh.Points[0].Y, sh.Points[0].Y
			for _, p := range sh.Points[1:] {
				if p.X < minX {
					minX = p.X
				}
				if p.X > maxX {
					maxX = p.X
				}
				if p.Y < minY {
					minY = p.Y
				}
				if p.Y > maxY {
					maxY = p.Y
				}
			}
			pts = append(pts, clipper2.Point{X: (minX + maxX) * 0.5, Y: (minY + maxY) * 0.5})
		}
	}
	for _, pt := range pts {
		fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
		fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", pt.X, pt.Y)
		for _, z := range depthPasses(op.TargetDepthMM, op.Tool.StepdownMM) {
			fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", z, op.Tool.PlungeMMMin)
			fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
		}
	}
}

func emitVCarve(b *strings.Builder, safeZ float64, op Operation, shapeMap map[string]importer.VectorShape) error {
	shapes, err := selectShapes(op, shapeMap)
	if err != nil {
		return err
	}
	angle := op.Tool.AngleDeg
	if angle <= 0 || angle >= 179 {
		angle = 60
	}
	halfRad := (angle * 0.5) * math.Pi / 180.0
	depths := depthPasses(op.TargetDepthMM, op.Tool.StepdownMM)

	for _, sh := range shapes {
		for _, z := range depths {
			inset := (-z) * math.Tan(halfRad)
			paths, err := clipper2.OffsetPaths([]clipper2.Path{sh.Points}, -inset, clipper2.JoinMiter, clipper2.EndPolygon, 2.0, clipperScale)
			if err != nil {
				return err
			}
			for _, p := range paths {
				if len(p) >= 2 {
					emitLoopWithRampAndTabs(b, safeZ, p, true, z, op.Tool, 0, TabConfig{})
				}
			}
		}
	}
	return nil
}

func emitLoopWithRampAndTabs(
	b *strings.Builder,
	safeZ float64,
	pts clipper2.Path,
	closed bool,
	z float64,
	tool Tool,
	rampLen float64,
	tabs TabConfig,
) {
	emitLoopPass(b, safeZ, pts, closed, z, tool, rampLen, tabs, true, true)
}

func emitLoopPass(
	b *strings.Builder,
	safeZ float64,
	pts clipper2.Path,
	closed bool,
	z float64,
	tool Tool,
	rampLen float64,
	tabs TabConfig,
	retractBefore bool,
	retractAfter bool,
) {
	if len(pts) < 2 {
		return
	}
	loop := make(clipper2.Path, len(pts))
	copy(loop, pts)
	if closed {
		loop = append(loop, pts[0])
	}

	if retractBefore {
		fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
		fmt.Fprintf(b, "G0 X%.3f Y%.3f\n", loop[0].X, loop[0].Y)
	}

	if rampLen > 0 && len(loop) >= 2 {
		// Ramp down along the first segment from Z=0 to target z.
		segLen := math.Hypot(loop[1].X-loop[0].X, loop[1].Y-loop[0].Y)
		rampDist := math.Min(rampLen, segLen)
		if rampDist > 1e-3 {
			t := rampDist / segLen
			rx := loop[0].X + (loop[1].X-loop[0].X)*t
			ry := loop[0].Y + (loop[1].Y-loop[0].Y)*t
			fmt.Fprintf(b, "G1 Z0.000 F%.1f\n", tool.PlungeMMMin)
			fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", rx, ry, z, tool.FeedMMMin)
		} else {
			fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", z, tool.PlungeMMMin)
		}
	} else {
		fmt.Fprintf(b, "G1 Z%.3f F%.1f\n", z, tool.PlungeMMMin)
	}

	if tabs.Count <= 0 {
		for i := 1; i < len(loop); i++ {
			fmt.Fprintf(b, "G1 X%.3f Y%.3f F%.1f\n", loop[i].X, loop[i].Y, tool.FeedMMMin)
		}
		if retractAfter {
			fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
		}
		return
	}

	// Compute perimeter length and evenly spaced tab intervals.
	totalLen := 0.0
	for i := 1; i < len(loop); i++ {
		totalLen += math.Hypot(loop[i].X-loop[i-1].X, loop[i].Y-loop[i-1].Y)
	}
	tabZ := math.Min(0, z+tabs.HeightMM)
	spacing := totalLen / float64(tabs.Count)
	halfTab := tabs.WidthMM * 0.5

	inTab := func(dist float64) bool {
		for k := 0; k < tabs.Count; k++ {
			center := spacing * (float64(k) + 0.5)
			if math.Abs(dist-center) <= halfTab {
				return true
			}
		}
		return false
	}

	curDist := 0.0
	for i := 1; i < len(loop); i++ {
		a, c := loop[i-1], loop[i]
		segLen := math.Hypot(c.X-a.X, c.Y-a.Y)
		steps := int(math.Max(1, math.Ceil(segLen/math.Max(1.0, halfTab))))
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			px := a.X + (c.X-a.X)*t
			py := a.Y + (c.Y-a.Y)*t
			d := curDist + segLen*t
			targetZ := z
			if inTab(d) {
				targetZ = tabZ
			}
			fmt.Fprintf(b, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", px, py, targetZ, tool.FeedMMMin)
		}
		curDist += segLen
	}
	if retractAfter {
		fmt.Fprintf(b, "G0 Z%.3f\n", safeZ)
	}
}
