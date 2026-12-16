package text

import (
	"sort"
	"strings"
	"sync"

	"github.com/go-text/typesetting/segmenter"
)

// Wrapping lives here because text/v2 deliberately does not wrap: it shapes and
// places a string, and leaves line breaking to the caller. Every UI that needs a
// paragraph (a dialog, a chat log, an item description) would otherwise grow its
// own copy of the same greedy loop, and most copies get Chinese wrong — they
// break at ASCII spaces only, so a line of CJK either overflows or breaks in the
// middle of 。，、）」. The break opportunities come from go-text's segmenter, which
// implements UAX #14; that package is already in the module graph because
// text/v2 depends on it, so this costs no new dependency, only a direct one.

// Wrap breaks s into lines that fit width pixels, honouring UAX #14 break
// opportunities and explicit newlines.
//
// width <= 0 means "no wrapping": the result is the paragraphs of s. A single
// break opportunity wider than width is broken between runes: a line that does
// not fit is worse than a line broken in an odd place.
func (f *Font) Wrap(s string, width float64) []string {
	if f == nil || s == "" {
		return nil
	}
	if width <= 0 {
		return strings.Split(s, "\n")
	}
	out := make([]string, 0, 4)
	for _, para := range strings.Split(s, "\n") {
		out = f.wrapParagraph(out, para, width)
	}
	return out
}

// wrapParagraph appends the lines of one paragraph to out.
func (f *Font) wrapParagraph(out []string, para string, width float64) []string {
	if para == "" {
		return append(out, "")
	}
	if f.lineWidth(para) <= width {
		return append(out, para)
	}

	var seg segmenter.Segmenter
	seg.InitWithString(para) //nolint:errcheck // string input cannot fail
	it := seg.LineIterator()

	var line strings.Builder
	lineW := 0.0
	flush := func() {
		out = append(out, strings.TrimRight(line.String(), " "))
		line.Reset()
		lineW = 0
	}
	for it.Next() {
		chunk := string(it.Line().Text)
		if chunk == "" {
			continue
		}
		if line.Len() == 0 {
			// Leading spaces on a continuation line are a break artefact.
			chunk = strings.TrimLeft(chunk, " ")
			if chunk == "" {
				continue
			}
		}
		w := f.lineWidth(chunk)
		if lineW+w <= width {
			line.WriteString(chunk)
			lineW += w
			continue
		}
		if line.Len() > 0 {
			// Before committing the break, make it legal: a line may not start
			// with a closing mark nor end with an opening one.
			var lineStr string
			lineStr, chunk = f.kinsoku(line.String(), chunk)
			line.Reset()
			line.WriteString(lineStr)
			lineW = f.lineWidth(lineStr)
			flush()
			chunk = strings.TrimLeft(chunk, " ")
			if chunk == "" {
				continue
			}
			w = f.lineWidth(chunk)
		}
		if w <= width {
			line.WriteString(chunk)
			lineW = w
			continue
		}
		// The chunk alone is too wide: break it between runes.
		for _, r := range chunk {
			rw := f.runeWidth(r)
			if line.Len() > 0 && lineW+rw > width {
				flush()
			}
			line.WriteRune(r)
			lineW += rw
		}
	}
	if line.Len() > 0 || len(out) == 0 {
		out = append(out, strings.TrimRight(line.String(), " "))
	}
	return out
}

// kinsoku pushes characters across a line break so the break is legal in Chinese
// and Japanese typesetting (禁则处理): a closing mark (。，」) may not open a line,
// and an opening mark (（「) may not close one.
//
// It pushes the preceding character down with the mark rather than letting the
// mark hang past the margin. Hanging looks better in print, but it silently
// breaks the promise that no line is wider than the width the caller asked for,
// and every layout that trusts Wrap() would then clip. Cost of the choice: a line
// can be one character shorter than it could have been.
func (f *Font) kinsoku(line, chunk string) (string, string) {
	// Carry holds what we pushed down, in left-to-right order.
	carry := ""
	for chunk != "" && isNoLineStart(firstRune(chunk)) {
		head, tail := splitLastRune(line)
		if head == "" {
			break // nothing to push: the mark may start the line or overflow
		}
		line = head
		carry = tail + carry
	}
	for line != "" && isNoLineEnd(lastRune(line)) {
		head, tail := splitLastRune(line)
		if head == "" {
			break
		}
		line = head
		carry = tail + carry
	}
	if carry == "" {
		return line, chunk
	}
	return line, carry + chunk
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

// splitLastRune cuts the final rune off a string.
func splitLastRune(s string) (string, string) {
	rs := []rune(s)
	if len(rs) < 1 {
		return "", ""
	}
	return string(rs[:len(rs)-1]), string(rs[len(rs)-1:])
}

// isNoLineStart reports the closing marks that may not begin a line.
func isNoLineStart(r rune) bool {
	switch r {
	case '。', '，', '、', '．', '！', '？', '：', '；', '）', '】', '》', '」', '』', '〕', '〉', '｝', '”', '’', '…', '·', '～', '%', '℃':
		return true
	}
	return false
}

// isNoLineEnd reports the opening marks that may not end a line.
func isNoLineEnd(r rune) bool {
	switch r {
	case '（', '【', '《', '「', '『', '〔', '〈', '｛', '“', '‘', '￥', '$':
		return true
	}
	return false
}

// lineWidth is the width of one line of text, in pixels.
func (f *Font) lineWidth(s string) float64 {
	if s == "" {
		return 0
	}
	w, _ := f.Measure(s)
	return w
}

// runeWidth is the advance of one rune, cached: wrapping a paragraph asks for the
// same few dozen runes hundreds of times per frame.
func (f *Font) runeWidth(r rune) float64 {
	if w, ok := f.advance(r); ok {
		return w
	}
	w := f.lineWidth(string(r))
	f.setAdvance(r, w)
	return w
}

var advanceCache = struct {
	sync.RWMutex
	m map[advanceKey]float64
}{m: map[advanceKey]float64{}}

type advanceKey struct {
	font int
	r    rune
}

// advance reads the cached width of r for this font.
func (f *Font) advance(r rune) (float64, bool) {
	advanceCache.RLock()
	w, ok := advanceCache.m[advanceKey{font: f.id, r: r}]
	advanceCache.RUnlock()
	return w, ok
}

func (f *Font) setAdvance(r rune, w float64) {
	advanceCache.Lock()
	if len(advanceCache.m) > 16384 { // a subset face has ~4k glyphs; keep it bounded
		advanceCache.m = map[advanceKey]float64{}
	}
	advanceCache.m[advanceKey{font: f.id, r: r}] = w
	advanceCache.Unlock()
}

// MeasureBlock returns the width of the widest wrapped line and the total height
// of the block, for the current LineSpacing.
func (f *Font) MeasureBlock(s string, width float64) (w, h float64) {
	lines := f.Wrap(s, width)
	for _, ln := range lines {
		if lw := f.lineWidth(ln); lw > w {
			w = lw
		}
	}
	return w, float64(len(lines)) * f.LineHeight()
}

// BlockHeight returns the height of s wrapped at width. It is what a layout uses
// to reserve room before drawing.
func (f *Font) BlockHeight(s string, width float64) float64 {
	_, h := f.MeasureBlock(s, width)
	return h
}

// breakRunes returns the rune indices at which a line break is allowed in s,
// including 0 and the length of s. It is the UAX #14 set, translated from byte
// offsets to rune indices.
func breakRunes(s string) []int {
	var seg segmenter.Segmenter
	seg.InitWithString(s) //nolint:errcheck // string input cannot fail
	it := seg.LineIterator()

	out := make([]int, 0, 16)
	runeAtByte := map[int]int{0: 0}
	n := 0
	for i := range s {
		runeAtByte[i] = n
		n++
	}
	runeAtByte[len(s)] = n
	for it.Next() {
		ln := it.Line()
		if idx, ok := runeAtByte[ln.OffsetInBytes+ln.LengthInBytes]; ok {
			out = append(out, idx)
		}
	}
	if len(out) == 0 || out[len(out)-1] != n {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}
