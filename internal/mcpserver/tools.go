package mcpserver

// registerAll wires every tool. The set is intentionally small and closed: each
// one is a step in the loop "read the code → change it → compile it → look at
// it", and nothing else. An AI agent does not need a shell here, it needs these
// nine verbs plus a way to see the result.
func (s *Server) registerAll() {
	s.register(&Tool{
		Name:  "fox_status",
		Title: "Repository status",
		Description: "One-screen orientation: module path, git describe/log, Go version, " +
			"package list and current tags. Call this first in a new session.",
		Schema:  objSchema(nil),
		Handler: s.toolStatus,
	})

	s.register(&Tool{
		Name:        "fox_tree",
		Title:       "List files",
		Description: "Directory listing of the repository, depth-limited, with file sizes. Skips .git and dist.",
		Schema: objSchema(map[string]any{
			"path":  strProp("Directory relative to the repo root. Default \".\"."),
			"depth": intProp("How many levels to descend (1-6). Default 2.", 2),
		}),
		Handler: s.toolTree,
	})

	s.register(&Tool{
		Name:        "fox_read",
		Title:       "Read a file",
		Description: "Reads a text file inside the repository, with line numbers and an optional window.",
		Schema: objSchema(map[string]any{
			"path":      strProp("File path relative to the repo root."),
			"startLine": intProp("First line, 1-based. Default 1.", 1),
			"maxLines":  intProp("How many lines to return. Default 400.", 400),
		}, "path"),
		Handler: s.toolRead,
	})

	s.register(&Tool{
		Name:        "fox_write",
		Title:       "Write a file",
		Description: "Writes a whole file (creating parent directories). Overwrites content; read first.",
		Schema: objSchema(map[string]any{
			"path":    strProp("File path relative to the repo root."),
			"content": strProp("Complete new file content."),
		}, "path", "content"),
		Handler: s.toolWrite,
	})

	s.register(&Tool{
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
	})

	s.register(&Tool{
		Name:  "fox_go",
		Title: "Run a Go workflow",
		Description: "Runs one fixed Go command and returns its output: build, vet, test, test-race, " +
			"test-verbose, bench, tidy, fmt-check, fmt. CGO is pinned off.",
		Schema: objSchema(map[string]any{
			"task":     strProp("build | vet | test | test-race | test-verbose | bench | tidy | fmt-check | fmt"),
			"packages": strProp("Package pattern, default \"./...\"."),
		}, "task"),
		Handler: s.toolGo,
	})

	s.register(&Tool{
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
		Handler: s.toolGit,
	})

	s.register(&Tool{
		Name:  "fox_frame",
		Title: "Render a frame and look at it",
		Description: "Builds and runs the demo headlessly for N frames, then returns frame.png as an " +
			"image plus a scene summary. This is how you verify a rendering change instead of guessing.",
		Schema: objSchema(map[string]any{
			"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
		}),
		Handler: s.toolFrame,
	})

	s.register(&Tool{
		Name:  "fox_scene",
		Title: "Dump the scene",
		Description: "Same capture as fox_frame but returns the raw scene JSON: camera, renderer counters, " +
			"timings and every sprite with its layer, depth key and bounds.",
		Schema: objSchema(map[string]any{
			"frames": intProp("Frames to simulate before capturing. Default 45.", 45),
			"limit":  intProp("How many sprites to list in the text summary. Default 40.", 40),
		}),
		Handler: s.toolScene,
	})

	s.register(&Tool{
		Name:  "fox_docs",
		Title: "Search the design documents",
		Description: "Searches PLAN, DECISIONS, ADRs, CHANGELOG and README for a term and returns the " +
			"surrounding lines under their heading. Read this before changing a locked decision.",
		Schema: objSchema(map[string]any{
			"query":      strProp("Case-insensitive text to look for."),
			"maxResults": intProp("Cap on returned sections. Default 8.", 8),
		}, "query"),
		Handler: s.toolDocs,
	})
}
