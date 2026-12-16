// Command sokoban is 狐狸推箱子 (Fox Soko), a cozy little Sokoban built on Fox
// Engine: eight hand-made rooms, a marmalade fox, wooden crates, warm rugs and
// no asset files at all — every sprite and every sound is generated at boot.
//
// Run it from the repository root:
//
//	go run ./examples/sokoban
//
// Controls: arrow keys or WASD to walk and push, Z to undo one step, R to
// restart the room, Enter after a clear for the next room. Esc quits.
//
// This file is only the entry point: flags, environment, capture. The game
// lives in examples/sokoban/game, which the headless host imports, so a harness
// steps the same modules a player does.
package main

import (
	"flag"
	"log"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/examples/sokoban/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(30)
	level := flag.Int("level", 0, "open this room (1..8); 0 = continue from the save")
	flag.Parse()

	start := *level
	if start == 0 {
		if v := strings.TrimSpace(demohost.EnvString("FOX_LEVEL", "")); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				start = n
			}
		}
	}

	w, err := game.NewWorld(game.Options{
		FontPath:      demohost.Font,
		StartLevel:    start,
		Deterministic: cap.Deterministic(),
		Devices:       cap.Devices(),
		// A capture or FOX_NO_SAVE=1 starts from a clean slate and leaves the
		// player's file alone: the same frame number must show the same room.
		NoSave: cap.Asked() || demohost.EnvBool("FOX_NO_SAVE", false),
		// No sound card for a capture or a bare CI run.
		NoAudio: cap.Asked() || demohost.EnvBool("FOX_NO_AUDIO", false),
	})
	if err != nil {
		log.Fatalf("sokoban: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
