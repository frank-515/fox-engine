// Package input turns devices into actions.
//
// Game code asks for "move.left", not for a key code. Which device produced the
// action is the package's problem: the map remembers the last device that was
// actually touched, so a keyboard press and a stick push both just work, and
// on-screen hints can follow the active device.
package input

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Device is the last device that produced input.
type Device int

const (
	Keyboard Device = iota
	Gamepad
)

// String makes the device readable in overlays and logs.
func (d Device) String() string {
	if d == Gamepad {
		return "gamepad"
	}
	return "keyboard"
}

// Action is a named intent, e.g. "move.left" or "dash".
type Action string

type binding struct {
	keys    []ebiten.Key
	buttons []ebiten.GamepadButton
	// repeatDelay and repeatRate arm hold-to-repeat when both are positive:
	// JustPressed fires again that long after the press, then at that cadence.
	repeatDelay float64
	repeatRate  float64
}

func (b *binding) repeats() bool { return b.repeatDelay > 0 && b.repeatRate > 0 }

// Source is where raw device state comes from. Production uses Ebiten; tests
// inject a fake so input logic can be tested without a window.
type Source interface {
	KeyPressed(k ebiten.Key) bool
	ButtonPressed(id ebiten.GamepadID, b ebiten.GamepadButton) bool
	Axis(id ebiten.GamepadID, axis int) float64
	Gamepads() []ebiten.GamepadID
}

// Map holds the bindings and this frame's state.
type Map struct {
	source        Source
	bindings      map[Action]*binding
	pressed       map[Action]bool
	previous      map[Action]bool
	fired         map[Action]bool    // held actions that repeated this frame
	held          map[Action]float64 // seconds the action has been held (repeat clock)
	device        Device
	gamepad       ebiten.GamepadID
	deadZone      float64
	stickActivity bool
}

// DeadZone is how far the left stick must move before it counts. 0.2 keeps
// drift from a worn pad from walking the player away.
const DeadZone = 0.2

// New returns an empty map reading from real devices.
func New() *Map {
	return NewWithSource(ebitenSource{})
}

// NewWithSource returns a map reading from src. Use it in tests.
func NewWithSource(src Source) *Map {
	return &Map{
		source:   src,
		bindings: make(map[Action]*binding),
		pressed:  make(map[Action]bool),
		previous: make(map[Action]bool),
		fired:    make(map[Action]bool),
		held:     make(map[Action]float64),
		device:   Keyboard,
		deadZone: DeadZone,
	}
}

// Bind maps an action to keys. Calling it again adds to the same action.
func (m *Map) Bind(a Action, keys ...ebiten.Key) {
	b := m.binding(a)
	b.keys = append(b.keys, keys...)
}

// BindButtons adds gamepad buttons to an action.
func (m *Map) BindButtons(a Action, buttons ...ebiten.GamepadButton) {
	b := m.binding(a)
	b.buttons = append(b.buttons, buttons...)
}

func (m *Map) binding(a Action) *binding {
	if b, ok := m.bindings[a]; ok {
		return b
	}
	b := &binding{}
	m.bindings[a] = b
	return b
}

// SetRepeat arms hold-to-repeat on an action: JustPressed reports the action
// again after delay seconds of holding, then every rate seconds until it is
// released. Movement pads and menus use it so a held direction walks instead
// of taking one step. A non-positive delay or rate turns repeat off.
func (m *Map) SetRepeat(a Action, delay, rate float64) {
	b := m.binding(a)
	b.repeatDelay, b.repeatRate = delay, rate
}

// Update samples the devices and recomputes the action state. Call it once per
// frame before the systems that read actions. It assumes the engine's fixed
// 60 Hz step; a world with its own delta should call UpdateAfter instead.
func (m *Map) Update() { m.UpdateAfter(1.0 / 60.0) }

// UpdateAfter is Update with the frame's delta in seconds, which is what the
// repeat clock counts.
func (m *Map) UpdateAfter(dt float64) {
	if dt < 0 {
		dt = 0
	}
	for a := range m.bindings {
		m.previous[a] = m.pressed[a]
	}

	for a, b := range m.bindings {
		down := false
		for _, k := range b.keys {
			if m.source.KeyPressed(k) {
				down = true
				break
			}
		}
		if !down {
			for _, btn := range b.buttons {
				if m.source.ButtonPressed(m.gamepad, btn) {
					down = true
					break
				}
			}
		}
		m.pressed[a] = down
		m.fired[a] = false
		switch {
		case !b.repeats():
			m.held[a] = 0
		case !down:
			m.held[a] = 0
		case !m.previous[a]:
			// First frame of a press: JustPressed reports the edge itself, and
			// the repeat clock starts from zero.
			m.held[a] = 0
		default:
			m.held[a] += dt
			if m.held[a] >= b.repeatDelay {
				m.held[a] -= b.repeatRate
				m.fired[a] = true
			}
		}
	}

	// The active device follows whoever was touched last. Heat-of-the-moment
	// switching mid-fight is normal, so this must not be sticky the other way.
	if m.anyKeyDown() {
		m.device = Keyboard
	} else if m.padTouched() {
		m.device = Gamepad
	}
}

func (m *Map) anyKeyDown() bool {
	for a, b := range m.bindings {
		for _, k := range b.keys {
			if m.source.KeyPressed(k) {
				_ = a
				return true
			}
		}
	}
	return false
}

// padTouched reports whether any bound button is down or the left stick is
// outside the dead zone.
func (m *Map) padTouched() bool {
	for _, b := range m.bindings {
		for _, btn := range b.buttons {
			if m.source.ButtonPressed(m.gamepad, btn) {
				return true
			}
		}
	}
	return m.stickActivity
}

// Pressed reports whether the action is held this frame.
func (m *Map) Pressed(a Action) bool { return m.pressed[a] }

// JustPressed reports the frame an action went down — or, for an action armed
// with SetRepeat, each frame its repeat fires while it stays held.
func (m *Map) JustPressed(a Action) bool {
	return (m.pressed[a] && !m.previous[a]) || m.fired[a]
}

// JustReleased reports the frame an action came up.
func (m *Map) JustReleased(a Action) bool { return !m.pressed[a] && m.previous[a] }

// Reset drops every edge, repeat clock and held state, for a scene restart
// that must not replay a key still down from the old scene. Bindings and the
// active device stay as they were.
func (m *Map) Reset() {
	for a := range m.bindings {
		m.pressed[a] = false
		m.previous[a] = false
		m.fired[a] = false
		m.held[a] = 0
	}
	m.stickActivity = false
}

// Device returns the device that produced the most recent input.
func (m *Map) Device() Device { return m.device }

// Axis returns -1..1 for a pair of actions, taking the analog stick when it is
// the active device. Pair it with Vector for movement.
func (m *Map) Axis(negative, positive Action) float64 {
	v := 0.0
	if m.Pressed(negative) {
		v -= 1
	}
	if m.Pressed(positive) {
		v += 1
	}
	return v
}

// Vector returns a movement vector built from four actions, with the stick
// taking precedence when it is pushed. The result is not normalised: a diagonal
// keyboard press is (1,1), which the caller scales if it wants constant speed.
func (m *Map) Vector(up, down, left, right Action) core.Vec2 {
	v := core.V(m.Axis(left, right), m.Axis(up, down))

	if x, y := m.stick(); x != 0 || y != 0 {
		v = core.V(x, y)
	}
	return v
}

// stick reads the left stick of the active pad, Y flipped so up is negative.
func (m *Map) stick() (x, y float64) {
	x = m.source.Axis(m.gamepad, 0)
	y = -m.source.Axis(m.gamepad, 1)
	if abs(x) < m.deadZone {
		x = 0
	}
	if abs(y) < m.deadZone {
		y = 0
	}
	m.stickActivity = x != 0 || y != 0
	return x, y
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// ebitenSource is the real device state.
type ebitenSource struct{}

func (ebitenSource) KeyPressed(k ebiten.Key) bool { return ebiten.IsKeyPressed(k) }

func (ebitenSource) ButtonPressed(id ebiten.GamepadID, b ebiten.GamepadButton) bool {
	return ebiten.IsGamepadButtonPressed(id, b)
}

func (ebitenSource) Axis(id ebiten.GamepadID, axis int) float64 {
	return ebiten.GamepadAxisValue(id, axis)
}

func (ebitenSource) Gamepads() []ebiten.GamepadID { return ebiten.AppendGamepadIDs(nil) }
