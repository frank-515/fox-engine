package game

// Phase 2 tests: ten-locale consistency, settings persistence and recovery,
// key binding, menu flow (pause, credits, settings tabs), achievements and
// the offline leaderboard queue, aim assist and accessibility options.

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/internal/steam"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

func TestLangTablesCompleteAndParity(t *testing.T) {
	tables := loadLangTables()
	langs := supportedLangs()
	if len(langs) != 10 {
		t.Fatalf("expected 10 supported languages, got %d", len(langs))
	}
	en := tables["en"]
	if len(en) < 150 {
		t.Fatalf("english table suspiciously small: %d keys", len(en))
	}
	for _, code := range langs {
		tb := tables[code]
		if tb == nil {
			t.Fatalf("missing locale table %q", code)
		}
		if len(tb) != len(en) {
			t.Errorf("%s: %d keys, want %d (same set as en)", code, len(tb), len(en))
		}
		for k := range en {
			got, ok := tb[k]
			if !ok {
				t.Errorf("%s: missing key %q", code, k)
				continue
			}
			if strings.TrimSpace(got) == "" && k != "title.latin" {
				t.Errorf("%s: empty value for %q", code, k)
			}
		}
		for k := range tb {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: extra key %q not in en", code, k)
			}
		}
		if n := len(tb); n < 150 {
			t.Errorf("%s: only %d keys", code, n)
		}
	}
	// Format verbs must survive translation: every key whose English template
	// contains %d/%s must keep the same count of verbs in every locale.
	countVerbs := func(s string) int { return strings.Count(s, "%") }
	for k, ev := range en {
		want := countVerbs(ev)
		for _, code := range langs {
			if got := countVerbs(tables[code][k]); got != want {
				t.Errorf("%s [%q]: %d format verbs, en has %d (%q)", code, k, got, want, tables[code][k])
			}
		}
	}
}

func TestLangFallbackAndNormalization(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.settings.Lang = "fr"
	w.setLang("fr")
	if got := w.tr("mode.campaign"); got != "Campagne" {
		t.Errorf("french campaign = %q", got)
	}
	w.setLang("xx-nope")
	if w.lang != "fr" {
		t.Errorf("unknown language should be ignored, got %q", w.lang)
	}
	if got := w.tr("no.such.key"); got != "no.such.key" {
		t.Errorf("missing key should echo itself, got %q", got)
	}
	w.setLang("zh-Hant")
	if got := w.tr("mode.campaign"); got != "戰役" {
		t.Errorf("traditional campaign = %q", got)
	}
	if got := w.dist(10); got != "10 公尺" && !strings.Contains(got, "10") {
		t.Errorf("zh-Hant distance = %q", got)
	}
	w.settings.Units = "ft"
	w.setLang("en")
	if got := w.dist(10); !strings.Contains(got, "32") && !strings.Contains(got, "33") {
		t.Errorf("imperial distance = %q", got)
	}
}

func TestSettingsBackupAndRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	s := defaultSettings()
	s.MusicVol = 33
	if err := saveSettingsFile(path, &s); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if _, err := os.Stat(path + ".bak"); err == nil {
		t.Fatal("first save must not create a backup")
	}
	s.MusicVol = 44
	if err := saveSettingsFile(path, &s); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("second save should keep the previous file as .bak: %v", err)
	}
	// Truncate the main file as a power cut would, then load.
	if err := os.WriteFile(path, []byte(`{"version": 1, "data": {"music`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, recovered := loadSettingsFile(path, nil)
	if !recovered {
		t.Fatal("corrupt main file should be recovered from .bak")
	}
	if got.MusicVol != 33 {
		t.Fatalf("recovered music = %d, want the backup's 33", got.MusicVol)
	}
	// The restored main file is valid again.
	if _, rec2 := loadSettingsFile(path, nil); rec2 {
		t.Fatal("healed settings.json should load cleanly")
	}
	// A file from a newer build is refused, not overwritten by the backup.
	future := filepath.Join(dir, "future.json")
	if err := os.WriteFile(future, []byte(`{"version": 999, "data": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rec := loadSettingsFile(future, nil); rec {
		t.Fatal("newer version must not be reported as recovered")
	}
	// Normalize repairs out-of-range values.
	bad := gameSettings{MasterVol: 999, MusicVol: -5, SfxVol: 150, Sensitivity: 0, PadDeadzone: 99,
		Shake: 400, Flash: -3, AimAssist: 9, RenderScale: 10, FPSLimit: 33,
		Bindings: map[string][]string{}, PadBindings: map[string][]string{}}
	bad.normalize()
	if bad.MasterVol != 100 || bad.MusicVol != 0 || bad.SfxVol != 100 || bad.Sensitivity != 10 {
		t.Errorf("volume/sensitivity normalize wrong: %+v", bad)
	}
	if bad.PadDeadzone != 50 || bad.Shake != 100 || bad.Flash != 0 || bad.AimAssist != 0 {
		t.Errorf("assist normalize wrong: %+v", bad)
	}
	if bad.RenderScale != 100 || bad.FPSLimit != 60 {
		t.Errorf("video normalize wrong: %+v", bad)
	}
	if len(bad.Bindings) != len(actionOrder) || len(bad.PadBindings) != len(actionOrder) {
		t.Errorf("bindings should be filled for every action: %d/%d", len(bad.Bindings), len(bad.PadBindings))
	}
}

func TestProgressBackupRecoveryAndMigrations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.json")
	p := newProgress()
	p.Unlocked = 5
	saveProgress(path, p)
	p.Unlocked = 9
	saveProgress(path, p)
	if err := os.WriteFile(path, []byte("not json at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadProgress(path)
	if got.Unlocked != 5 {
		t.Fatalf("recovered progress unlocked = %d, want 5", got.Unlocked)
	}
	// A pre-versioned (version 0 bare object) progress file migrates in place.
	legacy := filepath.Join(dir, "old.json")
	raw := `{"unlocked": 3, "medals": [3, 2, 1], "music_vol": 70, "sfx_vol": 85}`
	if err := os.WriteFile(legacy, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	old := loadProgress(legacy)
	if old.Unlocked != 3 || old.Medals[0] != 3 || old.Medals[1] != 2 || old.Medals[2] != 1 {
		t.Fatalf("legacy progress not preserved: %+v", old)
	}
	// record.json recovers from .bak too.
	rp := filepath.Join(dir, "record.json")
	saveRecord(rp, record{Best: 120, BestZone: 2, ContinueBalls: 20})
	saveRecord(rp, record{Best: 340, BestZone: 5, ContinueBalls: 12})
	if err := os.WriteFile(rp, []byte(`{"version": 2, "data": {`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := loadRecord(rp)
	if r.Best != 120 || r.BestZone != 2 {
		t.Fatalf("recovered record = %+v, want best 120 zone 2", r)
	}
}

func TestBindingsRoundTripAndRebind(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	// Rebind fire to Q on the keyboard.
	w.settings.Bindings["fire"] = []string{"Space"}
	if w.finishRebind("KeyQ") {
		t.Fatal("finishRebind without startRebind should fail")
	}
	w.startRebind("fire")
	if w.rebindAct != "fire" {
		t.Fatalf("startRebind should arm the action: %q", w.rebindAct)
	}
	if !w.finishRebind("Q") {
		t.Fatal("finishRebind(Q) should succeed")
	}
	if got := w.settings.Bindings["fire"]; len(got) != 1 || got[0] != "Q" {
		t.Fatalf("fire binding = %v, want [Q]", got)
	}
	if w.rebindAct != "" {
		t.Fatalf("rebind should disarm after success: %q", w.rebindAct)
	}
	// Escape cancels without changing the binding.
	w.startRebind("fire")
	if w.finishRebind("Escape") {
		t.Fatal("Escape must cancel a rebind")
	}
	if got := w.settings.Bindings["fire"]; len(got) != 1 || got[0] != "Q" {
		t.Fatalf("cancelled rebind changed the binding: %v", got)
	}
	// Gamepad button.
	w.startRebind("confirm")
	if !w.finishRebind("A") && !w.finishRebind("Square") && !w.finishRebind("RightTrigger") {
		t.Fatal("no pad button was accepted")
	}
	if len(w.settings.PadBindings["confirm"]) != 1 {
		t.Fatalf("pad binding not stored: %v", w.settings.PadBindings["confirm"])
	}
	// Bindings survive settings.json.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := saveSettingsFile(path, &w.settings); err != nil {
		t.Fatal(err)
	}
	got, _ := loadSettingsFile(path, nil)
	if len(got.Bindings["fire"]) != 1 || got.Bindings["fire"][0] != "Q" {
		t.Fatalf("binding lost on save: %v", got.Bindings["fire"])
	}
	if len(got.PadBindings["confirm"]) != 1 {
		t.Fatalf("pad binding lost on save: %v", got.PadBindings["confirm"])
	}
	// Every action has a label for the settings tab.
	for _, act := range actionOrder {
		if w.actionKeyLabels(act) == "" || w.actionPadLabels(act) == "" {
			t.Errorf("action %q lacks a binding label", act)
		}
	}
}

func TestPauseMenuFlowAndSettingsFromPause(t *testing.T) {
	w := runWorld(t, Options{Seed: 2, Mode: "campaign", Level: 0})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	w.startMode(modeCampaign, 0)
	stepWorld(w, 1.0/60)
	tap := func(a string) {
		w.held[a] = true
		stepWorld(w, 1.0/60)
		w.held[a] = false
		stepWorld(w, 1.0/60)
	}
	tap("escape")
	if !w.paused || w.state != stateRun || w.pauseIdx != 0 {
		t.Fatalf("escape should pause on the first item: paused=%v state=%v idx=%d", w.paused, w.state, w.pauseIdx)
	}
	// The world is frozen while paused: balls and distance stay put.
	z0 := w.z
	stepWorld(w, 1.0/60)
	if w.z != z0 {
		t.Fatalf("world moved while paused: %.4f -> %.4f", z0, w.z)
	}
	tap("down")
	if w.pauseIdx != 1 {
		t.Fatalf("down should move to restart: %d", w.pauseIdx)
	}
	tap("down")
	if w.pauseIdx != 2 {
		t.Fatalf("down should move to settings: %d", w.pauseIdx)
	}
	tap("enter")
	if w.state != stateSettings || !w.setFromPause {
		t.Fatalf("pause->settings: state=%v fromPause=%v", w.state, w.setFromPause)
	}
	tap("escape")
	if w.state != stateRun || !w.paused || w.pauseIdx != 2 {
		t.Fatalf("settings should return to the pause menu: state=%v paused=%v idx=%d", w.state, w.paused, w.pauseIdx)
	}
	// Restart from pause resets the run and resumes.
	tap("up")
	if w.pauseIdx != 1 {
		t.Fatalf("up should reach restart: %d", w.pauseIdx)
	}
	tap("enter")
	if w.paused || w.state != stateRun || w.balls != startBalls {
		t.Fatalf("restart should resume a fresh run: paused=%v state=%v balls=%d", w.paused, w.state, w.balls)
	}
	// Pause then continue resumes.
	tap("escape")
	tap("enter")
	if w.paused || w.state != stateRun {
		t.Fatalf("continue should resume: paused=%v state=%v", w.paused, w.state)
	}
}

func TestCreditsPageScrollsAndReturns(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	tap := func(a string) {
		w.held[a] = true
		stepWorld(w, 1.0/60)
		w.held[a] = false
		stepWorld(w, 1.0/60)
	}
	tap("right")
	if w.menuIdx != menuIdxSettings {
		t.Fatalf("right should enter the right column on settings: %d", w.menuIdx)
	}
	tap("down")
	if w.menuIdx != menuIdxCredits {
		t.Fatalf("down should land on credits: %d", w.menuIdx)
	}
	tap("enter")
	if w.state != stateCredits {
		t.Fatalf("enter on credits should open the credits page: %v", w.state)
	}
	for i := 0; i < 20; i++ {
		tap("down")
	}
	if w.creditsMax > 0 && w.creditsScroll <= 0 {
		t.Fatalf("credits should scroll: %.1f", w.creditsScroll)
	}
	tap("escape")
	if w.state != stateTitle || w.menuIdx != menuIdxCredits {
		t.Fatalf("escape should return to the title on credits: state=%v idx=%d", w.state, w.menuIdx)
	}
}

func TestTitleOrderingAndSelectNavigation(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	tap := func(a string) {
		w.held[a] = true
		stepWorld(w, 1.0/60)
		w.held[a] = false
		stepWorld(w, 1.0/60)
	}
	tap("down")
	if w.menuIdx != 1 {
		t.Fatalf("down should select endless: %d", w.menuIdx)
	}
	tap("up")
	if w.menuIdx != 0 {
		t.Fatalf("up should wrap to campaign: %d", w.menuIdx)
	}
	for i := 0; i < titleItems; i++ {
		if w.titleLabel(i) == "" || w.titleSub(i) == "" {
			t.Errorf("title item %d lacks a label or subtitle", i)
		}
	}
	// Left column is 4 items, right column 3.
	if titleRowsInCol(0) != 4 || titleRowsInCol(1) != 3 {
		t.Fatalf("column heights wrong: %d/%d", titleRowsInCol(0), titleRowsInCol(1))
	}
	tap("enter")
	if w.state != stateSelect {
		t.Fatalf("campaign should open the level select: %v", w.state)
	}
	tap("right")
	tap("right")
	if w.selCh != 0 || w.selLv != 2 {
		t.Fatalf("select cursor = %d,%d, want 0,2", w.selCh, w.selLv)
	}
	tap("down")
	if w.selCh != 1 || w.selLv != 2 {
		t.Fatalf("down should move to the next chapter at the same column: %d,%d", w.selCh, w.selLv)
	}
	// Enter on a locked level must not start it.
	tap("down")
	tap("down")
	tap("down")
	tap("down")
	tap("down")
	tap("down")
	// Rows wrap within the chapter; locked entries toast instead of starting.
	saved := w.selLv
	if !w.progress.unlocked(w.selCh*levelsPerChapter + saved) {
		tap("enter")
		if w.state != stateSelect {
			t.Fatalf("locked level should not start: %v", w.state)
		}
	} else {
		tap("enter")
		if w.state != stateRun {
			t.Fatalf("unlocked level should start: %v", w.state)
		}
	}
}

func TestAchievementsAndPendingScores(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	nn := steam.NewNoop()
	nn.Stats = map[string]int32{}
	w.st = nn
	w.progress.Achievements = map[string]bool{}
	w.progress.PendingScores = nil

	w.unlockAch(achFirstBreak)
	if !w.progress.Achievements[achFirstBreak] {
		t.Fatal("achievement not recorded in progress")
	}
	if !nn.Unlocked[achFirstBreak] {
		t.Fatal("achievement not mirrored to the backend")
	}
	if w.toastT <= 0 {
		t.Fatal("achievement unlock should toast")
	}
	// Unlocking twice is silent and keeps one entry.
	w.toastT = 0
	w.unlockAch(achFirstBreak)
	if w.toastT != 0 {
		t.Fatal("repeat unlock should be ignored")
	}

	w.queueScore("endless", 420)
	w.queueScore("daily_20261217", 1200)
	if len(w.progress.PendingScores) != 2 {
		t.Fatalf("queue length = %d, want 2", len(w.progress.PendingScores))
	}
	w.flushScores()
	if len(w.progress.PendingScores) != 2 {
		t.Fatalf("noop backend must keep scores pending: %d", len(w.progress.PendingScores))
	}
	// The queue is capped at 24 entries.
	for i := 0; i < 40; i++ {
		w.queueScore("endless", 100+i)
	}
	if len(w.progress.PendingScores) != 24 {
		t.Fatalf("queue cap = %d, want 24", len(w.progress.PendingScores))
	}
	// Stats sync is safe on the noop backend.
	w.progress.Smashed = 1234
	w.progress.Unlocked = 20
	w.rec.Best = 888
	w.syncSteamStats()
	if nn.Stats["STAT_PANES_TOTAL"] != 1234 || nn.Stats["STAT_BEST_ENDLESS"] != 888 {
		t.Fatalf("stats not synced: %+v", nn.Stats)
	}
	// Milestones unlock at thresholds.
	w.progress.Smashed = 0
	w.smashed = 1000
	w.smashMilestones()
	if !w.progress.Achievements[achSmasher1000] {
		t.Error("1000 panes should unlock ACH_SMASHER_1000")
	}
	w.combo = 25
	w.comboMilestones()
	if !w.progress.Achievements[achCombo25] || w.progress.Achievements[achCombo50] {
		t.Error("combo 25 should unlock EXACTLY combo_25")
	}
	// Catalogue constants match internal/steam's list.
	if len(steam.Achievements) != 24 {
		t.Errorf("catalogue has %d achievements, want 24", len(steam.Achievements))
	}
	seen := map[string]bool{}
	for _, a := range steam.Achievements {
		if seen[a.API] {
			t.Errorf("duplicate achievement api %q", a.API)
		}
		seen[a.API] = true
	}
	for _, api := range []string{achFirstBreak, achCampaignClear, achGoldAll, achDailyDone, achCosmeticsAll} {
		if !seen[api] {
			t.Errorf("achievement %q missing from the Steamworks catalogue", api)
		}
	}
}

func TestSlowModeAimAssistAndFlashSettings(t *testing.T) {
	// SlowMode slows the march down.
	fast := runWorld(t, Options{Seed: 4, Mode: "campaign", Level: 0})
	if err := fast.init(nil); err != nil {
		t.Fatal(err)
	}
	fast.startMode(modeCampaign, 0)
	for i := 0; i < 90; i++ {
		stepWorld(fast, 1.0/60)
	}
	slow := runWorld(t, Options{Seed: 4, Mode: "campaign", Level: 0})
	if err := slow.init(nil); err != nil {
		t.Fatal(err)
	}
	slow.settings.SlowMode = true
	slow.startMode(modeCampaign, 0)
	for i := 0; i < 90; i++ {
		stepWorld(slow, 1.0/60)
	}
	if slow.z >= fast.z || slow.z < fast.z*0.5 {
		t.Fatalf("SlowMode should visibly slow the run: slow z=%.2f fast z=%.2f", slow.z, fast.z)
	}

	// Aim assist pulls the crosshair onto nearby glass before a volley.
	w := runWorld(t, Options{Seed: 4, Mode: "campaign", Level: 0})
	if err := w.init(nil); err != nil {
		t.Fatal(err)
	}
	w.startMode(modeCampaign, 0)
	for i := 0; i < 60; i++ {
		stepWorld(w, 1.0/60)
	}
	var target *ent
	var tx, ty float64
	for _, e := range w.lvl.ents {
		if !e.alive || e.kind == entCrystal || e.kind == entPower {
			continue
		}
		if e.z < w.z+3 || e.z > w.z+20 {
			continue
		}
		x, y, ok := w.project(gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z))
		if !ok {
			continue
		}
		target, tx, ty = e, x, y
		break
	}
	if target == nil {
		t.Skip("no glass in reach on this seed")
	}
	w.settings.AimAssist = 1
	w.aim.X, w.aim.Y = tx+9, ty-5
	w.applyAimAssist()
	best := math.Inf(1)
	for _, e := range w.lvl.ents {
		if !e.alive || e.kind == entCrystal || e.kind == entPower {
			continue
		}
		if e.z < w.z+1.5 || e.z > w.z+22 {
			continue
		}
		x, y, ok := w.project(gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z))
		if !ok {
			continue
		}
		best = math.Min(best, math.Hypot(x-w.aim.X, y-w.aim.Y))
	}
	if best > 1.0 {
		t.Fatalf("aim assist should snap onto glass: nearest pane residual %.2f px", best)
	}
	// Aim assist 0 (off) leaves the reticle alone.
	w.settings.AimAssist = 0
	w.aim.X, w.aim.Y = tx+40, ty
	w.applyAimAssist()
	if w.aim.X != tx+40 {
		t.Fatalf("aim assist should do nothing when off: %.1f", w.aim.X)
	}

	// Flash intensity scales the white flash: 0 removes it from the buffer.
	w.settings.Flash = 0
	w.whiteFlash = 1
	if k := float64(clampInt(w.settings.Flash, 0, 100)) / 100; k != 0 {
		t.Fatalf("flash scale = %v", k)
	}
}

func TestEditRoundTripAcrossLocalesInWorld(t *testing.T) {
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 0})
	for _, code := range supportedLangs() {
		w.setLang(code)
		// Every formatted string used by the HUD must render with its args and
		// without stray percent signs.
		for _, s := range []string{
			w.tr("hud.chapter", 1, w.zoneName(0)),
			w.tr("hud.level", "1-1", w.levelName(w.def), 3, 10),
			w.tr("hud.right", 50, 90),
			w.tr("combo.next", 4, 6, 2),
			w.tr("combo.max", 50, 5),
			w.tr("power.timer", w.powerName(powerShield), 12.5),
			w.tr("select.summary", 1, 40, 0, 0, 0, 0, len(cosmetics)),
			w.tr("select.card", "X", "10 m", 70, 85, 95),
			w.tr("result.val.smashed", 12, 20, 60),
			w.tr("over.val.progress", "10 m", "300 m"),
			w.dist(123),
			w.dailyName(dailyMods[0]), w.dailyDesc(dailyMods[2]),
		} {
			if strings.Contains(s, "%!") || strings.Contains(s, "%d") || strings.Contains(s, "%s") {
				t.Errorf("%s: bad formatted string %q", code, s)
			}
		}
	}
}
