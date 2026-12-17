package game

// Achievements and Steam bookkeeping. Every unlock is persisted in
// progress.json first and mirrored to internal/steam (which is the noop
// backend unless the binary is built with -tags steam and the Steam client is
// running). Scores for Steam leaderboards go through an offline queue in
// progress.json: the backend's UploadScore returns false while offline, so the
// entry stays pending and is retried on the next launch / run end.

import (
	"fmt"

	"github.com/frank-515/fox-engine/internal/steam"
)

const (
	achFirstBreak    = "ACH_FIRST_BREAK"
	achFirstClear    = "ACH_FIRST_CLEAR"
	achCh1Clear      = "ACH_CH1_CLEAR"
	achCh2Clear      = "ACH_CH2_CLEAR"
	achCh3Clear      = "ACH_CH3_CLEAR"
	achCh4Clear      = "ACH_CH4_CLEAR"
	achCh5Clear      = "ACH_CH5_CLEAR"
	achCampaignClear = "ACH_CAMPAIGN_CLEAR"
	achGoldAll       = "ACH_GOLD_ALL"
	achCombo10       = "ACH_COMBO_10"
	achCombo25       = "ACH_COMBO_25"
	achCombo50       = "ACH_COMBO_50"
	achMulti5        = "ACH_MULTI_5"
	achSmasher1000   = "ACH_SMASHER_1000"
	achSmasher5000   = "ACH_SMASHER_5000"
	achNoHitLevel    = "ACH_NO_HIT_LEVEL"
	achFullClear     = "ACH_FULL_CLEAR"
	achShieldSave    = "ACH_SHIELD_SAVE"
	achEndless500    = "ACH_ENDLESS_500"
	achEndless1500   = "ACH_ENDLESS_1500"
	achDailyDone     = "ACH_DAILY_DONE"
	achZen300        = "ACH_ZEN_300"
	achCosmetics5    = "ACH_COSMETICS_5"
	achCosmeticsAll  = "ACH_COSMETICS_ALL"
)

var achChapterClear = [chapterCount]string{achCh1Clear, achCh2Clear, achCh3Clear, achCh4Clear, achCh5Clear}

// achTitle returns the English display title from the Steamworks catalogue.
func achTitle(api string) string {
	for _, a := range steam.Achievements {
		if a.API == api {
			return a.Title
		}
	}
	return api
}

// unlockAch records an achievement once, toasts it, mirrors it to Steam and
// saves progress right away (a mid-run unlock must survive quitting to title).
func (w *World) unlockAch(api string) {
	if api == "" {
		return
	}
	if w.opts.Demo && !demoAchievements[api] {
		return
	}
	if w.progress.Achievements == nil {
		w.progress.Achievements = map[string]bool{}
	}
	if w.progress.Achievements[api] {
		return
	}
	w.progress.Achievements[api] = true
	if w.st != nil {
		w.st.Unlock(api)
	}
	w.toast(w.tr("ach.unlocked", achTitle(api)))
	if w.progPath != "" {
		saveProgress(w.progPath, w.progress)
	}
}

// DebugUnlockAchievements unlocks one achievement (api) — or the whole
// catalogue when api is "all" — through the same unlockAch path a real run
// uses. It is the QA hook behind `-unlock` for the release check "all 24
// achievements unlock one by one without a deadlock or a hidden trigger": the
// demo content cut still applies, so a demo build refuses anything outside its
// three-achievement subset instead of silently recording it.
func (w *World) DebugUnlockAchievements(api string) ([]string, error) {
	var want []string
	if api == "all" {
		for _, a := range steam.Achievements {
			want = append(want, a.API)
		}
	} else {
		found := false
		for _, a := range steam.Achievements {
			if a.API == api {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown achievement %q", api)
		}
		want = []string{api}
	}
	if w.progress.Achievements == nil {
		w.progress.Achievements = map[string]bool{}
	}
	var out []string
	for _, id := range want {
		if w.progress.Achievements[id] {
			continue
		}
		if w.opts.Demo && !demoAchievements[id] {
			return out, fmt.Errorf("achievement %s is not part of the demo subset", id)
		}
		w.unlockAch(id)
		if w.progress.Achievements[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// queueScore appends a leaderboard entry from this run to the offline queue.
func (w *World) queueScore(board string, score int) {
	if score <= 0 || board == "" {
		return
	}
	w.progress.PendingScores = append(w.progress.PendingScores, pendingScore{Board: board, Score: score})
	if n := len(w.progress.PendingScores); n > 24 {
		w.progress.PendingScores = append([]pendingScore(nil), w.progress.PendingScores[n-24:]...)
	}
}

// flushScores retries every queued score against the backend; entries the
// backend refuses (offline / noop) stay queued in order.
func (w *World) flushScores() {
	if w.st == nil || len(w.progress.PendingScores) == 0 {
		return
	}
	kept := make([]pendingScore, 0, len(w.progress.PendingScores))
	anyUploaded := false
	for _, p := range w.progress.PendingScores {
		if w.st.UploadScore(p.Board, int32(p.Score)) {
			anyUploaded = true
			continue
		}
		kept = append(kept, p)
	}
	if anyUploaded {
		w.progress.PendingScores = kept
		if w.progPath != "" {
			saveProgress(w.progPath, w.progress)
		}
	}
}

// syncSteamStats pushes cumulative stats, replays persisted achievements into
// Steam (idempotent) and flushes them with StoreStats. Called after runs and
// on start/exit.
func (w *World) syncSteamStats() {
	if w.st == nil {
		return
	}
	w.st.RunCallbacks()
	w.st.SetStat("STAT_PANES_TOTAL", int32(w.progress.Smashed))
	w.st.SetStat("STAT_BEST_ENDLESS", int32(maxInt(w.progress.EndlessBest, w.rec.Best)))
	w.st.SetStat("STAT_LEVELS_CLEARED", int32(w.countCleared()))
	w.st.SetStat("STAT_SMASHED_CURRENT", int32(w.progress.Smashed))
	for id, on := range w.progress.Achievements {
		if on {
			w.st.Unlock(id)
		}
	}
	_ = w.st.Store()
}

// smashMilestones unlocks the cumulative pane-breaking achievements for an
// in-run total (progress.Smashed already counts finished runs).
func (w *World) smashMilestones() {
	total := w.progress.Smashed + w.smashed
	if total >= 1000 {
		w.unlockAch(achSmasher1000)
	}
	if total >= 5000 {
		w.unlockAch(achSmasher5000)
	}
}

// comboMilestones unlocks the combo and multiball achievements.
func (w *World) comboMilestones() {
	if w.combo >= 10 {
		w.unlockAch(achCombo10)
	}
	if w.combo >= 25 {
		w.unlockAch(achCombo25)
	}
	if w.combo >= 50 {
		w.unlockAch(achCombo50)
	}
	if w.multiball() >= 5 {
		w.unlockAch(achMulti5)
	}
}

// cosmeticName is the look's display name in the current language.
func (w *World) cosmeticName(i int) string {
	if i < 0 || i >= len(cosmetics) {
		return ""
	}
	if w.lang == "zh" {
		return cosmetics[i].Name
	}
	return cosmetics[i].ID
}
