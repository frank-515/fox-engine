package text

import (
	"os"
	"testing"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// fontPath is the font the demo ships. Tests that need real glyphs skip when it
// is missing instead of failing, so a stripped checkout still passes.
const fontPath = "../../examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

func TestLoadRejectsBadInput(t *testing.T) {
	if _, err := LoadBytes([]byte("not a font"), 12); err == nil {
		t.Fatal("garbage font data must fail to parse")
	}
	if _, err := LoadBytes([]byte("x"), 0); err == nil {
		t.Fatal("size 0 must be rejected")
	}
}

func TestMeasureScalesWithTextLength(t *testing.T) {
	if _, err := os.Stat(fontPath); err != nil {
		t.Skip("font asset not present: ", err)
	}
	f, err := LoadFile(fontPath, 12)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	w1, h1 := f.Measure("狐")
	w2, _ := f.Measure("狐狸")
	if w1 <= 0 || h1 <= 0 {
		t.Fatalf("measure returned %v x %v", w1, h1)
	}
	if w2 <= w1 {
		t.Fatalf("two glyphs (%v) must be wider than one (%v)", w2, w1)
	}
	if w1 < 6 || w1 > 20 {
		t.Fatalf("one CJK glyph measured %v px, expected a fullwidth advance near 12", w1)
	}
	if f.LineHeight() < 8 || f.LineHeight() > 30 {
		t.Fatalf("line height %v looks wrong for a 12px face", f.LineHeight())
	}
}

// TestFontCoversChineseRunes is the machine-checkable half of the "no missing
// Chinese glyphs" acceptance criterion: it asks the font's cmap directly, so it
// needs no GPU and still fails loudly if a glyph is really absent.
func TestFontCoversChineseRunes(t *testing.T) {
	data, err := os.ReadFile(fontPath)
	if err != nil {
		t.Skip("font asset not present: ", err)
	}
	f, err := opentype.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var buf sfnt.Buffer
	for _, r := range "小狐狸臭包引擎渲染相机精灵调试帧移动射击暂停关卡" {
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil {
			t.Fatalf("glyph index for %q: %v", r, err)
		}
		if idx == 0 {
			t.Errorf("font has no glyph for %q", r)
		}
	}
}
