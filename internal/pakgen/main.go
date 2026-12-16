// Command pakgen packs an asset directory into the engine's `.pak` container.
//
//	go run ./internal/pakgen -src examples/topdown/assets -out dist/game.pak
//
// The container is a ZIP with a manifest and a SHA-256 list (see pkg/pak), so the
// output can be opened with any archive tool when a build misbehaves.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/frank-515/fox-engine/pkg/pak"
)

func main() {
	var (
		src = flag.String("src", "examples/topdown/assets", "asset directory to pack")
		out = flag.String("out", "dist/game.pak", "pak file to write")
	)
	flag.Parse()

	st, err := pak.Write(*out, *src)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ratio := 0.0
	if st.Bytes > 0 {
		ratio = float64(st.Pak) / float64(st.Bytes)
	}
	fmt.Printf("pakgen: %d files, %.1f MB -> %s (%.1f MB, %.0f%% of source)\n",
		st.Files,
		float64(st.Bytes)/(1<<20),
		*out,
		float64(st.Pak)/(1<<20),
		ratio*100,
	)
}
