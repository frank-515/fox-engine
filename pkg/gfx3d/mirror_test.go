package gfx3d

import "testing"

// A model matrix with a reflection in it (Scale(1,-1,1) is how a sprite's Y-down
// space, or a brazier flipped to hang its bowl downward, is expressed) inverts
// the winding: the transformed cross product points into the solid. Normals have
// to be negated after MulDir or the lit side of every face is the wrong one — a
// flipped brazier's bowl cap came out black while its sides looked fine.
func TestMirroredDetectsReflection(t *testing.T) {
	if Scale(1, 1, 1).Mirrored() || TRS(V3(1, 2, 3), V3(0, 1.2, 0.3), V3(2, 2, 2)).Mirrored() {
		t.Fatal("a rotation with positive scale must not report a reflection")
	}
	if !Scale(1, -1, 1).Mirrored() {
		t.Fatal("one negative axis is a reflection")
	}
	if Mul(Scale(-1, 1, 1), Scale(1, -1, 1)).Mirrored() {
		t.Fatal("two negative axes keep handedness")
	}
	if !Mul(Scale(-1, 1, 1), RotY(0.7)).Mirrored() {
		t.Fatal("a rotation of a reflection is still a reflection")
	}
}
