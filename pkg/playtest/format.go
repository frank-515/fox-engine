package playtest

import (
	"strconv"
	"strings"
)

// The formatting helpers exist so a violation reads like a sentence and does not
// carry "0.30000000000000004" into a log.

func itoa(v int) string { return strconv.Itoa(v) }

func ftoa(v float64) string {
	s := strconv.FormatFloat(v, 'f', 3, 64)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

func atLeast(v int) string      { return ">= " + itoa(v) }
func atLeastF(v float64) string { return ">= " + ftoa(v) }
