package text

import (
	"errors"
	"fmt"

	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Font family, and the hollow box.
//
// A shipped game cannot carry a full CJK font: the one this engine subsetted from
// is 7.3 MB, which is twenty times the whole asset budget of a 480×270 game. So
// the shipped face covers the characters the game actually uses, and everything
// else falls out of the cmap — text/v2 then draws the font's .notdef glyph, which
// in most fonts is a hollow rectangle ("tofu"). A chat box makes that visible
// immediately: type one character the subset missed and the line turns into boxes.
//
// There are only two honest answers, and this file provides both:
//
//   - Chain: draw with several faces at once. text/v2 has a MultiFace for exactly
//     this, so the shape is "primary subset, then a wider fallback, then a last
//     resort" — the fallback can be the system font in a build that has one, or a
//     second subset cut for a language pack.
//   - Missing: say which runes nothing covers, so a game can log them, refuse the
//     input, or draw its own placeholder instead of a silent box.
//
// What this file deliberately does not do is invent a glyph. A tofu that can be
// counted and logged is a bug report; a tofu that is silently replaced by a space
// is a mystery.

// ErrNoFace is returned by Chain when it is given no usable face.
var ErrNoFace = errors.New("text: chain needs at least one face")

// Chain merges fonts into one face, highest priority first.
//
// The first font keeps its size and line spacing; the rest are drawn at the same
// pixel size, so a fallback never changes the line height of a paragraph. The
// result is a new Font: the inputs stay usable, and a chain of one is just a copy.
func Chain(fonts ...*Font) (*Font, error) {
	usable := make([]*Font, 0, len(fonts))
	for _, f := range fonts {
		if f != nil && f.face != nil {
			usable = append(usable, f)
		}
	}
	if len(usable) == 0 {
		return nil, ErrNoFace
	}
	if len(usable) == 1 {
		out := *usable[0]
		return &out, nil
	}

	faces := make([]etext.Face, len(usable))
	for i, f := range usable {
		faces[i] = f.face
	}
	multi, err := etext.NewMultiFace(faces...)
	if err != nil {
		return nil, fmt.Errorf("text: chain: %w", err)
	}

	out := *usable[0]
	out.face = multi
	out.sources = nil
	for _, f := range usable {
		out.sources = append(out.sources, f.sources...)
	}
	return &out, nil
}

// WithFallback returns a copy of f that falls back to others for glyphs f does not
// cover. It is Chain with the receiver as the first face, for the common call:
//
//	face, err := body.WithFallback(symbols)
func (f *Font) WithFallback(others ...*Font) (*Font, error) {
	return Chain(append([]*Font{f}, others...)...)
}

// Has reports whether any face in the font covers r.
//
// It answers about the cmap, not about rendering: a font can map a rune to a
// blank glyph on purpose (the space), and that still counts as covered.
func (f *Font) Has(r rune) bool {
	if f == nil {
		return false
	}
	for _, src := range f.sources {
		if src == nil {
			continue
		}
		if _, ok := src.Font.Cmap.Lookup(r); ok {
			return true
		}
	}
	return false
}

// Missing returns the runes of s that no face covers, in order and without
// duplicates. Control characters (newline, tab) are not reported: they are layout,
// not glyphs.
func (f *Font) Missing(s string) []rune {
	if f == nil || s == "" {
		return nil
	}
	seen := make(map[rune]bool, 4)
	var out []rune
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if seen[r] {
			continue
		}
		if f.Has(r) {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}
