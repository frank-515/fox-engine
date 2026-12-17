package gfx3d

import (
	"math"
	"testing"
)

// TestSubPixelKeepsTheSum is the whole contract: the camera the renderer gets
// plus the offset the presenter gets have to add up to the camera the caller
// asked for. If they do, the picture on screen is the picture of the unsnapped
// camera, however the motion was split.
func TestSubPixelKeepsTheSum(t *testing.T) {
	const viewH = 270
	start := Orbit(V3(0, 0, 0), 0, 0.9, 9)
	right, _, _ := start.Basis()
	// One pixel on the target plane, which is what the split is measured in.
	wpp := 2 * start.Target.Sub(start.Pos).Len() * math.Tan(start.fov()/2) / viewH

	var s SubPixel
	s.Step(start, viewH) // the first step only anchors
	// Walk 40 frames of 1.4 pixels, the speed a fox actually moves at: the split
	// has to survive the 1, 1, 2 pattern without drifting.
	seen := map[int]bool{}
	for i := 1; i <= 40; i++ {
		cam := start
		move := right.Scale(1.4 * wpp * float64(i))
		cam.Pos = cam.Pos.Add(move)
		cam.Target = cam.Target.Add(move)
		snapped, fx, fy := s.Step(cam, viewH)

		if math.Abs(fx) > 0.5 || math.Abs(fy) > 0.5 {
			t.Fatalf("frame %d: offset %v,%v escaped half a pixel", i, fx, fy)
		}
		// The camera was moved back by exactly the pixels the presenter will move
		// the picture forward: that is what makes the two the same picture.
		sum := snapped.Target.Sub(cam.Target).Dot(right)/wpp - fx
		if math.Abs(sum) > 1e-9 {
			t.Fatalf("frame %d: camera and offset disagree by %v pixels", i, sum)
		}
		// The offset has to actually take different values, or the presenter is
		// only ever moving the frame by whole pixels and nothing is smoother.
		bucket := int(math.Round(fx * 100))
		seen[bucket] = true
	}
	if len(seen) < 5 {
		t.Fatalf("the offset only ever took %d values; the frame is still stepping", len(seen))
	}
}

// TestSubPixelResetForgets pins the teleport case: a new room moves the camera
// hundreds of pixels, and the offset must not carry that as a fraction.
func TestSubPixelResetForgets(t *testing.T) {
	const viewH = 270
	cam := Orbit(V3(0, 0, 0), 0, 0.9, 9)
	var s SubPixel
	s.Step(cam, viewH)
	right, _, _ := cam.Basis()
	wpp := 2 * cam.Target.Sub(cam.Pos).Len() * math.Tan(cam.fov()/2) / viewH
	for i := 0; i < 7; i++ {
		moved := cam
		moved.Pos = moved.Pos.Add(right.Scale(0.37 * wpp))
		moved.Target = moved.Target.Add(right.Scale(0.37 * wpp))
		s.Step(moved, viewH)
	}
	s.Reset()
	_, fx, fy := s.Step(cam, viewH)
	if fx != 0 || fy != 0 {
		t.Fatalf("after Reset the first step reported an offset of %v,%v", fx, fy)
	}
}
