// Package schematest is the one-line schema assertion every demo's test used to
// spell out by hand.
//
// Five copies of "marshal the doc struct, read the keys, compare with
// SnapshotKeys" is five places for the comparison to drift (one of them compared
// lengths, not contents). The body lives here once; each demo's test names its own
// document and its own expected keys, which is the only part that differs.
package schematest

import (
	"slices"
	"testing"

	"github.com/frank-515/fox-engine/internal/demohost"
)

// Check fails when the keys a snapshot document produces are not exactly want,
// in order. It catches both directions: a field renamed in the struct and not in
// the key list, and a key list that promises a field nobody fills — the second
// kind is what a tool sees as a silent zero.
func Check(t *testing.T, doc any, want []string) {
	t.Helper()
	got, err := demohost.Keys(doc)
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("snapshot schema drifted\n got: %v\nwant: %v", got, want)
	}
}
