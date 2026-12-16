package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These cover the second wave of tools: stat, apply, symbol, todo, deps and the
// declared-task manifest. The pixel tools (zoom, pixels) are left to the manual
// check in docs/MCP.md because they have to run the demo.

func newRichServer(t *testing.T) *Server {
	t.Helper()
	s := newTestServer(t)
	write(t, s.Root(), "pkg/a/player.go", `package a

// TODO: handle the empty name
type Player struct {
	Name string
}

// FIXME: rename this before the API freezes
const MaxSpeed = 4

var Defaults = Player{Name: "fox"}

func NewPlayer(name string) *Player { return &Player{Name: name} }

func (p *Player) Move(dx, dy float64) {}
`)
	write(t, s.Root(), "pkg/a/player_test.go", "package a\n\nfunc TestNewPlayer(t *testing.T) {}\n")
	write(t, s.Root(), "go.mod", `module example.test/demo

go 1.25

require (
	example.test/direct v1.2.3
	example.test/other v0.4.0 // indirect
)
`)
	write(t, s.Root(), "mcp/tasks.json", `{"tasks":[
	  {"name":"version","description":"print the toolchain version","command":["go","version"],"timeoutSeconds":30}
	]}`)
	return s
}

func TestStatDescribesFileAndDirectory(t *testing.T) {
	s := newRichServer(t)
	file := text(callTool(t, s, "fox_stat", map[string]any{"path": "README.md"}))
	if !strings.Contains(file, "kind  file") || !strings.Contains(file, "size  ") {
		t.Fatalf("file stat:\n%s", file)
	}
	dir := text(callTool(t, s, "fox_stat", map[string]any{"path": "pkg"}))
	if !strings.Contains(dir, "kind  directory") || !strings.Contains(dir, "holds 1 directories") {
		t.Fatalf("dir stat:\n%s", dir)
	}
	if res := callTool(t, s, "fox_stat", map[string]any{"path": "nope.txt"}); !res.IsError {
		t.Fatalf("missing path accepted: %s", text(res))
	}
}

func TestApplyChangesEveryOccurrenceItWasTold(t *testing.T) {
	s := newRichServer(t)
	callTool(t, s, "fox_write", map[string]any{"path": "note.txt", "content": "one\none\n"})

	res := callTool(t, s, "fox_apply", map[string]any{
		"edits": []any{map[string]any{
			"path": "note.txt", "find": "one", "replace": "two", "expect": 2,
		}},
	})
	if res.IsError {
		t.Fatalf("apply failed: %s", text(res))
	}
	if body := text(res); !strings.Contains(body, "2 replacement(s)") {
		t.Fatalf("summary:\n%s", body)
	}
	body, err := os.ReadFile(filepath.Join(s.Root(), "note.txt"))
	if err != nil || string(body) != "two\ntwo\n" {
		t.Fatalf("file = %q, %v", body, err)
	}
}

func TestApplyIsTransactional(t *testing.T) {
	s := newRichServer(t)
	callTool(t, s, "fox_write", map[string]any{"path": "keep.txt", "content": "stable\n"})

	// The first edit is valid, the second cannot match. Nothing may be written.
	res := callTool(t, s, "fox_apply", map[string]any{
		"edits": []any{
			map[string]any{"path": "keep.txt", "find": "stable", "replace": "changed"},
			map[string]any{"path": "keep.txt", "find": "absent", "replace": "x"},
		},
	})
	if !res.IsError {
		t.Fatalf("apply accepted an impossible edit: %s", text(res))
	}
	body, _ := os.ReadFile(filepath.Join(s.Root(), "keep.txt"))
	if string(body) != "stable\n" {
		t.Fatalf("a partial edit was written: %q", body)
	}
}

func TestApplyRejectsWrongCountAndBadTargets(t *testing.T) {
	s := newRichServer(t)
	callTool(t, s, "fox_write", map[string]any{"path": "dup.txt", "content": "x\nx\n"})

	cases := []map[string]any{
		{"edits": []any{map[string]any{"path": "dup.txt", "find": "x", "replace": "y", "expect": 1}}},
		{"edits": []any{map[string]any{"path": "dup.txt", "find": "", "replace": "y"}}},
		{"edits": []any{map[string]any{"path": "absent.txt", "find": "x", "replace": "y"}}},
		{"edits": []any{map[string]any{"path": ".git/config", "find": "[core]", "replace": ""}}},
		{"edits": []any{}},
	}
	for _, args := range cases {
		if res := callTool(t, s, "fox_apply", args); !res.IsError {
			t.Errorf("accepted %v: %s", args, text(res))
		}
	}
}

func TestApplyCapsTheNumberOfEdits(t *testing.T) {
	s := newRichServer(t)
	edits := make([]any, 0, maxEdits+1)
	for i := 0; i <= maxEdits; i++ {
		edits = append(edits, map[string]any{"path": "README.md", "find": "x", "replace": "y"})
	}
	if res := callTool(t, s, "fox_apply", map[string]any{"edits": edits}); !res.IsError {
		t.Fatalf("accepted %d edits", len(edits))
	}
}

func TestSymbolFindsDeclarations(t *testing.T) {
	s := newRichServer(t)

	body := text(callTool(t, s, "fox_symbol", map[string]any{"name": "Player"}))
	for _, want := range []string{
		"type Player struct",
		"func NewPlayer(name string) *Player",
		"func (p *Player) Move(dx, dy float64)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("symbol output missing %q:\n%s", want, body)
		}
	}
	// A var matches on its own name, not on its type.
	defaults := text(callTool(t, s, "fox_symbol", map[string]any{"name": "Defaults"}))
	if !strings.Contains(defaults, "var Defaults = Player{Name: \"fox\"}") {
		t.Errorf("var lookup:\n%s", defaults)
	}
	// Function bodies must never be printed.
	if strings.Contains(body, "return &Player") {
		t.Errorf("symbol printed a body:\n%s", body)
	}

	types := text(callTool(t, s, "fox_symbol", map[string]any{"name": "player", "kind": "type"}))
	if !strings.Contains(types, "type Player") || strings.Contains(types, "func ") {
		t.Errorf("kind=type filter leaked:\n%s", types)
	}
}

func TestSymbolHidesTestsUntilAsked(t *testing.T) {
	s := newRichServer(t)
	if body := text(callTool(t, s, "fox_symbol", map[string]any{"name": "TestNewPlayer"})); strings.Contains(body, "func TestNewPlayer") {
		t.Fatalf("test file was searched by default:\n%s", body)
	}
	body := text(callTool(t, s, "fox_symbol", map[string]any{"name": "TestNewPlayer", "tests": true}))
	if !strings.Contains(body, "func TestNewPlayer") {
		t.Fatalf("tests=true did not include the test:\n%s", body)
	}
}

func TestTodoCountsMarkers(t *testing.T) {
	s := newRichServer(t)
	body := text(callTool(t, s, "fox_todo", map[string]any{}))
	if !strings.Contains(body, "TODO 1") || !strings.Contains(body, "FIXME 1") {
		t.Fatalf("counts:\n%s", body)
	}
	if !strings.Contains(body, "pkg/a/player.go") || !strings.Contains(body, "handle the empty name") {
		t.Fatalf("marker detail:\n%s", body)
	}
}

func TestDepsSeparatesDirectFromIndirect(t *testing.T) {
	s := newRichServer(t)
	body := text(callTool(t, s, "fox_deps", map[string]any{}))
	if !strings.Contains(body, "direct requirements (1)") || !strings.Contains(body, "example.test/direct") {
		t.Fatalf("direct deps:\n%s", body)
	}
	if !strings.Contains(body, "indirect requirements (1)") || !strings.Contains(body, "example.test/other") {
		t.Fatalf("indirect deps:\n%s", body)
	}
}

func TestTasksListsAndRuns(t *testing.T) {
	s := newRichServer(t)
	list := text(callTool(t, s, "fox_tasks", map[string]any{}))
	if !strings.Contains(list, "version") || !strings.Contains(list, "$ go version") {
		t.Fatalf("task list:\n%s", list)
	}
	run := callTool(t, s, "fox_task", map[string]any{"name": "version"})
	if run.IsError {
		t.Fatalf("task failed: %s", text(run))
	}
	if !strings.Contains(text(run), "go version") {
		t.Fatalf("task output:\n%s", text(run))
	}
	if res := callTool(t, s, "fox_task", map[string]any{"name": "nope"}); !res.IsError {
		t.Fatalf("unknown task accepted: %s", text(res))
	}
}

func TestTaskRejectsShellArguments(t *testing.T) {
	s := newRichServer(t)
	if res := callTool(t, s, "fox_task", map[string]any{"name": "version", "args": []any{"; rm -rf /"}}); !res.IsError {
		t.Fatalf("shell argument accepted: %s", text(res))
	}
}

func TestTaskManifestIsValidated(t *testing.T) {
	s := newRichServer(t)
	cases := map[string]string{
		"unknown binary": `{"tasks":[{"name":"x","command":["bash","-c","rm -rf /"]}]}`,
		"invalid name":   `{"tasks":[{"name":"Bad Name","command":["go","version"]}]}`,
		"no command":     `{"tasks":[{"name":"x","command":[]}]}`,
		"bad timeout":    `{"tasks":[{"name":"x","command":["go","version"],"timeoutSeconds":9999}]}`,
		"not json":       `{"tasks":`,
	}
	for name, body := range cases {
		write(t, s.Root(), "mcp/tasks.json", body)
		if res := callTool(t, s, "fox_tasks", map[string]any{}); !res.IsError {
			t.Errorf("%s: manifest accepted", name)
		}
	}
}

func TestTasksMissingManifestExplainsItself(t *testing.T) {
	s := newRichServer(t)
	if err := os.Remove(filepath.Join(s.Root(), "mcp/tasks.json")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	body := text(callTool(t, s, "fox_tasks", map[string]any{}))
	if !strings.Contains(body, "mcp/tasks.json") || !strings.Contains(body, "make") {
		t.Fatalf("empty-manifest help:\n%s", body)
	}
}

func TestProvidersGroupEveryTool(t *testing.T) {
	s := newRichServer(t)
	groups := s.Providers()
	if len(groups) < 6 {
		t.Fatalf("only %d providers: %v", len(groups), groups)
	}
	seen := 0
	for _, g := range groups {
		tools := s.ToolsUnder(g)
		if len(tools) == 0 {
			t.Errorf("provider %q has no tools", g)
		}
		seen += len(tools)
	}
	if seen != len(s.Tools()) {
		t.Fatalf("%d tools grouped, %d registered", seen, len(s.Tools()))
	}
}

func TestParsePointsRejectsMalformedInput(t *testing.T) {
	if _, err := parsePoints([]any{[]any{1.0}}); err == nil {
		t.Error("a one-element point was accepted")
	}
	if _, err := parsePoints([]any{[]any{"x", 1.0}}); err == nil {
		t.Error("a non-numeric point was accepted")
	}
	got, err := parsePoints([]any{[]any{3.0, 4.0}})
	if err != nil || len(got) != 1 || got[0] != [2]int{3, 4} {
		t.Fatalf("parsePoints = %v, %v", got, err)
	}
	if hex := hexOf(0xff8800ff); hex != "#ff8800" {
		t.Fatalf("hexOf = %s", hex)
	}
}
