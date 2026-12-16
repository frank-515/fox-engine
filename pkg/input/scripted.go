package input

// Scripted is a Source a harness drives: no keyboard, no gamepad, just keys a
// test presses.
//
// It belongs in the package rather than in each demo because headless runs are a
// first-class way to use the engine. Injecting at the Source, and not at the
// action level, is the point: a scripted press goes through the same edge
// detection a player's does, so JustPressed on the first frame and Held on the
// next are the real thing and not a shortcut that only tests the shortcut.

import (
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// Scripted is safe for concurrent use: a host may press from one goroutine while
// the loop samples from another.
type Scripted struct {
	mu   sync.Mutex
	keys map[ebiten.Key]bool
}

// NewScripted returns a source with nothing pressed.
func NewScripted() *Scripted { return &Scripted{keys: map[ebiten.Key]bool{}} }

// Set presses or releases one key.
func (s *Scripted) Set(k ebiten.Key, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys == nil {
		s.keys = map[ebiten.Key]bool{}
	}
	if down {
		s.keys[k] = true
		return
	}
	delete(s.keys, k)
}

// Clear releases everything, for a reset that must not leave a key stuck down.
func (s *Scripted) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = map[ebiten.Key]bool{}
}

// Down reports whether a key is currently pressed, for a harness that wants to
// assert its own script.
func (s *Scripted) Down(k ebiten.Key) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys[k]
}

// KeyPressed implements Source.
func (s *Scripted) KeyPressed(k ebiten.Key) bool { return s.Down(k) }

// ButtonPressed implements Source. A scripted source has no gamepad: a test that
// needs one presses the key the button is bound to.
func (s *Scripted) ButtonPressed(ebiten.GamepadID, ebiten.GamepadButton) bool { return false }

// Axis implements Source.
func (s *Scripted) Axis(ebiten.GamepadID, int) float64 { return 0 }

// Gamepads implements Source.
func (s *Scripted) Gamepads() []ebiten.GamepadID { return nil }
