package demohost

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/ui"
)

func newTestControls(save func(map[string][]string)) *ControlsPage {
	return NewControlsPage(660, 420, nil, ui.ThemeDark(), input.DefaultTable(), save)
}

func TestControlsPageRebindsAndSaves(t *testing.T) {
	var saved map[string][]string
	p := newTestControls(func(m map[string][]string) { saved = m })

	if err := p.Bind("jump", "K"); err != nil {
		t.Fatal(err)
	}
	if got := p.Bindings()["jump"]; len(got) != 1 || got[0] != "K" {
		t.Fatalf("jump = %v, want [K]", got)
	}
	if saved == nil || saved["jump"][0] != "K" {
		t.Fatal("the save hook was not told")
	}
	// The row text has to show the new key: a controls screen that still says
	// "Space" after the player picked K is a screen that lies.
	row := p.Scene.Find("controls.jump.keys")
	if row == nil || row.Text != "K" {
		t.Fatalf("row text = %v", row)
	}
}

func TestControlsPageMovesAKeyOffAnotherAction(t *testing.T) {
	p := newTestControls(nil)
	if err := p.Bind("attack", "Space"); err != nil {
		t.Fatal(err)
	}
	// Space was jump's key. It cannot be both: the second binding wins and says so.
	if got := p.Bindings()["jump"]; len(got) != 0 && got[0] == "Space" {
		t.Fatalf("jump kept Space: %v", got)
	}
	if p.notes == "" {
		t.Fatal("moving a key said nothing")
	}
}

func TestControlsPageKeepsTheSecondKeyOnlyWhereTheDefaultHadTwo(t *testing.T) {
	p := newTestControls(nil)
	// move.left defaults to two keys (Left, A), so a rebind keeps one of them plus
	// the new key.
	if err := p.Bind("move.left", "H"); err != nil {
		t.Fatal(err)
	}
	if got := p.Bindings()["move.left"]; len(got) != 2 || got[0] != "H" {
		t.Fatalf("move.left = %v, want two keys starting with H", got)
	}
	// jump defaults to one, so it stays one.
	if err := p.Bind("jump", "K"); err != nil {
		t.Fatal(err)
	}
	if got := p.Bindings()["jump"]; len(got) != 1 {
		t.Fatalf("jump = %v, want one key", got)
	}
	if err := p.Bind("jump", "L"); err != nil {
		t.Fatal(err)
	}
	if got := p.Bindings()["jump"]; len(got) != 1 || got[0] != "L" {
		t.Fatalf("jump = %v, want [L]", got)
	}
}

func TestControlsPageRejectsANonKey(t *testing.T) {
	p := newTestControls(nil)
	if err := p.Bind("jump", "NotAKey"); err == nil {
		t.Fatal("Bind accepted a name that is not a key")
	}
	if got := p.Bindings()["jump"]; got[0] == "NotAKey" {
		t.Fatal("a rejected key was stored")
	}
}

func TestControlsPageEscCloses(t *testing.T) {
	p := newTestControls(nil)
	if p.Closed() {
		t.Fatal("a fresh page is closed")
	}
	p.Scene.OnCancel()
	if !p.Closed() {
		t.Fatal("Esc did not close the page")
	}
}
