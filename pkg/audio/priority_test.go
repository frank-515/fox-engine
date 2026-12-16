package audio

import "testing"

// The voice budget exists because a fight is louder than a mixer. These tests
// pin the three rules that make it a policy instead of a counter: a weapon may
// cut a hit, an equal may not, and a quiet room stays quiet.

func TestPriorityOrdersWeaponAboveEffectAboveUI(t *testing.T) {
	if !(PriorityWeapon > PriorityEffect && PriorityEffect > PriorityUI) {
		t.Fatalf("priority order is wrong: ui=%d effect=%d weapon=%d", PriorityUI, PriorityEffect, PriorityWeapon)
	}
	if PriorityUI.String() != "ui" || PriorityEffect.String() != "effect" || PriorityWeapon.String() != "weapon" {
		t.Fatalf("priority names changed: %v %v %v", PriorityUI, PriorityEffect, PriorityWeapon)
	}
}

func TestWeaponStealsAVoiceFromEffects(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())
	s.Load("shot", tone())
	s.SetLimit(2)

	for range 2 {
		if err := s.PlayWith("hit", PriorityEffect); err != nil {
			t.Fatalf("hit: %v", err)
		}
	}
	first := be.voices[0]

	if err := s.PlayWith("shot", PriorityWeapon); err != nil {
		t.Fatalf("shot: %v", err)
	}
	if first.playing {
		t.Fatal("the weapon did not stop an effect")
	}
	if first.stops != 1 {
		t.Fatalf("stolen voice stopped %d times, want 1", first.stops)
	}
	st := s.Stats()
	if st.SfxLive != 2 {
		t.Fatalf("live = %d, want 2 (the budget)", st.SfxLive)
	}
	if st.Stolen != 1 {
		t.Fatalf("stolen = %d, want 1", st.Stolen)
	}
	if st.Dropped != 0 {
		t.Fatalf("dropped = %d, want 0: a weapon should never be dropped at this priority", st.Dropped)
	}
}

func TestAnEqualPriorityPlayIsDroppedNotStolen(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())
	s.SetLimit(2)

	for range 4 {
		if err := s.PlayWith("hit", PriorityEffect); err != nil {
			t.Fatalf("hit: %v", err)
		}
	}
	// The two that got in must still be playing: equal priority never cuts.
	for i := range 2 {
		if !be.voices[i].playing {
			t.Fatalf("voice %d was cut by a same-priority play", i)
		}
	}
	if len(be.voices) != 2 {
		t.Fatalf("backend made %d voices, want 2: a dropped play must not decode", len(be.voices))
	}
	st := s.Stats()
	if st.Dropped != 2 {
		t.Fatalf("dropped = %d, want 2", st.Dropped)
	}
	if st.Stolen != 0 {
		t.Fatalf("stolen = %d, want 0", st.Stolen)
	}
}

// A burst is 1000 shots in one frame, which is what a broken spawner or a
// scripted stress test looks like. The rule is "the budget holds": equal
// priorities do not cut each other, so the rest are dropped, not stacked.
func TestAThousandShotsInOneFrameKeepTheBudget(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	s.SetLimit(8)

	for range 1000 {
		if err := s.PlayWith("shot", PriorityWeapon); err != nil {
			t.Fatalf("shot: %v", err)
		}
	}
	st := s.Stats()
	if st.SfxLive != 8 {
		t.Fatalf("live = %d, want 8", st.SfxLive)
	}
	if st.Plays != 8 {
		t.Fatalf("plays = %d, want 8: a dropped play must not decode a clip", st.Plays)
	}
	if st.Dropped != 992 {
		t.Fatalf("dropped = %d, want 992", st.Dropped)
	}
	if len(be.voices) != 8 {
		t.Fatalf("backend made %d voices, want 8", len(be.voices))
	}
}

// The same 1000 shots spread over time: each clip finishes before the next ten
// arrive, so none of them is dropped and the live count never leaves the budget.
func TestAThousandShotsOverTimeAllSound(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	s.SetLimit(8)

	for i := range 1000 {
		if err := s.PlayWith("shot", PriorityWeapon); err != nil {
			t.Fatalf("shot %d: %v", i, err)
		}
		if i%8 == 7 {
			// The 0.1s clip ends: every live voice reports finished, and the next
			// Play prunes them.
			for _, v := range be.voices {
				v.playing = false
			}
			s.Update(1.0 / 60)
		}
		if live := s.Stats().SfxLive; live > 8 {
			t.Fatalf("after %d shots live = %d, over the budget", i, live)
		}
	}
	st := s.Stats()
	if st.Plays != 1000 {
		t.Fatalf("plays = %d, want 1000", st.Plays)
	}
	if st.Dropped != 0 || st.Stolen != 0 {
		t.Fatalf("dropped=%d stolen=%d, want 0/0 when clips finish in time", st.Dropped, st.Stolen)
	}
}

func TestUISoundsGoFirst(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("blip", tone())
	s.Load("hit", tone())
	s.SetLimit(2)

	if err := s.PlayWith("blip", PriorityUI); err != nil {
		t.Fatalf("blip: %v", err)
	}
	if err := s.PlayWith("hit", PriorityEffect); err != nil {
		t.Fatalf("hit: %v", err)
	}
	ui := be.voices[0]

	// A second effect must take the UI slot, not the effect slot: same priority
	// as the hit means it cannot cut the hit, but it can cut the blip.
	if err := s.PlayWith("hit", PriorityEffect); err != nil {
		t.Fatalf("hit: %v", err)
	}
	if ui.playing {
		t.Fatal("an effect did not take the UI slot")
	}
	if !be.voices[1].playing {
		t.Fatal("the older effect was cut for an equal-priority effect")
	}
}

func TestZeroLimitMeansNoCap(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())
	s.SetLimit(0)
	for range 40 {
		if err := s.PlayWith("hit", PriorityEffect); err != nil {
			t.Fatalf("hit: %v", err)
		}
	}
	if got := s.Stats().SfxLive; got != 40 {
		t.Fatalf("live = %d with no cap, want 40", got)
	}
}

func TestPlayDefaultsToEffectPriority(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())
	s.SetLimit(1)
	// One plain Play fills the only slot...
	if err := s.Play("hit"); err != nil {
		t.Fatalf("play: %v", err)
	}
	// ...so a UI sound cannot take it, which only holds if Play used Effect.
	if err := s.PlayWith("hit", PriorityUI); err != nil {
		t.Fatalf("ui: %v", err)
	}
	st := s.Stats()
	if st.Dropped != 1 || st.Stolen != 0 {
		t.Fatalf("dropped=%d stolen=%d, want 1/0 (Play must default to effect)", st.Dropped, st.Stolen)
	}
}
