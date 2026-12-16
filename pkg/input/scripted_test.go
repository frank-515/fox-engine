package input

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// A scripted press must behave exactly like a real one: pressed while held,
// JustPressed only on the frame it went down, released on the next Update.
func TestScriptedPressBehavesLikeAKeyboard(t *testing.T) {
	src := NewScripted()
	m := NewWithSource(src)
	m.Bind("jump", ebiten.KeySpace)

	m.Update()
	if m.Pressed("jump") {
		t.Fatal("nothing is pressed yet")
	}

	src.Set(ebiten.KeySpace, true)
	m.Update()
	if !m.Pressed("jump") || !m.JustPressed("jump") {
		t.Fatal("a scripted key must read as pressed and just-pressed")
	}

	m.Update()
	if !m.Pressed("jump") || m.JustPressed("jump") {
		t.Fatal("the second frame must be held but not just-pressed")
	}

	src.Set(ebiten.KeySpace, false)
	m.Update()
	if m.Pressed("jump") || !m.JustReleased("jump") {
		t.Fatal("releasing must show up as just-released")
	}
}

func TestScriptedClearReleasesEverything(t *testing.T) {
	src := NewScripted()
	src.Set(ebiten.KeyA, true)
	src.Set(ebiten.KeyD, true)
	if !src.Down(ebiten.KeyA) || !src.Down(ebiten.KeyD) {
		t.Fatal("both keys should be down")
	}
	src.Clear()
	if src.Down(ebiten.KeyA) || src.Down(ebiten.KeyD) {
		t.Fatal("Clear must release every key, or a reset leaves a stuck input")
	}
}

// The zero value must not panic: a harness may declare the source and press
// later, and a nil map write would be a crash in the middle of a test.
func TestScriptedZeroValueWorks(t *testing.T) {
	var src Scripted
	src.Set(ebiten.KeyW, true)
	if !src.KeyPressed(ebiten.KeyW) {
		t.Fatal("the zero value must accept a press")
	}
}
