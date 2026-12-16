package game

// The fox statue.
//
// It is built from tapers rather than boxes: a box is fine for a crate, but a
// statue is read entirely by its silhouette, and boxes give a stepped outline
// that says "programmer art" from the other side of the room. Every part below
// is a frustum — wider at one end than the other — which is enough for a chest,
// a muzzle, a pair of ears, a leg and a tail, and costs one quad per face.
//
// The frame: the origin is between the front paws, on the plinth. +Y points
// down, so "up" is negative y, and +Z points at the visitor. The statue faces
// the visitor, so the muzzle and the chest are on the +Z side and the haunch is
// on the -Z side.
//
// Three meshes, not one, because a mesh carries one material and the fox has an
// orange coat, a cream chest and dark eyes. Three meshes is also the object
// count the painter's sort sees, so keeping it at three is deliberate.

import (
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// taper bakes one frustum into place. Taper grows upwards on its own (towards
// -Y), so a part is placed by the y of its base and parts stack by subtracting
// the height of the one below.
func taper(bw, bd, tw, td, h float64, pos, rot gfx3d.Vec3) *gfx3d.Mesh {
	return gfx3d.Taper(bw, bd, tw, td, h).Baked(gfx3d.TRS(pos, rot, gfx3d.V3(1, 1, 1)))
}

// lying returns a taper that points along +Z instead of up, then yawed about Y:
// this is how the tail is laid on the ground beside the paws.
func lying(yaw, bw, bd, tw, td, length float64, pos gfx3d.Vec3) *gfx3d.Mesh {
	m := gfx3d.Taper(bw, bd, tw, td, length)
	// -90° about X turns "up" into "away from the visitor"; the second bake yaws
	// that direction, so the segment lies flat and points where it is told.
	m = m.Baked(gfx3d.TRS(gfx3d.V3(0, 0, 0), gfx3d.V3(-math.Pi/2, 0, 0), gfx3d.V3(1, 1, 1)))
	return m.Baked(gfx3d.TRS(pos, gfx3d.V3(0, yaw, 0), gfx3d.V3(1, 1, 1)))
}

// foxStatue returns the coat, the cream parts and the dark parts, in that order.
//
// A sitting fox about 2.7 units tall on a 3-wide plinth. At the distance the hall
// watches from that is roughly 150 pixels, so what has to read is: a wide haunch
// behind, a narrow upright chest, a head wider at the cheeks than at the crown, a
// long muzzle, two tall ears with a notch between them, and a tail lying round
// the paws. Everything else is detail the resolution cannot show.
func foxStatue() [3]*gfx3d.Mesh {
	coat := &gfx3d.Mesh{}
	cream := &gfx3d.Mesh{}
	dark := &gfx3d.Mesh{}

	// The haunch: the widest part, sitting on the plinth at the back. A sitting
	// fox is a wedge — wide at the hips, thin at the shoulders — so this is the
	// part that carries the weight and everything above it is narrower.
	coat.Append(taper(1.5, 1.42, 1.24, 1.2, 1.24,
		gfx3d.V3(0, 0, -0.3), gfx3d.V3(0, 0, 0)))
	// The chest: the upright column in front of the haunch, from the plinth to
	// the shoulders.
	coat.Append(taper(0.9, 0.86, 0.6, 0.58, 1.6,
		gfx3d.V3(0, 0, 0.2), gfx3d.V3(0.05, 0, 0)))
	// A short neck. Short on purpose: a long one reads as a wolf, and the head of
	// a sitting fox sits almost directly on its shoulders.
	coat.Append(taper(0.62, 0.6, 0.52, 0.5, 0.2,
		gfx3d.V3(0, -1.56, 0.24), gfx3d.V3(-0.05, 0, 0)))

	// The head: cheeks first (it widens), then the crown (it narrows). One taper
	// each, because a taper cannot bulge in the middle.
	coat.Append(taper(0.5, 0.54, 0.92, 0.78, 0.36,
		gfx3d.V3(0, -1.74, 0.28), gfx3d.V3(0, 0, 0)))
	coat.Append(taper(0.92, 0.78, 0.6, 0.56, 0.24,
		gfx3d.V3(0, -2.08, 0.28), gfx3d.V3(0, 0, 0)))

	// The muzzle: long, thin and level with the eyes, pointing at the visitor.
	// This is the part that says "fox" rather than "cat" at this size, and it has
	// to stick out past the cheeks to do it.
	muzzle := gfx3d.Taper(0.4, 0.34, 0.1, 0.12, 0.7)
	muzzle = muzzle.Baked(gfx3d.TRS(gfx3d.V3(0, 0, 0), gfx3d.V3(-math.Pi/2, 0, 0), gfx3d.V3(1, 1, 1)))
	coat.Append(muzzle.Baked(gfx3d.TRS(gfx3d.V3(0, -1.94, 0.62), gfx3d.V3(0, 0.12, 0), gfx3d.V3(1, 1, 1))))

	// Ears: tall triangles tilted outwards, set close together on the crown with
	// a notch between them, which is the cheapest fox signal there is.
	for _, x := range []float64{-0.27, 0.27} {
		tilt := 0.22
		if x < 0 {
			tilt = -0.22
		}
		coat.Append(taper(0.36, 0.18, 0.02, 0.03, 0.78,
			gfx3d.V3(x, -2.3, 0.16), gfx3d.V3(0, 0, tilt)))
	}

	// Front legs: two thin columns from the plinth up under the chest, set
	// forward and apart so they read against it.
	for _, x := range []float64{-0.24, 0.24} {
		coat.Append(taper(0.22, 0.24, 0.18, 0.2, 1.42,
			gfx3d.V3(x, 0, 0.52), gfx3d.V3(0, 0, 0)))
	}

	// The tail: three horizontal segments sweeping from behind the haunch round
	// the left of the paws. Lying flat, because a tail held up in the air reads
	// as a second animal.
	tailX, tailZ := -0.5, -0.3
	coat.Append(lying(0.55, 0.46, 0.42, 0.56, 0.5, 0.82, gfx3d.V3(tailX, -0.26, tailZ)))
	tailX += math.Sin(0.55) * 0.82
	tailZ += math.Cos(0.55) * 0.82
	coat.Append(lying(0.1, 0.56, 0.5, 0.5, 0.44, 0.68, gfx3d.V3(tailX, -0.22, tailZ)))
	tailX += math.Sin(0.1) * 0.68
	tailZ += math.Cos(0.1) * 0.68
	coat.Append(lying(-0.55, 0.5, 0.44, 0.34, 0.3, 0.52, gfx3d.V3(tailX, -0.2, tailZ)))
	tailX += math.Sin(-0.55) * 0.52
	tailZ += math.Cos(-0.55) * 0.52

	// Cream: the chest blaze, the throat, the tail tip and the inside of each ear.
	chest := gfx3d.Taper(0.62, 0.08, 0.34, 0.07, 1.2)
	chest = chest.Baked(gfx3d.TRS(gfx3d.V3(0, 0, 0), gfx3d.V3(-math.Pi/2, 0, 0), gfx3d.V3(1, 1, 1)))
	cream.Append(chest.Baked(gfx3d.TRS(gfx3d.V3(0, -0.3, 0.6), gfx3d.V3(0.05, 0, 0), gfx3d.V3(1, 1, 1))))
	// Throat: what separates the head from the chest when both are in shadow.
	cream.Append(taper(0.36, 0.28, 0.22, 0.2, 0.24,
		gfx3d.V3(0, -1.74, 0.56), gfx3d.V3(0.28, 0, 0)))
	// The tail tip.
	cream.Append(lying(-0.55, 0.3, 0.24, 0.16, 0.14, 0.16, gfx3d.V3(tailX, -0.19, tailZ)))
	for _, x := range []float64{-0.27, 0.27} {
		tilt := 0.22
		if x < 0 {
			tilt = -0.22
		}
		cream.Append(taper(0.18, 0.05, 0.02, 0.02, 0.56,
			gfx3d.V3(x, -2.28, 0.22), gfx3d.V3(0, 0, tilt)))
	}

	// Dark: the nose, the eyes and the paws. Two dark dots on the face are what
	// turn a carved animal into one that is looking back at you.
	nose := gfx3d.Taper(0.13, 0.12, 0.08, 0.07, 0.1)
	nose = nose.Baked(gfx3d.TRS(gfx3d.V3(0, 0, 0), gfx3d.V3(-math.Pi/2, 0, 0), gfx3d.V3(1, 1, 1)))
	dark.Append(nose.Baked(gfx3d.TRS(gfx3d.V3(0, -1.93, 1.28), gfx3d.V3(0, 0, 0), gfx3d.V3(1, 1, 1))))
	for _, x := range []float64{-0.2, 0.2} {
		dark.Append(taper(0.14, 0.08, 0.11, 0.06, 0.02,
			gfx3d.V3(x, -1.9, 0.6), gfx3d.V3(0.1, 0, 0)))
	}
	// Paws: flat dark caps where the legs meet the plinth.
	for _, x := range []float64{-0.24, 0.24} {
		dark.Append(taper(0.26, 0.34, 0.22, 0.3, 0.12,
			gfx3d.V3(x, 0, 0.56), gfx3d.V3(0, 0, 0)))
	}

	// Turn the whole statue to face the visitor. Orbit puts the camera at -Z when
	// yaw is 0, so the visitor stands on -Z and a statue that is meant to greet
	// them has to point that way. Baking the half turn here is what keeps the
	// part coordinates above readable in "facing +Z" terms: they were written
	// with the muzzle on +Z because that is how a model is described, not how the
	// engine places a camera.
	face := gfx3d.TRS(gfx3d.V3(0, 0, 0), gfx3d.V3(0, math.Pi, 0), gfx3d.V3(1, 1, 1))
	return [3]*gfx3d.Mesh{coat.Baked(face), cream.Baked(face), dark.Baked(face)}
}

// statueBounds returns the statue's own bounding box, which the preview needs to
// centre it: the meshes are built on y=0 and rise upwards, so the top is a
// negative y and the bottom is zero.
func statueBounds(meshes [3]*gfx3d.Mesh) (bottom, top float64) {
	bottom, top = 0, 0
	for _, m := range meshes {
		min, max := m.Bounds()
		if min.Y < top {
			top = min.Y
		}
		if max.Y > bottom {
			bottom = max.Y
		}
	}
	return bottom, top
}
