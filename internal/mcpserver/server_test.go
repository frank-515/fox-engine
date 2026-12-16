package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests exercise the protocol layer and the file tools against a small
// fake repository, so they run in milliseconds and never need the real demo.
// The capture tools (fox_frame, fox_scene) shell out to `go run`, which is too
// slow and too environment-dependent for a unit test; they are covered by the
// end-to-end check in docs/MCP.md.

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.test/demo\n\ngo 1.25\n")
	write(t, dir, "README.md", "# Demo\n\n## Milestones\n\nThe engine grows in phases.\n")
	write(t, dir, "pkg/a/a.go", "package a\n\n// Marker is the one greppable symbol.\nconst Marker = \"needle\"\n")
	write(t, dir, ".git/config", "[core]\n")
	write(t, dir, "big.txt", strings.Repeat("padding line\n", 400))

	s, err := New(dir, "test")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// rpc feeds one message through the same path Serve uses and decodes the reply.
func rpc(t *testing.T, s *Server, msg map[string]any) *response {
	t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return s.HandleLine(context.Background(), raw)
}

func callTool(t *testing.T, s *Server, name string, args map[string]any) *callResult {
	t.Helper()
	resp := rpc(t, s, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if resp == nil {
		t.Fatalf("%s: no response", name)
	}
	if resp.Error != nil {
		t.Fatalf("%s: rpc error %d: %s", name, resp.Error.Code, resp.Error.Message)
	}
	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var out callResult
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(out.Content) == 0 {
		t.Fatalf("%s: empty content", name)
	}
	return &out
}

func text(res *callResult) string { return res.Content[0].Text }

func TestInitializeEchoesKnownVersion(t *testing.T) {
	s := newTestServer(t)
	resp := rpc(t, s, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": proto20241105},
	})
	if resp.Error != nil {
		t.Fatalf("error: %+v", resp.Error)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result is %T", resp.Result)
	}
	if got := result["protocolVersion"]; got != proto20241105 {
		t.Fatalf("protocolVersion = %v, want %s", got, proto20241105)
	}
	if info, _ := result["serverInfo"].(map[string]any); info["name"] != "fox-engine" {
		t.Fatalf("serverInfo = %v", result["serverInfo"])
	}
}

func TestInitializeFallsBackToNewestVersion(t *testing.T) {
	s := newTestServer(t)
	resp := rpc(t, s, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "1999-01-01"},
	})
	result := resp.Result.(map[string]any)
	if got := result["protocolVersion"]; got != proto20250618 {
		t.Fatalf("protocolVersion = %v, want %s", got, proto20250618)
	}
}

func TestToolsListCoversEveryTool(t *testing.T) {
	s := newTestServer(t)
	resp := rpc(t, s, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	result := resp.Result.(map[string]any)
	tools, ok := result["tools"].([]map[string]any)
	if !ok {
		t.Fatalf("tools is %T", result["tools"])
	}
	if len(tools) != len(s.Tools()) {
		t.Fatalf("listed %d tools, registered %d", len(tools), len(s.Tools()))
	}
	for _, tool := range tools {
		name, _ := tool["name"].(string)
		if !strings.HasPrefix(name, "fox_") {
			t.Errorf("tool %q is not fox_-prefixed", name)
		}
		for _, field := range []string{"title", "description", "inputSchema"} {
			if tool[field] == nil {
				t.Errorf("%s: missing %s", name, field)
			}
		}
	}
}

func TestUnknownMethodIsMethodNotFound(t *testing.T) {
	s := newTestServer(t)
	resp := rpc(t, s, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/nope"})
	if resp == nil || resp.Error == nil || resp.Error.Code != codeMethodNotFound {
		t.Fatalf("got %+v", resp)
	}
}

func TestNotificationsGetNoReply(t *testing.T) {
	s := newTestServer(t)
	if resp := rpc(t, s, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); resp != nil {
		t.Fatalf("notification produced a reply: %+v", resp)
	}
	if resp := rpc(t, s, map[string]any{"jsonrpc": "2.0", "method": "notifications/garbage"}); resp != nil {
		t.Fatalf("unknown notification produced a reply: %+v", resp)
	}
}

func TestParseErrorIsReported(t *testing.T) {
	s := newTestServer(t)
	resp := s.HandleLine(context.Background(), json.RawMessage(`{"jsonrpc":"2.0","id":1,`))
	if resp == nil || resp.Error == nil || resp.Error.Code != codeParse {
		t.Fatalf("got %+v", resp)
	}
}

func TestServeStopsAtEOF(t *testing.T) {
	s := newTestServer(t)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
`)
	var out strings.Builder
	if err := s.Serve(context.Background(), in, &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines:\n%s", len(lines), out.String())
	}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line is not JSON: %q", line)
		}
	}
}

func TestReadWriteRoundTrip(t *testing.T) {
	s := newTestServer(t)
	res := callTool(t, s, "fox_write", map[string]any{"path": "pkg/b/b.go", "content": "package b\n"})
	if res.IsError {
		t.Fatalf("write failed: %s", text(res))
	}
	body, err := os.ReadFile(filepath.Join(s.Root(), "pkg/b/b.go"))
	if err != nil || string(body) != "package b\n" {
		t.Fatalf("file on disk = %q, %v", body, err)
	}

	got := callTool(t, s, "fox_read", map[string]any{"path": "pkg/b/b.go"})
	if res := got.IsError; res {
		t.Fatalf("read failed: %s", text(got))
	}
	if !strings.Contains(text(got), "package b") {
		t.Fatalf("read output = %s", text(got))
	}
}

func TestReadLineWindow(t *testing.T) {
	s := newTestServer(t)
	res := callTool(t, s, "fox_read", map[string]any{"path": "big.txt", "startLine": 3, "maxLines": 2})
	body := text(res)
	if strings.Count(body, "padding line") != 2 {
		t.Fatalf("window has the wrong size:\n%s", body)
	}
	if !strings.Contains(body, "lines 3-4 of") {
		t.Fatalf("window does not report position:\n%s", body)
	}
}

func TestToolsRefusePathsOutsideTheRepository(t *testing.T) {
	s := newTestServer(t)
	for _, name := range []string{"fox_read", "fox_tree"} {
		res := callTool(t, s, name, map[string]any{"path": "../../../../etc/passwd"})
		if !res.IsError {
			t.Errorf("%s escaped the repository: %s", name, text(res))
		}
	}
	if res := callTool(t, s, "fox_write", map[string]any{"path": "../escaped.txt", "content": "x"}); !res.IsError {
		t.Errorf("fox_write escaped the repository: %s", text(res))
	}
	if res := callTool(t, s, "fox_write", map[string]any{"path": ".git/config", "content": "x"}); !res.IsError {
		t.Errorf("fox_write wrote into .git: %s", text(res))
	}
}

func TestTreeSkipsGitAndListsSizes(t *testing.T) {
	s := newTestServer(t)
	body := text(callTool(t, s, "fox_tree", map[string]any{"depth": 2}))
	if strings.Contains(body, ".git/") {
		t.Fatalf("tree listed .git:\n%s", body)
	}
	for _, want := range []string{"README.md", "pkg/", "a.go"} {
		if !strings.Contains(body, want) {
			t.Errorf("tree missing %q:\n%s", want, body)
		}
	}
}

func TestGrepFindsAndLimits(t *testing.T) {
	s := newTestServer(t)
	res := callTool(t, s, "fox_grep", map[string]any{"pattern": "needle", "glob": "*.go"})
	body := text(res)
	if !strings.Contains(body, "pkg/a/a.go:4") {
		t.Fatalf("grep missed the hit:\n%s", body)
	}
	if strings.Contains(body, "README") {
		t.Fatalf("glob filter did not apply:\n%s", body)
	}

	res = callTool(t, s, "fox_grep", map[string]any{"pattern": "padding", "maxResults": 3})
	if body := text(res); !strings.Contains(body, "maxResults") {
		t.Fatalf("grep did not report the limit:\n%s", body)
	}
}

func TestGrepRejectsBadRegexp(t *testing.T) {
	s := newTestServer(t)
	if res := callTool(t, s, "fox_grep", map[string]any{"pattern": "("}); !res.IsError {
		t.Fatalf("bad regexp accepted: %s", text(res))
	}
}

func TestDocsReportsHeading(t *testing.T) {
	s := newTestServer(t)
	body := text(callTool(t, s, "fox_docs", map[string]any{"query": "phases"}))
	if !strings.Contains(body, "README.md") || !strings.Contains(body, "Milestones") {
		t.Fatalf("docs did not report the heading:\n%s", body)
	}
}

func TestGoTaskRejectsUnknownTask(t *testing.T) {
	s := newTestServer(t)
	if res := callTool(t, s, "fox_go", map[string]any{"task": "shell"}); !res.IsError {
		t.Fatalf("unknown task accepted: %s", text(res))
	}
}

func TestGitRejectsArbitraryArguments(t *testing.T) {
	s := newTestServer(t)
	cases := []map[string]any{
		{"action": "rm"}, // not a read-only action
		{"action": "log", "args": []any{"; rm -rf /"}},    // shell metacharacters
		{"action": "log", "args": []any{"--output=/tmp"}}, // flag outside the whitelist
	}
	for _, args := range cases {
		if res := callTool(t, s, "fox_git", args); !res.IsError {
			t.Errorf("accepted %v: %s", args, text(res))
		}
	}
	// A numeric limit is the one flag-shaped argument allowed outside the list.
	// This directory is not a git repository, so git itself fails; what matters
	// is that the failure is git's, not the argument check's.
	if body := text(callTool(t, s, "fox_git", map[string]any{"action": "log", "args": []any{"-1", "--oneline"}})); strings.Contains(body, "not allowed") {
		t.Errorf("argument check rejected -1: %s", body)
	}
}

func TestStatusDescribesTheRepository(t *testing.T) {
	s := newTestServer(t)
	body := text(callTool(t, s, "fox_status", map[string]any{}))
	for _, want := range []string{"example.test/demo", "fox_frame"} {
		if !strings.Contains(body, want) {
			t.Errorf("status missing %q:\n%s", want, body)
		}
	}
}

func TestSummarizeReadsASceneDump(t *testing.T) {
	const scene = `{
	  "frame": 45,
	  "screen": {"w": 480, "h": 270, "scale": 3},
	  "camera": {"pos": [100, 50], "zoom": 2, "view": [40, 5, 480, 270]},
	  "renderer": {"queued": 4, "drawn": 2, "culled": 2},
	  "stats": {"fps": 59.5, "fixedMs": 0.1, "updateMs": 0.2, "drawMs": 0.3, "presentMs": 0.4, "steps": 1},
	  "clock": {"alpha": 0.5, "elapsed": 12.5},
	  "world": {"player": [99, 51], "crates": 202, "hits": 3},
	  "sprites": [
	    {"name": "moss", "layer": -1, "sortY": 0, "pos": [1, 2], "bounds": [1, 2, 16, 8], "culled": false},
	    {"name": "fox", "layer": 0, "sortY": 60, "pos": [3, 4], "bounds": [3, 4, 16, 16], "culled": false},
	    {"name": "crate", "layer": 0, "sortY": 70, "pos": [5, 6], "bounds": [5, 6, 12, 12], "culled": true}
	  ]
	}`
	var sc sceneFile
	if err := json.Unmarshal([]byte(scene), &sc); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	body := summarize(&sc, 10)

	for _, want := range []string{
		"queued 4, drawn 2, culled 2",
		"fps 59.5",
		"crates 202",
		"moss",
		"fox",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("summary missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "crate ") {
		t.Errorf("summary listed a culled sprite:\n%s", body)
	}
}

func TestTruncateKeepsHeadAndTail(t *testing.T) {
	long := strings.Repeat("a", 5000) + "MIDDLE" + strings.Repeat("b", 5000)
	out := truncate(long, 10, 10)
	if !strings.HasPrefix(out, "aaaaaaaaaa") || !strings.HasSuffix(out, "bbbbbbbbbb") {
		t.Fatalf("truncate kept the wrong ends: %q", out)
	}
	if !strings.Contains(out, "omitted") {
		t.Fatalf("truncate did not mark the gap: %q", out)
	}
	if out := truncate("short", 10, 10); out != "short" {
		t.Fatalf("truncate touched a short string: %q", out)
	}
}

func TestArgReadersAcceptNumberAndString(t *testing.T) {
	args := map[string]any{"n": float64(7), "s": "9", "b": true, "l": []any{"x", "y"}}
	if got := argInt(args, "n", 1); got != 7 {
		t.Errorf("argInt(number) = %d", got)
	}
	if got := argInt(args, "s", 1); got != 9 {
		t.Errorf("argInt(string) = %d", got)
	}
	if got := argInt(args, "missing", 4); got != 4 {
		t.Errorf("argInt(default) = %d", got)
	}
	if !argBool(args, "b", false) || argBool(args, "missing", true) != true {
		t.Error("argBool is wrong")
	}
	if got := argStringSlice(args, "l"); len(got) != 2 || got[1] != "y" {
		t.Errorf("argStringSlice = %v", got)
	}
	if got := argStringSlice(map[string]any{"l": "solo"}, "l"); len(got) != 1 || got[0] != "solo" {
		t.Errorf("argStringSlice(single) = %v", got)
	}
}
