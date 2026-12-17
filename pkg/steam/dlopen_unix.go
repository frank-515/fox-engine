//go:build steam && (darwin || linux || freebsd || netbsd)

package steam

import "github.com/ebitengine/purego"

// dlopenSteam opens a shared library with lazy symbol resolution across the
// process, the mode the Steamworks redistributables expect.
func dlopenSteam(name string) (uintptr, error) {
	return purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}
