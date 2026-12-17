//go:build steam && windows

package steam

import "syscall"

// dlopenSteam loads a DLL by name through the Win32 loader; purego's
// RegisterLibFunc resolves symbols with GetProcAddress on Windows.
func dlopenSteam(name string) (uintptr, error) {
	h, err := syscall.LoadLibrary(name)
	return uintptr(h), err
}
