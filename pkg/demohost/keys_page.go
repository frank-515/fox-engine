package demohost

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/engine"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// KeysPage is the settings screen for a demo that is itself a UI exhibit: the UI
// lab, the enchant table, the diorama all draw their own panels on purpose, and
// giving them a pause menu would be a third layer of chrome over the thing they
// exist to show. What they were missing was not a menu, it was the one real
// settings screen — so F10 opens it, Esc closes it, and nothing else changes.
//
// The two games (platformer, topdown) use Pause instead: Esc there means "stop the
// game", and the menu is the only way back to the settings.
type KeysPage struct {
	w, h int
	font *foxtext.Font
	open []Layer
}

// NewKeysPage builds the module. It draws nothing until F10.
func NewKeysPage(w, h int, font *foxtext.Font) *KeysPage {
	return &KeysPage{w: w, h: h, font: font}
}

func (k *KeysPage) Name() string  { return "demohost.keyspage" }
func (k *KeysPage) Priority() int { return 2 }

// Open shows the page without a keypress, for a capture.
func (k *KeysPage) Open() {
	if len(k.open) == 0 {
		k.open = append(k.open, k.settings())
	}
}

// Opened reports whether the page (or a page it opened) is up.
func (k *KeysPage) Opened() bool { return len(k.open) > 0 }

func (k *KeysPage) settings() Layer {
	return OpenSettings(k.w, k.h, k.font, k.push, nil)
}

// push appends a nested page (the controls screen) to the same stack the settings
// page sits on, so Esc walks back out one level at a time.
func (k *KeysPage) push(l Layer) {
	if l == nil {
		return
	}
	if ps, ok := l.(interface{ SetPush(func(Layer)) }); ok {
		ps.SetPush(k.push)
	}
	k.open = append(k.open, l)
}

func (k *KeysPage) Update(c *engine.Ctx) {
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) {
		if len(k.open) == 0 {
			k.open = append(k.open, k.settings())
		} else {
			k.open = nil
		}
		return
	}
	if len(k.open) == 0 {
		return
	}
	top := k.open[len(k.open)-1]
	top.Update(c)
	if top.Closed() {
		k.open = k.open[:len(k.open)-1]
	}
}

func (k *KeysPage) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if len(k.open) == 0 || dst == nil {
		return
	}
	k.open[len(k.open)-1].Draw(dst)
}
