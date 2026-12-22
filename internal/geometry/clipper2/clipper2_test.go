package clipper2_test

import (
	"math"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
)

func square(x, y, size float64) clipper2.Path {
	return clipper2.Path{
		{X: x, Y: y},
		{X: x + size, Y: y},
		{X: x + size, Y: y + size},
		{X: x, Y: y + size},
	}
}

func signedPathArea(p clipper2.Path) float64 {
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

func totalArea(paths []clipper2.Path) float64 {
	var total float64
	for _, p := range paths {
		total += signedPathArea(p)
	}
	return math.Abs(total)
}

func TestBooleanOp(t *testing.T) {
	tests := []struct {
		name     string
		op       clipper2.ClipType
		subjects []clipper2.Path
		clips    []clipper2.Path
		wantArea float64
		wantErr  bool
	}{
		{
			name:     "union two overlapping squares",
			op:       clipper2.ClipUnion,
			subjects: []clipper2.Path{square(0, 0, 10)},
			clips:    []clipper2.Path{square(5, 0, 10)},
			wantArea: 150, // 100 + 100 - 50
		},
		{
			name:     "difference creates pocket/notch",
			op:       clipper2.ClipDifference,
			subjects: []clipper2.Path{square(0, 0, 10)},
			clips:    []clipper2.Path{square(2, 2, 4)},
			wantArea: 84, // 100 - 16
		},
		{
			name:     "intersection of disjoint squares is empty",
			op:       clipper2.ClipIntersection,
			subjects: []clipper2.Path{square(0, 0, 10)},
			clips:    []clipper2.Path{square(20, 20, 10)},
			wantArea: 0,
		},
		{
			name:     "xor of identical squares cancels out",
			op:       clipper2.ClipXor,
			subjects: []clipper2.Path{square(0, 0, 10)},
			clips:    []clipper2.Path{square(0, 0, 10)},
			wantArea: 0,
		},
		{
			name:     "empty subjects returns empty",
			op:       clipper2.ClipUnion,
			subjects: nil,
			clips:    []clipper2.Path{square(0, 0, 10)},
			wantArea: 100,
		},
		{
			name:     "degenerate collinear path returns zero area without panic",
			op:       clipper2.ClipUnion,
			subjects: []clipper2.Path{{{X: 0, Y: 0}, {X: 5, Y: 0}, {X: 10, Y: 0}}},
			clips:    nil,
			wantArea: 0,
		},
		{
			name:     "NaN coordinate fails fast",
			op:       clipper2.ClipUnion,
			subjects: []clipper2.Path{{{X: math.NaN(), Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}}},
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := clipper2.BooleanOp(tc.op, clipper2.FillNonZero, tc.subjects, tc.clips, 1000)
			if (err != nil) != tc.wantErr {
				t.Fatalf("BooleanOp() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			gotArea := totalArea(res)
			if math.Abs(gotArea-tc.wantArea) > 1e-2 {
				t.Fatalf("BooleanOp() area = %v, want %v (paths=%v)", gotArea, tc.wantArea, res)
			}
		})
	}
}

func TestOffsetPaths(t *testing.T) {
	tests := []struct {
		name     string
		paths    []clipper2.Path
		delta    float64
		join     clipper2.JoinType
		end      clipper2.EndType
		wantArea float64
		wantLen  int // -1 means don't check exact len
		wantErr  bool
	}{
		{
			name:     "outward miter offset expands 10x10 by 2mm on each side -> 14x14",
			paths:    []clipper2.Path{square(0, 0, 10)},
			delta:    2.0,
			join:     clipper2.JoinMiter,
			end:      clipper2.EndPolygon,
			wantArea: 196.0,
			wantLen:  1,
		},
		{
			name:     "inward offset shrinks 10x10 by 2mm on each side -> 6x6",
			paths:    []clipper2.Path{square(0, 0, 10)},
			delta:    -2.0,
			join:     clipper2.JoinMiter,
			end:      clipper2.EndPolygon,
			wantArea: 36.0,
			wantLen:  1,
		},
		{
			name:     "inward offset larger than half-width collapses completely",
			paths:    []clipper2.Path{square(0, 0, 10)},
			delta:    -6.0,
			join:     clipper2.JoinRound,
			end:      clipper2.EndPolygon,
			wantArea: 0,
			wantLen:  0,
		},
		{
			name:     "open line offset with round end creates capsule",
			paths:    []clipper2.Path{{{X: 0, Y: 0}, {X: 10, Y: 0}}},
			delta:    1.0,
			join:     clipper2.JoinRound,
			end:      clipper2.EndRound,
			wantArea: 20.0 + math.Pi*1.0*1.0,
			wantLen:  1,
		},
		{
			name:    "Inf delta fails fast",
			paths:   []clipper2.Path{square(0, 0, 10)},
			delta:   math.Inf(1),
			join:    clipper2.JoinRound,
			end:     clipper2.EndPolygon,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := clipper2.OffsetPaths(tc.paths, tc.delta, tc.join, tc.end, 2.0, 1000)
			if (err != nil) != tc.wantErr {
				t.Fatalf("OffsetPaths() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if tc.wantLen >= 0 && len(res) != tc.wantLen {
				t.Fatalf("OffsetPaths() len = %d, want %d", len(res), tc.wantLen)
			}
			gotArea := totalArea(res)
			if math.Abs(gotArea-tc.wantArea) > 0.25 {
				t.Fatalf("OffsetPaths() area = %v, want %v", gotArea, tc.wantArea)
			}
		})
	}
}

func FuzzOffsetPaths(f *testing.F) {
	f.Add(0.0, 0.0, 10.0, 10.0, 1.5)
	f.Add(-5.0, -5.0, 20.0, 15.0, -2.0)

	f.Fuzz(func(t *testing.T, x, y, w, h, delta float64) {
		if math.IsNaN(x) || math.IsInf(x, 0) ||
			math.IsNaN(y) || math.IsInf(y, 0) ||
			math.IsNaN(w) || math.IsInf(w, 0) ||
			math.IsNaN(h) || math.IsInf(h, 0) ||
			math.IsNaN(delta) || math.IsInf(delta, 0) {
			return
		}
		// Keep coordinates within safe int64*scale range for 1000 scale.
		if math.Abs(x) > 1e6 || math.Abs(y) > 1e6 || math.Abs(w) > 1e6 || math.Abs(h) > 1e6 || math.Abs(delta) > 1e4 {
			return
		}
		paths := []clipper2.Path{
			{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}},
		}
		res, err := clipper2.OffsetPaths(paths, delta, clipper2.JoinRound, clipper2.EndPolygon, 2.0, 1000)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, p := range res {
			for _, pt := range p {
				if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
					t.Fatalf("invalid output coordinate: %+v", pt)
				}
			}
		}
	})
}
