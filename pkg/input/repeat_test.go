package input

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Holding a repeat-armed action must produce one edge on press, then one fire
// per rate after delay — and nothing more once released.
func TestRepeatFiresWhileHeld(t *testing.T) {
	f := newFake()
	m := NewWithSource(f)
	m.Bind("move.left", ebiten.KeyA)
	m.SetRepeat("move.left", 0.25, 0.10)
	const dt = 1.0 / 60.0

	f.keys[ebiten.KeyA] = true
	m.UpdateAfter(dt)
	if !m.JustPressed("move.left") {
		t.Fatal("the press frame itself must fire")
	}
	m.UpdateAfter(dt)
	if m.JustPressed("move.left") {
		t.Fatal("fired again before the repeat delay elapsed")
	}

	// 0.15s after the press (9 more frames) the clock is at 0.25 with the first
	// step included, so run frames until we see the first repeat.
	fires := 0
	frames := 0
	for frames < 40 { // ~0.67s of holding
		m.UpdateAfter(dt)
		frames++
		if m.JustPressed("move.left") {
			fires++
		}
	}
	// After the first fire at ~0.25s, a fire every 0.10s for the remaining ~0.42s
	// is 4 more: four or five depending on float rounding at the boundaries.
	if fires < 3 || fires > 6 {
		t.Fatalf("repeat fired %d times in 0.67s of holding (delay 0.25, rate 0.10)", fires)
	}

	f.keys[ebiten.KeyA] = false
	m.UpdateAfter(dt)
	if m.Pressed("move.left") || m.JustPressed("move.left") {
		t.Fatal("released action still fired")
	}
	for i := 0; i < 30; i++ {
		m.UpdateAfter(dt)
		if m.JustPressed("move.left") {
			t.Fatal("released action kept repeating")
		}
	}
}

// An action without SetRepeat keeps the plain edge semantics no matter how
// long it is held.
func TestNoRepeatByDefault(t *testing.T) {
	f := newFake()
	m := NewWithSource(f)
	m.Bind("dash", ebiten.KeyA)
	f.keys[ebiten.KeyA] = true
	for i := 0; i < 120; i++ {
		m.UpdateAfter(1.0 / 60.0)
		if i == 0 && !m.JustPressed("dash") {
			t.Fatal("first frame did not fire")
		}
		if i > 0 && m.JustPressed("dash") {
			t.Fatalf("non-repeat action fired again on frame %d", i)
		}
	}
}

// SetRepeat with a non-positive delay or rate arms nothing.
func TestRepeatNeedsPositiveNumbers(t *testing.T) {
	f := newFake()
	m := NewWithSource(f)
	m.Bind("move.left", ebiten.KeyA)
	m.SetRepeat("move.left", 0, 0.1)
	f.keys[ebiten.KeyA] = true
	m.UpdateAfter(1.0 / 60.0)
	for i := 0; i < 60; i++ {
		m.UpdateAfter(1.0 / 60.0)
		if m.JustPressed("move.left") {
			t.Fatalf("repeat armed with delay 0 fired on frame %d", i)
		}
	}
}

// Reset clears edges and the repeat clock: a key still down is a fresh press
// on the next Update, not a held one.
func TestResetDropsHeldState(t *testing.T) {
	f := newFake()
	m := NewWithSource(f)
	m.Bind("move.left", ebiten.KeyA)
	m.SetRepeat("move.left", 0.10, 0.05)
	f.keys[ebiten.KeyA] = true
	m.UpdateAfter(1.0 / 60.0)
	m.UpdateAfter(1.0 / 60.0)
	m.Reset()
	if m.Pressed("move.left") || m.JustPressed("move.left") {
		t.Fatal("Reset left an action pressed")
	}
	m.UpdateAfter(1.0 / 60.0)
	if !m.Pressed("move.left") || !m.JustPressed("move.left") {
		t.Fatal("after Reset a still-held key should read as a fresh press")
	}
}
