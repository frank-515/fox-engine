package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The committed .glb is an output of this package. If the two disagree, one of
// them is stale — and a stale asset is the kind of drift nobody notices until a
// screenshot changes for no reason. The test compares bytes, not intent.
func TestCommittedLanternMatchesGenerator(t *testing.T) {
	want, err := buildLantern()
	if err != nil {
		t.Fatalf("buildLantern: %v", err)
	}
	path := filepath.Join("..", "..", "examples", "diorama", "assets", "lantern.glb")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is %d bytes and stale: the generator makes %d bytes.\n"+
			"Run `make gltf` and commit the result.", path, len(got), len(want))
	}
}
