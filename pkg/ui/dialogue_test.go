package ui

// The dialogue box exists so a conversation is a widget, not a special case: it
// must be clickable by name, grow upward for choices without moving its text, and
// hand back exactly the index a player sees.

import (
	"strconv"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func testBox() (*DialogueBox, *Scene) {
	d := NewDialogueBox(8, 260, 464)
	s := testScene()
	s.Add(d.Node())
	return d, s
}

func TestDialogueBoxIsHiddenUntilShown(t *testing.T) {
	d, s := testBox()
	if d.Visible() {
		t.Fatal("a new box is visible")
	}
	// Find only walks visible nodes, so a hidden panel is read, not searched.
	if !d.Node().Hidden {
		t.Fatal("the panel is not hidden under the name dlg")
	}
	d.Show("狐狸", "", "门是锁着的。", nil)
	if !d.Visible() || s.Find("dlg").Hidden {
		t.Fatal("Show did not reveal the panel")
	}
	if got := s.Find("dlg.text").Text; got != "门是锁着的。" {
		t.Fatalf("dlg.text = %q", got)
	}
}

// The box grows upward from a fixed bottom edge, and nothing hangs out of it: a
// choice that overflows the frame reads as a layout bug, and a box that grows
// downward walks off a 270-high screen.
func TestDialogueBoxGrowsUpwardAndContainsItsRows(t *testing.T) {
	d, s := testBox()
	d.Show("狐狸", "", "要去找钥匙吗？", nil)
	boxBefore := s.Abs(s.Find("dlg"))

	d.Show("狐狸", "", "要去找钥匙吗？", []string{"去找", "算了"})
	boxAfter := s.Abs(s.Find("dlg"))

	if boxAfter.Min.Y >= boxBefore.Min.Y {
		t.Errorf("box top went from %d to %d: it must grow upward", boxBefore.Min.Y, boxAfter.Min.Y)
	}
	if boxAfter.Max.Y != boxBefore.Max.Y {
		t.Errorf("box bottom moved from %d to %d", boxBefore.Max.Y, boxAfter.Max.Y)
	}
	body := s.Abs(s.Find("dlg.text"))
	if !body.In(boxAfter) {
		t.Errorf("body %v is outside the box %v", body, boxAfter)
	}
	for i := range 2 {
		r := s.Abs(s.Find("dlg.choice." + strconv.Itoa(i)))
		if !r.In(boxAfter) {
			t.Errorf("choice %d %v is outside the box %v", i, r, boxAfter)
		}
		if r.Min.Y < body.Max.Y {
			t.Errorf("choice %d at y=%d overlaps the body ending at %d", i, r.Min.Y, body.Max.Y)
		}
	}
}

func TestDialogueBoxChoicesAreNumberedInOrder(t *testing.T) {
	d, s := testBox()
	d.Show("狐狸", "", "要去找钥匙吗？", []string{"去找", "算了", "等等"})
	for i, want := range []string{"去找", "算了", "等等"} {
		n := s.Find("dlg.choice." + string(rune('0'+i)))
		if n == nil || n.Hidden {
			t.Fatalf("choice %d missing or hidden", i)
		}
		if n.Text != want {
			t.Errorf("choice %d = %q, want %q", i, n.Text, want)
		}
	}
	// Rows descend and do not overlap: a click between two rows hits neither.
	a, b := s.Abs(s.Find("dlg.choice.0")), s.Abs(s.Find("dlg.choice.1"))
	if a.Max.Y > b.Min.Y {
		t.Errorf("choice rows overlap: %v and %v", a, b)
	}
	// The advance button is hidden by then, so Find cannot see it: read the field.
	if !d.next.Hidden {
		t.Error("the advance button is still shown next to choices")
	}
}

// A node with fewer choices than the last one must hide the leftovers rather than
// leave stale buttons that an agent could still click.
func TestDialogueBoxShrinksItsChoiceStack(t *testing.T) {
	d, s := testBox()
	d.Show("狐狸", "", "a", []string{"一", "二", "三"})
	d.Show("狐狸", "", "b", []string{"只有这个"})
	for _, name := range []string{"dlg.choice.1", "dlg.choice.2"} {
		if n := s.Find(name); n != nil && !n.Hidden {
			t.Errorf("%s is still visible after shrinking", name)
		}
	}
	if n := s.Find("dlg.choice.0"); n.Hidden || n.Text != "只有这个" {
		t.Errorf("choice 0 = %+v", n)
	}
}

func TestDialogueBoxReportsTheChoiceIndex(t *testing.T) {
	d, s := testBox()
	var got []int
	d.OnChoose = func(i int) { got = append(got, i) }
	d.Show("狐狸", "", "要去找钥匙吗？", []string{"去找", "算了"})

	r := s.Find("dlg.choice.1").abs
	s.Click(float64(r.Min.X+2), float64(r.Min.Y+r.Dy()/2))
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("OnChoose got %v, want [1]", got)
	}
}

func TestDialogueBoxAdvanceButtonCallsBack(t *testing.T) {
	d, s := testBox()
	n := 0
	d.OnAdvance = func() { n++ }
	d.Show("狐狸", "", "门是锁着的。", nil)
	r := s.Find("dlg.next").abs
	s.Click(float64(r.Min.X+2), float64(r.Min.Y+2))
	if n != 1 {
		t.Fatalf("OnAdvance ran %d times", n)
	}
}

// The typewriter path must not rebuild buttons: a mid-line SetText would otherwise
// replace the node a keyboard player is focused on.
func TestDialogueBoxSetTextKeepsButtons(t *testing.T) {
	d, s := testBox()
	d.Show("狐狸", "", "要去找钥匙吗？", []string{"去找", "算了"})
	before := s.Find("dlg.choice.0")
	d.SetText("要去找钥")
	if after := s.Find("dlg.choice.0"); after != before {
		t.Error("SetText replaced the choice node")
	}
	if got := s.Find("dlg.text").Text; got != "要去找钥" {
		t.Errorf("dlg.text = %q", got)
	}
}

func TestDialogueBoxPortraitSlot(t *testing.T) {
	d, s := testBox()
	d.Show("狐狸", "", "hi", nil)
	if !d.portrait.Hidden {
		t.Error("portrait shown with an empty key")
	}
	// A key with no art stays hidden: a key is not a promise that an image exists,
	// and an empty frame where a face belongs is the least helpful placeholder.
	d.Show("狐狸", "fox_angry", "hi", nil)
	if !d.portrait.Hidden {
		t.Error("portrait shown for a key with no art")
	}

	d.SetPortrait("fox_angry", ebiten.NewImage(40, 40))
	d.Show("狐狸", "fox_angry", "hi", nil)
	if d.portrait.Hidden {
		t.Fatal("portrait hidden even though the key has art")
	}
	if d.portrait.Src == nil {
		t.Error("portrait has no image to draw")
	}
	if got := s.Find("dlg.portrait").Hint; got != "fox_angry" {
		t.Errorf("portrait hint = %q, want the key", got)
	}
}

func TestDialogueBoxSelectIsBounded(t *testing.T) {
	d, _ := testBox()
	d.Show("狐狸", "", "q", []string{"a", "b"})
	if !d.Select(1) {
		t.Fatal("Select(1) refused a valid index")
	}
	if d.Select(2) || d.Select(-1) {
		t.Fatal("Select accepted an out-of-range index")
	}
}

func TestDialogueBoxHierarchyNamesAreStable(t *testing.T) {
	d, _ := testBox()
	d.Show("狐狸", "p", "x", []string{"a"})
	var names []string
	var walk func(n *Node)
	walk = func(n *Node) {
		names = append(names, n.Name)
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(d.Node())
	joined := strings.Join(names, ",")
	for _, want := range []string{"dlg", "dlg.portrait", "dlg.speaker", "dlg.text", "dlg.next", "dlg.choice.0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%s missing from %q", want, joined)
		}
	}
}
