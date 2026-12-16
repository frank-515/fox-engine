package anim

// The blend tree's contract: where the weights go for a parameter between two
// points, inside a triangle, and outside the whole hull.

import (
	"math"
	"testing"
)

// R4-4: on a line, the parameter splits its weight between the two points it sits
// between, in proportion to the distance.
func TestBlend1DInterpolatesBetweenNeighbours(t *testing.T) {
	pts := []TreePoint{{Clip: "walk", X: 0}, {Clip: "run", X: 100}}

	cases := []struct {
		v      float64
		walk   float64
		run    float64
		reason string
	}{
		{0, 1, 0, "at the first point: all walk"},
		{25, 0.75, 0.25, "a quarter along"},
		{50, 0.5, 0.5, "halfway"},
		{100, 0, 1, "at the last point: all run"},
		{-10, 1, 0, "below the line clamps to the end point"},
		{250, 0, 1, "above the line clamps to the end point"},
	}
	for _, c := range cases {
		got := blend1(t, pts, c.v)
		if math.Abs(got["walk"]-c.walk) > 0.01 || math.Abs(got["run"]-c.run) > 0.01 {
			t.Errorf("v=%v: weights %v, want walk %.2f run %.2f (%s)", c.v, got, c.walk, c.run, c.reason)
		}
	}
}

// R4-4, the acceptance case: a parameter at the centre of a triangle gives each
// corner a third.
func TestBlend2DTriangleCentreIsEven(t *testing.T) {
	pts := []TreePoint{
		{Clip: "up", X: 0, Y: 1},
		{Clip: "left", X: -1, Y: -1},
		{Clip: "right", X: 1, Y: -1},
	}
	got := weightsOf(t, pts, 0, -1.0/3, Tree2D)
	for _, clip := range []string{"up", "left", "right"} {
		if math.Abs(got[clip]-1.0/3) > 0.01 {
			t.Errorf("centre of the triangle: %s = %.4f, want 0.3333 (all weights %v)", clip, got[clip], got)
		}
	}
}

// A point on an edge belongs to the two corners, not to three: the third corner's
// weight is zero and it must not be drawn.
func TestBlend2DEdgeHasNoThirdWeight(t *testing.T) {
	pts := []TreePoint{
		{Clip: "a", X: 0, Y: 0},
		{Clip: "b", X: 1, Y: 0},
		{Clip: "c", X: 0, Y: 1},
	}
	got := weightsOf(t, pts, 0.25, 0, Tree2D)
	if _, ok := got["c"]; ok && got["c"] > 0.001 {
		t.Errorf("on the a-b edge, c got weight %v", got["c"])
	}
	if math.Abs(got["a"]-0.75) > 0.01 || math.Abs(got["b"]-0.25) > 0.01 {
		t.Errorf("edge weights = %v, want a 0.75 b 0.25", got)
	}
}

// Outside the hull the nearest point takes the frame: a pop, but a visible one,
// instead of negative weights the renderer would draw as a missing sprite.
func TestBlend2DOutsideUsesNearest(t *testing.T) {
	pts := []TreePoint{
		{Clip: "a", X: 0, Y: 0},
		{Clip: "b", X: 1, Y: 0},
		{Clip: "c", X: 0, Y: 1},
	}
	got := weightsOf(t, pts, -5, -5, Tree2D)
	if len(got) != 1 || got["a"] != 1 {
		t.Errorf("far outside the hull weights = %v, want a = 1", got)
	}
}

// Two points on one clip describe a region, not a doubled draw: the merge sums
// them so the sprite is drawn once at full weight.
func TestBlend2DMergesSameClip(t *testing.T) {
	pts := []TreePoint{
		{Clip: "idle", X: -1, Y: 0},
		{Clip: "idle", X: 0, Y: 1},
		{Clip: "run", X: 1, Y: 0},
	}
	got := weightsOf(t, pts, 0, 0.5, Tree2D)
	total := 0.0
	for _, w := range got {
		total += w
	}
	if math.Abs(total-1) > 0.01 {
		t.Errorf("weights %v sum to %v, want 1", got, total)
	}
	if _, dup := got["idle"]; !dup {
		t.Errorf("weights %v lost the merged idle", got)
	}
}

// blend1 evaluates a 1D tree.
func blend1(t *testing.T, pts []TreePoint, v float64) map[string]float64 {
	t.Helper()
	return weightsOf(t, pts, v, 0, Tree1D)
}

// weightsOf evaluates a tree and returns clip -> weight.
func weightsOf(t *testing.T, pts []TreePoint, x, y float64, kind TreeKind) map[string]float64 {
	t.Helper()
	tr := &Tree{Kind: kind, Points: pts}
	out := map[string]float64{}
	for _, b := range tr.weights(x, y) {
		out[b.clip] += b.w
	}
	return out
}
