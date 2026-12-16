package anim

// Mixing: more than one clip wanting to be on screen at once.
//
// A single State answers "which frame of which clip", which is all a crate or a
// coin needs. A player needs three more things, and each of them was a bug
// before it was a feature:
//
//   - Queue: an attack must finish before the run cycle resumes. Calling
//     Play("run") from the input code every frame after the attack starts is why
//     attack animations "stick" on frame zero.
//   - Fade: idle to run looks better with a short blend — but only when the two
//     silhouettes match. On pixel art a crossfade of two different poses is a
//     ghost, so the duration defaults to zero and the caller has to ask.
//   - Blend1D: pick a clip from a parameter (speed, health) instead of managing
//     the if-else ladder by hand. This does not blend pixels; it selects.
//   - Layer: a second clip drawn on top (upper body, blink, held weapon) with
//     its own clock and its own events.
//
// Everything here is pure logic: no image, no time source. A test steps it with
// 1/60 and asserts the event list.

import (
	"image"
	"sort"
)

// Track names the source of a sample or an event.
type Track string

const (
	// TrackBase is the main clip: locomotion, the thing that owns the body.
	TrackBase Track = "base"
	// TrackLayer is the overlay clip drawn on top of the base.
	TrackLayer Track = "layer"
)

// Band is one row of a 1D blend: "while the parameter is up to UpTo, play Clip".
type Band struct {
	Clip string
	UpTo float64
}

// Sample is one sprite to draw this frame. A mixer returns one for the base, one
// for the outgoing clip during a fade, and one for the layer.
type Sample struct {
	Track  Track
	Clip   string
	Frame  int
	Rect   image.Rectangle
	Weight float64
}

// Mixer plays a base clip with an optional outgoing fade and an optional layer.
//
// Zero value is not usable; call NewMixer.
type Mixer struct {
	set  *Set
	base *State

	// prev is the clip being faded out. While it is non-nil it keeps advancing
	// (so its frame looks alive) but its events are dropped: a clip that has
	// been switched away from must not fire its hit frame afterwards.
	prev    *State
	fadeT   float64
	fadeDur float64

	queue []string

	layer       *State
	layerWeight float64
}

// NewMixer returns a mixer bound to a set, with nothing playing.
func NewMixer(set *Set) *Mixer {
	return &Mixer{set: set, base: NewState(set), layerWeight: 1}
}

// Set returns the clip set, so a caller can build clips after the mixer exists.
func (m *Mixer) Set() *Set { return m.set }

// Play switches the base clip immediately and drops any fade and queue.
func (m *Mixer) Play(name string) bool {
	m.prev, m.fadeT, m.fadeDur = nil, 0, 0
	m.queue = m.queue[:0]
	return m.base.Play(name)
}

// Queue plays name once the current base clip ends. A looping clip never ends,
// so queuing on one is ignored: "after idle, attack" has no meaning.
func (m *Mixer) Queue(name string) {
	if _, ok := m.set.Get(name); !ok {
		return
	}
	m.queue = append(m.queue, name)
}

// Queued lists the clips waiting to play, oldest first.
func (m *Mixer) Queued() []string { return append([]string(nil), m.queue...) }

// Fade crossfades to name over dur seconds. dur <= 0 is a hard switch.
//
// The outgoing clip keeps drawing at weight 1-w and stops producing events the
// moment the fade starts. Use it for idle<->run; for anything else prefer Queue.
func (m *Mixer) Fade(name string, dur float64) bool {
	if dur <= 0 {
		return m.Play(name)
	}
	if _, ok := m.set.Get(name); !ok {
		return false
	}
	if m.base.Clip() == name {
		return false
	}
	m.prev = m.base
	m.base = NewState(m.set)
	m.base.Play(name)
	m.fadeT, m.fadeDur = 0, dur
	m.queue = m.queue[:0]
	return true
}

// Blend1D picks the clip whose band contains param and switches to it.
//
// Bands may be listed in any order; ties (two bands with the same UpTo) are
// resolved by clip name, so the choice does not depend on map iteration or on
// the order the caller happened to append. A param above every band picks the
// highest band.
func (m *Mixer) Blend1D(param float64, bands []Band) bool {
	pick := pickBand(param, bands)
	if pick == "" || pick == m.base.Clip() {
		return false
	}
	return m.Play(pick)
}

func pickBand(param float64, bands []Band) string {
	if len(bands) == 0 {
		return ""
	}
	sorted := append([]Band(nil), bands...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].UpTo != sorted[j].UpTo {
			return sorted[i].UpTo < sorted[j].UpTo
		}
		return sorted[i].Clip < sorted[j].Clip
	})
	for _, b := range sorted {
		if param <= b.UpTo {
			return b.Clip
		}
	}
	return sorted[len(sorted)-1].Clip
}

// Layer sets the overlay clip and its weight (0..1). An empty name removes it.
// Weight is clamped; zero still advances the clip but draws nothing.
func (m *Mixer) Layer(name string, weight float64) {
	if name == "" {
		m.layer = nil
		return
	}
	if _, ok := m.set.Get(name); !ok {
		return
	}
	if m.layer == nil {
		m.layer = NewState(m.set)
	}
	m.layerWeight = clamp01(weight)
	m.layer.Play(name)
}

// SetLayerWeight changes the overlay weight without restarting its clip.
func (m *Mixer) SetLayerWeight(w float64) { m.layerWeight = clamp01(w) }

// LayerWeight is the current overlay weight.
func (m *Mixer) LayerWeight() float64 { return m.layerWeight }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Update advances every track and returns the events fired this call.
//
// Order is: base events in declaration order, then layer events. A name that
// both tracks fired on the same call is reported once (the base one wins), which
// is what stops a "step" on the walk cycle and a "step" on the overlay from
// producing two dust puffs.
func (m *Mixer) Update(dt float64) []Event {
	if m.fadeDur > 0 && m.prev != nil {
		m.fadeT += dt
		if m.fadeT >= m.fadeDur {
			m.prev, m.fadeT, m.fadeDur = nil, 0, 0
		} else {
			m.prev.Update(dt) // frame advances, events deliberately dropped
		}
	}

	var out []Event
	for _, ev := range m.base.Update(dt) {
		ev.Track = string(TrackBase)
		out = append(out, ev)
	}
	if m.layer != nil {
		for _, ev := range m.layer.Update(dt) {
			if hasName(out, ev.Name) {
				continue
			}
			ev.Track = string(TrackLayer)
			out = append(out, ev)
		}
	}

	if len(m.queue) > 0 && m.base.Done() {
		next := m.queue[0]
		m.queue = m.queue[1:]
		m.Play(next)
	}
	return out
}

func hasName(evs []Event, name string) bool {
	for _, e := range evs {
		if e.Name == name {
			return true
		}
	}
	return false
}

// Sample returns the sprites to draw this frame: the outgoing clip first (so it
// sits under the incoming one), then the base, then the layer.
func (m *Mixer) Sample() []Sample {
	var out []Sample
	w := 1.0
	if m.prev != nil && m.fadeDur > 0 {
		w = clamp01(m.fadeT / m.fadeDur)
		if s := sampleOf(m.prev, TrackBase, 1-w); s != nil {
			out = append(out, *s)
		}
	}
	if s := sampleOf(m.base, TrackBase, w); s != nil {
		out = append(out, *s)
	}
	if m.layer != nil {
		if s := sampleOf(m.layer, TrackLayer, m.layerWeight); s != nil {
			out = append(out, *s)
		}
	}
	return out
}

func sampleOf(st *State, tr Track, weight float64) *Sample {
	r := st.Frame()
	if r.Dx() == 0 && r.Dy() == 0 {
		return nil
	}
	return &Sample{Track: tr, Clip: st.Clip(), Frame: st.Index(), Rect: r, Weight: weight}
}

// Clip is the base clip's name.
func (m *Mixer) Clip() string { return m.base.Clip() }

// Index is the base clip's frame.
func (m *Mixer) Index() int { return m.base.Index() }

// Done reports that the base clip finished (a non-looping clip).
func (m *Mixer) Done() bool { return m.base.Done() }

// Fading reports whether a crossfade is in progress.
func (m *Mixer) Fading() bool { return m.prev != nil && m.fadeDur > 0 }

// SetSpeed scales the base and layer clocks; the outgoing clip keeps its own.
func (m *Mixer) SetSpeed(v float64) {
	m.base.SetSpeed(v)
	if m.layer != nil {
		m.layer.SetSpeed(v)
	}
}
