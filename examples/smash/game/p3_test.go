package game

// Phase 3 tests: the demo build cut (chapter 1 only, two endless zones, three
// achievements, zen locked) and its save inheritance.

import "testing"

func demoWorld(t *testing.T) *World {
	t.Helper()
	w := runWorld(t, Options{Seed: 1, Demo: true})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	return w
}

func TestDemoZenLockedAndTitleBadge(t *testing.T) {
	w := demoWorld(t)
	if w.state != stateTitle {
		t.Fatalf("expected title, got %s", w.stateName())
	}
	if w.titleLabel(3) != w.tr("mode.zen") {
		t.Errorf("zen label = %q", w.titleLabel(3))
	}
	w.menuIdx = 3
	w.titleActivate()
	if w.state != stateTitle {
		t.Fatalf("demo zen should stay on title, got %s", w.stateName())
	}
	if w.toastT <= 0 || w.toastText != w.tr("demo.locked") {
		t.Errorf("expected locked toast, got %q (t=%.2f)", w.toastText, w.toastT)
	}
	// The full build still enters zen.
	full := runWorld(t, Options{Seed: 1})
	if err := full.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	full.menuIdx = 3
	full.titleActivate()
	if full.state != stateRun || full.mode != modeZen {
		t.Fatalf("full zen should start, got %s/%v", full.stateName(), full.mode)
	}
}

func TestDemoSelectStaysInChapterOne(t *testing.T) {
	w := demoWorld(t)
	w.progress.Unlocked = campaignCount // a save inherited from the full game
	w.openSelect()
	if w.selCh != 0 {
		t.Fatalf("demo select should open on chapter 1, got %d", w.selCh)
	}
	tap := func(a string) {
		w.held[a] = true
		stepWorld(w, 1.0/60)
		w.held[a] = false
		stepWorld(w, 1.0/60)
	}
	tap("down")
	if w.selCh != 0 {
		t.Fatalf("down moved demo select to chapter %d", w.selCh)
	}
	w.selectMoveTo(3, 2)
	if w.selCh != 0 {
		t.Fatalf("selectMoveTo let the demo cursor leave chapter 1: %d", w.selCh)
	}
	// Jumping straight into a locked level falls back to 1-1.
	w.startMode(modeCampaign, 20)
	if w.levelIdx != 0 {
		t.Fatalf("demo startMode(20) landed on %d, want 0", w.levelIdx)
	}
	// Level 8 is still playable.
	w.progress.Unlocked = campaignCount
	w.startMode(modeCampaign, 7)
	if w.levelIdx != 7 || w.def.ID != "1-8" {
		t.Fatalf("demo 1-8 did not start: idx=%d id=%q", w.levelIdx, w.def.ID)
	}
}

func TestDemoCampaignEndsAfterLevelEight(t *testing.T) {
	w := demoWorld(t)
	w.progress.Unlocked = campaignCount
	w.startMode(modeCampaign, 7)
	w.smashed = w.totalGlass
	w.levelComplete()
	if w.state != stateResult {
		t.Fatalf("expected result screen, got %s", w.stateName())
	}
	if w.resultNext != -1 {
		t.Fatalf("demo 1-8 should not offer 2-1, resultNext=%d", w.resultNext)
	}
	if w.countCleared() != 1 {
		t.Errorf("demo countCleared = %d, want 1", w.countCleared())
	}
	// 1-7 still chains to 1-8.
	w.startMode(modeCampaign, 6)
	w.levelComplete()
	if w.resultNext != 7 {
		t.Fatalf("demo 1-7 should offer 1-8, resultNext=%d", w.resultNext)
	}
}

func TestDemoEndlessStopsAtZoneTwo(t *testing.T) {
	w := demoWorld(t)
	w.startMode(modeEndless, 0)
	w.invuln = 100
	w.z = float64(demoEndlessZones)*zoneLen - 0.2
	w.speed = runSpeed
	w.zone = int(w.z / zoneLen)
	for i := 0; i < 30 && w.state == stateRun; i++ {
		stepWorld(w, 1.0/60)
	}
	if w.state != stateOver {
		t.Fatalf("demo endless should end at zone 2, state=%s z=%.1f", w.stateName(), w.z)
	}
	if w.rec.BestZone != 0 {
		t.Errorf("demo endless should not checkpoint past zone 1: BestZone=%d", w.rec.BestZone)
	}
	// The full build keeps flying past zone 2.
	full := runWorld(t, Options{Seed: 1})
	if err := full.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	full.startMode(modeEndless, 0)
	full.invuln = 100
	full.z = float64(demoEndlessZones)*zoneLen + 1
	for i := 0; i < 30; i++ {
		stepWorld(full, 1.0/60)
	}
	if full.state != stateRun {
		t.Fatalf("full endless ended early at z=%.1f: %s", full.z, full.stateName())
	}
}

func TestDemoAchievementSubset(t *testing.T) {
	w := demoWorld(t)
	w.unlockAch(achFirstBreak)
	w.unlockAch(achCombo10) // not in the demo subset
	w.unlockAch(achCh1Clear)
	if !w.progress.Achievements[achFirstBreak] || !w.progress.Achievements[achCh1Clear] {
		t.Fatalf("demo subset achievements were not recorded: %v", w.progress.Achievements)
	}
	if w.progress.Achievements[achCombo10] {
		t.Fatalf("demo unlocked an achievement outside its subset")
	}
	// A full build unlocks anything.
	full := runWorld(t, Options{Seed: 1})
	if err := full.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	full.unlockAch(achCombo10)
	if !full.progress.Achievements[achCombo10] {
		t.Fatalf("full build failed to unlock %s", achCombo10)
	}
}

func TestDemoCopyLocalizedInAllLanguages(t *testing.T) {
	for _, code := range supportedLangs() {
		tb := langTable(code)
		for _, k := range []string{"demo.badge", "demo.locked", "demo.select.hint", "demo.result", "demo.over"} {
			if tb[k] == "" {
				t.Errorf("%s: missing %s", code, k)
			}
		}
	}
}
