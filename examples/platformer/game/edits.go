package game

// The documents: what a level editor would drag, addressed by path.
//
// Three of them, and the line between them is the line P20 argued for:
//
//   - zones and dialogue are content files, so an edit can be saved back to the
//     file it came from;
//   - actors are props (a sign, an owl, a key), content too, saved to
//     content/actors.json;
//   - the level's blocks are geometry and stay in Go. There is no fourth document
//     for them on purpose: a ramp's height is part of its collision, and a file
//     that can disagree with the code that builds the physics is worse than no
//     editor at all.
//
// Every document's Validate is the game's own loader. A document cannot hold
// content the game would refuse at startup, so "the editor accepted it" and "the
// game runs it" mean the same thing.

import (
	"encoding/json"
	"fmt"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/dialogue"
	"github.com/frank-515/fox-engine/pkg/edit"
	"github.com/frank-515/fox-engine/pkg/script"
	"github.com/frank-515/fox-engine/pkg/trigger"
)

// contentPath is where saves land, relative to the repository root. The headless
// host and the window both run from there; the embedded copies are what a build
// with no files on disk still loads.
const (
	zonesPath    = "examples/platformer/game/content/zones.json"
	actorsPath   = "examples/platformer/game/content/actors.json"
	dialoguePath = "examples/platformer/game/content/dialogue.json"
)

// Edits implements headless.Editor: the documents this world exposes.
func (g *game) Edits() *edit.Set { return g.docs }

// initEdits builds the three documents. Called after initStory, because the
// apply hooks reuse the environment and handler it creates.
func (g *game) initEdits() error {
	set := edit.NewSet()

	zonesRoot, err := edit.Decode(zonesJSON)
	if err != nil {
		return fmt.Errorf("platformer: zones document: %w", err)
	}
	zd := edit.NewDoc("platformer/zones", "zones the fox can walk into: rect [x,y,w,h], once, when, then", zonesRoot)
	zd.File = zonesPath
	zd.Validate = func(root map[string]any) error {
		b, err := json.Marshal(root)
		if err != nil {
			return err
		}
		_, err = trigger.Load(b)
		return err
	}
	zd.Apply = func() error {
		b, err := json.Marshal(zd.Root)
		if err != nil {
			return err
		}
		return g.loadZones(b, true)
	}
	if err := set.Add(zd); err != nil {
		return err
	}

	dlgRoot, err := edit.Decode(dialogueJSON)
	if err != nil {
		return fmt.Errorf("platformer: dialogue document: %w", err)
	}
	dd := edit.NewDoc("platformer/dialogue", "conversations: scripts, nodes, choices, conditions", dlgRoot)
	dd.File = dialoguePath
	dd.Validate = func(root map[string]any) error {
		b, err := json.Marshal(root)
		if err != nil {
			return err
		}
		_, err = dialogue.LoadBook(b)
		return err
	}
	dd.Apply = func() error {
		b, err := json.Marshal(dd.Root)
		if err != nil {
			return err
		}
		return g.loadDialogue(b)
	}
	if err := set.Add(dd); err != nil {
		return err
	}

	actorsRoot, err := edit.Decode(actorsJSON)
	if err != nil {
		return fmt.Errorf("platformer: actors document: %w", err)
	}
	ad := edit.NewDoc("platformer/actors", "props per level: name, pos [x,y], size [w,h], script, tint [r,g,b]", actorsRoot)
	ad.File = actorsPath
	ad.Validate = func(root map[string]any) error {
		for _, level := range []string{"hills", "cave"} {
			if _, err := actorsFromTree(root, level); err != nil {
				return err
			}
		}
		return nil
	}
	ad.Apply = func() error {
		list, err := actorsFromTree(ad.Root, g.cur.name)
		if err != nil {
			return err
		}
		g.actors = list
		return nil
	}
	if err := set.Add(ad); err != nil {
		return err
	}

	g.docs = set
	g.actorsDoc, g.zonesDoc, g.dialogueDoc = ad, zd, dd
	return nil
}

// loadZones rebuilds the runner from edited JSON, keeping which zones already
// fired: widening a gust's rectangle must not replay the gust.
func (g *game) loadZones(b []byte, keep bool) error {
	zones, err := trigger.Load(b)
	if err != nil {
		return err
	}
	fired := []string(nil)
	if keep && g.zones != nil {
		fired = g.zones.FiredZone()
	}
	r, err := trigger.New(g.env, zones, script.HandlerFunc(g.storyAction))
	if err != nil {
		return err
	}
	r.Restore(fired)
	g.zones = r
	return nil
}

// loadDialogue rebuilds the book and the runner. A conversation open at the time
// is closed rather than continued: the node it was on may not exist any more, and
// "the line you were reading changed under you" is not a state to guess at.
func (g *game) loadDialogue(b []byte) error {
	book, err := dialogue.LoadBook(b)
	if err != nil {
		return err
	}
	var seen []string
	if g.dlg != nil {
		seen = g.dlg.Seen()
	}
	g.dlg = dialogue.NewRunner(book, g.env, script.HandlerFunc(g.storyAction))
	g.dlg.SetCPS(38)
	g.dlg.MarkSeen(seen)
	if g.box != nil {
		g.box.Hide()
	}
	return nil
}

// actorsFromTree reads one level's props out of the document. Errors name the
// entry, because "actors: bad value" in a 3-entry list is a needle.
func actorsFromTree(root map[string]any, level string) ([]storyActor, error) {
	levels, ok := root["levels"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("actors: no levels object")
	}
	raw, ok := levels[level]
	if !ok {
		return nil, fmt.Errorf("actors: no level %q; have %s", level, mapKeys(levels))
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("actors: %s is %T, want a list", level, raw)
	}
	out := make([]storyActor, 0, len(list))
	for i, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("actors: %s[%d] is %T, want an object", level, i, e)
		}
		a := storyActor{}
		a.name, _ = m["name"].(string)
		if a.name == "" {
			return nil, fmt.Errorf("actors: %s[%d] has no name", level, i)
		}
		pos, err := numbers(m["pos"], 2)
		if err != nil {
			return nil, fmt.Errorf("actors: %s[%d].pos: %w", level, i, err)
		}
		size, err := numbers(m["size"], 2)
		if err != nil {
			return nil, fmt.Errorf("actors: %s[%d].size: %w", level, i, err)
		}
		tint, err := numbers(m["tint"], 3)
		if err != nil {
			return nil, fmt.Errorf("actors: %s[%d].tint: %w", level, i, err)
		}
		a.script, _ = m["script"].(string)
		a.pos = core.Vec2{X: pos[0], Y: pos[1]}
		a.w, a.h = size[0], size[1]
		a.r, a.g, a.b = uint8(tint[0]), uint8(tint[1]), uint8(tint[2])
		out = append(out, a)
	}
	return out, nil
}

func numbers(v any, n int) ([]float64, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("is %T, want %d numbers", v, n)
	}
	if len(list) != n {
		return nil, fmt.Errorf("has %d numbers, want %d", len(list), n)
	}
	out := make([]float64, n)
	for i, e := range list {
		f, ok := e.(float64)
		if !ok {
			return nil, fmt.Errorf("element %d is %T, want a number", i, e)
		}
		out[i] = f
	}
	return out, nil
}

func mapKeys(m map[string]any) string {
	out := ""
	for k := range m {
		if out != "" {
			out += ", "
		}
		out += k
	}
	return out
}

// The F3 sections. They answer "why is it doing that" without a debugger: where
// the fox is, which zone it stands in, which props exist, and which documents have
// unsaved edits.

func (g *game) debugWorld() []string {
	body := g.space.Body(g.player)
	pos := core.Vec2{}
	vel := core.Vec2{}
	if body != nil {
		pos, vel = core.Vec2{X: body.X, Y: body.Y}, body.Vel
	}
	return []string{
		fmt.Sprintf("level %s  clears %d  deaths %d", g.cur.name, g.clears, g.save.Deaths),
		fmt.Sprintf("fox   %.1f,%.1f  vel %.1f,%.1f", pos.X, pos.Y, vel.X, vel.Y),
		fmt.Sprintf("bodies %d  grounded %v", g.space.Len(), g.ground),
	}
}

func (g *game) debugZones() []string {
	if g.zones == nil {
		return []string{"none"}
	}
	return []string{
		fmt.Sprintf("inside %v", g.zones.Inside()),
		fmt.Sprintf("fired  %v", g.zones.FiredZone()),
	}
}

func (g *game) debugActors() []string {
	out := make([]string, 0, len(g.actors))
	for _, a := range g.actors {
		out = append(out, fmt.Sprintf("%-10s %.0f,%.0f %s", a.name, a.pos.X, a.pos.Y, a.script))
	}
	return out
}

func (g *game) debugDocs() []string {
	if g.docs == nil {
		return []string{"none"}
	}
	out := make([]string, 0, g.docs.Len())
	for _, d := range g.docs.Infos() {
		state := "clean"
		if d.Dirty {
			state = "DIRTY"
		}
		out = append(out, fmt.Sprintf("%-20s %s", d.ID, state))
	}
	return out
}
