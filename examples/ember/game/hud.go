package game

// HUD for Ember Ring: six hearts, four fire charges, the encounter's name and a
// banner. Everything is drawn with the same pixel font the other demos use, at
// 480x270, so nothing here needs a layout pass.

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/text"
)

type textFont = text.Font

func loadFont(path string) (*text.Font, error) { return text.LoadFile(path, 11) }

// drawDot is one spark or one HUD pip: a filled circle with no texture.
func drawDot(dst *ebiten.Image, x, y, r float64, c color.RGBA) {
	if r < 0.4 {
		return
	}
	vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, false)
}

func (w *World) drawHUD(dst *ebiten.Image) {
	// Hearts: filled for what is left, a dim ring for what is gone.
	for i := 0; i < playerHP; i++ {
		x := 10 + float64(i)*11
		if i < w.p.hp {
			drawDot(dst, x, 12, 3.4, color.RGBA{236, 96, 74, 255})
			drawDot(dst, x, 12, 1.6, color.RGBA{255, 196, 168, 255})
		} else {
			drawDot(dst, x, 12, 3.4, color.RGBA{54, 44, 44, 255})
		}
	}

	// Fire charges: a bright coal for each one in hand, a hollow one while it
	// recharges. The player reads "how much light do I have left" at a glance.
	for i := 0; i < fireCount; i++ {
		x := 10 + float64(i)*11
		y := 26.0
		if i < w.p.charges {
			drawDot(dst, x, y, 3.4, color.RGBA{255, 122, 47, 255})
			drawDot(dst, x, y, 1.5, color.RGBA{255, 232, 186, 255})
		} else {
			drawDot(dst, x, y, 3.4, color.RGBA{56, 40, 32, 255})
		}
	}
	if w.p.charges < fireCount {
		k := w.p.chargeT / fireRecharge
		vector.DrawFilledRect(dst, 8, 32, float32(46*k), 1.5, color.RGBA{255, 122, 47, 200}, false)
	}

	// Clock and kill count, right aligned.
	clock := fmt.Sprintf("%02d:%02d", int(w.clock)/60, int(w.clock)%60)
	w.face.DrawAlign(dst, clock, viewW-10, 7, text.Right, color.RGBA{214, 204, 190, 255})
	w.face.DrawAlign(dst, fmt.Sprintf("%d", w.kills), viewW-10, 20, text.Right, color.RGBA{150, 140, 128, 255})

	// Banner: the wave title and the tutorial line.
	if w.bannerT > 0 && w.banner != "" {
		a := math.Min(1, w.bannerT*2)
		c := color.RGBA{255, 226, 186, uint8(230 * a)}
		w.face.DrawCentered(dst, w.banner, viewW/2, 74, c)
	}

	switch w.state {
	case stateDead:
		overlay(dst, 120)
		w.face.DrawCentered(dst, i18n.T("ember.dead.title"), viewW/2, 116, color.RGBA{255, 150, 110, 255})
		w.face.DrawCentered(dst, i18n.T("ember.dead.line"), viewW/2, 134, color.RGBA{220, 210, 198, 220})
	case stateWon:
		overlay(dst, 150)
		w.face.DrawCentered(dst, i18n.T("ember.won.title"), viewW/2, 112, color.RGBA{255, 226, 186, 255})
		w.face.DrawCentered(dst, i18n.T("ember.won.line", int(w.clock), w.kills), viewW/2, 132, color.RGBA{200, 192, 180, 220})
	}
}

// drawTitle is the gate: the name, one line of what this is, and the key that
// starts it. No menu tree — phase one has one thing to start.
func (w *World) drawTitle(dst *ebiten.Image) {
	overlay(dst, 190)
	w.face.DrawCentered(dst, i18n.T("ember.title"), viewW/2, 78, color.RGBA{255, 214, 150, 255})
	w.face.DrawCentered(dst, i18n.T("ember.tagline"), viewW/2, 100, color.RGBA{214, 200, 184, 235})
	w.face.DrawCentered(dst, i18n.T("ember.controls"), viewW/2, 144, color.RGBA{168, 158, 148, 235})
	a := 0.45 + 0.55*float64(int(w.titleT*2)%2)
	w.face.DrawCentered(dst, i18n.T("ember.start"), viewW/2, 176, color.RGBA{255, 236, 200, uint8(255 * a)})
	w.face.DrawCentered(dst, i18n.T("ember.esc"), viewW/2, 196, color.RGBA{130, 124, 118, 220})
}

func overlay(dst *ebiten.Image, a uint8) {
	vector.DrawFilledRect(dst, 0, 0, viewW, viewH, color.RGBA{8, 6, 10, a}, false)
}
