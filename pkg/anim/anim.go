// Package anim plays frame sequences out of a sprite sheet.
//
// A sheet gives rectangles; a game needs "walk", "idle", "hit" as clips, one of
// which is playing, at a speed that can change (a slow-motion hit, a rage buff).
// That is the whole scope: no blending, no curves, no timeline. Everything here
// is pure data, so a test can assert a frame number without a window.
package anim

import (
	"fmt"
	"image"
	"sort"
	"strings"
)

// Event is a name attached to one frame of a clip: "hit" on the third frame of
// an attack, "step" on the second frame of a run cycle, "spawn" on the frame a
// projectile leaves the hand.
//
// The alternative — a game polling "which frame is it on this tick?" — puts the
// same if-else in every entity and fires twice whenever a frame lasts two ticks,
// or not at all when a tick skips it. The clip knows when its frames begin.
type Event struct {
	Frame int
	Name  string
	// Arg is the event's payload: "left" for a footstep, "arrow" for a spawn,
	// "3" for a damage number. One string is enough for the cases that actually
	// occur, and unlike map[string]any it cannot push a type error to the frame
	// the event fires on.
	Arg string
	// Track names the mixer track that produced this event. Empty for a bare
	// State. When a base and a layer track fire the same name on the same frame
	// the mixer reports one event, and this says which track owns it.
	Track string
}

// Clip is one named sequence of frames.
type Clip struct {
	Name   string
	Frames []image.Rectangle
	// Events fire when the playhead enters their frame. Several events may share
	// a frame; they fire in the order they were declared.
	Events []Event
	// FPS is the playback rate. Zero means 12, which is the speed pixel art is
	// usually drawn at.
	FPS float64
	// Loop restarts at the end. A non-looping clip holds its last frame and
	// reports Done, which is what a death or a one-shot attack wants.
	Loop bool
}

// FrameCount is len(Frames), or zero for an empty clip.
func (c *Clip) FrameCount() int { return len(c.Frames) }

// Duration is the clip length in seconds.
func (c *Clip) Duration() float64 {
	if len(c.Frames) == 0 {
		return 0
	}
	return float64(len(c.Frames)) / c.fps()
}

func (c *Clip) fps() float64 {
	if c.FPS <= 0 {
		return 12
	}
	return c.FPS
}

// At attaches an event to a frame and returns the clip, so a clip can be built in
// one expression. A frame outside the clip is ignored: an event nobody can reach
// is a typo, and a silent one is worse than none.
func (c *Clip) At(frame int, name string) *Clip {
	if frame < 0 || frame >= len(c.Frames) || name == "" {
		return c
	}
	c.Events = append(c.Events, Event{Frame: frame, Name: name})
	return c
}

// AtArg is At with a payload, for events whose meaning depends on more than
// their name ("spawn" what, "step" which foot).
func (c *Clip) AtArg(frame int, name, arg string) *Clip {
	if frame < 0 || frame >= len(c.Frames) || name == "" {
		return c
	}
	c.Events = append(c.Events, Event{Frame: frame, Name: name, Arg: arg})
	return c
}

// eventsBetween returns the names of events on the frames (from, to], in order.
// Frame 0 is not special: it fires when the playhead wraps or when a frame is
// skipped backwards, which is what "entered" means.
func (c *Clip) eventsBetween(from, to int) []Event {
	if len(c.Events) == 0 || to <= from {
		return nil
	}
	var out []Event
	for _, e := range c.Events {
		if e.Frame > from && e.Frame <= to {
			out = append(out, e)
		}
	}
	return out
}

// Set is a bag of clips, normally one per sheet.
type Set struct {
	clips map[string]*Clip
	order []string
}

// NewSet returns an empty set.
func NewSet() *Set { return &Set{clips: map[string]*Clip{}} }

// Add registers a clip under its name, replacing an existing one. The order
// clips were added in is kept so a debug panel can list them predictably.
func (s *Set) Add(c Clip) {
	if s.clips == nil {
		s.clips = map[string]*Clip{}
	}
	if _, ok := s.clips[c.Name]; !ok {
		s.order = append(s.order, c.Name)
	}
	cp := c
	s.clips[c.Name] = &cp
}

// Get looks a clip up.
func (s *Set) Get(name string) (*Clip, bool) {
	c, ok := s.clips[name]
	return c, ok
}

// Names lists the clips in insertion order.
func (s *Set) Names() []string { return append([]string(nil), s.order...) }

// Len is the number of clips.
func (s *Set) Len() int { return len(s.clips) }

// State is one playing clip. A game keeps one per animated entity.
type State struct {
	set   *Set
	name  string
	clip  *Clip
	t     float64
	speed float64
	done  bool
}

// NewState returns a state bound to a set, with nothing playing.
func NewState(set *Set) *State { return &State{set: set, speed: 1} }

// Play switches to a clip and restarts it. Playing the clip that is already
// playing is a no-op, so a per-frame "Play(walk)" call does not reset the
// animation to frame zero every frame — the single most common animation bug.
func (s *State) Play(name string) bool {
	if s.name == name && s.clip != nil {
		return false
	}
	c, ok := s.set.Get(name)
	if !ok {
		return false
	}
	s.name, s.clip, s.t, s.done = name, c, 0, false
	return true
}

// Replay restarts the current clip from frame zero.
func (s *State) Replay() {
	s.t, s.done = 0, false
}

// Update advances the clock by dt seconds, scaled by Speed, and returns the names
// of any event frames the playhead entered this call.
//
// The return value is safe to ignore: callers that do not care about events call
// Update and move on. A frame far longer than a frame duration still fires each
// crossed event once, in order, and a non-looping clip fires its last frame's
// events exactly once.
func (s *State) Update(dt float64) []Event {
	if s.clip == nil || len(s.clip.Frames) == 0 || s.done {
		return nil
	}
	before := s.Index()
	s.t += dt * s.speed
	last := len(s.clip.Frames) - 1
	var out []Event
	switch {
	case s.clip.Loop:
		// Keep t bounded: a menu left open for an hour must not lose precision.
		if span := float64(len(s.clip.Frames)) / s.clip.fps(); span > 0 {
			for s.t >= span {
				s.t -= span
				out = append(out, s.clip.eventsBetween(before, last)...)
				before = 0
			}
		}
	default:
		if s.t >= s.clip.Duration() {
			s.t = s.clip.Duration()
			s.done = true
		}
	}
	out = append(out, s.clip.eventsBetween(before, s.Index())...)
	return out
}

// Index is the frame number currently showing.
func (s *State) Index() int {
	if s.clip == nil || len(s.clip.Frames) == 0 {
		return 0
	}
	i := int(s.t * s.clip.fps())
	if i >= len(s.clip.Frames) {
		if s.clip.Loop {
			i %= len(s.clip.Frames)
		} else {
			i = len(s.clip.Frames) - 1
		}
	}
	if i < 0 {
		i = 0
	}
	return i
}

// Frame is the source rectangle to draw, or the zero rectangle when nothing is
// playing.
func (s *State) Frame() image.Rectangle {
	if s.clip == nil || len(s.clip.Frames) == 0 {
		return image.Rectangle{}
	}
	return s.clip.Frames[s.Index()]
}

// Clip is the name of the playing clip.
func (s *State) Clip() string { return s.name }

// Done reports that a non-looping clip has reached its last frame.
func (s *State) Done() bool { return s.done }

// Time is the position inside the current clip, in seconds.
func (s *State) Time() float64 { return s.t }

// SetSpeed scales playback: 2 is double speed, 0.25 makes a hit feel slow.
func (s *State) SetSpeed(v float64) {
	if v < 0 {
		v = 0
	}
	s.speed = v
}

// Speed is the current playback rate.
func (s *State) Speed() float64 { return s.speed }

// Validate checks the errors a hand-written clip set makes, and reports every
// one of them instead of the first.
//
// An event on frame 9 of a 4-frame clip is unreachable: the clip plays and the
// "hit" never happens, with no error anywhere. That is a two-hour debugging
// session at 2am, so it belongs here, at load time.
func (s *Set) Validate() error {
	var errs []string
	if s == nil {
		return fmt.Errorf("anim: nil set")
	}
	for _, name := range s.order {
		c := s.clips[name]
		if name == "" {
			errs = append(errs, "clip with an empty name")
		}
		if len(c.Frames) == 0 {
			errs = append(errs, fmt.Sprintf("clip %q has no frames", name))
		}
		seen := map[int]map[string]bool{}
		for _, e := range c.Events {
			if e.Name == "" {
				errs = append(errs, fmt.Sprintf("clip %q has an event with an empty name on frame %d", name, e.Frame))
			}
			if e.Frame < 0 || e.Frame >= len(c.Frames) {
				errs = append(errs, fmt.Sprintf("clip %q has event %q on frame %d, outside its %d frames",
					name, e.Name, e.Frame, len(c.Frames)))
				continue
			}
			if seen[e.Frame] == nil {
				seen[e.Frame] = map[string]bool{}
			}
			key := e.Name + "\x00" + e.Arg
			if seen[e.Frame][key] {
				errs = append(errs, fmt.Sprintf("clip %q fires %q twice on frame %d", name, e.Name, e.Frame))
			}
			seen[e.Frame][key] = true
		}
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return fmt.Errorf("anim: %s", strings.Join(errs, "; "))
	}
	return nil
}
