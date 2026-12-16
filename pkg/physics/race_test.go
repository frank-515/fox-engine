//go:build race

package physics

// raceEnabled tells the timing test to stand down. The race detector multiplies
// the cost of every map and pointer access, so a wall-clock budget measured under
// it says nothing about the real build. `make test` checks the budget; `make race`
// checks for data races.
const raceEnabled = true
