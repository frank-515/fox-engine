package tilemap

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// View is the slice of the world the camera is looking at, in world pixels, plus
// the zoom the drawing happens at. It is deliberately not pkg/camera.Camera:
// sibling subsystems do not import each other, and a map renderer only ever needs
// these four numbers plus a scale.
type View struct {
	X, Y, W, H float64
	// Zoom scales world pixels to screen pixels. Zero means 1.
	Zoom float64
}

// ViewFrom builds a View from the camera's rect and zoom, which is the one line a
// game writes each frame.
func ViewFrom(r core.Rect, zoom float64) View {
	return View{X: r.X, Y: r.Y, W: r.W, H: r.H, Zoom: zoom}
}

// Renderer draws tile layers. It keeps one image per tileset and the counters a
// frame panel wants: how many tiles were considered, drawn and skipped.
type Renderer struct {
	m    *Map
	imgs []*ebiten.Image
	// tint is applied to every tile, which is how a night level or a fog pass is
	// done without a second copy of the art.
	tint ebiten.ColorScale

	// Filter is how a tile is sampled. Nearest by default: tiles are pixel art
	// by definition, and a fractional zoom with linear sampling bleeds one
	// tile's edge colour into its neighbour, which shows up as a seam grid.
	// A non-pixel map sets this to FilterLinear and accepts the bleed.
	Filter ebiten.Filter

	// Drawn is the number of tiles submitted to Ebiten on the last Draw call;
	// Culled is how many the view rectangle skipped.
	Drawn  int
	Culled int
}

// NewRenderer binds a map. Missing tilesets draw as nothing until SetImage is
// called, so a renderer can exist before its assets finish loading.
func NewRenderer(m *Map) *Renderer {
	return &Renderer{m: m, imgs: make([]*ebiten.Image, len(m.Sets)), Filter: ebiten.FilterNearest}
}

// SetImage supplies the image for one tileset, by index into Map.Sets. The size
// is not checked here: a wrong image is a bug in the manifest, not in the map.
func (r *Renderer) SetImage(set int, img *ebiten.Image) {
	if set < 0 || set >= len(r.imgs) {
		return
	}
	r.imgs[set] = img
}

// SetImageByName supplies a tileset image by the name written in the .tmx, which
// is what a manifest lookup produces.
func (r *Renderer) SetImageByName(name string, img *ebiten.Image) {
	for i, s := range r.m.Sets {
		if s.Name == name {
			r.imgs[i] = img
			return
		}
	}
}

// SetTint applies a colour scale to every tile drawn afterwards. White is
// neutral; anything darker dims, which is all Ebiten's ColorScale can do.
func (r *Renderer) SetTint(c ebiten.ColorScale) { r.tint = c }

// Tint returns the current colour scale.
func (r *Renderer) Tint() ebiten.ColorScale { return r.tint }

// Map is the map being drawn.
func (r *Renderer) Map() *Map { return r.m }

// LayerRange is the rectangle of cells a view touches, in whole tiles, clamped to
// the map. It is exported because a physics or gameplay pass often needs the same
// window, and duplicating the arithmetic is how the two drift apart.
func (r *Renderer) LayerRange(l *Layer, v View) (x0, y0, x1, y1 int) {
	zoom := v.Zoom
	if zoom == 0 {
		zoom = 1
	}
	// World pixels visible: the view rect is in world space already, so zoom only
	// matters for how much of the screen one tile covers.
	left := v.X - l.OffsetX
	top := v.Y - l.OffsetY
	x0 = int(left) / r.m.TileW
	y0 = int(top) / r.m.TileH
	x1 = int(left+v.W)/r.m.TileW + 1
	y1 = int(top+v.H)/r.m.TileH + 1
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > l.Width {
		x1 = l.Width
	}
	if y1 > l.Height {
		y1 = l.Height
	}
	// A view entirely outside the map must produce an empty range; letting the
	// right edge stay negative turns the loop bounds inside out.
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	return x0, y0, x1, y1
}

// Draw paints every visible tile layer in file order, which is the order Tiled
// showed them in. Layers with no image yet and cells with no tile cost nothing.
func (r *Renderer) Draw(dst *ebiten.Image, v View) {
	zoom := v.Zoom
	if zoom == 0 {
		zoom = 1
	}
	r.Drawn, r.Culled = 0, 0

	for i := range r.m.Layers {
		l := &r.m.Layers[i]
		if !l.Visible {
			continue
		}
		x0, y0, x1, y1 := r.LayerRange(l, v)
		r.Culled += l.Width*l.Height - (x1-x0)*(y1-y0)

		for ty := y0; ty < y1; ty++ {
			for tx := x0; tx < x1; tx++ {
				gid, flags, ok := l.At(tx, ty)
				if !ok {
					continue
				}
				set, ok := r.m.Set(gid)
				if !ok {
					continue
				}
				setIdx := r.setIndex(set.FirstGID)
				if setIdx < 0 || r.imgs[setIdx] == nil {
					continue
				}
				sx, sy, sw, sh, ok := set.Tile(gid)
				if !ok {
					continue
				}

				world := core.V(
					float64(tx*r.m.TileW)+l.OffsetX,
					float64(ty*r.m.TileH)+l.OffsetY,
				)
				r.drawTile(dst, r.imgs[setIdx], sx, sy, sw, sh, world, flags, v, zoom, l.Opacity)
				r.Drawn++
			}
		}
	}
}

// drawTile places one tile. The camera transform is (world - view origin) * zoom,
// which matches the sprite renderer; doing it here instead of pushing matrices
// keeps the batch intact.
func (r *Renderer) drawTile(
	dst *ebiten.Image, img *ebiten.Image,
	sx, sy, sw, sh int, world core.Vec2, flags uint32,
	v View, zoom, opacity float64,
) {
	op := &ebiten.DrawImageOptions{}
	// Flip around the tile's own centre, then move into place: reading the
	// operations in reverse is the usual way to get this wrong.
	switch flags {
	case FlipH:
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(sw), 0)
	case FlipV:
		op.GeoM.Scale(1, -1)
		op.GeoM.Translate(0, float64(sh))
	case FlipD:
		op.GeoM.Scale(-1, -1)
		op.GeoM.Translate(float64(sw), float64(sh))
	}
	op.GeoM.Scale(zoom, zoom)
	op.GeoM.Translate((world.X-v.X)*zoom, (world.Y-v.Y)*zoom)
	op.Filter = r.Filter

	if opacity < 1 {
		var c ebiten.ColorScale
		c.ScaleAlpha(float32(opacity))
		op.ColorScale = c
	}
	if r.tint != (ebiten.ColorScale{}) {
		op.ColorScale.ScaleWithColorScale(r.tint)
	}

	src := image.Rect(sx, sy, sx+sw, sy+sh)
	dst.DrawImage(img.SubImage(src).(*ebiten.Image), op)
}

// setIndex finds the set whose FirstGID matches, since Map.Set returns a copy.
func (r *Renderer) setIndex(firstGID uint32) int {
	for i := range r.m.Sets {
		if r.m.Sets[i].FirstGID == firstGID {
			return i
		}
	}
	return -1
}

// DebugTint is a colour for a collision layer, so a game can prove that what it
// draws and what it collides with came from the same map.
func DebugTint(c color.RGBA) ebiten.ColorScale {
	var s ebiten.ColorScale
	s.ScaleWithColor(c)
	return s
}
