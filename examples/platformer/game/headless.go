package game

// The platformer's headless bridge: conversations and widgets, exposed as the two
// optional interfaces pkg/headless looks for.
//
// The point of implementing them here, rather than in a test harness, is that the
// harness and the player then run the same code: `choose 1` calls the same
// dialogue.Runner method the mouse click does, and `ui` lists the same nodes the
// scene draws.

import (
	"fmt"
	"image"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/edit"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/inspect"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Dialogue is the current conversation as the protocol reports it.
func (w *World) Dialogue() headless.DialogueState {
	g := w.g
	if g.dlg == nil || !g.dlg.Open() {
		return headless.DialogueState{Open: false}
	}
	st := headless.DialogueState{
		Open:    true,
		Script:  g.dlg.Script(),
		Node:    g.dlg.NodeID(),
		Speaker: g.dlg.Speaker(),
		Text:    g.dlg.Text(),
		Typing:  g.dlg.Typing(),
	}
	if g.dlg.AtChoice() {
		for _, c := range g.dlg.Choices() {
			st.Choices = append(st.Choices, c.Text)
		}
	}
	return st
}

// DialogueTalk opens the conversation of the actor named by target, or the
// nearest one when target is empty.
//
// A named target exists because "walk to the owl" is a level of pathfinding this
// demo does not have, and a harness should not have to drive a fox across a pit
// to test a branch. Talking to a named actor still requires the fox to be able to
// reach it in the game's own sense — the reach check is the same one the E key
// uses — so the shortcut cannot teleport a conversation.
func (w *World) DialogueTalk(target string) error {
	g := w.g
	if g.dlg == nil {
		return fmt.Errorf("platformer: no dialogue loaded")
	}
	if g.dlg.Open() {
		return fmt.Errorf("platformer: %s is already open", g.dlg.Script())
	}
	if target == "" {
		// The E key is a no-op when nobody is close enough — a player who taps it
		// while running past a wall should not see an error. A protocol request is
		// different: "open a conversation" that opened nothing has to say so, or a
		// caller reads success and waits for a box that never appears.
		if err := g.talk(); err != nil {
			return err
		}
		if !g.dlg.Open() {
			return fmt.Errorf("platformer: nothing is close enough to talk to")
		}
		return nil
	}
	body := g.space.Body(g.player)
	if body == nil {
		return fmt.Errorf("platformer: the fox is not in the world")
	}
	a, ok := g.actorNear(target, body.Center(), 26)
	if !ok {
		return fmt.Errorf("platformer: %q is not within reach", target)
	}
	if a.script == "" {
		return fmt.Errorf("platformer: %q has nothing to say", target)
	}
	if err := g.dlg.Start(a.script); err != nil {
		return err
	}
	g.syncBox()
	return nil
}

// actorNear is nearestActor restricted to one name, so a target that exists but
// is far away reports "not within reach" rather than silently talking to a
// different actor.
func (g *game) actorNear(name string, at core.Vec2, reach float64) (storyActor, bool) {
	for _, a := range g.actors {
		if a.name != name {
			continue
		}
		if abs(a.rect().X+a.rect().W/2-at.X) <= reach+a.w/2 {
			return a, true
		}
		return a, false
	}
	return storyActor{}, false
}

// DialogueAdvance is the talk key.
func (w *World) DialogueAdvance() error {
	if w.g.dlg == nil {
		return fmt.Errorf("platformer: no dialogue loaded")
	}
	if !w.g.dlg.Open() {
		return fmt.Errorf("platformer: no conversation is open")
	}
	if err := w.g.dlg.Advance(); err != nil {
		return err
	}
	w.g.syncBox()
	return nil
}

// DialogueChoose picks a choice by index.
func (w *World) DialogueChoose(i int) error {
	if w.g.dlg == nil {
		return fmt.Errorf("platformer: no dialogue loaded")
	}
	if !w.g.dlg.Open() {
		return fmt.Errorf("platformer: no conversation is open")
	}
	if err := w.g.dlg.Choose(i); err != nil {
		return err
	}
	w.g.syncBox()
	return nil
}

// Inspect forwards the game's live state to the protocol's inspect/get/set/call
// verbs. The registry is built per call and its closures read the running game, so
// a write lands in the struct gameplay uses.
func (w *World) Inspect() *inspect.Registry { return w.g.Inspect() }

// Edits forwards the game's content documents to the protocol's edit family: the
// zones, the dialogue, the props — things a level editor would drag.
func (w *World) Edits() *edit.Set { return w.g.Edits() }

// UINodes dumps the story's widget tree: the dialogue box, its text and its
// choice buttons.
func (w *World) UINodes() []headless.UINode {
	// While paused, the screen is the pause menu, not the game's dialogue box: a
	// tool that asks "what can I click" must be told what is in front of the
	// player, and the dialogue box is behind the scrim.
	if w.g.pause != nil && w.g.pause.Paused() {
		return demohost.Nodes(w.g.pause.UIScene())
	}
	if w.g.ui == nil {
		return nil
	}
	return demohost.Nodes(w.g.ui)
}

// UIClick presses and releases at one point, one frame each, which is what the
// scene's edge detection expects.
func (w *World) UIClick(x, y float64) (string, error) {
	if w.g.pause != nil && w.g.pause.Paused() {
		return w.g.pause.Click(x, y)
	}
	if w.g.ui == nil {
		return "", fmt.Errorf("platformer: no UI layer")
	}
	p := image.Pt(int(x), int(y))
	hit := w.g.ui.Update(ui.Input{Mouse: p, Pressed: true, Down: true, Released: true})
	w.g.syncBox()
	if hit == nil {
		return "", nil
	}
	return hit.Name, nil
}

// UIHover moves the pointer without pressing.
func (w *World) UIHover(x, y float64) error {
	if w.g.pause != nil && w.g.pause.Paused() {
		return w.g.pause.Hover(x, y)
	}
	if w.g.ui == nil {
		return fmt.Errorf("platformer: no UI layer")
	}
	w.g.ui.Hover(x, y)
	return nil
}
