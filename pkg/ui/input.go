package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// ReadInput gathers one frame of intent from the real mouse, keyboard and pad.
//
// This is the only file in the package that touches Ebiten's input state, and it
// is the seam that makes the rest testable: a window calls this once per frame,
// a headless host builds the same struct from a request line, and a test writes
// the struct by hand. Passing the pointer in (already in logical pixels) keeps
// the scaling decision with the engine's screen, where it belongs.
//
// The second job here is translation, and it is why a pad player can finish every
// screen a keyboard player can: the d-pad arrives as arrow keys, A as Enter, B as
// Escape, the shoulders as Tab. The scene never learns that a pad exists, and a
// scene test never needs one.
//
// The analog stick is deliberately not wired to navigation. Ebiten reports a live
// axis, not an edge, so a held stick would walk one menu row per frame — sixty rows
// a second, unusable. Repeat-with-delay belongs to a caller that has a clock; the
// d-pad is the discrete control the UI is built around.
func ReadInput(mouse image.Point) Input {
	_, wheelY := ebiten.Wheel()
	var typed []rune
	for _, r := range ebiten.AppendInputChars(nil) {
		typed = append(typed, r)
	}
	// Command on a Mac, Control elsewhere: both read as "the accelerator" to a
	// player, so a shortcut does not change with the platform.
	accel := ebiten.IsKeyPressed(ebiten.KeyMeta) || ebiten.IsKeyPressed(ebiten.KeyControl)

	in := Input{
		Mouse:    mouse,
		Down:     ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		Pressed:  inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		Released: inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
		Wheel:    wheelY,

		KeyUp:     firstPressed(ebiten.KeyArrowUp),
		KeyDown:   firstPressed(ebiten.KeyArrowDown),
		KeyLeft:   firstPressed(ebiten.KeyArrowLeft),
		KeyRight:  firstPressed(ebiten.KeyArrowRight),
		Activate:  firstPressed(ebiten.KeyEnter, ebiten.KeySpace),
		Typed:     typed,
		Backspace: firstPressed(ebiten.KeyBackspace),
		Delete:    firstPressed(ebiten.KeyDelete),
		Cancel:    firstPressed(ebiten.KeyEscape),
		Pause:     firstPressed(ebiten.KeyEscape),

		Home: firstPressed(ebiten.KeyHome),
		End:  firstPressed(ebiten.KeyEnd),

		Shift: ebiten.IsKeyPressed(ebiten.KeyShift),
	}
	// WASD is the arrow-key alias, but only while no accelerator is held: Cmd+A
	// is select-all, and letting it double as "left" would scroll the page under
	// the player's selection.
	if !accel {
		in.KeyUp = in.KeyUp || firstPressed(ebiten.KeyW)
		in.KeyDown = in.KeyDown || firstPressed(ebiten.KeyS)
		in.KeyLeft = in.KeyLeft || firstPressed(ebiten.KeyA)
		in.KeyRight = in.KeyRight || firstPressed(ebiten.KeyD)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		in.Tab = 1
		if in.Shift {
			in.Tab = -1
		}
	}
	if accel {
		in.SelectAll = firstPressed(ebiten.KeyA)
		in.Copy = firstPressed(ebiten.KeyC)
		in.Cut = firstPressed(ebiten.KeyX)
		in.Paste = firstPressed(ebiten.KeyV)
	}
	readPad(&in)
	return in
}

// readPad folds every connected pad into the same intent. First match wins.
func readPad(in *Input) {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		btn := func(b ebiten.StandardGamepadButton) bool {
			return inpututil.IsStandardGamepadButtonJustPressed(id, b)
		}
		in.KeyUp = in.KeyUp || btn(ebiten.StandardGamepadButtonLeftTop)
		in.KeyDown = in.KeyDown || btn(ebiten.StandardGamepadButtonLeftBottom)
		in.KeyLeft = in.KeyLeft || btn(ebiten.StandardGamepadButtonLeftLeft)
		in.KeyRight = in.KeyRight || btn(ebiten.StandardGamepadButtonLeftRight)

		// A confirms, B backs out. This is the Xbox/Nintendo-swapped-in-one-place
		// decision: Ebiten's "right bottom" is the same physical button as A on an
		// Xbox pad, and the south face button is "yes" everywhere.
		in.Activate = in.Activate || btn(ebiten.StandardGamepadButtonRightBottom)
		in.Pause = in.Pause || btn(ebiten.StandardGamepadButtonCenterRight)
		in.Cancel = in.Cancel || btn(ebiten.StandardGamepadButtonRightRight)

		if btn(ebiten.StandardGamepadButtonRightTop) {
			in.Tab = 1
		}
		if btn(ebiten.StandardGamepadButtonRightLeft) {
			in.Tab = -1
		}
	}
}

// firstPressed is "just pressed" over a short list, so a binding costs one line.
func firstPressed(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if inpututil.IsKeyJustPressed(k) {
			return true
		}
	}
	return false
}
