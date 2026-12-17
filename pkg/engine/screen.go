package engine

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// Screen owns the fixed-size logical canvas and blits it to the real window
// with an integer scale factor, centred, leaving black bars when the window
// aspect does not match.
//
// Integer scaling is what keeps 480x270 pixel art from turning into mush: a
// 3x scale maps exactly one logical pixel to a 3x3 block of real pixels, with
// no half-pixel sampling anywhere.
//
// There are two layers, and the split exists for one reason: they want different
// rounding. The world is drawn at whole canvas pixels and then slid by a
// fraction of one (OffX/OffY), which is what makes a continuous camera stop
// stepping — but that fraction, scaled up, lands on whole *device* pixels, so a
// letter of text sitting on the same sheet wobbles by one device pixel every
// time the fraction crosses a boundary. Text cannot be stabilised by moving it
// half a canvas pixel; it has to not move at all.
//
// So: Buf is the world layer, and it takes the fractional slide. UI is the
// interface layer — text, HUD, menus — and it snaps to whole canvas pixels,
// which at integer scale is exactly a whole block of device pixels. The two are
// composited for capture (Compose) and drawn separately on the way to the window
// (Present), which also means a post-process applied to Buf cannot reach the
// HUD: Bloom brightens the frame, not the numbers on it.
type Screen struct {
	// W, H are the logical dimensions in pixels.
	W, H int
	// Buf is the world layer: the canvas every module draws into. It is created
	// on the first frame, because Ebiten images may only be allocated once the
	// game runs.
	Buf *ebiten.Image
	// UI is the interface layer, drawn over Buf but rounded to whole pixels. It
	// is cleared to transparent every frame, so a game that never touches it
	// pays nothing but one clear.
	UI *ebiten.Image
	// flat is Buf and UI composited: what a photograph of the frame contains,
	// and what Buffer returns. Present does not use it — it draws the two layers
	// apart so the world can still slide by a fraction.
	flat *ebiten.Image
	// Scale is the integer factor used by the last Present call.
	Scale int
	// OffsetX, OffsetY is where the canvas landed inside the window.
	OffsetX, OffsetY int
	// OffX, OffY translate the canvas by a fraction of a logical pixel when it
	// is presented. It is how a camera that moves continuously stops looking
	// like it moves in steps: the renderer keeps whole pixels, the presenter
	// moves the picture by the remainder. With nearest filtering and an integer
	// scale the fraction lands on whole device pixels, so a third of a canvas
	// pixel at 3x is smooth motion and not a blurred picture.
	OffX, OffY float64
	// Background clears the canvas each frame.
	Background color.Color
}

// NewScreen describes a logical canvas of w x h pixels. No GPU resource is
// allocated until the first frame.
func NewScreen(w, h int) *Screen {
	if w <= 0 {
		w = 480
	}
	if h <= 0 {
		h = 270
	}
	return &Screen{
		W:          w,
		H:          h,
		Background: color.RGBA{R: 18, G: 16, B: 22, A: 255},
	}
}

// ensure allocates the canvases. Called by the engine once, inside the loop.
func (s *Screen) ensure() {
	if s.W <= 0 || s.H <= 0 {
		return
	}
	if s.Buf == nil {
		s.Buf = ebiten.NewImage(s.W, s.H)
	}
	if s.UI == nil {
		s.UI = ebiten.NewImage(s.W, s.H)
	}
	if s.flat == nil {
		s.flat = ebiten.NewImage(s.W, s.H)
	}
}

// Clear paints the world layer with the background colour and empties the
// interface layer. The UI layer starts transparent on purpose: it is drawn over
// the world, so anything opaque in it would be a black rectangle over the room.
func (s *Screen) Clear() {
	s.ensure()
	if s.Buf == nil {
		return
	}
	if s.Background == nil {
		s.Buf.Clear()
	} else {
		s.Buf.Fill(s.Background)
	}
	if s.UI != nil {
		s.UI.Clear()
	}
}

// World and Interface name the two layers a module can draw into. They are
// aliases for Buf and UI so that a call site can say what it means: sparks and
// geometry go to World, a counter or a title goes to Interface.
func (s *Screen) World() *ebiten.Image     { s.ensure(); return s.Buf }
func (s *Screen) Interface() *ebiten.Image { s.ensure(); return s.UI }

// Compose flattens both layers into one canvas-sized image: the frame as a
// player sees it, with the world at whole pixels and the interface on top.
//
// A capture wants this, a movie recorder wants this, and the window does not:
// Present needs the layers apart to slide only one of them.
func (s *Screen) Compose() *ebiten.Image {
	s.ensure()
	if s.flat == nil {
		return nil
	}
	if s.Background == nil {
		s.flat.Clear()
	} else {
		s.flat.Fill(s.Background)
	}
	if s.Buf != nil {
		s.flat.DrawImage(s.Buf, nil)
	}
	if s.UI != nil {
		s.flat.DrawImage(s.UI, nil)
	}
	return s.flat
}

// FitCanvas computes the largest integer scale that fits a canvas inside an
// outside area, plus the centring offset. It is pure, so it is unit tested
// without a graphics context.
func FitCanvas(canvasW, canvasH, outsideW, outsideH int) (scale, offsetX, offsetY int) {
	if canvasW <= 0 || canvasH <= 0 {
		return 1, 0, 0
	}
	scale = outsideW / canvasW
	if sy := outsideH / canvasH; sy < scale {
		scale = sy
	}
	if scale < 1 {
		scale = 1
	}
	offsetX = (outsideW - canvasW*scale) / 2
	offsetY = (outsideH - canvasH*scale) / 2
	return scale, offsetX, offsetY
}

// ScaleFor returns the largest integer scale that fits the canvas inside an
// outside area. It never returns less than 1.
func (s *Screen) ScaleFor(outsideW, outsideH int) int {
	scale, _, _ := FitCanvas(s.W, s.H, outsideW, outsideH)
	return scale
}

// Present blits the logical canvas into dst, centred, with an integer scale.
//
// The world layer takes the fractional offset; the interface layer takes the
// integer one only. That single difference is why a moving camera no longer
// makes the HUD shiver: the letters land on the same device pixels every frame
// while the room slides underneath them.
func (s *Screen) Present(dst *ebiten.Image) {
	s.ensure()

	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	s.Scale, s.OffsetX, s.OffsetY = FitCanvas(s.W, s.H, dw, dh)

	if s.Buf == nil || s.Scale <= 0 {
		return
	}
	// The canvas does not cover the window, and when the world slides by a
	// fraction there is a sliver at one edge that no layer drew into. Filling
	// first makes that sliver the letterbox colour instead of last frame's
	// leftovers.
	if s.Background != nil {
		dst.Fill(s.Background)
	}
	world := &ebiten.DrawImageOptions{}
	world.Filter = ebiten.FilterNearest
	world.GeoM.Scale(float64(s.Scale), float64(s.Scale))
	tx, ty := s.LayerOffset(true)
	world.GeoM.Translate(tx, ty)
	dst.DrawImage(s.Buf, world)

	if s.UI == nil {
		return
	}
	ui := &ebiten.DrawImageOptions{}
	ui.Filter = ebiten.FilterNearest
	ui.GeoM.Scale(float64(s.Scale), float64(s.Scale))
	tx, ty = s.LayerOffset(false)
	ui.GeoM.Translate(tx, ty)
	dst.DrawImage(s.UI, ui)
}

// LayerOffset is where one layer lands inside the window, in device pixels,
// before the integer scale is applied — the presenter's whole policy in one
// function, so it can be asserted without a window.
//
// fractional=false is the interface layer: the integer centring offset and
// nothing else, so its pixels land on the same device pixels every frame.
//
// fractional=true is the world layer: the centring offset plus the camera's
// sub-pixel remainder, scaled by Scale because the remainder is a distance on
// the canvas and the canvas is Scale times bigger on screen. Nearest filtering
// then rounds that to a whole device pixel, so the frame slides by at most one
// device pixel at a time and never blurs.
func (s *Screen) LayerOffset(fractional bool) (x, y float64) {
	scale := float64(s.Scale)
	x, y = float64(s.OffsetX), float64(s.OffsetY)
	if fractional {
		x += s.OffX * scale
		y += s.OffY * scale
	}
	return x, y
}

// ToLogical converts a window-space point into logical canvas coordinates.
// Points outside the canvas are returned as-is, so callers can test bounds.
func (s *Screen) ToLogical(windowX, windowY int) (int, int) {
	if s.Scale <= 0 {
		return windowX, windowY
	}
	return (windowX - s.OffsetX) / s.Scale, (windowY - s.OffsetY) / s.Scale
}
