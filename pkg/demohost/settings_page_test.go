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
	// A page with nowhere to push builds without its 控制 button (a button that
	// does nothing is worse than none). These tests want the whole screen, so give
	// it a sink and rebuild — the same three-step the host does.
	p.Push = func(Layer) {}
	p.build(660, 420, f)
	return p
}

// The screen is two pages of six rows since R3: ten rows on one page did not fit
// a 480×270 canvas, and the rows that fell off were the ones a player needs most.
// So "every row exists" is now "every row exists on its page".
func TestPageHasEveryRow(t *testing.T) {
	p := page(t, "")
	display := []string{
		"settings.tab", "settings.window", "settings.mode", "settings.size",
		"settings.vsync", "settings.theme", "settings.locale",
		"settings.reset", "settings.controls", "settings.close",
		"settings.status", "settings.keys",
	}
	for _, name := range display {
		if p.Scene.Find(name) == nil {
			t.Fatalf("the display page is missing %s", name)
		}
	}

	p.ShowTab(1)
	audio := []string{
		"settings.tab", "settings.volume", "settings.music", "settings.sfx",
		"settings.voice", "settings.muted", "settings.status",
	}
	for _, name := range audio {
		if p.Scene.Find(name) == nil {
			t.Fatalf("the audio page is missing %s", name)
		}
	}
	// And the pages really are separate: the display rows are gone on the audio page.
	if p.Scene.Find("settings.mode") != nil {
		t.Fatal("the audio page still holds the window mode row")
	}
}

func TestPageIsFinishableWithTabOnly(t *testing.T) {
	p := page(t, "")
	p.Scene.FocusOn("settings.tab")
	want := []string{
		"settings.mode", "settings.size", "settings.vsync", "settings.theme",
		"settings.locale", "settings.reset", "settings.controls", "settings.close",
	}
	for i, name := range want {
		p.Scene.Update(ui.Input{Tab: 1})
		if got := p.Scene.Focused().Name; got != name {
			t.Fatalf("Tab %d landed on %s, want %s", i+1, got, name)
		}
	}
	// And it wraps, so a player who overshoots does not have to go back.
	p.Scene.Update(ui.Input{Tab: 1})
	if got := p.Scene.Focused().Name; got != "settings.tab" {
		t.Fatalf("Tab past the last control landed on %s", got)
	}

	// The same is true of the audio page: the tab strip is first there too, and
	// every fader is reachable with Tab alone.
	p.ShowTab(1)
	p.Scene.FocusOn("settings.tab")
	want = []string{
		"settings.volume", "settings.music", "settings.sfx", "settings.voice",
		"settings.muted", "settings.reset", "settings.controls", "settings.close",
	}
	for i, name := range want {
		p.Scene.Update(ui.Input{Tab: 1})
		if got := p.Scene.Focused().Name; got != name {
			t.Fatalf("audio page: Tab %d landed on %s, want %s", i+1, got, name)
		}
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

	// The faders live on the audio page; switching pages and moving one has to
	// reach apply just the same.
	p.ShowTab(1)
	p.Scene.FocusOn("settings.music")
	p.Scene.Update(ui.Input{KeyLeft: true})
	if p.S.MusicVolume >= settings.Default().MusicVolume {
		t.Fatalf("the music slider did not step down: %v", p.S.MusicVolume)
	}
	if applied.MusicVolume != p.S.MusicVolume {
		t.Fatalf("apply has music %v, the row has %v", applied.MusicVolume, p.S.MusicVolume)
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

	p.ShowTab(1)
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
	for _, tab := range []int{0, 1} {
		p := page(t, "")
		p.ShowTab(tab)
		win := p.Scene.Find("settings.window")
		if win == nil {
			t.Fatal("no window")
		}
		names := []string{"settings.tab", "settings.reset", "settings.close", "settings.status", "settings.keys"}
		if tab == 0 {
			names = append(names, "settings.mode", "settings.size", "settings.vsync",
				"settings.theme", "settings.locale")
		} else {
			names = append(names, "settings.volume", "settings.music", "settings.sfx",
				"settings.voice", "settings.muted")
		}
		bottom := 0
		for _, name := range names {
			n := p.Scene.Find(name)
			r := p.Scene.Abs(n)
			if r.Max.Y > win.Rect.Max.Y {
				t.Fatalf("page %d: %s at %v falls out of the window %v", tab, name, r, win.Rect)
			}
			if r.Min.X < 0 || r.Max.X > 660 {
				t.Fatalf("page %d: %s at %v is outside the canvas", tab, name, r)
			}
			if r.Max.Y > bottom {
				bottom = r.Max.Y
			}
		}
		if bottom > 420 {
			t.Fatalf("page %d: the rows end at %d, below a 420px canvas", tab, bottom)
		}
	}
}

// The page must also survive the canvas it is actually used on: a 480×270 shooter,
// which is half the width the first layout was designed for.
func TestPageFitsAShooterCanvas(t *testing.T) {
	f, err := text.LoadFile(filepath.Join("..", "..", Font), 13)
	if err != nil {
		t.Fatalf("font: %v", err)
	}
	for _, tab := range []int{0, 1} {
		p := NewPage(480, 270, f, settings.Default(), nil)
		p.Push = func(Layer) {}
		p.build(480, 270, f)
		p.ShowTab(tab)
		win := p.Scene.Find("settings.window")
		for _, name := range []string{"settings.tab", "settings.reset", "settings.controls",
			"settings.close", "settings.status"} {
			r := p.Scene.Abs(p.Scene.Find(name))
			if r.Max.X > win.Rect.Max.X || r.Max.Y > win.Rect.Max.Y {
				t.Fatalf("page %d on 480×270: %s at %v leaves the window %v", tab, name, r, win.Rect)
			}
		}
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
