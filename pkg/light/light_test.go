package light

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The falloff is the contract the shader and the game both believe in: brightest
// at the centre, monotonically darker outward, exactly zero at the rim and past
// it. If this drifts, a light silently bleeds across a room.
func TestAttenuationIsMonotoneAndZeroAtTheRim(t *testing.T) {
	if got := Attenuation(0); got != 1 {
		t.Fatalf("centre is %v, want 1", got)
	}
	prev := 1.0
	for i := 1; i <= 100; i++ {
		v := Attenuation(float64(i) / 100)
		if v > prev {
			t.Fatalf("t=%.2f brighter than the previous step: %v > %v", float64(i)/100, v, prev)
		}
		prev = v
	}
	if got := Attenuation(1); got != 0 {
		t.Fatalf("rim is %v, want 0", got)
	}
	if got := Attenuation(7); got != 0 {
		t.Fatalf("outside the radius is %v, want 0", got)
	}
	// A light with no radius paints nothing, and one that covers a point says so.
	l := Light{Radius: 100, X: 50, Y: 50}
	if got := l.At(0); got != 1 {
		t.Fatalf("at the centre: %v", got)
	}
	if got := l.At(100); got != 0 {
		t.Fatalf("at the rim: %v", got)
	}
	if got := l.At(50); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("halfway out: %v, want 0.25", got)
	}
	if !l.Covers(50, 120) {
		t.Fatal("a point inside the radius is reported uncovered")
	}
	if l.Covers(50, 151) {
		t.Fatal("a point outside the radius is reported covered")
	}
	if (Light{}).Covers(0, 0) {
		t.Fatal("a zero light covers the origin")
	}
}

// Queued lights are the frame's lights: Draw empties the queue, Clear drops it,
// and lights that cannot paint are not counted as painted.
func TestMapQueueAndDraw(t *testing.T) {
	m := NewMap(240, 135, 480, 270)
	if w, h := m.Size(); w != 240 || h != 135 {
		t.Fatalf("map size %dx%d", w, h)
	}
	if w, h := m.Scene(); w != 480 || h != 270 {
		t.Fatalf("scene size %dx%d", w, h)
	}
	m.Add(Light{Radius: 60, X: 100, Y: 100, Intensity: 1})
	m.Add(Light{Radius: 40, X: 200, Y: 80, Intensity: 1})
	m.Add(Light{Radius: 0, X: 10, Y: 10, Intensity: 1}) // cannot paint
	if got := m.Count(); got != 3 {
		t.Fatalf("queued %d, want 3", got)
	}
	if err := m.Draw(); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if got := m.Drawn(); got != 2 {
		t.Fatalf("painted %d, want 2", got)
	}
	if got := m.Count(); got != 0 {
		t.Fatalf("queue kept %d lights after Draw", got)
	}
	if m.Fails() != 0 {
		t.Fatalf("fails %d", m.Fails())
	}
	m.Clear()
	if got := m.Count(); got != 0 {
		t.Fatalf("Clear kept %d lights", got)
	}
}

// A per-frame allocation is invisible until it is a stutter: the map must settle
// on one target and stay there.
func TestMapDoesNotAllocatePerFrame(t *testing.T) {
	m := NewMap(240, 135, 480, 270)
	m.Add(Light{Radius: 60, X: 100, Y: 100, Intensity: 1})
	if err := m.Draw(); err != nil {
		t.Fatal(err)
	}
	base := m.Allocs()
	for i := 0; i < 30; i++ {
		m.Clear()
		m.Add(Light{Radius: 60, X: float64(i), Y: 100, Intensity: 1})
		if err := m.Draw(); err != nil {
			t.Fatal(err)
		}
	}
	if got := m.Allocs(); got != base {
		t.Fatalf("allocs grew over 30 frames: %d -> %d (one image per frame)", base, got)
	}
	if m.Resize(120, 68, 240, 136) != true {
		t.Fatal("a real resize did not reallocate")
	}
	if m.Resize(120, 68, 240, 136) {
		t.Fatal("the same resize reallocated twice")
	}
}

// The composite refuses what it cannot do instead of drawing nothing quietly.
func TestCompositeRefusesNil(t *testing.T) {
	if err := Composite(nil, nil, nil, 0.2); err == nil {
		t.Fatal("a nil composite succeeded")
	}
	scene := ebiten.NewImage(32, 18)
	lmap := ebiten.NewImage(16, 9)
	dst := ebiten.NewImage(32, 18)
	if err := Composite(dst, scene, lmap, 0.18); err != nil {
		t.Fatalf("a normal composite failed: %v", err)
	}
	// Ambient outside 0..1 is clamped, not refused: it is a knob, not a contract.
	if err := Composite(dst, scene, lmap, -3); err != nil {
		t.Fatalf("negative ambient: %v", err)
	}
	if err := Composite(dst, scene, lmap, 9); err != nil {
		t.Fatalf("oversized ambient: %v", err)
	}
}

// A normal map that does not tile has a visible seam every size pixels; one that
// is not unit length dims the surface it was meant to catch light on.
func TestNormalTileTilesAndIsUnitLength(t *testing.T) {
	const size = 16
	buf := NormalPixels(64, 64, size, 6)
	if len(buf) != 64*64*4 {
		t.Fatalf("buffer %d bytes", len(buf))
	}
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 255 {
			t.Fatalf("pixel %d alpha %d, want opaque", i/4, buf[i])
		}
		if buf[i-1] < 100 {
			t.Fatalf("pixel %d z=%d: a normal pointing away from the viewer", i/4, buf[i-1])
		}
	}
	// Column x and column x+size are the same physical column.
	for y := 0; y < 64; y++ {
		for _, x := range []int{0, 7, 15} {
			a := (y*64 + x) * 4
			b := (y*64 + x + size) * 4
			if buf[a] != buf[b] || buf[a+1] != buf[b+1] || buf[a+2] != buf[b+2] {
				t.Fatalf("seam at y=%d x=%d: %v vs %v", y, x, buf[a:a+3], buf[b:b+3])
			}
		}
	}
	// Rows too: a map that only wraps one way is worse than none.
	for x := 0; x < 64; x++ {
		a := (0*64 + x) * 4
		b := (size*64 + x) * 4
		if buf[a] != buf[b] || buf[a+1] != buf[b+1] || buf[a+2] != buf[b+2] {
			t.Fatalf("row seam at x=%d: %v vs %v", x, buf[a:a+3], buf[b:b+3])
		}
	}
	// A bevel means the rim leans; a flat map means nothing leans anywhere.
	flat := NormalPixels(16, 16, size, 0)
	for i := 0; i < len(flat); i += 4 {
		if flat[i] != 128 || flat[i+1] != 128 {
			t.Fatalf("flat map is not pointing straight up at %d: %v", i/4, flat[i:i+3])
		}
	}
}

// Attaching nothing and asking for no strength must both mean "no normals": a
// stray 0.1 would quietly bend every light in the scene.
func TestSetNormalsClamps(t *testing.T) {
	m := NewMap(8, 8, 16, 16)
	img := ebiten.NewImage(16, 16)
	m.SetNormals(img, 5)
	if m.normalK != 1 {
		t.Fatalf("strength clamped to %v, want 1", m.normalK)
	}
	m.SetNormals(img, -2)
	if m.normalK != 0 {
		t.Fatalf("negative strength clamped to %v, want 0", m.normalK)
	}
	m.SetSpecular(-1)
	if m.spec != 0 {
		t.Fatalf("negative specular %v, want 0", m.spec)
	}
}
