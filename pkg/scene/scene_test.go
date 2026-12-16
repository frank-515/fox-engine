package scene

import (
	"errors"
	"testing"
)

type fakeLoader struct {
	loaded, released []string
	failLoad         error
	calls            int
}

func (f *fakeLoader) LoadScene(name string) error {
	f.calls++
	f.loaded = append(f.loaded, name)
	return f.failLoad
}

func (f *fakeLoader) ReleaseScene(name string) error {
	f.calls++
	f.released = append(f.released, name)
	return nil
}

func newTransition(l Loader, out, in float64) *Transition {
	t := New(out, in)
	t.SetLoader(l)
	t.SetCurrent("level1")
	return t
}

// step runs the transition frame by frame at 60Hz, like the engine does, and
// returns the alphas it produced.
func step(t *Transition, seconds float64) []float64 {
	var out []float64
	frames := int(seconds*60 + 0.5)
	for i := 0; i < frames; i++ {
		t.Update(1.0 / 60)
		out = append(out, t.Alpha())
	}
	return out
}

func TestTransitionOrderAndAlpha(t *testing.T) {
	l := &fakeLoader{}
	tr := newTransition(l, 0.2, 0.2)
	var swappedTo string
	tr.OnSwap(func(n string) { swappedTo = n })

	tr.Go("level2")
	if tr.Phase() != FadingOut {
		t.Fatalf("phase = %v after Go, want out", tr.Phase())
	}
	if tr.Alpha() != 0 {
		t.Errorf("alpha = %v at the start, want 0", tr.Alpha())
	}

	step(tr, 0.1)
	if a := tr.Alpha(); a < 0.4 || a > 0.6 {
		t.Errorf("alpha = %v halfway out, want ~0.5", a)
	}
	if len(l.loaded) != 0 {
		t.Fatal("assets changed before the fade finished")
	}

	step(tr, 0.12) // past 0.2s: swap happened
	if swappedTo != "level2" {
		t.Errorf("onSwap got %q, want level2", swappedTo)
	}
	if len(l.released) != 1 || l.released[0] != "level1" {
		t.Errorf("released = %v, want [level1]", l.released)
	}
	if len(l.loaded) != 1 || l.loaded[0] != "level2" {
		t.Errorf("loaded = %v, want [level2]", l.loaded)
	}
	if tr.Phase() != FadingIn {
		t.Errorf("phase = %v after the swap, want in", tr.Phase())
	}

	step(tr, 0.25)
	if tr.Active() {
		t.Error("transition still active after both fades")
	}
	if tr.Alpha() != 0 {
		t.Errorf("alpha = %v when idle, want 0", tr.Alpha())
	}
	if tr.Current() != "level2" {
		t.Errorf("current = %q, want level2", tr.Current())
	}
}

func TestSwapHappensOnce(t *testing.T) {
	l := &fakeLoader{}
	tr := newTransition(l, 0.1, 0.1)
	tr.Go("level2")
	step(tr, 1.0)
	if len(l.loaded) != 1 {
		t.Errorf("LoadScene called %d times, want 1", len(l.loaded))
	}
	if len(l.released) != 1 {
		t.Errorf("ReleaseScene called %d times, want 1", len(l.released))
	}
}

func TestZeroFadesSwapImmediately(t *testing.T) {
	l := &fakeLoader{}
	tr := newTransition(l, 0, 0)
	tr.Go("level2")
	if tr.Active() {
		t.Error("a zero-fade transition stayed active")
	}
	if tr.Current() != "level2" || len(l.loaded) != 1 {
		t.Errorf("current %q loaded %v", tr.Current(), l.loaded)
	}
}

func TestRedirectMidTransition(t *testing.T) {
	l := &fakeLoader{}
	tr := newTransition(l, 0.2, 0.2)
	tr.Go("level2")
	step(tr, 0.1)
	tr.Go("level3") // player mashed a door twice
	step(tr, 0.1)   // the fade continues from where it was
	if tr.Phase() != FadingIn && tr.Phase() != Idle {
		t.Errorf("phase = %v, want in/idle: the redirect restarted the fade", tr.Phase())
	}
	if len(l.loaded) != 1 || l.loaded[0] != "level3" {
		t.Errorf("loaded = %v, want one load of level3", l.loaded)
	}
	if len(l.released) != 1 || l.released[0] != "level1" {
		t.Errorf("released = %v, want one release of level1", l.released)
	}
}

func TestSameSceneIsNotReleasedAgain(t *testing.T) {
	l := &fakeLoader{}
	tr := newTransition(l, 0, 0)
	tr.Go("level1") // reload the scene we are already in
	if len(l.released) != 0 {
		t.Errorf("released %v: a scene must not be released before it is loaded", l.released)
	}
	if len(l.loaded) != 1 {
		t.Errorf("loaded = %v, want one load", l.loaded)
	}
}

func TestLoadErrorIsReportedNotFatal(t *testing.T) {
	l := &fakeLoader{failLoad: errors.New("manifest: missing atlas")}
	tr := newTransition(l, 0, 0)
	var got error
	tr.OnError(func(err error) { got = err })
	tr.Go("broken")
	if got == nil || tr.LastError() == nil {
		t.Fatal("a failed load was swallowed")
	}
	if tr.Active() {
		t.Error("a failed load left the transition stuck")
	}
	if tr.Current() != "broken" {
		t.Errorf("current = %q: the game should still see where it tried to go", tr.Current())
	}
}

func TestPhaseStrings(t *testing.T) {
	for p, want := range map[Phase]string{Idle: "idle", FadingOut: "out", FadingIn: "in", Swapping: "swap"} {
		if p.String() != want {
			t.Errorf("%d.String() = %q, want %q", p, p.String(), want)
		}
	}
}
