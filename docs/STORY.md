# Writing the story: events, zones, script, dialogue

Four packages that a game uses to *say something*: `pkg/anim` fires events on
frames and blends clips, `pkg/trigger` fires actions when the player walks into
a rectangle, `pkg/script` is the little action language both share, and
`pkg/dialogue` is the conversation graph. The platformer demo is the worked
example (`examples/platformer/game/{story.go,content/*.json}`).

Design rationale is in [DECISIONS.md](DECISIONS.md) §24 (D-254…D-263). This
page is how to *use* it.

---

## 1. Animation events

An event is a name and an argument pinned to a frame of a clip:

```go
set := anim.Set{
    "attack": {Frames: 6, Speed: 12, Loop: false, Events: []anim.Event{
        {Frame: 2, Name: "hit",   Arg: "6"},      // damage 6, at the contact frame
        {Frame: 2, Name: "sfx",   Arg: "slash"},
        {Frame: 4, Name: "spawn", Arg: "spark:12,8"},
    }},
}
if err := set.Validate(); err != nil { /* every content error, not the first */ }
```

- `Clip.AtArg` / `eventsBetween` guarantee **the same event sequence at 30 and 60
  fps**: an event fires once, on the first frame whose clip time passes it.
- Two events with the same name on the same frame fire **once** (`hit` at frame 2
  is one hit, not two halves of one).
- An event carries `Track` (which mixer layer produced it) so a game can decide
  that a layer-1 "footstep" is quieter than layer-0.
- Events are *returned*, never dispatched by the package: the game decides what
  `hit` means. The demo reads them in `storyAction`.

**Args, not maps.** `Arg string` and parse at the call site. A
`map[string]any` here means every producer and consumer has to agree on key
spellings at runtime with no compiler help — the exact trap the snapshot work
removed elsewhere.

## 2. Blending

`anim.Mixer` layers clips with weights:

```go
m := anim.NewMixer(set)
m.Play("idle", 0)                 // base track
m.Fade("run", anim.Fade{Seconds: 0.12})   // crossfade base
m.Queue("jump")                   // starts when the current clip ends
m.Layer("fx", "spark", 1, 0.5)    // additive-ish second layer at weight 0.5
m.Blend1D(speed, 0, 60, "walk", "run")    // pick by a scalar, not by if-chains
```

Rules worth knowing:

- **Default crossfade is 0 seconds.** A pixel-art fade is a ghost: two silhouettes
  at 50% opacity read as a third, wrong sprite. Fade when the art is smooth, not
  by default.
- **The outgoing track stops emitting events** the moment a fade starts. A half-
  faded sword swing must not land a hit.
- Weights are complementary; `SetLayerWeight` clamps to `[0,1]`.
- The mixer `Sample`s a pose; it does not know about `pkg/render`. The demo turns
  the sample into a frame index.

## 3. Zones (triggers)

`content/zones.json`:

```json
{"zones": [
  {"id": "hills_wind", "rect": [560,140,90,130], "once": true,
   "then": [{"op":"shake","arg":"3"}, {"op":"sfx","arg":"wind"}]},
  {"id": "cave_dark", "rect": [180,160,160,110], "once": true,
   "when": {"not": {"flag": "metOwl"}},
   "then": [{"op":"say","arg":"太黑了。"}]}
]}
```

- Zones fire on **entry**, not while standing inside — a gust must not repeat 60
  times a second. `Forget()` across a level change, or coming back re-fires
  everything.
- Evaluation order is **by id, alphabetically**. Map order in Go is randomised;
  two zones that both `set` the same flag must not depend on iteration luck.
- Errors are aggregated (`zone cave_shelf: unknown op "shak"`) so one typo does
  not hide the next.
- Loading is strict: unknown fields and trailing data are errors. A misspelled
  `"oncee"` should fail at load, not silently default to `false`.

## 4. The action language

`pkg/script` is deliberately not a VM. Nine ops:

| op | run by | meaning |
|---|---|---|
| `set` / `unset` | engine | write a flag |
| `add` | engine | add to a variable |
| `setvar` | engine | write a variable |
| `say` | game | HUD line |
| `spawn` | game | create something (`name:x,y`) |
| `goto` | game | change level |
| `sfx` | game | play a sound |
| `shake` | game | camera shake |

Conditions are only:

```json
{"flag":"hasKey"}                    {"not":{"flag":"metOwl"}}
{"var":"coins","cmp":"ge","n":10}    {"all":[{...},{...}]}
```

That is the whole grammar. No expressions, no user functions, no loops. The
moment a designer needs a loop, the answer is a new op in Go, where it is typed
and testable — not a stringly-typed language with no debugger.

`Timeline` handles "after 0.4 s, do this": `Step{After: 0.4, Then: [...]}` with
`Update(dt, env, handler)` returning fired steps.

## 5. Dialogue

`content/dialogue.json`:

```json
{"scripts": [{
  "id": "owl", "start": "hello",
  "nodes": [
    {"id":"hello","speaker":"老猫头鹰","portrait":"owl",
     "text":"{player}，你今天来得早。","next":"ask"},
    {"id":"ask","speaker":"老猫头鹰","text":"门又锁上了吗？",
     "choices":[
       {"text":"钥匙在我这儿。","next":"thanks","when":{"flag":"hasKey"}},
       {"text":"还没有。","next":"tale"},
       {"text":"再见。","next":""}]},
    {"id":"tale","speaker":"老猫头鹰","text":"去坡上看看。","set":["metOwl"],"next":""}
  ]}]}
```

- `{player}` is substituted from `Env` (text, var, or a flag → `yes`/`no`).
- A choice with `when` disappears when the condition is false; indices are
  re-numbered *after* filtering, so `dlg.choice.0` is always the first visible
  one.
- Typewriter: `DefaultCPS = 45` characters per second, counted in **runes** and
  in **visible** characters — state is "how much text the player can read", not
  "how many frames the timer has run".
- `Advance()` while typing completes the line and **stays on the node**;
  `Choose(i)` while typing still chooses. Choosing is not advancing, so an index
  never means two things depending on timing.
- `Next: ""` ends the script. `Seen` records which scripts were opened; a save
  remembers that, never the mid-line position.

## 6. The dialogue box

`pkg/ui.DialogueBox` is made of ordinary UI nodes, so it inherits theming,
hierarchy dumps and hit testing:

```
dlg              the panel (dark, 74 px base, grows upward)
dlg.portrait     optional 40×40 portrait — omitted when the key has no art
dlg.speaker      name line
dlg.text         wrapped body
dlg.next         "继续 →" button
dlg.choice.N     one per visible choice
```

`SetPortrait(key, img)` hides the slot instead of drawing an empty frame when
there is no portrait for that key — an empty box is a bug the player sees.

## 7. Driving it from a test or an agent

Headless (`go build ./cmd/fox-headless`, JSON lines):

```sh
{"cmd":"call","key":"world/player","value":"teleport","arg":"296,200"}
{"cmd":"talk","target":"owl"}      # or omit target: nearest
{"cmd":"advance"}
{"cmd":"ui"}                       # dlg.choice.0 … as rectangles
{"cmd":"choose","index":0}
```

MCP: `fox_headless_talk`, `fox_headless_advance`, `fox_headless_choose`.
The scene document gains `world.anim_events[]`, `world.zones{near,fired}` and
`world.dlg{open,script,node,speaker,text,typing,choices}` — so an agent can see a
conversation, not just the pixels.

`make headless-check` runs 137 checks including the whole run a player makes:
teleport onto the key → teleport past the exit → `level == "cave"`,
`clears == 1`.

## 8. Traps that cost real time

- **Ghost pixels from crossfade.** Default 0 (§2).
- **Events from the outgoing clip** landing hits after a fade (§2).
- **Map order** deciding which zone wins; sort by id (§3).
- **A zone that fires every frame** because it tests "inside" instead of "entered" (§3).
- **`choose` that means two things** depending on whether the typewriter is done (§5).
- **Glyphs the font does not have.** `▸`, `▶`, `⏎`, `»` all render as hollow
  boxes in the shipped CJK subset; `→` is there. Check with
  `pkg/text` before shipping a button label (§6).
- **Saving a mid-line position.** A save that remembers "12th character" reopens
  mid-sentence; remember only which scripts were seen (§5).
