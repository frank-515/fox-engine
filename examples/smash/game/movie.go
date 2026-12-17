package game

// Movie mode: the store trailer, cut by the game itself.
//
// A trailer recorded from someone playing is a trailer of their worst run.
// This mode is a director: a fixed timeline that cuts through all five chapters
// and ends on the title card. The simulation is the normal simulation — the
// director only starts levels (a little way in, so the cut opens on action) and
// the usual -auto bot does the aiming and shooting. Every finished frame is
// written as raw RGBA into one file at 30 fps; tools/mktrailer.swift turns that
// into an H.264 mp4 because the repo has no video dependency and does not want
// one.
//
// Two cuts come out of the same code:
//
//	-movie dist/trailer-30 -movie-sec 30   teaser (five chapters, ~5 s each)
//	-movie dist/trailer-60 -movie-sec 60   gameplay trailer (longer cuts)
//
// Nothing here is reachable from a normal run and nothing here reads a file.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	movieFPS = 30
	movieW   = viewW
	movieH   = viewH
)

// movieBeat is one cut: when it starts, and either the title card or a campaign
// level plus how far into it the corridor jumps so the shot opens on glass.
type movieBeat struct {
	at    float64
	title bool
	level int
	skip  float64
}

func movieTimeline(seconds int) []movieBeat {
	if seconds >= 60 {
		return []movieBeat{
			{at: 0.0, title: true},
			{at: 3.0, level: 1, skip: 30},   // 1-2
			{at: 12.0, level: 10, skip: 40}, // 2-3
			{at: 21.5, level: 18, skip: 40}, // 3-3
			{at: 31.0, level: 26, skip: 40}, // 4-3
			{at: 41.0, level: 35, skip: 50}, // 5-4
			{at: 52.0, title: true},
		}
	}
	return []movieBeat{
		{at: 0.0, title: true},
		{at: 2.6, level: 2, skip: 60},   // 1-3
		{at: 7.4, level: 10, skip: 50},  // 2-3
		{at: 12.2, level: 18, skip: 40}, // 3-3
		{at: 17.0, level: 26, skip: 50}, // 4-3
		{at: 21.8, level: 34, skip: 40}, // 5-3
		{at: 26.6, title: true},
	}
}

// movie is the director's state: where frames go, how far the cut has run, and
// which beat is playing.
type movie struct {
	dir     string
	f       *os.File
	frames  int
	total   int
	updates int
	beat    int
	beatT   float64
	t       float64
	seconds int
	beats   []movieBeat
	buf     []byte
	bad     bool
	done    bool
}

func newMovie(dir string, seconds int) *movie {
	if dir == "" {
		return nil
	}
	if seconds <= 0 {
		seconds = 30
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "splinter: movie: %v\n", err)
		return nil
	}
	f, err := os.Create(filepath.Join(dir, "frames.rgba"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "splinter: movie: %v\n", err)
		return nil
	}
	return &movie{
		dir: dir, f: f, seconds: seconds,
		total: seconds * movieFPS, beats: movieTimeline(seconds),
		beat: -1,
	}
}

// direct advances the director clock and switches beats. It runs once per
// update before the state machine so a cut and the first frame of the new beat
// are the same frame.
func (w *World) movieDirect(dt float64) {
	m := w.movie
	if m == nil || m.done {
		return
	}
	m.t += dt
	m.beatT += dt
	// A bot death or a finished level mid-cut: restart this beat's shot rather
	// than filming a game-over card for the rest of the cut.
	if m.beat >= 0 && !m.beats[m.beat].title && (w.state == stateOver || w.state == stateResult) && m.beatT > 0.4 {
		w.movieStartBeat(m.beats[m.beat])
		m.beatT = 0
		return
	}
	next := m.beat
	for i := range m.beats {
		if m.beats[i].at <= m.t && i > next {
			next = i
		}
	}
	if next != m.beat && next >= 0 {
		m.beat = next
		m.beatT = 0
		w.movieStartBeat(m.beats[next])
	}
	// Frames are pulled synchronously from the update clock instead of the
	// window's Draw callback: presenting a window can dip below 60 fps on a
	// busy machine, and a trailer that silently drops frames is a trailer that
	// plays too fast. Two updates = one 30 fps film frame, every time.
	m.updates++
	if m.updates%2 == 0 && !m.done {
		if img := w.eng.Render(); img != nil {
			m.writeFrame(img)
			if m.frames >= m.total {
				m.done = true
				if w.eng != nil {
					w.eng.Quit()
				}
			}
		}
	}
}

func (w *World) movieStartBeat(b movieBeat) {
	if b.title {
		w.toTitle()
		w.menuIdx = 0
		return
	}
	w.startMode(modeCampaign, b.level)
	if b.skip > 0 {
		// Jump the corridor forward: the level was generated from the start, so
		// move the camera in, clear what is behind and extend what is ahead.
		w.z = b.skip
		w.speed = runSpeed
		w.zone = int(w.z / zoneLen)
		w.lvl.generate(w.z, viewAhead)
		w.lvl.cull(w.z - viewBehind)
		w.placeCamera()
	}
	w.invuln = 1.5
}

// writeFrame appends the finished picture (world + interface flattened, which
// is what Render returns once every drawer ran).
func (m *movie) writeFrame(dst *ebiten.Image) {
	if m == nil || m.bad {
		return
	}
	if m.buf == nil {
		m.buf = make([]byte, movieW*movieH*4)
	}
	dst.ReadPixels(m.buf)
	if _, err := m.f.Write(m.buf); err != nil {
		m.bad = true
		return
	}
	m.frames++
}

// Close writes the sidecar and flushes.
func (m *movie) Close() error {
	if m == nil {
		return nil
	}
	meta := map[string]any{
		"w": movieW, "h": movieH, "fps": movieFPS, "frames": m.frames,
		"pixel": "rgba",
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(m.dir, "frames.json"), b, 0o644); err != nil {
		return err
	}
	fmt.Printf("movie: %d frames (%d s) -> %s\n", m.frames, m.seconds, m.dir)
	return m.f.Close()
}
