package anim

import (
	"image"
	"slices"
	"testing"
)

// A 4-frame loop at 10 fps: one frame every 0.1s.
// names strips the payload, for tests whose subject is which events fired.
func names(evs []Event) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.Name
	}
	return out
}

func fourFrames() *Set {
	set := NewSet()
	set.Add(Clip{
		Name: "run",
		Frames: []image.Rectangle{
			image.Rect(0, 0, 8, 8), image.Rect(8, 0, 16, 8),
			image.Rect(16, 0, 24, 8), image.Rect(24, 0, 32, 8),
		},
		FPS:  10,
		Loop: true,
	})
	return set
}

func TestAtIgnoresFramesOutsideTheClip(t *testing.T) {
	c := Clip{Frames: []image.Rectangle{{}, {}}}
	c.At(0, "a").At(1, "b").At(2, "too far").At(-1, "negative").At(0, "")
	if len(c.Events) != 2 {
		t.Fatalf("events = %+v, want two", c.Events)
	}
}

func TestEventsFireWhenTheirFrameBegins(t *testing.T) {
	set := fourFrames()
	c, _ := set.Get("run")
	c.At(2, "step")

	s := NewState(set)
	s.Play("run")

	// Frame 0 -> 1: no event.
	if got := s.Update(0.1); len(got) != 0 {
		t.Fatalf("update 1 fired %v, want nothing", got)
	}
	// Frame 1 -> 2: the event.
	if got := s.Update(0.1); !slices.Equal(names(got), []string{"step"}) {
		t.Fatalf("update 2 fired %v, want [step]", got)
	}
	// Frame 2 -> 3: nothing again.
	if got := s.Update(0.1); len(got) != 0 {
		t.Fatalf("update 3 fired %v, want nothing", got)
	}
}

func TestEventsFireOncePerCrossingNotOncePerTick(t *testing.T) {
	set := fourFrames()
	c, _ := set.Get("run")
	c.At(2, "step")
	s := NewState(set)
	s.Play("run")

	// Two ticks inside one frame must not fire the same event twice.
	s.Update(0.04)
	s.Update(0.03)
	got := s.Update(0.04) // now at 0.11s -> frame 1
	if len(got) != 0 {
		t.Fatalf("fired %v while still inside frame 1", got)
	}
	got = s.Update(0.1) // 0.21s -> frame 2
	if !slices.Equal(names(got), []string{"step"}) {
		t.Fatalf("fired %v, want [step] once", got)
	}
}

func TestAFrameLongerThanTheTickFiresEverythingItCrossedInOrder(t *testing.T) {
	set := fourFrames()
	c, _ := set.Get("run")
	c.At(1, "a").At(2, "b").At(3, "c")
	s := NewState(set)
	s.Play("run")
	// A 0.45s tick starts at frame 0 and lands back on frame 0, wrapping once: it
	// crossed 1, 2 and 3 on the way.
	got := s.Update(0.45)
	if !slices.Equal(names(got), []string{"a", "b", "c"}) {
		t.Fatalf("fired %v, want [a b c]", got)
	}
}

func TestANonLoopingClipFiresItsLastFrameOnce(t *testing.T) {
	set := NewSet()
	set.Add(Clip{
		Name:   "die",
		Frames: []image.Rectangle{{}, {}, {}},
		FPS:    10,
	})
	c, _ := set.Get("die")
	c.At(2, "gone")

	s := NewState(set)
	s.Play("die")
	var fired []string
	// 0.5s of ticks is far longer than the clip; the event must appear once.
	for range 30 {
		fired = append(fired, names(s.Update(1.0/60))...)
	}
	if !slices.Equal(fired, []string{"gone"}) {
		t.Fatalf("fired %v, want exactly [gone]", fired)
	}
	if !s.Done() {
		t.Fatal("clip did not report Done")
	}
}

func TestSpeedScalesEventsWithPlayback(t *testing.T) {
	set := fourFrames()
	c, _ := set.Get("run")
	c.At(2, "step")
	s := NewState(set)
	s.Play("run")
	s.SetSpeed(2)
	// At double speed one 0.1s tick crosses two frames: 0 -> 2.
	if got := s.Update(0.1); !slices.Equal(names(got), []string{"step"}) {
		t.Fatalf("fired %v at 2x, want [step]", got)
	}
}

func TestEventsStopWhenTheClipIsSwitched(t *testing.T) {
	set := fourFrames()
	run, _ := set.Get("run")
	run.At(2, "step")
	set.Add(Clip{Name: "idle", Frames: []image.Rectangle{{}}, FPS: 4, Loop: true})

	s := NewState(set)
	s.Play("run")
	s.Play("idle")
	// Frame 2 of run never begins, so the event never fires.
	for range 40 {
		if got := s.Update(0.05); len(got) != 0 {
			t.Fatalf("idle fired %v", got)
		}
	}
}
