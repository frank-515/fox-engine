package mcpserver

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// maxReadBytes keeps a single read from blowing up the model's context.
const maxReadBytes = 2 << 20

// skippedDirs never show up in listings or searches.
var skippedDirs = map[string]bool{
	".git": true, "dist": true, "node_modules": true, ".cache": true, "bin": true,
}

func (s *Server) toolTree(_ context.Context, args map[string]any) (*callResult, error) {
	root, err := s.resolve(argString(args, "path", "."))
	if err != nil {
		return errorResult("%v", err), nil
	}
	depth := argInt(args, "depth", 2)
	if depth < 1 {
		depth = 1
	}
	if depth > 6 {
		depth = 6
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s/\n", s.relToRoot(root))

	entries := 0
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil || rel == "." {
			return nil
		}
		level := strings.Count(rel, string(os.PathSeparator))
		if d.IsDir() && skippedDirs[d.Name()] {
			// Do not list it: .git is noise, and dist is build output.
			return fs.SkipDir
		}
		if d.IsDir() && level >= depth {
			fmt.Fprintf(&b, "%s%s/\n", strings.Repeat("  ", level), d.Name())
			entries++
			return fs.SkipDir
		}
		if entries >= 500 {
			return fs.SkipAll
		}
		if d.IsDir() {
			fmt.Fprintf(&b, "%s%s/\n", strings.Repeat("  ", level), d.Name())
		} else {
			info, ierr := d.Info()
			size := int64(0)
			if ierr == nil {
				size = info.Size()
			}
			fmt.Fprintf(&b, "%s%s  (%s)\n", strings.Repeat("  ", level), d.Name(), humanSize(size))
		}
		entries++
		return nil
	})
	if walkErr != nil && walkErr != fs.SkipAll {
		return errorResult("walk %s: %v", s.relToRoot(root), walkErr), nil
	}
	if entries >= 500 {
		b.WriteString("\n[listing truncated at 500 entries]\n")
	}
	return textResult("%s", b.String()), nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (s *Server) toolRead(_ context.Context, args map[string]any) (*callResult, error) {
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
	if info.IsDir() {
		return errorResult("%s is a directory; use fox_tree", path), nil
	}
	if info.Size() > maxReadBytes {
		return errorResult("%s is %s, larger than the %s read limit", path, humanSize(info.Size()), humanSize(maxReadBytes)), nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return errorResult("read %s: %v", path, err), nil
	}
	if isBinary(data) {
		return errorResult("%s looks binary (%s)", path, humanSize(info.Size())), nil
	}

	lines := strings.Split(string(data), "\n")
	start := argInt(args, "startLine", 1)
	if start < 1 {
		start = 1
	}
	if start > len(lines) {
		return errorResult("%s has only %d lines, startLine %d is past the end", path, len(lines), start), nil
	}
	maxLines := argInt(args, "maxLines", 400)
	if maxLines < 1 {
		maxLines = 400
	}
	end := start - 1 + maxLines
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s  (lines %d-%d of %d)\n", s.relToRoot(full), start, end, len(lines))
	for i := start; i <= end; i++ {
		fmt.Fprintf(&b, "%5d| %s\n", i, lines[i-1])
	}
	if end < len(lines) {
		fmt.Fprintf(&b, "... %d more lines; pass startLine=%d\n", len(lines)-end, end+1)
	}
	return textResult("%s", b.String()), nil
}

func isBinary(data []byte) bool {
	probe := data
	if len(probe) > 8000 {
		probe = probe[:8000]
	}
	for _, c := range probe {
		if c == 0 {
			return true
		}
	}
	return false
}

func (s *Server) toolWrite(_ context.Context, args map[string]any) (*callResult, error) {
	path := argString(args, "path", "")
	if path == "" {
		return errorResult("path is required"), nil
	}
	content, ok := args["content"].(string)
	if !ok {
		return errorResult("content is required and must be a string"), nil
	}
	full, err := s.resolve(path)
	if err != nil {
		return errorResult("%v", err), nil
	}
	if isGitInternal(s.relToRoot(full)) {
		return errorResult("refusing to write inside .git"), nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return errorResult("mkdir: %v", err), nil
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return errorResult("write %s: %v", path, err), nil
	}
	return textResult("wrote %s (%s, %d lines)", s.relToRoot(full), humanSize(int64(len(content))), strings.Count(content, "\n")+1), nil
}

func isGitInternal(rel string) bool {
	return rel == ".git" || strings.HasPrefix(rel, ".git/") || strings.HasPrefix(rel, ".git"+string(os.PathSeparator))
}

func (s *Server) toolGrep(_ context.Context, args map[string]any) (*callResult, error) {
	pattern := argString(args, "pattern", "")
	if pattern == "" {
		return errorResult("pattern is required"), nil
	}
	expr := pattern
	if argBool(args, "ignoreCase", false) {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return errorResult("bad regexp %q: %v", pattern, err), nil
	}
	glob := argString(args, "glob", "")
	limit := argInt(args, "maxResults", 80)
	if limit < 1 {
		limit = 80
	}

	var out []string
	scanned := 0
	walkErr := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skippedDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(s.root, path)
		if relErr != nil {
			return nil
		}
		if glob != "" && !matchGlob(glob, rel, d.Name()) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || info.Size() > maxReadBytes {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil || isBinary(data) {
			return nil
		}
		scanned++
		for i, line := range strings.Split(string(data), "\n") {
			if len(out) >= limit {
				return fs.SkipAll
			}
			if re.MatchString(line) {
				trimmed := line
				if len(trimmed) > 200 {
					trimmed = trimmed[:200] + "…"
				}
				out = append(out, fmt.Sprintf("%s:%d: %s", rel, i+1, strings.TrimRight(trimmed, "\r")))
			}
		}
		return nil
	})
	if walkErr != nil && walkErr != fs.SkipAll {
		return errorResult("walk: %v", walkErr), nil
	}
	if len(out) == 0 {
		return textResult("no matches for %q in %d scanned files", pattern, scanned), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d matches for %q (scanned %d files)\n", len(out), pattern, scanned)
	b.WriteString(strings.Join(out, "\n"))
	if len(out) >= limit {
		fmt.Fprintf(&b, "\n[stopped at maxResults=%d]", limit)
	}
	return textResult("%s", b.String()), nil
}

// matchGlob compares a pattern against the repo-relative path or the base name,
// so both "*.go" and "pkg/render/*" work.
func matchGlob(glob, rel, base string) bool {
	if ok, _ := filepath.Match(glob, rel); ok {
		return true
	}
	ok, _ := filepath.Match(glob, base)
	return ok
}

// docFiles are the design documents, in the order a reader should meet them.
var docFiles = []string{
	"README.md", "PLAN.md", "CHANGELOG.md", "docs/DECISIONS.md", "docs/MCP.md",
}

func (s *Server) toolDocs(_ context.Context, args map[string]any) (*callResult, error) {
	query := strings.ToLower(strings.TrimSpace(argString(args, "query", "")))
	if query == "" {
		return errorResult("query is required"), nil
	}
	limit := argInt(args, "maxResults", 8)
	if limit < 1 {
		limit = 8
	}

	files := append([]string{}, docFiles...)
	// Every ADR is a document too; pick them up from disk rather than listing
	// them in a constant that would rot.
	adrs, _ := filepath.Glob(filepath.Join(s.root, "docs", "adr", "*.md"))
	sort.Strings(adrs)
	seen := make(map[string]bool)
	for _, f := range files {
		seen[f] = true
	}
	for _, abs := range adrs {
		if rel, err := filepath.Rel(s.root, abs); err == nil && !seen[rel] {
			files = append(files, rel)
		}
	}

	var b strings.Builder
	hits := 0
	for _, rel := range files {
		if hits >= limit {
			break
		}
		data, err := os.ReadFile(filepath.Join(s.root, rel))
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if hits >= limit {
				break
			}
			if !strings.Contains(strings.ToLower(line), query) {
				continue
			}
			hits++
			fmt.Fprintf(&b, "--- %s:%d", rel, i+1)
			if h := nearestHeading(lines, i); h != "" {
				fmt.Fprintf(&b, "  [%s]", h)
			}
			b.WriteString("\n")
			lo := i - 2
			if lo < 0 {
				lo = 0
			}
			hi := i + 2
			if hi >= len(lines) {
				hi = len(lines) - 1
			}
			for j := lo; j <= hi; j++ {
				fmt.Fprintf(&b, "%5d| %s\n", j+1, strings.TrimRight(lines[j], "\r"))
			}
			b.WriteString("\n")
		}
	}
	if hits == 0 {
		return textResult("no matches for %q in %s", query, strings.Join(files, ", ")), nil
	}
	return textResult("%s", b.String()), nil
}

// nearestHeading walks back to the closest Markdown heading, which is what makes
// a doc hit readable: "PLAN.md:214 [## 六、里程碑]" tells you where you are.
func nearestHeading(lines []string, from int) string {
	for i := from; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "#") {
			return strings.TrimSpace(lines[i])
		}
	}
	return ""
}
