package buildinfo

import (
	"strings"
	"testing"
)

// A source build must say "dev" rather than an empty string: the string ends up
// in a crash report and in the About row, and "Fox  " is not an answer.
func TestSourceBuildSaysDev(t *testing.T) {
	old := Version
	Version = ""
	defer func() { Version = old }()

	if Tag() != "dev" {
		t.Fatalf("Tag() = %q, want dev", Tag())
	}
	if Release() {
		t.Fatal("a build without -X must not claim to be a release")
	}
	if !strings.HasPrefix(String(), "Fox dev") {
		t.Fatalf("String() = %q", String())
	}
}

func TestTaggedBuildReportsEverything(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	Version, Commit, Date = "v0.30.0", "abc1234", "2026-12-17"
	defer func() { Version, Commit, Date = oldV, oldC, oldD }()

	got := String()
	for _, want := range []string{"Fox v0.30.0", "abc1234", "2026-12-17", "go1."} {
		if !strings.Contains(got, want) {
			t.Errorf("%q does not contain %q", got, want)
		}
	}
	if !Release() {
		t.Error("a tagged build must report Release()")
	}
}
