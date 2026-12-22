package gcode

import (
	"fmt"
	"math"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

const arcRadiusToleranceMM = 0.005

func planeAxes(p Plane, a machine.Axes) (u, v, w float64) {
	switch p {
	case PlaneZX:
		return a.Z, a.X, a.Y
	case PlaneYZ:
		return a.Y, a.Z, a.X
	default:
		return a.X, a.Y, a.Z
	}
}

func setPlaneAxes(p Plane, base machine.Axes, u, v, w float64) machine.Axes {
	out := base
	switch p {
	case PlaneZX:
		out.Z, out.X, out.Y = u, v, w
	case PlaneYZ:
		out.Y, out.Z, out.X = u, v, w
	default:
		out.X, out.Y, out.Z = u, v, w
	}
	return out
}

func resolveArc(
	plane Plane,
	cw bool,
	start, end machine.Axes,
	hasI, hasJ, hasK bool,
	iVal, jVal, kVal float64,
	hasR bool,
	rVal float64,
) (center machine.Axes, radius, sweepRad, lengthMM float64, err error) {
	hasIJK := hasI || hasJ || hasK
	if hasIJK && hasR {
		return machine.Axes{}, 0, 0, 0, fmt.Errorf("cannot specify both I/J/K and R for an arc")
	}
	if !hasIJK && !hasR {
		return machine.Axes{}, 0, 0, 0, fmt.Errorf("arc requires either I/J/K offsets or R radius")
	}

	su, sv, sw := planeAxes(plane, start)
	eu, ev, ew := planeAxes(plane, end)

	var cu, cv float64
	if hasIJK {
		iu, iv, _ := planeAxes(plane, machine.Axes{X: iVal, Y: jVal, Z: kVal})
		cu = su + iu
		cv = sv + iv
		rStart := math.Hypot(su-cu, sv-cv)
		rEnd := math.Hypot(eu-cu, ev-cv)
		if rStart <= 1e-9 {
			return machine.Axes{}, 0, 0, 0, fmt.Errorf("arc radius must be > 0")
		}
		if math.Abs(rStart-rEnd) > arcRadiusToleranceMM {
			return machine.Axes{}, 0, 0, 0, fmt.Errorf("arc radius mismatch: start=%.4fmm, end=%.4fmm", rStart, rEnd)
		}
		radius = (rStart + rEnd) * 0.5
	} else {
		du := eu - su
		dv := ev - sv
		chord := math.Hypot(du, dv)
		if chord <= 1e-9 {
			return machine.Axes{}, 0, 0, 0, fmt.Errorf("full-circle arc is not supported in R mode")
		}
		absR := math.Abs(rVal)
		if absR < chord*0.5-arcRadiusToleranceMM {
			return machine.Axes{}, 0, 0, 0, fmt.Errorf("arc radius %.4fmm is smaller than half-chord %.4fmm", absR, chord*0.5)
		}
		radius = absR
		hSq := math.Max(0, absR*absR-(chord*0.5)*(chord*0.5))
		h := math.Sqrt(hSq)

		mu := (su + eu) * 0.5
		mv := (sv + ev) * 0.5
		// Unit normal to chord (rotated +90 deg CCW in UV plane).
		nu := -dv / chord
		nv := du / chord

		// Select center side based on CW/CCW and sign of R.
		sign := 1.0
		if cw {
			sign = -1.0
		}
		if rVal < 0 {
			sign = -sign
		}
		cu = mu + sign*h*nu
		cv = mv + sign*h*nv
	}

	startAngle := math.Atan2(sv-cv, su-cu)
	endAngle := math.Atan2(ev-cv, eu-cu)

	if cw {
		sweepRad = startAngle - endAngle
		if sweepRad <= 1e-9 {
			sweepRad += 2 * math.Pi
		}
	} else {
		sweepRad = endAngle - startAngle
		if sweepRad <= 1e-9 {
			sweepRad += 2 * math.Pi
		}
	}

	arcLen := radius * sweepRad
	dw := ew - sw
	lengthMM = math.Hypot(arcLen, dw)
	center = setPlaneAxes(plane, start, cu, cv, sw)
	return center, radius, sweepRad, lengthMM, nil
}

// DiscretizeArc samples an arc segment into points within maxChordErrorMM.
func DiscretizeArc(seg Segment, maxChordErrorMM float64) []machine.Axes {
	if seg.Type != SegArcCW && seg.Type != SegArcCCW || seg.Radius <= 1e-9 {
		return []machine.Axes{seg.Start, seg.End}
	}
	if maxChordErrorMM <= 1e-6 {
		maxChordErrorMM = 0.01
	}

	ratio := 1.0 - maxChordErrorMM/seg.Radius
	var stepAngle float64
	if ratio <= -1.0 {
		stepAngle = math.Pi / 2
	} else {
		stepAngle = 2 * math.Acos(math.Min(1.0, ratio))
	}
	if stepAngle < 0.01 {
		stepAngle = 0.01
	}

	steps := int(math.Ceil(seg.SweepRad / stepAngle))
	if steps < 4 {
		steps = 4
	}
	if steps > 4096 {
		steps = 4096
	}

	su, sv, sw := planeAxes(seg.Plane, seg.Start)
	cu, cv, _ := planeAxes(seg.Plane, seg.Center)
	_, _, ew := planeAxes(seg.Plane, seg.End)

	startAngle := math.Atan2(sv-cv, su-cu)
	dir := 1.0
	if seg.Type == SegArcCW {
		dir = -1.0
	}

	pts := make([]machine.Axes, 0, steps+1)
	pts = append(pts, seg.Start)
	for i := 1; i < steps; i++ {
		t := float64(i) / float64(steps)
		ang := startAngle + dir*seg.SweepRad*t
		u := cu + seg.Radius*math.Cos(ang)
		v := cv + seg.Radius*math.Sin(ang)
		w := sw + (ew-sw)*t
		pt := setPlaneAxes(seg.Plane, seg.Start, u, v, w)
		pt.A = seg.Start.A + (seg.End.A-seg.Start.A)*t
		pt.B = seg.Start.B + (seg.End.B-seg.Start.B)*t
		pt.C = seg.Start.C + (seg.End.C-seg.Start.C)*t
		pts = append(pts, pt)
	}
	pts = append(pts, seg.End)
	return pts
}

// CheckBounds verifies that all segments (including discretized arcs) stay within limits.
func CheckBounds(prog Program, limits machine.Limits, wco machine.Axes) error {
	for _, seg := range prog.Segments {
		if seg.Type == SegToolChange || seg.Type == SegDwell {
			continue
		}
		if seg.Type == SegArcCW || seg.Type == SegArcCCW {
			for _, pt := range DiscretizeArc(seg, 0.05) {
				if err := limits.CheckPoint(machine.WorkToMachine(pt, wco)); err != nil {
					return fmt.Errorf("line %d: %w", seg.LineNumber, err)
				}
			}
			continue
		}
		if err := limits.CheckPoint(machine.WorkToMachine(seg.Start, wco)); err != nil {
			return fmt.Errorf("line %d: %w", seg.LineNumber, err)
		}
		if err := limits.CheckPoint(machine.WorkToMachine(seg.End, wco)); err != nil {
			return fmt.Errorf("line %d: %w", seg.LineNumber, err)
		}
	}
	return nil
}
