package core

import (
	"math"
	"testing"
)

func TestVec2LerpClamps(t *testing.T) {
	a := V(0, 0)
	b := V(10, 20)
	if got := a.Lerp(b, 0.5); got != V(5, 10) {
		t.Fatalf("Lerp(0.5) = %v, want (5,10)", got)
	}
	// Alpha from the clock is already clamped, but a caller may pass anything.
	if got := a.Lerp(b, 1.7); got != b {
		t.Fatalf("Lerp(1.7) = %v, want %v", got, b)
	}
	if got := a.Lerp(b, -3); got != a {
		t.Fatalf("Lerp(-3) = %v, want %v", got, a)
	}
}

func TestVec2NormalizedNeverNaN(t *testing.T) {
	if got := (Vec2{}).Normalized(); got != (Vec2{}) {
		t.Fatalf("zero normalized = %v, want zero", got)
	}
	got := V(3, 4).Normalized()
	if math.Abs(got.Len()-1) > 1e-9 {
		t.Fatalf("length = %v, want 1", got.Len())
	}
}

func TestRectIntersectsTouchingEdgesAreOutside(t *testing.T) {
	a := R(0, 0, 10, 10)
	if !a.Intersects(R(5, 5, 10, 10)) {
		t.Fatal("overlapping rects must intersect")
	}
	if a.Intersects(R(10, 0, 5, 5)) {
		t.Fatal("rects that only touch an edge must not intersect")
	}
	if a.Intersects(R(20, 20, 5, 5)) {
		t.Fatal("disjoint rects must not intersect")
	}
}

func TestRectExpandAndUnion(t *testing.T) {
	r := R(10, 10, 10, 10).Expand(2)
	if r != R(8, 8, 14, 14) {
		t.Fatalf("Expand = %+v", r)
	}
	u := R(0, 0, 10, 10).Union(R(20, 30, 5, 5))
	if u != R(0, 0, 25, 35) {
		t.Fatalf("Union = %+v", u)
	}
	if !R(0, 0, 0, 0).Empty() || R(0, 0, 1, 0).Empty() == false {
		t.Fatal("Empty must be true for zero width or height")
	}
}

func TestRectContainsIsHalfOpen(t *testing.T) {
	r := R(0, 0, 10, 10)
	if !r.Contains(V(0, 0)) || !r.Contains(V(9.9, 9.9)) {
		t.Fatal("points inside must be contained")
	}
	if r.Contains(V(10, 5)) {
		t.Fatal("the right edge is outside the half-open rect")
	}
}
