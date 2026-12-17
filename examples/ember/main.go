// Command ember is Ember Ring: a fox, a dagger and four fires in a dark 3D room.
//
// Run it from the repository root:
//
//	go run ./examples/ember                     play
//	go run ./examples/ember -daily              today's seed, everyone's modifiers
//	go run ./examples/ember -bot                watch the bot play
//	go run ./examples/ember -play run.foxrep    watch a recording, checking it
//	go run ./examples/ember -duel 20            twenty bot runs and a report
//
// Controls: WASD / arrows to move, J to swing, K to dash, L to throw a fire.
// The room is dark on purpose. A fire you throw lands and lights a pool; a hound
// you cannot see will find you first.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/frank-515/fox-engine/examples/ember/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(240)
	auto := flag.Bool("auto", demohost.EnvBool("FOX_AUTO_BOOL", false), "let the demo play itself")
	seed := flag.Uint64("seed", 1, "run seed: the same seed and inputs give the same run")
	bot := flag.Bool("bot", false, "play the run with the rule-based bot instead of the keyboard")
	record := flag.Bool("record", false, "write a replay when the run ends (fixed 60 Hz step)")
	daily := flag.Bool("daily", false, "use today's shared seed and its modifiers")
	play := flag.String("play", "", "watch a .foxrep file, verifying it as it plays")
	duel := flag.Int("duel", 0, "play N bot matches and print a balance report")
	limit := flag.Float64("limit", 300, "duel: game seconds per match")
	formIdx := flag.Int("form", 0, "starting fire form: 0 pool, 1 wall")
	arenaIdx := flag.Int("map", 0, "which room: 0 Ember Ring, 1 Pillar Hall, 2 Lantern Tomb")
	mov := flag.String("movie", "", "write a 30-second trailer (raw RGBA frames) into this directory")
	flag.Parse()

	today := time.Now().Format("2006-01-02")
	if *daily {
		*seed = game.DailySeed(today)
	}

	opts := game.Options{
		FontPath:      demohost.Font,
		Deterministic: cap.Deterministic(),
		Devices:       cap.Devices(),
		Seed:          *seed,
		Auto:          *auto,
		Bot:           *bot,
		Record:        *record || *bot,
		Arena:         *arenaIdx,
		Form:          *formIdx,
		Movie:         *mov,
		Style:         demohost.Style(),
	}
	if *daily {
		opts.Daily = today
	}

	if *duel > 0 {
		// The report goes to stdout, where a script or a person can read it; the
		// window shows progress and is not the deliverable.
		err := game.RunDuel(opts, game.DuelConfig{
			Matches:  *duel,
			Seed:     *seed,
			Limit:    *limit,
			SaveBest: true,
			Out:      os.Stdout,
		})
		if err != nil {
			log.Fatalf("ember: duel: %v", err)
		}
		return
	}

	if *play != "" {
		r, mods, err := game.LoadReplay(*play)
		if err != nil {
			log.Fatalf("ember: %v", err)
		}
		opts.Replay = r
		opts.Record = false
		fmt.Printf("replay: seed %d, %d ticks, result %q, %d modifiers\n",
			r.Seed, r.Len(), r.MetaValue("result"), len(mods))
	}

	w, err := game.NewWorld(opts)
	if err != nil {
		log.Fatalf("ember: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if s := game.ModSummary(w.Mods()); s != "" {
		fmt.Println(s)
	}
	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
	if p := w.LastReplay(); p != "" {
		fmt.Printf("replay: %s\n", p)
	}
}
