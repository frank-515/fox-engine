// Command doccheck reconciles the numbers the docs claim with the numbers the
// tree actually has.
//
// Every release this repository grew a paragraph that said "48 packages, 472
// tests, 9 baselines" and every release one of those numbers was wrong, because
// nothing ever compared them to anything. A human updating five files by hand
// will lose; the fix is not discipline, it is a gate.
//
// Scope is deliberate: only *current-state* claims are checked. Passages that
// describe a past milestone ("v0.16 shipped 9 baselines") are history and must
// not be rewritten, so the checker reads an explicit list of sites instead of
// grepping the whole docs tree.
//
// Usage:
//
//	go run ./internal/doccheck
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/internal/demos"
	"github.com/frank-515/fox-engine/internal/mcpserver"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// module is the import path every package under ./... carries.
const module = "github.com/frank-515/fox-engine/"

// metrics is everything the docs are allowed to quote.
type metrics struct {
	packages  int
	pkg       int
	internal  int
	cmd       int
	examples  int
	lines     int
	tests     int
	benches   int
	tools     int
	providers int
	hdTools   int
	demos     int
	shots     int
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fail("doccheck: %v", err)
	}
	m, err := measure(root)
	if err != nil {
		fail("doccheck: %v", err)
	}

	var problems []string
	// group names are optional: when a claim has several numbers ("52.0k" is
	// three: 52, 0 and k) an error that says "says 0, tree has 1" makes the
	// reader guess which one. The matched text is printed for the same reason.
	check := func(file string, re *regexp.Regexp, want []int, label string, group ...string) {
		path := filepath.Join(root, file)
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", file, err))
			return
		}
		found := re.FindAllStringSubmatchIndex(string(data), -1)
		if len(found) == 0 {
			problems = append(problems, fmt.Sprintf("%s: no claim matching %q (the site moved: update doccheck)", file, re.String()))
			return
		}
		for _, at := range found {
			var got []int
			for i := 2; i < len(at); i += 2 {
				n, _ := strconv.Atoi(string(data)[at[i]:at[i+1]])
				got = append(got, n)
			}
			if len(got) != len(want) {
				problems = append(problems, fmt.Sprintf("%s: %s has %d numbers, want %d", file, label, len(got), len(want)))
				continue
			}
			for i := range want {
				if got[i] != want[i] {
					line := 1 + strings.Count(string(data)[:at[0]], "\n")
					where := label
					if i < len(group) {
						where += " [" + group[i] + "]"
					}
					problems = append(problems, fmt.Sprintf("%s:%d: %s says %d, tree has %d (claim: %q)",
						file, line, where, got[i], want[i], string(data)[at[0]:at[1]]))
				}
			}
		}
	}

	// docs/STATUS.md — the one-page summary. These are the paragraph and table
	// sentences that read as present tense.
	check("docs/STATUS.md",
		regexp.MustCompile(`\*\*(\d+) 个包\*\*（(\d+) 个 `+"`pkg`"+` \+ (\d+) 个 `+"`internal`"+` \+ (\d+) 个 `+"`cmd`"+` \+ (\d+) 个示例包）`),
		[]int{m.packages, m.pkg, m.internal, m.cmd, m.examples}, "package census")
	check("docs/STATUS.md",
		regexp.MustCompile(`\*\*(\d+) 个测试函数 \+ (\d+) 个基准\*\*`),
		[]int{m.tests, m.benches}, "test census")
	check("docs/STATUS.md",
		regexp.MustCompile(`约 (\d+)\.(\d)k 行 Go`),
		[]int{m.lines / 1000, m.lines / 100 % 10}, "line count (.1k)", "thousands", "hundreds")
	check("docs/STATUS.md",
		regexp.MustCompile(`视觉回归（(\d+) 张基线`),
		[]int{m.shots}, "baseline count")
	check("docs/STATUS.md",
		regexp.MustCompile(`MCP over stdio，(\d+) 个工具 / (\d+) 个 provider`),
		[]int{m.tools, m.providers}, "MCP tool census")
	check("docs/STATUS.md",
		regexp.MustCompile("MCP 协议、(\\d+) 个工具（(\\d+) 个 provider）"),
		[]int{m.tools, m.providers}, "MCP table row")

	// docs/MCP.md — the integrator's contract.
	check("docs/MCP.md",
		regexp.MustCompile(`(\d+) tools in (\w+) providers`),
		[]int{m.tools, m.providers}, "MCP tool sentence")

	// docs/MCP.md's tool table is the only place an agent learns what exists
	// besides tools/list, so it has to name every tool exactly once. A count
	// check cannot see this: 47 rows of 45 tools still adds up.
	srv, err := mcpserver.New(root, "doccheck")
	if err != nil {
		fail("doccheck: %v", err)
	}
	if probs := checkToolTable(root, srv); len(probs) > 0 {
		problems = append(problems, probs...)
	}

	// The command table is the protocol's contract with every client; a command
	// that exists but is not in it is a command only the source knows about.
	if probs := checkCommandTable(root); len(probs) > 0 {
		problems = append(problems, probs...)
	}

	// docs/HEADLESS.md — the protocol's own tool count.
	check("docs/HEADLESS.md",
		regexp.MustCompile(`暴露 (\d+) 个工具`),
		[]int{m.hdTools}, "headless tool count")

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "doccheck: "+p)
		}
		fmt.Fprintf(os.Stderr, "doccheck: %d problem(s) — the tree is the truth; fix the docs\n", len(problems))
		os.Exit(1)
	}
	fmt.Printf("doccheck: %d packages, %d tests, %d tools, %d baselines — all claims match\n",
		m.packages, m.tests, m.tools, m.shots)
}

func measure(root string) (metrics, error) {
	var m metrics

	out, err := exec.Command("go", "list", "./...").Output()
	if err != nil {
		return m, fmt.Errorf("go list: %w", err)
	}
	// Count from go list, not from directories: a directory without a buildable
	// package is not a package, and the docs promise packages.
	for _, p := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if p == "" {
			continue
		}
		m.packages++
		rest := strings.TrimPrefix(strings.TrimPrefix(p, module), "./")
		i := strings.Index(rest, "/")
		if i < 0 {
			continue
		}
		switch rest[:i] {
		case "pkg":
			m.pkg++
		case "internal":
			m.internal++
		case "cmd":
			m.cmd++
		case "examples":
			m.examples++
		}
	}

	fset := token.NewFileSet()
	for _, top := range []string{"pkg", "internal", "cmd", "examples"} {
		err := filepath.Walk(filepath.Join(root, top), func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			m.lines += strings.Count(string(data), "\n")
			if !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, data, 0)
			if err != nil {
				return err
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil {
					continue
				}
				switch {
				case strings.HasPrefix(fn.Name.Name, "Test"):
					m.tests++
				case strings.HasPrefix(fn.Name.Name, "Benchmark"):
					m.benches++
				}
			}
			return nil
		})
		if err != nil {
			return m, err
		}
	}

	s, err := mcpserver.New(root, "doccheck")
	if err != nil {
		return m, err
	}
	m.tools = len(s.Tools())
	m.providers = len(s.Providers())
	m.hdTools = len(s.ToolsUnder("headless"))

	m.demos = len(demos.All())
	m.shots = len(demos.Shots())
	return m, nil
}

// checkToolTable compares the rows of docs/MCP.md's tool table with the server's
// registry: every tool documented, nothing documented that does not exist.
func checkToolTable(root string, s *mcpserver.Server) []string {
	path := filepath.Join(root, "docs", "MCP.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("docs/MCP.md: %v", err)}
	}
	row := regexp.MustCompile("(?m)^\\| *([a-z0-9_-]+) *\\| *`(fox_[a-z0-9_]+)` *\\|")
	have := make(map[string]string) // tool -> provider cell
	for _, m := range row.FindAllStringSubmatch(string(data), -1) {
		have[m[2]] = m[1]
	}
	var problems []string
	for _, name := range s.Tools() {
		if _, ok := have[name]; !ok {
			problems = append(problems, fmt.Sprintf("docs/MCP.md: tool %s has no row in the tool table", name))
		}
	}
	for name, prov := range have {
		found := false
		for _, n := range s.ToolsUnder(prov) {
			if n == name {
				found = true
				break
			}
		}
		if !found {
			problems = append(problems, fmt.Sprintf("docs/MCP.md: row %s (under %q) is not a tool this server has", name, prov))
		}
	}
	return problems
}

// checkCommandTable compares pkg/headless.Commands with the rows of the command
// table in docs/HEADLESS.md, in both directions.
func checkCommandTable(root string) []string {
	path := filepath.Join(root, "docs", "HEADLESS.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("docs/HEADLESS.md: %v", err)}
	}
	text := string(data)
	start := strings.Index(text, "## 三、命令")
	end := strings.Index(text, "### UI 命令为什么和精灵分开")
	if start < 0 || end < start {
		return []string{"docs/HEADLESS.md: the command section moved (update doccheck)"}
	}
	sect := text[start:end]
	row := regexp.MustCompile("(?m)^\\| *`([a-z]+)` *\\|")
	have := make(map[string]bool)
	for _, m := range row.FindAllStringSubmatch(sect, -1) {
		have[m[1]] = true
	}
	var problems []string
	for _, c := range headless.Commands {
		if !have[c] {
			problems = append(problems, fmt.Sprintf("docs/HEADLESS.md: command %s has no row in the table", c))
		}
	}
	known := make(map[string]bool, len(headless.Commands))
	for _, c := range headless.Commands {
		known[c] = true
	}
	for c := range have {
		if !known[c] {
			problems = append(problems, fmt.Sprintf("docs/HEADLESS.md: row %s is not a command the protocol accepts", c))
		}
	}
	return problems
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
