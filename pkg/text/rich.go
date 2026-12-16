package text

import (
	"image/color"
	"sort"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// Rich text is the same greedy wrapper as Wrap, but each rune carries a colour.
// A chat log needs it for the sender's name, a dialog for a highlighted word, a
// shop for the price. Doing it by drawing one block per span would make every
// span wrap on its own, and the line would never break where the reader expects.

// Span is a run of text in one colour, inside a block that wraps as a whole.
type Span struct {
	Text  string
	Color color.Color
}

// Styled builds a span, for call sites that read better as a list.
func Styled(s string, clr color.Color) Span { return Span{Text: s, Color: clr} }

// Plain turns spans into their text, which is what measuring and wrapping work on.
func Plain(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// lineRange is one laid-out line: a rune range of the plain text plus its width.
type lineRange struct {
	from, to int
	width    float64
}

// spanStarts returns the rune index at which each span begins. A run maps back to
// its span with a binary search, so drawing a line costs O(runes·log spans)
// instead of O(runes·spans).
func spanStarts(spans []Span) []int {
	starts := make([]int, len(spans)+1)
	for i, s := range spans {
		n := 0
		for range s.Text {
			n++
		}
		starts[i+1] = starts[i] + n
	}
	return starts
}

// spanAt maps a rune index back to its span using the starts table.
func spanAt(starts []int, idx int) int {
	i := sort.SearchInts(starts, idx+1) - 1
	if i < 0 {
		return 0
	}
	if i >= len(starts)-1 {
		return len(starts) - 2
	}
	return i
}

// layoutCache memoises wrapped layouts: a chat window re-draws the same forty
// bubbles every frame, and wrapping is the expensive part of drawing text.
var layoutCache = struct {
	sync.Mutex
	m map[layoutKey][]lineRange
}{m: map[layoutKey][]lineRange{}}

type layoutKey struct {
	font  int
	plain string
	width int // rounded to 0.25 px, enough to be stable and few enough to cache
}

func (f *Font) layout(spans []Span, width float64) []lineRange {
	plain := Plain(spans)
	if plain == "" {
		return nil
	}
	key := layoutKey{font: f.id, plain: plain, width: int(width * 4)}
	layoutCache.Lock()
	if lines, ok := layoutCache.m[key]; ok {
		layoutCache.Unlock()
		return lines
	}
	layoutCache.Unlock()

	lines := f.layoutLines(plain, width)
	layoutCache.Lock()
	if len(layoutCache.m) > 512 {
		layoutCache.m = map[layoutKey][]lineRange{}
	}
	layoutCache.m[key] = lines
	layoutCache.Unlock()
	return lines
}

// layoutLines wraps plain into line ranges, with break opportunities from the
// segmenter and a hard break between runes when one rune alone is too wide.
func (f *Font) layoutLines(plain string, width float64) []lineRange {
	runes := []rune(plain)
	breaks := breakRunes(plain)
	allowed := make(map[int]bool, len(breaks))
	for _, b := range breaks {
		allowed[b] = true
	}

	var lines []lineRange
	start := 0
	lastBreak := -1
	w := 0.0
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\n' {
			lines = append(lines, lineRange{from: start, to: i, width: w})
			start = i + 1
			w = 0
			lastBreak = -1
			continue
		}
		if allowed[i] {
			lastBreak = i
		}
		rw := f.runeWidth(runes[i])
		if width > 0 && w+rw > width && i > start {
			cut := lastBreak
			if cut <= start {
				cut = i
			}
			lines = append(lines, lineRange{from: start, to: cut, width: w})
			start = cut
			w = 0
			for j := start; j < i; j++ {
				w += f.runeWidth(runes[j])
			}
			lastBreak = -1
			if allowed[i] {
				lastBreak = i
			}
		}
		w += rw
	}
	lines = append(lines, lineRange{from: start, to: len(runes), width: w})
	return lines
}

// DrawSpans draws spans as one wrapped block with its top-left at (x, y) and
// returns the height it used.
//
// maxLines > 0 clips the block to that many lines and ends the last one with an
// ellipsis, which is what a list row or a chat bubble wants.
func (f *Font) DrawSpans(dst *ebiten.Image, spans []Span, x, y, width float64, align Align, maxLines int) float64 {
	if f == nil || dst == nil || len(spans) == 0 {
		return 0
	}
	plain := []rune(Plain(spans))
	starts := spanStarts(spans)
	lines := f.layout(spans, width)
	clipped := false
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
		clipped = true
	}
	for i, ln := range lines {
		from, to := ln.from, ln.to
		ellipsis := false
		if clipped && i == len(lines)-1 {
			from, to = f.fitEllipsis(plain, from, to, width)
			ellipsis = true
		}
		lw := 0.0
		for j := from; j < to; j++ {
			lw += f.runeWidth(plain[j])
		}
		if ellipsis {
			lw += f.lineWidth("…")
		}
		ox := x
		switch align {
		case Center:
			ox = x + (width-lw)/2
		case Right:
			ox = x + width - lw
		}
		ox += f.drawRun(dst, spans, starts, plain, from, to, ox, y+float64(i)*f.LineSpacing)
		if ellipsis {
			f.Draw(dst, "…", ox, y+float64(i)*f.LineSpacing, f.spanColor(spans, starts, to))
		}
	}
	return float64(len(lines)) * f.LineSpacing
}

// fitEllipsis trims the rune range until the line plus an ellipsis fits width.
func (f *Font) fitEllipsis(plain []rune, from, to int, width float64) (int, int) {
	ell := f.lineWidth("…")
	w := 0.0
	for j := from; j < to; j++ {
		w += f.runeWidth(plain[j])
	}
	for to > from && w+ell > width {
		to--
		w -= f.runeWidth(plain[to])
	}
	return from, to
}

// drawRun paints runes [from, to) one colour run at a time and returns the width
// it advanced.
func (f *Font) drawRun(dst *ebiten.Image, spans []Span, starts []int, plain []rune, from, to int, x, y float64) float64 {
	start := x
	for i := from; i < to; {
		sp := spanAt(starts, i)
		j := i + 1
		for j < to && spanAt(starts, j) == sp {
			j++
		}
		s := string(plain[i:j])
		f.Draw(dst, s, x, y, f.spanColor(spans, starts, i))
		x += f.lineWidth(s)
		i = j
	}
	return x - start
}

// spanColor is the colour of the span covering rune idx.
func (f *Font) spanColor(spans []Span, starts []int, idx int) color.Color {
	if len(spans) == 0 || len(starts) < 2 {
		return color.White
	}
	i := spanAt(starts, idx)
	if i < len(spans) && spans[i].Color != nil {
		return spans[i].Color
	}
	return color.White
}

// MeasureSpans returns the width of the widest line and the block height of spans
// wrapped at width.
func (f *Font) MeasureSpans(spans []Span, width float64) (w, h float64) {
	lines := f.layout(spans, width)
	for _, ln := range lines {
		if ln.width > w {
			w = ln.width
		}
	}
	return w, float64(len(lines)) * f.LineSpacing
}

// SpanLines returns how many lines spans occupy when wrapped at width. A list
// uses it to size a row before drawing it.
func (f *Font) SpanLines(spans []Span, width float64) int {
	return len(f.layout(spans, width))
}
