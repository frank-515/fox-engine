package game

// The story layer: a sign, an owl, a key, a locked door, and the data describing
// them.
//
// The line this file draws is the one P20 argued for: geometry stays procedural
// (a level is code, and a ramp's height is part of its collision), while anything
// that is *content* — what the owl says, which zone shakes the camera — is JSON,
// validated on load and never touched by the physics.
//
// Two engine packages meet here and do not know each other: pkg/dialogue runs the
// conversation graph, pkg/trigger watches rectangles. script.Env is the state both
// write, which is why "the owl noticed you have the key" and "the wind zone fires
// once" share one source of truth without either package importing the other.

import (
	_ "embed"
	"fmt"
	"image"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/dialogue"
	"github.com/frank-515/fox-engine/pkg/edit"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/physics"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/script"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/trigger"
	"github.com/frank-515/fox-engine/pkg/ui"
)

//go:embed content/dialogue.json
var dialogueJSON []byte

//go:embed content/zones.json
var zonesJSON []byte

//go:embed content/actors.json
var actorsJSON []byte

// FontPath is the pixel face the dialogue box lays out against. A missing file
// costs the box its glyphs, not its behaviour: the nodes keep their rectangles and
// names, which is what a click and a dump need.
const FontPath = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

// storyActor is one thing in the world that is not geometry: a sign, an owl, a
// key. Data, not a type per prop, so a level's story reads as a list.
type storyActor struct {
	name    string
	pos     core.Vec2
	w, h    float64
	script  string // conversation opened by E; empty for a pickup
	r, g, b uint8
}

// rect is the actor's world rectangle: what the fox has to reach and what the
// renderer draws.
func (a storyActor) rect() core.Rect { return core.R(a.pos.X, a.pos.Y, a.w, a.h) }

// actorsFor lists a level's props. Coordinates are world pixels, y is the top.
// actorsFor returns a level's props. They live in content/actors.json — props
// are content like the zones, not geometry — and the document editor can move one
// and save it back.
func actorsFor(level string) []storyActor {
	root, err := edit.Decode(actorsJSON)
	if err != nil {
		return nil
	}
	list, err := actorsFromTree(root, level)
	if err != nil {
		return nil
	}
	return list
}

// initStory loads the content, wires both runners to one environment and builds
// the box. Every failure here is a content bug, and a content bug is worth a
// startup error rather than a strange silence ten minutes in.
func (g *game) initStory() error {
	book, err := dialogue.LoadBook(dialogueJSON)
	if err != nil {
		return fmt.Errorf("platformer: dialogue: %w", err)
	}
	zones, err := trigger.Load(zonesJSON)
	if err != nil {
		return fmt.Errorf("platformer: zones: %w", err)
	}

	env := script.NewEnv()
	env.SetText("player", "小狐狸")

	// The save file's flags are the level's memory: a key already found, a wind
	// zone already fired. Loaded before either runner exists, so nothing fires
	// twice across a restart.
	for name, on := range g.save.Flags {
		env.SetFlag(name, on)
	}
	g.env = env

	h := script.HandlerFunc(g.storyAction)
	g.dlg = dialogue.NewRunner(book, env, h)
	g.dlg.SetCPS(38)
	g.dlg.MarkSeen(g.save.Seen)

	g.zones, err = trigger.New(env, zones, h)
	if err != nil {
		return fmt.Errorf("platformer: zones: %w", err)
	}
	g.actors = actorsFor(g.cur.name)

	if f, err := foxtext.LoadFile(FontPath, 12); err == nil {
		g.ui = ui.NewScene(viewW, viewH, ui.ThemeDark(), f.Face(), f.LineHeight())
	} else {
		log.Printf("platformer: dialogue font: %v", err)
		g.ui = ui.NewScene(viewW, viewH, ui.ThemeDark(), nil, 12)
	}
	g.box = ui.NewDialogueBox(6, viewH-4, viewW-12)
	// The content file names a portrait per node; the art lives here, so the same
	// dialogue.json works in a build that has no art (the frame simply hides).
	g.box.SetPortrait("owl", portrait("owl", dayPalette))
	g.box.OnAdvance = func() {
		if err := g.dlg.Advance(); err != nil {
			g.say(err.Error())
		}
		g.syncBox()
	}
	g.box.OnChoose = func(i int) {
		if err := g.dlg.Choose(i); err != nil {
			g.say(err.Error())
		}
		g.syncBox()
	}
	g.ui.Add(g.box.Node())
	return nil
}

// storyAction is the game's half of the script vocabulary. Engine-owned actions
// (set/unset/add/setvar) never reach here: script applies those itself, so a flag
// has exactly one writer.
func (g *game) storyAction(a script.Action) error {
	switch a.Do {
	case script.DoSay:
		g.say(a.Text)
	case script.DoSfx:
		// The platformer has no audio device; the note is the honest placeholder
		// and it is visible to a headless reader.
		g.say("♪ " + a.Text)
	case script.DoShake:
		g.shake(a.Num)
	case script.DoSpawn:
		g.puff()
	case script.DoGoto:
		g.pending = a.Text
	default:
		return fmt.Errorf("platformer: script action %q is not handled here", a.Do)
	}
	return nil
}

// say puts a line on the HUD for a few seconds: an aside, not a conversation.
func (g *game) say(text string) {
	g.note = text
	g.noteT = 3.0
}

// shake asks the camera for a small jolt. The camera keeps the stronger of two
// overlapping shakes, so a zone and a landing cannot cancel out.
func (g *game) shake(units float64) {
	if units <= 0 {
		units = 2
	}
	if cam, ok := g.rd.Camera().(*camera.Camera); ok {
		cam.Shake(units, 0.18)
	}
}

// syncBox pushes the runner's current node into the widget.
func (g *game) syncBox() {
	if g.box == nil || g.dlg == nil {
		return
	}
	if !g.dlg.Open() {
		g.box.Hide()
		return
	}
	var labels []string
	if g.dlg.AtChoice() {
		cs := g.dlg.Choices()
		labels = make([]string, len(cs))
		for i, c := range cs {
			labels[i] = c.Text
		}
	}
	g.box.Show(g.dlg.Speaker(), g.dlg.Portrait(), g.dlg.Text(), labels)
}

// talk opens the nearest conversation.
func (g *game) talk() error {
	body := g.space.Body(g.player)
	if body == nil {
		return nil
	}
	a, ok := g.nearestActor(body.Center(), 26)
	if !ok || a.script == "" {
		return nil
	}
	if err := g.dlg.Start(a.script); err != nil {
		return err
	}
	g.syncBox()
	return nil
}

// nearestActor finds the closest actor within reach of a point.
func (g *game) nearestActor(at core.Vec2, reach float64) (storyActor, bool) {
	best, bestD, found := storyActor{}, 0.0, false
	for _, a := range g.actors {
		if a.name == "key" && g.env != nil && g.env.Flag("hasKey") {
			continue // already picked up
		}
		d := abs(a.rect().X + a.rect().W/2 - at.X)
		if d > reach+a.w/2 {
			continue
		}
		if !found || d < bestD {
			best, bestD, found = a, d, true
		}
	}
	return best, found
}

// updateStory is the per-frame half: the typewriter, the zones, the pickup.
func (g *game) updateStory(dt float64) {
	if g.dlg == nil {
		return
	}
	if g.noteT > 0 {
		g.noteT -= dt
		if g.noteT <= 0 {
			g.note = ""
		}
	}
	if g.dlg.Open() {
		g.dlg.Reveal(dt)
		if g.box != nil {
			g.box.SetText(g.dlg.Text())
		}
		return
	}
	body := g.space.Body(g.player)
	if body == nil {
		return
	}

	// Zones take the fox's box. A zone fires on entry, not while standing in it,
	// so a gust does not repeat sixty times a second.
	if g.zones != nil {
		for _, line := range g.zones.Step(body.Rect).Errors {
			log.Printf("platformer: %s", line)
		}
	}

	// The key is a pickup, not a conversation: touching it sets the flag the door
	// reads.
	for _, a := range g.actors {
		if a.name != "key" || g.env.Flag("hasKey") {
			continue
		}
		if body.Rect.Intersects(a.rect()) {
			g.env.SetFlag("hasKey", true)
			g.save.Flags["hasKey"] = true
			g.say("拿到钥匙。")
			g.refreshDoor()
			g.persist()
		}
	}
}

// afterStory runs when a conversation closes: the door re-reads the flag, and a
// pending goto happens here, once, rather than in the middle of a line.
func (g *game) afterStory() {
	g.save.Seen = g.dlg.Seen()
	if g.pending != "" {
		next := g.pending
		g.pending = ""
		g.enterLevel(next)
		g.trans.SetCurrent(next)
		g.persist()
		return
	}
	g.refreshDoor()
	g.persist()
}

// refreshDoor makes the door solid while the fox has no key.
//
// A locked door is a wall, not a message: the fox walks into it and stops, and the
// line is a courtesy on top. A message-only door can be walked past mid-jump,
// which is exactly the kind of hole a player finds in ten seconds.
func (g *game) refreshDoor() {
	locked := g.cur.doorX > 0 && (g.env == nil || !g.env.Flag("hasKey"))
	if !locked {
		if g.doorBody != 0 {
			g.space.Remove(g.doorBody)
			g.doorBody = 0
		}
		return
	}
	if g.doorBody != 0 {
		return
	}
	g.doorBody = g.space.Add(physics.Body{
		Rect:  core.R(g.cur.doorX, 200, 6, 40),
		Layer: physics.Solid,
		Mask:  physics.Bit(physics.Player),
	})
}

// drawActors pushes the story props into the renderer so they sort with the
// terrain and the fox instead of floating above them.
func (g *game) drawActors() {
	for _, a := range g.actors {
		if a.name == "key" && g.env != nil && g.env.Flag("hasKey") {
			continue
		}
		g.rd.Push(render.Sprite{
			Name:  a.name,
			Image: g.white,
			Pos:   a.pos,
			Scale: core.Vec2{X: a.w, Y: a.h},
			Color: tint(a.r, a.g, a.b),
			SortY: a.pos.Y + a.h,
		})
	}
	if g.cur.doorX > 0 {
		open := g.env != nil && g.env.Flag("hasKey")
		c := [3]uint8{96, 74, 58}
		if open {
			c = [3]uint8{150, 196, 120}
		}
		g.rd.Push(render.Sprite{
			Name:  "door",
			Image: g.white,
			Pos:   core.Vec2{X: g.cur.doorX, Y: 200},
			Scale: core.Vec2{X: 6, Y: 40},
			Color: tint(c[0], c[1], c[2]),
			SortY: 240,
		})
	}
}

// storyModule owns the UI half: it feeds the scene one frame of intent (from the
// device in a window, from the protocol in a headless host) and draws it last.
type storyModule struct{ g *game }

func (s *storyModule) Name() string  { return "game.story" }
func (s *storyModule) Priority() int { return 650 }

func (s *storyModule) Update(c *engine.Ctx) {
	g := s.g
	if g.pause != nil && g.pause.Paused() {
		return
	}
	if g.ui == nil || !g.devices {
		return
	}
	mx, my := c.Screen.ToLogical(ebiten.CursorPosition())
	g.ui.Update(ui.Input{
		Mouse:    image.Pt(mx, my),
		Down:     ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		Pressed:  inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		Released: inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
	})
	g.syncBox()
}

func (s *storyModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if s.g.ui != nil && s.g.box != nil && s.g.box.Visible() {
		s.g.ui.Draw(dst)
	}
}

// tint is the colour scale that turns the 1x1 white texture into a flat colour:
// the texture is white, so the scale *is* the colour.
func tint(r, g, b uint8) ebiten.ColorScale {
	var cs ebiten.ColorScale
	cs.Scale(float32(r)/255, float32(g)/255, float32(b)/255, 1)
	return cs
}

// noteOrHint is the single HUD line, chosen so two messages never overlap.
func (g *game) noteOrHint() string {
	if g.note != "" {
		return g.note
	}
	if g.dlg != nil && g.dlg.Open() {
		return ""
	}
	if g.env != nil && g.env.Flag("hasKey") {
		return "门开了：往东走"
	}
	return "E 交谈 · 北边高台有钥匙"
}
