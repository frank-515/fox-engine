package game

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/text"

	"github.com/frank-515/fox-engine/pkg/settings"
)

func newTestWorld(t *testing.T, seed uint64) *World {
	t.Helper()
	w, err := NewWorld(Options{NoSave: true, NoAudio: true, Deterministic: true, Seed: seed})
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	return w
}

// -- level --------------------------------------------------------------------

func layout(seed uint64) []string {
	w, _ := NewWorld(Options{NoSave: true, NoAudio: true, Deterministic: true, Seed: seed})
	w.startRun(0)
	var out []string
	for _, e := range w.lvl.ents {
		out = append(out, fmt.Sprintf("%d@%.2f/%d", e.kind, e.z, e.value))
	}
	return out
}

func TestLevelIsDeterministicPerSeed(t *testing.T) {
	a, b, c := layout(7), layout(7), layout(8)
	if len(a) == 0 {
		t.Fatal("no entities generated")
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("same seed gave different corridors:\n%v\n%v", a, b)
	}
	if reflect.DeepEqual(a, c) {
		t.Fatal("different seeds gave the same corridor")
	}
}

func TestEveryZoneGeneratesGlassAndCrystals(t *testing.T) {
	w := newTestWorld(t, 3)
	for zi := 0; zi < len(zoneStyles); zi++ {
		w.startRun(zi)
		glass, crystals, powers := 0, 0, 0
		kinds := map[entKind]int{}
		for _, e := range w.lvl.ents {
			kinds[e.kind]++
			switch {
			case e.kind.glass():
				glass++
			case e.kind == entCrystal:
				crystals++
			case e.kind == entPower:
				powers++
			}
		}
		if glass < 12 {
			t.Errorf("zone %d: only %d glass sheets", zi, glass)
		}
		if crystals < 8 {
			t.Errorf("zone %d: only %d crystals", zi, crystals)
		}
		if powers == 0 {
			t.Errorf("zone %d: no power-ups at all", zi)
		}
		if zi >= 1 && kinds[entMover] == 0 {
			t.Errorf("zone %d: no sliding pane (mover) was generated", zi)
		}
	}
}

func TestStyleCyclesThroughThemes(t *testing.T) {
	for z := 0; z < len(zoneStyles)*2; z++ {
		if got, want := styleOf(z), z%len(zoneStyles); got != want {
			t.Fatalf("styleOf(%d) = %d, want %d", z, got, want)
		}
	}
}

func TestPlayerColumnRules(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	z := w.z + 10
	inner := w.lvl.addPane(0, 1, z) // lane 1 touches the centre line: blocks
	outer := w.lvl.addPane(0, 0, z) // lane 0 is off to the left: safe
	if !inner.blocks() {
		t.Fatal("a pane in lane 1 must block the player's column")
	}
	if outer.blocks() {
		t.Fatal("a pane in lane 0 must not block the player's column")
	}
	if got := w.lvl.touchedAt(z-0.5, z+0.5); got != inner {
		t.Fatalf("touchedAt = %v, want the lane-1 pane", got)
	}
}

// -- rules --------------------------------------------------------------------

func TestMultiballGrowthAndCap(t *testing.T) {
	w := newTestWorld(t, 1)
	cases := []struct{ combo, want int }{
		{0, 1}, {9, 1}, {10, 2}, {19, 2}, {20, 3}, {30, 4}, {40, 5}, {99, 5}, {400, 5},
	}
	for _, c := range cases {
		w.combo = c.combo
		if got := w.multiball(); got != c.want {
			t.Errorf("combo %d: multiball = %d, want %d", c.combo, got, c.want)
		}
	}
}

func TestShotCostsOneBallHoweverWideTheFan(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 25
	w.combo = 30 // four balls per shot
	w.shoot()
	if w.balls != 24 {
		t.Fatalf("balls after a 4-ball fan = %d, want 24", w.balls)
	}
	if len(w.ballsInFlight) != 4 {
		t.Fatalf("balls in flight = %d, want 4", len(w.ballsInFlight))
	}
	if w.cool <= 0 {
		t.Fatal("shooting must start the cooldown")
	}
}

func TestShootingTheLastBallEndsTheRun(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 1
	w.shoot()
	if w.state != stateOver {
		t.Fatalf("state = %v, want over after the last ball left the hand", w.state)
	}
	if w.balls != 0 {
		t.Fatalf("balls = %d, want 0", w.balls)
	}
}

func TestInfiniteBallsAreFree(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 1
	w.power, w.powerT = powerInfinite, powerDur
	w.shoot()
	if w.balls != 1 || w.state != stateRun || len(w.ballsInFlight) != 1 {
		t.Fatalf("infinite balls: balls=%d state=%v shots=%d", w.balls, w.state, len(w.ballsInFlight))
	}
}

func TestBallShattersPaneAndFliesOn(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.ballsInFlight = w.ballsInFlight[:0]
	z := w.z + 6
	e := w.lvl.addPane(0, 1, z)
	dir := gfx3d.V3(pathX(z)+e.curOff, e.cy, z).Sub(w.cam.Pos).Normalize()
	w.spawnBall(w.cam.Pos.Add(dir.Scale(0.95)), dir.Scale(ballSpeed))
	for i := 0; i < 40 && e.alive; i++ {
		w.updateBalls(1.0 / 60)
	}
	if e.alive {
		t.Fatal("the ball never broke the pane in its path")
	}
	if w.smashed != 1 {
		t.Fatalf("smashed = %d, want 1", w.smashed)
	}
	alive := 0
	for _, b := range w.ballsInFlight {
		if !b.dead {
			alive++
		}
	}
	if alive != 1 {
		t.Fatalf("a steel ball passes through broken glass: alive=%d, want 1", alive)
	}
}

func TestGravityBendsTheBall(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.lvl.ents = nil
	b := &ball{pos: gfx3d.V3(0, -1.5, w.z+5), prev: gfx3d.V3(0, -1.5, w.z+5), vel: gfx3d.V3(0, 0, 20)}
	w.ballsInFlight = append(w.ballsInFlight, b)
	w.updateBalls(0.1)
	if math.Abs(b.vel.Y-ballGrav*0.1) > 1e-9 {
		t.Fatalf("vel.Y after 0.1s = %v, want %v (+Y is down)", b.vel.Y, ballGrav*0.1)
	}
}

func TestWallBounceKeepsMostOfTheSpeed(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.lvl.ents = nil
	z := w.z + 8
	x := pathX(z) + halfW - 0.2
	b := &ball{pos: gfx3d.V3(x, -1.4, z), prev: gfx3d.V3(x, -1.4, z), vel: gfx3d.V3(20, 0, 0)}
	w.ballsInFlight = append(w.ballsInFlight, b)
	w.updateBalls(1.0 / 60)
	if b.vel.X >= 0 {
		t.Fatalf("ball should bounce back off the right wall, vel.X = %v", b.vel.X)
	}
	if math.Abs(b.vel.X) > 20 {
		t.Fatalf("a bounce must not add energy: vel.X = %v", b.vel.X)
	}
}

func TestCrystalStreakPaysBallsAndWidensTheVolley(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 10
	e := &ent{kind: entCrystal, value: 3, cy: -1.5, z: w.z + 5, alive: true}
	for i := 0; i < comboStep; i++ {
		w.collectCrystal(e, gfx3d.V3(0, -1.5, w.z+5))
	}
	if w.balls != 10+3*comboStep {
		t.Fatalf("balls = %d, want %d", w.balls, 10+3*comboStep)
	}
	if w.combo != comboStep || w.bestCombo != comboStep {
		t.Fatalf("combo = %d bestCombo = %d, want both %d", w.combo, w.bestCombo, comboStep)
	}
	if w.multiball() != 2 {
		t.Fatalf("multiball after %d crystals = %d, want 2", comboStep, w.multiball())
	}
	if w.crystals != comboStep {
		t.Fatalf("crystals = %d, want %d", w.crystals, comboStep)
	}
}

func TestCollideCostsTenAndResetsTheStreak(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 25
	w.combo = 17
	e := &ent{kind: entPane, z: w.z + 3, cy: paneCY, w: paneW, h: paneH, alive: true}
	w.collide(e)
	if e.alive {
		t.Fatal("the pane that was hit should be gone")
	}
	if w.balls != 15 {
		t.Fatalf("balls after a crash = %d, want 15", w.balls)
	}
	if w.combo != 0 {
		t.Fatalf("combo after a crash = %d, want 0", w.combo)
	}
	if w.invuln <= 0 || w.shake <= 0 {
		t.Fatalf("a crash must grant a moment of invulnerability and shake the camera")
	}
	if w.state != stateRun {
		t.Fatalf("state = %v, want still running", w.state)
	}
	w.invuln, w.balls = 0, 6
	w.collide(e)
	if w.state != stateOver || w.balls != 0 {
		t.Fatalf("after a crash at 6 balls: state=%v balls=%d, want over/0", w.state, w.balls)
	}
}

func TestPowerupsSetTheirEffect(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	for _, p := range []powerKind{powerSlow, powerInfinite, powerBlast} {
		w.collectPower(&ent{kind: entPower, power: p, cy: -1.5, z: w.z + 4, alive: true}, gfx3d.V3(0, -1.5, w.z+4))
		if w.power != p || w.powerT != powerDur {
			t.Fatalf("power %v: got %v for %.2fs", p.label(), w.power, w.powerT)
		}
	}
}

func TestCheckpointUnlocksContinue(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 40
	w.onCheckpoint(1)
	if w.rec.BestZone != 1 || w.rec.ContinueBalls != 40 || w.continueZone() != 1 {
		t.Fatalf("record after checkpoint: %+v", w.rec)
	}
	w.startRun(w.continueZone())
	if w.zone != 1 || w.z < zoneLen {
		t.Fatalf("continue started at z=%.1f zone=%d, want zone 1", w.z, w.zone)
	}
	if w.balls != 40 {
		t.Fatalf("continue balls = %d, want 40", w.balls)
	}
	if w.smashed != 0 || w.crystals != 0 || w.combo != 0 {
		t.Fatal("a fresh run must reset the per-run counters")
	}
}

func TestSnapshotCarriesTheRunState(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.syncScene()
	snap, err := w.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	m, ok := snap.(map[string]any)
	if !ok {
		t.Fatalf("snapshot is %T, want map", snap)
	}
	for _, k := range []string{"state", "distance_m", "balls", "zone", "zone_name", "combo", "multiball", "smashed", "crystals", "best_m", "entities", "chunks"} {
		if _, ok := m[k]; !ok {
			t.Errorf("snapshot lacks %q", k)
		}
	}
	if m["state"] != "run" || m["zone_name"] != zoneStyles[0].name {
		t.Fatalf("unexpected snapshot: state=%v zone=%v", m["state"], m["zone_name"])
	}
}

func TestSetActionValidatesNames(t *testing.T) {
	w := newTestWorld(t, 1)
	if err := w.SetAction("fire", true); err != nil {
		t.Fatalf("fire should be a known action: %v", err)
	}
	if err := w.SetAction("warp", true); err == nil {
		t.Fatal("an unknown action must be rejected")
	}
}

// The HUD draws wherever it likes; this keeps every character the game can
// print inside the shared subset font, so a new label never turns into tofu.
func TestFontCoversInterfaceText(t *testing.T) {
	f, err := text.LoadFile("../../../assets/fonts/fusion-pixel-12px-sc.ttf", 12)
	if err != nil {
		t.Fatalf("load font: %v", err)
	}
	var sb strings.Builder
	// Every non-ASCII rune in the package source, plus the level JSON (names
	// are printed verbatim on the title, select and result cards). The docs
	// are scanned by tools/subset-font.py; the source is the contract here.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range entries {
		n := de.Name()
		if de.IsDir() || !(strings.HasSuffix(n, ".go") || strings.HasSuffix(n, ".json")) || strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range string(b) {
			if r > 0x7F {
				sb.WriteRune(r)
			}
		}
	}
	for _, z := range zoneStyles {
		sb.WriteString(z.name)
		sb.WriteString(z.latin)
	}
	for _, p := range []powerKind{powerSlow, powerInfinite, powerBlast, powerShield} {
		sb.WriteString(p.label())
	}
	for _, m := range []gameMode{modeCampaign, modeEndless, modeDaily, modeZen} {
		sb.WriteString(m.label())
	}
	for _, m := range dailyMods {
		sb.WriteString(m.Name + m.Desc)
	}
	for _, c := range cosmetics {
		sb.WriteString(c.Name)
	}
	for _, l := range tutLines {
		sb.WriteString(l)
	}
	if miss := f.Missing(sb.String()); len(miss) > 0 {
		t.Fatalf("font lacks glyphs needed by the HUD: %q", string(miss))
	}
	// Phase 2: every locale table must render with the shipped font, with no
	// missing glyph in any tab, menu or card string.
	if miss := localizedGlyphCheck(f); len(miss) > 0 {
		t.Fatalf("font lacks glyphs for localized interface text:\n%s", strings.Join(miss[:minInt(len(miss), 12)], "\n"))
	}
}

// -- phase 1: campaign, modes, shield, mechanics, progress ---------------------

func runWorld(t *testing.T, opts Options) *World {
	t.Helper()
	opts.NoSave = true
	opts.NoAudio = true
	opts.Deterministic = true
	if opts.Seed == 0 {
		opts.Seed = 1
	}
	w, err := NewWorld(opts)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	return w
}

func TestCampaignLevelsValid(t *testing.T) {
	tbl, err := loadLevels()
	if err != nil {
		t.Fatalf("embedded levels do not validate: %v", err)
	}
	if len(tbl) != campaignCount || campaignCount != 40 || chapterCount != 5 || levelsPerChapter != 8 {
		t.Fatalf("campaign shape: %d levels, %d chapters", len(tbl), chapterCount)
	}
	seenID := map[string]bool{}
	seenName := map[string]bool{}
	for i, d := range tbl {
		if d.ID == "" || d.Name == "" || d.Latin == "" {
			t.Fatalf("level %d: missing id/name/latin: %+v", i, d)
		}
		if seenID[d.ID] || seenName[d.Name] {
			t.Fatalf("level %d: duplicate id %q or name %q", i, d.ID, d.Name)
		}
		seenID[d.ID], seenName[d.Name] = true, true
		if d.Index != i%levelsPerChapter || d.Chapter != i/levelsPerChapter {
			t.Fatalf("level %d (%s): chapter %d index %d out of order", i, d.ID, d.Chapter, d.Index)
		}
		if want := fmt.Sprintf("%d-%d", d.Chapter+1, d.Index+1); d.ID != want {
			t.Fatalf("level %d: id %q, want %q", i, d.ID, want)
		}
		if d.Length < 260 || d.Length > 1400 {
			t.Errorf("%s: length %.0f outside the 260..1400 m band", d.ID, d.Length)
		}
		if d.Spacing < 5.5 || d.Spacing > 12 {
			t.Errorf("%s: spacing %.2f outside [5.5, 12]", d.ID, d.Spacing)
		}
		if d.Blocked < 1 || d.Blocked > 3 || d.SpecialChance < 0 || d.SpecialChance > 0.8 {
			t.Errorf("%s: probability out of range: %+v", d.ID, d)
		}
		if !(0 < d.Bronze && d.Bronze < d.Silver && d.Silver < d.Gold && d.Gold <= 1) {
			t.Errorf("%s: medal thresholds must rise and stay below 100%%: %.2f %.2f %.2f", d.ID, d.Bronze, d.Silver, d.Gold)
		}
		if d.Power < 0 || d.Power >= 4 {
			t.Errorf("%s: power start %d out of range", d.ID, d.Power)
		}
		for _, sp := range d.Specials {
			switch sp {
			case "mover", "cross", "pillar", "pendulum", "gate", "core", "lattice":
			default:
				t.Errorf("%s: unknown special %q", d.ID, sp)
			}
		}
		switch d.Setpiece {
		case "", "harp", "pendulum", "lattice", "core", "gate":
		default:
			t.Errorf("%s: unknown setpiece %q", d.ID, d.Setpiece)
		}
		if d.Tutorial && d.ID != "1-1" {
			t.Errorf("%s: tutorial should only be on 1-1", d.ID)
		}
	}
	if t.Failed() {
		return
	}
	// Every level builds, has glass and crystals, and the first pane appears
	// after the lead-in (so a level never opens with a pane in your face).
	for i, d := range tbl {
		w := runWorld(t, Options{Mode: "campaign", Level: i + 1})
		if w.state != stateRun || w.mode != modeCampaign || w.levelIdx != i {
			t.Fatalf("%s: did not start: state=%v mode=%v idx=%d", d.ID, w.state, w.mode, w.levelIdx)
		}
		glass, crystals := 0, 0
		minZ := math.Inf(1)
		for _, e := range w.lvl.ents {
			if e.kind.glass() {
				glass++
				if e.z < minZ {
					minZ = e.z
				}
			}
			if e.kind == entCrystal {
				crystals++
			}
			if e.z < levelLeadIn-0.01 && e.kind != entCrystal && e.kind != entPower {
				t.Errorf("%s: %v at z=%.1f before the lead-in", d.ID, e.kind, e.z)
			}
		}
		if glass < 40 {
			t.Errorf("%s: only %d glass sheets", d.ID, glass)
		}
		if crystals < 12 {
			t.Errorf("%s: only %d crystals", d.ID, crystals)
		}
		if w.totalGlass != glass {
			t.Errorf("%s: totalGlass=%d but %d glass sheets exist", d.ID, w.totalGlass, glass)
		}
		if !math.IsInf(minZ, 1) && minZ < levelLeadIn+1 {
			t.Errorf("%s: first glass at %.1f m, too close to the start", d.ID, minZ)
		}
		if !math.IsInf(minZ, 1) && minZ > levelLeadIn+10 {
			t.Errorf("%s: first glass at %.1f m, too long an empty start", d.ID, minZ)
		}
	}
}

// Every chapter must actually contain its signature mechanic, and its
// signature levels must contain their setpiece.
func TestCampaignSignatureMechanicsAppear(t *testing.T) {
	wantKind := map[string]entKind{
		"mover": entMover, "cross": entCross, "pillar": entPillar,
		"pendulum": entPendulum, "gate": entGate, "core": entCore,
	}
	wantPiece := map[string][]entKind{
		"harp":     {entPillar},
		"pendulum": {entPendulum},
		"lattice":  {entCross},
		"core":     {entCore},
		"gate":     {entGate},
	}
	for _, d := range chapterLevels() {
		w := runWorld(t, Options{Mode: "campaign", Level: d.Index + d.Chapter*levelsPerChapter + 1})
		count := map[entKind]int{}
		for _, e := range w.lvl.ents {
			count[e.kind]++
		}
		for _, sp := range d.Specials {
			if count[wantKind[sp]] == 0 {
				t.Errorf("%s: special %q declared but no %v generated", d.ID, sp, wantKind[sp])
			}
		}
		for _, k := range wantPiece[d.Setpiece] {
			if count[k] < 2 {
				t.Errorf("%s: setpiece %q needs several %v, got %d", d.ID, d.Setpiece, k, count[k])
			}
		}
	}
	// The signature levels to check by hand as well: the last level of every
	// chapter carries its setpiece by data, not by chance.
	for ch := 0; ch < chapterCount; ch++ {
		if d := chapterLevels()[ch*levelsPerChapter+levelsPerChapter-1]; d.Setpiece == "" {
			t.Errorf("chapter %d finale has no setpiece", ch+1)
		}
	}
}

func TestPillarRowOnlyCenterBlocks(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.startRun(0)
	z := w.z + 20
	before := len(w.lvl.ents)
	w.lvl.addPillarRow(0, z, rand.New(rand.NewSource(1)))
	row := w.lvl.ents[before:]
	if len(row) != 9 {
		t.Fatalf("pillar row has %d pillars, want 9", len(row))
	}
	blocking := 0
	for _, e := range row {
		if e.kind != entPillar {
			t.Fatalf("unexpected kind %v in pillar row", e.kind)
		}
		if e.blocks() {
			blocking++
			if math.Abs(e.off) > 1e-9 {
				t.Errorf("off-centre pillar at x=%.2f should not block the player's column", e.off)
			}
		}
	}
	if blocking != 1 {
		t.Fatalf("%d pillars block the player's column, want exactly 1", blocking)
	}
}

func TestPendulumSweepsAcrossTheLane(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.startRun(0)
	z := w.z + 30
	before := len(w.lvl.ents)
	w.lvl.addPendulum(0, z, rand.New(rand.NewSource(1)), 0)
	e := w.lvl.ents[before]
	if e.kind != entPendulum || e.amp <= 0 || e.freq <= 0 {
		t.Fatalf("pendulum not configured: %+v", e)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := 0; i < 240; i++ {
		o := moverOffAt(e, float64(i)/60)
		lo, hi = math.Min(lo, o), math.Max(hi, o)
	}
	if lo > -halfW+0.75 || hi < halfW-0.75 {
		t.Fatalf("pendulum swings only within [%.2f, %.2f]; it must reach both sides of the hall", lo, hi)
	}
}

func TestGateGhostFollowsItsClock(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.startRun(0)
	z := w.z + 30
	e := w.lvl.addGate(0, z, rand.New(rand.NewSource(1)), 0)
	if e == nil || e.kind != entGate || e.freq <= 0 {
		t.Fatalf("gate not configured: %+v", e)
	}
	open, closed := 0, 0
	for i := 0; i < 600; i++ {
		tm := float64(i) / 60
		want := math.Sin(e.phase+e.freq*tm) > gateOpenSin
		if got := gateGhostAt(e, tm); got != want {
			t.Fatalf("gateGhostAt(t=%.2f) = %v, want %v", tm, got, want)
		}
		if want {
			open++
		} else {
			closed++
		}
	}
	if open == 0 || closed == 0 {
		t.Fatalf("gate never changes state: open frames %d, closed frames %d", open, closed)
	}
	// A ghost gate is not solid: it neither blocks the column nor stops a ball.
	e.ghost = true
	if e.blocks() {
		t.Fatal("a ghost gate must not block the player")
	}
}

func TestCoreTakesThreeHitsThenChainBreaksTheTower(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.startRun(0)
	z := w.z + 25
	before := len(w.lvl.ents)
	w.lvl.addCoreTower(0, z)
	tower := append([]*ent(nil), w.lvl.ents[before:]...)
	var core *ent
	blocks := 0
	for _, e := range tower {
		if e.kind == entCore {
			core = e
		}
		if e.kind == entCoreBlock {
			blocks++
		}
	}
	if core == nil || blocks != 8 {
		t.Fatalf("core tower: core=%v blocks=%d, want a core and 8 blocks", core != nil, blocks)
	}
	if core.hp != coreStartHP {
		t.Fatalf("core hp = %d, want %d", core.hp, coreStartHP)
	}
	// Three hits on the core: the first two only crack it, the third breaks it
	// and schedules the chain; the tower's blocks stay up until the chain runs.
	for hit := 1; hit <= coreStartHP; hit++ {
		if !core.alive {
			t.Fatalf("core broke on hit %d, want %d hits", hit, coreStartHP)
		}
		px := gfx3d.V3(pathX(z)+core.curOff, core.cy, z)
		ball := &ball{pos: px, prev: px, vel: gfx3d.V3(0, 0, ballSpeed)}
		w.ballHitsEntities(ball, px.Sub(gfx3d.V3(0, 0, 0.05)))
		if hit < coreStartHP {
			if !core.alive || core.hp != coreStartHP-hit {
				t.Fatalf("after hit %d: alive=%v hp=%d", hit, core.alive, core.hp)
			}
			if len(w.chains) != 0 {
				t.Fatal("chain scheduled before the core broke")
			}
		}
	}
	if core.alive {
		t.Fatal("core still alive after the last hit")
	}
	if len(w.chains) != 1 {
		t.Fatalf("chains scheduled = %d, want 1", len(w.chains))
	}
	left := func() int {
		n := 0
		for _, e := range tower {
			if e.kind == entCoreBlock && e.alive {
				n++
			}
		}
		return n
	}
	if left() != 8 {
		t.Fatalf("blocks broke before the chain ran: %d left", left())
	}
	w.updateChains(coreDelay * 0.5)
	if left() != 8 {
		t.Fatal("chain fired early")
	}
	w.updateChains(coreDelay)
	if left() != 0 {
		t.Fatalf("%d core blocks survived the chain", left())
	}
	if len(w.chains) != 0 {
		t.Fatalf("chain not cleared after firing: %d", len(w.chains))
	}
}

func TestShieldAbsorbsOneCrashAndKeepsTheStreak(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.startRun(0)
	w.balls = 20
	w.combo = 15
	w.collectPower(&ent{kind: entPower, power: powerShield, cy: -1.5, z: w.z + 4, alive: true}, gfx3d.V3(0, -1.5, w.z+4))
	if w.power != powerShield {
		t.Fatal("shield power-up did not activate")
	}
	if powerDur != 6.0 || powerDuration(powerShield) != shieldDur || shieldDur < 6 {
		t.Fatalf("shield duration should be its own, longer than the rest: %.1fs", powerDuration(powerShield))
	}
	if math.Abs(w.powerT-shieldDur) > 1e-9 {
		t.Fatalf("shield timer = %.2f, want %.2f", w.powerT, shieldDur)
	}
	e := &ent{kind: entPane, z: w.z + 3, cy: paneCY, w: paneW, h: paneH, alive: true}
	w.collide(e)
	if w.balls != 20 {
		t.Fatalf("balls after a shielded crash = %d, want 20", w.balls)
	}
	if w.combo != 15 {
		t.Fatalf("combo after a shielded crash = %d, want 15 kept", w.combo)
	}
	if e.alive {
		t.Fatal("the crashed pane should still break when the shield absorbs it")
	}
	if w.shieldActive() {
		t.Fatal("the shield must be consumed by the crash it absorbed")
	}
	if w.shieldFlash <= 0 {
		t.Fatal("a shielded crash should flash the shield")
	}
	// The next crash, without a shield, costs the usual ten.
	w.invuln = 0
	e2 := &ent{kind: entPane, z: w.z + 4, cy: paneCY, w: paneW, h: paneH, alive: true}
	w.collide(e2)
	if w.balls != 10 || w.combo != 0 {
		t.Fatalf("second crash: balls=%d combo=%d, want 10/0", w.balls, w.combo)
	}
}

func TestZenNeverFails(t *testing.T) {
	w := runWorld(t, Options{Mode: "zen"})
	if w.state != stateRun || w.mode != modeZen {
		t.Fatalf("zen did not start: state=%v mode=%v", w.state, w.mode)
	}
	w.balls = 1
	w.combo = 12
	w.shoot()
	if w.state != stateRun || w.balls != 1 {
		t.Fatalf("zen shot: state=%v balls=%d, want run/1", w.state, w.balls)
	}
	for i := 0; i < 3; i++ {
		w.invuln = 0
		e := &ent{kind: entPane, z: w.z + 3, cy: paneCY, w: paneW, h: paneH, alive: true}
		w.collide(e)
		if w.state != stateRun || w.balls != 1 || w.combo != 12 {
			t.Fatalf("zen crash %d: state=%v balls=%d combo=%d", i, w.state, w.balls, w.combo)
		}
		if e.alive {
			t.Fatal("zen still breaks the pane you fly through")
		}
	}
	w.balls = 0
	w.gameOver()
	if w.state != stateRun {
		t.Fatal("zen must never enter game over")
	}
}

func TestDailyIsDeterministicPerKey(t *testing.T) {
	s1, st1, m1 := dailyFor("20261217")
	s2, st2, m2 := dailyFor("20261217")
	if s1 != s2 || st1 != st2 || fmt.Sprintf("%+v", m1) != fmt.Sprintf("%+v", m2) {
		t.Fatalf("same day gave different daily: %d/%d/%+v vs %d/%d/%+v", s1, st1, m1, s2, st2, m2)
	}
	diff := false
	for _, k := range []string{"20261218", "20261219", "20261220", "20261221", "20261222"} {
		s, st, m := dailyFor(k)
		if s != s1 || st != st1 || fmt.Sprintf("%+v", m) != fmt.Sprintf("%+v", m1) {
			diff = true
		}
	}
	if !diff {
		t.Fatal("daily never changes between days")
	}
	w := runWorld(t, Options{Mode: "daily", DailyKey: "20261217"})
	if w.state != stateRun || w.mode != modeDaily || w.dailyKey != "20261217" {
		t.Fatalf("daily did not start: %+v", w.daily)
	}
	if w.speedMul != w.daily.SpeedMul || w.balls != w.daily.StartBalls {
		t.Fatalf("daily modifiers not applied: speedMul=%.2f balls=%d mod=%+v", w.speedMul, w.balls, w.daily)
	}
	if w.style().name != zoneStyles[w.dailyStyle].name {
		t.Fatalf("daily style: world=%s daily=%s", w.style().name, zoneStyles[w.dailyStyle].name)
	}
	if len(dailyMods) < 3 {
		t.Fatalf("only %d daily modifiers", len(dailyMods))
	}
	// A daily run records its best under the day key.
	w.balls = 1
	w.shoot()
	if w.state != stateOver {
		t.Fatalf("daily over state = %v", w.state)
	}
}

func TestDailyModsHashIntoFourVariants(t *testing.T) {
	seen := map[string]bool{}
	for d := 1; d <= 28; d++ {
		_, _, mod := dailyFor(fmt.Sprintf("202612%02d", d))
		seen[mod.Name] = true
	}
	if len(seen) != len(dailyMods) {
		t.Fatalf("over 28 days only %d of %d daily modifiers appeared", len(seen), len(dailyMods))
	}
	// Mod 1 speeds the corridor up, mod 2 removes slow-time, mods 0/3 change balls.
	if dailyMods[1].SpeedMul <= 1.0 {
		t.Fatalf("the rushing daily modifier should speed the player up: %.2f", dailyMods[1].SpeedMul)
	}
	if dailyMods[0].StartBalls >= startBalls || dailyMods[3].StartBalls >= startBalls {
		t.Fatalf("tight-handed dailies should start with fewer balls: %d, %d", dailyMods[0].StartBalls, dailyMods[3].StartBalls)
	}
}

func TestModesStartAndTitleMenuHasFourEntries(t *testing.T) {
	w := runWorld(t, Options{Seed: 3})
	if w.state != stateTitle || titleItems != 7 {
		t.Fatalf("default entry should be the title with 7 items: state=%v items=%d", w.state, titleItems)
	}
	for i, m := range []gameMode{modeCampaign, modeEndless, modeDaily, modeZen} {
		if m.String() == "" || m.label() == "" {
			t.Errorf("mode %d lacks a name", i)
		}
	}
	for _, m := range []gameMode{modeEndless, modeDaily, modeZen} {
		w2 := runWorld(t, Options{Mode: m.String()})
		w2.startMode(m, 0)
		if w2.state != stateRun || w2.mode != m {
			t.Errorf("mode %s did not start: state=%v mode=%v", m, w2.state, w2.mode)
		}
		if w2.lvl.builtAll {
			t.Errorf("mode %s should stream its corridor, not build a campaign level", m)
		}
	}
	// Campaign lives in the level data, not in the endless generator.
	w3 := runWorld(t, Options{Mode: "campaign", Level: 9})
	if !w3.lvl.builtAll || w3.def.ID != "2-1" {
		t.Fatalf("campaign level 9: builtAll=%v def=%+v", w3.lvl.builtAll, w3.def)
	}
}

func TestCampaignTutorialOnlyOnFirstLevel(t *testing.T) {
	if len(tutLines) != tutDone || tutDone < 3 {
		t.Fatalf("want 3 tutorial steps, have %d lines and tutDone %d", len(tutLines), tutDone)
	}
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1})
	if w.tutStep != 0 || w.tutLine() == "" {
		t.Fatalf("tutorial did not start on 1-1: step=%d line=%q", w.tutStep, w.tutLine())
	}
	w.ballsFired = 1
	w.tutAdvance(0.1)
	if w.tutStep != 1 {
		t.Fatalf("tutorial step after firing = %d, want 1", w.tutStep)
	}
	w.smashed = 1
	w.tutAdvance(0.1)
	if w.tutStep != 2 {
		t.Fatalf("tutorial step after shattering = %d, want 2", w.tutStep)
	}
	w.crystals = 1
	w.tutAdvance(0.1)
	if w.tutStep != tutDone || w.tutLine() != "" {
		t.Fatalf("tutorial did not finish: step=%d line=%q", w.tutStep, w.tutLine())
	}
	// Any other level, or NoTutorial, starts with the hints already done.
	w2 := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 2})
	if w2.tutStep != tutDone {
		t.Fatalf("1-2 shows the tutorial: step=%d", w2.tutStep)
	}
	w3 := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1, NoTutorial: true})
	if w3.tutStep != tutDone {
		t.Fatalf("NoTutorial ignored: step=%d", w3.tutStep)
	}
}

func TestLevelCompleteAwardsMedalAndOpensNext(t *testing.T) {
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1})
	if w.progress.Unlocked != 1 {
		t.Fatalf("a fresh profile unlocks only the first level, got %d", w.progress.Unlocked)
	}
	w.smashed = int(math.Ceil(w.def.Gold * float64(w.totalGlass)))
	w.z = w.def.Length
	w.levelComplete()
	if w.state != stateResult || w.levelMedal != 3 {
		t.Fatalf("result: state=%v medal=%d (smashed %d/%d)", w.state, w.levelMedal, w.smashed, w.totalGlass)
	}
	if w.progress.Unlocked != 2 || w.progress.Medals[0] != 3 || w.progress.BestScore[0] <= 0 {
		t.Fatalf("progress not recorded: unlocked=%d medals=%v best=%v", w.progress.Unlocked, w.progress.Medals, w.progress.BestScore)
	}
	if w.resultNext != 1 {
		t.Fatalf("resultNext = %d, want 1", w.resultNext)
	}
	if !w.levelNewMedal || !w.levelNewBest {
		t.Fatal("first clear should be a new medal and a new best")
	}
	if w.levelNewCosmetic == "" {
		t.Fatal("a first gold medal earns 4 points: the 3-point cosmetic should unlock")
	}
	// Same score again is no longer a new record.
	w.state = stateRun
	stepWorld(w, 1.0/60)
	w.state = stateRun
	w.levelComplete()
	if w.levelNewBest || w.levelNewMedal {
		t.Fatal("an equal score must not count as a new record")
	}
	// The very last level has no "next": resultNext stays -1.
	wl := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 40})
	wl.smashed = wl.totalGlass
	wl.levelComplete()
	if wl.resultNext != -1 {
		t.Fatalf("last level resultNext = %d, want -1", wl.resultNext)
	}
}

func TestResultScreenEnterStartsTheNextLevel(t *testing.T) {
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1})
	w.smashed = int(math.Ceil(w.def.Silver * float64(w.totalGlass)))
	w.levelComplete()
	stepWorld(w, 1.0) // let the card settle
	w.pressed["enter"] = true
	stepWorld(w, 1.0/60)
	if w.state != stateRun || w.levelIdx != 1 || w.def.ID != "1-2" {
		t.Fatalf("after Enter on the result card: state=%v idx=%d id=%s", w.state, w.levelIdx, w.def.ID)
	}
}

func TestSelectRefusesLockedLevels(t *testing.T) {
	w := runWorld(t, Options{Seed: 1})
	w.openSelect()
	if w.state != stateSelect || w.selCh != 0 || w.selLv != 0 {
		t.Fatalf("select opened at ch=%d lv=%d state=%v", w.selCh, w.selLv, w.state)
	}
	// Row 0 is unlocked, so starting works.
	w.pressed["enter"] = true
	stepWorld(w, 1.0/60)
	if w.state != stateRun || w.def.ID != "1-1" {
		t.Fatalf("enter on an unlocked level: state=%v id=%s", w.state, w.def.ID)
	}
	// A locked cell refuses to start.
	w2 := runWorld(t, Options{Seed: 1})
	w2.openSelect()
	w2.selLv = 3
	w2.pressed["enter"] = true
	stepWorld(w2, 1.0/60)
	if w2.state != stateSelect || w2.toastT <= 0 {
		t.Fatalf("locked level should stay on select and show a toast: state=%v", w2.state)
	}
}

func TestMedalThresholdsAndLabels(t *testing.T) {
	d, _ := levelByOrdinal(0)
	cases := []struct {
		r    float64
		want int
	}{
		{0, 0}, {d.Bronze - 0.01, 0}, {d.Bronze, 1}, {d.Silver - 0.01, 1},
		{d.Silver, 2}, {d.Gold - 0.01, 2}, {d.Gold, 3}, {1, 3}, {2, 3}, {-1, 0},
	}
	for _, c := range cases {
		if got := medalFor(d, c.r); got != c.want {
			t.Errorf("medalFor(%.2f) = %d, want %d", c.r, got, c.want)
		}
	}
	if medalLabel(3) == "" || medalLabel(2) == "" || medalLabel(1) == "" {
		t.Fatal("medal labels missing")
	}
}

func TestProgressCodecRoundTripAndLegacyRecord(t *testing.T) {
	dir := t.TempDir()
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1})
	w.smashed = int(math.Ceil(w.def.Gold * float64(w.totalGlass)))
	w.z = w.def.Length
	w.levelComplete()
	path := filepath.Join(dir, "progress.json")
	saveProgress(path, w.progress)
	got := loadProgress(path)
	if got.Unlocked != 2 || got.Medals[0] != 3 || got.Runs != 1 || got.Crystals != w.crystals || got.Smashed != w.smashed {
		t.Fatalf("progress round trip lost data: %+v", got)
	}
	// A profile written by a newer version keeps the fields it knows and does
	// not crash; a profile that is missing values is normalised.
	bad := newProgress()
	bad.Medals = []int{2}
	bad.normalize()
	if len(bad.Medals) != campaignCount || bad.Medals[0] != 2 || bad.Unlocked < 1 {
		t.Fatalf("normalize failed: unlocked=%d medals=%d", bad.Unlocked, len(bad.Medals))
	}
	bad.Unlocked = 99
	bad.normalize()
	if bad.Unlocked != campaignCount {
		t.Fatalf("normalize did not clamp unlock count: %d", bad.Unlocked)
	}
	// The endless record file migrated from the unversioned schema still loads.
	oldPath := filepath.Join(dir, "record.json")
	legacy := `{"best_m": 612, "best_zone": 2, "continue_balls": 33, "runs": 4, "smashed": 900, "crystals": 31}`
	if err := os.WriteFile(oldPath, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := loadRecord(oldPath)
	if rec.Best != 612 || rec.BestZone != 2 || rec.ContinueBalls != 33 || rec.Runs != 4 {
		t.Fatalf("legacy v0 record not read: %+v", rec)
	}
	// And writing it now stamps the current version.
	saveRecord(oldPath, rec)
	if got := loadRecord(oldPath); got.Best != 612 || got.BestZone != 2 {
		t.Fatalf("record round trip: %+v", got)
	}
}

func TestCosmeticsUnlockInOrder(t *testing.T) {
	if len(cosmetics) != 10 {
		t.Fatalf("%d cosmetics, want 10", len(cosmetics))
	}
	prev := 0
	for i, c := range cosmetics {
		if c.At <= prev {
			t.Errorf("cosmetic %d (%s): threshold %d must exceed the previous", i, c.Name, c.At)
		}
		if c.Name == "" || c.Kind == "" || c.ID == "" {
			t.Errorf("cosmetic %d is incomplete: %+v", i, c)
		}
		prev = c.At
	}
	if unlockedCosmetics(0) != 0 {
		t.Fatal("a fresh profile should have no cosmetics")
	}
	if unlockedCosmetics(cosmetics[0].At) != 1 {
		t.Fatal("the first threshold should unlock the first cosmetic")
	}
	if unlockedCosmetics(100000) != len(cosmetics) {
		t.Fatal("a huge score should unlock everything")
	}
	if lookFor(0) != (look{}) {
		t.Fatalf("lookFor(0) = %+v, want the default look", lookFor(0))
	}
	if lookFor(100000) == lookFor(0) {
		t.Fatal("fully unlocked look should differ from the default")
	}
	// A gold medal is 3 points, so four gold medals (12) reach the third tier.
	p := newProgress()
	p.award(0, 3, 100)
	p.award(1, 3, 100)
	p.award(2, 3, 100)
	p.award(3, 3, 100)
	if p.medalPoints() != 12 {
		t.Fatalf("four gold medals = %d points, want 12", p.medalPoints())
	}
	if got := unlockedCosmetics(p.medalPoints()); got != 3 {
		t.Fatalf("12 points unlock %d cosmetics, want 3", got)
	}
}

func TestUnlockedLookIsUsedByTheWorld(t *testing.T) {
	w := runWorld(t, Options{Seed: 1, Mode: "campaign", Level: 1})
	w.progress.Medals[0] = 3
	w.progress.Medals[1] = 3
	w.progress.Medals[2] = 3
	w.progress.Medals[3] = 3
	if w.look() != lookFor(w.progress.medalPoints()) {
		t.Fatalf("world look %+v does not follow the profile %+v", w.look(), lookFor(w.progress.medalPoints()))
	}
}

func TestSpeedModifierScalesTheCorridor(t *testing.T) {
	w := runWorld(t, Options{Seed: 5, Mode: "endless"})
	w.lvl.ents = nil
	w.speedMul = 1.5
	c := testCtx(1.0 / 60)
	for i := 0; i < 90; i++ { // let the speed ramp settle
		w.updateRun(1.0/60, c)
	}
	z0 := w.z
	w.updateRun(1.0/60, c)
	dz := w.z - z0
	want := runSpeed * 1.5 / 60
	if math.Abs(dz-want) > want*0.12 {
		t.Fatalf("dz = %.3f, want about %.3f", dz, want)
	}
	// The same corridor at 1.0 runs measurably slower.
	w2 := runWorld(t, Options{Seed: 5, Mode: "endless"})
	w2.lvl.ents = nil
	c2 := testCtx(1.0 / 60)
	for i := 0; i < 90; i++ {
		w2.updateRun(1.0/60, c2)
	}
	zb := w2.z
	w2.updateRun(1.0/60, c2)
	if dz <= w2.z-zb {
		t.Fatalf("1.5x speed did not move further: %.3f vs %.3f", dz, w2.z-zb)
	}
}

// stepWorld runs one update with a synthetic frame clock, so screen flows can
// be driven in a unit test without a window.
func stepWorld(w *World, dt float64) { w.update(testCtx(dt)) }

func testCtx(dt float64) *engine.Ctx {
	return &engine.Ctx{Clock: &core.Clock{FixedStep: dt, TimeScale: 1, RawDeltaTime: dt, DeltaTime: dt}}
}

func TestSettingsPageAdjustsFadersAndReturnsToTitle(t *testing.T) {
	w := runWorld(t, Options{Seed: 3})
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
		t.Fatalf("cursor should be on settings: menuIdx=%d", w.menuIdx)
	}
	tap("enter")
	if w.state != stateSettings {
		t.Fatalf("enter on settings should open settings: state=%v", w.state)
	}
	// Video tab (0) opens with display mode at row 0; cycle it once.
	tap("right")
	tap("right")
	if w.settings.Mode != settings.Fullscreen {
		t.Fatalf("display mode should cycle windowed -> borderless -> fullscreen: %v", w.settings.Mode)
	}
	// Audio tab: master 80 -> 85, music 50 -> 55.
	tap("tabnext")
	if w.setTab != 1 {
		t.Fatalf("tabnext should switch to the audio tab: %d", w.setTab)
	}
	tap("right")
	if w.settings.MasterVol != 85 {
		t.Fatalf("master should step up to 85%%: %d", w.settings.MasterVol)
	}
	if v := w.aud.Volume(); math.Abs(v-0.85) > 1e-6 {
		t.Fatalf("master bus gain = %.2f, want 0.85", v)
	}
	tap("down")
	tap("right")
	if w.settings.MusicVol != 55 {
		t.Fatalf("music should step up to 55%%: %d", w.settings.MusicVol)
	}
	if v := w.aud.MusicVolume(); math.Abs(v-0.55) > 1e-6 {
		t.Fatalf("music bus gain = %.2f, want 0.55", v)
	}
	tap("down")
	tap("right")
	if w.settings.SfxVol != 85 {
		t.Fatalf("sfx should step up to 85%%: %d", w.settings.SfxVol)
	}
	if v := w.aud.SfxVolume(); math.Abs(v-0.85) > 1e-6 {
		t.Fatalf("sfx bus gain = %.2f, want 0.85", v)
	}
	// The settings file round-trips every field.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := saveSettingsFile(path, &w.settings); err != nil {
		t.Fatalf("saveSettingsFile: %v", err)
	}
	got, recovered := loadSettingsFile(path, nil)
	if recovered {
		t.Fatal("clean save should not report recovery")
	}
	if got.MusicVol != 55 || got.SfxVol != 85 || got.MasterVol != 85 || got.Mode != settings.Fullscreen {
		t.Fatalf("settings lost on round trip: %+v", got)
	}
	// A fresh install seeds the three legacy controls from an old progress.json.
	fresh, _ := loadSettingsFile(filepath.Join(t.TempDir(), "missing.json"), &progress{MusicVol: 70, SfxVol: 90, ShakeOff: true})
	if fresh.MusicVol != 70 || fresh.SfxVol != 90 || fresh.Shake != 0 {
		t.Fatalf("legacy import wrong: %+v", fresh)
	}
	// Language tab: moving to the next row switches the interface immediately.
	for i := 0; i < 3; i++ {
		tap("tabnext")
	}
	if w.setTab != 4 {
		t.Fatalf("expected language tab, got %d", w.setTab)
	}
	before := w.tr("mode.campaign")
	tap("down")
	if w.settings.Lang != "zh-Hant" || w.lang != "zh-Hant" {
		t.Fatalf("language should switch to zh-Hant: %q", w.settings.Lang)
	}
	if after := w.tr("mode.campaign"); after == before || after != "戰役" {
		t.Fatalf("interface did not switch language: %q -> %q", before, after)
	}
	tap("escape")
	if w.state != stateTitle || w.menuIdx != menuIdxSettings {
		t.Fatalf("escape should return to the title on settings: state=%v idx=%d", w.state, w.menuIdx)
	}
}

func TestHitstopSlowsTheWorldForAnInstant(t *testing.T) {
	w := runWorld(t, Options{Seed: 5, Mode: "endless"})
	w.lvl.ents = nil
	for i := 0; i < 90; i++ { // let the speed ramp settle
		stepWorld(w, 1.0/60)
	}
	z0 := w.z
	stepWorld(w, 1.0/60)
	dz := w.z - z0
	if dz <= 0.01 {
		t.Fatalf("world did not move: dz=%.4f", dz)
	}
	z1 := w.z
	w.hitstop = 0.05
	stepWorld(w, 1.0/60)
	dzSlow := w.z - z1
	if dzSlow > dz*0.4 {
		t.Fatalf("hit-stop should all but freeze the hall: normal dz=%.4f, frozen dz=%.4f", dz, dzSlow)
	}
	// Once the timer runs out the hall moves at full speed again.
	for i := 0; i < 8; i++ {
		stepWorld(w, 1.0/60)
	}
	z2 := w.z
	stepWorld(w, 1.0/60)
	if back := w.z - z2; back < dz*0.8 {
		t.Fatalf("after hit-stop the hall should resume: dz=%.4f, want about %.4f", back, dz)
	}
}

func TestEveryCampaignRowCarriesAtLeastTwoLanes(t *testing.T) {
	tbl, err := loadLevels()
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range tbl {
		if d.Blocked < 2 {
			t.Errorf("level %s: blocked=%d, every campaign row must carry at least two lanes of glass", d.ID, d.Blocked)
		}
		for _, prog := range []float64{0.0, 0.05, 0.2, 0.6, 0.95} {
			if b := campaignBlocked(d.Blocked, prog); b < 2 {
				t.Errorf("level %d (%s): campaignBlocked(%d, %.2f) = %d, want >= 2", i+1, d.ID, d.Blocked, prog, b)
			}
		}
		if d.Spacing > 7.6 {
			t.Errorf("level %s: spacing=%.2f, the dense-corridor polish caps campaign spacing at 7.6 m", d.ID, d.Spacing)
		}
	}
}

// -- bot pass-rate harness ----------------------------------------------------

// simulateBot plays one campaign level with the demo bot and no window. It
// reports whether the level was cleared and the medal earned (0 if none).
func simulateBot(t *testing.T, level int, seed uint64) (cleared bool, medal int, frames int) {
	w, err := NewWorld(Options{NoAudio: true, NoSave: true, Deterministic: true, Auto: true, Mode: "campaign", Level: level, Seed: seed})
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	if err := w.init(nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	c := testCtx(1.0 / 60)
	// Generous frame budget: slow-motion pickups stretch a run well past
	// Length/runSpeed, and a timeout reads as a failed clear.
	limit := int(w.def.Length/runSpeed*60*2.2) + 1800
	for i := 0; i < limit; i++ {
		w.update(c)
		if w.state == stateResult {
			return true, w.levelMedal, i
		}
		if w.state == stateOver {
			return false, 0, i
		}
	}
	return false, 0, limit
}

// TestCampaignBotRates is the balance gate from the phase-1 plan: each of the
// 40 levels is played by the bot 20 times (different run seeds) and must be
// cleared between 40% and 90% of the time — hard enough to need skill, easy
// enough to be beatable. It is slow (minutes), so it only runs when asked:
//
//	SPLINTER_BOT_RATES=1 go test ./examples/smash/game -run BotRates -v
func TestCampaignBotRates(t *testing.T) {
	if os.Getenv("SPLINTER_BOT_RATES") == "" {
		t.Skip("set SPLINTER_BOT_RATES=1 to run the 40-level bot balance pass")
	}
	const attempts = 20
	if os.Getenv("SPLINTER_BOT_LEVELS") != "" {
		// Debug subset, e.g. SPLINTER_BOT_LEVELS=1,2,9,40
	}
	type res struct {
		ord                    int
		clears, gold, sil, brz int
	}
	results := make([]res, campaignCount)
	done := make(chan res, campaignCount)
	for lv := 0; lv < campaignCount; lv++ {
		if only := os.Getenv("SPLINTER_BOT_LEVELS"); only != "" && !strings.Contains(","+only+",", fmt.Sprintf(",%d,", lv+1)) {
			done <- res{ord: lv}
			continue
		}
		go func(lv int) {
			r := res{ord: lv}
			for a := 0; a < attempts; a++ {
				ok, med, _ := simulateBot(t, lv+1, uint64(1000+lv*100+a))
				if ok {
					r.clears++
					switch med {
					case 3:
						r.gold++
					case 2:
						r.sil++
					case 1:
						r.brz++
					}
				}
			}
			done <- r
		}(lv)
	}
	for i := 0; i < campaignCount; i++ {
		r := <-done
		results[r.ord] = r
	}
	total := 0
	for _, r := range results {
		total += r.clears
		d, _ := levelByOrdinal(r.ord)
		t.Logf("%s %-6s clear %2d/%d  gold %2d silver %2d bronze %2d none %2d", d.ID, d.Name, r.clears, attempts, r.gold, r.sil, r.brz, r.clears-r.gold-r.sil-r.brz)
	}
	for _, r := range results {
		if only := os.Getenv("SPLINTER_BOT_LEVELS"); only != "" && !strings.Contains(","+only+",", fmt.Sprintf(",%d,", r.ord+1)) {
			continue
		}
		if r.clears < 8 || r.clears > 18 {
			d, _ := levelByOrdinal(r.ord)
			t.Errorf("%s %s: bot clears %d/%d, outside the 40%%-90%% band", d.ID, d.Name, r.clears, attempts)
		}
	}
}
