package demohost

import (
	"fmt"
	"strings"

	"github.com/frank-515/fox-engine/pkg/audio"
)

// AudioLines is the F3 block for a demo with a mixer: one line per bus, worse
// than −60 dB shown as a dash.
//
// The number is the gain actually applied to sounds on that bus — fader × master
// × duck, times each clip's own volume — not a measured RMS of the output
// samples. That is the honest description of what Levels() can know from inside
// pkg/audio: it never sees the mixed waveform, only the numbers it multiplied in.
// The difference matters when reading the meter: a bus that has been ducked to
// 40% shows −8 dB whether or not anything is playing on it.
func AudioLines(au *audio.System) []string {
	if au == nil {
		return []string{"no mixer"}
	}
	st := au.Stats()
	lines := make([]string, 0, 8)
	for _, l := range au.Levels() {
		name := l.Name
		name += strings.Repeat(" ", max(0, 7-len(name)))
		db := fmt.Sprintf("%6.1f dB", l.DB)
		if l.DB <= audio.MeterFloor {
			db = strings.Repeat(" ", 10) + "—"
		}
		v := fmt.Sprintf("%2d", l.Voices)
		if l.Voices == 1 {
			v = " 1"
		}
		lines = append(lines, fmt.Sprintf("%s %s  %s voice", name, db, v))
	}
	lines = append(lines, fmt.Sprintf("clips %d, live %d/%d, stolen %d, dropped %d",
		st.Clips, st.SfxLive, st.Limit, st.Stolen, st.Dropped))
	return lines
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
