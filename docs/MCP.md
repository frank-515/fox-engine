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
path, the git state and the tool list, which is enough to orient without
guessing.

## The tools

| Tool | What it does | Notable arguments |
| --- | --- | --- |
| `fox_status` | Module path, git describe/log/status, Go version, package count, tool list | — |
| `fox_tree` | Directory listing with sizes, `.git` / `dist` skipped | `path`, `depth` (1–6, default 2) |
| `fox_read` | Text file with line numbers | `path`, `startLine`, `maxLines` (default 400, cap 2 MB read) |
| `fox_write` | Create or overwrite a file (creates directories) | `path`, `content` |
| `fox_grep` | Regular-expression search across the tree | `pattern`, `glob`, `ignoreCase`, `maxResults` (default 80) |
| `fox_go` | One of a closed set of Go tasks | `task`: `build`, `vet`, `test`, `test-race`, `test-verbose`, `bench`, `tidy`, `fmt-check`, `fmt`; `packages` |
| `fox_git` | Read-only git | `action`: `status`, `log`, `diff`, `describe`, `show`, `branch`; `args` |
| `fox_docs` | Search README / PLAN / CHANGELOG / `docs/`, reports the nearest heading | `query`, `maxResults` |
| `fox_frame` | Render one frame of `examples/topdown` and return the PNG | `frames` (default 45) |
| `fox_scene` | Same frame, text only: camera, counters, timings, draw order, raw `scene.json` | `frames`, `limit` |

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
- Every tool has a 180 s deadline, and a panicking handler cannot take the
  server down: `recover` turns it into a tool error.

## The capture contract

`fox_frame` and `fox_scene` shell out to:

```bash
FOX_CAPTURE=<tmpdir> FOX_CAPTURE_FRAME=<n> go run ./examples/topdown
```

The demo writes `<tmpdir>/frame.png` and `<tmpdir>/scene.json` and exits. Both
files together are the contract between `examples/topdown/capture.go` and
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
world{player,crates,hits}
sprites[]{name,layer,sortY,pos,bounds,culled}
```

Renaming any of those keys is a breaking change to the tools' output.

Two behaviours in that pipeline are deliberate:

- A capture waits for both the requested frame count **and one second of game
  clock** before writing. Ebiten's measured FPS is nonsense in the first frames,
  and `pkg/engine/stats.go` ignores sub-millisecond deltas for the same reason —
  without those two guards a capture reported `fps 247763`.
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
- `fox_frame` needs a usable window/GL context. Over SSH with no display the demo
  cannot start; `fox_scene` has the same requirement because it takes the same
  path.
- No streaming results, no cancellation of a running tool from the client side
  (`notifications/cancelled` is accepted and ignored), no resources or prompts.
- The server is single-threaded per request: one tool call at a time. That is
  fine for a workbench and keeps `Scene`-style races out of the picture.
