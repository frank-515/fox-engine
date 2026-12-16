// Command version prints the line a bug report wants, using the same linker
// variables the shipped binary carries. It is the cheapest way to prove the
// stamping works without starting a window.
package main

import (
	"fmt"

	"github.com/frank-515/fox-engine/pkg/buildinfo"
)

func main() { fmt.Println(buildinfo.String()) }
