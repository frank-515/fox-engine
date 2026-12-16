package attr

import "testing"

func TestSetWritesAndNotifiesOncePerChange(t *testing.T) {
	s := New(map[Name]float64{"hp": 3})
	var got []Change
	s.Subscribe(func(c Change) { got = append(got, c) })

	if !s.Set("hp", 2) {
		t.Fatal("Set should report a change")
	}
	if s.Set("hp", 2) {
		t.Fatal("writing the same value must not report a change")
	}
	if len(got) != 1 {
		t.Fatalf("want 1 change, got %d (%+v)", len(got), got)
	}
	if got[0].Old != 3 || got[0].New != 2 || got[0].Name != "hp" {
		t.Fatalf("unexpected change %+v", got[0])
	}
}

func TestAddReturnsNewValueAndReports(t *testing.T) {
	s := New(nil)
	var last Change
	s.Subscribe(func(c Change) { last = c })

	v, changed := s.Add("hp", 5)
	if v != 5 || !changed {
		t.Fatalf("Add on a missing attribute: v=%v changed=%v", v, changed)
	}
	if last.Old != 0 || last.New != 5 {
		t.Fatalf("missing attribute should read as 0, got %+v", last)
	}
}

func TestSubscriberCanCancelItself(t *testing.T) {
	s := New(nil)
	calls := 0
	var cancel func()
	cancel = s.Subscribe(func(Change) {
		calls++
		cancel()
	})
	s.Set("hp", 1)
	s.Set("hp", 2)
	if calls != 1 {
		t.Fatalf("cancelled subscriber ran %d times, want 1", calls)
	}
}

func TestCancelIsIdempotent(t *testing.T) {
	s := New(nil)
	cancel := s.Subscribe(func(Change) { t.Fatal("should not run") })
	cancel()
	cancel()
	s.Set("hp", 1)
}

func TestSubscriberMaySubscribeDuringEmit(t *testing.T) {
	s := New(nil)
	inner := 0
	s.Subscribe(func(Change) {
		s.Subscribe(func(Change) { inner++ })
	})
	s.Set("hp", 1) // first callback adds a second; it must not run this round
	if inner != 0 {
		t.Fatalf("subscriber added mid-walk ran %d times, want 0", inner)
	}
	s.Set("hp", 2)
	if inner != 1 {
		t.Fatalf("subscriber added mid-walk ran %d times on the next change, want 1", inner)
	}
}

func TestClampWritesOnlyWhenNeeded(t *testing.T) {
	s := New(map[Name]float64{"hp": 5})
	var got []Change
	s.Subscribe(func(c Change) { got = append(got, c) })

	s.Clamp("hp", 0, 10)
	if len(got) != 0 {
		t.Fatalf("clamp inside range wrote %d changes", len(got))
	}
	s.Clamp("hp", 0, 4)
	if s.Get("hp") != 4 || len(got) != 1 {
		t.Fatalf("clamp above max: hp=%v changes=%d", s.Get("hp"), len(got))
	}
}

func TestNamesAreSortedAndSnapshotIsACopy(t *testing.T) {
	s := New(map[Name]float64{"speed": 1, "hp": 2, "damage": 3})
	names := s.Names()
	want := []Name{"damage", "hp", "speed"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}

	snap := s.Snapshot()
	snap["hp"] = 99
	if s.Get("hp") != 2 {
		t.Fatal("Snapshot must not alias the set")
	}
}

func TestCloneSharesNoState(t *testing.T) {
	a := New(map[Name]float64{"hp": 1})
	b := a.Clone()
	var got []Change
	a.Subscribe(func(c Change) { got = append(got, c) })

	b.Set("hp", 2)
	if a.Get("hp") != 1 {
		t.Fatal("clone shares values with the original")
	}
	if len(got) != 0 {
		t.Fatal("clone shares subscribers with the original")
	}
}

func TestMissingAttributeReadsZeroAndHasIsFalse(t *testing.T) {
	s := New(nil)
	if s.Get("hp") != 0 {
		t.Fatal("missing attribute should read 0")
	}
	if s.Has("hp") {
		t.Fatal("Has must be false for an unset attribute")
	}
}
