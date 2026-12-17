//go:build steam

package steam

// Live Steamworks bridge built with: go build -tags steam
//
// It loads steam_api64.dll / libsteam_api.so / libsteam_api.dylib at runtime
// through purego so the default build has no Steam dependency and never needs
// cgo. Only the synchronous parts of the flat API are touched here:
// Init, RunCallbacks, Shutdown, achievement unlock, integer stats and
// StoreStats. Leaderboard uploads are asynchronous in Steamworks and are
// deliberately left to the game-side queue (the noop UploadScore also returns
// false), so nothing is ever lost while the async bridge is out of scope.

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
)

type live struct {
	mu     sync.Mutex
	lib    uintptr
	user   uintptr
	apiSet map[string]bool

	fnInit         func() bool
	fnShutdown     func()
	fnRunCallbacks func()
	fnRestart      func(uint32) bool
	fnUserStats    func() uintptr
	fnSetAchieve   func(uintptr, string) bool
	fnStoreStats   func(uintptr) bool
	fnSetStatI32   func(uintptr, string, int32) bool
	fnGetStatI32   func(uintptr, string, *int32) bool
	fnRequestStats func(uintptr) bool
}

var (
	once     sync.Once
	instance Stats = NewNoop()
)

func platformOpen(appID uint32) Stats {
	once.Do(func() {
		if l, err := openLive(appID); err == nil {
			instance = l
		}
	})
	return instance
}

func openLive(appID uint32) (*live, error) {
	names := []string{"libsteam_api.dylib", "libsteam_api.so", "steam_api64.dll", "steam_api.dll"}
	if runtime.GOOS == "windows" {
		names = []string{"steam_api64.dll", "steam_api.dll"}
	}
	var lib uintptr
	var err error
	for _, n := range names {
		lib, err = dlopenSteam(n)
		if err == nil {
			break
		}
	}
	if lib == 0 {
		return nil, fmt.Errorf("steam: library not found: %v", err)
	}
	l := &live{lib: lib, apiSet: map[string]bool{}}
	// purego v0.11 panics when a symbol is missing; tryBind turns that into a
	// plain false so a mismatched steam_api version degrades gracefully.
	tryBind := func(ptr any, name string) (ok bool) {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		purego.RegisterLibFunc(ptr, lib, name)
		return true
	}
	required := []struct {
		ptr  any
		name string
	}{
		{&l.fnInit, "SteamAPI_Init"},
		{&l.fnShutdown, "SteamAPI_Shutdown"},
		{&l.fnRunCallbacks, "SteamAPI_RunCallbacks"},
		{&l.fnUserStats, "SteamAPI_SteamUserStats_v012"},
		{&l.fnSetAchieve, "SteamAPI_ISteamUserStats_SetAchievement"},
		{&l.fnStoreStats, "SteamAPI_ISteamUserStats_StoreStats"},
		{&l.fnSetStatI32, "SteamAPI_ISteamUserStats_SetStatInt32"},
		{&l.fnGetStatI32, "SteamAPI_ISteamUserStats_GetStatInt32"},
	}
	for _, r := range required {
		if !tryBind(r.ptr, r.name) {
			return nil, fmt.Errorf("steam: symbol %s not found", r.name)
		}
	}
	tryBind(&l.fnRestart, "SteamAPI_RestartAppIfNecessary")
	tryBind(&l.fnRequestStats, "SteamAPI_ISteamUserStats_RequestCurrentStats")
	if l.fnRestart != nil && appID != 0 && l.fnRestart(appID) {
		return nil, fmt.Errorf("steam: relaunched through Steam")
	}
	if !l.fnInit() {
		return nil, fmt.Errorf("steam: SteamAPI_Init failed")
	}
	l.user = l.fnUserStats()
	if l.user == 0 {
		return nil, fmt.Errorf("steam: no user stats interface")
	}
	if l.fnRequestStats != nil {
		l.fnRequestStats(l.user)
	}
	return l, nil
}

func (l *live) Available() bool { return true }

func (l *live) Unlock(api string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.apiSet[api] {
		return false
	}
	l.apiSet[api] = true
	return l.fnSetAchieve(l.user, api)
}

func (l *live) SetStat(api string, value int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fnSetStatI32(l.user, api, value)
}

func (l *live) GetStat(api string) int32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	var v int32
	l.fnGetStatI32(l.user, api, &v)
	return v
}

func (l *live) Store() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fnStoreStats(l.user) {
		return fmt.Errorf("steam: StoreStats failed")
	}
	return nil
}

func (l *live) UploadScore(board string, score int32) bool { return false }

func (l *live) RunCallbacks() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fnRunCallbacks()
}

func (l *live) Shutdown() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fnShutdown()
}
