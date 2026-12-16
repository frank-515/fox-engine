package mcpserver

// Provider is a bundle of tools under one name.
//
// This is the extension point. The builtin features are just providers, and a
// project can add its own by implementing this interface and appending it to
// Server.providers — no change to the protocol layer, the registry or the
// client. Data-driven tasks (mcp/tasks.json) are a provider too, so a project
// can add commands without writing Go at all.
type Provider interface {
	// Name groups tools in listings; it is what "fox_status" prints.
	Name() string
	// Tools returns the definitions this provider contributes.
	Tools() []*Tool
}

// providers is the builtin tool set, in listing order. Every entry is a step in
// the loop "read the code → change it → compile it → look at it", plus the two
// escape hatches that make the loop extensible: declared tasks and the docs.
func (s *Server) providers() []Provider {
	return []Provider{
		&statusProvider{s},
		&repoProvider{s},
		&editProvider{s},
		&buildProvider{s},
		&gitProvider{s},
		&docsProvider{s},
		&demoProvider{s},
		&headlessProvider{s},
		&shaderProvider{s},
		&crashProvider{s},
		&taskProvider{s},
	}
}

// ---------------------------------------------------------------------------
// status

type statusProvider struct{ s *Server }

func (p *statusProvider) Name() string { return "status" }

func (p *statusProvider) Tools() []*Tool {
	return []*Tool{{
		Name:  "fox_status",
		Title: "Repository status",
		Description: "One-screen orientation: module path, git describe/log, Go version, package list, " +
			"tool list grouped by provider and the declared tasks. Call this first in a new session.",
		Schema:  objSchema(nil),
		Handler: p.s.toolStatus,
	}}
}

// ---------------------------------------------------------------------------
// repository reading

type repoProvider struct{ s *Server }

func (p *repoProvider) Name() string { return "repo" }

func (p *repoProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:        "fox_tree",
			Title:       "List files",
			Description: "Directory listing of the repository, depth-limited, with file sizes. Skips .git, dist, node_modules and bin.",
			Schema: objSchema(map[string]any{
				"path":  strProp("Directory relative to the repo root. Default \".\"."),
				"depth": intProp("How many levels to descend (1-6). Default 2.", 2),
			}),
			Handler: s.toolTree,
		},
		{
			Name:        "fox_read",
			Title:       "Read a file",
			Description: "Reads a text file inside the repository, with line numbers and an optional window.",
			Schema: objSchema(map[string]any{
				"path":      strProp("File path relative to the repo root."),
				"startLine": intProp("First line, 1-based. Default 1.", 1),
				"maxLines":  intProp("How many lines to return. Default 400.", 400),
			}, "path"),
			Handler: s.toolRead,
		},
		{
			Name:        "fox_stat",
			Title:       "Stat a path",
			Description: "Metadata for one path: kind, size, permissions, modification time, and for a directory its entry count. Cheaper than reading a file you only want to size up.",
			Schema: objSchema(map[string]any{
				"path": strProp("Path relative to the repo root."),
			}, "path"),
			Handler: s.toolStat,
		},
		{
			Name:        "fox_grep",
			Title:       "Search source",
			Description: "Regex search over repository files. Returns path:line matches with the matching text.",
			Schema: objSchema(map[string]any{
				"pattern":    strProp("Go regular expression."),
				"glob":       strProp("Optional glob to restrict files, e.g. \"*.go\" or \"cmd/*\"."),
				"maxResults": intProp("Cap on returned matches. Default 80.", 80),
				"ignoreCase": boolProp("Case-insensitive match. Default false.", false),
			}, "pattern"),
			Handler: s.toolGrep,
		},
		{
			Name:  "fox_symbol",
			Title: "Find Go declarations",
			Description: "Parses the Go packages and lists declarations whose name matches: functions with their " +
				"signature, plus types, constants and variables. Use it to navigate without reading whole files.",
			Schema: objSchema(map[string]any{
				"name":       strProp("Name or fragment to match, case-insensitive."),
				"kind":       strProp("func | type | const | var | any. Default any."),
				"tests":      boolProp("Include _test.go files. Default false.", false),
				"maxResults": intProp("Cap on returned declarations. Default 60.", 60),
			}, "name"),
			Handler: s.toolSymbol,
		},
		{
			Name:        "fox_todo",
			Title:       "List TODO markers",
			Description: "Finds TODO, FIXME, XXX and HACK markers with counts per file. This is the repository's own backlog; read it before planning work.",
			Schema: objSchema(map[string]any{
				"maxResults": intProp("Cap on returned markers. Default 60.", 60),
				"glob":       strProp("Optional glob to restrict files, e.g. \"*.go\"."),
			}),
			Handler: s.toolTodo,
		},
	}
}

// ---------------------------------------------------------------------------
// editing

type editProvider struct{ s *Server }

func (p *editProvider) Name() string { return "edit" }

func (p *editProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:        "fox_write",
			Title:       "Write a file",
			Description: "Writes a whole file (creating parent directories). Overwrites content; read first, or use fox_apply for a targeted change.",
			Schema: objSchema(map[string]any{
				"path":    strProp("File path relative to the repo root."),
				"content": strProp("Complete new file content."),
			}, "path", "content"),
			Handler: s.toolWrite,
		},
		{
			Name:  "fox_apply",
			Title: "Apply search-and-replace edits",
			Description: "Applies up to 32 targeted edits in one call. Each edit names a file, the exact text to " +
				"find, its replacement and how many occurrences to expect. Every edit is validated before anything " +
				"is written, so a failed call changes nothing. This is the normal way to change code.",
			Schema: objSchema(map[string]any{
				"edits": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"path":    map[string]any{"type": "string", "description": "File relative to the repo root."},
							"find":    map[string]any{"type": "string", "description": "Exact text to replace, including indentation."},
							"replace": map[string]any{"type": "string", "description": "Replacement text; empty deletes the match."},
							"expect":  map[string]any{"type": "integer", "description": "Required occurrence count. Default 1; 0 means any."},
						},
						"required":             []string{"path", "find"},
						"additionalProperties": false,
					},
					"description": "Edits to apply, at most 32.",
				},
			}, "edits"),
			Handler: s.toolApply,
		},
	}
}

// ---------------------------------------------------------------------------
// building

type buildProvider struct{ s *Server }

func (p *buildProvider) Name() string { return "build" }

func (p *buildProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_go",
			Title: "Run a Go workflow",
			Description: "Runs one fixed Go command and returns its output: build, vet, test, test-race, " +
				"test-verbose, bench, tidy, fmt-check, fmt. CGO is pinned off.",
			Schema: objSchema(map[string]any{
				"task":     strProp("build | vet | test | test-race | test-verbose | bench | tidy | fmt-check | fmt"),
				"packages": strProp("Package pattern, default \"./...\"."),
			}, "task"),
			Handler: s.toolGo,
		},
		{
			Name:        "fox_deps",
			Title:       "Inspect dependencies",
			Description: "Lists direct requirements from go.mod with versions, the full module count from `go list -m all`, and any module needing an update when the network allows. Use it before adding a dependency.",
			Schema:      objSchema(nil),
			Handler:     s.toolDeps,
		},
	}
}

// ---------------------------------------------------------------------------
// git

type gitProvider struct{ s *Server }

func (p *gitProvider) Name() string { return "git" }

func (p *gitProvider) Tools() []*Tool {
	return []*Tool{{
		Name:        "fox_git",
		Title:       "Inspect git state",
		Description: "Read-only git: status, log, diff, describe, show, branch. Use it to see what changed before and after an edit.",
		Schema: objSchema(map[string]any{
			"action": strProp("status | log | diff | describe | show | branch"),
			"args": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "Extra arguments, restricted to a safe character set, e.g. [\"--oneline\", \"-5\"].",
			},
		}, "action"),
		Handler: p.s.toolGit,
	}}
}

// ---------------------------------------------------------------------------
// documentation

type docsProvider struct{ s *Server }

func (p *docsProvider) Name() string { return "docs" }

func (p *docsProvider) Tools() []*Tool {
	return []*Tool{{
		Name:  "fox_docs",
		Title: "Search the design documents",
		Description: "Searches PLAN, DECISIONS, ADRs, CHANGELOG, MCP.md and README for a term and returns the " +
			"surrounding lines under their heading. Read this before changing a locked decision.",
		Schema: objSchema(map[string]any{
			"query":      strProp("Case-insensitive text to look for."),
			"maxResults": intProp("Cap on returned sections. Default 8.", 8),
		}, "query"),
		Handler: p.s.toolDocs,
	}}
}

// ---------------------------------------------------------------------------
// the demo: the only way to actually see the engine

type demoProvider struct{ s *Server }

func (p *demoProvider) Name() string { return "demo" }

func (p *demoProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_frame",
			Title: "Render a frame and look at it",
			Description: "Builds and runs the demo for N frames, then returns frame.png as an image plus a " +
				"scene summary. This is how you verify a rendering change instead of guessing.",
			Schema: objSchema(map[string]any{
				"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
			}),
			Handler: s.toolFrame,
		},
		{
			Name:  "fox_zoom",
			Title: "Zoom into a region of a frame",
			Description: "Renders a frame, crops a rectangle of the canvas (in logical pixels) and scales it up " +
				"by an integer factor, returning just that crop. Use it to check pixel-level details such as " +
				"draw order, seams or one sprite's edge.",
			Schema: objSchema(map[string]any{
				"x":      intProp("Left edge in canvas pixels. Default 0.", 0),
				"y":      intProp("Top edge in canvas pixels. Default 0.", 0),
				"w":      intProp("Crop width in canvas pixels. Default 160.", 160),
				"h":      intProp("Crop height in canvas pixels. Default 90.", 90),
				"scale":  intProp("Integer magnification 1-8. Default 4.", 4),
				"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
			}),
			Handler: s.toolZoom,
		},
		{
			Name:  "fox_pixels",
			Title: "Sample colours from a frame",
			Description: "Renders a frame and reports the dominant colours with their share of the canvas, plus " +
				"the exact colour at any points you name. Use it to assert a tint, a flash or a palette.",
			Schema: objSchema(map[string]any{
				"points": map[string]any{
					"type":        "array",
					"description": "Points to sample as [x, y] pairs in canvas pixels, e.g. [[240,135]].",
					"items":       map[string]any{"type": "array", "items": map[string]any{"type": "number"}},
				},
				"top":    intProp("How many dominant colours to report. Default 6.", 6),
				"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
			}),
			Handler: s.toolPixels,
		},
		{
			Name:  "fox_scene",
			Title: "Dump the scene",
			Description: "Same capture as fox_frame but returns the raw scene JSON: camera, renderer counters, " +
				"timings and every sprite with its layer, depth key and bounds.",
			Schema: objSchema(map[string]any{
				"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
				"limit":  intProp("How many sprites to list in the text summary. Default 40.", 40),
			}),
			Handler: s.toolScene,
		},
	}
}

// ---------------------------------------------------------------------------
// declared tasks: the data-driven extension point

type taskProvider struct{ s *Server }

func (p *taskProvider) Name() string { return "tasks" }

func (p *taskProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_tasks",
			Title: "List declared project tasks",
			Description: "Lists the named commands declared in mcp/tasks.json with their purpose and argv. " +
				"Anything the project needs beyond build/test (codegen, asset packing, benchmarks) belongs there.",
			Schema:  objSchema(nil),
			Handler: s.toolTasks,
		},
		{
			Name:  "fox_task",
			Title: "Run a declared project task",
			Description: "Runs one command from mcp/tasks.json by name. There is no shell: the argv is fixed by " +
				"the manifest, extra arguments must be plain words, and the binary must be in the allowlist. " +
				"Read the manifest with fox_tasks first, and add a task by editing mcp/tasks.json.",
			Schema: objSchema(map[string]any{
				"name": strProp("Task name from mcp/tasks.json."),
				"args": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Optional extra arguments appended to the declared argv.",
				},
			}, "name"),
			Handler: s.toolTask,
		},
	}
}
