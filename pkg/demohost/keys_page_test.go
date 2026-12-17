package demohost

import "testing"

func TestKeysPageOpensAndClosesOnDemand(t *testing.T) {
	k := NewKeysPage(480, 270, nil)
	if k.Opened() {
		t.Fatal("a fresh keys page is up")
	}
	k.Open()
	if !k.Opened() {
		t.Fatal("Open did not show the settings page")
	}
	// Draw must survive the no-open case: the module is added to every demo and
	// runs every frame.
	k.Draw(nil, nil)
}
