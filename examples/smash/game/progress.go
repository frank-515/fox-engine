package game

// Progress that outlives the process: campaign unlocks, medals and best scores
// per level, the endless best, and one best score per daily challenge. Stored
// in progress.json through save.Codec, so future schema changes are a migration
// step rather than a wiped save.

import (
	"errors"
	"path/filepath"

	"github.com/frank-515/fox-engine/pkg/save"
)

type progress struct {
	Unlocked    int            `json:"unlocked"` // how many campaign levels are playable, 1..40
	Medals      []int          `json:"medals"`   // per ordinal: 0 none, 1 bronze, 2 silver, 3 gold
	BestScore   []int          `json:"best_score"`
	EndlessBest int            `json:"endless_best"`
	DailyBest   map[string]int `json:"daily_best"` // YYYYMMDD -> best distance
	Runs        int            `json:"runs"`
	Smashed     int            `json:"smashed"`
	Crystals    int            `json:"crystals"`
	// Settings. Zero values in an old save mean "never set", which normalize
	// heals to the engine's own defaults: music half, effects at 80%.
	// Legacy settings live in settings.json since Phase 2; these three remain
	// only so an old progress.json can seed settings.json on the first run.
	MusicVol int  `json:"music_vol,omitempty"`
	SfxVol   int  `json:"sfx_vol,omitempty"`
	ShakeOff bool `json:"shake_off,omitempty"`

	// Achievements unlocked so far (id -> true), synced to Steam when present.
	Achievements map[string]bool `json:"achievements,omitempty"`
	// PendingScores are leaderboard entries not yet accepted by Steam (offline
	// queue). Flushed when the Steam backend is available.
	PendingScores []pendingScore `json:"pending_scores,omitempty"`
}

// pendingScore is one queued leaderboard upload.
type pendingScore struct {
	Board string `json:"board"` // "endless" or "daily_YYYYMMDD"
	Score int    `json:"score"`
}

func newProgress() progress {
	p := progress{Unlocked: 1, MusicVol: 50, SfxVol: 80}
	p.normalize()
	return p
}

// normalize repairs anything a hand-edited or older file could get wrong.
func (p *progress) normalize() {
	if len(p.Medals) < campaignCount {
		m := make([]int, campaignCount)
		copy(m, p.Medals)
		p.Medals = m
	}
	if len(p.BestScore) < campaignCount {
		b := make([]int, campaignCount)
		copy(b, p.BestScore)
		p.BestScore = b
	}
	for i, m := range p.Medals {
		if m < 0 {
			p.Medals[i] = 0
		} else if m > 3 {
			p.Medals[i] = 3
		}
	}
	if p.Unlocked < 1 {
		p.Unlocked = 1
	}
	if p.Unlocked > campaignCount {
		p.Unlocked = campaignCount
	}
	if p.DailyBest == nil {
		p.DailyBest = map[string]int{}
	}
	if p.Achievements == nil {
		p.Achievements = map[string]bool{}
	}
	if p.MusicVol == 0 {
		p.MusicVol = 50
	}
	if p.MusicVol < 10 {
		p.MusicVol = 10
	} else if p.MusicVol > 100 {
		p.MusicVol = 100
	}
	if p.SfxVol == 0 {
		p.SfxVol = 80
	}
	if p.SfxVol < 10 {
		p.SfxVol = 10
	} else if p.SfxVol > 100 {
		p.SfxVol = 100
	}
}

// medalPoints sums the medals earned: bronze 1, silver 2, gold 3 (max 120).
// Cosmetic unlocks key off this number.
func (p *progress) medalPoints() int {
	n := 0
	for _, m := range p.Medals {
		n += m
	}
	return n
}

func (p *progress) medalCount(m int) int {
	n := 0
	for _, v := range p.Medals {
		if v == m {
			n++
		}
	}
	return n
}

// award records a finished campaign level. It returns true when the medal or
// the score beat what was stored before.
func (p *progress) award(ordinal, medal, score int) (newMedal, newBest bool) {
	p.normalize()
	if ordinal < 0 || ordinal >= campaignCount {
		return false, false
	}
	if medal > p.Medals[ordinal] {
		p.Medals[ordinal] = medal
		newMedal = true
	}
	if score > p.BestScore[ordinal] {
		p.BestScore[ordinal] = score
		newBest = true
	}
	if ordinal+2 > p.Unlocked {
		p.Unlocked = minInt(campaignCount, ordinal+2)
	}
	return newMedal, newBest
}

// unlocked reports whether campaign ordinal n can be entered.
func (p *progress) unlocked(n int) bool { return n >= 0 && n < p.Unlocked && n < campaignCount }

var progressCodec = save.Codec{
	Version: 1,
	Migrations: map[int]save.Migration{
		0: func(raw []byte) ([]byte, error) { return raw, nil },
	},
}

func progressPath() string {
	dir, err := save.Dir("splinter")
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "progress.json")
}

func loadProgress(path string) progress {
	p := newProgress()
	if path == "" {
		return p
	}
	if _, err := loadWithRecovery(path, progressCodec, &p); err != nil {
		if !errors.Is(err, save.ErrNotExist) {
			return newProgress() // damaged: heal on next write, never crash
		}
		return p
	}
	p.normalize()
	return p
}

func saveProgress(path string, p progress) {
	if path == "" {
		return
	}
	p.normalize()
	_ = saveWithBackup(path, progressCodec, p)
}
