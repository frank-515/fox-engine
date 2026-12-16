package demohost

import (
	"image"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/frank-515/fox-engine/pkg/settings"
	"github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// page builds the screen with a font from the repo's testdata and no window, so
// every assertion here runs without a display — which is the point of keeping the
// screen in a package that does not create one.
func page(t *testing.T, path string) *Page {
	t.Helper()
	f, err := text.LoadFile(filepath.Join("..", "..", Font), 13)
	if err != nil {
		t.Fatalf("font: %v", err)
	}
	applied := 0
	p := NewPage(660, 420, f, settings.Default(), func(settings.Settings) { applied++ })
	p.Path = path
	return p
}

func TestPageHasEveryRow(t *testing.T) {
	p := page(t, "")
	for _, name := range []string{
		"settings.window", "settings.mode", "settings.size", "settings.vsync",
		"settings.volume", "settings.muted", "settings.theme", "settings.locale",
		"settings.reset", "settings.close", "settings.status", "settings.keys",
	} {
		if p.Scene.Find(name) == nil {
			t.Fatalf("the screen is missing %s", name)
		}
	}
}

func TestPageIsFinishableWithTabOnly(t *testing.T) {
	p := page(t, "")
	p.Scene.FocusOn("settings.mode")
	want := []string{
		"settings.size", "settings.vsync", "settings.volume", "settings.muted",
		"settings.theme", "settings.locale", "settings.reset", "settings.close",
	}
	for i, name := range want {
		p.Scene.Update(ui.Input{Tab: 1})
		if got := p.Scene.Focused().Name; got != name {
			t.Fatalf("Tab %d landed on %s, want %s", i+1, got, name)
		}
	}
	// And it wraps, so a player who overshoots does not have to go back.
	p.Scene.Update(ui.Input{Tab: 1})
	if got := p.Scene.Focused().Name; got != "settings.mode" {
		t.Fatalf("Tab past the last control landed on %s", got)
	}
}

func TestPageChangesApplyImmediately(t *testing.T) {
	var applied settings.Settings
	f, err := text.LoadFile(filepath.Join("..", "..", Font), 13)
	if err != nil {
		t.Fatalf("font: %v", err)
	}
	p := NewPage(660, 420, f, settings.Default(), func(s settings.Settings) { applied = s })

	p.Scene.FocusOn("settings.mode")
	p.Scene.Update(ui.Input{Activate: true})
	if p.S.Mode != settings.Borderless {
		t.Fatalf("the mode row stepped to %q", p.S.Mode)
	}
	if applied.Mode != settings.Borderless {
		t.Fatalf("apply got mode %q: the window did not follow the row", applied.Mode)
	}

	p.Scene.FocusOn("settings.vsync")
	p.Scene.Update(ui.Input{Activate: true})
	if p.S.VSync || applied.VSync {
		t.Fatal("the vsync toggle did not reach apply")
	}

	p.Scene.FocusOn("settings.volume")
	p.Scene.Update(ui.Input{KeyLeft: true})
	if p.S.MasterVolume >= 0.8 {
		t.Fatalf("the volume slider did not step down: %v", p.S.MasterVolume)
	}
	if applied.MasterVolume != p.S.MasterVolume {
		t.Fatalf("apply has volume %v, the row has %v", applied.MasterVolume, p.S.MasterVolume)
	}
}

func TestPageSavesOnEveryChange(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/settings.json"
	p := page(t, path)

	p.Scene.FocusOn("settings.muted")
	p.Scene.Update(ui.Input{Activate: true})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the change was not written: %v", err)
	}
	back, _, err := settings.Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !back.Muted {
		t.Fatal("the file does not have the mute the player set")
	}
}

func TestPageResetRestoresDefaultsAndSaves(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/settings.json"
	p := page(t, path)
	p.S.Width, p.S.Height = 1920, 1080
	p.S.Mode = settings.Fullscreen
	if err := settings.Save(path, p.S); err != nil {
		t.Fatal(err)
	}

	p.Scene.FocusOn("settings.reset")
	p.Scene.Update(ui.Input{Activate: true})
	if !reflect.DeepEqual(p.S, settings.Default()) {
		t.Fatalf("reset left %+v", p.S)
	}
	back, _, err := settings.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Width != settings.Default().Width || back.Mode != settings.Windowed {
		t.Fatalf("reset did not reach the file: %+v", back)
	}
}

func TestPageClosesAndRepaintsInANewTheme(t *testing.T) {
	p := page(t, "")
	p.Scene.Update(ui.Input{Cancel: true})
	if !p.Closed() {
		t.Fatal("Esc did not close the screen")
	}

	p = page(t, "")
	p.Scene.FocusOn("settings.theme")
	before := p.Scene.Theme.Panel
	p.Scene.Update(ui.Input{Activate: true})
	if p.S.Theme != "light" {
		t.Fatalf("the theme row stored %q", p.S.Theme)
	}
	if p.Scene.Theme.Panel == before {
		t.Fatal("the screen did not rebuild in the new skin")
	}
	if p.Scene.Find("settings.theme") == nil {
		t.Fatal("the rebuild lost the rows")
	}
}

func TestPageRowGeometryStaysInsideTheWindow(t *testing.T) {
	p := page(t, "")
	win := p.Scene.Find("settings.window")
	if win == nil {
		t.Fatal("no window")
	}
	bottom := 0
	for _, name := range []string{"settings.mode", "settings.size", "settings.vsync",
		"settings.volume", "settings.muted", "settings.theme", "settings.locale",
		"settings.reset", "settings.close", "settings.keys"} {
		n := p.Scene.Find(name)
		r := p.Scene.Abs(n)
		if r.Max.Y > win.Rect.Dy()+win.Rect.Min.Y {
			// The window's own rect is relative to the canvas here, and Abs is
			// absolute; compare in absolute terms by adding the window origin once.
			if r.Max.Y > win.Rect.Max.Y {
				t.Fatalf("%s at %v falls out of the window %v", name, r, win.Rect)
			}
		}
		if r.Min.X < 0 || r.Max.X > 660 {
			t.Fatalf("%s at %v is outside the canvas", name, r)
		}
		if r.Max.Y > bottom {
			bottom = r.Max.Y
		}
	}
	if bottom > 420 {
		t.Fatalf("the rows end at %d, below a 420px canvas", bottom)
	}
}

func TestModeAndSizeRowsAgreeWithTheStoredValue(t *testing.T) {
	if got := modeIndex(settings.Borderless); got != 1 {
		t.Fatalf("modeIndex(borderless) = %d", got)
	}
	items, at := sizeItems(960, 540)
	if items[len(items)-1] != "960×540" || at != len(items)-1 {
		t.Fatalf("a size that is not offered must be spliced in: %v at %d", items, at)
	}
	items, at = sizeItems(1920, 1080)
	if at < 0 || at >= len(items) || items[at] != "1920×1080" {
		t.Fatalf("an offered size must be found: %v at %d", items, at)
	}
	pt, ok := parseSize("1600×900")
	if !ok || pt != image.Pt(1600, 900) {
		t.Fatalf("parseSize gave %v %v", pt, ok)
	}
}

func TestUnknownThemeFallsBackToDark(t *testing.T) {
	if themeFor("something-new") != ui.ThemeDark() {
		t.Fatal("an unknown theme name must fall back, not blank the screen")
	}
	if themeIndex("something-new") != 0 {
		t.Fatal("an unknown theme name must point at the first row")
	}
}
