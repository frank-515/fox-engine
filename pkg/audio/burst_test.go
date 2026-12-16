package audio

import "testing"

// A frame that asks for a thousand sounds is not a bug in the mixer; it is a
// particle effect or a boss dying with forty crates on screen. The mixer's job is
// to survive it, spend a bounded number of voices, and say how many it refused.

func TestAThousandPlaysInOneFrameSurviveTheBudget(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())

	for range 1000 {
		if err := s.Play("hit"); err != nil {
			t.Fatalf("Play: %v", err)
		}
	}
	if got := len(s.sfx); got > defaultLimit {
		t.Fatalf("%d live one-shots, want at most the limit of %d", got, defaultLimit)
	}
	st := s.Stats()
	if st.Dropped == 0 {
		t.Fatal("a thousand equal-priority plays dropped nothing: the budget is not a budget")
	}
	if st.Dropped < 900 {
		t.Fatalf("dropped %d of 1000, want most of them", st.Dropped)
	}

	s.Update(1.0 / 60)
	if got := len(s.sfx); got > defaultLimit {
		t.Fatalf("%d live after Update", got)
	}
}

func TestPlayOnABusIsAlsoBudgeted(t *testing.T) {
	s := New(&fakeBackend{})
	s.Load("hit", tone())
	for range 200 {
		if err := s.PlayOn(BusUI, "hit"); err != nil {
			t.Fatalf("PlayOn: %v", err)
		}
	}
	if got := len(s.sfx); got > defaultLimit {
		t.Fatalf("%d live UI sounds, want at most %d", got, defaultLimit)
	}
}
