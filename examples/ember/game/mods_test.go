package game

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/replay"
)

// The picker defines a run, so it must be a function of the seed and nothing
// else: a replay stores the ids, and a second pick with the same seed that came
// out different would make the file a lie.
func TestPickModsIsStableForASeed(t *testing.T) {
	for _, seed := range []uint64{0, 1, 3, 42, 1 << 40} {
		a := modIDs(pickMods(seed, 3))
		b := modIDs(pickMods(seed, 3))
		if a != b {
			t.Fatalf("seed %d: %q then %q", seed, a, b)
		}
		if n := len(strings.Split(a, ",")); n != 3 {
			t.Fatalf("seed %d asked for 3, got %d (%q)", seed, n, a)
		}
	}
}

// Two modifiers that edit the same number would stack into a run nobody tuned,
// so a group can appear once.
func TestPickModsNeverRepeatsAGroup(t *testing.T) {
	groups := map[string]string{}
	for _, m := range modPool() {
		groups[m.id] = m.group
	}
	seen := map[string]bool{}
	spread := 0
	for seed := uint64(0); seed < 500; seed++ {
		line := modIDs(pickMods(seed, 3))
		seen[line] = true
		used := map[string]bool{}
		for _, id := range strings.Split(line, ",") {
			g := groups[id]
			if g == "" {
				t.Fatalf("seed %d: unknown id %q", seed, id)
			}
			if used[g] {
				t.Fatalf("seed %d: group %q twice in %q", seed, g, line)
			}
			used[g] = true
		}
	}
	spread = len(seen)
	if spread < 20 {
		t.Fatalf("only %d distinct modifier lines in 500 seeds; the picker is not spreading", spread)
	}
}

// tune is the only way a modifier touches the run. If a modifier stops changing
// the numbers, the title screen would advertise it and the fight would ignore it.
func TestEveryModChangesSomething(t *testing.T) {
	base := defaultTune()
	for _, m := range modPool() {
		got := tuneFor([]mod{m})
		if got == base {
			t.Errorf("modifier %q leaves the tune untouched", m.id)
		}
	}
}

// A replay records ids, and an id from a newer build must degrade, not refuse.
func TestModsByIDSkipsUnknown(t *testing.T) {
	mods, unknown := modsByID("thin,fromTheFuture,swift")
	if len(mods) != 2 || mods[0].id != "thin" || mods[1].id != "swift" {
		t.Fatalf("mods = %v", modIDs(mods))
	}
	if len(unknown) != 1 || unknown[0] != "fromTheFuture" {
		t.Fatalf("unknown = %v", unknown)
	}
	if mods, unknown := modsByID(""); mods != nil || unknown != nil {
		t.Fatalf("empty ids: %v %v", mods, unknown)
	}
}

// The daily seed is the reason two machines argue about the same run, so it must
// not drift with the build or the platform.
func TestDailySeedIsPinned(t *testing.T) {
	cases := map[string]uint64{
		"2026-12-17": 5984976258362383114,
		"2026-01-01": 2646395026311485413,
	}
	for date, want := range cases {
		if got := DailySeed(date); got != want {
			t.Errorf("%s: %d, want %d", date, got, want)
		}
	}
	if DailySeed("2026-12-17") == DailySeed("2026-12-18") {
		t.Error("consecutive days share a seed")
	}
}

// The mask is the file format: every action is in it, in this order, and reading
// it back writes every action (a frame must not inherit a held key).
func TestMaskRoundTrip(t *testing.T) {
	w := &World{held: map[string]bool{}}
	w.setMask(^uint32(0))
	all := heldMask(w)
	var want uint32
	for _, b := range bitNames {
		want |= b.bit
	}
	if all != want {
		t.Fatalf("all-held mask %#x, want %#x", all, want)
	}
	w.setMask(bitUp | bitAttack)
	if got := heldMask(w); got != bitUp|bitAttack {
		t.Fatalf("mask %#x", got)
	}
	for _, b := range bitNames {
		if b.bit&(bitUp|bitAttack) != 0 {
			continue
		}
		if w.held[b.name] {
			t.Errorf("%q still held after a mask that did not set it", b.name)
		}
	}
	// The mask travels as a uvarint, so the width is not a hard byte limit — but
	// a mask wider than 16 bits starts costing an extra byte per run for nothing,
	// and every bit added here is a bit older replays will read as "not held".
	// Sixteen is the ceiling the format was sized for (nine are in use).
	if len(bitNames) > 16 {
		t.Fatalf("bitNames has %d entries; the mask is sized for 16 bits", len(bitNames))
	}
}

// Header bits must be unique and start at 1: a duplicate would make two actions
// indistinguishable in every replay ever written.
func TestCommandBitsAreUnique(t *testing.T) {
	seen := map[uint32]bool{}
	for _, b := range bitNames {
		if b.bit == 0 {
			t.Fatalf("%q has bit zero", b.name)
		}
		if seen[b.bit] {
			t.Fatalf("duplicate bit %#x at %q", b.bit, b.name)
		}
		seen[b.bit] = true
	}
}

// The recorder must agree with the world it recorded: same seed, same modifiers,
// same input, same checksum on the first frame. This is the property the whole
// phase rests on, checked without a window.
func TestPlaybackMatchesRecording(t *testing.T) {
	rec := replay.NewRecorder("ember", 5, 60, 1)
	sum := uint64(1234)
	for i := 0; i < 40; i++ {
		rec.Frame(uint32(i%5), func() uint64 { return sum + uint64(i) })
	}
	file := rec.Replay()
	if len(file.Checks) != 40 {
		t.Fatalf("checks = %d, want one per tick", len(file.Checks))
	}
	p := replay.NewPlayer(file)
	for i := 1; i <= file.Len(); i++ {
		if _, ok := p.Next(); !ok {
			t.Fatalf("ended at %d", i)
		}
		if err := p.Verify(i, sum+uint64(i-1)); err != nil {
			t.Fatalf("%v", err)
		}
	}
	if len(p.Failures()) != 0 {
		t.Fatalf("failures: %v", p.Failures())
	}
}
