package input

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// fakeSource is a device state a test can drive directly.
type fakeSource struct {
	keys    map[ebiten.Key]bool
	buttons map[ebiten.GamepadButton]bool
	axes    map[int]float64
	pads    []ebiten.GamepadID
}

func newFake() *fakeSource {
	return &fakeSource{
		keys:    map[ebiten.Key]bool{},
		buttons: map[ebiten.GamepadButton]bool{},
		axes:    map[int]float64{},
	}
}

func (f *fakeSource) KeyPressed(k ebiten.Key) bool { return f.keys[k] }

func (f *fakeSource) ButtonPressed(_ ebiten.GamepadID, b ebiten.GamepadButton) bool {
	return f.buttons[b]
}

func (f *fakeSource) Axis(_ ebiten.GamepadID, axis int) float64 { return f.axes[axis] }

func (f *fakeSource) Gamepads() []ebiten.GamepadID { return f.pads }

func standardMap(f *fakeSource) *Map {
	m := NewWithSource(f)
	m.Bind("move.left", ebiten.KeyA, ebiten.KeyLeft)
	m.Bind("move.right", ebiten.KeyD, ebiten.KeyRight)
	m.Bind("move.up", ebiten.KeyW, ebiten.KeyUp)
	m.Bind("move.down", ebiten.KeyS, ebiten.KeyDown)
	m.BindButtons("dash", ebiten.GamepadButton0)
	return m
}

func TestPressedAndJustPressed(t *testing.T) {
	f := newFake()
	m := standardMap(f)

	f.keys[ebiten.KeyD] = true
	m.Update()
	if !m.Pressed("move.right") || !m.JustPressed("move.right") {
		t.Fatal("first frame should be a fresh press")
	}

	m.Update()
	if !m.Pressed("move.right") || m.JustPressed("move.right") {
		t.Fatal("second frame is held, not fresh")
	}

	f.keys[ebiten.KeyD] = false
	m.Update()
	if m.Pressed("move.right") || !m.JustReleased("move.right") {
		t.Fatal("release was not reported")
	}
}

func TestAliasesShareAnAction(t *testing.T) {
	f := newFake()
	m := standardMap(f)

	f.keys[ebiten.KeyLeft] = true
	m.Update()
	if !m.Pressed("move.left") {
		t.Fatal("arrow alias did not fire")
	}
}

func TestAxisAndVector(t *testing.T) {
	f := newFake()
	m := standardMap(f)

	f.keys[ebiten.KeyD] = true
	f.keys[ebiten.KeyW] = true
	m.Update()

	if got := m.Axis("move.left", "move.right"); got != 1 {
		t.Fatalf("x axis = %v", got)
	}
	if got := m.Vector("move.up", "move.down", "move.left", "move.right"); got != core.V(1, -1) {
		t.Fatalf("vector = %v", got)
	}
}

func TestStickOverridesAndRespectsDeadZone(t *testing.T) {
	f := newFake()
	m := standardMap(f)

	f.axes[0] = 0.1 // inside the dead zone
	m.Update()
	if got := m.Vector("move.up", "move.down", "move.left", "move.right"); got != core.V(0, 0) {
		t.Fatalf("dead zone leaked: %v", got)
	}

	f.axes[0] = 0.9
	f.axes[1] = -0.5 // pushing up
	m.Update()
	got := m.Vector("move.up", "move.down", "move.left", "move.right")
	if got.X != 0.9 || got.Y != 0.5 {
		t.Fatalf("stick vector = %v, want (0.9, 0.5)", got)
	}
}

func TestDeviceFollowsLastInput(t *testing.T) {
	f := newFake()
	m := standardMap(f)

	f.keys[ebiten.KeyA] = true
	m.Update()
	if m.Device() != Keyboard {
		t.Fatalf("device = %v", m.Device())
	}

	f.keys[ebiten.KeyA] = false
	f.buttons[ebiten.GamepadButton0] = true
	m.Update()
	if m.Device() != Gamepad {
		t.Fatalf("device = %v after pad press", m.Device())
	}
	if !m.Pressed("dash") {
		t.Fatal("pad button did not fire its action")
	}

	f.buttons[ebiten.GamepadButton0] = false
	f.keys[ebiten.KeyW] = true
	m.Update()
	if m.Device() != Keyboard {
		t.Fatalf("device did not switch back: %v", m.Device())
	}
}

func TestUnknownActionIsNeverPressed(t *testing.T) {
	m := standardMap(newFake())
	m.Update()
	if m.Pressed("nope") || m.JustPressed("nope") {
		t.Fatal("unbound action reported as pressed")
	}
}
