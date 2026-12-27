package mesh3d

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Vec3 is a 3D point or vector in millimeters.
type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(s float64) Vec3 { return Vec3{a.X * s, a.Y * s, a.Z * s} }
func (a Vec3) Dot(b Vec3) float64   { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{
		a.Y*b.Z - a.Z*b.Y,
		a.Z*b.X - a.X*b.Z,
		a.X*b.Y - a.Y*b.X,
	}
}
func (a Vec3) Len() float64 { return math.Sqrt(a.Dot(a)) }

// Triangle stores three vertices, normal, and precomputed AABB.
type Triangle struct {
	V0, V1, V2 Vec3
	Normal     Vec3
	MinX, MaxX float64
	MinY, MaxY float64
	MinZ, MaxZ float64
}

func makeTriangle(v0, v1, v2 Vec3) Triangle {
	n := v1.Sub(v0).Cross(v2.Sub(v0))
	if l := n.Len(); l > 1e-12 {
		n = n.Scale(1.0 / l)
	}
	return Triangle{
		V0: v0, V1: v1, V2: v2, Normal: n,
		MinX: math.Min(v0.X, math.Min(v1.X, v2.X)),
		MaxX: math.Max(v0.X, math.Max(v1.X, v2.X)),
		MinY: math.Min(v0.Y, math.Min(v1.Y, v2.Y)),
		MaxY: math.Max(v0.Y, math.Max(v1.Y, v2.Y)),
		MinZ: math.Min(v0.Z, math.Min(v1.Z, v2.Z)),
		MaxZ: math.Max(v0.Z, math.Max(v1.Z, v2.Z)),
	}
}

// Mesh holds an indexed-free triangle soup and overall bounding box.
type Mesh struct {
	Triangles []Triangle `json:"triangles"`
	Min       Vec3       `json:"min"`
	Max       Vec3       `json:"max"`
}

func (m *Mesh) RecomputeBounds() {
	if len(m.Triangles) == 0 {
		m.Min = Vec3{}
		m.Max = Vec3{}
		return
	}
	m.Min = Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	m.Max = Vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range m.Triangles {
		t := &m.Triangles[i]
		*t = makeTriangle(t.V0, t.V1, t.V2)
		if t.MinX < m.Min.X {
			m.Min.X = t.MinX
		}
		if t.MinY < m.Min.Y {
			m.Min.Y = t.MinY
		}
		if t.MinZ < m.Min.Z {
			m.Min.Z = t.MinZ
		}
		if t.MaxX > m.Max.X {
			m.Max.X = t.MaxX
		}
		if t.MaxY > m.Max.Y {
			m.Max.Y = t.MaxY
		}
		if t.MaxZ > m.Max.Z {
			m.Max.Z = t.MaxZ
		}
	}
}

// NormalizeToWorkOrigin scales uniformly (if scale != 0 && scale != 1) and translates
// the mesh so Min.X = 0, Min.Y = 0, and Max.Z = 0 (top of stock at Z=0).
func (m *Mesh) NormalizeToWorkOrigin(scale float64) {
	if scale > 0 && math.Abs(scale-1.0) > 1e-9 {
		for i := range m.Triangles {
			m.Triangles[i].V0 = m.Triangles[i].V0.Scale(scale)
			m.Triangles[i].V1 = m.Triangles[i].V1.Scale(scale)
			m.Triangles[i].V2 = m.Triangles[i].V2.Scale(scale)
		}
	}
	m.RecomputeBounds()
	shift := Vec3{-m.Min.X, -m.Min.Y, -m.Max.Z}
	for i := range m.Triangles {
		m.Triangles[i].V0 = m.Triangles[i].V0.Add(shift)
		m.Triangles[i].V1 = m.Triangles[i].V1.Add(shift)
		m.Triangles[i].V2 = m.Triangles[i].V2.Add(shift)
	}
	m.RecomputeBounds()
}

// Transformed returns a copy of m with SRT 2D transforms applied (Scale -> Mirror -> CW Rotate -> Align -> Translate).
func (m *Mesh) Transformed(scale, rotateDegCW float64, mirrorX, mirrorY, alignOrigin bool, tx, ty float64) *Mesh {
	if scale <= 0 {
		scale = 1
	}
	rad := -rotateDegCW * math.Pi / 180.0
	cosA, sinA := math.Cos(rad), math.Sin(rad)

	sMinX, sMaxX := m.Min.X*scale, m.Max.X*scale
	sMinY, sMaxY := m.Min.Y*scale, m.Max.Y*scale
	cx, cy := (sMinX+sMaxX)*0.5, (sMinY+sMaxY)*0.5

	xformPt := func(v Vec3) Vec3 {
		x, y, z := v.X*scale, v.Y*scale, v.Z*scale
		if mirrorX {
			x = (sMinX + sMaxX) - x
		}
		if mirrorY {
			y = (sMinY + sMaxY) - y
		}
		dx, dy := x-cx, y-cy
		return Vec3{X: cx + dx*cosA - dy*sinA, Y: cy + dx*sinA + dy*cosA, Z: z}
	}

	tris := make([]Triangle, len(m.Triangles))
	for i, t := range m.Triangles {
		tris[i] = makeTriangle(xformPt(t.V0), xformPt(t.V1), xformPt(t.V2))
	}
	out := &Mesh{Triangles: tris}
	out.RecomputeBounds()

	shiftX, shiftY := tx, ty
	if alignOrigin {
		shiftX -= out.Min.X
		shiftY -= out.Min.Y
	}
	if shiftX != 0 || shiftY != 0 {
		for i := range out.Triangles {
			out.Triangles[i].V0.X += shiftX
			out.Triangles[i].V0.Y += shiftY
			out.Triangles[i].V1.X += shiftX
			out.Triangles[i].V1.Y += shiftY
			out.Triangles[i].V2.X += shiftX
			out.Triangles[i].V2.Y += shiftY
		}
		out.RecomputeBounds()
	}
	return out
}

// ParseSTL reads either a binary or ASCII STL stream.
func ParseSTL(r io.Reader) (*Mesh, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(raw) < 15 {
		return nil, fmt.Errorf("STL data too short")
	}

	// Binary STL has 80-byte header + uint32 triangle count + 50 bytes per triangle.
	if len(raw) >= 84 {
		triCount := binary.LittleEndian.Uint32(raw[80:84])
		expectedLen := 84 + uint64(triCount)*50
		if uint64(len(raw)) == expectedLen && triCount > 0 {
			return parseBinarySTL(raw, triCount)
		}
	}

	trimmed := bytes.TrimSpace(raw)
	if bytes.HasPrefix(trimmed, []byte("solid")) {
		if m, err := parseASCIISTL(bytes.NewReader(raw)); err == nil && len(m.Triangles) > 0 {
			return m, nil
		}
	}

	if len(raw) >= 84 {
		triCount := binary.LittleEndian.Uint32(raw[80:84])
		if uint64(len(raw)) >= 84+uint64(triCount)*50 && triCount > 0 {
			return parseBinarySTL(raw, triCount)
		}
	}
	return nil, fmt.Errorf("unrecognized or empty STL file")
}

func parseBinarySTL(raw []byte, triCount uint32) (*Mesh, error) {
	tris := make([]Triangle, 0, triCount)
	offset := 84
	for i := uint32(0); i < triCount; i++ {
		if offset+50 > len(raw) {
			break
		}
		// Skip stored normal (bytes 0..12), read 3 vertices (36 bytes), skip attribute (2 bytes).
		readVec := func(pos int) Vec3 {
			x := math.Float32frombits(binary.LittleEndian.Uint32(raw[pos : pos+4]))
			y := math.Float32frombits(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
			z := math.Float32frombits(binary.LittleEndian.Uint32(raw[pos+8 : pos+12]))
			return Vec3{float64(x), float64(y), float64(z)}
		}
		v0 := readVec(offset + 12)
		v1 := readVec(offset + 24)
		v2 := readVec(offset + 36)
		tris = append(tris, makeTriangle(v0, v1, v2))
		offset += 50
	}
	m := &Mesh{Triangles: tris}
	m.RecomputeBounds()
	return m, nil
}

func nextToken(s string, pos int) (tok string, nextPos int) {
	n := len(s)
	for pos < n && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\r') {
		pos++
	}
	if pos >= n {
		return "", n
	}
	start := pos
	for pos < n && s[pos] != ' ' && s[pos] != '\t' && s[pos] != '\r' {
		pos++
	}
	return s[start:pos], pos
}

func parseASCIISTL(r io.Reader) (*Mesh, error) {
	var tris []Triangle
	var verts [3]Vec3
	vIdx := 0

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "vertex ") || strings.HasPrefix(line, "vertex\t") {
			pos := len("vertex")
			t1, pos := nextToken(line, pos)
			t2, pos := nextToken(line, pos)
			t3, _ := nextToken(line, pos)
			if t1 == "" || t2 == "" || t3 == "" {
				continue
			}
			x, err1 := strconv.ParseFloat(t1, 64)
			y, err2 := strconv.ParseFloat(t2, 64)
			z, err3 := strconv.ParseFloat(t3, 64)
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, fmt.Errorf("invalid ASCII STL vertex %q", line)
			}
			verts[vIdx] = Vec3{x, y, z}
			vIdx++
			if vIdx == 3 {
				tris = append(tris, makeTriangle(verts[0], verts[1], verts[2]))
				vIdx = 0
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	m := &Mesh{Triangles: tris}
	m.RecomputeBounds()
	return m, nil
}

// ParseOBJ reads a Wavefront OBJ mesh and triangulates polygon faces.
func ParseOBJ(r io.Reader) (*Mesh, error) {
	var vertices []Vec3
	var tris []Triangle
	var faceIdx []int

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		head, pos := nextToken(line, 0)
		switch head {
		case "v":
			t1, p := nextToken(line, pos)
			t2, p := nextToken(line, p)
			t3, _ := nextToken(line, p)
			if t1 == "" || t2 == "" || t3 == "" {
				continue
			}
			x, err1 := strconv.ParseFloat(t1, 64)
			y, err2 := strconv.ParseFloat(t2, 64)
			z, err3 := strconv.ParseFloat(t3, 64)
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, fmt.Errorf("invalid OBJ vertex %q", line)
			}
			vertices = append(vertices, Vec3{x, y, z})
		case "f":
			faceIdx = faceIdx[:0]
			for {
				var tok string
				tok, pos = nextToken(line, pos)
				if tok == "" {
					break
				}
				if slash := strings.IndexByte(tok, '/'); slash >= 0 {
					tok = tok[:slash]
				}
				idx, err := strconv.Atoi(tok)
				if err != nil {
					return nil, fmt.Errorf("invalid OBJ face index %q", tok)
				}
				if idx < 0 {
					idx = len(vertices) + idx
				} else {
					idx = idx - 1
				}
				if idx < 0 || idx >= len(vertices) {
					return nil, fmt.Errorf("OBJ vertex index %d out of range", idx)
				}
				faceIdx = append(faceIdx, idx)
			}
			if len(faceIdx) < 3 {
				continue
			}
			for i := 1; i+1 < len(faceIdx); i++ {
				tris = append(tris, makeTriangle(vertices[faceIdx[0]], vertices[faceIdx[i]], vertices[faceIdx[i+1]]))
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(tris) == 0 {
		return nil, fmt.Errorf("OBJ file contains no faces")
	}
	m := &Mesh{Triangles: tris}
	m.RecomputeBounds()
	return m, nil
}

// KDTree provides fast 2D XY bounding-box queries over mesh triangles.
type KDTree struct {
	mesh *Mesh
	root *kdNode
}

type kdNode struct {
	minX, maxX float64
	minY, maxY float64
	maxZ       float64
	indices    []int
	left       *kdNode
	right      *kdNode
}

// BuildKDTree constructs an XY spatial index for fast DropCutter / Waterline queries.
func (m *Mesh) BuildKDTree() *KDTree {
	idx := make([]int, len(m.Triangles))
	for i := range idx {
		idx[i] = i
	}
	return &KDTree{
		mesh: m,
		root: buildKDNode(m.Triangles, idx, 0),
	}
}

func buildKDNode(tris []Triangle, idx []int, depth int) *kdNode {
	if len(idx) == 0 {
		return nil
	}
	n := &kdNode{
		minX: math.Inf(1), maxX: math.Inf(-1),
		minY: math.Inf(1), maxY: math.Inf(-1),
		maxZ: math.Inf(-1),
	}
	for _, i := range idx {
		t := &tris[i]
		if t.MinX < n.minX {
			n.minX = t.MinX
		}
		if t.MaxX > n.maxX {
			n.maxX = t.MaxX
		}
		if t.MinY < n.minY {
			n.minY = t.MinY
		}
		if t.MaxY > n.maxY {
			n.maxY = t.MaxY
		}
		if t.MaxZ > n.maxZ {
			n.maxZ = t.MaxZ
		}
	}
	if len(idx) <= 12 || depth >= 20 {
		n.indices = idx
		return n
	}

	axisX := depth%2 == 0
	sort.Slice(idx, func(a, b int) bool {
		ta, tb := &tris[idx[a]], &tris[idx[b]]
		if axisX {
			return (ta.MinX + ta.MaxX) < (tb.MinX + tb.MaxX)
		}
		return (ta.MinY + ta.MaxY) < (tb.MinY + tb.MaxY)
	})
	mid := len(idx) / 2
	n.left = buildKDNode(tris, idx[:mid], depth+1)
	n.right = buildKDNode(tris, idx[mid:], depth+1)
	return n
}

// Triangle returns the triangle at index idx.
func (k *KDTree) Triangle(idx int) Triangle {
	return k.mesh.Triangles[idx]
}

// QueryXY returns indices of all triangles whose XY AABB overlaps [minX..maxX] x [minY..maxY].
func (k *KDTree) QueryXY(minX, minY, maxX, maxY float64) []int {
	return k.QueryXYInto(minX, minY, maxX, maxY, math.Inf(-1), nil)
}

// QueryXYInto appends indices of triangles overlapping [minX..maxX] x [minY..maxY] with MaxZ > minZFloor into dst.
func (k *KDTree) QueryXYInto(minX, minY, maxX, maxY, minZFloor float64, dst []int) []int {
	dst = dst[:0]
	if k == nil || k.root == nil {
		return dst
	}
	queryKDNode(k.mesh.Triangles, k.root, minX, minY, maxX, maxY, minZFloor, &dst)
	return dst
}

func queryKDNode(tris []Triangle, n *kdNode, minX, minY, maxX, maxY, minZFloor float64, out *[]int) {
	if n == nil || n.maxZ <= minZFloor || n.maxX < minX || n.minX > maxX || n.maxY < minY || n.minY > maxY {
		return
	}
	if n.indices != nil {
		for _, idx := range n.indices {
			t := &tris[idx]
			if t.MaxZ > minZFloor && t.MaxX >= minX && t.MinX <= maxX && t.MaxY >= minY && t.MinY <= maxY {
				*out = append(*out, idx)
			}
		}
		return
	}
	queryKDNode(tris, n.left, minX, minY, maxX, maxY, minZFloor, out)
	queryKDNode(tris, n.right, minX, minY, maxX, maxY, minZFloor, out)
}
