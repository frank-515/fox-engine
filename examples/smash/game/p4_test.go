package game

// Phase 4 tests: release-freeze checks. The achievement catalogue is audited
// statically (every Steamworks API has a real trigger site, nothing unlocks at
// a fresh start), the QA unlock hook walks all 24 through the normal path, the
// credits name every licence, and a simulated three-hour soak keeps the game
// loop and save code running without a panic.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/internal/steam"
)

// TestNoAchievementsAtFreshStart: a brand-new profile that just sits on the
// menus and starts a level without firing must not have any achievement
// unlocked — no hidden triggers.
func TestNoAchievementsAtFreshStart(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	if len(w.progress.Achievements) != 0 {
		t.Fatalf("fresh profile already has achievements: %v", w.progress.Achievements)
	}
	// Sit on the title, browse every menu page, start 1-1 and let it run for a
	// few seconds without shooting.
	for i := 0; i < 180; i++ {
		stepWorld(w, 1.0/60)
	}
	for _, st := range []state{stateSelect, stateSettings, stateCredits, stateTitle} {
		w.state = st
		for i := 0; i < 60; i++ {
			stepWorld(w, 1.0/60)
		}
	}
	w.startMode(modeCampaign, 0)
	for i := 0; i < 600 && w.state == stateRun; i++ {
		stepWorld(w, 1.0/60)
	}
	if len(w.progress.Achievements) != 0 {
		t.Fatalf("passive session unlocked achievements: %v", w.progress.Achievements)
	}
}

// TestEveryAchievementHasTriggerSite parses the non-test sources of this
// package and asserts that every API in the Steamworks catalogue is named by a
// constant that some other file actually references (a trigger site in world,
// physics or achievements logic). This catches a catalogue entry that exists
// on Steamworks but could never fire in the game.
func TestEveryAchievementHasTriggerSite(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parse package: %v", err)
	}
	consts := map[string]string{} // const identifier -> string value
	uses := map[string]int{}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.ValueSpec:
					if len(x.Values) == 1 {
						if lit, ok := x.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING && len(x.Names) == 1 {
							if v, err := strconv.Unquote(lit.Value); err == nil {
								consts[x.Names[0].Name] = v
							}
						}
					}
				case *ast.Ident:
					uses[x.Name]++
				}
				return true
			})
		}
	}
	if len(steam.Achievements) == 0 {
		t.Fatal("empty Steamworks achievement catalogue")
	}
	byAPI := map[string]string{}
	for name, val := range consts {
		if strings.HasPrefix(val, "ACH_") {
			byAPI[val] = name
		}
	}
	for _, a := range steam.Achievements {
		name := byAPI[a.API]
		if name == "" {
			t.Errorf("%s: no achievement constant with this API value", a.API)
			continue
		}
		// One occurrence is the declaration itself; anything ≥2 means some
		// non-test file mentions the constant (a trigger site).
		if uses[name] < 2 {
			t.Errorf("%s (%s): constant is declared but never referenced — no trigger site", a.API, name)
		}
	}
}

// TestDebugUnlockAllAchievements walks every achievement through the normal
// unlockAch path (one at a time and then together), checks progress + backend +
// persisted file, idempotency and the demo cut.
func TestDebugUnlockAllAchievements(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	nn := steam.NewNoop()
	w.st = nn
	w.progress.Achievements = map[string]bool{}
	w.progPath = filepath.Join(t.TempDir(), "progress.json")

	if _, err := w.DebugUnlockAchievements("ACH_NOPE"); err == nil {
		t.Fatal("unknown achievement should be an error")
	}
	one, err := w.DebugUnlockAchievements(achFirstBreak)
	if err != nil || len(one) != 1 || one[0] != achFirstBreak {
		t.Fatalf("single unlock: %v %v", one, err)
	}
	if !w.progress.Achievements[achFirstBreak] || !nn.Unlocked[achFirstBreak] {
		t.Fatal("single unlock did not record in progress and backend")
	}

	got, err := w.DebugUnlockAchievements("all")
	if err != nil {
		t.Fatalf("unlock all: %v", err)
	}
	if len(got) != len(steam.Achievements)-1 {
		t.Fatalf("unlocked %d more, want %d", len(got), len(steam.Achievements)-1)
	}
	if len(w.progress.Achievements) != len(steam.Achievements) {
		t.Fatalf("progress has %d achievements, want %d", len(w.progress.Achievements), len(steam.Achievements))
	}
	for _, a := range steam.Achievements {
		if !w.progress.Achievements[a.API] || !nn.Unlocked[a.API] {
			t.Errorf("%s missing after unlock all", a.API)
		}
	}
	// A second pass is a no-op (no deadlock, no duplicate unlock).
	again, err := w.DebugUnlockAchievements("all")
	if err != nil || len(again) != 0 {
		t.Fatalf("second unlock all: %v %v", again, err)
	}
	// The save file holds all 24 (persistence path, not just memory).
	disk, err := os.ReadFile(w.progPath)
	if err != nil {
		t.Fatalf("progress file: %v", err)
	}
	p2 := loadProgress(w.progPath)
	if len(p2.Achievements) != len(steam.Achievements) {
		t.Fatalf("reloaded save has %d achievements (%d bytes)", len(p2.Achievements), len(disk))
	}

	// Demo build: only its three-achievement subset is allowed.
	d := demoWorld(t)
	d.progress.Achievements = map[string]bool{}
	if _, err := d.DebugUnlockAchievements(achCombo10); err == nil {
		t.Fatal("demo build unlocked an achievement outside its subset")
	}
	if d.progress.Achievements[achCombo10] {
		t.Fatal("demo build recorded an achievement outside its subset")
	}
	if got, err := d.DebugUnlockAchievements(achCh1Clear); err != nil || len(got) != 1 {
		t.Fatalf("demo subset unlock: %v %v", got, err)
	}
}

// TestCreditsListEveryLicence: each interface language's credits page must
// name the font, the marble textures and every open-source licence family the
// shipped binary actually links.
func TestCreditsListEveryLicence(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("lang", "*.json"))
	if err != nil || len(files) != 10 {
		t.Fatalf("expected 10 language files, got %d (%v)", len(files), err)
	}
	need := []string{"Fusion Pixel", "OFL", "ambientCG", "CC0", "Go:", "Apache-2.0", "BSD-3-Clause", "MIT", "oggvorbis", "rasterx", "x/image", "purego", "Ebiten"}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		body := m["credits.body"]
		for _, tok := range need {
			if !strings.Contains(body, tok) {
				t.Errorf("%s: credits.body is missing %q", filepath.Base(f), tok)
			}
		}
	}
}

// soakRun plays simulated game time across campaign (bot, 40 levels), endless,
// daily and zen. It returns the frames played, the run count and the live heap
// (KB) after a warm-up plus a forced GC, then after the final run.
func soakRun(t *testing.T, target int) (frames, runs int, warmKB, endKB uint64) {
	runMode := func(mode string, level int, seed uint64, limit int) int {
		w, err := NewWorld(Options{NoAudio: true, NoSave: true, Deterministic: true, Auto: true, Mode: mode, Level: level, Seed: seed})
		if err != nil {
			t.Fatalf("NewWorld(%s): %v", mode, err)
		}
		if err := w.init(nil); err != nil {
			t.Fatalf("init(%s): %v", mode, err)
		}
		c := testCtx(1.0 / 60)
		for i := 0; i < limit; i++ {
			w.update(c)
			if w.state == stateResult || w.state == stateOver {
				return i
			}
		}
		return limit
	}
	var ms runtime.MemStats
	// Warm up once so one-time caches (level tables, sprite atlases) are not
	// mistaken for a leak.
	_, _, _ = simulateBot(t, 1, 1)
	runtime.GC()
	runtime.ReadMemStats(&ms)
	warmKB = ms.HeapAlloc / 1024
	for i := 0; frames < target && i < 400; i++ {
		seed := uint64(9000 + i*31)
		switch i % 5 {
		case 0, 1: // campaign, bot on (simulateBot already drives the bot)
			lv := (i*7)%campaignCount + 1
			_, _, f := simulateBot(t, lv, seed)
			frames += f
		case 2:
			frames += runMode("endless", 0, seed, 60*180) // up to 3 game-minutes
		case 3:
			frames += runMode("daily", 0, seed, 60*180)
		default:
			frames += runMode("zen", 0, seed, 60*180)
		}
		runs++
	}
	runtime.GC()
	runtime.ReadMemStats(&ms)
	endKB = ms.HeapAlloc / 1024
	return
}

// TestSoakSmoke runs two simulated game-minutes in make check as a fast guard
// against panics in long-session code paths.
func TestSoakSmoke(t *testing.T) {
	const target = 2 * 60 * 60
	frames, runs, warm, end := soakRun(t, target)
	t.Logf("soak smoke: %d runs, %d frames = %.1f game-minutes, heap %d KB -> %d KB",
		runs, frames, float64(frames)/60/60, warm, end)
	if frames < target {
		t.Fatalf("soak only reached %d/%d frames", frames, target)
	}
	if warm > 0 && end > warm+8*1024 {
		t.Fatalf("live heap grew %d KB -> %d KB: possible leak", warm, end)
	}
}

// TestSoakThreeGameHours is the release soak: roughly three hours of simulated
// game time with a plateau check on the live heap. It takes about a minute, so
// like the bot-rate acceptance it is opt-in:
//
//	SPLINTER_SOAK=1 go test ./examples/smash/game -run SoakThreeGameHours -v
func TestSoakThreeGameHours(t *testing.T) {
	if os.Getenv("SPLINTER_SOAK") != "1" {
		t.Skip("set SPLINTER_SOAK=1 to run the three-hour simulated soak")
	}
	const target = 3 * 3600 * 60 // frames at 60 TPS
	frames, runs, warm, end := soakRun(t, target)
	t.Logf("soak: %d runs, %d frames = %.1f game-hours, heap %d KB -> %d KB",
		runs, frames, float64(frames)/60/3600, warm, end)
	if frames < target {
		t.Fatalf("soak only reached %d/%d frames", frames, target)
	}
	if warm > 0 && end > warm+8*1024 {
		t.Fatalf("live heap grew %d KB -> %d KB: possible leak", warm, end)
	}
}
