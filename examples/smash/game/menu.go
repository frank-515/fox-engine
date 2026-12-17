package game

// Menu state machines: title (two-column 7-entry menu), level select,
// settings (six tabs), credits, pause overlay, level result and game over.
// Every menu is navigable with keyboard arrows, gamepad d-pad/stick and the
// mouse (hover selects, click confirms). Headless tests drive the same code by
// pressing the logical actions with SetAction.

import "github.com/frank-515/fox-engine/pkg/settings"

// modeIndex maps a window mode onto its cycle position.
func modeIndex(m settings.Mode) int {
	switch m {
	case settings.Borderless:
		return 1
	case settings.Fullscreen:
		return 2
	}
	return 0
}

// -- title layout -------------------------------------------------------------

const (
	titleY0   = 58.0
	titleRowH = 36.0
	titleColW = 180.0
)

var titleColX = [2]float64{44, 256}

func titleCol(i int) int {
	if i >= 4 {
		return 1
	}
	return 0
}

func titleRow(i int) int {
	if i >= 4 {
		return i - 4
	}
	return i
}

func titleRowsInCol(col int) int {
	if col == 0 {
		return 4
	}
	return 3
}

// titleItemAt maps a logical pixel to a title menu index.
func titleItemAt(x, y float64) (int, bool) {
	if y < titleY0 || y >= titleY0+4*titleRowH {
		return 0, false
	}
	row := int((y - titleY0) / titleRowH)
	for col := 0; col < 2; col++ {
		if x >= titleColX[col] && x < titleColX[col]+titleColW && row < titleRowsInCol(col) {
			if col == 0 {
				return row, true
			}
			return 4 + row, true
		}
	}
	return 0, false
}

// titleLabel is the localized label for a title entry.
func (w *World) titleLabel(i int) string {
	switch i {
	case 0:
		return w.tr("mode.campaign")
	case 1:
		return w.tr("mode.endless")
	case 2:
		return w.tr("mode.daily")
	case 3:
		return w.tr("mode.zen")
	case menuIdxSettings:
		return w.tr("menu.settings")
	case menuIdxCredits:
		return w.tr("menu.credits")
	}
	return w.tr("menu.quit")
}

// titleSub is the localized one-line status shown under the menu.
func (w *World) titleSub(i int) string {
	switch i {
	case 0:
		cleared, gold, silver, bronze := 0, 0, 0, 0
		for i, m := range w.progress.Medals {
			if i >= w.demoCampaignTotal() {
				break
			}
			if m > 0 {
				cleared++
			}
			switch m {
			case 3:
				gold++
			case 2:
				silver++
			case 1:
				bronze++
			}
		}
		return w.tr("menu.campaign.sub", cleared, w.demoCampaignTotal(), gold, silver, bronze)
	case 1:
		if w.rec.Best > 0 {
			return w.tr("menu.endless.sub", w.dist(w.rec.Best), w.rec.Runs)
		}
		return w.tr("menu.endless.sub0")
	case 2:
		_, _, mod := dailyFor(w.opts.DailyKey)
		if b := w.progress.DailyBest[w.opts.DailyKey]; b > 0 {
			return w.tr("menu.daily.best", w.opts.DailyKey, w.dailyName(mod), w.dist(b))
		}
		return w.tr("menu.daily.nobest", w.opts.DailyKey, w.dailyName(mod), w.dailyDesc(mod))
	case 3:
		return w.tr("banner.zen.sub")
	case menuIdxSettings:
		st := w.tr("off")
		if w.settings.Shake > 0 {
			st = w.tr("on")
		}
		return w.tr("menu.settings.sub", w.settings.MusicVol, w.settings.SfxVol, st)
	case menuIdxCredits:
		return w.tr("menu.credits.sub")
	}
	return w.tr("menu.quit.sub")
}

// titleActivate runs the selected title entry.
func (w *World) titleActivate() {
	w.audioPlay(sndPower, 0.5)
	switch w.menuIdx {
	case 0:
		w.openSelect()
	case 1:
		w.startRun(0)
	case 2:
		w.startMode(modeDaily, 0)
	case 3:
		if w.demo() {
			w.toast(w.tr("demo.locked"))
			return
		}
		w.startMode(modeZen, 0)
	case menuIdxSettings:
		w.openSettings()
	case menuIdxCredits:
		w.openCredits()
	case menuIdxQuit:
		if w.eng != nil {
			w.eng.Quit()
		}
	}
}

func (w *World) updateTitle(dt float64) {
	w.speed = 0
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto {
		if w.stateT > 0.25 {
			m := w.autoMode()
			if m == modeCampaign {
				lv := w.opts.Level
				if lv < 0 || lv >= campaignCount {
					lv = 0
				}
				w.startMode(modeCampaign, lv)
			} else {
				w.startMode(m, 0)
			}
		}
		return
	}
	// Mouse hover selects, click confirms the hovered entry.
	clickedItem := -1
	if w.mouseOn && w.mouseMoved {
		if idx, ok := titleItemAt(w.mouseX, w.mouseY); ok && idx != w.menuIdx {
			w.menuIdx = idx
			w.audioPlay(sndBounce, 0.4)
		}
	}
	if w.pressed["fire"] && w.mouseOn {
		if idx, ok := titleItemAt(w.mouseX, w.mouseY); ok {
			w.menuIdx = idx
			clickedItem = idx
		}
	}
	col := titleCol(w.menuIdx)
	row := titleRow(w.menuIdx)
	if w.pressed["up"] {
		row = (row + titleRowsInCol(col) - 1) % titleRowsInCol(col)
		w.menuIdx = col*4 + row
		w.audioPlay(sndBounce, 0.4)
		clickedItem = -1
	}
	if w.pressed["down"] {
		row = (row + 1) % titleRowsInCol(col)
		w.menuIdx = col*4 + row
		w.audioPlay(sndBounce, 0.4)
		clickedItem = -1
	}
	if w.pressed["left"] && col == 1 {
		if row > 3 {
			row = 3
		}
		w.menuIdx = row
		w.audioPlay(sndBounce, 0.4)
		clickedItem = -1
	}
	if w.pressed["right"] && col == 0 {
		if row > 2 {
			row = 2
		}
		w.menuIdx = 4 + row
		w.audioPlay(sndBounce, 0.4)
		clickedItem = -1
	}
	if w.pressed["enter"] || clickedItem >= 0 || (w.pressed["fire"] && !w.mouseOn) {
		w.titleActivate()
	}
}

// -- credits ------------------------------------------------------------------

// openCredits shows the scrolling credits / licence page over the title.
func (w *World) openCredits() {
	w.state = stateCredits
	w.stateT = 0
	w.paused = false
	w.speed = 0
	w.creditsScroll = 0
	w.resetAim()
	w.updateCreditsMax()
}

func (w *World) updateCredits(dt float64) {
	w.speed = 0
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto {
		w.toTitle()
		w.menuIdx = menuIdxCredits
		return
	}
	sp := 0.0
	if w.held["down"] {
		sp += 90
	}
	if w.held["up"] {
		sp -= 90
	}
	if w.pressed["down"] {
		sp += 24
	}
	if w.pressed["up"] {
		sp -= 24
	}
	if sp != 0 {
		w.creditsScroll = clampF(w.creditsScroll+sp*dt, 0, w.creditsMax)
	}
	if w.pressed["escape"] || w.pressed["enter"] || w.pressed["continue"] {
		w.audioPlay(sndBounce, 0.45)
		w.toTitle()
		w.menuIdx = menuIdxCredits
	}
}

// -- level select -------------------------------------------------------------

const (
	selX0   = 138.0
	selY0   = 50.0
	selCW   = 38.0
	selCH   = 25.0
	selGapX = 4.0
	selGapY = 4.0
)

// selectCellAt maps a logical pixel onto a chapter/level cell.
func selectCellAt(x, y float64) (ch, lv int, ok bool) {
	for c := 0; c < chapterCount; c++ {
		cy := selY0 + float64(c)*(selCH+selGapY)
		if y < cy || y >= cy+selCH {
			continue
		}
		for l := 0; l < levelsPerChapter; l++ {
			cx := selX0 + float64(l)*(selCW+selGapX)
			if x >= cx && x < cx+selCW {
				return c, l, true
			}
		}
	}
	return 0, 0, false
}

func (w *World) selectMoveTo(ch, lv int) {
	if w.demo() && ch != 0 {
		ch = 0
	}
	w.selCh, w.selLv = ch, lv
	if w.styleOverride != w.selCh {
		w.styleOverride = w.selCh
		w.clearScene()
	}
	w.audioPlay(sndBounce, 0.4)
}

func (w *World) updateSelect(dt float64) {
	w.speed = 0
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto {
		w.startMode(modeCampaign, 0)
		return
	}
	// Mouse hover picks a cell, click starts it.
	if w.mouseOn && w.mouseMoved {
		if ch, lv, ok := selectCellAt(w.mouseX, w.mouseY); ok && (ch != w.selCh || lv != w.selLv) {
			w.selectMoveTo(ch, lv)
		}
	}
	if w.pressed["left"] && w.selLv > 0 {
		w.selectMoveTo(w.selCh, w.selLv-1)
	}
	if w.pressed["right"] && w.selLv < levelsPerChapter-1 {
		w.selectMoveTo(w.selCh, w.selLv+1)
	}
	if w.pressed["up"] && w.selCh > 0 {
		w.selectMoveTo(w.selCh-1, w.selLv)
	}
	if w.pressed["down"] && w.selCh < chapterCount-1 && !w.demo() {
		w.selectMoveTo(w.selCh+1, w.selLv)
	}
	// Clicking a cell starts it; clicking outside the grid does nothing.
	start := w.pressed["enter"]
	if w.pressed["fire"] && w.mouseOn {
		if ch, lv, ok := selectCellAt(w.mouseX, w.mouseY); ok {
			if ch != w.selCh || lv != w.selLv {
				w.selectMoveTo(ch, lv)
			}
			start = true
		}
	} else if w.pressed["fire"] && !w.mouseOn {
		start = true
	}
	if w.pressed["escape"] || w.pressed["continue"] {
		w.audioPlay(sndBounce, 0.45)
		w.toTitle()
		return
	}
	ord := w.selCh*levelsPerChapter + w.selLv
	if start {
		if w.progress.unlocked(ord) && !w.demoLevelLocked(ord) {
			w.startMode(modeCampaign, ord)
		} else {
			w.audioPlay(sndHit, 0.35)
			w.toast(w.tr("select.toast.locked"))
		}
	}
}

// -- pause menu ---------------------------------------------------------------

const (
	pauseY0   = 94.0
	pauseRowH = 30.0
	pauseX    = 150.0
	pauseW    = 180.0
)

// pauseLabel is the label of pause entry i for the current mode.
func (w *World) pauseLabel(i int) string {
	switch i {
	case 0:
		return w.tr("pause.continue")
	case 1:
		if w.mode == modeCampaign {
			return w.tr("pause.restart")
		}
		return w.tr("pause.restartopen")
	case 2:
		return w.tr("pause.settings")
	}
	if w.mode == modeCampaign {
		return w.tr("pause.exit")
	}
	return w.tr("pause.exitopen")
}

// pauseItemY is the top edge of pause row i.
func pauseItemY(i int) float64 { return pauseY0 + float64(i)*pauseRowH }

func pauseItemAt(x, y float64) (int, bool) {
	if x < pauseX || x >= pauseX+pauseW {
		return 0, false
	}
	for i := 0; i < 4; i++ {
		iy := pauseItemY(i)
		if y >= iy-2 && y < iy+pauseRowH-4 {
			return i, true
		}
	}
	return 0, false
}

// updatePause drives the pause overlay (state stays stateRun, paused = true).
func (w *World) updatePause(dt float64) {
	w.speed = 0
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.pressed["escape"] {
		w.paused = false
		w.audioPlay(sndBounce, 0.45)
		return
	}
	if w.mouseOn && w.mouseMoved {
		if idx, ok := pauseItemAt(w.mouseX, w.mouseY); ok && idx != w.pauseIdx {
			w.pauseIdx = idx
			w.audioPlay(sndBounce, 0.4)
		}
	}
	if w.pressed["up"] {
		w.pauseIdx = (w.pauseIdx + 3) % 4
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["down"] {
		w.pauseIdx = (w.pauseIdx + 1) % 4
		w.audioPlay(sndBounce, 0.4)
	}
	activate := w.pressed["enter"]
	if w.pressed["fire"] {
		if w.mouseOn {
			if idx, ok := pauseItemAt(w.mouseX, w.mouseY); ok {
				w.pauseIdx = idx
				activate = true
			}
		} else {
			activate = true
		}
	}
	if !activate {
		return
	}
	w.audioPlay(sndPower, 0.5)
	switch w.pauseIdx {
	case 0:
		w.paused = false
	case 1:
		w.paused = false
		if w.mode == modeCampaign {
			w.startMode(modeCampaign, w.levelIdx)
		} else {
			w.startMode(w.mode, 0)
		}
	case 2:
		w.openSettings()
	case 3:
		w.paused = false
		if w.mode == modeCampaign {
			w.openSelect()
		} else {
			w.toTitle()
		}
	}
}

// -- result / game over -------------------------------------------------------

func (w *World) updateResult(dt float64) {
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto && !w.opts.AutoHold {
		if w.stateT > 0.8 {
			if w.resultNext >= 0 {
				w.startMode(modeCampaign, w.resultNext)
			} else {
				w.startMode(modeCampaign, 0)
			}
		}
		return
	}
	if w.pressed["escape"] {
		w.openSelect()
		return
	}
	if w.pressed["retry"] {
		w.startMode(modeCampaign, w.levelIdx)
		return
	}
	if w.pressed["enter"] || w.pressed["fire"] {
		if w.resultNext >= 0 {
			w.startMode(modeCampaign, w.resultNext)
		} else {
			w.openSelect()
		}
	}
}

func (w *World) updateOver(dt float64) {
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto && !w.opts.AutoHold {
		if w.stateT > 0.9 {
			switch w.mode {
			case modeCampaign:
				w.startMode(modeCampaign, w.levelIdx)
			case modeDaily:
				w.startMode(modeDaily, 0)
			default:
				w.startRun(w.continueZone())
			}
		}
		return
	}
	switch w.mode {
	case modeCampaign:
		if w.pressed["enter"] || w.pressed["fire"] || w.pressed["retry"] {
			w.startMode(modeCampaign, w.levelIdx)
			return
		}
		if w.pressed["escape"] || w.pressed["continue"] {
			w.openSelect()
		}
	case modeDaily:
		if w.pressed["enter"] || w.pressed["fire"] || w.pressed["retry"] {
			w.startMode(modeDaily, 0)
			return
		}
		if w.pressed["escape"] || w.pressed["continue"] {
			w.toTitle()
		}
	default: // endless
		if w.pressed["enter"] || w.pressed["fire"] {
			zone := w.continueZone()
			if w.demo() {
				zone = 0
			}
			w.startRun(zone)
			return
		}
		if w.pressed["retry"] {
			w.startRun(0)
			return
		}
		if w.pressed["escape"] || w.pressed["continue"] {
			w.toTitle()
		}
	}
}

// -- settings -----------------------------------------------------------------

const (
	settingsTabCount = 6
	settingsRowH     = 20.0
	settingsY0       = 66.0
	settingsVisible  = 7
	settingsTabY     = 30.0
	settingsTabH     = 16.0
)

func langIndex(code string) int {
	for i, c := range supportedLangs() {
		if c == code {
			return i
		}
	}
	return 0
}

// settingsRowsIn is how many rows the tab has.
func settingsRowsIn(tab int) int {
	switch tab {
	case 0:
		return 5 // video
	case 1:
		return 4 // audio
	case 2:
		return 3 + len(actionOrder) // controls: sensitivity, invert, deadzone + 10 bindings
	case 3:
		return 5 // assist
	case 4:
		return len(supportedLangs())
	default:
		return 2 // other: units, reset progress
	}
}

func cycleInt(list []int, cur, dir int) int {
	for i, v := range list {
		if v == cur {
			return list[((i+dir)%len(list)+len(list))%len(list)]
		}
	}
	return list[0]
}

func cycleStr(list []string, cur string, dir int) string {
	for i, v := range list {
		if v == cur {
			return list[((i+dir)%len(list)+len(list))%len(list)]
		}
	}
	return list[0]
}

func (w *World) onOff(b bool) string {
	if b {
		return w.tr("on")
	}
	return w.tr("off")
}

// settingsRowLabel is the left-hand label of a settings row.
func (w *World) settingsRowLabel(tab, row int) string {
	switch tab {
	case 0:
		return w.tr([]string{"row.display", "row.resolution", "row.scale", "row.vsync", "row.fps"}[row])
	case 1:
		return w.tr([]string{"row.master", "row.music", "row.sfx", "row.mute"}[row])
	case 2:
		if row < 3 {
			return w.tr([]string{"row.sensitivity", "row.inverty", "row.deadzone"}[row])
		}
		return w.tr("action." + actionOrder[row-3])
	case 3:
		return w.tr([]string{"row.shake", "row.flash", "row.assist", "row.autofire", "row.slow"}[row])
	case 4:
		return ""
	default:
		return w.tr([]string{"row.units", "row.reset"}[row])
	}
}

// settingsRowValue is the right-hand value string of a settings row.
func (w *World) settingsRowValue(tab, row int) string {
	s := &w.settings
	switch tab {
	case 0:
		switch row {
		case 0:
			return w.tr([]string{"val.display.windowed", "val.display.borderless", "val.display.fullscreen"}[modeIndex(s.Mode)])
		case 1:
			return itoa(s.Width) + "x" + itoa(s.Height)
		case 2:
			return itoa(s.RenderScale) + "%"
		case 3:
			return w.onOff(s.VSync)
		case 4:
			if s.FPSLimit == 0 {
				return w.tr("val.fps.uncapped")
			}
			return itoa(s.FPSLimit)
		}
	case 1:
		switch row {
		case 0:
			return itoa(s.MasterVol) + "%"
		case 1:
			return itoa(s.MusicVol) + "%"
		case 2:
			return itoa(s.SfxVol) + "%"
		case 3:
			return w.onOff(s.Muted)
		}
	case 2:
		switch row {
		case 0:
			return itoa(s.Sensitivity) + "%"
		case 1:
			return w.onOff(s.InvertY)
		case 2:
			return itoa(s.PadDeadzone) + "%"
		default:
			if w.rebindAct == actionOrder[row-3] {
				return w.tr("set.rebind")
			}
			return w.actionKeyLabels(actionOrder[row-3]) + "  |  " + w.actionPadLabels(actionOrder[row-3])
		}
	case 3:
		switch row {
		case 0:
			return itoa(s.Shake) + "%"
		case 1:
			return itoa(s.Flash) + "%"
		case 2:
			return w.tr("val.assist." + itoa(s.AimAssist))
		case 3:
			return w.onOff(s.AutoFire)
		case 4:
			return w.onOff(s.SlowMode)
		}
	case 4:
		return ""
	default:
		switch row {
		case 0:
			return w.tr("val.units." + s.Units)
		case 1:
			if w.resetArm > 0 {
				return w.tr("val.reset.confirm")
			}
			return w.tr("val.reset")
		}
	}
	return ""
}

// selectLang applies a language row immediately (language tab).
func (w *World) selectLang(idx int) {
	langs := supportedLangs()
	if idx < 0 || idx >= len(langs) {
		return
	}
	if w.settings.Lang != langs[idx] {
		w.settings.Lang = langs[idx]
		w.lang = langs[idx]
		w.commitSettings()
	}
}

// adjustSetting changes the setting at (tab,row) by dir (-1/+1). Enter uses
// dir=0: toggles flip, cycles advance, rebinds start listening, reset arms.
func (w *World) adjustSetting(tab, row, dir int) {
	s := &w.settings
	changed := true
	stepDir := dir
	if stepDir == 0 {
		stepDir = 1
	}
	switch tab {
	case 0:
		switch row {
		case 0:
			list := []settings.Mode{settings.Windowed, settings.Borderless, settings.Fullscreen}
			cur := modeIndex(s.Mode)
			s.Mode = list[((cur+stepDir)%3+3)%3]
		case 1:
			ci := 0
			for i, r := range resChoices {
				if r[0] == s.Width && r[1] == s.Height {
					ci = i
				}
			}
			ci = ((ci+stepDir)%len(resChoices) + len(resChoices)) % len(resChoices)
			s.Width, s.Height = resChoices[ci][0], resChoices[ci][1]
		case 2:
			s.RenderScale = cycleInt(scaleChoices, s.RenderScale, stepDir)
		case 3:
			s.VSync = !s.VSync
		case 4:
			s.FPSLimit = cycleInt(fpsChoices, s.FPSLimit, stepDir)
		}
	case 1:
		switch row {
		case 0:
			s.MasterVol = clampInt(s.MasterVol+stepDir*5, 0, 100)
		case 1:
			s.MusicVol = clampInt(s.MusicVol+stepDir*5, 0, 100)
		case 2:
			s.SfxVol = clampInt(s.SfxVol+stepDir*5, 0, 100)
		case 3:
			s.Muted = !s.Muted
		}
	case 2:
		switch row {
		case 0:
			s.Sensitivity = clampInt(s.Sensitivity+stepDir*5, 10, 100)
		case 1:
			s.InvertY = !s.InvertY
		case 2:
			s.PadDeadzone = clampInt(s.PadDeadzone+stepDir*5, 5, 50)
		default:
			if dir == 0 {
				w.startRebind(actionOrder[row-3])
				changed = false
			} else {
				changed = false
			}
		}
	case 3:
		switch row {
		case 0:
			s.Shake = clampInt(s.Shake+stepDir*5, 0, 100)
		case 1:
			s.Flash = clampInt(s.Flash+stepDir*5, 0, 100)
		case 2:
			s.AimAssist = cycleInt(assistChoices, s.AimAssist, stepDir)
		case 3:
			s.AutoFire = !s.AutoFire
		case 4:
			s.SlowMode = !s.SlowMode
		}
	case 4:
		w.selectLang(clampInt(row+dirAdjust(dir), 0, len(supportedLangs())-1))
		changed = false
	case 5:
		switch row {
		case 0:
			s.Units = cycleStr(unitsChoices, s.Units, stepDir)
		case 1:
			if dir == 0 {
				if w.resetArm > 0 {
					w.resetArm = 0
					w.resetProgress()
				} else {
					w.resetArm = 3.0
				}
			} else {
				changed = false
			}
		}
	}
	if changed {
		w.commitSettings()
	}
}

// dirAdjust translates the slider direction for the language list: Enter
// (dir 0) keeps the highlighted language, left/right move the selection.
func dirAdjust(dir int) int { return dir }

// resetProgress wipes campaign/endless/daily progress (keeps settings).
func (w *World) resetProgress() {
	w.progress = newProgress()
	w.rec = record{BestZone: -1, ContinueBalls: startBalls}
	if !w.opts.NoSave {
		saveProgress(w.progPath, w.progress)
		saveRecord(w.recPath, w.rec)
	}
	w.audioPlay(sndPower, 0.55)
	w.toast(w.tr("set.reset.done"))
}

// closeSettings leaves the settings page: back to title (cursor on Settings)
// or, when opened from pause, back to the pause menu with Settings selected.
func (w *World) closeSettings() {
	w.audioPlay(sndBounce, 0.45)
	w.rebindAct = ""
	w.resetArm = 0
	w.commitSettings()
	if w.setFromPause {
		w.setFromPause = false
		w.state = stateRun
		w.paused = true
		w.pauseIdx = 2
		return
	}
	w.toTitle()
	w.menuIdx = menuIdxSettings
}

// settingsTabAt maps a logical pixel onto a tab button.
func settingsTabAt(x, y float64) (int, bool) {
	if y < settingsTabY || y >= settingsTabY+settingsTabH {
		return 0, false
	}
	tw := (float64(viewW) - 40) / settingsTabCount
	idx := int((x - 20) / tw)
	if idx < 0 || idx >= settingsTabCount {
		return 0, false
	}
	return idx, true
}

// settingsRowAt maps a logical pixel onto a visible row of the current tab.
func (w *World) settingsRowAt(x, y float64) (int, bool) {
	if y < settingsY0 || x < 28 || x > viewW-28 {
		return 0, false
	}
	vis := int((y - settingsY0) / settingsRowH)
	if vis < 0 || vis >= settingsVisible {
		return 0, false
	}
	row := w.settingsTop() + vis
	if row >= settingsRowsIn(w.setTab) {
		return 0, false
	}
	return row, true
}

// settingsTop is the first visible row (keeps the cursor in the 7-row window).
func (w *World) settingsTop() int {
	n := settingsRowsIn(w.setTab)
	top := 0
	if w.setIdx >= settingsVisible {
		top = w.setIdx - settingsVisible + 1
	}
	if top > n-settingsVisible {
		top = maxInt(0, n-settingsVisible)
	}
	return top
}

func (w *World) setSettingsTab(tab int) {
	w.setTab = ((tab % settingsTabCount) + settingsTabCount) % settingsTabCount
	w.rebindAct = ""
	w.resetArm = 0
	if w.setTab == 4 {
		w.setIdx = langIndex(w.settings.Lang)
	} else {
		w.setIdx = 0
	}
	w.audioPlay(sndBounce, 0.4)
}

// updateSettings drives the six-tab settings page.
func (w *World) updateSettings(dt float64) {
	w.speed = 0
	w.lvl.animate(dt, w.t)
	w.placeCamera()
	if w.opts.Auto {
		w.toTitle()
		w.menuIdx = menuIdxSettings
		return
	}
	if w.resetArm > 0 {
		w.resetArm -= dt
		if w.resetArm <= 0 {
			w.resetArm = 0
		}
	}
	// Rebind capture takes over all input until a key/button or Esc arrives.
	if w.rebindAct != "" {
		w.pollRebind()
		return
	}
	if w.pressed["tabprev"] {
		w.setSettingsTab(w.setTab - 1)
	}
	if w.pressed["tabnext"] {
		w.setSettingsTab(w.setTab + 1)
	}
	// Mouse: hover selects, clicking a tab switches, clicking a row activates.
	if w.mouseOn && w.mouseMoved {
		if t, ok := settingsTabAt(w.mouseX, w.mouseY); ok && t != w.setTab {
			w.setSettingsTab(t)
		} else if row, ok := w.settingsRowAt(w.mouseX, w.mouseY); ok && row != w.setIdx {
			w.setIdx = row
			if w.setTab == 4 {
				w.selectLang(row)
			}
			w.audioPlay(sndBounce, 0.35)
		}
	}
	if w.pressed["fire"] && w.mouseOn {
		if t, ok := settingsTabAt(w.mouseX, w.mouseY); ok {
			if t != w.setTab {
				w.setSettingsTab(t)
			}
		} else if row, ok := w.settingsRowAt(w.mouseX, w.mouseY); ok {
			if row != w.setIdx {
				w.setIdx = row
				if w.setTab == 4 {
					w.selectLang(row)
				}
			}
			w.adjustSetting(w.setTab, w.setIdx, 0)
		}
	}
	n := settingsRowsIn(w.setTab)
	if w.pressed["up"] {
		w.setIdx = (w.setIdx + n - 1) % n
		w.resetArm = 0
		if w.setTab == 4 {
			w.selectLang(w.setIdx)
		}
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["down"] {
		w.setIdx = (w.setIdx + 1) % n
		w.resetArm = 0
		if w.setTab == 4 {
			w.selectLang(w.setIdx)
		}
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["left"] {
		w.adjustSetting(w.setTab, w.setIdx, -1)
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["right"] {
		w.adjustSetting(w.setTab, w.setIdx, 1)
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["enter"] {
		// Enter on video/audio/assist toggles or cycles; on controls starts a
		// rebind; on language confirms the highlighted row; on other arms reset.
		w.adjustSetting(w.setTab, w.setIdx, 0)
		w.audioPlay(sndBounce, 0.4)
	}
	if w.pressed["escape"] {
		w.closeSettings()
	}
}
