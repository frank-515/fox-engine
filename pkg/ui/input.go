package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// ReadInput gathers one frame of intent from the real mouse and keyboard.
//
// This is the only file in the package that touches Ebiten's input state, and it
// is the seam that makes the rest testable: a window calls this once per frame,
// a headless host builds the same struct from a request line, and a test writes
// the struct by hand. Passing the pointer in (already in logical pixels) keeps
// the scaling decision with the engine's screen, where it belongs.
func ReadInput(mouse image.Point) Input {
	_, wheelY := ebiten.Wheel()
	var typed []rune
	for _, r := range ebiten.AppendInputChars(nil) {
		typed = append(typed, r)
	}
	return Input{
		Mouse:    mouse,
		Down:     ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		Pressed:  inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		Released: inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
		Wheel:    wheelY,

		KeyUp:     firstPressed(ebiten.KeyArrowUp, ebiten.KeyW),
		KeyDown:   firstPressed(ebiten.KeyArrowDown, ebiten.KeyS),
		KeyLeft:   firstPressed(ebiten.KeyArrowLeft, ebiten.KeyA),
		KeyRight:  firstPressed(ebiten.KeyArrowRight, ebiten.KeyD),
		Activate:  firstPressed(ebiten.KeyEnter, ebiten.KeySpace),
		Typed:     typed,
		Backspace: firstPressed(ebiten.KeyBackspace, ebiten.KeyDelete),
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
