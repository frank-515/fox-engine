package steam

// Stats is the thin boundary between the game and Steamworks. The noop
// implementation is what ships without the `steam` build tag (and on machines
// without the Steam client); the live one lives behind `//go:build steam`.
type Stats interface {
	// Available reports whether a live Steam client is initialised.
	Available() bool
	// Unlock unlocks an achievement and reports whether it was newly unlocked.
	Unlock(api string) bool
	// SetStat sets an integer stat (e.g. total panes smashed).
	SetStat(api string, value int32)
	// GetStat reads an integer stat back (0 when unavailable).
	GetStat(api string) int32
	// Store flushes stats and achievements to Steam.
	Store() error
	// UploadScore submits a score to a leaderboard; false means keep it queued.
	UploadScore(board string, score int32) bool
	// RunCallbacks pumps Steam callbacks; call once per frame.
	RunCallbacks()
	// Shutdown releases Steamworks.
	Shutdown()
}

// Open initializes the platform backend: live Steamworks when built with
// -tags steam and the Steam client is running, the noop backend otherwise.
func Open(appID uint32) Stats { return platformOpen(appID) }

// Noop is the offline implementation. It still remembers unlocks so tests and
// UI toasts behave identically to a live backend.
type Noop struct {
	Unlocked map[string]bool
	Stats    map[string]int32
	Scores   []QueuedScore
}

// QueuedScore is one score the noop backend was asked to upload.
type QueuedScore struct {
	Board string
	Score int32
}

// NewNoop returns an empty noop backend.
func NewNoop() *Noop {
	return &Noop{Unlocked: map[string]bool{}, Stats: map[string]int32{}}
}

func (n *Noop) Available() bool { return false }

func (n *Noop) Unlock(api string) bool {
	if n.Unlocked[api] {
		return false
	}
	n.Unlocked[api] = true
	return true
}

func (n *Noop) SetStat(api string, value int32) { n.Stats[api] = value }

func (n *Noop) GetStat(api string) int32 { return n.Stats[api] }

func (n *Noop) Store() error { return nil }

func (n *Noop) UploadScore(board string, score int32) bool {
	n.Scores = append(n.Scores, QueuedScore{Board: board, Score: score})
	return false // nothing was uploaded
}

func (n *Noop) RunCallbacks() {}

func (n *Noop) Shutdown() {}
