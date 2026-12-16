package anim

import (
	"image"
	"testing"
)

func frames(n int) []image.Rectangle {
	out := make([]image.Rectangle, n)
	for i := range out {
		out[i] = image.Rect(i*16, 0, i*16+16, 16)
	}
	return out
}

func testSet() *Set {
	s := NewSet()
	s.Add(Clip{Name: "idle", Frames: frames(2), FPS: 10, Loop: true})
	s.Add(Clip{Name: "hit", Frames: frames(3), FPS: 10, Loop: false})
	return s
}

func TestPlayIsIdempotent(t *testing.T) {
	st := NewState(testSet())
	if !st.Play("idle") {
		t.Fatal("first Play returned false")
	}
	st.Update(0.15)
	if st.Index() != 1 {
		t.Fatalf("index = %d after 0.15s at 10fps, want 1", st.Index())
	}
	// A game calls Play every frame; that must not rewind the clip.
	if st.Play("idle") {
		t.Error("re-Playing the active clip returned true")
	}
	st.Update(0.02) // 0.17s in: still frame 1, and short of the 0.2s wrap
	if st.Index() != 1 {
		t.Errorf("index = %d, want 1: the clip was restarted", st.Index())
	}
}

func TestSwitchRestarts(t *testing.T) {
	st := NewState(testSet())
	st.Play("idle")
	st.Update(0.15)
	if !st.Play("hit") {
		t.Fatal("switch returned false")
	}
	if st.Index() != 0 || st.Clip() != "hit" {
		t.Errorf("after switch: index %d clip %q", st.Index(), st.Clip())
	}
}

func TestLoopWraps(t *testing.T) {
	st := NewState(testSet())
	st.Play("idle") // 2 frames at 10fps = 0.2s per cycle
	st.Update(0.25)
	if st.Index() != 0 {
		t.Errorf("index = %d after one full cycle plus 0.05s, want 0", st.Index())
	}
	st.Update(10) // an hour in the background must not break the wrap
	if st.Index() < 0 || st.Index() > 1 {
		t.Errorf("index = %d out of range after a long update", st.Index())
	}
	if st.Done() {
		t.Error("a looping clip reported Done")
	}
}

func TestOneShotHoldsLastFrame(t *testing.T) {
	st := NewState(testSet())
	st.Play("hit") // 3 frames, 0.3s total
	st.Update(0.5)
	if !st.Done() {
		t.Error("a finished one-shot did not report Done")
	}
	if st.Index() != 2 {
		t.Errorf("index = %d, want the last frame 2", st.Index())
	}
	// A finished clip stops advancing, so Frame() is stable for a death pose.
	before := st.Frame()
	st.Update(1)
	if st.Frame() != before {
		t.Error("Frame changed after Done")
	}
}

func TestReplayResetsOneShot(t *testing.T) {
	st := NewState(testSet())
	st.Play("hit")
	st.Update(0.5)
	st.Replay()
	if st.Done() || st.Index() != 0 {
		t.Errorf("after Replay: done %v index %d", st.Done(), st.Index())
	}
}

func TestSpeedScales(t *testing.T) {
	st := NewState(testSet())
	st.Play("idle")
	st.SetSpeed(2)
	st.Update(0.1) // 0.2s of clip time = one full cycle of idle
	if st.Index() != 0 {
		t.Errorf("index = %d at double speed after 0.1s, want 0", st.Index())
	}
	st.SetSpeed(0)
	st.Update(1)
	if st.Index() != 0 {
		t.Errorf("index moved while speed was 0: %d", st.Index())
	}
}

func TestUnknownClipAndEmptyState(t *testing.T) {
	st := NewState(testSet())
	if st.Play("nope") {
		t.Error("Play accepted a name that is not in the set")
	}
	st.Update(1)
	if st.Frame() != (image.Rectangle{}) {
		t.Error("an idle state returned a frame")
	}
	if st.Index() != 0 {
		t.Error("an idle state reported a non-zero index")
	}
}

func TestSetKeepsInsertionOrder(t *testing.T) {
	s := testSet()
	s.Add(Clip{Name: "idle", Frames: frames(1)}) // replace
	names := s.Names()
	if len(names) != 2 || names[0] != "idle" || names[1] != "hit" {
		t.Errorf("names = %v, want [idle hit]", names)
	}
	if s.Len() != 2 {
		t.Errorf("len = %d, want 2", s.Len())
	}
}

func TestDurationDefaults(t *testing.T) {
	c := Clip{Frames: frames(12)} // no FPS: 12fps by default
	if c.Duration() != 1 {
		t.Errorf("duration = %v, want 1s at the default 12fps", c.Duration())
	}
	if (&Clip{}).Duration() != 0 {
		t.Error("an empty clip should have zero duration")
	}
}
