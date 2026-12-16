// Command playtest judges a self-playing run.
//
// examples/topdown (and examples/platformer) can drive themselves and write
// playtest.json. This tool reads that file, applies the minimums a healthy run has
// to reach, and exits non-zero when the game no longer works — the check that a
// screenshot cannot make.
//
//	go run ./internal/playtest -in dist/playtest/playtest.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/frank-515/fox-engine/pkg/playtest"
)

func main() {
	var (
		in      = flag.String("in", "dist/playtest/playtest.json", "report written by the self-playing run")
		jsonOut = flag.String("json", "", "write the violations as JSON here (optional)")
		quiet   = flag.Bool("quiet", false, "only print on failure")
		// The defaults are what the demo reliably does today, rounded down, so a
		// green run means "as good as before" rather than "as good as hoped".
		minFrames = flag.Int("min-frames", 280, "minimum frames simulated")
		minDist   = flag.Float64("min-distance", 300, "minimum world units walked")
		minShots  = flag.Int("min-shots", 20, "minimum shots fired")
		minBroken = flag.Int("min-broken", 1, "minimum props destroyed")
		minDamage = flag.Float64("min-damage", 5, "minimum damage dealt")
		minEnt    = flag.Int("min-entities", 100, "minimum peak entity count")
		minFPS    = flag.Float64("min-fps", 20, "minimum observed frames per second")
	)
	flag.Parse()

	data, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "playtest: %v\n", err)
		os.Exit(2)
	}
	var rep playtest.Report
	if err := json.Unmarshal(data, &rep); err != nil {
		fmt.Fprintf(os.Stderr, "playtest: decode %s: %v\n", *in, err)
		os.Exit(2)
	}

	min := playtest.Minimums{
		Frames:       *minFrames,
		Distance:     *minDist,
		Shots:        *minShots,
		Broken:       *minBroken,
		DamageDealt:  *minDamage,
		PeakEntities: *minEnt,
		FramesPerSec: *minFPS,
	}
	violations := playtest.Check(rep, min)

	ok := len(violations) == 0
	if !*quiet || !ok {
		fmt.Printf("%s: %d frames, %.0f units, %d shots, %d broken, %.0f damage, %d entities peak, %.1f fps\n",
			rep.Scene, rep.Frames, rep.Distance, rep.Shots, rep.Broken, rep.DamageDealt, rep.PeakEntities, rep.FramesPerSecond)
	}
	if *jsonOut != "" {
		if data, err := json.MarshalIndent(violations, "", "  "); err == nil {
			if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "playtest: json: %v\n", err)
			}
		}
	}
	if ok {
		if !*quiet {
			fmt.Println("ok: the run still plays")
		}
		return
	}
	fmt.Printf("FAIL: %d violations\n", len(violations))
	for _, v := range violations {
		fmt.Println("  " + v.String())
	}
	os.Exit(1)
}
