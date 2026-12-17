package game

// Demo build: the free trial that goes out as a separate Steam AppID before
// launch. It is the same game, same rules and same save files, with the content
// cut where the store page promises it:
//
//   - campaign: chapter 1 only (levels 1-1 .. 1-8)
//   - endless: the first two zones, then the demo ends
//   - daily: open
//   - zen: locked (full game only)
//   - achievements: three (first break, first clear, chapter 1 clear)
//   - save: the same progress.json / record.json / settings.json, so buying the
//     full game keeps everything the player earned in the demo
//
// A normal build has Options.Demo == false and every check below folds away.

const (
	demoLevels       = levelsPerChapter // chapter 1 = 8 levels
	demoEndlessZones = 2
)

// demoAchievements is the subset a demo run may unlock.
var demoAchievements = map[string]bool{
	achFirstBreak: true,
	achFirstClear: true,
	achCh1Clear:   true,
}

func (w *World) demo() bool { return w.opts.Demo }

// demoCampaignTotal is the number of campaign levels reachable in this build.
func (w *World) demoCampaignTotal() int {
	if w.demo() {
		return demoLevels
	}
	return campaignCount
}

// demoLevelLocked reports whether a level ordinal is outside the demo cut.
func (w *World) demoLevelLocked(ord int) bool {
	return w.demo() && ord >= demoLevels
}
