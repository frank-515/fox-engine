package anim

// The state machine: who decides which clip plays.
//
// Everything below Mixer answers "how do two clips overlap". What was still
// missing is the layer above: an entity's animation was a chain of if-else in the
// update loop — "if grounded and moving play run, else if grounded play idle" —
// copied into every demo, with the hurt and death cases bolted on later and never
// quite agreeing with the others. That chain is a state machine with its states
// spelled as string literals, so this is the same logic with the states, the
// conditions and the transition times moved into data.
//
// The four pieces that make it more than a switch:
//
//   - Params are declared, not created on write. Setting an undeclared parameter
//     is an error, because the alternative is a typo that silently never
//     transitions and a two-hour hunt at 2am.
//   - Triggers are consumed by the transition that used them. A "hurt" trigger
//     that stays set fires every transition on it, every frame, forever.
//   - ExitTime lets a transition wait for the source clip to reach a point (an
//     attack that must finish before idle), and Interrupt overrides it (death,
//     which does not wait for anything).
//   - The transition list is the priority order. Two conditions met in one tick
//     take the first transition written, so the file reads top to bottom as the
//     rule book.
//
// What this deliberately does not do: nested sub-machines, blend tree nodes
// inside blend trees, and 2D bone animation. The first two are R5's problem at the
// earliest and the third was turned down in D-284.

import (
	"encoding/json"
	"fmt"
	"image"
	"sort"
	"strconv"
	"strings"
)

// ParamKind is what a parameter holds.
type ParamKind uint8

const (
	// ParamFloat is a number: speed, health, aim height.
	ParamFloat ParamKind = iota
	// ParamBool is a switch: grounded, armed.
	ParamBool
	// ParamTrigger is a one-shot: hurt, land, dash. Setting it is an event, and
	// whichever transition uses it clears it.
	ParamTrigger
)

// String is the word the FSM JSON and the tools use.
func (k ParamKind) String() string {
	switch k {
	case ParamFloat:
		return "float"
	case ParamBool:
		return "bool"
	case ParamTrigger:
		return "trigger"
	}
	return "unknown"
}

// ParseParamKind is the inverse of String, for JSON and for tools.
func ParseParamKind(s string) (ParamKind, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "float":
		return ParamFloat, nil
	case "bool", "boolean":
		return ParamBool, nil
	case "trigger":
		return ParamTrigger, nil
	}
	return 0, fmt.Errorf("anim: unknown parameter kind %q (want float, bool or trigger)", s)
}

// paramValue is one declared parameter and its state.
type paramValue struct {
	kind    ParamKind
	f       float64
	b       bool
	pending bool // trigger set, not yet consumed
}

// Params is a declared set of parameters.
//
// The zero value is not usable; call NewParams.
type Params struct {
	vals  map[string]*paramValue
	order []string
}

// NewParams returns an empty parameter set.
func NewParams() *Params { return &Params{vals: map[string]*paramValue{}} }

// Declare adds a parameter. Declaring the same name twice is an error rather
// than a no-op: two parts of a file disagreeing about a parameter's type is a
// bug that would otherwise resolve to whichever line ran last.
func (p *Params) Declare(name string, kind ParamKind) error {
	if name == "" {
		return fmt.Errorf("anim: parameter with an empty name")
	}
	if _, ok := p.vals[name]; ok {
		return fmt.Errorf("anim: parameter %q declared twice", name)
	}
	p.vals[name] = &paramValue{kind: kind}
	p.order = append(p.order, name)
	return nil
}

// Names lists the declared parameters in declaration order.
func (p *Params) Names() []string { return append([]string(nil), p.order...) }

// Kind reports a parameter's type.
func (p *Params) Kind(name string) (ParamKind, bool) {
	v, ok := p.vals[name]
	if !ok {
		return 0, false
	}
	return v.kind, true
}

func (p *Params) get(name string, kind ParamKind) (*paramValue, error) {
	v, ok := p.vals[name]
	if !ok {
		return nil, fmt.Errorf("anim: no parameter %q (declared: %s)", name, strings.Join(p.order, ", "))
	}
	if v.kind != kind {
		return nil, fmt.Errorf("anim: parameter %q is %s, not %s", name, v.kind, kind)
	}
	return v, nil
}

// SetFloat writes a float parameter.
func (p *Params) SetFloat(name string, value float64) error {
	v, err := p.get(name, ParamFloat)
	if err != nil {
		return err
	}
	v.f = value
	return nil
}

// SetBool writes a bool parameter.
func (p *Params) SetBool(name string, value bool) error {
	v, err := p.get(name, ParamBool)
	if err != nil {
		return err
	}
	v.b = value
	return nil
}

// Fire sets a trigger. Firing one that is already set leaves it set: two hits in
// one frame are still one hurt state, and consuming it twice is not a thing.
func (p *Params) Fire(name string) error {
	v, err := p.get(name, ParamTrigger)
	if err != nil {
		return err
	}
	v.pending = true
	return nil
}

// Clear resets a trigger without consuming it — "the hit was cancelled".
func (p *Params) Clear(name string) error {
	v, err := p.get(name, ParamTrigger)
	if err != nil {
		return err
	}
	v.pending = false
	return nil
}

// Float reads a float parameter.
func (p *Params) Float(name string) (float64, bool) {
	v, ok := p.vals[name]
	if !ok || v.kind != ParamFloat {
		return 0, false
	}
	return v.f, true
}

// Bool reads a bool parameter.
func (p *Params) Bool(name string) (bool, bool) {
	v, ok := p.vals[name]
	if !ok || v.kind != ParamBool {
		return false, false
	}
	return v.b, true
}

// Pending reports whether a trigger is set and waiting for a transition.
func (p *Params) Pending(name string) bool {
	v, ok := p.vals[name]
	return ok && v.kind == ParamTrigger && v.pending
}

// Consume takes a trigger: true if it was set, and it is cleared either way.
func (p *Params) Consume(name string) bool {
	v, ok := p.vals[name]
	if !ok || v.kind != ParamTrigger || !v.pending {
		return false
	}
	v.pending = false
	return true
}

// SetAny writes a parameter from a string, which is what a text protocol and a
// debug console have. "true"/"1"/"on" and "false"/"0"/"off" work for bools and
// triggers; anything else is a number. A trigger set to false is cleared, so a
// tool can undo a fire.
func (p *Params) SetAny(name, value string) error {
	v, ok := p.vals[name]
	if !ok {
		return fmt.Errorf("anim: no parameter %q (declared: %s)", name, strings.Join(p.order, ", "))
	}
	raw := strings.TrimSpace(value)
	low := strings.ToLower(raw)
	switch v.kind {
	case ParamFloat:
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return fmt.Errorf("anim: parameter %q wants a number, got %q", name, value)
		}
		v.f = f
		return nil
	case ParamBool:
		switch low {
		case "true", "1", "on", "yes":
			v.b = true
		case "false", "0", "off", "no":
			v.b = false
		default:
			return fmt.Errorf("anim: parameter %q wants true or false, got %q", name, value)
		}
		return nil
	default: // trigger
		switch low {
		case "true", "1", "on", "fire":
			v.pending = true
		case "false", "0", "off", "clear":
			v.pending = false
		default:
			return fmt.Errorf("anim: trigger %q wants fire/clear, got %q", name, value)
		}
		return nil
	}
}

// ParamState is one parameter as a tool reads it.
type ParamState struct {
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Value   float64 `json:"value"`
	Bool    bool    `json:"bool,omitempty"`
	Pending bool    `json:"pending,omitempty"`
}

// Snapshot lists every parameter in declaration order.
func (p *Params) Snapshot() []ParamState {
	out := make([]ParamState, 0, len(p.order))
	for _, name := range p.order {
		v := p.vals[name]
		out = append(out, ParamState{
			Name:    name,
			Kind:    v.kind.String(),
			Value:   v.f,
			Bool:    v.b,
			Pending: v.pending,
		})
	}
	return out
}

// Cond is one condition in a transition: a parameter, an operator, a value.
//
// An empty Op means "is true": for a bool, that it is set; for a trigger, that it
// is pending. Every other operator compares against Value, which is why a bool
// written as "grounded == 0" is legal and means "not grounded".
type Cond struct {
	Param string  `json:"param"`
	Op    string  `json:"op,omitempty"`
	Value float64 `json:"value,omitempty"`
}

// String is the condition as a person reads it, for the F3 panel and the tools.
func (c Cond) String() string {
	op := c.Op
	if op == "" {
		return c.Param
	}
	if op == "==" && c.Value == 0 {
		return "!" + c.Param
	}
	return fmt.Sprintf("%s %s %g", c.Param, op, c.Value)
}

var validOps = map[string]bool{"": true, ">": true, "<": true, ">=": true, "<=": true, "==": true, "!=": true}

// holds evaluates one condition. It never consumes a trigger: a condition that is
// checked but not chosen must not eat the event.
func (p *Params) holds(c Cond) bool {
	v, ok := p.vals[c.Param]
	if !ok {
		return false
	}
	switch v.kind {
	case ParamBool:
		// No operator means "is set": "ground" reads as grounded, not as "matches
		// the zero value". The explicit forms still work, because "ground == 0" is
		// how a JSON author writes "in the air" and "ground != 0" its mirror.
		if c.Op == "" {
			return v.b
		}
		want := c.Value != 0
		if c.Op == "!=" {
			want = !want
		}
		return v.b == want
	case ParamTrigger:
		if c.Op == "!=" {
			return !v.pending
		}
		return v.pending
	default:
		switch c.Op {
		case ">":
			return v.f > c.Value
		case "<":
			return v.f < c.Value
		case ">=":
			return v.f >= c.Value
		case "<=":
			return v.f <= c.Value
		case "!=":
			return v.f != c.Value
		default: // "" and "=="
			return v.f == c.Value
		}
	}
}

// TransitionSpec is one arrow in the graph.
//
// From empty or "*" is any state: the "hurt" and "die" arrows that come from
// nowhere in particular. Because the list is the priority order, putting those
// first is how they win over the locomotion transitions.
type TransitionSpec struct {
	From string `json:"from,omitempty"`
	To   string `json:"to"`
	// When must all hold. An empty list means "always", which is how a state
	// whose only exit is a timer is written.
	When []Cond `json:"when,omitempty"`
	// Duration is the fade in seconds. Zero is a hard cut, which on pixel art is
	// usually the right answer (a crossfade of two poses is a ghost).
	Duration float64 `json:"duration,omitempty"`
	// ExitTime is 0..1 of the source clip that must have played first. Zero means
	// "no wait". It is ignored when the machine has just entered a state with no
	// time behind it — see Machine.exitReady.
	ExitTime float64 `json:"exitTime,omitempty"`
	// Interrupt skips ExitTime: death does not wait for the walk cycle.
	Interrupt bool `json:"interrupt,omitempty"`
}

// FromAny reports whether this transition may start in any state.
func (t TransitionSpec) FromAny() bool { return t.From == "" || t.From == "*" }

// String renders the arrow for a debug panel: "run -> jump [speed > 0]".
func (t TransitionSpec) String() string {
	from := t.From
	if from == "" {
		from = "*"
	}
	var conds []string
	for _, c := range t.When {
		conds = append(conds, c.String())
	}
	s := from + " -> " + t.To
	if len(conds) > 0 {
		s += " [" + strings.Join(conds, " && ") + "]"
	}
	if t.ExitTime > 0 && !t.Interrupt {
		s += fmt.Sprintf(" @%d%%", int(t.ExitTime*100))
	}
	return s
}

// NodeDef is one state: a name and what it plays.
//
// Exactly one of Clip and Tree is set. A tree is a state too — "locomotion" as a
// 1D blend of walk and run is one node, not two nodes and a fade.
type NodeDef struct {
	Name string `json:"name"`
	Clip string `json:"clip,omitempty"`
	// Speed scales the node's clock: a 0.6 crawl, a 2.0 dash.
	Speed float64 `json:"speed,omitempty"`
	Tree  *Tree   `json:"tree,omitempty"`
}

// FSM is a whole state machine as data: parameters, states, arrows, start.
type FSM struct {
	Start       string           `json:"start"`
	Params      []ParamDef       `json:"params,omitempty"`
	Nodes       []NodeDef        `json:"nodes"`
	Transitions []TransitionSpec `json:"transitions,omitempty"`
}

// ParamDef is one declared parameter in the file.
type ParamDef struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// LoadFSM parses a definition. It validates everything it can without a clip set
// (structure, parameters, arrows) and leaves the "does this clip exist" half to
// NewMachine, which has the set.
func LoadFSM(data []byte) (*FSM, error) {
	var f FSM
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("anim: FSM JSON: %w", err)
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Validate reports every structural error at once, not the first: a file with six
// typos should cost one edit, not six runs.
func (f *FSM) Validate() error {
	var errs []string
	if f == nil {
		return fmt.Errorf("anim: nil FSM")
	}
	kinds := map[string]ParamKind{}
	for _, p := range f.Params {
		k, err := ParseParamKind(p.Kind)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if p.Name == "" {
			errs = append(errs, "parameter with an empty name")
			continue
		}
		if _, dup := kinds[p.Name]; dup {
			errs = append(errs, fmt.Sprintf("parameter %q declared twice", p.Name))
			continue
		}
		kinds[p.Name] = k
	}
	if len(f.Nodes) == 0 {
		errs = append(errs, "no nodes")
	}
	names := map[string]bool{}
	for _, n := range f.Nodes {
		if n.Name == "" {
			errs = append(errs, "node with an empty name")
			continue
		}
		if names[n.Name] {
			errs = append(errs, fmt.Sprintf("node %q declared twice", n.Name))
		}
		names[n.Name] = true
		switch {
		case n.Clip == "" && n.Tree == nil:
			errs = append(errs, fmt.Sprintf("node %q plays nothing (set clip or tree)", n.Name))
		case n.Clip != "" && n.Tree != nil:
			errs = append(errs, fmt.Sprintf("node %q sets both clip and tree", n.Name))
		}
		if n.Tree != nil {
			errs = append(errs, n.Tree.errs(n.Name, kinds)...)
		}
	}
	if f.Start == "" {
		errs = append(errs, "no start node")
	} else if !names[f.Start] {
		errs = append(errs, fmt.Sprintf("start node %q is not declared", f.Start))
	}
	for i, t := range f.Transitions {
		where := fmt.Sprintf("transition %d (%s)", i, t)
		if t.To == "" {
			errs = append(errs, where+": no target")
		} else if !names[t.To] {
			errs = append(errs, fmt.Sprintf("%s: target %q is not declared", where, t.To))
		}
		if t.From != "" && t.From != "*" && !names[t.From] {
			errs = append(errs, fmt.Sprintf("%s: source %q is not declared", where, t.From))
		}
		if t.ExitTime < 0 || t.ExitTime > 1 {
			errs = append(errs, fmt.Sprintf("%s: exitTime %g is outside 0..1", where, t.ExitTime))
		}
		if t.Duration < 0 {
			errs = append(errs, fmt.Sprintf("%s: negative duration", where))
		}
		for _, c := range t.When {
			if !validOps[c.Op] {
				errs = append(errs, fmt.Sprintf("%s: operator %q is not one of > < >= <= == !=", where, c.Op))
			}
			kind, ok := kinds[c.Param]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: condition on undeclared parameter %q", where, c.Param))
				continue
			}
			if kind == ParamFloat && c.Op == "" {
				errs = append(errs, fmt.Sprintf("%s: float %q needs an operator", where, c.Param))
			}
			if kind == ParamTrigger && c.Op != "" && c.Op != "!=" {
				errs = append(errs, fmt.Sprintf("%s: trigger %q only tests set/unset", where, c.Param))
			}
		}
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return fmt.Errorf("anim: FSM: %s", strings.Join(errs, "; "))
	}
	return nil
}

func (t *Tree) errs(node string, kinds map[string]ParamKind) []string {
	var errs []string
	at := func(s string) string { return fmt.Sprintf("node %q: %s", node, s) }
	if len(t.Points) == 0 {
		errs = append(errs, at("tree has no points"))
	}
	need := []string{t.Param}
	if t.Kind == Tree2D {
		need = []string{t.ParamX, t.ParamY}
	} else if t.Kind != Tree1D && t.Kind != "" {
		errs = append(errs, at(fmt.Sprintf("unknown tree kind %q", t.Kind)))
	}
	for _, p := range need {
		if p == "" {
			errs = append(errs, at("tree is missing a parameter name"))
			continue
		}
		kind, ok := kinds[p]
		if !ok {
			errs = append(errs, at("tree parameter "+p+" is not declared"))
			continue
		}
		if kind != ParamFloat {
			errs = append(errs, at("tree parameter "+p+" is "+kind.String()+", not float"))
		}
	}
	for _, pt := range t.Points {
		if pt.Clip == "" {
			errs = append(errs, at("tree point with no clip"))
		}
	}
	return errs
}

// TransitionLog is one arrow taken, for the debug panel and the tools.
type TransitionLog struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	At   float64 `json:"at"`
	Fade float64 `json:"fade,omitempty"`
}

// historyLen is how many transitions the machine keeps: the F3 panel shows five,
// and keeping a few more costs nothing while making "it flickered last second"
// answerable.
const historyLen = 16

// nodeRun is one state playing right now.
type nodeRun struct {
	def NodeDef
	// states are the clip players, keyed by clip name. A plain node has one; a
	// tree node has one per point's clip, all advancing so that a clip leaving the
	// blend at weight zero comes back where it left.
	states map[string]*State
	order  []string
	weight map[string]float64
}

func newRun(set *Set, def NodeDef) *nodeRun {
	r := &nodeRun{def: def, states: map[string]*State{}, weight: map[string]float64{}}
	speed := def.Speed
	if speed <= 0 {
		speed = 1
	}
	add := func(clip string) {
		if _, ok := r.states[clip]; ok {
			return
		}
		st := NewState(set)
		if !st.Play(clip) {
			// NewMachine already refused unknown clips; this is the reload path,
			// where a clip disappeared between validate and build.
			return
		}
		st.SetSpeed(speed)
		r.states[clip] = st
		r.order = append(r.order, clip)
	}
	if def.Tree != nil {
		for _, p := range def.Tree.Points {
			add(p.Clip)
		}
		return r
	}
	add(def.Clip)
	return r
}

// refresh recomputes the tree weights for this frame. A plain node keeps weight 1.
func (r *nodeRun) refresh(p *Params) {
	if r.def.Tree == nil {
		return
	}
	var x, y float64
	switch r.def.Tree.Kind {
	case Tree2D:
		x, _ = p.Float(r.def.Tree.ParamX)
		y, _ = p.Float(r.def.Tree.ParamY)
	default:
		x, _ = p.Float(r.def.Tree.Param)
	}
	for k := range r.weight {
		delete(r.weight, k)
	}
	for _, b := range r.def.Tree.weights(x, y) {
		if _, ok := r.states[b.clip]; !ok {
			continue
		}
		r.weight[b.clip] = b.w
	}
}

// dominant is the clip with the largest weight: what "which clip is playing"
// means for a blended state.
func (r *nodeRun) dominant() string {
	if r.def.Tree == nil {
		return r.def.Clip
	}
	best, bestW := "", -1.0
	for _, clip := range r.order {
		if w := r.weight[clip]; w > bestW {
			best, bestW = clip, w
		}
	}
	return best
}

// progress is how far through its clip the state is, 0..1. A tree reports its
// dominant clip, which is the one an exit time most plausibly refers to.
func (r *nodeRun) progress() float64 {
	name := r.dominant()
	st, ok := r.states[name]
	if !ok {
		return 1
	}
	clip, ok := st.set.Get(name)
	if !ok || clip.Duration() <= 0 {
		return 1
	}
	if st.Done() {
		return 1
	}
	p := st.Time() / clip.Duration()
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func (r *nodeRun) weightOf(clip string) float64 {
	if r.def.Tree == nil {
		if clip == r.def.Clip {
			return 1
		}
		return 0
	}
	return r.weight[clip]
}

// Machine is a running state machine over a clip set.
//
// Zero value is not usable; call NewMachine.
type Machine struct {
	set  *Set
	fsm  *FSM
	parm *Params

	cur  *nodeRun
	prev *nodeRun
	// fadeT is the elapsed fade, fadeDur the total. prev is nil when not fading.
	fadeT   float64
	fadeDur float64

	// entered is the machine clock when the current state started, and clock the
	// time now — both used for Time() and the debug panel.
	clock   float64
	entered float64

	history []TransitionLog
}

// NewMachine builds a machine and enters its start state.
func NewMachine(set *Set, f *FSM) (*Machine, error) {
	if set == nil {
		return nil, fmt.Errorf("anim: nil clip set")
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	for _, n := range f.Nodes {
		if err := checkClips(set, n); err != nil {
			return nil, err
		}
	}
	parm := NewParams()
	for _, p := range f.Params {
		k, _ := ParseParamKind(p.Kind) // Validate already refused bad kinds
		if err := parm.Declare(p.Name, k); err != nil {
			return nil, err
		}
	}
	m := &Machine{set: set, fsm: f, parm: parm}
	m.enter(f.Start)
	return m, nil
}

func checkClips(set *Set, n NodeDef) error {
	if n.Tree == nil {
		if _, ok := set.Get(n.Clip); !ok {
			return fmt.Errorf("anim: node %q plays clip %q, which the set does not have", n.Name, n.Clip)
		}
		return nil
	}
	for _, p := range n.Tree.Points {
		if _, ok := set.Get(p.Clip); !ok {
			return fmt.Errorf("anim: node %q blends clip %q, which the set does not have", n.Name, p.Clip)
		}
	}
	return nil
}

// Set returns the clip set the machine plays from.
func (m *Machine) Set() *Set { return m.set }

// FSM is the definition currently running.
func (m *Machine) FSM() *FSM { return m.fsm }

// Params is the live parameter set.
func (m *Machine) Params() *Params { return m.parm }

// SetFloat, SetBool and Fire are the parameter writes a game makes every frame.
func (m *Machine) SetFloat(name string, v float64) error { return m.parm.SetFloat(name, v) }
func (m *Machine) SetBool(name string, v bool) error     { return m.parm.SetBool(name, v) }
func (m *Machine) Fire(name string) error                { return m.parm.Fire(name) }

// SetParam writes a parameter from a string, for a tool or a console.
func (m *Machine) SetParam(name, value string) error { return m.parm.SetAny(name, value) }

// State is the current node's name.
func (m *Machine) State() string {
	if m.cur == nil {
		return ""
	}
	return m.cur.def.Name
}

// Time is how long the current state has been playing, in seconds.
func (m *Machine) Time() float64 {
	if m.cur == nil {
		return 0
	}
	return m.clock - m.entered
}

// Clip is the clip with the largest weight, which is the one "which clip is
// playing" means and the one the scene document reports.
func (m *Machine) Clip() string {
	if m.cur == nil {
		return ""
	}
	return m.cur.dominant()
}

// Index is that clip's frame.
func (m *Machine) Index() int {
	if m.cur == nil {
		return 0
	}
	if st, ok := m.cur.states[m.Clip()]; ok {
		return st.Index()
	}
	return 0
}

// Frame is the source rectangle to draw, the dominant clip's current frame.
func (m *Machine) Frame() image.Rectangle {
	if m.cur == nil {
		return image.Rectangle{}
	}
	if st, ok := m.cur.states[m.Clip()]; ok {
		return st.Frame()
	}
	return image.Rectangle{}
}

// Fading reports whether a transition is still mixing.
func (m *Machine) Fading() bool { return m.prev != nil && m.fadeDur > 0 }

// FadeProgress is 0..1 through the current fade, or 0 when not fading.
func (m *Machine) FadeProgress() float64 {
	if !m.Fading() {
		return 0
	}
	return clamp01(m.fadeT / m.fadeDur)
}

// NodeNames lists the states in declaration order.
func (m *Machine) NodeNames() []string {
	out := make([]string, 0, len(m.fsm.Nodes))
	for _, n := range m.fsm.Nodes {
		out = append(out, n.Name)
	}
	return out
}

// Transitions is the arrow list, in priority order.
func (m *Machine) Transitions() []TransitionSpec { return m.fsm.Transitions }

// History is the recent transitions, oldest first, capped at historyLen.
func (m *Machine) History() []TransitionLog { return append([]TransitionLog(nil), m.history...) }

// LastTransitions returns at most n arrows, newest last.
func (m *Machine) LastTransitions(n int) []TransitionLog {
	if n <= 0 || len(m.history) == 0 {
		return nil
	}
	out := m.history
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return append([]TransitionLog(nil), out...)
}

// SetSpeed scales every clock of the current state. A slow-motion hit sets it to
// 0.3 for half a second and puts it back.
func (m *Machine) SetSpeed(v float64) {
	if m.cur == nil {
		return
	}
	for _, st := range m.cur.states {
		st.SetSpeed(v)
	}
}

// enter jumps to a node with no fade. Used for the start state and by Reload.
func (m *Machine) enter(name string) bool {
	def, ok := m.node(name)
	if !ok {
		return false
	}
	m.cur = newRun(m.set, def)
	m.cur.refresh(m.parm)
	m.prev = nil
	m.fadeT, m.fadeDur = 0, 0
	m.entered = m.clock
	return true
}

func (m *Machine) node(name string) (NodeDef, bool) {
	for _, n := range m.fsm.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return NodeDef{}, false
}

// Update advances the clocks, runs one transition test and returns the events
// fired this call.
//
// The order is deliberate: advance, then decide. A parameter set this frame takes
// effect on the next Update, which is what makes "set jump, step one frame, read
// the state" a test a person can write down without counting substeps.
func (m *Machine) Update(dt float64) []Event {
	m.clock += dt
	if m.cur == nil {
		return nil
	}

	if m.prev != nil {
		m.fadeT += dt
		if m.fadeT >= m.fadeDur {
			m.prev = nil
		} else {
			// The outgoing clips keep animating so the fade looks alive; their
			// events are dropped, because a clip that has been switched away from
			// must not fire its hit frame afterwards.
			for _, st := range m.prev.states {
				st.Update(dt)
			}
		}
	}

	// Weights come from the parameters, so they are recomputed before the clips
	// advance: a tree whose speed doubled this frame shows the faster clip's
	// frame this frame, not next.
	m.cur.refresh(m.parm)

	var out []Event
	for _, clip := range m.cur.order {
		st := m.cur.states[clip]
		evs := st.Update(dt)
		if m.cur.weightOf(clip) <= 0 {
			continue // blended out: alive, silent
		}
		for _, ev := range evs {
			if hasName(out, ev.Name) {
				continue
			}
			ev.Track = string(TrackBase)
			out = append(out, ev)
		}
	}

	if tr, ok := m.choose(); ok {
		m.take(tr)
	}
	return out
}

// choose returns the first transition whose source, exit time and conditions all
// pass, in file order. A transition that passes is not committed here: the caller
// takes it, which is where the trigger is consumed.
func (m *Machine) choose() (TransitionSpec, bool) {
	here := m.State()
	for _, tr := range m.fsm.Transitions {
		if !tr.FromAny() && tr.From != here {
			continue
		}
		if tr.To == here && !tr.FromAny() {
			continue // an arrow to where it already is would reset the clip
		}
		if !m.exitReady(tr) {
			continue
		}
		ok := true
		for _, c := range tr.When {
			if !m.parm.holds(c) {
				ok = false
				break
			}
		}
		if ok {
			return tr, true
		}
	}
	return TransitionSpec{}, false
}

// exitReady is the exit-time gate: a transition with ExitTime waits until the
// source clip has played that fraction.
//
// A source that has not played a measurable part yet (a tree, an empty clip) is
// treated as ready: the alternative is a machine that deadlocks on a state whose
// clip turns out to be one frame long.
func (m *Machine) exitReady(tr TransitionSpec) bool {
	if tr.Interrupt || tr.ExitTime <= 0 {
		return true
	}
	if m.cur == nil {
		return true
	}
	return m.cur.progress() >= tr.ExitTime
}

// take switches to the transition's target and consumes the triggers it used.
//
// Consumption happens only here, on the arrow that actually won: a trigger that a
// losing transition tested must survive to fire the next test, or two arrows on
// "hurt" would make the second one miss.
func (m *Machine) take(tr TransitionSpec) {
	from := m.State()
	for _, c := range tr.When {
		if k, ok := m.parm.Kind(c.Param); ok && k == ParamTrigger {
			m.parm.Consume(c.Param)
		}
	}
	next := newRun(m.set, mustNode(m.fsm, tr.To))
	next.refresh(m.parm)

	m.prev = m.cur
	m.cur = next
	m.fadeT, m.fadeDur = 0, tr.Duration
	if tr.Duration <= 0 {
		m.prev = nil
	}
	m.entered = m.clock

	m.history = append(m.history, TransitionLog{From: from, To: tr.To, At: m.clock, Fade: tr.Duration})
	if len(m.history) > historyLen {
		m.history = m.history[len(m.history)-historyLen:]
	}
}

func mustNode(f *FSM, name string) NodeDef {
	for _, n := range f.Nodes {
		if n.Name == name {
			return n
		}
	}
	return NodeDef{Name: name}
}

// Sample returns the sprites to draw this frame: the outgoing state under the
// incoming one while a fade runs, with weights that sum to 1 per contributing
// state.
func (m *Machine) Sample() []Sample {
	var out []Sample
	if m.cur == nil {
		return nil
	}
	w := 1.0
	if m.Fading() {
		w = clamp01(m.fadeT / m.fadeDur)
		out = append(out, m.samples(m.prev, 1-w)...)
	}
	return append(out, m.samples(m.cur, w)...)
}

func (m *Machine) samples(r *nodeRun, scale float64) []Sample {
	if r == nil || scale <= 0 {
		return nil
	}
	var out []Sample
	for _, clip := range r.order {
		st := r.states[clip]
		weight := clamp01(r.weightOf(clip) * scale)
		if weight <= 0 {
			continue
		}
		if s := sampleOf(st, TrackBase, weight); s != nil {
			out = append(out, *s)
		}
	}
	return out
}

// BlendSample is one sprite in a snapshot.
type BlendSample struct {
	Clip   string  `json:"clip"`
	Frame  int     `json:"frame"`
	Weight float64 `json:"weight"`
}

// TransitionInfo is one arrow as a tool reads it.
type TransitionInfo struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	When     []string `json:"when,omitempty"`
	ExitTime float64  `json:"exitTime,omitempty"`
	Fade     float64  `json:"fade,omitempty"`
}

// Snapshot is the machine as the debug panel, the headless protocol and the MCP
// tool read it.
type Snapshot struct {
	State   string           `json:"state"`
	Prev    string           `json:"prev,omitempty"`
	Fade    float64          `json:"fade,omitempty"`
	Time    float64          `json:"time"`
	Clip    string           `json:"clip,omitempty"`
	Params  []ParamState     `json:"params,omitempty"`
	Nodes   []string         `json:"nodes,omitempty"`
	Arrows  []TransitionInfo `json:"transitions,omitempty"`
	History []TransitionLog  `json:"history,omitempty"`
	Samples []BlendSample    `json:"samples,omitempty"`
}

// Snapshot reads the machine's current state.
func (m *Machine) Snapshot() *Snapshot {
	s := &Snapshot{
		State:   m.State(),
		Time:    mathRound3(m.Time()),
		Fade:    mathRound3(m.FadeProgress()),
		Params:  m.parm.Snapshot(),
		Nodes:   m.NodeNames(),
		History: m.LastTransitions(5),
	}
	if m.cur != nil {
		s.Clip = m.cur.dominant()
	}
	if m.prev != nil {
		s.Prev = m.prev.def.Name
	}
	for _, tr := range m.fsm.Transitions {
		info := TransitionInfo{From: tr.From, To: tr.To, ExitTime: tr.ExitTime, Fade: tr.Duration}
		if info.From == "" {
			info.From = "*"
		}
		for _, c := range tr.When {
			info.When = append(info.When, c.String())
		}
		s.Arrows = append(s.Arrows, info)
	}
	for _, sm := range m.Sample() {
		s.Samples = append(s.Samples, BlendSample{Clip: sm.Clip, Frame: sm.Frame, Weight: mathRound3(sm.Weight)})
	}
	return s
}

// DebugLines is the F3 block: state, parameters and the last few arrows.
//
// Same shape as the audio panel's lines — plain text, one fact per line — because
// the headless protocol reads the same strings a player sees, which is what makes
// a screenshot and a tool agree.
func (m *Machine) DebugLines() []string {
	if m == nil || m.cur == nil {
		return nil
	}
	head := fmt.Sprintf("state %s  t=%.2fs", m.State(), m.Time())
	if m.Fading() {
		head += fmt.Sprintf("  fade %s->%s %d%%", m.prev.def.Name, m.State(), int(m.FadeProgress()*100))
	}
	lines := []string{head}

	var ps []string
	for _, p := range m.parm.Snapshot() {
		switch p.Kind {
		case ParamBool.String():
			ps = append(ps, fmt.Sprintf("%s=%t", p.Name, p.Bool))
		case ParamTrigger.String():
			v := "-"
			if p.Pending {
				v = "fired"
			}
			ps = append(ps, p.Name+"="+v)
		default:
			ps = append(ps, fmt.Sprintf("%s=%.2f", p.Name, p.Value))
		}
	}
	if len(ps) > 0 {
		lines = append(lines, "params "+strings.Join(ps, " "))
	}

	if sm := m.Sample(); len(sm) > 1 {
		var parts []string
		for _, s := range sm {
			parts = append(parts, fmt.Sprintf("%s %d%%", s.Clip, int(s.Weight*100+0.5)))
		}
		lines = append(lines, "blend "+strings.Join(parts, " + "))
	}

	// The last five arrows on one line: a column of arrows would push the panel
	// past the bottom of a 480x270 canvas, and the question "how did it get here"
	// is answered equally well left to right.
	if recent := m.LastTransitions(5); len(recent) > 0 {
		var parts []string
		for _, h := range recent {
			parts = append(parts, h.From+"->"+h.To)
		}
		lines = append(lines, "recent "+strings.Join(parts, " "))
	}
	return lines
}

// Reload swaps in a new definition, keeping the current state when it still
// exists.
//
// The failure contract is the important half: a bad edit returns the error and
// leaves the running machine exactly as it was, so saving a half-typed JSON file
// does not freeze the demo mid-jump. The caller decides whether to show the error.
func (m *Machine) Reload(f *FSM) error {
	if err := f.Validate(); err != nil {
		return err
	}
	for _, n := range f.Nodes {
		if err := checkClips(m.set, n); err != nil {
			return err
		}
	}

	old := m.parm
	parm := NewParams()
	for _, p := range f.Params {
		k, _ := ParseParamKind(p.Kind)
		if err := parm.Declare(p.Name, k); err != nil {
			return err
		}
		// Carry values across when the name and type match: renaming a node should
		// not reset the speed the game has been writing every frame.
		if k == ParamFloat {
			if v, ok := old.Float(p.Name); ok {
				_ = parm.SetFloat(p.Name, v)
			}
		} else if k == ParamBool {
			if v, ok := old.Bool(p.Name); ok {
				_ = parm.SetBool(p.Name, v)
			}
		}
	}

	state := m.State()
	m.fsm, m.parm = f, parm
	if !m.enter(state) {
		m.enter(f.Start)
	}
	return nil
}

func mathRound3(v float64) float64 {
	const s = 1000
	return float64(int(v*s+0.5)) / s
}
