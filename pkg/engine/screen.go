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
type Screen struct {
	// W, H are the logical dimensions in pixels.
	W, H int
	// Buf is the canvas every module draws into. It is created on the first
	// frame, because Ebiten images may only be allocated once the game runs.
	Buf *ebiten.Image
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

// ensure allocates the canvas. Called by the engine once, inside the loop.
func (s *Screen) ensure() {
	if s.Buf == nil && s.W > 0 && s.H > 0 {
		s.Buf = ebiten.NewImage(s.W, s.H)
	}
}

// Clear paints the canvas with the background colour.
func (s *Screen) Clear() {
	s.ensure()
	if s.Buf == nil {
		return
	}
	if s.Background == nil {
		s.Buf.Clear()
		return
	}
	s.Buf.Fill(s.Background)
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
func (s *Screen) Present(dst *ebiten.Image) {
	s.ensure()

	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	s.Scale, s.OffsetX, s.OffsetY = FitCanvas(s.W, s.H, dw, dh)

	if s.Buf == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.Filter = ebiten.FilterNearest
	op.GeoM.Scale(float64(s.Scale), float64(s.Scale))
	// The fractional camera offset is scaled with the canvas: it is a distance
	// on the canvas, and the canvas grows by Scale. Nearest filtering then
	// rounds it to a device pixel, which is the whole point.
	op.GeoM.Translate(float64(s.OffsetX)+s.OffX*float64(s.Scale), float64(s.OffsetY)+s.OffY*float64(s.Scale))
	dst.DrawImage(s.Buf, op)
}

// ToLogical converts a window-space point into logical canvas coordinates.
// Points outside the canvas are returned as-is, so callers can test bounds.
func (s *Screen) ToLogical(windowX, windowY int) (int, int) {
	if s.Scale <= 0 {
		return windowX, windowY
	}
	return (windowX - s.OffsetX) / s.Scale, (windowY - s.OffsetY) / s.Scale
}
