// Package archtest enforces the layering rules described in PLAN.md.
//
// It runs `go list` on the module and inspects the real import graph, so the
// rules cannot be bypassed by a stray import that "happens to compile". This
// complements the depguard config in .golangci.yml: the test works even when
// golangci-lint is not installed.
//
// NOTE: this test reads the world through exec, so the Go test cache cannot see
// when its answer changes. It stayed green for two phases while four undeclared
// sibling imports were in the tree; only moving the repository invalidated the
// cached "ok". That is why `make check` runs it through the `arch` target with
// -count=1 — run it the same way by hand, never `go test ./internal/archtest`.
package archtest

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/frank-515/fox-engine"

// importsOf returns package -> imported packages, as reported by the Go
// toolchain for the whole module.
func importsOf(t *testing.T) map[string][]string {
	t.Helper()

	cmd := exec.Command("go", "list", "-f", `{{.ImportPath}}|{{join .Imports " "}}`, modulePath+"/...")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list failed: %v", err)
	}

	graph := make(map[string][]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		pkg := parts[0]
		var imports []string
		if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
			imports = strings.Fields(parts[1])
		}
		graph[pkg] = imports
	}
	return graph
}

func internalImports(list []string) []string {
	var out []string
	for _, imp := range list {
		if strings.HasPrefix(imp, modulePath) {
			out = append(out, imp)
		}
	}
	return out
}

// TestCoreIsALeaf forbids the core package from importing anything else in the
// module. core is the bottom of the dependency graph; if it ever reaches up,
// every layer above it becomes untestable in isolation.
func TestCoreIsALeaf(t *testing.T) {
	corePkg := modulePath + "/pkg/core"

	for pkg, imports := range importsOf(t) {
		if pkg != corePkg {
			continue
		}
		for _, imp := range internalImports(imports) {
			t.Errorf("%s must not import %s (core is a leaf package)", pkg, imp)
		}
	}
}

// TestEngineStaysGeneric forbids pkg/engine from importing concrete subsystem
// packages. The facade composes modules through interfaces; if it depended on
// render or physics directly, adding a subsystem would mean editing the facade.
func TestEngineStaysGeneric(t *testing.T) {
	enginePkg := modulePath + "/pkg/engine"
	corePkg := modulePath + "/pkg/core"

	for pkg, imports := range importsOf(t) {
		if pkg != enginePkg {
			continue
		}
		for _, imp := range internalImports(imports) {
			if imp != corePkg {
				t.Errorf("%s must only depend on pkg/core, also imports %s", pkg, imp)
			}
		}
	}
}

// declaredEdges is every place a sibling package is allowed to reach sideways,
// with the reason written next to it.
//
// The rule it replaces was "no sibling imports at all, except ui->text". That
// rule was true when the packages were peers; by P22 four more edges had come
// in (headless drives edit/inspect, dialogue and trigger evaluate script
// conditions) and the exception list had not grown with them. A rule that fails
// four times is not a strict rule, it is a stale one — so the edges are now
// named, argued, and checked for cycles instead of being forbidden wholesale.
var declaredEdges = map[string]string{
	modulePath + "/pkg/ui->" + modulePath + "/pkg/text": "ui lays text out: it needs measure and wrap. text imports nothing internal, so taking ui does not drag in the rest.",

	modulePath + "/pkg/headless->" + modulePath + "/pkg/edit":    "headless is the host: the `edit` command is one of its verbs, and pkg/edit is the implementation (D-264).",
	modulePath + "/pkg/headless->" + modulePath + "/pkg/inspect": "same host role: `inspect` is a command the session offers, and pkg/inspect owns the registry it reads.",
	modulePath + "/pkg/headless->" + modulePath + "/pkg/anim":    "the `anim` command answers with the machine's own snapshot type; pkg/anim is pure data and imports nothing internal, so taking it drags nothing in (D-361).",

	modulePath + "/pkg/netgame->" + modulePath + "/pkg/lockstep": "netgame is the game-facing layer over this protocol: it owns the clock, the input encoding and the lobby, and lockstep owns the tick loop. Splitting them the other way would put matchmaking inside the session.",

	modulePath + "/pkg/render->" + modulePath + "/pkg/shader": "the renderer is what hands a program to the device: Sprite.Shader is a name and DrawTrianglesShader needs the compiled program. pkg/shader imports only ebiten, so taking it drags nothing in (D-366).",

	modulePath + "/pkg/light->" + modulePath + "/pkg/render": "a light map is an offscreen target: pkg/render already owns Target, Clear and the allocation counters, and re-implementing that here would be a second answer to the same question (D-372).",
	modulePath + "/pkg/light->" + modulePath + "/pkg/shader": "the lighting is two Kage programs; light composes them and must be able to name them. Same leaf as render's edge, so no cycle (D-372).",

	modulePath + "/pkg/debug->" + modulePath + "/pkg/meminfo":    "the F3 panel prints the memory block itself: meminfo is a leaf that reads runtime.MemStats and imports nothing internal, so every game gets the panel without registering a section (D-394).",
	modulePath + "/pkg/headless->" + modulePath + "/pkg/meminfo": "the `mem` verb answers with meminfo's own snapshot type, so a tool and the panel report the same fields (D-394).",

	modulePath + "/pkg/dialogue->" + modulePath + "/pkg/script": "a dialogue choice is gated by script.Cond; script is a leaf evaluator with no imports of its own.",
	modulePath + "/pkg/trigger->" + modulePath + "/pkg/script":  "a zone fires on script.Cond for the same reason.",

	// pkg/demohost is the host glue every game shares: the headless World, the
	// capture pair, the pause and settings pages. It is the one package meant to
	// sit on top of several subsystems at once, so its edges are listed whole
	// rather than discovered one at a time. None of the targets import demohost.
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/headless":  "the host implements headless.World: that is the contract it exists to satisfy.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/ui":        "pause, settings and save pages are ui scenes, and the widget dump/gesture verbs walk them.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/input":     "the window host turns key events into the action names the headless verbs use.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/audio":     "the volume rows of the settings page read and write the mixer buses.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/settings":  "the settings page edits a settings.File and saves it back.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/save":      "the save page lists and deletes the slots the save package owns.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/appdir":    "logs, settings and crash bundles live under the per-app data folder.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/crash":     "the window host wraps the game loop in crash.Guard so a panic leaves a bundle behind.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/buildinfo": "the version row and log header print the build identity.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/i18n":      "every label on the host pages is translated through i18n.T.",
	modulePath + "/pkg/demohost->" + modulePath + "/pkg/text":      "the host pages measure and lay text out through pkg/text.",
}

// floorPackages are shared by everyone and need no declaration.
var floorPackages = map[string]bool{
	modulePath + "/pkg/core":   true,
	modulePath + "/pkg/engine": true,
}

// TestSubsystemsDoNotImportEachOther keeps an import between two sibling
// packages from being a silent decision: each edge must be declared above, and
// the declared graph must stay acyclic. A cycle would mean two packages that
// can only be built, tested and versioned together.
func TestSubsystemsDoNotImportEachOther(t *testing.T) {
	graph := importsOf(t)

	edges := map[string][]string{}
	for pkg, imports := range graph {
		if !strings.HasPrefix(pkg, modulePath+"/pkg/") {
			continue
		}
		for _, imp := range internalImports(imports) {
			if floorPackages[imp] || imp == pkg {
				continue
			}
			// pkg/a/... may import pkg/a/... (its own subtree).
			if strings.HasPrefix(imp, pkg+"/") || strings.HasPrefix(pkg, imp+"/") {
				continue
			}
			if _, ok := declaredEdges[pkg+"->"+imp]; !ok {
				t.Errorf("%s imports sibling %s with no declared edge.\n"+
					"Either remove the import, or add it to declaredEdges with the reason:\n"+
					"    %q: \"...\"", pkg, imp, pkg+"->"+imp)
			}
			edges[pkg] = append(edges[pkg], imp)
		}
	}

	// A declaration nobody uses is the mirror image of an undeclared edge: it
	// reads as a live exception and quietly stops being true.
	for edge := range declaredEdges {
		parts := strings.SplitN(edge, "->", 2)
		if len(parts) != 2 || !slices.Contains(edges[parts[0]], parts[1]) {
			t.Errorf("declaredEdges has %q, but %s does not import %s any more — delete the entry",
				edge, parts[0], parts[1])
		}
	}

	for _, cycle := range findCycles(edges) {
		t.Errorf("sibling import cycle: %s", strings.Join(cycle, " -> "))
	}
}

// findCycles reports each strongly connected component bigger than one package,
// as a path, so the message reads like a route instead of a set of names.
func findCycles(edges map[string][]string) [][]string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string
	var out [][]string

	var visit func(string)
	visit = func(pkg string) {
		color[pkg] = gray
		stack = append(stack, pkg)
		for _, next := range edges[pkg] {
			switch color[next] {
			case gray:
				// Found the back edge: slice the stack from next to the top.
				for i, p := range stack {
					if p == next {
						cyc := append([]string(nil), stack[i:]...)
						out = append(out, append(cyc, next))
						break
					}
				}
			case white:
				visit(next)
			}
		}
		stack = stack[:len(stack)-1]
		color[pkg] = black
	}

	for pkg := range edges {
		if color[pkg] == white {
			visit(pkg)
		}
	}
	return out
}

// TestEngineDoesNotImportExamples keeps the library shippable: a dependency on
// the demos would drag demo assets into every consumer.
func TestEngineDoesNotImportExamples(t *testing.T) {
	for pkg, imports := range importsOf(t) {
		if !strings.HasPrefix(pkg, modulePath+"/pkg/") && !strings.HasPrefix(pkg, modulePath+"/internal/") {
			continue
		}
		// internal/demos *is* the table of examples: naming a demo is its whole
		// job, and it is not part of the shipped library (nothing under pkg/
		// imports it).
		if pkg == modulePath+"/internal/demos" {
			continue
		}
		for _, imp := range internalImports(imports) {
			if strings.HasPrefix(imp, modulePath+"/examples") {
				t.Errorf("%s must not import %s", pkg, imp)
			}
		}
	}
}
