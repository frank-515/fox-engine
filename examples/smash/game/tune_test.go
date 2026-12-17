package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type knobs struct {
	c, big, spec, sp float64
	pr, block        int
}

func bandDist(c int) float64 {
	if c < 9 {
		return float64(9 - c)
	}
	if c > 17 {
		return float64(c - 17)
	}
	return 0
}

func betterRate(c, best int) bool {
	dc, db := bandDist(c), bandDist(best)
	if dc != db {
		return dc < db
	}
	return abs(13-c) < abs(13-best)
}

// TestTuneCampaign is a development-only balance tuner: for every level it
// hill-climbs crystal density / big-crystal share / power frequency / blocked
// lanes / special frequency / row spacing until the bot's clear rate lands in
// 40-90% (preferring ~65%), then writes the knobs back into levels/ch*.json.
func TestTuneCampaign(t *testing.T) {
	if os.Getenv("SPLINTER_TUNE") == "" {
		t.Skip("set SPLINTER_TUNE=1")
	}
	tbl, err := loadLevels()
	if err != nil {
		t.Fatal(err)
	}
	const attempts = 20
	// Only tune a subset when asked: SPLINTER_TUNE_ONLY=3,17,40 (1-based)
	only := os.Getenv("SPLINTER_TUNE_ONLY")
	want := func(ord1 int) bool {
		if only == "" {
			return true
		}
		return containsList(only, ord1)
	}
	type out struct {
		ord    int
		clears int
		msg    string
	}
	ch := make(chan out, campaignCount)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := 0; i < campaignCount; i++ {
		if !want(i + 1) {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			orig := tbl[i]
			eval := func(k knobs) int {
				d := orig
				d.CrystalChance, d.BigChance, d.PowerRows = k.c, k.big, k.pr
				d.Blocked, d.SpecialChance, d.Spacing = k.block, k.spec, k.sp
				tbl[i] = d
				clears := 0
				for a := 0; a < attempts; a++ {
					ok, _, _ := simulateBot(t, i+1, uint64(1000+i*100+a))
					if ok {
						clears++
					}
				}
				return clears
			}
			base := knobs{orig.crystalChance(), orig.bigChance(), orig.SpecialChance, orig.Spacing, orig.powerRows(), orig.Blocked}
			bestK, bestC := base, eval(base)
			evals := 1
			clampK := func(k knobs) knobs {
				k.c = clampFf(k.c, 0.01, 1)
				k.big = clampFf(k.big, 0.01, 0.6)
				k.spec = clampFf(k.spec, 0.02, 0.8)
				k.sp = clampFf(k.sp, 5.5, 7.6)
				k.pr = maxInt(2, minInt(40, k.pr))
				k.block = maxInt(2, minInt(3, k.block))
				return k
			}
			// Coordinate descent: try both directions of each knob from the best.
			if !(bestC >= 9 && bestC <= 17) {
				for round := 0; round < 6 && evals < 30; round++ {
					if bestC >= 9 && bestC <= 17 && abs(13-bestC) <= 3 {
						break
					}
					improved := false
					dir := 1
					if bestC > 17 {
						dir = -1 // too easy: harder
					}
					// Scale: early rounds coarse, later fine.
					sc := []float64{1, 0.5, 0.25}[round%3]
					tries := []func(k knobs) knobs{
						func(k knobs) knobs { k.c += float64(dir) * 0.10 * sc; return k },
						func(k knobs) knobs { k.big += float64(dir) * 0.08 * sc; return k },
						func(k knobs) knobs { k.pr += dir * int(4*sc+0.5); return k },
						func(k knobs) knobs { k.spec += float64(dir) * 0.08 * sc; return k },
						func(k knobs) knobs { k.sp -= float64(dir) * 0.3 * sc; return k },
						func(k knobs) knobs { k.block += dir; return k },
					}
					for _, tf := range tries {
						if evals >= 30 {
							break
						}
						k := clampK(tf(bestK))
						if k == bestK {
							continue
						}
						c := eval(k)
						evals++
						if betterRate(c, bestC) {
							bestK, bestC = k, c
							improved = true
							break // restart from new best on the next round
						}
					}
					if !improved && sc == 0.25 {
						break
					}
				}
			}
			d := orig
			d.CrystalChance, d.BigChance, d.PowerRows = bestK.c, bestK.big, bestK.pr
			d.Blocked, d.SpecialChance, d.Spacing = bestK.block, bestK.spec, bestK.sp
			tbl[i] = d
			ch <- out{i, bestC, fmt.Sprintf("%s c=%.3f big=%.3f pr=%d blk=%d spec=%.3f sp=%.2f -> %d/%d (%d evals)", d.ID, d.crystalChance(), d.bigChance(), d.powerRows(), d.Blocked, d.SpecialChance, d.Spacing, bestC, attempts, evals)}
		}(i)
	}
	wg.Wait()
	close(ch)
	for o := range ch {
		t.Log(o.msg)
	}
	// Write back chapters.
	for c := 0; c < chapterCount; c++ {
		f := levelFile{Chapter: c, Name: zoneStyles[c].name, Latin: zoneStyles[c].latin}
		for j := 0; j < levelsPerChapter; j++ {
			f.Levels = append(f.Levels, tbl[c*levelsPerChapter+j])
		}
		raw, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, '\n')
		if err := os.WriteFile(filepath.Join("levels", fmt.Sprintf("ch%d.json", c+1)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func containsList(list string, n int) bool {
	for _, p := range splitComma(list) {
		var v int
		if _, err := fmt.Sscanf(p, "%d", &v); err == nil && v == n {
			return true
		}
	}
	return false
}

func splitComma(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(r)
		}
	}
	return append(out, cur)
}

func clampFf(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
