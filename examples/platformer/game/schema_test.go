package game

import (
	"testing"

	"github.com/frank-515/fox-engine/internal/demohost/schematest"
)

// TestSnapshotSchema pins the scene document: a field renamed in the struct and
// not in SnapshotKeys (or the other way round) fails here, instead of a tool
// asking for a key nobody produces any more and getting a silent zero.
func TestSnapshotSchema(t *testing.T) {
	schematest.Check(t, platformScene{}, SnapshotKeys)
}
