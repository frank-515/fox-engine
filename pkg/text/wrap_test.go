package text

import (
	"os"
	"strings"
	"testing"
)

func loadTestFont(t *testing.T) *Font {
	t.Helper()
	if _, err := os.Stat(fontPath); err != nil {
		t.Skip("font asset not present: ", err)
	}
	f, err := LoadFile(fontPath, 12)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return f
}

// TestWrapBreaksChineseBetweenIdeographs is the whole point of using UAX #14 here:
// a Chinese paragraph has no spaces, so a wrapper that only breaks at spaces
// cannot wrap it at all.
func TestWrapBreaksChineseBetweenIdeographs(t *testing.T) {
	f := loadTestFont(t)
	long := strings.Repeat("狐狸在引擎里奔跑", 6)
	lines := f.Wrap(long, 80)
	if len(lines) < 3 {
		t.Fatalf("a %d-rune paragraph at 80 px wrapped into %d lines: %q", len([]rune(long)), len(lines), lines)
	}
	for i, ln := range lines {
		w, _ := f.Measure(ln)
		if w > 80+0.5 {
			t.Errorf("line %d is %v px wide, over the 80 px limit: %q", i, w, ln)
		}
	}
	if got := strings.Join(lines, ""); got != long {
		t.Errorf("wrapping lost or reordered text:\n got %q\nwant %q", got, long)
	}
}

// TestWrapKeepsLatinWordsWhole: breaking inside a word is a last resort, not the
// first move.
func TestWrapKeepsLatinWordsWhole(t *testing.T) {
	f := loadTestFont(t)
	s := "fox engine wraps words without splitting them"
	lines := f.Wrap(s, 100)
	if len(lines) < 2 {
		t.Fatalf("expected several lines, got %q", lines)
	}
	for i, ln := range lines {
		if i == len(lines)-1 {
			break
		}
		if strings.HasSuffix(ln, "fox") || strings.HasSuffix(ln, "engine") {
			continue
		}
		if strings.HasSuffix(ln, "-") {
			continue
		}
		// A line that ends mid-word would end with a letter run that the next line
		// continues; the cheap check is that the next line does not start with one
		// unless the previous line ended at a space.
		if !strings.HasSuffix(ln, " ") && strings.HasPrefix(lines[i+1], " ") {
			t.Errorf("line %d ends %q and line %d starts %q", i, ln, i+1, lines[i+1])
		}
	}
	if strings.Join(strings.Fields(strings.Join(lines, " ")), " ") != strings.Join(strings.Fields(s), " ") {
		t.Errorf("words changed: %q", lines)
	}
}

// TestWrapHonoursNewlines: an explicit break is mandatory, never merged away.
func TestWrapHonoursNewlines(t *testing.T) {
	f := loadTestFont(t)
	lines := f.Wrap("one\ntwo\n\nthree", 200)
	want := []string{"one", "two", "", "three"}
	if len(lines) != len(want) {
		t.Fatalf("got %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

// TestWrapHardBreaksAnOverlongRun: a single rune wider than the limit must still
// be placed, one per line, rather than overflowing forever.
func TestWrapHardBreaksAnOverlongRun(t *testing.T) {
	f := loadTestFont(t)
	lines := f.Wrap("狐狸狐狸", 8) // a CJK glyph is ~12 px: wider than 8
	if len(lines) < 2 {
		t.Fatalf("expected a hard break, got %q", lines)
	}
	if strings.Join(lines, "") != "狐狸狐狸" {
		t.Errorf("chars lost: %q", lines)
	}
}

// TestWrapZeroWidthDisablesWrapping keeps the old behaviour available: some call
// sites want the paragraphs and their own layout.
func TestWrapZeroWidthDisablesWrapping(t *testing.T) {
	f := loadTestFont(t)
	lines := f.Wrap("a\nb", 0)
	if len(lines) != 2 || lines[0] != "a" || lines[1] != "b" {
		t.Fatalf("got %q", lines)
	}
}

// TestMeasureBlockAgreesWithWrap: the height a layout reserves must match what
// drawing uses, or a wrapped label overlaps the widget under it.
func TestMeasureBlockAgreesWithWrap(t *testing.T) {
	f := loadTestFont(t)
	s := strings.Repeat("宽字符换行", 8)
	lines := f.Wrap(s, 60)
	_, h := f.MeasureBlock(s, 60)
	if want := float64(len(lines)) * f.LineHeight(); h != want {
		t.Fatalf("MeasureBlock height %v, want %v for %d lines", h, want, len(lines))
	}
}

// TestSpansWrapAsOneBlock: the span boundary must not act as a break opportunity.
// Two spans "狐" + "狸" wrapped at 20 px fit on one line; six fit two by three.
func TestSpansWrapAsOneBlock(t *testing.T) {
	f := loadTestFont(t)
	spans := []Span{Styled("狐狸狐狸", nil), Styled("狐狸狐狸", nil)}
	lines := f.SpanLines(spans, 1000)
	if lines != 1 {
		t.Fatalf("wide limit: %d lines, want 1", lines)
	}
	narrow := f.SpanLines(spans, 30)
	if narrow < 2 {
		t.Fatalf("narrow limit: %d lines, want several", narrow)
	}
}

// TestMissingReportsUncoveredRunes is what makes a tofu box a bug report: the
// engine can say which runes the shipped subset does not carry.
func TestMissingReportsUncoveredRunes(t *testing.T) {
	f := loadTestFont(t)
	if got := f.Missing("狐狸"); len(got) != 0 {
		t.Fatalf("common Chinese reported missing: %q", string(got))
	}
	// A private-use and a rare CJK extension character: the subset cannot have them.
	odd := "\uE000\u20BB7"
	got := f.Missing("狐" + odd + "\n")
	if len(got) != 2 {
		t.Fatalf("Missing(%q) = %q, want the two odd runes", odd, string(got))
	}
}

// TestHasAgreesWithMissing keeps the two answers from drifting apart.
func TestHasAgreesWithMissing(t *testing.T) {
	f := loadTestFont(t)
	for _, r := range "狐狸abc 123，。" {
		if !f.Has(r) {
			t.Errorf("Has(%q) = false on a subset that should carry it", r)
		}
		if len(f.Missing(string(r))) != 0 {
			t.Errorf("Missing(%q) disagrees with Has", r)
		}
	}
}

// TestChainFallsBackToASecondFace: a rune the primary lacks is covered by the
// fallback, and the chain still says it is there.
func TestChainFallsBackToASecondFace(t *testing.T) {
	a := loadTestFont(t)
	b, err := LoadFile(fontPath, 12)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	chained, err := a.WithFallback(b)
	if err != nil {
		t.Fatalf("chain: %v", err)
	}
	if chained.Face() == nil {
		t.Fatal("chained font has no face")
	}
	if got := chained.Missing("狐狸"); len(got) != 0 {
		t.Fatalf("chain lost coverage: %q", string(got))
	}
	if chained.LineHeight() != a.LineHeight() {
		t.Errorf("chain changed line height: %v vs %v", chained.LineHeight(), a.LineHeight())
	}
}

// TestChainRejectsNoFaces guards the error path callers will hit on a stripped
// build where the font failed to load.
func TestChainRejectsNoFaces(t *testing.T) {
	if _, err := Chain(nil, nil); err != ErrNoFace {
		t.Fatalf("Chain(nil) = %v, want ErrNoFace", err)
	}
	if _, err := (*Font)(nil).WithFallback(nil); err != ErrNoFace {
		t.Fatalf("nil receiver must also report ErrNoFace, got %v", err)
	}
}

// TestChainOfOneCopies keeps the degenerate case cheap and independent.
func TestChainOfOneCopies(t *testing.T) {
	a := loadTestFont(t)
	c, err := Chain(a)
	if err != nil {
		t.Fatalf("chain: %v", err)
	}
	if c == a {
		t.Fatal("Chain returned the same pointer; a copy keeps the input usable")
	}
	if c.Size != a.Size || c.LineSpacing != a.LineSpacing {
		t.Fatalf("copy changed the metrics: %+v vs %+v", c, a)
	}
}

// TestNoLineStartsWithClosingMark: 「什么。」 must not become 「什么」+「。」.
// This is the bug the chat page showed first: a full stop alone on its own line.
func TestNoLineStartsWithClosingMark(t *testing.T) {
	f := loadTestFont(t)
	// 10 wide cells at 12 px per CJK glyph: 120 px fits ten glyphs exactly, so the
	// closing mark is the one that would spill.
	s := "一二三四五六七八九十句号在这里。"
	lines := f.Wrap(s, 120)
	if len(lines) < 2 {
		t.Fatalf("text did not wrap at all: %q", lines)
	}
	for i, ln := range lines {
		if r := []rune(ln); len(r) > 0 && isNoLineStart(r[0]) {
			t.Fatalf("line %d starts with the closing mark %q: %q", i, string(r[0]), lines)
		}
	}
	if strings.Join(lines, "") != s {
		t.Fatalf("the break lost characters:\n got %q\nwant %q", strings.Join(lines, ""), s)
	}
}

// TestNoLineEndsWithOpeningMark: an opening bracket must not be left dangling.
func TestNoLineEndsWithOpeningMark(t *testing.T) {
	f := loadTestFont(t)
	s := "他说（这是一段放在括号里的话，很长很长）。"
	lines := f.Wrap(s, 96)
	for i, ln := range lines {
		if r := []rune(ln); len(r) > 0 && isNoLineEnd(r[len(r)-1]) {
			t.Fatalf("line %d ends with the opening mark %q: %q", i, string(r[len(r)-1]), lines)
		}
	}
}

// TestKinsokuKeepsLinesInsideWidth: pushing a character down must never make a
// line wider than the caller's budget. Hanging punctuation would fail this, and
// every layout that trusts Wrap would then clip.
func TestKinsokuKeepsLinesInsideWidth(t *testing.T) {
	f := loadTestFont(t)
	s := strings.Repeat("狐狸说：「这就是全部了。」然后（很小心地）走开。", 6)
	const width = 130.0
	for i, ln := range f.Wrap(s, width) {
		if w, _ := f.Measure(ln); w > width+0.01 {
			t.Fatalf("line %d is %.1f wide, over the %.1f budget: %q", i, w, width, ln)
		}
	}
}
