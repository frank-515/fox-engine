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
	check := func(file string, re *regexp.Regexp, want []int, label string) {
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
					problems = append(problems, fmt.Sprintf("%s:%d: %s says %d, tree has %d", file, line, label, got[i], want[i]))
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
		[]int{m.lines / 1000, m.lines / 100 % 10}, "line count (.1k)")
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

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
