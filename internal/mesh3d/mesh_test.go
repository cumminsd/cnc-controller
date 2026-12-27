package mesh3d_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/mesh3d"
)

func TestParseASCIISTLAndBounds(t *testing.T) {
	stl := `solid box
  facet normal 0 0 1
    outer loop
      vertex 0 0 10
      vertex 20 0 10
      vertex 20 15 10
    endloop
  endfacet
  facet normal 0 0 1
    outer loop
      vertex 0 0 10
      vertex 20 15 10
      vertex 0 15 10
    endloop
  endfacet
endsolid box`
	m, err := mesh3d.ParseSTL(strings.NewReader(stl))
	if err != nil {
		t.Fatalf("ParseSTL ASCII error: %v", err)
	}
	if len(m.Triangles) != 2 {
		t.Fatalf("got %d triangles, want 2", len(m.Triangles))
	}
	if m.Min.X != 0 || m.Max.X != 20 || m.Min.Y != 0 || m.Max.Y != 15 || m.Max.Z != 10 {
		t.Fatalf("unexpected bounds: min=%+v max=%+v", m.Min, m.Max)
	}
}

func TestParseBinarySTL(t *testing.T) {
	var buf bytes.Buffer
	header := make([]byte, 80)
	copy(header, "binary stl test")
	buf.Write(header)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(1))
	// normal (0,0,1)
	_ = binary.Write(&buf, binary.LittleEndian, [3]float32{0, 0, 1})
	// v0, v1, v2
	_ = binary.Write(&buf, binary.LittleEndian, [3]float32{0, 0, 5})
	_ = binary.Write(&buf, binary.LittleEndian, [3]float32{10, 0, 5})
	_ = binary.Write(&buf, binary.LittleEndian, [3]float32{0, 10, 5})
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))

	m, err := mesh3d.ParseSTL(&buf)
	if err != nil {
		t.Fatalf("ParseSTL binary error: %v", err)
	}
	if len(m.Triangles) != 1 {
		t.Fatalf("got %d triangles, want 1", len(m.Triangles))
	}
	if math.Abs(m.Max.Z-5.0) > 1e-5 {
		t.Fatalf("got Max.Z=%.5f, want 5.0", m.Max.Z)
	}
}

func TestParseOBJWithQuadFan(t *testing.T) {
	obj := `
v 0 0 0
v 10 0 0
v 10 10 2
v 0 10 2
f 1 2 3 4
`
	m, err := mesh3d.ParseOBJ(strings.NewReader(obj))
	if err != nil {
		t.Fatalf("ParseOBJ error: %v", err)
	}
	if len(m.Triangles) != 2 {
		t.Fatalf("quad should triangulate into 2 triangles, got %d", len(m.Triangles))
	}
	if math.Abs(m.Max.Z-2.0) > 1e-6 {
		t.Fatalf("got Max.Z=%.4f, want 2.0", m.Max.Z)
	}
}

func TestKDTreeQueryBounds(t *testing.T) {
	obj := `
v 0 0 1
v 5 0 1
v 0 5 1
v 50 50 8
v 55 50 8
v 50 55 8
f 1 2 3
f 4 5 6
`
	m, err := mesh3d.ParseOBJ(strings.NewReader(obj))
	if err != nil {
		t.Fatal(err)
	}
	tree := m.BuildKDTree()
	hits := tree.QueryXY(0, 0, 6, 6)
	if len(hits) != 1 || hits[0] != 0 {
		t.Fatalf("QueryXY(0..6) = %v, want [0]", hits)
	}
	hits2 := tree.QueryXY(48, 48, 56, 56)
	if len(hits2) != 1 || hits2[0] != 1 {
		t.Fatalf("QueryXY(48..56) = %v, want [1]", hits2)
	}
}

func TestNormalizeToWorkOriginAndTransformed(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("v 10 20 5\nv 20 20 5\nv 10 30 15\nf 1 2 3\n")
	m, err := mesh3d.ParseOBJ(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	m.NormalizeToWorkOrigin(2.0)
	if math.Abs(m.Min.X) > 1e-6 || math.Abs(m.Min.Y) > 1e-6 || math.Abs(m.Max.Z) > 1e-6 {
		t.Fatalf("NormalizeToWorkOrigin bounds = %+v..%+v, want minXY=0 maxZ=0", m.Min, m.Max)
	}
	if math.Abs(m.Max.X-20.0) > 1e-6 {
		t.Fatalf("expected scaled width 20, got %.3f", m.Max.X)
	}

	tr := m.Transformed(1.0, 90, true, false, true, 5, 6)
	if math.Abs(tr.Min.X-5.0) > 1e-4 || math.Abs(tr.Min.Y-6.0) > 1e-4 {
		t.Fatalf("Transformed AlignOrigin+Translate bounds = %+v..%+v", tr.Min, tr.Max)
	}
}

func TestKDTreeMultiLevelMatchesBruteForce(t *testing.T) {
	var tris []mesh3d.Triangle
	for i := 0; i < 64; i++ {
		x := float64(i%8) * 10
		y := float64(i/8) * 10
		z := float64(i%5) - 5
		v0 := mesh3d.Vec3{X: x, Y: y, Z: z}
		v1 := mesh3d.Vec3{X: x + 4, Y: y, Z: z}
		v2 := mesh3d.Vec3{X: x, Y: y + 4, Z: z}
		tris = append(tris, mesh3d.Triangle{
			V0: v0, V1: v1, V2: v2,
			MinX: x, MaxX: x + 4, MinY: y, MaxY: y + 4, MinZ: z, MaxZ: z,
		})
	}
	m := &mesh3d.Mesh{Triangles: tris}
	m.RecomputeBounds()
	tree := m.BuildKDTree()

	hits := tree.QueryXYInto(12, 12, 35, 35, math.Inf(-1), nil)
	want := 0
	for _, tri := range tris {
		if tri.MaxX >= 12 && tri.MinX <= 35 && tri.MaxY >= 12 && tri.MinY <= 35 {
			want++
		}
	}
	if len(hits) != want {
		t.Fatalf("KDTree hits = %d, brute-force want %d", len(hits), want)
	}
}

func BenchmarkBuildKDTree(b *testing.B) {
	var tris []mesh3d.Triangle
	for i := 0; i < 10000; i++ {
		x := float64(i%100) * 2
		y := float64(i/100) * 2
		tris = append(tris, mesh3d.Triangle{
			V0: mesh3d.Vec3{X: x, Y: y, Z: 0},
			V1: mesh3d.Vec3{X: x + 1, Y: y, Z: 0},
			V2: mesh3d.Vec3{X: x, Y: y + 1, Z: 0},
			MinX: x, MaxX: x + 1, MinY: y, MaxY: y + 1,
		})
	}
	m := &mesh3d.Mesh{Triangles: tris}
	m.RecomputeBounds()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.BuildKDTree()
	}
}
