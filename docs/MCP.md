# The MCP bridge: letting an AI work on this engine

Fox Engine ships a Model Context Protocol (MCP) server, `cmd/fox-mcp`. It is not
part of the engine and nothing in `pkg/` depends on it; it is a workbench that
lets an AI assistant do the things a developer does while working on the engine.

The design rule is one sentence: **no arbitrary shell**. Instead the server
offers a closed set of verbs that form a loop an AI can actually close:

```
read the code  ->  write the change  ->  build and test  ->  look at a frame
     fox_read         fox_write           fox_go            fox_frame
```

That last step is the point. A chat model cannot watch a window, so without it
every rendering change is guesswork. `fox_frame` runs the demo for one frame,
reads the framebuffer back, and returns the PNG as an image content block — the
model sees the same picture a human would.

## Why the protocol is hand-written

The MCP wire format is JSON-RPC 2.0 over newline-delimited JSON: five message
shapes and a handful of error codes. Writing it took `internal/mcpserver/protocol.go`
about a hundred lines, versus a dependency whose API we would have to track. The
project rule is "no dependency we cannot justify", so the ~100 lines win. If the
protocol grows features we need (resources, prompts, sampling), this decision is
worth revisiting.

## Running it

```bash
make mcp                      # go run ./cmd/fox-mcp, serving the current directory
go run ./cmd/fox-mcp --root . # explicit root
go build -o dist/fox-mcp ./cmd/fox-mcp && ./dist/fox-mcp --root .
```

Rules that matter:

- **stdout is the protocol.** Everything the server logs goes to stderr. If you
  add a `fmt.Println` anywhere in `internal/mcpserver`, clients will see a
  malformed message.
- **`CGO_ENABLED=0`.** The Makefile exports it; hand-run commands should too, for
  the linker reason explained in the Makefile comment.
- The root must be a directory; every path a tool touches is confined to it.

## Wiring it into a client

The repository ships a `.mcp.json` for clients that read that file from the
project root (Claude Code, for instance):

```json
{
  "mcpServers": {
    "fox-engine": {
      "command": "go",
      "args": ["run", "./cmd/fox-mcp"],
      "env": { "CGO_ENABLED": "0" }
    }
  }
}
```

For a client that stores servers in its own settings (Claude Desktop, IDE
plugins), copy the same `command` / `args` / `env` triple into its config. A
built binary avoids recompiling on every start:

```json
{ "command": "/absolute/path/to/fox-engine/dist/fox-mcp",
  "args": ["--root", "/absolute/path/to/fox-engine"] }
```

`fox_status` is the first call to make in a new session: it returns the module
path, the git state, the tools grouped by provider and the declared tasks —
enough to orient without guessing.

## The tools

50 tools in 11 providers. `fox_status` prints exactly this grouping, so
an agent can rediscover it at runtime instead of trusting a stale list.

| Provider | Tool | What it does | Notable arguments |
| --- | --- | --- | --- |
| status | `fox_status` | Module, git describe/log/status, Go version, packages, tools per provider, declared tasks | — |
| repo | `fox_tree` | Directory listing with sizes; skips `.git`, `dist`, `node_modules`, `bin` | `path`, `depth` (1–6, default 2) |
| repo | `fox_read` | Text file with line numbers and a window | `path`, `startLine`, `maxLines` (default 400, 2 MB cap) |
| repo | `fox_stat` | Kind, size, mode, mtime, entry count — look before you read | `path` |
| repo | `fox_grep` | Regex search across the tree | `pattern`, `glob`, `ignoreCase`, `maxResults` (default 80) |
| repo | `fox_symbol` | Go declarations by name: function signatures (bodies never printed), types, consts, vars; methods match their receiver's type too | `name`, `kind` (`any`/`func`/`type`/`const`/`var`), `tests`, `maxResults` |
| repo | `fox_todo` | TODO / FIXME / XXX / HACK markers with counts — the repository's own backlog | `glob`, `maxResults` |
| edit | `fox_write` | Create or overwrite a whole file (creates directories) | `path`, `content` |
| edit | `fox_apply` | Up to 32 search-and-replace edits, validated before anything is written | `edits[]{path, find, replace, expect}` |
| build | `fox_go` | Closed set of Go tasks | `task`: `build`, `vet`, `test`, `test-race`, `test-verbose`, `bench`, `tidy`, `fmt-check`, `fmt`; `packages` |
| build | `fox_deps` | Direct vs indirect requirements from `go.mod`, module-graph size | — |
| git | `fox_git` | Read-only git | `action`: `status`, `log`, `diff`, `describe`, `show`, `branch`; `args` |
| docs | `fox_docs` | Search PLAN / DECISIONS / ADRs / CHANGELOG / README, reports the nearest heading | `query`, `maxResults` |
| demo | `fox_frame` | Render one frame of `examples/topdown`, return the PNG | `frames` (default 45) |
| demo | `fox_zoom` | Crop a rectangle of the canvas and magnify it by an integer factor | `x`, `y`, `w`, `h`, `scale` (1–8) |
| demo | `fox_pixels` | Dominant colours with their share, plus exact colours at sample points | `points` (`[[x,y],…]`), `top` |
| demo | `fox_scene` | The same frame as text: camera, counters, timings, draw order, raw JSON | `frames`, `limit` |
| headless | `fox_headless_start` | Launch `cmd/fox-headless` (one session at a time; rebuilds when the tree is newer than the binary) | `game` (`platformer`/`topdown`/`uilab`/`enchant`/`diorama`), `auto`, `hud`, `overlay`, `assets`, `rebuild`, `tps`, `bag`, `set`, `theme` |
| headless | `fox_headless_step` | Advance n frames as fast as the machine allows | `n` |
| headless | `fox_headless_input` | Hold or release an action | `action`, `down` |
| headless | `fox_headless_press` | Queue a tap: held for the next step's first frame only | `action` |
| headless | `fox_headless_hold` | Press, step n frames, release | `action`, `frames` |
| headless | `fox_headless_overlay` | The F1/F3 debug panel as text: timings, and with details on the sections the game registered. No args reads it | `visible`, `details` |
| headless | `fox_headless_state` | The game's own JSON snapshot (camera, player, counters) | — |
| headless | `fox_headless_sprites` | The last frame's draw list: name, layer, position, culled | `limit`, `all` |
| headless | `fox_headless_hierarchy` | Camera, layer roll-up and the nodes in draw order (world + screen rects) | — |
| headless | `fox_headless_pick` | Canvas point → names, topmost first; culled nodes are not pickable | `x`, `y`, `limit` |
| headless | `fox_headless_ui` | The widget layer as a tree: name, kind, parent, depth, canvas rect, state, scroll, focus and hover | `limit`, `json` |
| headless | `fox_headless_click` | Click a canvas point, report the widget that took it and its new value, step one frame | `x`, `y` |
| headless | `fox_headless_hover` | Move the pointer without pressing (highlight lands in the frame) | `x`, `y` |
| headless | `fox_headless_drag` | Press at one point, move, release at another; report what took the drop | `x`, `y`, `x2`, `y2` |
| headless | `fox_headless_scroll` | Turn the wheel at a point (positive scrolls down), report the list and its new offset | `x`, `y`, `dy` |
| headless | `fox_headless_shot` | Run a tape (`step`/`press`/`hold`/`input`), then grab that frame; optional nearest-neighbour clip | `script`, `clip`, `path`, `inline` |
| headless | `fox_headless_diff` | Compare the current frame against a PNG on disk; optionally write a red-marked diff | `path`, `out` |
| headless | `fox_headless_frame` | Grab a frame, default inline as a PNG image block | `path`, `inline` |
| headless | `fox_headless_type` | Type into whatever holds focus: the only way to fill a text field or chat box | `text` |
| headless | `fox_headless_talk` | Start the conversation the talk key would start: the nearest speaker, or the named one | `target` |
| headless | `fox_headless_advance` | The talk key again: finish the typewriter, then the next node | — |
| headless | `fox_headless_choose` | Answer the current node by 0-based choice index | `index` |
| headless | `fox_inspect` | The world's own objects and fields with live values; set/call/undo work across commands (documents live in fox_edit) | `verb` (`tree`/`paths`/`get`/`set`/`call`/`undo`), `key`, `value`, `arg` |
| headless | `fox_edit` | Read and write the running game's content documents by path; refused edits change nothing | `verb` (`list`/`get`/`set`/`insert`/`delete`/`save`/`revert`/`json`), `doc`, `path`, `value`, `index` |
| crash | `fox_crash` | Recent crash bundles under `dist/crash`, newest first: panic, phase, saved scene/frame, last commands | `limit` |
| shader | `fox_shader` | The Kage library as data: `list` (every program with its uniforms and compile state), `get` (one program's full source), `compile` (run a file through the real compiler and report the Kage error), `check` (compile all built-ins). Needs no running game | `action`, `name`, `path` |
| headless | `fox_headless_actions` | The action names this game exposes | — |
| headless | `fox_anim` | The animation state machine: current node, how far through, every parameter, the blended samples, the node list, the arrows and the last transitions. Read; `key`/`value` writes a parameter (numbers and `true`/`false` by declaration, anything else for a trigger) and steps one frame so the arrow fires | `key`, `value`, `step` |
| headless | `fox_headless_reset` | Rebuild the world at frame 0 | — |
| headless | `fox_headless_status` | Session state: pid, frame, steps, queued commands, stderr tail | — |
| headless | `fox_headless_stop` | `quit`, then kill after 5 s if the host is stuck | — |
| tasks | `fox_tasks` | List the commands declared in `mcp/tasks.json` | — |
| tasks | `fox_task` | Run one declared command by name | `name`, `args` |

Design details worth knowing:

- **`fox_go` reports a failing build as a tool error** (`isError: true`) while
  still returning the compiler output, so the model sees both the failure and
  the reason. Output is trimmed head-and-tail, not from the middle.
- **`fox_git` is read-only by construction.** Actions are a whitelist, flags are
  whitelisted per action, and every extra argument must match
  `^[A-Za-z0-9._~/^:@=-]{1,60}$`. `-1` style numeric limits are allowed so
  `git log -1` works. There is no path to `git commit`, `git push` or a shell.
- **Writes refuse `.git`.** Committing is the human's decision; the server does
  not stage or commit anything.
- **`fox_apply` is transactional.** Every edit in the call is checked first —
  file exists, the `find` text is present, the occurrence count matches `expect`
  — and only then is anything written. A rejected batch leaves the tree exactly
  as it was, which is what makes it safe for an agent to send a dozen edits at
  once. `expect` defaults to 1; pass `0` to mean "any number".
- **`fox_symbol` parses, it does not grep.** It walks the packages with
  `go/parser`, so a function listing is the real signature with the body removed,
  and a broken file mid-edit is skipped instead of producing nonsense.
- Every tool has a 180 s deadline, and a panicking handler cannot take the
  server down: `recover` turns it into a tool error.
- **The headless tools are a proxy, not an in-process copy.** `fox_headless_*`
  speaks the line protocol of a separate `cmd/fox-headless` process, so the
  windowed demo and the scripted demo run the same code and the AI drives the
  same build a human would. See [HEADLESS.md](HEADLESS.md) for the protocol, the
  paths, and the 25 acceptance checks.

## Extending the bridge

Two ways in, one for data and one for code. Both are additive: neither touches
the protocol layer.

### 1. Declared tasks (`mcp/tasks.json`)

Anything beyond build/test that the project needs — asset packing, codegen, a
benchmark sweep — is a task, not a new tool:

```json
{
  "tasks": [
    {
      "name": "shot",
      "description": "Render one frame into dist/capture/.",
      "command": ["make", "shot"],
      "env": { "FOX_CAPTURE_FRAME": "45" },
      "timeoutSeconds": 120
    }
  ]
}
```

Rules, all enforced in `loadTasks`:

- `name` is `^[a-z][a-z0-9_-]{0,31}$`.
- `command` is an argv array, never a shell string, and `command[0]` must be one
  of `go`, `gofmt`, `make`, `git`, `golangci-lint`, `staticcheck`. Adding a
  binary is a deliberate edit to `taskBinaries` in the server.
- `timeoutSeconds` is 0–300; 0 means the default of 120.
- Extra arguments passed to `fox_task` must match `^[A-Za-z0-9._/:=@%,+-]{1,120}$`.

Declared today: `shot`, `shot-pak`, `shot-fx`, `shot-menu`, `check`, `bench-render`,
`lint`, `atlas`, `pak`. `shot-menu` sets `FOX_MENU=1`, which opens the pause menu at
startup so `fox_frame` can show the UI layer without anyone pressing F3. `shot-fx` is the phase 5 one: it waits for a frame with a live
hitstop, sparks and a damage number (`FOX_CAPTURE_ON=impact`) and turns the HUD
panel off (`FOX_HUD=0`), so the picture shows the game rather than the panel over
it.
Every one of them exits on its own — `shot-pak` renders a frame and quits, it does
not open a window and wait for a human to close it. The asset pipeline is therefore drivable from the bridge without a
single line of Go in the server: `fox_task{"name":"atlas"}` re-packs the sheet,
`fox_task{"name":"pak"}` rebuilds the container, `fox_frame` shows the result.

The manifest is re-read on every call, so an agent can add a task with
`fox_write` and run it on the next call — no restart. That is the whole
data-driven extension story, and it is why the server never needs a shell.

### 2. A new provider (Go)

A tool that needs real logic becomes a `Provider`:

```go
type Provider interface {
	Name() string      // groups tools in fox_status
	Tools() []*Tool    // definitions; handlers live on *Server or your own type
}
```

Add one method set, then list it in `Server.providers()`:

```go
func (s *Server) providers() []Provider {
	return []Provider{
		&statusProvider{s}, &repoProvider{s}, &editProvider{s},
		&buildProvider{s}, &gitProvider{s}, &docsProvider{s},
		&demoProvider{s}, &taskProvider{s},
		&myAtlasProvider{s}, // <- new
	}
}
```

`registerTool` rejects a duplicate name, a nil schema or a nil handler at
startup, so a mistake in a provider fails loudly on launch rather than when a
model happens to call it. Tool schemas are plain `map[string]any` built with
`objSchema` / `strProp` / `intProp` / `boolProp`, which keeps `tools/list`
output honest without a reflection layer.

## The capture contract

`fox_frame` and `fox_scene` shell out to:

```bash
FOX_CAPTURE=<tmpdir> FOX_CAPTURE_FRAME=<n> FOX_AUTO=run go run ./examples/topdown
```

The demo reads its art from `examples/topdown/assets/manifest.json`. To capture
the packed build instead, set `FOX_PAK=dist/game.pak` in the server's environment
(or run the `shot-pak` task): the demo treats the environment as the default for
its flags precisely so a bridge that can only pass environment can still choose
the source. `FOX_ASSETS` and `FOX_NO_HOT` work the same way.

`FOX_AUTO` drives the fox without a keyboard: `walk` only walks (a frame that
proves the wall stops it), `run` walks and shoots (a frame that proves contact
events destroy crates). The demo defaults to no driver at all, so a human running
`make run` still plays it by hand.

The demo writes `<tmpdir>/frame.png` and `<tmpdir>/scene.json` and exits. Both
files together are the contract between `internal/demohost/capture.go` and
`internal/mcpserver/tools_demo.go`; `sceneDump` and `sceneFile` are the same
struct written twice on purpose, because the server must not import the demo
(the layering test forbids it).

```
frame               which frame was captured
screen{w,h,scale}   logical size and integer scale
camera{pos,zoom,view}
renderer{queued,drawn,culled}
stats{fps,fixedMs,updateMs,drawMs,presentMs,steps}
clock{alpha,elapsed}
world{player,crates,hits,entities,bodies,bullets,contacts,destroyed,assets,reloads,
      particles,numbers,hitstopMs,deaths,damage,audio,ui}
sprites[]{name,layer,sortY,pos,bounds,culled}
```

Renaming any of those keys is a breaking change to the tools' output. Adding is
not: `world.entities`, `bodies`, `bullets`, `contacts` and `destroyed` arrived in
phase 3, `assets` and `reloads` in phase 4, and `particles`, `numbers`,
`hitstopMs`, `deaths`, `damage` and `audio` in phase 5, and `ui` (the pause menu
state, `"closed"` or `"open 0/3"`) in phase 5.5. `sceneFile` on the server
side ignores what it does not use.

Two behaviours in that pipeline are deliberate:

- A capture waits for both the requested frame count **and one second of game
  clock** before writing. Ebiten's measured FPS is nonsense in the first frames,
  and `pkg/engine/stats.go` ignores sub-millisecond deltas for the same reason —
  without those two guards a capture reported `fps 247763`.
- **Phase 5 can wait for a moment instead of a frame number.** `FOX_CAPTURE_ON=impact`
  holds the shutter until a frame where a hitstop is live *and* sparks *and* a
  floating number exist (falling back to `frame > 4×n`). A hitstop slows the world
  down, so "frame 118" is not the same moment twice in a row: two identical runs of
  `make shot-fx` landed on frames 66 and 73. `make shot-fx` also sets `FOX_HUD=0`,
  because the HUD panel sits over the middle of a 480×270 canvas — the same picture
  is used by `fox_zoom` and by a vision model.
- `sprites` is the resolved draw order, not the push order, so `fox_scene` is how
  you check that depth sorting still does what ADR-0002 says. Names come from
  `render.Sprite.Name`; the demo labels its sprites `fox`, `crate` and `moss`.

## Verifying the bridge end to end

```bash
go build -o /tmp/fox-mcp ./cmd/fox-mcp
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fox_status","arguments":{}}}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"fox_frame","arguments":{"frames":45}}}' \
  | /tmp/fox-mcp --root .
```

Three response lines come back: the handshake, a text status, and an
`image/png` content block. A window flashes for about a second during the
capture; that is the demo running, not a bug.

## Limits

- **macOS only**, like the rest of the project.
- The pixel tools (`fox_frame`, `fox_zoom`, `fox_pixels`, `fox_scene`) all run
  the demo, so each call costs about a second of game clock plus a `go run`.
  Batch your questions instead of calling them in a loop.
- `fox_frame` needs a usable window/GL context. Over SSH with no display the demo
  cannot start; `fox_scene` has the same requirement because it takes the same
  path.
- No streaming results, no cancellation of a running tool from the client side
  (`notifications/cancelled` is accepted and ignored), no resources or prompts.
- The server is single-threaded per request: one tool call at a time. That is
  fine for a workbench and keeps `Scene`-style races out of the picture.
