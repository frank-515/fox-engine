package ui

// DialogueBox is the on-screen half of a conversation: a bottom bar with a
// portrait, a speaker, wrapped text and, when a node offers them, a stack of
// choice buttons.
//
// It is deliberately not a dialogue engine. It takes strings, it reports a click
// index, and it knows nothing about scripts, conditions or save files — pkg/dialogue
// owns those and imports nothing from here. That direction is what lets a game
// put its conversation in a different skin, or a test drive the box with three
// literals.
//
// Every part has a stable name, so the same click path works for a player, for a
// headless protocol request and for an agent reading a hierarchy dump:
//
//	dlg            the panel itself
//	dlg.portrait   the portrait sprite (hidden when there is no portrait)
//	dlg.speaker    the name line
//	dlg.text       the body, wrapped
//	dlg.next       the advance button, shown while there are no choices
//	dlg.choice.N   the Nth choice button, zero-based, in the order shown
//
// Choices are numbered after filtering, so index 0 is always the first button a
// player can actually press — the number an agent reads is the number it clicks.

import (
	"image"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

// Dialogue metrics. They are relative to the theme's padding so a skin can
// breathe, and fixed where the layout must not wobble between nodes.
const (
	dlgPortrait  = 40 // portrait square, logical pixels
	dlgSpeakerH  = 12 // the name line
	dlgBaseH     = 74 // height with text and no choices
	dlgChoiceH   = 17 // one choice row
	dlgGutter    = 6  // space between the portrait and the text column
	dlgNextW     = 56 // the advance button
	dlgNextH     = 14
	dlgTextLines = 3
)

// DialogueBox is one conversation bar. Build it once and keep it: showing a node
// reuses the same nodes, so a scene dump cannot accumulate dead ones.
type DialogueBox struct {
	root     *Node
	portrait *Node
	speaker  *Node
	body     *Node
	next     *Node
	choices  []*Node

	// Bottom is the box's bottom edge: the box grows upward when a node offers
	// choices, so the text does not jump around between nodes.
	bottom int
	left   int
	width  int

	// OnAdvance runs when the advance button is pressed.
	OnAdvance func()
	// OnChoose runs with the index of a pressed choice.
	OnChoose func(int)

	// art maps a portrait key to its image. A key with no art hides the portrait
	// instead of drawing an empty frame: a hollow box where a face should be reads
	// as a broken renderer in every screenshot, and the dialogue is the one screen
	// a player is guaranteed to look at.
	art map[string]*ebiten.Image

	shown bool
}

// NewDialogueBox builds a box whose bottom edge sits at bottom and whose width
// spans [left, left+width). The rect is recomputed on every Show, because the
// height depends on how many choices the node has.
func NewDialogueBox(left, bottom, width int) *DialogueBox {
	d := &DialogueBox{bottom: bottom, left: left, width: width}

	d.root = &Node{Kind: Panel, Name: "dlg", Hidden: true}
	d.portrait = &Node{Kind: Sprite, Name: "dlg.portrait", Hidden: true}
	d.speaker = &Node{Kind: Label, Name: "dlg.speaker"}
	d.body = &Node{Kind: Label, Name: "dlg.text", Wrap: true, MaxLines: dlgTextLines}
	// The arrow is "→", not "▸": the pixel face this engine ships has no glyph for
	// U+25B8, and a missing glyph draws a hollow box — a placeholder that reads as
	// a rendering bug in every screenshot of the box.
	d.next = NewButton("dlg.next", "继续 →", image.Rect(0, 0, dlgNextW, dlgNextH), func(*Node) {
		if d.OnAdvance != nil {
			d.OnAdvance()
		}
	})
	d.root.Children = []*Node{d.portrait, d.speaker, d.body, d.next}
	d.layout(0)
	return d
}

// SetPortrait gives a portrait key an image. Keys are the strings a dialogue node
// carries ("owl"), so the same content file works with and without art; call it
// before the first Show, and a key set later still takes effect on the next node.
func (d *DialogueBox) SetPortrait(key string, img *ebiten.Image) {
	if d.art == nil {
		d.art = map[string]*ebiten.Image{}
	}
	d.art[key] = img
}

// Node is the panel to add to a scene. It is a single child: the box clips and
// dresses itself.
func (d *DialogueBox) Node() *Node { return d.root }

// Visible reports whether the box is on screen.
func (d *DialogueBox) Visible() bool { return d.shown }

// Text is the body as currently set, for a test or a dump reader.
func (d *DialogueBox) Text() string { return d.body.Text }

// Speaker is the name line.
func (d *DialogueBox) Speaker() string { return d.speaker.Text }

// Show sets one node: who is talking, which portrait to draw (an empty string
// hides the sprite), the text and the choices.
//
// nil choices means "no choices yet"; an empty non-nil slice means "this node has
// choices but none are available", which is a different thing and shows nothing
// — the caller is expected to advance instead.
func (d *DialogueBox) Show(speaker, portrait string, text string, choices []string) {
	d.shown = true
	d.root.Hidden = false
	d.speaker.Text = speaker
	d.body.Text = text

	img, hasArt := d.art[portrait]
	if portrait == "" || !hasArt {
		d.portrait.Hidden = true
	} else {
		d.portrait.Hidden = false
		d.portrait.Src = img
		d.portrait.Hint = portrait
	}

	d.setChoices(choices)
	d.layout(len(choices))
}

// SetText updates only the body: the typewriter does this every tick and it must
// not rebuild the choice buttons, because that would steal the focus ring from
// under a keyboard player mid-node.
func (d *DialogueBox) SetText(text string) { d.body.Text = text }

// Hide removes the box.
func (d *DialogueBox) Hide() {
	d.shown = false
	d.root.Hidden = true
}

// Select highlights a choice without pressing it, so a keyboard-driven box and an
// agent-driven one leave the same trace.
func (d *DialogueBox) Select(i int) bool {
	if i < 0 || i >= len(d.choices) {
		return false
	}
	for j, c := range d.choices {
		c.Disabled = false
		if j == i {
			c.Value = 1 // a pressed look; the scene has no "armed" state for buttons
		} else {
			c.Value = 0
		}
	}
	return true
}

// setChoices rebuilds the button stack. The nodes are reused while the count
// stays the same, so pressing choice 1, then choice 1 of the next node, keeps
// focus and hover where a player left them.
func (d *DialogueBox) setChoices(choices []string) {
	for len(d.choices) < len(choices) {
		i := len(d.choices)
		n := NewButton("", "", image.Rectangle{}, nil)
		n.Name = choiceName(i)
		n.Press = func(*Node) {
			if d.OnChoose != nil {
				d.OnChoose(i)
			}
		}
		d.choices = append(d.choices, n)
		d.root.Children = append(d.root.Children, n)
	}
	for i, n := range d.choices {
		if i < len(choices) {
			n.Hidden = false
			n.Text = choices[i]
			n.Value = 0
		} else {
			n.Hidden = true
		}
	}
	d.next.Hidden = len(choices) > 0
}

// layout places everything. The body is the anchor: the box is as tall as the
// text needs plus the choice stack under it, and it grows upward from Bottom.
func (d *DialogueBox) layout(nChoices int) {
	h := dlgBaseH + nChoices*dlgChoiceH
	top := d.bottom - h
	d.root.Rect = image.Rect(d.left, top, d.left+d.width, d.bottom)

	pad := 8
	textLeft := pad
	if !d.portrait.Hidden {
		d.portrait.Rect = image.Rect(pad, pad, pad+dlgPortrait, pad+dlgPortrait)
		textLeft = pad + dlgPortrait + dlgGutter
	}
	d.speaker.Rect = image.Rect(textLeft, pad-2, d.width-pad, pad-2+dlgSpeakerH)
	d.body.Rect = image.Rect(textLeft, pad+dlgSpeakerH, d.width-pad, pad+dlgSpeakerH+dlgTextLines*13)
	d.next.Rect = image.Rect(d.width-pad-dlgNextW, h-pad-dlgNextH, d.width-pad, h-pad)

	// Choices sit under the text, full width, one row each, in the order they were
	// set: row k is choice k, which is what the protocol promises.
	y := d.body.Rect.Max.Y + 2
	row := 0
	for _, c := range d.choices {
		if c.Hidden {
			continue
		}
		c.Rect = image.Rect(pad, y+row*dlgChoiceH, d.width-pad, y+(row+1)*dlgChoiceH)
		row++
	}
}

func choiceName(i int) string {
	return "dlg.choice." + strconv.Itoa(i)
}

// Portrait wires a real image to the portrait slot. Until a game calls it the
// slot is an empty square with the sprite key as a tooltip, which is honest: the
// box never pretends to have art it does not.
func (d *DialogueBox) Portrait(img *ebiten.Image) {
	d.portrait.Src = img
	if img != nil {
		d.portrait.Hidden = false
	}
}
