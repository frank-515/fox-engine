package game

// The fox statue, built out of boxes and baked into three meshes.
//
// Three meshes rather than one because a mesh carries one material, and the
// statue is orange with a cream chest and dark legs. Baking each part into its
// colour's mesh keeps the object count at three, which is what the draw call
// count and the painter's sort care about.
//
// The frame: the origin is the pedestal top, +Y points down, +Z points away from
// the visitor. So the head is at negative y, the tail at negative z.

import (
	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// boxAt is a box of the given size, moved and turned into place. Baking the
// transform means the statue is one static mesh: no hierarchy, no per-part
// matrix every frame.
func boxAt(w, h, d float64, pos, rot gfx3d.Vec3) *gfx3d.Mesh {
	return gfx3d.Cube(1).Baked(gfx3d.TRS(pos, rot, gfx3d.V3(w, h, d)))
}

// foxStatue returns the coat, the cream parts and the dark parts, in that order.
//
// A sitting fox, facing the visitor. The proportions are exaggerated on purpose:
// at the distance the demo watches from, the statue is about a hundred pixels
// tall, and a realistic fox would be a smudge. The silhouette is what has to
// read — ears, muzzle, chest, and a tail curled round one side.
func foxStatue() [3]*gfx3d.Mesh {
	coat := &gfx3d.Mesh{}
	cream := &gfx3d.Mesh{}
	dark := &gfx3d.Mesh{}

	// Haunch and body: the back third is the widest, and the body narrows as it
	// comes up to the shoulders.
	coat.Append(boxAt(1.5, 1.0, 1.45, gfx3d.V3(0, 1.45, -0.18), gfx3d.V3(0, 0, 0)))
	coat.Append(boxAt(1.2, 1.5, 1.15, gfx3d.V3(0, 0.85, 0.1), gfx3d.V3(0, 0, 0)))

	// Head, set forward of the shoulders so the neck reads as a step, and the
	// muzzle in front of that.
	coat.Append(boxAt(1.02, 0.82, 0.92, gfx3d.V3(0, -0.22, 0.14), gfx3d.V3(0, 0, 0)))
	coat.Append(boxAt(0.42, 0.36, 0.62, gfx3d.V3(0, -0.1, 0.72), gfx3d.V3(0, 0, 0)))

	// Ears: tall and thin, tilted outwards. The tips are what a silhouette reads
	// first, so they are the tallest thing on the model.
	for _, x := range []float64{-0.36, 0.36} {
		tilt := 0.2
		if x < 0 {
			tilt = -0.2
		}
		coat.Append(boxAt(0.34, 0.78, 0.2, gfx3d.V3(x, -0.95, 0.04), gfx3d.V3(0, 0, tilt)))
	}

	// Tail: a thick mass curled round the left side of the base, the way a fox
	// wraps it when it sits.
	coat.Append(boxAt(0.6, 1.05, 0.62, gfx3d.V3(-0.88, 1.15, -0.45), gfx3d.V3(0.25, 0, -0.3)))
	coat.Append(boxAt(0.56, 1.0, 0.58, gfx3d.V3(-1.02, 1.95, -0.34), gfx3d.V3(0.1, 0, 0.2)))

	// Cream: chest, the underside of the muzzle, the tail tip, and the inside of
	// the ears.
	cream.Append(boxAt(0.82, 1.15, 0.2, gfx3d.V3(0, 0.95, 0.6), gfx3d.V3(0, 0, 0)))
	cream.Append(boxAt(0.36, 0.24, 0.2, gfx3d.V3(0, 0.02, 1.0), gfx3d.V3(0, 0, 0)))
	cream.Append(boxAt(0.46, 0.4, 0.5, gfx3d.V3(-1.04, 2.42, -0.28), gfx3d.V3(0, 0, 0.3)))
	for _, x := range []float64{-0.36, 0.36} {
		tilt := 0.2
		if x < 0 {
			tilt = -0.2
		}
		cream.Append(boxAt(0.16, 0.42, 0.1, gfx3d.V3(x, -0.9, 0.15), gfx3d.V3(0, 0, tilt)))
	}

	// Dark: nose, front legs, paws. The legs are what anchor the statue to the
	// pedestal, so they reach all the way down.
	dark.Append(boxAt(0.2, 0.16, 0.14, gfx3d.V3(0, -0.12, 1.06), gfx3d.V3(0, 0, 0)))
	for _, x := range []float64{-0.34, 0.34} {
		coat.Append(boxAt(0.3, 0.95, 0.32, gfx3d.V3(x, 1.6, 0.46), gfx3d.V3(0, 0, 0)))
		dark.Append(boxAt(0.34, 0.22, 0.46, gfx3d.V3(x, 2.15, 0.52), gfx3d.V3(0, 0, 0)))
	}

	return [3]*gfx3d.Mesh{coat, cream, dark}
}
