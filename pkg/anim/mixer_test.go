package anim

// The mixer's contract, stated as tests: what a queue waits for, what a fade
// does and does not emit, how a parameter picks a clip, and how two tracks share
// one event list without doubling a footstep.

import (
	"image"
	"math"
	"strings"
	"testing"
)

// sheet builds a set with clips of n frames at 10 fps (0.1s per frame).
func sheet(clips map[string]int, loop bool) *Set {
	set := NewSet()
	// Fixed order keeps the test readable when several clips share a name.
	for _, name := range []string{"idle", "run", "walk", "attack", "blink", "wave"} {
		n, ok := clips[name]
		if !ok {
			continue
		}
		frames := make([]image.Rectangle, n)
		for i := range frames {
			frames[i] = image.Rect(i*8, 0, i*8+8, 8)
		}
		set.Add(Clip{Name: name, Frames: frames, FPS: 10, Loop: loop})
	}
	return set
}

func TestMixerPlaySwitchesImmediately(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "run": 4}, true))
	m.Play("idle")
	if !m.Play("run") {
		t.Fatal("Play(run) reported no change")
	}
	if m.Clip() != "run" || m.Index() != 0 {
		t.Fatalf("clip = %q frame %d, want run/0", m.Clip(), m.Index())
	}
	if m.Play("run") {
		t.Error("playing the current clip was reported as a change")
	}
}

func TestQueuedClipStartsWhenTheBaseFinishes(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "attack": 2}, false))
	m.Play("attack")
	m.Queue("idle")
	if len(m.Queued()) != 1 {
		t.Fatalf("Queued = %v, want one entry", m.Queued())
	}
	// 0.1s per frame: not done yet at 0.15s of walking through frame 1.
	m.Update(0.15)
	if m.Clip() != "attack" {
		t.Fatalf("clip = %q before the attack finished", m.Clip())
	}
	m.Update(0.1) // t = 0.25 >= 0.2 duration -> done, queue applies
	if m.Clip() != "idle" {
		t.Fatalf("clip = %q after the attack finished, want idle", m.Clip())
	}
	if len(m.Queued()) != 0 {
		t.Errorf("queue not drained: %v", m.Queued())
	}
}

// A looping clip never reports Done, so queuing behind it would silently never
// fire. The queue is drained only on Done, which is what makes "after idle,
// attack" a no-op instead of a surprise ten seconds later.
func TestQueueBehindALoopNeverFires(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "attack": 2}, true))
	m.Play("idle")
	m.Queue("attack")
	m.Update(5)
	if m.Clip() != "idle" {
		t.Fatalf("clip = %q, want idle (a looping base never ends)", m.Clip())
	}
}

func TestFadeDrawsBothClipsWithComplementaryWeights(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "run": 4}, true))
	m.Play("idle")
	if !m.Fade("run", 0.1) {
		t.Fatal("Fade reported no change")
	}
	m.Update(0.05) // halfway
	s := m.Sample()
	if len(s) != 2 {
		t.Fatalf("samples = %+v, want two during a fade", s)
	}
	if s[0].Clip != "idle" || s[1].Clip != "run" {
		t.Fatalf("order = %q,%q, want old then new", s[0].Clip, s[1].Clip)
	}
	if math.Abs(s[0].Weight-0.5) > 1e-9 || math.Abs(s[1].Weight-0.5) > 1e-9 {
		t.Errorf("weights = %v,%v, want 0.5,0.5", s[0].Weight, s[1].Weight)
	}
	m.Update(0.06) // past the end
	if got := m.Sample(); len(got) != 1 || got[0].Weight != 1 {
		t.Fatalf("after the fade: %+v, want one full-weight sample", got)
	}
}

// The outgoing clip must stop firing the moment it is switched away from:
// otherwise an attack that was faded out still lands its hit frame.
func TestFadeDropsOutgoingEvents(t *testing.T) {
	set := NewSet()
	attack := Clip{Name: "attack", Frames: []image.Rectangle{{}, {}, {}}, FPS: 10}
	attack.At(2, "hit")
	set.Add(attack)
	set.Add(Clip{Name: "idle", Frames: []image.Rectangle{{}}, FPS: 4, Loop: true})

	m := NewMixer(set)
	m.Play("attack")
	m.Fade("idle", 0.5)
	var fired []string
	for i := 0; i < 60; i++ { // one second: the attack would have hit at 0.2s
		fired = append(fired, names(m.Update(1.0/60))...)
	}
	for _, n := range fired {
		if n == "hit" {
			t.Fatal("a faded-out attack still fired its hit frame")
		}
	}
}

func TestFadeWithZeroDurationIsAHardSwitch(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "run": 4}, true))
	m.Play("idle")
	m.Fade("run", 0)
	if m.Fading() {
		t.Error("a zero-length fade is still fading")
	}
	if got := m.Sample(); len(got) != 1 || got[0].Clip != "run" {
		t.Fatalf("samples = %+v, want just run", got)
	}
}

func TestBlend1DPicksTheBandContainingTheParameter(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "walk": 2, "run": 2}, true))
	bands := []Band{{Clip: "run", UpTo: math.Inf(1)}, {Clip: "idle", UpTo: 5}, {Clip: "walk", UpTo: 60}}
	cases := []struct {
		param float64
		want  string
	}{{0, "idle"}, {5, "idle"}, {5.1, "walk"}, {60, "walk"}, {61, "run"}, {1e6, "run"}}
	for _, c := range cases {
		m.Blend1D(c.param, bands)
		if m.Clip() != c.want {
			t.Errorf("Blend1D(%v) = %q, want %q", c.param, m.Clip(), c.want)
		}
	}
}

// Staying inside one band must not restart the clip: a per-frame Blend1D call is
// the natural way to write this, and restarting would freeze the animation on
// frame zero.
func TestBlend1DDoesNotRestartInsideTheSameBand(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "run": 4}, true))
	bands := []Band{{Clip: "idle", UpTo: 5}, {Clip: "run", UpTo: math.Inf(1)}}
	m.Blend1D(0, bands)
	m.Update(0.15) // frame 1 of idle at 10fps
	before := m.Index()
	if m.Blend1D(1, bands) {
		t.Error("Blend1D reported a change inside one band")
	}
	if m.Index() != before {
		t.Errorf("frame = %d, want %d (unchanged)", m.Index(), before)
	}
}

func TestLayerIsDrawnAfterTheBaseWithItsWeight(t *testing.T) {
	m := NewMixer(sheet(map[string]int{"idle": 2, "blink": 1}, true))
	m.Play("idle")
	m.Layer("blink", 0.25)
	s := m.Sample()
	if len(s) != 2 {
		t.Fatalf("samples = %+v, want base + layer", s)
	}
	if s[1].Track != TrackLayer || s[1].Clip != "blink" {
		t.Errorf("second sample = %+v, want the layer", s[1])
	}
	if s[1].Weight != 0.25 {
		t.Errorf("layer weight = %v, want 0.25", s[1].Weight)
	}
	m.Layer("", 0)
	if got := m.Sample(); len(got) != 1 {
		t.Errorf("layer not removed: %+v", got)
	}
}

// Two tracks firing the same name on the same frame is one footstep, not two.
func TestLayerEventsAreTaggedAndDeduplicated(t *testing.T) {
	set := NewSet()
	body := Clip{Name: "run", Frames: []image.Rectangle{{}, {}}, FPS: 10, Loop: true}
	body.At(1, "step")
	set.Add(body)
	over := Clip{Name: "wave", Frames: []image.Rectangle{{}, {}}, FPS: 10, Loop: true}
	over.At(1, "step").At(1, "peak")
	set.Add(over)

	m := NewMixer(set)
	m.Play("run")
	m.Layer("wave", 1)
	got := m.Update(0.1) // 0 -> 1 crosses both events
	var steps, peaks int
	for _, e := range got {
		switch e.Name {
		case "step":
			steps++
			if e.Track != string(TrackBase) {
				t.Errorf("step came from track %q, want base", e.Track)
			}
		case "peak":
			peaks++
			if e.Track != string(TrackLayer) {
				t.Errorf("peak came from track %q, want layer", e.Track)
			}
		}
	}
	if steps != 1 {
		t.Errorf("step fired %d times, want once", steps)
	}
	if peaks != 1 {
		t.Errorf("peak fired %d times, want once", peaks)
	}
}

// A slow frame and a fast one must produce the same event sequence: this is the
// property a replay or a headless recording depends on.
func TestEventTimelineIsFramerateIndependent(t *testing.T) {
	set := NewSet()
	c := Clip{Name: "attack", Frames: []image.Rectangle{{}, {}, {}, {}}, FPS: 30}
	c.At(1, "swing").At(3, "hit")
	set.Add(c)

	run := func(dt float64, frames int) []string {
		m := NewMixer(set)
		m.Play("attack")
		var out []string
		for i := 0; i < frames; i++ {
			out = append(out, names(m.Update(dt))...)
		}
		return out
	}
	fast := run(1.0/60, 120) // two seconds at 60 fps
	slow := run(1.0/30, 60)  // two seconds at 30 fps
	if strings.Join(fast, ",") != strings.Join(slow, ",") {
		t.Fatalf("60fps fired %v, 30fps fired %v", fast, slow)
	}
	// Sanity: both events happened, in order, and nothing after the clip ended.
	if strings.Join(fast, ",") != "swing,hit" {
		t.Fatalf("fired %v, want swing,hit", fast)
	}
}

func TestValidateReportsUnreachableAndDuplicateEvents(t *testing.T) {
	set := NewSet()
	bad := Clip{Name: "attack", Frames: []image.Rectangle{{}, {}}}
	bad.Events = []Event{{Frame: 9, Name: "hit"}, {Frame: 0, Name: ""}}
	set.Add(bad)

	dup := Clip{Name: "run", Frames: []image.Rectangle{{}, {}}}
	dup.Events = []Event{{Frame: 1, Name: "step"}, {Frame: 1, Name: "step"}}
	set.Add(dup)

	err := set.Validate()
	if err == nil {
		t.Fatal("Validate accepted a broken set")
	}
	msg := err.Error()
	for _, want := range []string{"outside its 2 frames", "empty name", "twice on frame 1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q", msg, want)
		}
	}
}

func TestValidateAcceptsAWellFormedSet(t *testing.T) {
	set := NewSet()
	c := Clip{Name: "run", Frames: []image.Rectangle{{}, {}, {}}, FPS: 10, Loop: true}
	c.At(1, "step").AtArg(2, "spawn", "arrow")
	set.Add(c)
	if err := set.Validate(); err != nil {
		t.Fatalf("Validate rejected a good set: %v", err)
	}
}
