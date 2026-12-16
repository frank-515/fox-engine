// Package archtest enforces the layering rules described in PLAN.md.
//
// It runs `go list` on the module and inspects the real import graph, so the
// rules cannot be bypassed by a stray import that "happens to compile". This
// complements the depguard config in .golangci.yml: the test works even when
// golangci-lint is not installed.
package archtest

import (
	"os/exec"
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

// TestSubsystemsDoNotImportEachOther keeps sibling packages independent, which
// is what lets a project take render without dragging in physics.
func TestSubsystemsDoNotImportEachOther(t *testing.T) {
	// core and engine are the shared floor. One deliberate upward edge is named
	// here rather than left implicit: ui lays text out, so it needs the text
	// package's measure and wrap. text imports nothing internal, so the edge is a
	// one-way street and taking ui does not drag in the rest.
	allowed := map[string]bool{
		modulePath + "/pkg/core":   true,
		modulePath + "/pkg/engine": true,
		modulePath + "/pkg/text":   true,
	}

	for pkg, imports := range importsOf(t) {
		if !strings.HasPrefix(pkg, modulePath+"/pkg/") {
			continue
		}
		for _, imp := range internalImports(imports) {
			if allowed[imp] || imp == pkg {
				continue
			}
			// pkg/a/... may import pkg/a/... (its own subtree).
			if strings.HasPrefix(imp, pkg+"/") || strings.HasPrefix(pkg, imp+"/") {
				continue
			}
			t.Errorf("%s imports sibling subsystem %s; subsystems must stay independent", pkg, imp)
		}
	}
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
