// Package trigger turns world geometry into "something just happened here".
//
// The unit is a zone: a rectangle with an optional condition and a list of
// actions. Walking in fires it; with Once, only the first time. That is the
// whole model, and it covers rugs that open doors, sarcophagi that spawn
// monsters, and cutscene rooms.
//
// Two rules are not negotiable, because both turn into "it works on my machine"
// bugs otherwise:
//
//   - Zones evaluate in a fixed order (id, bytewise), never map order.
//   - "Enter" is an edge, not a state: being inside for 200 frames fires once.
//
// The runner owns flags and counters (through script.Env); anything that touches
// the world (say, spawn, goto, sfx) goes to the game's script.Handler. Same
// shape as pkg/audio's backend and pkg/scene's Loader.
package trigger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/script"
)

// Zone is one region of a level.
type Zone struct {
	ID     string
	Bounds core.Rect
	// Once fires the zone a single time per session (its flag survives a save if
	// the game writes its flags out).
	Once bool
	// When is checked on entry; nil means "always".
	When *script.Cond
	// Then runs, in order, when the zone fires.
	Then []script.Action
}

// Fired is one zone that fired this step, with the actions it ran.
type Fired struct {
	Zone    string
	Actions []script.Action
}

// Report is what Step returns: what fired, and anything that went wrong. Errors
// are collected rather than returned alone, so one broken action does not hide
// the zones after it.
type Report struct {
	Fired  []Fired
	Errors []string
}

// Runner evaluates zones against one moving rect (the player, a bullet, a
// camera) per step.
type Runner struct {
	zones  []Zone
	inside map[string]bool
	fired  map[string]bool
	env    *script.Env
	h      script.Handler
}

// New sorts and validates the zones, then returns a runner.
func New(env *script.Env, zones []Zone, h script.Handler) (*Runner, error) {
	if env == nil {
		env = script.NewEnv()
	}
	var errs []error
	seen := map[string]bool{}
	sorted := append([]Zone(nil), zones...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for i, z := range sorted {
		if z.ID == "" {
			errs = append(errs, fmt.Errorf("trigger: zone %d has no id", i))
			continue
		}
		if seen[z.ID] {
			errs = append(errs, fmt.Errorf("trigger: duplicate zone id %q", z.ID))
		}
		seen[z.ID] = true
		if z.Bounds.Empty() {
			errs = append(errs, fmt.Errorf("trigger: zone %q has an empty rect", z.ID))
		}
		if err := z.When.Validate("zone " + z.ID + ".when"); err != nil {
			errs = append(errs, err)
		}
		for j, a := range z.Then {
			if err := a.Validate(fmt.Sprintf("zone %s.then[%d]", z.ID, j)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := script.JoinErrors(errs); err != nil {
		return nil, err
	}
	return &Runner{
		zones:  sorted,
		inside: map[string]bool{},
		fired:  map[string]bool{},
		env:    env,
		h:      h,
	}, nil
}

// Step moves the probe rect and fires whatever it just entered.
//
// A zone whose once-flag is already set is still tracked for Inside(), so a
// debug panel can say "the player is standing in gate, which fired at 12s".
func (r *Runner) Step(probe core.Rect) Report {
	var rep Report
	for i := range r.zones {
		z := &r.zones[i]
		now := probe.Intersects(z.Bounds)
		was := r.inside[z.ID]
		r.inside[z.ID] = now
		if !now || was {
			continue
		}
		if z.Once && r.fired[z.ID] {
			continue
		}
		ok, err := z.When.Eval(r.env)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("zone %s: %v", z.ID, err))
			continue
		}
		if !ok {
			continue
		}
		if err := script.ApplyAll(r.env, z.Then, r.h); err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("zone %s: %v", z.ID, err))
			continue
		}
		r.fired[z.ID] = true
		rep.Fired = append(rep.Fired, Fired{Zone: z.ID, Actions: z.Then})
	}
	return rep
}

// Inside lists the zones the probe is standing in, sorted.
func (r *Runner) Inside() []string {
	var out []string
	for id, in := range r.inside {
		if in {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// FiredZone lists the zones that have fired at least once, sorted.
func (r *Runner) FiredZone() []string {
	var out []string
	for id := range r.fired {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Zones returns the table, so a debug panel or a scene dump can list it.
func (r *Runner) Zones() []Zone { return append([]Zone(nil), r.zones...) }

// Env is the environment the conditions read and the actions write.
func (r *Runner) Env() *script.Env { return r.env }

// Restore re-marks zones as already fired, for a runner rebuilt from edited
// content. A zone whose rectangle changed but whose id did not keeps its "already
// happened" state, which is what stops a wind gust replaying because a designer
// widened the box it lives in.
func (r *Runner) Restore(fired []string) {
	for _, id := range fired {
		r.fired[id] = true
	}
}

// Forget clears the edge and once state, for a level restart. Flags survive
// (they are the level's memory); "you are inside this zone" does not.
func (r *Runner) Forget() {
	r.inside = map[string]bool{}
	r.fired = map[string]bool{}
}

// --- JSON ---------------------------------------------------------------

// zoneDoc is the on-disk shape. The rect is a plain [x,y,w,h] array because that
// is what reads best in a hand-written level file, and converting it here keeps
// core.Rect out of the JSON contract.
type zoneDoc struct {
	ID   string          `json:"id"`
	Rect [4]float64      `json:"rect"`
	Once bool            `json:"once,omitempty"`
	When *script.Cond    `json:"when,omitempty"`
	Then []script.Action `json:"then"`
}

type levelDoc struct {
	Zones []zoneDoc `json:"zones"`
}

// Load decodes a level's trigger table from JSON.
//
// Errors name the offending zone: "zone gate: ...". A level file is data, so the
// only way to make a mistake is by hand, and a hand-written file deserves an
// error that points at the line it got wrong.
func Load(data []byte) ([]Zone, error) {
	var doc levelDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("trigger: level json: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("trigger: level json has trailing data")
	}
	out := make([]Zone, 0, len(doc.Zones))
	for i, z := range doc.Zones {
		if z.ID == "" {
			return nil, fmt.Errorf("trigger: zone %d has no id", i)
		}
		out = append(out, Zone{
			ID:     z.ID,
			Bounds: core.R(z.Rect[0], z.Rect[1], z.Rect[2], z.Rect[3]),
			Once:   z.Once,
			When:   z.When,
			Then:   z.Then,
		})
	}
	return out, nil
}

// Save encodes zones back to the on-disk shape, which is what a level editor
// (or a test that round-trips a file) needs.
func Save(zones []Zone) ([]byte, error) {
	doc := levelDoc{Zones: make([]zoneDoc, 0, len(zones))}
	for _, z := range zones {
		doc.Zones = append(doc.Zones, zoneDoc{
			ID:   z.ID,
			Rect: [4]float64{z.Bounds.X, z.Bounds.Y, z.Bounds.W, z.Bounds.H},
			Once: z.Once,
			When: z.When,
			Then: z.Then,
		})
	}
	return json.MarshalIndent(doc, "", "  ")
}
