package clipper2

/*
#cgo CXXFLAGS: -std=c++17 -O2 -I${SRCDIR}/../../../third_party/clipper2/include
#include "shim.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"
)

// Point represents a 2D coordinate in user units (typically mm).
type Point struct {
	X float64
	Y float64
}

// Path represents a sequence of 2D points.
type Path []Point

// ClipType defines boolean operations supported by Clipper2.
type ClipType int

const (
	ClipNoOp         ClipType = 0
	ClipIntersection ClipType = 1
	ClipUnion        ClipType = 2
	ClipDifference   ClipType = 3
	ClipXor          ClipType = 4
)

// FillRule defines polygon winding fill rules.
type FillRule int

const (
	FillEvenOdd  FillRule = 0
	FillNonZero  FillRule = 1
	FillPositive FillRule = 2
	FillNegative FillRule = 3
)

// JoinType defines corner join styles when offsetting paths.
type JoinType int

const (
	JoinSquare JoinType = 0
	JoinBevel  JoinType = 1
	JoinRound  JoinType = 2
	JoinMiter  JoinType = 3
)

// EndType defines end-cap styles when offsetting open or closed paths.
type EndType int

const (
	EndPolygon EndType = 0
	EndJoined  EndType = 1
	EndButt    EndType = 2
	EndSquare  EndType = 3
	EndRound   EndType = 4
)

// BooleanOp performs a 2D boolean clipping operation using integer scaling.
func BooleanOp(op ClipType, fill FillRule, subjects, clips []Path, scale float64) ([]Path, error) {
	if err := validateScale(scale); err != nil {
		return nil, err
	}
	if err := validatePaths(subjects, scale); err != nil {
		return nil, err
	}
	if err := validatePaths(clips, scale); err != nil {
		return nil, err
	}

	cSubj, freeSubj := toCPaths(subjects, scale)
	defer freeSubj()
	cClips, freeClips := toCPaths(clips, scale)
	defer freeClips()

	res := C.c2_boolean_op(C.int(op), C.int(fill), &cSubj, &cClips)
	defer C.c2_free_paths(res)

	return fromCPaths(res, scale), nil
}

// OffsetPaths inflates or deflates paths by delta (in user units) using integer scaling.
func OffsetPaths(paths []Path, delta float64, join JoinType, end EndType, miterLimit, scale float64) ([]Path, error) {
	if err := validateScale(scale); err != nil {
		return nil, err
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return nil, fmt.Errorf("offset delta must be finite, got %v", delta)
	}
	if math.IsNaN(miterLimit) || math.IsInf(miterLimit, 0) || miterLimit < 0 {
		return nil, fmt.Errorf("miterLimit must be finite and non-negative, got %v", miterLimit)
	}
	if err := validatePaths(paths, scale); err != nil {
		return nil, err
	}

	cPaths, freePaths := toCPaths(paths, scale)
	defer freePaths()

	res := C.c2_offset_paths(&cPaths, C.double(delta*scale), C.int(join), C.int(end), C.double(miterLimit))
	defer C.c2_free_paths(res)

	return fromCPaths(res, scale), nil
}

func validateScale(scale float64) error {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return fmt.Errorf("scale must be finite and positive, got %v", scale)
	}
	return nil
}

const maxScaledCoord = float64(int64(1) << 60)

func validatePaths(paths []Path, scale float64) error {
	for i, p := range paths {
		for j, pt := range p {
			if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
				return fmt.Errorf("invalid coordinate at path[%d][%d]: (%v, %v)", i, j, pt.X, pt.Y)
			}
			if math.Abs(pt.X*scale) > maxScaledCoord || math.Abs(pt.Y*scale) > maxScaledCoord {
				return fmt.Errorf("scaled coordinate overflow at path[%d][%d]: (%v, %v)", i, j, pt.X, pt.Y)
			}
		}
	}
	return nil
}

func toCPaths(paths []Path, scale float64) (C.c2_paths, func()) {
	if len(paths) == 0 {
		return C.c2_paths{}, func() {}
	}
	totalPts := 0
	for _, p := range paths {
		totalPts += len(p)
	}
	cPathArr := (*C.c2_path)(C.calloc(C.size_t(len(paths)), C.size_t(unsafe.Sizeof(C.c2_path{}))))
	if cPathArr == nil {
		return C.c2_paths{}, func() {}
	}
	var flatPts *C.c2_point
	if totalPts > 0 {
		flatPts = (*C.c2_point)(C.malloc(C.size_t(totalPts) * C.size_t(unsafe.Sizeof(C.c2_point{}))))
		if flatPts == nil {
			C.free(unsafe.Pointer(cPathArr))
			return C.c2_paths{}, func() {}
		}
	}

	cPathSlice := unsafe.Slice(cPathArr, len(paths))
	var flatSlice []C.c2_point
	if totalPts > 0 {
		flatSlice = unsafe.Slice(flatPts, totalPts)
	}
	offset := 0
	for i, p := range paths {
		if len(p) == 0 {
			continue
		}
		for j, pt := range p {
			flatSlice[offset+j] = C.c2_point{
				x: C.int64_t(math.Round(pt.X * scale)),
				y: C.int64_t(math.Round(pt.Y * scale)),
			}
		}
		cPathSlice[i] = C.c2_path{
			points: &flatSlice[offset],
			len:    C.size_t(len(p)),
		}
		offset += len(p)
	}

	cleanup := func() {
		if flatPts != nil {
			C.free(unsafe.Pointer(flatPts))
		}
		C.free(unsafe.Pointer(cPathArr))
	}
	return C.c2_paths{paths: cPathArr, len: C.size_t(len(paths)), flat_points: flatPts}, cleanup
}

func fromCPaths(in C.c2_paths, scale float64) []Path {
	if in.paths == nil || in.len == 0 {
		return nil
	}
	cPathSlice := unsafe.Slice(in.paths, int(in.len))
	out := make([]Path, 0, len(cPathSlice))
	for _, cp := range cPathSlice {
		if cp.points == nil || cp.len == 0 {
			continue
		}
		cPtSlice := unsafe.Slice(cp.points, int(cp.len))
		p := make(Path, len(cPtSlice))
		for j, pt := range cPtSlice {
			p[j] = Point{
				X: float64(pt.x) / scale,
				Y: float64(pt.y) / scale,
			}
		}
		out = append(out, p)
	}
	return out
}
