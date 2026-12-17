package game

// HUD for Ember Ring: six hearts, four fire charges, the encounter's name and a
// banner. Everything is drawn with the same pixel font the other demos use, at
// 480x270, so nothing here needs a layout pass.

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/text"
)

type textFont = text.Font

func loadFont(path string) (*text.Font, error) {
	// A shipped .app has cwd "/", so the repo-relative font path that a checkout
	// uses cannot be the only answer. `make app` puts the face in
	// Contents/Resources/fonts and this finds it beside the binary.
	if _, err := os.Stat(path); err != nil {
		if exe, eerr := os.Executable(); eerr == nil {
			cand := filepath.Join(filepath.Dir(exe), "..", "Resources", "fonts", filepath.Base(path))
			if _, serr := os.Stat(cand); serr == nil {
				path = cand
			}
		}
	}
	// 12 is the design size of Fusion Pixel 12px. At 11 the outline is scaled
	// by 11/12 and every CJK edge lands between two pixels, so the shaper's
	// antialiasing turns 汉字 into grey mush; at the design size the outlines
	// sit on the grid and rasterise as solid pixels.
	// A 1px dark edge: this text sits on a lit, mottled floor, and a glyph with
	// no separation behind it reads as blur even when it is pixel-perfect.
	f, err := text.LoadFile(path, 12)
	if err == nil {
		f.Shadow = color.RGBA{0, 0, 0, 190}
	}
	return f, err
}

// drawDot is one spark or one HUD pip: a filled circle with no texture.
func drawDot(dst *ebiten.Image, x, y, r float64, c color.RGBA) {
	if r < 0.4 {
		return
	}
	vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, false)
}

// paint is a fill colour as the vector package wants it.
func paint(c color.Color) *vector.DrawPathOptions {
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(c)
	return op
}

// drawGem is one HUD pip: a diamond with a dark rim and a bright core. A plain
// dot at 480x270 upscales into a blob; the facet is what makes six of them read
// as six separate things at a glance.
func drawGem(dst *ebiten.Image, cx, cy, r float64, rim, fill, spark color.RGBA) {
	path := &vector.Path{}
	path.MoveTo(float32(cx), float32(cy-r))
	path.LineTo(float32(cx+r*0.82), float32(cy))
	path.LineTo(float32(cx), float32(cy+r))
	path.LineTo(float32(cx-r*0.82), float32(cy))
	path.Close()
	vector.FillPath(dst, path, nil, paint(rim))
	inner := &vector.Path{}
	inner.MoveTo(float32(cx), float32(cy-r*0.62))
	inner.LineTo(float32(cx+r*0.52), float32(cy))
	inner.LineTo(float32(cx), float32(cy+r*0.62))
	inner.LineTo(float32(cx-r*0.52), float32(cy))
	inner.Close()
	vector.FillPath(dst, inner, nil, paint(fill))
	drawDot(dst, cx-r*0.28, cy-r*0.22, r*0.20, spark)
}

func (w *World) drawHUD(dst *ebiten.Image) {
	// Hearts: a lit gem for what is left, a dead socket for what is gone.
	for i := 0; i < w.tu.hp; i++ {
		x := 11 + float64(i)*12
		if i < w.p.hp {
			drawGem(dst, x, 12, 4.4,
				color.RGBA{90, 26, 24, 255},
				color.RGBA{232, 86, 66, 255},
				color.RGBA{255, 214, 190, 255})
		} else {
			drawGem(dst, x, 12, 4.4,
				color.RGBA{30, 26, 28, 255},
				color.RGBA{52, 44, 46, 255},
				color.RGBA{0, 0, 0, 0})
		}
	}

	// Fire charges: a burning coal per charge in hand, a cold socket otherwise.
	// The halo is drawn first and wide, so a full rack glows and an empty one is
	// just grey — "how much light do I have left" is answerable from the corner
	// of the eye.
	for i := 0; i < w.tu.charges; i++ {
		x := 11 + float64(i)*12
		y := 27.0
		if i < w.p.charges {
			drawDot(dst, x, y, 6.0, color.RGBA{120, 42, 12, 90})
			drawDot(dst, x, y, 3.6, color.RGBA{38, 18, 12, 255})
			drawDot(dst, x, y, 3.0, color.RGBA{252, 122, 44, 255})
			drawDot(dst, x, y-0.6, 1.4, color.RGBA{255, 236, 194, 255})
		} else {
			drawDot(dst, x, y, 3.6, color.RGBA{34, 26, 22, 255})
			drawDot(dst, x, y, 2.2, color.RGBA{54, 42, 34, 255})
		}
	}
	if w.p.charges < fireCount {
		k := w.p.chargeT / fireRecharge
		vector.DrawFilledRect(dst, 8, 33, float32(46*k), 1.6, color.RGBA{255, 122, 47, 210}, false)
	}

	// Fire form: one chip under the charges, naming the shape the next throw
	// makes. Two words is all the space the corner has, and the banner repeats the
	// name for a second when it changes.
	form := i18n.T(fireForms[w.p.form%len(fireForms)].key)
	w.face.Draw(dst, form, 10, 36, color.RGBA{214, 176, 132, 220})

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
		w.face.DrawCentered(dst, i18n.T("ember.dead.title"), viewW/2, 112, color.RGBA{255, 150, 110, 255})
		w.face.DrawCentered(dst, i18n.T("ember.dead.line"), viewW/2, 130, color.RGBA{220, 210, 198, 220})
		if l := modLine(w.mods); l != "" {
			w.face.DrawCentered(dst, l, viewW/2, 146, color.RGBA{150, 140, 128, 210})
		}
		if w.lastReplay != "" {
			w.face.DrawCentered(dst, i18n.T("ember.replay.saved"), viewW/2, 162,
				color.RGBA{255, 200, 140, 200})
		}
		w.drawRecord(dst, 180)
	case stateWon:
		overlay(dst, 150)
		w.face.DrawCentered(dst, i18n.T("ember.won.title"), viewW/2, 112, color.RGBA{255, 226, 186, 255})
		w.face.DrawCentered(dst, i18n.T("ember.won.line", int(w.clock), w.kills), viewW/2, 132, color.RGBA{200, 192, 180, 220})
		w.drawRecord(dst, 152)
	}
}

// drawTitle is the gate: the name, one line of what this is, and the key that
// starts it. No menu tree — phase one has one thing to start.
func (w *World) drawTitle(dst *ebiten.Image) {
	overlay(dst, 190)
	w.face.DrawCentered(dst, i18n.T("ember.title"), viewW/2, 66, color.RGBA{255, 214, 150, 255})
	w.face.DrawCentered(dst, i18n.T("ember.tagline"), viewW/2, 86, color.RGBA{214, 200, 184, 235})
	// The room is chosen here, while you can see it. The name and the one line of
	// what it asks of you are the whole level select: three rooms need three lines,
	// not a menu.
	w.face.DrawCentered(dst, i18n.T(arenaName(w.arenaIdx)), viewW/2, 108,
		color.RGBA{255, 196, 132, 240})
	w.face.DrawCentered(dst, i18n.T(arenaBlurb(w.arenaIdx)), viewW/2, 124,
		color.RGBA{176, 166, 154, 225})
	w.face.DrawCentered(dst, i18n.T("ember.arena.pick"), viewW/2, 140,
		color.RGBA{132, 124, 118, 210})
	if l := modLine(w.mods); l != "" {
		w.face.DrawCentered(dst, l, viewW/2, 118, color.RGBA{255, 196, 132, 230})
	}
	if w.opts.Daily != "" {
		w.face.DrawCentered(dst, i18n.T("ember.daily", w.opts.Daily), viewW/2, 132,
			color.RGBA{150, 140, 128, 210})
	}
	if w.opts.tracksRecords() {
		if w.book.Runs == 0 {
			w.face.DrawCentered(dst, i18n.T("ember.rec.none"), viewW/2, 166, color.RGBA{140, 132, 124, 225})
		} else {
			w.face.DrawCentered(dst, i18n.T("ember.rec.line",
				clockText(w.book.BestTime), w.book.BestKills, w.book.Runs, w.book.Wins), viewW/2, 166,
				color.RGBA{150, 142, 132, 230})
		}
	}
	w.face.DrawCentered(dst, i18n.T("ember.controls"), viewW/2, 152, color.RGBA{168, 158, 148, 235})
	a := 0.45 + 0.55*float64(int(w.titleT*2)%2)
	w.face.DrawCentered(dst, i18n.T("ember.start"), viewW/2, 180, color.RGBA{255, 236, 200, uint8(255 * a)})
	w.face.DrawCentered(dst, i18n.T("ember.esc"), viewW/2, 198, color.RGBA{130, 124, 118, 220})
}

// drawRecord prints the book: the best run and how many have been played. On
// the screen right after a run that beat something, the line above it already
// says "new record", so this is the number that just changed.
func (w *World) drawRecord(dst *ebiten.Image, y float64) {
	c := color.RGBA{150, 142, 132, 225}
	if w.book.Runs == 0 {
		w.face.DrawCentered(dst, i18n.T("ember.rec.none"), viewW/2, y, c)
		return
	}
	w.face.DrawCentered(dst, i18n.T("ember.rec.line",
		clockText(w.book.BestTime), w.book.BestKills, w.book.Runs, w.book.Wins), viewW/2, y, c)
	if w.newBest {
		w.face.DrawCentered(dst, i18n.T("ember.rec.new"), viewW/2, y+16,
			color.RGBA{255, 214, 140, 240})
	}
}

// clockText is mm:ss, the same shape as the corner clock, so the record line and
// the HUD cannot disagree about how a duration is written.
func clockText(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", int(sec)/60, int(sec)%60)
}

func overlay(dst *ebiten.Image, a uint8) {
	vector.DrawFilledRect(dst, 0, 0, viewW, viewH, color.RGBA{8, 6, 10, a}, false)
}
