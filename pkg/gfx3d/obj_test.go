package gfx3d

import (
	"strings"
	"testing"
)

// A pyramid: four side triangles over a square base, the smallest file that
// still exercises shared vertices, a quad face and a negative index.
const pyramidOBJ = `
# a four-sided pyramid
o pyramid
v -1 0 -1
v  1 0 -1
v  1 0  1
v -1 0  1
v  0 -2 0
vt 0 0
vt 1 0
vt 1 1
vt 0 1
vn 0 -1 0
f 1/1/1 2/2/1 5/3/1
f 2/1/1 3/2/1 5/3/1
f 3/1/1 4/2/1 5/3/1
f 4/1/1 1/2/1 5/3/1
f -4 -3 -2 -1
`

func TestReadOBJBuildsPyramid(t *testing.T) {
	m, err := ReadOBJ(strings.NewReader(pyramidOBJ))
	if err != nil {
		t.Fatalf("ReadOBJ: %v", err)
	}
	// Four sides plus a quad base fanned into two triangles.
	if got := m.TriCount(); got != 6 {
		t.Fatalf("expected 6 triangles, got %d", got)
	}
	if len(m.Positions) == 0 || len(m.UVs) != len(m.Positions) {
		t.Fatalf("every vertex needs a texture coordinate: %d positions, %d uvs",
			len(m.Positions), len(m.UVs))
	}
	min, max := m.Bounds()
	if min.Y != -2 || max.Y != 0 {
		t.Fatalf("pyramid should span y -2..0, got %v..%v", min.Y, max.Y)
	}
}

func TestReadOBJFlipsV(t *testing.T) {
	m, err := ReadOBJ(strings.NewReader("v 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nf 1/1 2/1 3/1\n"))
	if err != nil {
		t.Fatalf("ReadOBJ: %v", err)
	}
	if m.UVs[0].Y != 1 {
		t.Fatalf("OBJ's v=0 is the bottom of the image, so the engine's v should be 1, got %v", m.UVs[0].Y)
	}
}

func TestReadOBJRejectsRangeAndEmpty(t *testing.T) {
	if _, err := ReadOBJ(strings.NewReader("v 0 0 0\nf 1 2 3\n")); err == nil {
		t.Fatal("an out-of-range index must be an error, not a silent skip")
	}
	if _, err := ReadOBJ(strings.NewReader("# nothing here\n")); err == nil {
		t.Fatal("a file without faces must be an error")
	}
	if _, err := ReadOBJ(strings.NewReader("v 0 0\n")); err == nil {
		t.Fatal("a vertex with two numbers must be an error")
	}
}

func TestReadOBJToleratesCommentsAndGroups(t *testing.T) {
	src := "g crate\nusemtl wood\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	m, err := ReadOBJ(strings.NewReader(src))
	if err != nil {
		t.Fatalf("ReadOBJ: %v", err)
	}
	if m.TriCount() != 1 {
		t.Fatalf("expected one triangle, got %d", m.TriCount())
	}
	// No vt at all is fine: a solid-colour prop needs none.
	if len(m.UVs) != 3 {
		t.Fatalf("uvs should stay aligned with positions, got %d", len(m.UVs))
	}
}
