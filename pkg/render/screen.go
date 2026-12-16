package render

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// screenRectOfTexture returns the axis-aligned canvas rectangle a texture of
// size b covers when drawn through m.
//
// m is the finished matrix of that sprite: camera, pivot, flip, rotation and
// pixel snapping are already in it. So this is the rectangle the frame actually
// painted, which is what a tool should hit test against — not where the sprite
// thinks it is in world space.
//
// A rotated sprite gets its bounding box, not its outline: a picker that asked
// "is this exact pixel inside a rotated quad" would be more precise and less
// useful (an agent clicking "the middle of the fox" wants the fox, not a 1-pixel
// gap between its legs).
func screenRectOfTexture(m ebiten.GeoM, b image.Rectangle) [4]float64 {
	x0, y0 := m.Apply(float64(b.Min.X), float64(b.Min.Y))
	x1, y1 := m.Apply(float64(b.Max.X), float64(b.Min.Y))
	x2, y2 := m.Apply(float64(b.Min.X), float64(b.Max.Y))
	x3, y3 := m.Apply(float64(b.Max.X), float64(b.Max.Y))

	minX := math.Min(math.Min(x0, x1), math.Min(x2, x3))
	maxX := math.Max(math.Max(x0, x1), math.Max(x2, x3))
	minY := math.Min(math.Min(y0, y1), math.Min(y2, y3))
	maxY := math.Max(math.Max(y0, y1), math.Max(y2, y3))
	return [4]float64{minX, minY, maxX - minX, maxY - minY}
}

// screenRectOfWorld projects a world AABB through the camera alone.
//
// Culled sprites were never drawn, so they have no final matrix; a tool still
// wants to know where they would have been, which is how it can tell "off screen
// to the left" from "not in the world at all".
func screenRectOfWorld(m ebiten.GeoM, r core.Rect) [4]float64 {
	x0, y0 := m.Apply(r.X, r.Y)
	x1, y1 := m.Apply(r.X+r.W, r.Y)
	x2, y2 := m.Apply(r.X, r.Y+r.H)
	x3, y3 := m.Apply(r.X+r.W, r.Y+r.H)

	minX := math.Min(math.Min(x0, x1), math.Min(x2, x3))
	maxX := math.Max(math.Max(x0, x1), math.Max(x2, x3))
	minY := math.Min(math.Min(y0, y1), math.Min(y2, y3))
	maxY := math.Max(math.Max(y0, y1), math.Max(y2, y3))
	return [4]float64{minX, minY, maxX - minX, maxY - minY}
}
