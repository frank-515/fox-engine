//go:build !race

package physics

// raceEnabled is false in a normal build, so the timing test enforces its budget.
const raceEnabled = false
