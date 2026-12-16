package main

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/internal/demos"
)

// A filter that eats itself: -only topdown must return one shot, not "the first
// match and then, because the set is empty, everything".
func TestSelectShotsKeepsTheRequest(t *testing.T) {
	all := []demos.Shot{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	shots, missing := selectShots(all, "b")
	if len(shots) != 1 || shots[0].Name != "b" {
		t.Fatalf("want exactly b, got %v", names(shots))
	}
	if len(missing) != 0 {
		t.Fatalf("unexpected missing: %v", missing)
	}
}

func TestSelectShotsEmptyMeansAll(t *testing.T) {
	all := []demos.Shot{{Name: "a"}, {Name: "b"}}
	shots, _ := selectShots(all, " , ")
	if len(shots) != 2 {
		t.Fatalf("want both, got %v", names(shots))
	}
}

func TestSelectShotsReportsUnknownNames(t *testing.T) {
	all := []demos.Shot{{Name: "a"}}
	_, missing := selectShots(all, "a,zz,mm")
	if strings.Join(missing, ",") != "mm,zz" {
		t.Fatalf("want mm,zz sorted, got %v", missing)
	}
}

func TestSelectShotsCommaList(t *testing.T) {
	all := []demos.Shot{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	shots, _ := selectShots(all, "a, c")
	if got := strings.Join(names(shots), ","); got != "a,c" {
		t.Fatalf("want a,c in registry order, got %s", got)
	}
}

func names(s []demos.Shot) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = x.Name
	}
	return out
}
