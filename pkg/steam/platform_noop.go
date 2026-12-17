//go:build !steam

package steam

// platformOpen returns the noop backend in default builds.
func platformOpen(appID uint32) Stats {
	return NewNoop()
}
