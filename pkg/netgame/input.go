package netgame

import "math"

// Buttons is the button mask inside a command. Sixteen buttons is exactly what
// a four-byte command can carry next to two axes, and it is more than any
// keyboard game needs for one tick.
type Buttons uint16

// The named buttons. A game that needs more than these sixteen should send a
// smaller axis or a second command; silently truncating a mask is how "the
// crouch button works for the host only" bugs happen.
const (
	BtnFire Buttons = 1 << iota
	BtnJump
	BtnDash
	BtnUse
	BtnMenu
)

// Input is one frame of a player's intent, in the units a game actually has:
// two axes in [-1,1] and a button mask.
type Input struct {
	X, Y    float64
	Buttons Buttons
}

// Axis resolution: an axis is quantised to one byte, so a command is exactly
// four bytes (two int8 axes plus the mask). 1/127 is about 0.8% of full throw,
// which is far below what a thumbstick or a WASD key can express.
const axisScale = 127

// Encode packs the input into the 32-bit command the session carries.
//
// Layout, from the low byte up: X, Y, buttons low, buttons high. Two hosts that
// disagree about the order would agree on 0,0,nothing and nothing else, so the
// layout is in this comment and in the round-trip test.
func (in Input) Encode() uint32 {
	x := quantise(in.X)
	y := quantise(in.Y)
	return uint32(uint8(x)) | uint32(uint8(y))<<8 | uint32(in.Buttons)<<16
}

// DecodeInput unpacks a command back into intent.
func DecodeInput(cmd uint32) Input {
	return Input{
		X:       float64(int8(uint8(cmd))) / axisScale,
		Y:       float64(int8(uint8(cmd>>8))) / axisScale,
		Buttons: Buttons(cmd >> 16),
	}
}

// quantise clamps to [-1,1] and rounds to the nearest byte. Clamping rather than
// wrapping matters: a diagonal at 1.4 must read as "full right and full down",
// never as "almost full left".
func quantise(v float64) int8 {
	if math.IsNaN(v) {
		return 0
	}
	if v > 1 {
		v = 1
	}
	if v < -1 {
		v = -1
	}
	return int8(math.Round(v * axisScale))
}
