package game

// The level's ramps are the one piece of geometry the sprite renderer cannot
// draw: a ramp is a trapezoid, and a sprite is a rectangle. Drawing it as a
// rectangle is what made the fox look like it was sinking into the ground on the
// way up a hill — the collision followed the slope, the picture did not.
//
// So ramps are filled here, from the same corners the collision derives, one
// layer behind the actors. Flat blocks still go through the renderer at
// priority 500, because they have to sort against the fox by their bottom edge.

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
)

// terrainPriority sits after the parallax background (400) and before the sprite
// renderer (500): behind every actor, in front of the sky.
const terrainPriority = 420

type terrain struct{ g *game }

func (t *terrain) Name() string  { return "game.terrain" }
func (t *terrain) Priority() int { return terrainPriority }

func (t *terrain) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || t.g.white == nil {
		return
	}
	cam, ok := t.g.rd.Camera().(*camera.Camera)
	if !ok {
		return
	}
	m := cam.GeoM()

	for _, b := range t.g.cur.blocks {
		if b.slope == 0 {
			continue // the renderer draws flat blocks, sorted with the actors
		}
		c := b.corners()
		fillQuad(dst, m, c, t.g.white, t.g.cur.pal.Ground)
		// A two unit cap along the walkable edge. It is what makes the ramp read
		// as ground rather than as a slope-shaped shadow: the eye follows the
		// line the feet actually follow, so art and collision cannot disagree
		// without it being obvious.
		cap := [4]core.Vec2{
			c[0],
			c[1],
			{X: c[1].X, Y: c[1].Y + groundCap},
			{X: c[0].X, Y: c[0].Y + groundCap},
		}
		fillQuad(dst, m, cap, t.g.white, t.g.cur.pal.GroundTop)
	}
}

// fillQuad fills one convex four-point polygon on screen. Ebiten has no filled
// polygon call outside of vector paths, so the path is built in screen space and
// handed to DrawTriangles with a 1x1 white texture as the source.
func fillQuad(dst *ebiten.Image, m ebiten.GeoM, pts [4]core.Vec2, white *ebiten.Image, clr color.RGBA) {
	var path vector.Path
	for i, p := range pts {
		x, y := m.Apply(p.X, p.Y)
		if i == 0 {
			path.MoveTo(float32(x), float32(y))
			continue
		}
		path.LineTo(float32(x), float32(y))
	}
	path.Close()

	vs, is := path.AppendVerticesAndIndicesForFilling(nil, nil)
	// DrawTriangles takes the colour per vertex (there is no colour scale on the
	// options), and the source is a 1x1 white texture, so the vertex colour is
	// the fill colour.
	r, g, b, a := float32(clr.R)/255, float32(clr.G)/255, float32(clr.B)/255, float32(clr.A)/255
	for i := range vs {
		vs[i].SrcX, vs[i].SrcY = 0, 0
		vs[i].ColorR, vs[i].ColorG, vs[i].ColorB, vs[i].ColorA = r, g, b, a
	}

	dst.DrawTriangles(vs, is, white, &ebiten.DrawTrianglesOptions{AntiAlias: false})
}
