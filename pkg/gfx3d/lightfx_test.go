package gfx3d

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// flatNormal is a normal map texel that asks for "no change": +Z, the blue
// channel, with red and green at the midpoint. Everything else is a tilt.
func flatNormal(r, g float64) *Texture {
	t := NewTexture(2, 2)
	t.Fill(color.RGBA{
		R: uint8((r+1)/2*255 + 0.5),
		G: uint8((g+1)/2*255 + 0.5),
		B: 255,
		A: 255,
	})
	return t
}

// mean reads the green channel over a small block, which is enough to compare
// brightness without depending on one exact texel's rounding.
func mean(w *World, cx, cy, half int) float64 {
	sum, n := 0.0, 0
	for y := cy - half; y <= cy+half; y++ {
		for x := cx - half; x <= cx+half; x++ {
			sum += float64(w.frame.pix[(y*w.frame.w+x)*4+1])
			n++
		}
	}
	return sum / float64(n)
}

// A normal map that tilts the surface towards the light must brighten it. That
// is the whole feature: same geometry, same albedo, only the authored normal
// changes.
func TestNormalMapTiltsTheLighting(t *testing.T) {
	render := func(mat Material) float64 {
		w := New()
		w.Light = V3(-0.6, -0.6, -0.55) // from the upper left, in front of the wall
		w.Ambient = 0.12
		w.Add(&Object{Name: "wall", Mesh: Quad(2, 2), Mat: mat})
		w.Draw(ebiten.NewImage(64, 64), image.Rect(0, 0, 64, 64), Orbit(V3(0, 0, 0), 0, 0, 3))
		return mean(w, 32, 32, 2)
	}

	flat := render(Material{})
	// Which way the authored red tilts depends on the mesh's UV winding and on
	// which side of it the camera is looking at, so the test asks the real
	// question rather than hard-coding a handedness: of the two opposite tilts,
	// one must catch the light and the other must lose it.
	a := render(Material{NormalMap: flatNormal(-0.9, 0)})
	b := render(Material{NormalMap: flatNormal(0.9, 0)})
	bright, dark := math.Max(a, b), math.Min(a, b)
	if bright < flat+15 {
		t.Fatalf("no tilt brightened the surface: flat %.0f, tilts %.0f and %.0f", flat, a, b)
	}
	if dark > flat-15 {
		t.Fatalf("no tilt darkened the surface: flat %.0f, tilts %.0f and %.0f", flat, a, b)
	}

	// The strength knob scales the same map, so strength ~0 has to land back on
	// the flat result: turning the feature off is a number, not a second shader.
	off := render(Material{NormalMap: flatNormal(-0.9, 0), NormalStrength: 1e-6})
	if diff := off - flat; diff > 2 || diff < -2 {
		t.Fatalf("strength ~0 should match no map: flat %.0f, off %.0f", flat, off)
	}
}

// A crate over a floor must darken the floor under it and only under it. Both
// halves of that sentence matter: a shadow that covers the whole floor is a
// brightness bug wearing a shadow's clothes.
func TestShadowFallsUnderTheOccluderOnly(t *testing.T) {
	render := func(shadows bool) (under, away float64) {
		w := New()
		w.Light = V3(0.4, -1, 0.3)
		w.Ambient = 0.3
		w.ShadowsOn(shadows)
		w.Add(&Object{Name: "floor", Mesh: Plane(6, 6, 1, 1)})
		w.Add(&Object{Name: "crate", Mesh: Cube(1), Pos: V3(0, -1.2, 0)})
		w.Draw(ebiten.NewImage(96, 96), image.Rect(0, 0, 96, 96), Orbit(V3(0, -0.5, 0), 0.6, 0.9, 8))
		return mean(w, 48, 60, 1), mean(w, 72, 60, 1)
	}

	litUnder, litAway := render(false)
	darkUnder, darkAway := render(true)

	if darkUnder > litUnder-80 {
		t.Fatalf("the floor beside the crate should darken: %.0f -> %.0f", litUnder, darkUnder)
	}
	if darkAway < litAway-4 {
		t.Fatalf("the floor away from the crate must not darken: %.0f -> %.0f", litAway, darkAway)
	}
}

// Post is a full-frame pass, so the assertions are about pixels a person can
// point at: a corner goes darker, the middle does not move, and a bright spot
// bleeds into its neighbour.
func TestPostVignetteAndBloom(t *testing.T) {
	cam := Orbit(V3(0, 0, 0), 0, 0, 3)
	dst := ebiten.NewImage(64, 64)

	wall := func(p Post) *World {
		w := New()
		w.Post = p
		w.Add(&Object{Name: "wall", Mesh: Quad(6, 6), Mat: Material{Unlit: true}})
		w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
		return w
	}
	corner := func(w *World) float64 { return mean(w, 3, 3, 1) }
	centre := func(w *World) float64 { return mean(w, 32, 32, 2) }

	plain := wall(Post{})
	if centre(plain) < 250 || corner(plain) < 250 {
		t.Fatalf("baseline should be a white wall, got centre %.0f corner %.0f", centre(plain), corner(plain))
	}
	vig := wall(Post{Vignette: 0.9})
	if corner(vig) >= centre(vig) {
		t.Fatalf("vignette must darken the corner more than the middle: corner %.0f centre %.0f", corner(vig), centre(vig))
	}
	if centre(vig) < 200 {
		t.Fatalf("vignette must leave the middle nearly alone, got %.0f", centre(vig))
	}

	// Bloom: a bright card on a dim wall lifts the wall right next to it.
	lamp := func(p Post) float64 {
		w := New()
		w.Post = p
		w.Ambient = 0.6
		w.Add(&Object{Name: "wall", Mesh: Quad(3, 3)})
		w.Add(&Object{Name: "lamp", Mesh: Quad(0.4, 0.4), Pos: V3(0, 0, 0.2), Mat: Material{Unlit: true}})
		w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
		return mean(w, 40, 32, 1)
	}
	without := lamp(Post{})
	with := lamp(Post{Bloom: 0.8, Threshold: 0.5})
	if with <= without {
		t.Fatalf("bloom must brighten around the bright card: %.1f -> %.1f", without, with)
	}
}

// Post has to be a pure function of the frame: the same world twice must not
// drift, or the visual baselines would wobble for no reason.
func TestPostIsDeterministic(t *testing.T) {
	w := New()
	w.Post = Post{Vignette: 0.4, Bloom: 0.5, Contrast: 1.2, Saturation: 1.3, Dither: 1}
	w.Add(&Object{Name: "crate", Mesh: Cube(1)})
	w.Add(&Object{Name: "lamp", Mesh: Quad(0.3, 0.3), Pos: V3(0.5, 0, 0.8), Mat: Material{Unlit: true}})
	cam := Orbit(V3(0, 0, 0), 0.7, 0.4, 5)
	dst := ebiten.NewImage(64, 64)

	w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
	first := append([]byte(nil), w.frame.pix...)
	w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
	same, nonZero := true, 0
	for i := range first {
		if first[i] != w.frame.pix[i] {
			same = false
		}
		if first[i] != 0 {
			nonZero++
		}
	}
	if !same {
		t.Fatal("the post pass is not a pure function of the frame: two draws differ")
	}
	if nonZero == 0 {
		t.Fatal("nothing was drawn, so determinism proves nothing")
	}
}
