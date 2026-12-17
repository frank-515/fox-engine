package game

// The hall itself: a corridor that bends gently left and right, built in
// twelve-metre chunks and recycled as the camera flies. One chunk carries
// floor, ceiling, both walls, a brass skirting and cornice, the ceiling light
// strip and two pilasters per side — enough architecture that the eye reads
// depth and speed even when the corridor is empty of glass.

import (
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

const (
	chunkLen  = 12.0
	chunkSegs = 4
)

// pathX is the corridor centreline's lateral offset at z, in metres.
func pathX(z float64) float64 {
	return math.Sin(z*0.042+1.3)*1.05 + math.Sin(z*0.0131+0.4)*0.65
}

// pathDX is d(pathX)/dz, the corridor's slope, which the camera uses as yaw.
func pathDX(z float64) float64 {
	return math.Cos(z*0.042+1.3)*1.05*0.042 + math.Cos(z*0.0131+0.4)*0.65*0.0131
}

type chunk struct {
	idx  int
	objs []*gfx3d.Object
}

func buildChunk(idx int, arts *artSet, style int) *chunk {
	z0 := float64(idx) * chunkLen
	z1 := z0 + chunkLen
	m := &arts.mats[styleOf(style)]
	c := &chunk{idx: idx}
	add := func(name string, mesh *gfx3d.Mesh, mat gfx3d.Material) {
		c.objs = append(c.objs, &gfx3d.Object{Name: name, Mesh: mesh, Mat: mat})
	}
	add("chunk.floor", floorMesh(z0, z1, chunkSegs), m.floor)
	add("chunk.ceil", ceilMesh(z0, z1, chunkSegs), m.ceil)
	add("chunk.wallL", wallMesh(z0, z1, -1, 0, ceilY, 0, chunkSegs), m.wall)
	add("chunk.wallR", wallMesh(z0, z1, 1, 0, ceilY, 0, chunkSegs), m.wall)
	// Skirting and cornice: two ribbons, slightly proud of the wall, in the
	// trim marble. They frame the wall the way a picture rail frames plaster.
	add("chunk.skirtL", wallMesh(z0, z1, -1, 0, -0.34, 0.05, chunkSegs), m.trim)
	add("chunk.skirtR", wallMesh(z0, z1, 1, 0, -0.34, 0.05, chunkSegs), m.trim)
	add("chunk.crownL", wallMesh(z0, z1, -1, ceilY+0.26, ceilY, 0.06, chunkSegs), m.trim)
	add("chunk.crownR", wallMesh(z0, z1, 1, ceilY+0.26, ceilY, 0.06, chunkSegs), m.trim)
	// The light strip floats a hair under the ceiling so it never z-fights,
	// and lays a soft pool of the same light down the middle of the floor.
	add("chunk.strip", stripMesh(z0, z1, 0.42, ceilY+0.025, chunkSegs), m.strip)
	add("chunk.floorGlow", stripMesh(z0, z1, 0.82, 0.012, chunkSegs), m.floorGlow)
	// Brass floor inlays either side of the runner: two lines that converge
	// into the vanishing point and give the floor a drawn edge.
	add("chunk.inlayL", floorStripMesh(z0, z1, -(halfW-0.62), 0.14, chunkSegs), m.inlay)
	add("chunk.inlayR", floorStripMesh(z0, z1, halfW-0.62, 0.14, chunkSegs), m.inlay)
	// A picture rail along each wall at nine-tenths eye height: the wall reads
	// as panelled plaster rather than one flat slab.
	add("chunk.railL", wallMesh(z0, z1, -1, -1.34, -1.42, 0.035, chunkSegs), m.trim)
	add("chunk.railR", wallMesh(z0, z1, 1, -1.34, -1.42, 0.035, chunkSegs), m.trim)
	// Ceiling ribs (cross beams) over the pilasters every six metres: strong
	// horizontal bars that tick past and sell the speed.
	for _, pz := range []float64{z0 + 3, z0 + 9} {
		c.objs = append(c.objs, &gfx3d.Object{
			Name: "chunk.beam",
			Mesh: gfx3d.Box(2*halfW+0.1, 0.16, 0.34),
			Mat:  m.trim,
			Pos:  gfx3d.V3(pathX(pz), ceilY+0.08, pz),
		})
	}

	// Pilasters every six metres, three wide on the inside face, each carrying
	// a warm sconce on its inner face so the walls have rhythm even where the
	// glass is thin.
	for _, pz := range []float64{z0 + 3, z0 + 9} {
		cx := pathX(pz)
		for _, side := range []float64{-1, 1} {
			o := &gfx3d.Object{
				Name: "chunk.pilaster",
				Mesh: gfx3d.Box(0.22, 2.91, 0.5),
				Mat:  m.trim,
				Pos:  gfx3d.V3(cx+side*(halfW-0.10), -0.34-(2.91)/2-0.02+0.02, pz),
			}
			// Sits on the skirting: spans y=-0.34 .. ceilY (height 2.91).
			o.Pos.Y = (-0.34 + ceilY) / 2
			c.objs = append(c.objs, o)

			lamp := &gfx3d.Object{
				Name: "chunk.sconce", Billboard: true, Mat: m.lamp,
				Pos:   gfx3d.V3(cx+side*(halfW-0.32), -1.62, pz),
				Scale: gfx3d.V3(0.55, 0.55, 0),
			}
			c.objs = append(c.objs, lamp)
			// A soft additive halo around the bulb: the wall catches the light.
			c.objs = append(c.objs, &gfx3d.Object{
				Name: "chunk.halo", Billboard: true, Mat: m.portal,
				Pos:   gfx3d.V3(cx+side*(halfW-0.30), -1.62, pz),
				Scale: gfx3d.V3(1.5, 1.5, 0),
			})
		}
	}
	// Pendants on the centreline, one at each end of the chunk and one at the
	// midpoint: bright beads that space out the perspective as they fly past.
	for _, pz := range []float64{z0 + 0.4, z0 + 6.0, z0 + 11.6} {
		c.objs = append(c.objs, &gfx3d.Object{
			Name: "chunk.pendant", Billboard: true, Mat: m.lamp,
			Pos:   gfx3d.V3(pathX(pz), ceilY+0.52, pz),
			Scale: gfx3d.V3(0.92, 0.92, 0),
		})
	}
	return c
}
