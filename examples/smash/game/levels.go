package game

// The campaign is data: five chapter files, eight levels each, embedded in the
// binary so a build can never be shipped without its levels. A level says how
// long the hall is, how tightly rows are packed, how many lanes start blocked,
// which special pieces may appear, what closes the level, and where the three
// medals sit. Change the JSON, change the game.

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

//go:embed levels/ch*.json
var levelFS embed.FS

const (
	chapterCount     = 5
	levelsPerChapter = 8
	campaignCount    = chapterCount * levelsPerChapter
	// A level ends when the camera reaches def.Length; the rows stop a little
	// before that and start a little after zero, so every level opens and
	// closes with a breath.
	levelLeadIn  = 9.0
	levelLeadOut = 14.0
)

// levelDef is one level of the campaign. JSON is the source of truth; the field
// names are the ones a designer types.
type levelDef struct {
	ID            string   `json:"id"`
	Chapter       int      `json:"chapter"`
	Index         int      `json:"index"`
	Name          string   `json:"name"`
	Latin         string   `json:"latin"`
	Seed          uint64   `json:"seed"`
	Length        float64  `json:"length"` // metres, end of the level
	Spacing       float64  `json:"spacing"`
	Blocked       int      `json:"blocked"` // lanes blocked per row at full difficulty
	Specials      []string `json:"specials"`
	SpecialChance float64  `json:"special_chance"`
	// Balance knobs, tuned by the bot rate harness. Zero means "use default".
	CrystalChance float64 `json:"crystal_chance,omitempty"` // rows that carry a crystal (default 0.68)
	BigChance     float64 `json:"big_chance,omitempty"`     // crystals that are big (+3 balls, default 0.22)
	PowerRows     int     `json:"power_rows,omitempty"`     // one power-up every N rows (default 8)
	Setpiece      string  `json:"setpiece"`                 // "harp" | "pendulum" | "lattice" | "core" | "gate" | ""
	Power         int     `json:"power"`                    // first power-up in the cycle: 0 slow, 1 infinite, 2 blast, 3 shield
	Tutorial      bool    `json:"tutorial"`
	Bronze        float64 `json:"bronze"` // share of the level's glass smashed
	Silver        float64 `json:"silver"`
	Gold          float64 `json:"gold"`
}

const (
	defCrystalChance = 0.68
	defBigChance     = 0.22
	defPowerRows     = 8
)

func (d levelDef) crystalChance() float64 {
	if d.CrystalChance > 0 {
		return d.CrystalChance
	}
	return defCrystalChance
}

func (d levelDef) bigChance() float64 {
	if d.BigChance > 0 {
		return d.BigChance
	}
	return defBigChance
}

func (d levelDef) powerRows() int {
	if d.PowerRows > 0 {
		return d.PowerRows
	}
	return defPowerRows
}

type levelFile struct {
	Chapter int        `json:"chapter"`
	Name    string     `json:"name"`
	Latin   string     `json:"latin"`
	Levels  []levelDef `json:"levels"`
}

// specialKinds is the closed vocabulary the JSON may use.
var specialKinds = map[string]bool{
	"mover": true, "cross": true, "pendulum": true, "pillar": true, "lattice": true, "gate": true, "core": true,
}

var setpieces = map[string]bool{"": true, "harp": true, "pendulum": true, "lattice": true, "core": true, "gate": true}

var (
	levelsOnce sync.Once
	levelsTbl  []levelDef
	levelsErr  error
)

// loadLevels parses and validates the embedded chapter files. It is pure and
// cached; tests call it directly to prove the data is sound.
func loadLevels() ([]levelDef, error) {
	levelsOnce.Do(func() { levelsTbl, levelsErr = readLevels() })
	return levelsTbl, levelsErr
}

func readLevels() ([]levelDef, error) {
	var out []levelDef
	for ch := 1; ch <= chapterCount; ch++ {
		raw, err := levelFS.ReadFile(fmt.Sprintf("levels/ch%d.json", ch))
		if err != nil {
			return nil, fmt.Errorf("levels: chapter %d: %w", ch, err)
		}
		var f levelFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("levels: chapter %d: %w", ch, err)
		}
		if f.Chapter != ch-1 {
			return nil, fmt.Errorf("levels: ch%d.json says chapter %d", ch, f.Chapter)
		}
		if len(f.Levels) != levelsPerChapter {
			return nil, fmt.Errorf("levels: chapter %d has %d levels, want %d", ch, len(f.Levels), levelsPerChapter)
		}
		for i, d := range f.Levels {
			if err := validateLevel(d); err != nil {
				return nil, fmt.Errorf("levels: ch%d level %d: %w", ch, i+1, err)
			}
			if d.Chapter != ch-1 || d.Index != i {
				return nil, fmt.Errorf("levels: ch%d level %d has chapter/index %d/%d", ch, i+1, d.Chapter, d.Index)
			}
			if want := fmt.Sprintf("%d-%d", ch, i+1); d.ID != want {
				return nil, fmt.Errorf("levels: ch%d level %d id %q, want %q", ch, i+1, d.ID, want)
			}
			out = append(out, d)
		}
	}
	if len(out) != campaignCount {
		return nil, fmt.Errorf("levels: got %d, want %d", len(out), campaignCount)
	}
	return out, nil
}

func validateLevel(d levelDef) error {
	switch {
	case d.Name == "" || d.Latin == "":
		return fmt.Errorf("name and latin are required")
	case d.Seed == 0:
		return fmt.Errorf("seed must be non-zero")
	case d.Length < 260 || d.Length > 1400:
		return fmt.Errorf("length %.0f out of range [260, 1400]", d.Length)
	case d.Spacing < 5.5 || d.Spacing > 12:
		return fmt.Errorf("spacing %.2f out of range [5.5, 12]", d.Spacing)
	case d.Blocked < 1 || d.Blocked > 3:
		return fmt.Errorf("blocked %d out of range [1, 3]", d.Blocked)
	case d.SpecialChance < 0 || d.SpecialChance > 0.8:
		return fmt.Errorf("special_chance %.2f out of range [0, 0.8]", d.SpecialChance)
	case d.CrystalChance < 0 || d.CrystalChance > 1:
		return fmt.Errorf("crystal_chance %.2f out of range [0, 1]", d.CrystalChance)
	case d.BigChance < 0 || d.BigChance > 1:
		return fmt.Errorf("big_chance %.2f out of range [0, 1]", d.BigChance)
	case d.PowerRows < 0 || d.PowerRows > 40:
		return fmt.Errorf("power_rows %d out of range [0, 40]", d.PowerRows)
	case d.Power < 0 || d.Power > 3:
		return fmt.Errorf("power %d out of range [0, 3]", d.Power)
	case !setpieces[d.Setpiece]:
		return fmt.Errorf("unknown setpiece %q", d.Setpiece)
	case !(0 < d.Bronze && d.Bronze < d.Silver && d.Silver < d.Gold && d.Gold <= 1):
		return fmt.Errorf("medal thresholds must satisfy 0 < bronze < silver < gold <= 1")
	}
	for _, s := range d.Specials {
		if !specialKinds[s] {
			return fmt.Errorf("unknown special %q", s)
		}
	}
	return nil
}

// levelByOrdinal returns the definition for campaign ordinal 0..39.
func levelByOrdinal(n int) (levelDef, bool) {
	tbl, err := loadLevels()
	if err != nil || n < 0 || n >= len(tbl) {
		return levelDef{}, false
	}
	return tbl[n], true
}

// medalFor turns a smashed share into 0 (none), 1 bronze, 2 silver, 3 gold.
func medalFor(d levelDef, ratio float64) int {
	switch {
	case ratio >= d.Gold:
		return 3
	case ratio >= d.Silver:
		return 2
	case ratio >= d.Bronze:
		return 1
	}
	return 0
}

func medalLabel(m int) string {
	switch m {
	case 3:
		return "金"
	case 2:
		return "银"
	case 1:
		return "铜"
	}
	return ""
}

// powerCycleFor returns the four powers in the order a level hands them out,
// starting at `first`.
func powerCycleFor(first int) []powerKind {
	all := []powerKind{powerSlow, powerInfinite, powerBlast, powerShield}
	out := make([]powerKind, 0, len(all))
	for i := range all {
		out = append(out, all[(first+i)%len(all)])
	}
	return out
}

// chapterLevels returns the embedded table sorted by chapter, then index.
func chapterLevels() []levelDef {
	tbl, _ := loadLevels()
	out := append([]levelDef(nil), tbl...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Chapter != out[j].Chapter {
			return out[i].Chapter < out[j].Chapter
		}
		return out[i].Index < out[j].Index
	})
	return out
}
