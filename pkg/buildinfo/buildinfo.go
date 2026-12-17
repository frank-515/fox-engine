// Package buildinfo carries the three facts a "help us fix this" report needs:
// which version, which commit, which day.
//
// The values are set by the linker, not by a generated file:
//
//	go build -ldflags "-X .../pkg/buildinfo.Version=v0.30.0 \
//	  -X .../pkg/buildinfo.Commit=$(git rev-parse --short HEAD) \
//	  -X .../pkg/buildinfo.Date=$(date -u +%Y-%m-%d)"
//
// A generated file would be a second thing to keep in step with the build, and it
// would make every build dirty the tree. `go build` without the flags still works
// and says "dev", which is the honest answer for a binary someone just compiled.
package buildinfo

import (
	"fmt"
	"runtime"
	"strings"
)

// Version is the release tag, e.g. "v0.30.0". Empty means a source build.
var Version = ""

// Commit is the short git hash. Empty when built outside a checkout.
var Commit = ""

// Date is the build day, UTC, YYYY-MM-DD.
var Date = ""

// App is the product name the bundle, crash folder, log folder and window
// title use. It is a var (not a const) so a game binary can rename itself with
//
//	-ldflags "-X .../pkg/buildinfo.App=splinter"
//
// which keeps a shipped game's logs and crash bundles out of the engine's "Fox"
// folder; source builds of the engine keep the default.
var App = "Fox"

// Release reports whether this binary came from a tagged build.
func Release() bool { return Version != "" }

// Tag returns the version, or "dev" for a build from source.
func Tag() string {
	if Version == "" {
		return "dev"
	}
	return Version
}

// String is one line, in the order a bug report reads best: name, version,
// commit, build day, then the platform the binary actually runs on.
//
//	runtime.Version() is included because "which Go" decides whether a crash is
//	ours or the toolchain's, and it is the first thing anyone asks.
func String() string {
	parts := []string{App, Tag()}
	if Commit != "" {
		parts = append(parts, Commit)
	}
	if Date != "" {
		parts = append(parts, Date)
	}
	line := strings.Join(parts, " ")
	return fmt.Sprintf("%s  %s %s/%s", line, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
