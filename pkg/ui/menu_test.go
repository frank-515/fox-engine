package ui

import "testing"

func TestMenuStateMoveWraps(t *testing.T) {
	s := menuState{n: 3}
	s.move(1)
	s.move(1)
	s.move(1)
	if s.sel != 0 {
		t.Errorf("three steps on three rows = %d, want 0", s.sel)
	}
	s.move(-1)
	if s.sel != 2 {
		t.Errorf("one step back = %d, want 2 (wrap)", s.sel)
	}
}

func TestMenuStateMoveEmpty(t *testing.T) {
	s := menuState{}
	s.move(1)
	s.move(-1)
	if s.sel != 0 {
		t.Errorf("empty menu moved to %d", s.sel)
	}
}

func TestMenuStateSelectClamps(t *testing.T) {
	s := menuState{n: 4}
	s.selectAt(9)
	if s.sel != 3 {
		t.Errorf("selectAt(9) = %d, want 3", s.sel)
	}
	s.selectAt(-5)
	if s.sel != 0 {
		t.Errorf("selectAt(-5) = %d, want 0", s.sel)
	}
}

func TestMenuNavigationLength(t *testing.T) {
	// The widget half needs a GPU, so what is checked here is that the state
	// machine a menu relies on never produces an index outside the row list.
	s := menuState{n: 2}
	for i := 0; i < 10; i++ {
		s.move(1)
		if s.sel < 0 || s.sel >= 2 {
			t.Fatalf("step %d selected %d", i, s.sel)
		}
	}
}
