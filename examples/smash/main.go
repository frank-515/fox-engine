// Command smash is Splinter (碎光): a Smash Hit-style flight down a marble
// corridor lined with glass. The rules are the original's: one steel ball per
// shot, an arc under gravity, bounces off the hall, shatter glass on contact;
// crystals pay balls back and build a streak that widens the next volley; touch
// a pane you did not break and it costs ten; at zero the run ends.
//
// Run it from the repository root:
//
//	go run ./examples/smash                 play
//	go run ./examples/smash -auto           watch the bot play
//	go run ./examples/smash -seed 7         same seed, same corridor
//	go run ./examples/smash -mode campaign -level 12   jump straight into a level (1..40)
//	go run ./examples/smash -mode daily      today's challenge; -mode endless / -mode zen too
//
// Controls: mouse (or arrows/WASD) aims, left button / space fires, Esc pauses,
// Enter restarts from the last checkpoint, R starts over, C continues a saved
// checkpoint from the title screen.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/frank-515/fox-engine/examples/smash/game"
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/buildinfo"
)

// demoBuild is stamped by the demo packaging targets:
//
//	go build -ldflags "-X main.demoBuild=true" ./examples/smash
//
// The demo build is the same binary with the content cut applied (see
// game/demo.go), so there is one code path to test.
var demoBuild = "false"

func main() {
	cap := demohost.DefineCapture(150)
	demo := flag.Bool("demo", demoBuild == "true", "demo build: chapter 1, first two endless zones, 3 achievements")
	auto := flag.Bool("auto", demohost.EnvBool("FOX_AUTO_BOOL", false), "let the bot play the run")
	seed := flag.Uint64("seed", 1, "run seed: the same seed gives the same corridor")
	nosave := flag.Bool("nosave", false, "do not read or write the record file")
	capScale := flag.Int("capture-scale", 1, "upscale factor for -capture frames (4 gives 1920x1080 store shots)")
	noaudio := flag.Bool("noaudio", false, "run without sound")
	mode := flag.String("mode", "", "start in this mode: campaign, endless, daily, zen, select, settings, credits (default: title menu)")
	level := flag.Int("level", 0, "campaign level ordinal 1..40 (with -auto skips the level select)")
	daily := flag.String("daily", "", "override the daily challenge date key (YYYYMMDD)")
	notut := flag.Bool("notutorial", false, "skip the tutorial hints")
	noHUD := flag.Bool("nohud", false, "draw the corridor without HUD (clean key-art captures)")
	lang := flag.String("lang", "", "interface locale override for screenshots/QA: zh, zh-Hant, en, ja, ko, fr, de, es, pt, ru")
	setTab := flag.Int("tab", 0, "settings tab with -mode settings: 0 video, 1 audio, 2 controls, 3 assist, 4 lang, 5 other")
	pause := flag.Bool("pause", false, "open the pause menu on a host-started run (capture aid)")
	autoHold := flag.Bool("autohold", false, "with -auto: keep the bot's result / game-over page on screen (capture aid)")
	shotOver := flag.Bool("over", false, "end the host-started run immediately to show the game-over page (capture aid)")
	movie := flag.String("movie", "", "write raw RGBA trailer frames into this directory (see tools/mktrailer.swift)")
	movieSec := flag.Int("movie-sec", 30, "trailer length in seconds: 30 teaser, 60 gameplay")
	showVersion := flag.Bool("version", false, "print version, commit, build day and platform, then exit")
	unlock := flag.String("unlock", "", "QA: unlock one achievement API (or \"all\") through the normal unlock path, print it and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(buildinfo.String())
		return
	}
	m := *mode
	if m == "" && *level > 0 {
		m = "campaign"
	}

	opts := game.Options{
		FontPath:      demohost.Font,
		Seed:          *seed,
		Deterministic: cap.Deterministic() || *auto,
		Devices:       cap.Devices() && !*auto && *movie == "",
		Auto:          *auto,
		NoSave:        *nosave || cap.Asked() || *auto || *movie != "",
		NoAudio:       *noaudio || os.Getenv("FOX_NO_AUDIO") != "",
		Style:         demohost.Style(),
		Mode:          m,
		Level:         *level,
		DailyKey:      *daily,
		NoTutorial:    *notut,
		CaptureScale:  *capScale,
		NoHUD:         *noHUD,
		Lang:          *lang,
		SettingsTab:   *setTab,
		Pause:         *pause,
		AutoHold:      *autoHold,
		CaptureOver:   *shotOver,
		Demo:          *demo,
		Movie:         *movie,
		MovieSeconds:  *movieSec,
	}
	w, err := game.NewWorld(opts)
	if err != nil {
		log.Fatalf("splinter: %v", err)
	}
	if *unlock != "" {
		list, err := w.DebugUnlockAchievements(*unlock)
		if err != nil {
			w.Close()
			log.Fatalf("splinter: -unlock: %v", err)
		}
		for _, id := range list {
			fmt.Println("unlocked", id)
		}
		fmt.Printf("splinter: %d achievement(s) unlocked\n", len(list))
		w.Close()
		return
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()
	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
