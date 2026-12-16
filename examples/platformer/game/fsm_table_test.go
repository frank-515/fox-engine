package game

import (
	"os"
	"testing"

	"github.com/frank-515/fox-engine/pkg/anim"
)

// The built-in table and the JSON file are the same definition written twice: the
// file is what a designer edits live, the Go table is what a capture, a CI run and
// a player's build fall back to. Two copies of one truth drift, so this reads the
// file and compares it field by field against the built-in.
//
// If this fails after a deliberate change, the fix is to edit both — which is the
// point. A silent divergence would show up as "the demo behaves differently when
// the asset directory happens to be there", the worst kind of bug to chase.
func TestFSMFileMatchesBuiltIn(t *testing.T) {
	data, err := os.ReadFile("../assets/anim/player.fsm.json")
	if err != nil {
		t.Fatalf("read the file: %v", err)
	}
	fromFile, err := anim.LoadFSM(data)
	if err != nil {
		t.Fatalf("parse the file: %v", err)
	}
	built := playerFSM()

	if fromFile.Start != built.Start {
		t.Errorf("start: file %q, built-in %q", fromFile.Start, built.Start)
	}
	if len(fromFile.Params) != len(built.Params) {
		t.Fatalf("params: file %d, built-in %d", len(fromFile.Params), len(built.Params))
	}
	for i := range built.Params {
		if fromFile.Params[i] != built.Params[i] {
			t.Errorf("param %d: file %+v, built-in %+v", i, fromFile.Params[i], built.Params[i])
		}
	}
	if len(fromFile.Nodes) != len(built.Nodes) {
		t.Fatalf("nodes: file %d, built-in %d", len(fromFile.Nodes), len(built.Nodes))
	}
	for i := range built.Nodes {
		if fromFile.Nodes[i].Name != built.Nodes[i].Name ||
			fromFile.Nodes[i].Clip != built.Nodes[i].Clip ||
			fromFile.Nodes[i].Speed != built.Nodes[i].Speed {
			t.Errorf("node %d: file %+v, built-in %+v", i, fromFile.Nodes[i], built.Nodes[i])
		}
	}
	if len(fromFile.Transitions) != len(built.Transitions) {
		t.Fatalf("transitions: file %d, built-in %d", len(fromFile.Transitions), len(built.Transitions))
	}
	for i := range built.Transitions {
		a, b := fromFile.Transitions[i], built.Transitions[i]
		if a.From != b.From || a.To != b.To || a.ExitTime != b.ExitTime ||
			a.Duration != b.Duration || a.Interrupt != b.Interrupt || len(a.When) != len(b.When) {
			t.Errorf("transition %d: file %+v, built-in %+v", i, a, b)
			continue
		}
		for j := range b.When {
			if a.When[j] != b.When[j] {
				t.Errorf("transition %d cond %d: file %+v, built-in %+v", i, j, a.When[j], b.When[j])
			}
		}
	}
}
