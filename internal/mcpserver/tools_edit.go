package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// This file holds the two cheap, high-frequency tools: fox_stat (look before you
// read) and fox_apply (change code without rewriting whole files).

func (s *Server) toolStat(_ context.Context, args map[string]any) (*callResult, error) {
	path := argString(args, "path", "")
	if path == "" {
		return errorResult("path is required"), nil
	}
	full, err := s.resolve(path)
	if err != nil {
		return errorResult("%v", err), nil
	}
	info, err := os.Stat(full)
	if err != nil {
		return errorResult("stat %s: %v", path, err), nil
	}

	var b strings.Builder
	kind := "file"
	if info.IsDir() {
		kind = "directory"
	}
	fmt.Fprintf(&b, "%s\nkind  %s\nsize  %s\nmode  %s\nmtime %s\n",
		s.relToRoot(full), kind, humanSize(info.Size()), info.Mode(),
		info.ModTime().Format("2006-01-02 15:04:05"))

	if info.IsDir() {
		entries, derr := os.ReadDir(full)
		if derr == nil {
			dirs, files := 0, 0
			for _, e := range entries {
				if e.IsDir() {
					dirs++
				} else {
					files++
				}
			}
			fmt.Fprintf(&b, "holds %d directories, %d files\n", dirs, files)
		}
	}
	return textResult("%s", b.String()), nil
}

// maxEdits caps one fox_apply call. Beyond this the model is rewriting the file
// and fox_write is the honest tool.
const maxEdits = 32

type edit struct {
	path    string
	find    string
	replace string
	expect  int
}

func (s *Server) toolApply(_ context.Context, args map[string]any) (*callResult, error) {
	edits, err := parseEdits(args["edits"])
	if err != nil {
		return errorResult("%v", err), nil
	}

	// Validation pass: everything is checked before anything is written, so a
	// rejected call leaves the tree untouched. That property is what makes it
	// safe for an agent to batch a dozen edits.
	type pending struct {
		edit
		full    string
		before  string
		after   string
		matches int
	}
	plan := make([]pending, 0, len(edits))

	for _, e := range edits {
		if e.path == "" {
			return errorResult("every edit needs a path"), nil
		}
		if e.find == "" {
			return errorResult("edit for %s: find must not be empty", e.path), nil
		}
		full, rerr := s.resolve(e.path)
		if rerr != nil {
			return errorResult("%v", rerr), nil
		}
		if isGitInternal(s.relToRoot(full)) {
			return errorResult("edit for %s: refusing to touch .git", e.path), nil
		}
		raw, rerr := os.ReadFile(full)
		if rerr != nil {
			return errorResult("edit for %s: %v (create files with fox_write)", e.path, rerr), nil
		}
		before := string(raw)
		matches := strings.Count(before, e.find)
		if matches == 0 {
			return errorResult("edit for %s: the find text does not appear", e.path), nil
		}
		if e.expect > 0 && matches != e.expect {
			return errorResult("edit for %s: found %d occurrences, expected %d", e.path, matches, e.expect), nil
		}
		plan = append(plan, pending{
			edit:    e,
			full:    full,
			before:  before,
			after:   strings.ReplaceAll(before, e.find, e.replace),
			matches: matches,
		})
	}

	// Apply pass.
	var b strings.Builder
	for _, p := range plan {
		if err := os.WriteFile(p.full, []byte(p.after), 0o644); err != nil {
			return errorResult("write %s: %v", p.path, err), nil
		}
		fmt.Fprintf(&b, "%-40s %d replacement(s)  %s\n",
			s.relToRoot(p.full), p.matches, lineDelta(p.before, p.after))
	}
	fmt.Fprintf(&b, "\n%d edit(s) applied\n", len(plan))
	return textResult("%s", b.String()), nil
}

// lineDelta summarises a change by size, which is enough to notice a runaway
// replacement without printing the whole diff.
func lineDelta(before, after string) string {
	db := strings.Count(after, "\n") - strings.Count(before, "\n")
	delta := func(n int) string {
		if n == 0 {
			return "±0 lines"
		}
		sign := "+"
		if n < 0 {
			sign = ""
		}
		return fmt.Sprintf("%s%d lines", sign, n)
	}
	return delta(db) + fmt.Sprintf(" (%d B -> %d B)", len(before), len(after))
}

func parseEdits(raw any) ([]edit, error) {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("edits must be a non-empty array")
	}
	if len(list) > maxEdits {
		return nil, fmt.Errorf("edits has %d entries, the limit is %d", len(list), maxEdits)
	}
	out := make([]edit, 0, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("edits[%d] is not an object", i)
		}
		e := edit{
			path:    argString(m, "path", ""),
			find:    argString(m, "find", ""),
			replace: argString(m, "replace", ""),
			expect:  argInt(m, "expect", 1),
		}
		// A caller that passes expect: -1 means "do not care".
		if e.expect < 0 {
			e.expect = 0
		}
		out = append(out, e)
	}
	return out, nil
}
