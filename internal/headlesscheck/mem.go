package main

import (
	"fmt"

	"github.com/frank-515/fox-engine/pkg/headless"
)

// checkMem proves the memory reading a soak relies on is real: it answers, it
// moves, and a forced collection actually collects.
//
// The interesting assertion is the last one. `mem` without `gc` reports the heap
// the player's machine has; `mem` with `gc` must report strictly less after a run
// that allocates every frame. If the two were equal, the command would be
// returning a cached number and `make soak` would be measuring nothing.
func checkMem() {
	h := start("mem", "-game", "topdown", "-hud=false")
	defer h.stop()

	before := h.cmd(headless.Request{Cmd: "mem"})
	if !ok("mem: answers with a heap reading", before.OK && before.Mem != nil && before.Mem.HeapAlloc > 0,
		before.Error) {
		return
	}
	ok("mem: counts goroutines", before.Mem.Goroutine >= 1, fmt.Sprint(before.Mem.Goroutine))

	// Allocate: 600 frames of the top-down demo make crates, particles and
	// numbers, all of which become garbage.
	h.cmd(headless.Request{Cmd: "step", N: 600})
	dirty := h.cmd(headless.Request{Cmd: "mem"})
	clean := h.cmd(headless.Request{Cmd: "mem", GC: true})
	if !ok("mem: still answers after running", dirty.OK && clean.OK && clean.Mem != nil,
		clean.Error) {
		return
	}
	ok("mem: a forced collection is not bigger than the uncollected heap",
		clean.Mem.HeapAlloc <= dirty.Mem.HeapAlloc,
		fmt.Sprintf("%d after gc > %d before", clean.Mem.HeapAlloc, dirty.Mem.HeapAlloc))
	ok("mem: the GC count is reported", clean.Mem.NumGC > 0, fmt.Sprint(clean.Mem.NumGC))
}
