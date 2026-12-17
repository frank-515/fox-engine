package engine

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// Screen owns the fixed-size logical canvas and blits it to the real window,
// centred, leaving bars when the window aspect does not match.
//
// The scale is a choice, not a law (see Style). StylePixel — the zero value and
// therefore the behaviour every earlier program had — scales by whole numbers,
// because that is what keeps 480x270 pixel art from turning into mush: a 3x
// scale maps exactly one logical pixel to a 3x3 block of real pixels, with no
// half-pixel sampling anywhere. StyleSmooth scales by whatever fits and samples
// linearly, which is what a painted or vector or shaded-3D canvas needs: it is
// already drawn at the resolution it wants, and the window rarely divides it
// evenly.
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
	// Style picks integer-and-nearest or fractional-and-linear. Zero is
	// StylePixel, so the picture does not change unless a program asks.
	Style Style
	// Filter overrides the sampling of the final present. FilterAuto (the zero
	// value) follows Style; the explicit values let a game mix the two.
	Filter TextureFilter
	// Scale is the whole-number factor used by the last Present call. Under
	// StyleSmooth it is ScaleF rounded, kept for callers that count pixels.
	Scale int
	// ScaleF is the exact factor of the last Present: fractional under
	// StyleSmooth, identical to Scale under StylePixel.
	ScaleF float64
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

	// presented records that Present has run, so LayerOffset can tell "the
	// origin is 0,0" from "nobody has laid the picture out yet".
	presented bool
	// originX, originY is where the canvas landed inside the window, in device
	// pixels and without rounding: under StyleSmooth the centring itself falls
	// between pixels.
	originX, originY float64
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
// without a graphics context. This is StylePixel's arithmetic; StyleSmooth uses
// FitCanvasFloat, and both are pure for the same reason.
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

// FitCanvasFloat computes the largest fractional scale that fits a canvas inside
// an outside area, plus the centring offset. It is what StyleSmooth presents
// with: a 1280x720 canvas in a 1600x1000 window is 1.25x, which no integer
// scheme can express without either bars or cropping.
//
// The scale is capped at 1 on the low side for the same reason FitCanvas floors
// at 1: a window smaller than the canvas should crop a little, not turn the
// picture into an illegible speck. It is not floored to whole numbers anywhere.
func FitCanvasFloat(canvasW, canvasH, outsideW, outsideH int) (scale, offsetX, offsetY float64) {
	if canvasW <= 0 || canvasH <= 0 {
		return 1, 0, 0
	}
	if outsideW <= 0 || outsideH <= 0 {
		return 1, 0, 0
	}
	scale = float64(outsideW) / float64(canvasW)
	if sy := float64(outsideH) / float64(canvasH); sy < scale {
		scale = sy
	}
	if scale < 1 {
		scale = 1
	}
	offsetX = (float64(outsideW) - float64(canvasW)*scale) / 2
	offsetY = (float64(outsideH) - float64(canvasH)*scale) / 2
	return scale, offsetX, offsetY
}

// ScaleFor returns the largest integer scale that fits the canvas inside an
// outside area. It never returns less than 1.
func (s *Screen) ScaleFor(outsideW, outsideH int) int {
	scale, _, _ := FitCanvas(s.W, s.H, outsideW, outsideH)
	return scale
}

// SampleFilter is the sampling the final present uses, resolved: an explicit
// Filter wins, otherwise Style decides. A game that draws its own full-screen
// layer can call this so its own sampling agrees with the presenter's.
func (s *Screen) SampleFilter() ebiten.Filter {
	switch s.Filter {
	case FilterNearest:
		return ebiten.FilterNearest
	case FilterLinear:
		return ebiten.FilterLinear
	}
	if s.Style == StyleSmooth {
		return ebiten.FilterLinear
	}
	return ebiten.FilterNearest
}

// Present blits the logical canvas into dst, centred.
//
// StylePixel scales by whole numbers: the world layer takes the fractional
// offset, the interface layer takes the integer one only, and nearest sampling
// lands that fraction on a whole device pixel — which is why a moving camera
// glides without the HUD shivering.
//
// StyleSmooth scales by whatever fits and samples linearly. The layers still
// keep their roles (the world may slide by a fraction, the interface does not),
// but nothing is rounded on the way out: there is no whole device pixel for a
// fraction to land on.
func (s *Screen) Present(dst *ebiten.Image) {
	s.ensure()

	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	if s.Style == StyleSmooth {
		s.ScaleF, s.originX, s.originY = FitCanvasFloat(s.W, s.H, dw, dh)
		s.Scale = int(s.ScaleF + 0.5)
		s.OffsetX, s.OffsetY = int(s.originX+0.5), int(s.originY+0.5)
	} else {
		s.Scale, s.OffsetX, s.OffsetY = FitCanvas(s.W, s.H, dw, dh)
		s.ScaleF = float64(s.Scale)
		s.originX, s.originY = float64(s.OffsetX), float64(s.OffsetY)
	}
	s.presented = true

	if s.Buf == nil || s.ScaleF <= 0 {
		return
	}
	// The canvas does not cover the window, and when the world slides by a
	// fraction there is a sliver at one edge that no layer drew into. Filling
	// first makes that sliver the letterbox colour instead of last frame's
	// leftovers.
	if s.Background != nil {
		dst.Fill(s.Background)
	}
	filter := s.SampleFilter()
	world := &ebiten.DrawImageOptions{Filter: filter}
	world.GeoM.Scale(s.ScaleF, s.ScaleF)
	tx, ty := s.LayerOffset(true)
	world.GeoM.Translate(tx, ty)
	dst.DrawImage(s.Buf, world)

	if s.UI == nil {
		return
	}
	ui := &ebiten.DrawImageOptions{Filter: filter}
	ui.GeoM.Scale(s.ScaleF, s.ScaleF)
	tx, ty = s.LayerOffset(false)
	ui.GeoM.Translate(tx, ty)
	dst.DrawImage(s.UI, ui)
}

// LayerOffset is where one layer lands inside the window, in device pixels — the
// presenter's whole policy in one function, so it can be asserted without a
// window.
//
// fractional=false is the interface layer: the centring offset and nothing else,
// so its pixels land on the same device pixels every frame.
//
// fractional=true is the world layer: the centring offset plus the camera's
// sub-pixel remainder, scaled by the present scale because the remainder is a
// distance on the canvas and the canvas is that many times bigger on screen.
// Under StylePixel, nearest sampling then rounds that to a whole device pixel, so
// the frame slides by at most one device pixel at a time and never blurs.
func (s *Screen) LayerOffset(fractional bool) (x, y float64) {
	scale := s.ScaleF
	if scale <= 0 {
		scale = float64(s.Scale)
	}
	if s.presented {
		x, y = s.originX, s.originY
	} else {
		// Before the first Present there is no layout yet; the fields a caller
		// may have set by hand are the best answer available.
		x, y = float64(s.OffsetX), float64(s.OffsetY)
		if scale <= 0 {
			scale = 1
		}
	}
	if fractional {
		x += s.OffX * scale
		y += s.OffY * scale
	}
	return x, y
}

// ToLogical converts a window-space point into logical canvas coordinates.
// Points outside the canvas are returned as-is, so callers can test bounds. The
// scale is fractional under StyleSmooth, so the result is floored rather than
// truncated: a click one pixel left of the canvas must not read as column 0.
func (s *Screen) ToLogical(windowX, windowY int) (int, int) {
	scale := s.ScaleF
	if scale <= 0 {
		scale = float64(s.Scale)
	}
	if scale <= 0 {
		return windowX, windowY
	}
	ox, oy := s.OffsetX, s.OffsetY
	if s.presented {
		ox, oy = int(s.originX), int(s.originY)
	}
	return floorDiv(windowX-ox, scale), floorDiv(windowY-oy, scale)
}

// floorDiv divides and rounds towards negative infinity, which is what a pixel
// coordinate means: window pixel 3 of a 2.5x present is canvas pixel 1, not 1.2
// truncated for one sign and floored for the other.
func floorDiv(v int, scale float64) int {
	f := float64(v) / scale
	i := int(f)
	if f < float64(i) {
		i--
	}
	return i
}
