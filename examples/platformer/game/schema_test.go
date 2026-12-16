package game

import (
	"slices"
	"testing"

	"github.com/frank-515/fox-engine/internal/demohost"
)

// TestSnapshotSchema pins the scene document: a field renamed in the struct and
// not in SnapshotKeys (or the other way round) fails here, instead of a tool
// asking for a key nobody produces any more and getting a silent zero.
func TestSnapshotSchema(t *testing.T) {
	got, err := demohost.Keys(platformScene{})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	if !slices.Equal(got, SnapshotKeys) {
		t.Fatalf("snapshot schema drifted\n got: %v\nwant: %v", got, SnapshotKeys)
	}
}
