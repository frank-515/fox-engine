package gfx3d

import (
	"math"
	"testing"
)

// The rotation components are literal: rot.Y is a turn about Y and it must leave
// the height of a model alone. This test exists because the mapping used to be
// (yaw, pitch, roll) in (X, Y, Z), so V3(0, math.Pi, 0) — "half turn about Y" to
// anyone reading it — silently became a half turn about X and flipped models
// upside down. A statue built that way is unrecognisable, and the cause looks
// like bad modelling rather than a swapped axis.
func TestTRSRotatesAboutTheAxisItNames(t *testing.T) {
	p := V3(0, -2, 0)

	// Half turn about Y: x and z flip, y stays.
	got := TRS(V3(0, 0, 0), V3(0, math.Pi, 0), V3(1, 1, 1)).MulPoint(V3(1, -2, 0))
	if math.Abs(got.Y-(-2)) > 1e-9 || math.Abs(got.X-(-1)) > 1e-9 {
		t.Fatalf("a yaw should keep y and flip x, got %v from %v", got, V3(1, -2, 0))
	}

	// Quarter turn about X: y becomes -z, z becomes y.
	got = TRS(V3(0, 0, 0), V3(math.Pi/2, 0, 0), V3(1, 1, 1)).MulPoint(p)
	if math.Abs(got.Y-0) > 1e-9 || math.Abs(got.Z-(-2)) > 1e-9 {
		t.Fatalf("a pitch should send -y to -z, got %v", got)
	}

	// Quarter turn about Z: x becomes y.
	got = TRS(V3(0, 0, 0), V3(0, 0, math.Pi/2), V3(1, 1, 1)).MulPoint(V3(1, 0, 0))
	if math.Abs(got.X-0) > 1e-9 || math.Abs(got.Y-1) > 1e-9 {
		t.Fatalf("a roll should send +x to +y, got %v", got)
	}

	// Translation is not rotated by the order of operations.
	got = TRS(V3(3, 4, 5), V3(math.Pi, 0, 0), V3(1, 1, 1)).MulPoint(V3(0, 0, 0))
	if math.Abs(got.X-3) > 1e-9 || math.Abs(got.Y-4) > 1e-9 || math.Abs(got.Z-5) > 1e-9 {
		t.Fatalf("the origin should land on the translation, got %v", got)
	}
}
