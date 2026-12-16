// Package anim plays frame sequences out of a sprite sheet.
//
// A sheet gives rectangles; a game needs "walk", "idle", "hit" as clips, one of
// which is playing, at a speed that can change (a slow-motion hit, a rage buff).
// That is the whole scope: no blending, no curves, no timeline. Everything here
// is pure data, so a test can assert a frame number without a window.
package anim

import "image"

// Clip is one named sequence of frames.
type Clip struct {
	Name   string
	Frames []image.Rectangle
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

// Update advances the clock by dt seconds, scaled by Speed.
func (s *State) Update(dt float64) {
	if s.clip == nil || len(s.clip.Frames) == 0 || s.done {
		return
	}
	s.t += dt * s.speed
	frames := float64(len(s.clip.Frames))
	switch {
	case s.clip.Loop:
		// Keep t bounded: a menu left open for an hour must not lose precision.
		if span := frames / s.clip.fps(); span > 0 {
			for s.t >= span {
				s.t -= span
			}
		}
	default:
		if s.t >= s.clip.Duration() {
			s.t = s.clip.Duration()
			s.done = true
		}
	}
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
