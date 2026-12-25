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
