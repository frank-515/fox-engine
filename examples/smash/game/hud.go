package game

// The interface layer: crosshair, counters, banners, and every menu page
// (title, settings, credits, level select, result, game over, pause). All text
// goes through w.tr so the ten locales render from the same drawing code;
// everything draws in logical 480x270 pixels onto the engine's UI layer, so it
// never inherits the camera's sub-pixel motion.

import (
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/text"
)

var (
	colIvory  = color.RGBA{248, 246, 238, 255}
	colGold   = color.RGBA{255, 208, 118, 255}
	colRed    = color.RGBA{255, 110, 96, 255}
	colCyan   = color.RGBA{150, 232, 255, 255}
	colGreen  = color.RGBA{150, 240, 190, 255}
	colInk    = color.RGBA{14, 16, 24, 255}
	colScrim  = color.RGBA{8, 10, 18, 110}
	colScrim2 = color.RGBA{8, 10, 18, 118}
	colGoldC  = color.RGBA{255, 208, 118, 255}
	colSilver = color.RGBA{206, 214, 226, 255}
	colBronze = color.RGBA{214, 150, 96, 255}
	colLock   = color.RGBA{96, 100, 116, 255}
)

func withA(c color.RGBA, a float64) color.RGBA {
	c.A = uint8(clamp01(a) * 255)
	return c
}

func fillRect(dst *ebiten.Image, x, y, w, h float64, c color.RGBA) {
	if c.A == 0 || w <= 0 || h <= 0 {
		return
	}
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), float32(h), premul(c), false)
}

// premul scales RGB by alpha: ebiten's vector brush multiplies its white
// texture by the colour, so a straight-alpha RGBA would come out over-bright.
func premul(c color.RGBA) color.RGBA {
	a := float64(c.A) / 255.0
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), c.A}
}

func strokeRect(dst *ebiten.Image, x, y, w, h, t float64, c color.RGBA) {
	fillRect(dst, x, y, w, t, c)
	fillRect(dst, x, y+h-t, w, t, c)
	fillRect(dst, x, y, t, h, c)
	fillRect(dst, x+w-t, y, t, h, c)
}

func drawStr(dst *ebiten.Image, f *text.Font, s string, x, y float64, c color.RGBA, align int) {
	if f == nil || len(s) == 0 {
		return
	}
	if align == 1 {
		tw, _ := f.Measure(s)
		x -= tw / 2
	} else if align == 2 {
		tw, _ := f.Measure(s)
		x -= tw
	}
	f.Draw(dst, s, x, y, c)
}

func (w *World) bigFont() *text.Font {
	if w.big != nil {
		return w.big
	}
	return w.font
}

// fitFont picks the 24px face when s fits maxW and falls back to the 12px
// face otherwise: long translations (Einstellungen, Configurações, …) then
// stay inside their button instead of overflowing.
func (w *World) fitFont(s string, maxW float64) *text.Font {
	if f := w.bigFont(); f != nil {
		if tw, _ := f.Measure(s); tw <= maxW {
			return f
		}
	}
	return w.font
}

func medalColor(m int) color.RGBA {
	switch m {
	case 3:
		return colGoldC
	case 2:
		return colSilver
	case 1:
		return colBronze
	}
	return colLock
}

// medalName is the localized medal name ("" for no medal).
func (w *World) medalName(m int) string {
	if m <= 0 {
		return ""
	}
	return w.tr("medal." + itoa(clampInt(m, 1, 3)))
}

// wrapLines breaks s into lines of at most maxW logical pixels: explicit
// newlines start new paragraphs, Latin text breaks on spaces where possible,
// CJK text breaks between characters.
func wrapLines(f *text.Font, s string, maxW float64) []string {
	if f == nil {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		runes := []rune(para)
		start := 0
		for start < len(runes) {
			end := start
			lastSpace := -1
			for end < len(runes) {
				tw, _ := f.Measure(string(runes[start : end+1]))
				if tw > maxW && end > start {
					break
				}
				if runes[end] == ' ' {
					lastSpace = end
				}
				end++
			}
			if end < len(runes) && lastSpace > start {
				out = append(out, string(runes[start:lastSpace]))
				start = lastSpace + 1
				continue
			}
			out = append(out, string(runes[start:end]))
			start = end
		}
	}
	return out
}

func (w *World) drawHUD(dst *ebiten.Image) {
	flashK := float64(clampInt(w.settings.Flash, 0, 100)) / 100
	// The flashes sit between the corridor and the text: white for a shatter
	// chain, red for a crash, gold for a shield taking the hit. The flash
	// intensity setting scales all of them together.
	wf := w.whiteFlash * flashK
	hf := w.hitFlash * flashK
	sf := w.shieldFlash * flashK
	if wf > 0.01 {
		fillRect(dst, 0, 0, viewW, viewH, color.RGBA{255, 252, 245, uint8(clamp01(wf*0.55) * 255)})
	}
	if hf > 0.01 {
		a := clamp01(hf)
		fillRect(dst, 0, 0, viewW, viewH, color.RGBA{255, 60, 44, uint8(a * 0.13 * 255)})
		fillRect(dst, 0, 0, 42, viewH, color.RGBA{255, 40, 30, uint8(a * 0.24 * 255)})
		fillRect(dst, viewW-42, 0, 42, viewH, color.RGBA{255, 40, 30, uint8(a * 0.24 * 255)})
		fillRect(dst, 0, 0, viewW, 24, color.RGBA{255, 40, 30, uint8(a * 0.30 * 255)})
		fillRect(dst, 0, viewH-24, viewW, 24, color.RGBA{255, 40, 30, uint8(a * 0.30 * 255)})
		fillRect(dst, 0, 0, 16, viewH, color.RGBA{255, 40, 30, uint8(a * 0.40 * 255)})
		fillRect(dst, viewW-16, 0, 16, viewH, color.RGBA{255, 40, 30, uint8(a * 0.40 * 255)})
		fillRect(dst, 0, 0, viewW, 10, color.RGBA{255, 40, 30, uint8(a * 0.46 * 255)})
		fillRect(dst, 0, viewH-10, viewW, 10, color.RGBA{255, 40, 30, uint8(a * 0.46 * 255)})
	}
	if sf > 0.01 {
		fillRect(dst, 0, 0, viewW, 12, withA(colGold, sf*0.55))
		fillRect(dst, 0, viewH-12, viewW, 12, withA(colGold, sf*0.55))
	}
	switch w.state {
	case stateRun:
		if !w.paused {
			w.drawRunHUD(dst)
		}
	case stateTitle:
		w.drawTitleHUD(dst)
	case stateSelect:
		w.drawSelectHUD(dst)
	case stateResult:
		w.drawResultHUD(dst)
	case stateOver:
		w.drawOverHUD(dst)
	case stateSettings:
		w.drawSettingsHUD(dst)
	case stateCredits:
		w.drawCreditsHUD(dst)
	}
	if w.paused && w.state == stateRun {
		w.drawPauseHUD(dst)
	}
}

// -- in-run HUD ---------------------------------------------------------------

func (w *World) runLeftLines() (string, string) {
	st := w.zoneName(w.currentStyle())
	switch w.mode {
	case modeCampaign:
		return w.tr("hud.chapter", w.def.Chapter+1, st),
			w.tr("hud.level", w.def.ID, w.levelName(w.def), w.smashed, w.totalGlass)
	case modeDaily:
		return w.tr("banner.daily", w.dailyName(w.daily)),
			w.tr("hud.daily", w.dailyKey, w.smashed, w.crystals)
	case modeZen:
		return w.modeName(modeZen) + " · " + st, w.tr("hud.zen", w.smashed, w.crystals)
	}
	return w.tr("hud.zone", w.zone+1, st), w.tr("hud.zen", w.smashed, w.crystals)
}

func (w *World) runRightLine() string {
	switch w.mode {
	case modeCampaign:
		return w.tr("hud.right", int(w.smashPct()+0.5), int(w.def.Gold*100+0.5))
	case modeDaily:
		best := w.progress.DailyBest[w.dailyKey]
		if w.score() > best {
			best = w.score()
		}
		return w.tr("hud.dailybest", w.dist(best))
	case modeZen:
		return ""
	}
	best := w.rec.Best
	if w.score() > best {
		best = w.score()
	}
	return w.tr("hud.best", w.dist(best))
}

// smashPct is the smashed share of the campaign level's glass, 0..100.
func (w *World) smashPct() float64 {
	if w.totalGlass <= 0 {
		return 0
	}
	return clamp01(float64(w.smashed)/float64(w.totalGlass)) * 100
}

func (w *World) drawRunHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, 38, colScrim)
	fillRect(dst, 0, 38, viewW, 1, color.RGBA{255, 255, 255, 24})

	l1, l2 := w.runLeftLines()
	drawStr(dst, w.font, l1, 10, 3, colIvory, 0)
	drawStr(dst, w.font, l2, 10, 17, withA(colIvory, 0.68), 0)

	// Centre: ball counter.
	cx := float64(viewW) * 0.5
	iconCol := colIvory
	iconR := float32(6.5)
	if w.ballGainT > 0.01 {
		iconCol = mixColor(colIvory, colGold, clamp01(w.ballGainT))
		iconR += float32(1.6 * w.ballGainT)
	}
	vector.DrawFilledCircle(dst, float32(cx-34), 13, iconR, iconCol, true)
	vector.DrawFilledCircle(dst, float32(cx-35.6), 11.2, 2.0, color.RGBA{130, 160, 190, 255}, true)
	ballCol := colIvory
	if w.mode == modeZen {
		drawStr(dst, w.font, w.tr("hud.infinite"), cx-8, 6, colCyan, 2)
	} else {
		if w.balls <= 5 {
			pulse := 0.55 + 0.45*math.Sin(w.t*9)
			ballCol = mixColor(colIvory, colRed, pulse)
		}
		drawStr(dst, w.bigFont(), itoa(w.balls), cx-8, 1, ballCol, 2)
	}
	if mb := w.multiball(); mb > 1 {
		drawStr(dst, w.font, "×"+itoa(mb), cx+2+3, 8, colGold, 0)
	}

	// Streak: progress towards the next wider volley.
	if w.combo > 0 {
		mb := w.multiball()
		prog := float64(w.combo%comboStep) / float64(comboStep)
		var label string
		if mb < maxMulti {
			label = w.tr("combo.next", w.combo, comboStep-w.combo%comboStep, mb+1)
		} else {
			prog = 1
			label = w.tr("combo.max", w.combo, mb)
		}
		drawStr(dst, w.font, label, cx, 41, withA(colGold, 0.95), 1)
		bw := 72.0
		bx := cx - bw/2
		fillRect(dst, bx, 55, bw, 3, color.RGBA{255, 255, 255, 55})
		fillRect(dst, bx, 55, bw*clamp01(prog), 3, colGold)
	}

	// Right: distance and the mode's yardstick.
	drawStr(dst, w.bigFont(), w.dist(w.score()), viewW-10, 1, colIvory, 2)
	if r := w.runRightLine(); r != "" {
		drawStr(dst, w.font, r, viewW-10, 25, withA(colIvory, 0.62), 2)
	}

	// Bottom-left: the power-up on the clock.
	if w.power != powerNone {
		col := powerColor(w.power)
		dur := powerDuration(w.power)
		frac := clamp01(w.powerT / dur)
		// Under 1.2 s the timer blinks: a last call before the power drops.
		if w.powerT < 1.2 {
			col = withA(col, 0.45+0.55*math.Abs(math.Sin(w.t*9)))
		}
		drawStr(dst, w.font, w.tr("power.timer", w.powerName(w.power), w.powerT), 10, viewH-28, col, 0)
		fillRect(dst, 10, viewH-12, 74, 4, color.RGBA{255, 255, 255, 50})
		fillRect(dst, 10, viewH-12, 74*frac, 4, col)
	}

	w.drawSpeedLines(dst)
	w.drawCrosshair(dst, cx)

	// Floating gains pinned in the world.
	for _, p := range w.pops {
		sx, sy, ok := w.project(p.pos)
		if !ok {
			continue
		}
		a := clamp01(p.life / p.max)
		drawStr(dst, w.font, p.text, sx, sy-6, withA(p.col, a), 1)
	}

	// Toast (multiball, power-up, achievement) just under the top band.
	if w.toastT > 0 && w.movie == nil {
		// Trailers are scripted: pickup toasts would collide with the zone banner.
		a := clamp01(w.toastT / 0.5)
		drawStr(dst, w.fitFont(w.toastText, viewW-24), w.toastText, cx, 60, withA(colGold, a), 1)
	}

	// Tutorial hint: a quiet card near the floor that waits for the deed.
	if line := w.tutLine(); line != "" {
		a := clamp01(w.tutT / 0.4)
		fillRect(dst, 40, viewH-44, viewW-80, 20, withA(colScrim2, a))
		drawStr(dst, w.font, line, cx, viewH-40, withA(colGold, a*0.95), 1)
	}

	// Zone banner.
	if w.bannerT > 0 {
		a := math.Min(clamp01((3.0-w.bannerT)/0.25), clamp01(w.bannerT/0.6))
		fillRect(dst, 0, 84, viewW, 44, withA(colScrim2, a))
		drawStr(dst, w.fitFont(w.bannerMain, viewW-20), w.bannerMain, cx, 86, withA(colIvory, a), 1)
		drawStr(dst, w.fitFont(w.bannerSub, viewW-20), w.bannerSub, cx, 112, withA(colGold, a), 1)
	}
}

// drawCrosshair draws the reticle; the cosmetic family "cross" changes its
// shape: 0 ring, 1 long cross, 2 thin double ring, 3 star.
func (w *World) drawCrosshair(dst *ebiten.Image, cx float64) {
	ax, ay := float32(w.aim.X), float32(w.aim.Y)
	r := float32(7 + w.recoil*6)
	kick := float32(w.recoil * 3)
	switch w.look().cross % 4 {
	case 1: // long cross
		for _, d := range [][2]float32{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
			vector.StrokeLine(dst, ax+d[0]*(r+2+kick), ay+d[1]*(r+2+kick), ax+d[0]*(r+11+kick), ay+d[1]*(r+11+kick), 1.3, withA(colGold, 0.9), true)
		}
		vector.StrokeCircle(dst, ax, ay, 2.0, 1.2, withA(colGold, 0.9), true)
	case 2: // thin double ring
		vector.StrokeCircle(dst, ax, ay, r+2, 0.9, withA(colGold, 0.85), true)
		vector.StrokeCircle(dst, ax, ay, 1.6, 1.0, colIvory, true)
	case 3: // star: ring plus diagonals and a bright core
		vector.StrokeCircle(dst, ax, ay, r, 1.1, withA(colCyan, 0.9), true)
		for _, d := range [][2]float32{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
			s := float32(0.7071)
			vector.StrokeLine(dst, ax+d[0]*s*(r+1+kick), ay+d[1]*s*(r+1+kick), ax+d[0]*s*(r+6+kick), ay+d[1]*s*(r+6+kick), 1.1, withA(colCyan, 0.9), true)
		}
		vector.DrawFilledCircle(dst, ax, ay, 2.0, colCyan, true)
	default: // ring with the four ticks and a centre dot
		vector.StrokeCircle(dst, ax, ay, r, 1.2, withA(colIvory, 0.86), true)
		vector.DrawFilledCircle(dst, ax, ay, 1.5, colIvory, true)
		for _, d := range [][2]float32{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
			x0, y0 := ax+d[0]*(r+1.5), ay+d[1]*(r+1.5)
			x1, y1 := ax+d[0]*(r+4.5), ay+d[1]*(r+4.5)
			vector.StrokeLine(dst, x0, y0, x1, y1, 1.1, withA(colIvory, 0.7), true)
		}
	}
	// Hit marker: four diagonal ticks snapping outward from the reticle on a
	// fresh break (white for glass, gold at the peak), gone in ~0.13 s.
	if w.hitMark > 0.01 {
		hm := clamp01(w.hitMark)
		r0 := r + float32(3+(1-hm)*7)
		r1 := r0 + 4.5
		mk := mixColor(colIvory, colGold, clamp01((hm-0.6)/0.4))
		for _, d := range [][2]float32{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
			dx, dy := d[0]*0.7071, d[1]*0.7071
			vector.StrokeLine(dst, ax+dx*r0, ay+dy*r0, ax+dx*r1, ay+dy*r1, 1.5, withA(mk, hm), true)
		}
	}
	// Empty-hand click: a brief red ring so the player knows the trigger worked
	// and it is the ammo that is gone.
	if w.dryT > 0.01 {
		vector.StrokeCircle(dst, ax, ay, r+4, 1.3, withA(colRed, 0.75*w.dryT), true)
	}
	_ = cx
}

// -- title ------------------------------------------------------------------

func (w *World) drawTitleHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 126})
	cx := float64(viewW) * 0.5

	// Title block.
	drawStr(dst, w.fitFont(w.tr("title.name"), viewW-20), w.tr("title.name"), cx, 6, colIvory, 1)
	if latin := w.tr("title.latin"); latin != "" {
		drawStr(dst, w.font, latin, cx, 34, colGold, 1)
	}
	if w.demo() {
		drawStr(dst, w.font, w.tr("demo.badge"), viewW-8, 8, withA(colGold, 0.9), 2)
	}

	// Two-column menu (4 + 3): selected entry gets a gold bar and tint.
	for i := 0; i < titleItems; i++ {
		col := titleCol(i)
		row := titleRow(i)
		x := titleColX[col]
		y := titleY0 + float64(row)*titleRowH
		sel := i == w.menuIdx
		if sel {
			fillRect(dst, x, y-2, titleColW, titleRowH-4, color.RGBA{255, 208, 118, 36})
			fillRect(dst, x, y-2, 3, titleRowH-4, colGold)
		}
		c := withA(colIvory, 0.78)
		if sel {
			c = colGold
		}
		label := w.titleLabel(i)
		f := w.fitFont(label, titleColW-22)
		if f == w.bigFont() {
			drawStr(dst, f, label, x+14, y+3, c, 0)
		} else {
			drawStr(dst, f, label, x+14, y+9, c, 0)
		}
	}
	drawStr(dst, w.font, w.titleSub(w.menuIdx), cx, 207, withA(colGold, 0.95), 1)

	// Footer: controls and cosmetics / art credit.
	a := 0.70 + 0.30*math.Sin(w.t*3.0)
	drawStr(dst, w.font, w.tr("menu.hint"), cx, 229, withA(colGold, a), 1)
	if pts := w.progress.medalPoints(); pts > 0 || unlockedCosmetics(pts) > 0 {
		drawStr(dst, w.font, w.tr("menu.cosmetics", unlockedCosmetics(pts), len(cosmetics), pts),
			cx, 248, withA(colIvory, 0.58), 1)
	} else {
		drawStr(dst, w.font, w.tr("menu.creditsline"), cx, 248, withA(colIvory, 0.45), 1)
	}
}

// -- credits ------------------------------------------------------------------

const credLineH = 14.0

// creditsLines wraps the localized credits body for the 400px column.
func (w *World) creditsLines() []string {
	return wrapLines(w.font, w.tr("credits.body"), 400)
}

func (w *World) updateCreditsMax() {
	lines := w.creditsLines()
	visibleH := float64(viewH) - 40 - 26
	total := float64(len(lines)) * credLineH
	w.creditsMax = math.Max(0, total-visibleH)
}

func (w *World) drawCreditsHUD(dst *ebiten.Image) {
	w.updateCreditsMax()
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 165})
	cx := float64(viewW) * 0.5
	drawStr(dst, w.fitFont(w.tr("credits.title"), viewW-24), w.tr("credits.title"), cx, 8, colIvory, 1)
	fillRect(dst, 40, 34, viewW-80, 1, color.RGBA{255, 255, 255, 40})
	lines := w.creditsLines()
	y0 := 40.0 - w.creditsScroll
	for i, ln := range lines {
		y := y0 + float64(i)*credLineH
		if y < 36 || y > float64(viewH)-24 {
			continue
		}
		col := withA(colIvory, 0.86)
		if strings.Contains(ln, "Fusion Pixel") || strings.Contains(ln, "ambientCG") || strings.Contains(ln, "Fox Engine") {
			col = withA(colGold, 0.92)
		}
		drawStr(dst, w.font, ln, cx, y, col, 1)
	}
	if w.creditsMax > 0 {
		barX := float64(viewW) - 14
		barY, barH := 40.0, float64(viewH)-68
		fillRect(dst, barX, barY, 2, barH, color.RGBA{255, 255, 255, 40})
		frac := float64(viewH-66) / (w.creditsMax + float64(viewH-66))
		knob := barH * frac
		ky := barY + (barH-knob)*(w.creditsScroll/w.creditsMax)
		fillRect(dst, barX, ky, 2, knob, colGold)
	}
	drawStr(dst, w.font, w.tr("credits.hint"), cx, viewH-16, withA(colGold, 0.85), 1)
}

// -- settings -----------------------------------------------------------------

// drawSettingBar is one fader: a full track, the filled part and a bright knob.
func drawSettingBar(dst *ebiten.Image, x, y, wd, v float64, sel bool) {
	fillRect(dst, x, y, wd, 5, color.RGBA{255, 255, 255, 46})
	col := withA(colIvory, 0.78)
	if sel {
		col = colGold
	}
	fillRect(dst, x, y, wd*clamp01(v), 5, col)
	fillRect(dst, x+wd*clamp01(v)-1.5, y-2, 3, 9, withA(colIvory, 0.95))
}

// isSliderRow reports whether (tab,row) is drawn as a 0..1 fader.
func isSliderRow(tab, row int) bool {
	switch tab {
	case 1:
		return row <= 2
	case 2:
		return row == 0 || row == 2
	case 3:
		return row == 0 || row == 1
	}
	return false
}

// sliderValue returns the 0..1 fill for a slider row.
func (w *World) sliderValue(tab, row int) float64 {
	s := &w.settings
	switch tab {
	case 1:
		switch row {
		case 0:
			return float64(s.MasterVol) / 100
		case 1:
			return float64(s.MusicVol) / 100
		case 2:
			return float64(s.SfxVol) / 100
		}
	case 2:
		switch row {
		case 0:
			return float64(s.Sensitivity-10) / 90
		case 2:
			return float64(s.PadDeadzone-5) / 45
		}
	case 3:
		switch row {
		case 0:
			return float64(s.Shake) / 100
		case 1:
			return float64(s.Flash) / 100
		}
	}
	return 0
}

var tabKeys = [settingsTabCount]string{"tab.video", "tab.audio", "tab.controls", "tab.assist", "tab.lang", "tab.other"}

func (w *World) drawSettingsHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 178})
	cx := float64(viewW) * 0.5
	drawStr(dst, w.fitFont(w.tr("set.title"), viewW-24), w.tr("set.title"), cx, 4, colIvory, 1)

	// Tab strip.
	const tabX0 = 20.0
	tw := (float64(viewW) - 40) / settingsTabCount
	for t := 0; t < settingsTabCount; t++ {
		tx := tabX0 + float64(t)*tw
		sel := t == w.setTab
		if sel {
			fillRect(dst, tx+1, settingsTabY, tw-2, settingsTabH, color.RGBA{255, 208, 118, 52})
			fillRect(dst, tx+1, settingsTabY+settingsTabH-2, tw-2, 2, colGold)
		}
		tc := withA(colIvory, 0.7)
		if sel {
			tc = colGold
		}
		drawStr(dst, w.font, w.tr(tabKeys[t]), tx+tw/2, settingsTabY+2, tc, 1)
	}
	fillRect(dst, tabX0, settingsTabY+settingsTabH, float64(viewW)-40, 1, color.RGBA{255, 255, 255, 36})

	// Rows window.
	px, pw := 28.0, float64(viewW)-56.0
	n := settingsRowsIn(w.setTab)
	top := w.settingsTop()
	langs := supportedLangs()
	for vis := 0; vis < settingsVisible; vis++ {
		row := top + vis
		if row >= n {
			break
		}
		y := settingsY0 + float64(vis)*settingsRowH
		sel := row == w.setIdx
		if sel {
			fillRect(dst, px, y-1, pw, settingsRowH-2, color.RGBA{255, 208, 118, 34})
			fillRect(dst, px, y-1, 3, settingsRowH-2, colGold)
		}
		col := withA(colIvory, 0.84)
		if sel {
			col = colGold
		}
		var label, val string
		if w.setTab == 4 {
			// Language tab: rows are the ten native language names.
			lc := withA(colIvory, 0.84)
			if row == langIndex(w.settings.Lang) {
				lc = colGreen
			}
			if sel {
				lc = colGold
			}
			drawStr(dst, w.font, langs[row]+"  —  "+langLabel(langs[row]), px+14, y+3, lc, 0)
			if row == langIndex(w.settings.Lang) {
				vector.DrawFilledCircle(dst, float32(px+pw-12), float32(y+8), 3.2, colGreen, true)
			}
			continue
		}
		label = w.settingsRowLabel(w.setTab, row)
		val = w.settingsRowValue(w.setTab, row)
		drawStr(dst, w.font, label, px+14, y+3, col, 0)
		if isSliderRow(w.setTab, row) {
			drawSettingBar(dst, px+218, y+7, 132, w.sliderValue(w.setTab, row), sel)
			drawStr(dst, w.font, val, px+pw-10, y+3, col, 2)
			continue
		}
		// Rebind listening row: gold hint instead of the binding names.
		if w.setTab == 2 && row >= 3 && w.rebindAct != "" {
			val = w.tr("set.rebind")
		}
		maxValW := px + pw - 10 - (px + 122)
		f := w.font
		if tw, _ := f.Measure(val); tw > maxValW {
			// Long binding pairs (e.g. "A/ArrowLeft | Left/RT"): shrink to fit by
			// clipping to the first key + first pad name.
			if i := strings.Index(val, "  |  "); i > 0 {
				keys := val[:i]
				pads := val[i+5:]
				if j := strings.Index(keys, "/"); j > 0 {
					keys = keys[:j]
				}
				if j := strings.Index(pads, "/"); j > 0 {
					pads = pads[:j]
				}
				val = keys + " | " + pads
			}
		}
		drawStr(dst, f, val, px+pw-10, y+3, col, 2)
	}
	if n > settingsVisible {
		barX := px + pw - 1
		barY := settingsY0
		barH := float64(settingsVisible) * settingsRowH
		fillRect(dst, barX, barY, 2, barH, color.RGBA{255, 255, 255, 36})
		knob := barH * float64(settingsVisible) / float64(n)
		ky := barY + (barH-knob)*float64(top)/float64(maxInt(1, n-settingsVisible))
		fillRect(dst, barX, ky, 2, knob, colGold)
	}

	drawStr(dst, w.font, w.tr("set.hint"), cx, 217, withA(colGold, 0.9), 1)
	drawStr(dst, w.font, w.tr("set.saved"), cx, 233, withA(colIvory, 0.55), 1)
	drawStr(dst, w.font, w.tr("menu.creditsline"), cx, 250, withA(colIvory, 0.42), 1)
}

// drawSpeedLines draws faint radial streaks around the frame's edges while
// the hall is rushing past; the flash-intensity setting scales them.
func (w *World) drawSpeedLines(dst *ebiten.Image) {
	k := clamp01((w.speed-5.2)/3.2) * float64(clampInt(w.settings.Flash, 0, 100)) / 100
	if k <= 0.02 {
		return
	}
	cx, cy := viewW*0.5, viewH*0.5
	for i := 0; i < 14; i++ {
		ang := float64(i)*0.449 + 0.21
		ph := math.Mod(w.t*(1.4+float64(i%3)*0.5)+float64(i)*0.37, 1.0)
		r0 := 138 + ph*52
		r1 := r0 + 8 + ph*16
		ca, sa := math.Cos(ang), math.Sin(ang)
		x0, y0 := cx+ca*r0*1.55, cy+sa*r0*0.72
		x1, y1 := cx+ca*r1*1.55, cy+sa*r1*0.72
		if x0 < 1 || x0 > viewW-1 || y0 < 1 || y0 > viewH-1 {
			continue
		}
		if x0 > 78 && x0 < viewW-78 && y0 > 40 && y0 < viewH-40 {
			continue
		}
		al := (1 - ph) * 0.15 * k
		vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), 1.0,
			color.RGBA{255, 255, 255, uint8(clamp01(al) * 255)}, true)
	}
}

// -- level select -------------------------------------------------------------

func (w *World) drawSelectHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 160})
	drawStr(dst, w.fitFont(w.tr("select.title"), 240), w.tr("select.title"), 22, 4, colIvory, 0)
	summary := w.tr("select.summary",
		w.countCleared(), w.demoCampaignTotal(), w.progress.medalCount(3), w.progress.medalCount(2), w.progress.medalCount(1),
		unlockedCosmetics(w.progress.medalPoints()), len(cosmetics))
	drawStr(dst, w.fitFont(summary, viewW-40), summary, viewW-20, 31, withA(colIvory, 0.6), 2)
	fillRect(dst, 20, 36, viewW-40, 1, color.RGBA{255, 255, 255, 40})

	ords := chapterLevels()
	for ch := 0; ch < chapterCount; ch++ {
		y := selY0 + float64(ch)*(selCH+selGapY)
		col := colIvory
		if ch == w.selCh {
			col = colGold
		}
		drawStr(dst, w.font, w.tr("select.chapter", ch+1), 22, y+1, withA(col, 0.95), 0)
		drawStr(dst, w.font, w.zoneName(ch), 22, y+14, withA(col, 0.8), 0)
		for lv := 0; lv < levelsPerChapter; lv++ {
			ord := ch*levelsPerChapter + lv
			d := ords[ord]
			x := selX0 + float64(lv)*(selCW+selGapX)
			locked := !w.progress.unlocked(ord) || w.demoLevelLocked(ord)
			selected := ch == w.selCh && lv == w.selLv
			medal := w.progress.Medals[ord]
			if locked {
				fillRect(dst, x, y, selCW, selCH, color.RGBA{16, 18, 28, 150})
				drawStr(dst, w.font, d.ID, x+selCW/2, y+7, withA(colLock, 0.9), 1)
			} else {
				bg := color.RGBA{26, 30, 46, 170}
				if selected {
					bg = color.RGBA{58, 48, 30, 190}
				}
				fillRect(dst, x, y, selCW, selCH, bg)
				drawStr(dst, w.font, d.ID, x+selCW/2, y+5, colIvory, 1)
				if medal > 0 {
					vector.DrawFilledCircle(dst, float32(x+selCW/2), float32(y+selCH-6), 3.2, medalColor(medal), true)
				}
			}
			if selected {
				strokeRect(dst, x-1, y-1, selCW+2, selCH+2, 1.6, colGold)
			}
		}
	}

	// Selected level card.
	ord := w.selCh*levelsPerChapter + w.selLv
	d := ords[ord]
	cardY := selY0 + float64(chapterCount)*(selCH+selGapY) + 4
	fillRect(dst, 22, cardY, viewW-44, 46, color.RGBA{8, 10, 18, 175})
	drawStr(dst, w.bigFont(), d.ID+"  "+w.levelName(d), 30, cardY+2, colIvory, 0)
	line2 := w.tr("select.card", d.Latin, w.dist(int(d.Length+0.5)),
		int(d.Bronze*100+0.5), int(d.Silver*100+0.5), int(d.Gold*100+0.5))
	drawStr(dst, w.fitFont(line2, viewW-60), line2, 32, cardY+29, withA(colIvory, 0.66), 0)
	best := w.progress.BestScore[ord]
	if !w.progress.unlocked(ord) || w.demoLevelLocked(ord) {
		drawStr(dst, w.font, w.tr("select.locked"), viewW-32, cardY+8, withA(colLock, 0.95), 2)
	} else if best > 0 {
		drawStr(dst, w.font, w.tr("select.best", w.dist(best), w.medalName(w.progress.Medals[ord])), viewW-32, cardY+8, colGold, 2)
	} else {
		drawStr(dst, w.font, w.tr("select.unplayed"), viewW-32, cardY+8, withA(colIvory, 0.55), 2)
	}

	b := 0.68 + 0.32*math.Sin(w.t*3.2)
	hint := w.tr("select.hint")
	if w.demo() {
		hint = w.tr("demo.select.hint")
	}
	drawStr(dst, w.fitFont(hint, viewW-16), hint, viewW/2, viewH-13, withA(colGold, b), 1)
}

func (w *World) countCleared() int {
	n := 0
	for i, m := range w.progress.Medals {
		if i >= w.demoCampaignTotal() {
			break
		}
		if m > 0 {
			n++
		}
	}
	return n
}

// -- level result -------------------------------------------------------------

func (w *World) drawResultHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 158})
	cx := float64(viewW) * 0.5
	drawStr(dst, w.fitFont(w.tr("result.title"), viewW-24), w.tr("result.title"), cx, 12, colIvory, 1)
	lname := w.levelName(w.def)
	sub := w.tr("result.sub", w.def.ID, lname, w.def.Latin)
	if lname == w.def.Latin {
		sub = w.def.ID + "  " + w.def.Latin
	}
	drawStr(dst, w.font, sub, cx, 40, withA(colGold, 0.9), 1)

	// Medal disc.
	medX, medY := 112.0, 124.0
	mc := medalColor(w.levelMedal)
	vector.DrawFilledCircle(dst, float32(medX), float32(medY), 28, premul(withA(mc, 0.22)), true)
	vector.StrokeCircle(dst, float32(medX), float32(medY), 28, 2, mc, true)
	if w.levelMedal > 0 {
		drawStr(dst, w.fitFont(w.medalName(w.levelMedal), 50), w.medalName(w.levelMedal), medX, medY-8, mc, 1)
	} else {
		drawStr(dst, w.fitFont(w.tr("result.unmet"), 50), w.tr("result.unmet"), medX, medY-5, withA(colIvory, 0.6), 1)
	}

	// Stats card.
	fillRect(dst, 152, 60, 296, 124, color.RGBA{8, 10, 18, 170})
	rows := [][2]string{
		{w.tr("result.row.smashed"), w.tr("result.val.smashed", w.smashed, w.totalGlass, int(w.levelRatio*100+0.5))},
		{w.tr("result.row.crystals"), w.tr("result.val.crystals", w.crystals, w.bestCombo)},
		{w.tr("result.row.balls"), w.tr("result.val.balls", w.balls)},
		{w.tr("result.row.best"), w.dist(w.progress.BestScore[w.levelIdx])},
	}
	for i, r := range rows {
		y := 68 + float64(i)*24
		drawStr(dst, w.font, r[0], 164, y, withA(colIvory, 0.62), 0)
		drawStr(dst, w.font, r[1], 436, y, colIvory, 2)
	}
	// Medal bar: bronze, silver, gold thresholds.
	by := 168.0
	bx, bw := 164.0, 272.0
	fillRect(dst, bx, by, bw, 5, color.RGBA{255, 255, 255, 42})
	ratio := w.levelRatio
	fillRect(dst, bx, by, bw*clamp01(ratio), 5, mc)
	for _, th := range []float64{w.def.Bronze, w.def.Silver, w.def.Gold} {
		fillRect(dst, bx+bw*th-0.5, by-2, 1.2, 9, withA(colIvory, 0.75))
	}
	var note string
	switch {
	case w.levelMedal == 0:
		note = w.tr("result.note.bronze", int(w.def.Bronze*100+0.5))
	case w.levelMedal == 3:
		note = w.tr("result.note.perfect")
	case w.levelMedal == 2:
		note = w.tr("result.note.gold", maxInt(0, int(math.Ceil(w.def.Gold*float64(w.totalGlass)))-w.smashed))
	default:
		note = w.tr("result.note.silver", maxInt(0, int(math.Ceil(w.def.Silver*float64(w.totalGlass)))-w.smashed))
	}
	drawStr(dst, w.font, note, cx, 190, withA(colIvory, 0.72), 1)

	// Fresh unlocks.
	uy := 212.0
	if w.levelNewMedal || w.levelNewBest {
		msg := w.tr("result.newrecord")
		if w.levelNewCosmetic != "" {
			msg = w.tr("result.newcosmetic", w.levelNewCosmetic)
		}
		drawStr(dst, w.font, msg, cx, uy, colGold, 1)
		uy += 14
	}

	a := 0.68 + 0.32*math.Sin(w.t*3.2)
	if w.resultNext >= 0 {
		if nd, ok := levelByOrdinal(w.resultNext); ok {
			drawStr(dst, w.font, w.tr("result.next", nd.ID, w.levelName(nd)), cx, 232, withA(colGold, a), 1)
		}
		drawStr(dst, w.font, w.tr("result.hint"), cx, 248, withA(colIvory, 0.8), 1)
	} else if w.demo() {
		drawStr(dst, w.fitFont(w.tr("demo.result"), viewW-24), w.tr("demo.result"), cx, 236, withA(colGold, a), 1)
	} else {
		drawStr(dst, w.font, w.tr("result.allclear"), cx, 236, withA(colGold, a), 1)
	}
}

// -- game over ----------------------------------------------------------------

func (w *World) drawOverHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 150})
	cx := float64(viewW) * 0.5

	if w.mode == modeDaily {
		w.drawOverDaily(dst, cx)
		return
	}
	if w.mode == modeCampaign {
		w.drawOverCampaign(dst, cx)
		return
	}

	drawStr(dst, w.fitFont(w.tr("over.title"), viewW-24), w.tr("over.title"), cx, 24, colIvory, 1)
	drawStr(dst, w.fitFont(w.tr("over.sub"), viewW-20), w.tr("over.sub"), cx, 54, withA(colIvory, 0.66), 1)

	fillRect(dst, 80, 74, 320, 58, color.RGBA{8, 10, 18, 165})
	rows := [][2]string{
		{w.tr("over.row.dist"), w.dist(w.score())},
		{w.tr("over.row.best"), w.dist(maxInt(w.rec.Best, w.score()))},
	}
	for i, r := range rows {
		y := 82 + float64(i)*24
		drawStr(dst, w.font, r[0], 94, y, withA(colIvory, 0.62), 0)
		drawStr(dst, w.font, r[1], viewW-94, y, colIvory, 2)
	}
	summary := w.tr("over.val.smash", w.smashed, w.crystals, w.bestCombo)
	if w.demo() {
		drawStr(dst, w.font, summary, cx, 142, withA(colIvory, 0.8), 1)
	} else {
		drawStr(dst, w.fitFont(summary, viewW-40), summary, cx, 142, withA(colIvory, 0.8), 1)
	}

	if w.demo() {
		a := 0.68 + 0.32*math.Sin(w.t*3.2)
		msg := w.tr("demo.over")
		drawStr(dst, w.fitFont(msg, viewW-24), msg, cx, 162, withA(colGold, a), 1)
		drawStr(dst, w.font, w.tr("over.restart0"), cx, 186, withA(colIvory, 0.8), 1)
		drawStr(dst, w.font, w.tr("over.footer"), cx, 224, withA(colIvory, 0.45), 1)
		return
	}
	cz := w.continueZone()
	a := 0.68 + 0.32*math.Sin(w.t*3.2)
	if cz > 0 {
		drawStr(dst, w.font, w.tr("over.continue", cz+1), cx, 168, withA(colGold, a), 1)
		drawStr(dst, w.font, w.tr("over.restart"), cx, 186, withA(colIvory, 0.8), 1)
	} else {
		drawStr(dst, w.font, w.tr("over.restart0"), cx, 172, withA(colGold, a), 1)
	}
	drawStr(dst, w.font, w.tr("over.footer"), cx, 224, withA(colIvory, 0.45), 1)
}

func (w *World) drawOverCampaign(dst *ebiten.Image, cx float64) {
	drawStr(dst, w.fitFont(w.tr("over.title"), viewW-24), w.tr("over.title"), cx, 24, colIvory, 1)
	drawStr(dst, w.font, w.tr("over.camp.sub", w.def.ID, w.levelName(w.def)), cx, 54, withA(colIvory, 0.66), 1)

	fillRect(dst, 80, 74, 320, 82, color.RGBA{8, 10, 18, 165})
	rows := [][2]string{
		{w.tr("over.row.progress"), w.tr("over.val.progress", w.dist(w.score()), w.dist(int(w.def.Length+0.5)))},
		{w.tr("over.row.smash"), w.tr("result.val.smashed", w.smashed, w.totalGlass, int(w.smashPct()+0.5))},
		{w.tr("result.row.crystals"), w.tr("result.val.crystals", w.crystals, w.bestCombo)},
	}
	for i, r := range rows {
		y := 81 + float64(i)*24
		drawStr(dst, w.font, r[0], 94, y, withA(colIvory, 0.62), 0)
		drawStr(dst, w.font, r[1], viewW-94, y, colIvory, 2)
	}
	a := 0.68 + 0.32*math.Sin(w.t*3.2)
	drawStr(dst, w.font, w.tr("over.camp.replay"), cx, 172, withA(colGold, a), 1)
	drawStr(dst, w.font, w.tr("over.camp.back"), cx, 190, withA(colIvory, 0.8), 1)
	drawStr(dst, w.fitFont(w.tr("over.camp.tip"), viewW-20), w.tr("over.camp.tip"), cx, 224, withA(colIvory, 0.45), 1)
}

func (w *World) drawOverDaily(dst *ebiten.Image, cx float64) {
	drawStr(dst, w.fitFont(w.tr("over.daily.title"), viewW-24), w.tr("over.daily.title"), cx, 28, colIvory, 1)
	drawStr(dst, w.fitFont(w.tr("over.daily.sub", w.dailyKey, w.dailyName(w.daily), w.dailyDesc(w.daily)), viewW-20),
		w.tr("over.daily.sub", w.dailyKey, w.dailyName(w.daily), w.dailyDesc(w.daily)), cx, 56, withA(colGold, 0.9), 1)
	best := w.progress.DailyBest[w.dailyKey]
	if w.score() > best {
		best = w.score()
	}
	fillRect(dst, 100, 76, 280, 56, color.RGBA{8, 10, 18, 165})
	rows := [][2]string{
		{w.tr("over.row.dist"), w.dist(w.score())},
		{w.tr("over.daily.best"), w.dist(best)},
	}
	for i, r := range rows {
		y := 84 + float64(i)*24
		drawStr(dst, w.font, r[0], 116, y, withA(colIvory, 0.62), 0)
		drawStr(dst, w.font, r[1], viewW-116, y, colIvory, 2)
	}
	drawStr(dst, w.font, w.tr("over.daily.summary", w.smashed, w.crystals, w.bestCombo), cx, 142, withA(colIvory, 0.7), 1)
	a := 0.68 + 0.32*math.Sin(w.t*3.2)
	drawStr(dst, w.font, w.tr("over.daily.replay"), cx, 172, withA(colGold, a), 1)
	drawStr(dst, w.fitFont(w.tr("over.daily.back"), viewW-20), w.tr("over.daily.back"), cx, 190, withA(colIvory, 0.8), 1)
}

// -- pause ------------------------------------------------------------------

func (w *World) drawPauseHUD(dst *ebiten.Image) {
	fillRect(dst, 0, 0, viewW, viewH, color.RGBA{6, 8, 14, 138})
	cx := float64(viewW) * 0.5
	drawStr(dst, w.fitFont(w.tr("pause.title"), viewW-24), w.tr("pause.title"), cx, 62, colIvory, 1)
	for i := 0; i < 4; i++ {
		y := pauseItemY(i)
		sel := i == w.pauseIdx
		if sel {
			fillRect(dst, pauseX, y-2, pauseW, pauseRowH-4, color.RGBA{255, 208, 118, 38})
			fillRect(dst, pauseX, y-2, 3, pauseRowH-4, colGold)
		}
		c := withA(colIvory, 0.82)
		if sel {
			c = colGold
		}
		label := w.pauseLabel(i)
		f := w.fitFont(label, pauseW-24)
		dy := 3.0
		if f != w.bigFont() {
			dy = 9.0
		}
		drawStr(dst, f, label, cx, y+dy, c, 1)
	}
	drawStr(dst, w.fitFont(w.tr("pause.hint"), viewW-20), w.tr("pause.hint"), cx, viewH-28, withA(colGold, 0.85), 1)
}
