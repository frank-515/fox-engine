// Package inspect is the engine's live, named state: what a tool can read, what
// it may change, and what it may ask the game to do.
//
// Fox Engine has no visual editor and is not getting one. What it has instead is
// this: every demo declares a small tree of objects — the player, the camera, the
// animation, the level, the save — with typed fields and named actions. A headless
// harness, the MCP server and an AI all read and write that tree through the same
// four verbs (get, set, call, undo). "Edit the level" becomes "set world/player/x
// to 120 and step", which is a sentence a model can write and a test can assert.
//
// Three rules make the difference between an inspector and a pile of pointers:
//
//  1. A field is typed. Setting a number to "abc" is an error that names the type,
//     not a silent zero.
//  2. A range is declared, not implied. Setting a value outside [Min, Max] is an
//     error that names the bounds. Clamping silently is how a tool reports success
//     while the game ignores it.
//  3. A write is undoable. Every Set pushes the previous value; Undo puts it back.
//     An agent exploring "what if this were 3" must be able to come back.
package inspect

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Kind is a field's type, which decides how a string from a tool is parsed.
type Kind string

const (
	Number Kind = "number"
	Bool   Kind = "bool"
	String Kind = "string"
)

// Field is one named value on an object.
//
// Get and Set are closures, not pointers: the demo keeps ownership of its own
// structs, and a field can recompute (a camera's zoom reads through a transform)
// without the inspector knowing how.
type Field struct {
	Name string // "x"
	Kind Kind
	Doc  string
	// Min and Max bound a Number. Both zero means unbounded, which is why a field
	// that must be positive says so in Doc as well.
	Min, Max float64
	ReadOnly bool

	get func() any
	set func(any) error
}

// Object is a named group: "world/player", "world/camera".
type Object struct {
	Path    string
	Doc     string
	Actions []Action
	fields  map[string]*Field
	order   []string
}

// Action is something the game can be asked to do, as opposed to a value it can
// be made to hold. "respawn", "play", "zoom in" — verbs, not nouns.
type Action struct {
	Name string
	Doc  string
	Run  func(arg string) (any, error)
}

// Registry is the whole tree plus the undo stack.
type Registry struct {
	name   string
	objs   map[string]*Object
	order  []string
	undo   []undoEntry
	maxUnd int
}

type undoEntry struct {
	path string
	old  any
}

// New returns an empty registry for a world called name.
func New(name string) *Registry {
	return &Registry{name: name, objs: map[string]*Object{}, maxUnd: 64}
}

// Name is the world the registry belongs to.
func (r *Registry) Name() string { return r.name }

// Object declares (or returns) an object at path. Paths are slash-separated and
// describe the tree: "world/player/pos" and "world/player/vel" live under the same
// "world/player".
func (r *Registry) Object(path, doc string) *Object {
	if r.objs == nil {
		r.objs = map[string]*Object{}
	}
	if o, ok := r.objs[path]; ok {
		if doc != "" {
			o.Doc = doc
		}
		return o
	}
	o := &Object{Path: path, Doc: doc, fields: map[string]*Field{}}
	r.objs[path] = o
	r.order = append(r.order, path)
	return o
}

// Num declares a number field. A nil setter makes it read-only, which is the
// honest declaration for "you can look, not touch" (a frame counter, a level name).
func (o *Object) Num(name, doc string, get func() float64, set func(float64), lo, hi float64) *Object {
	f := &Field{Name: name, Kind: Number, Doc: doc, Min: lo, Max: hi, ReadOnly: set == nil,
		get: func() any { return get() }}
	if set != nil {
		f.set = func(v any) error {
			n, ok := v.(float64)
			if !ok {
				return fmt.Errorf("internal: %s.%s got %T, want float64", o.Path, name, v)
			}
			set(n)
			return nil
		}
	}
	o.fields[name] = f
	o.order = append(o.order, name)
	return o
}

// Flag declares a bool field.
func (o *Object) Flag(name, doc string, get func() bool, set func(bool)) *Object {
	f := &Field{Name: name, Kind: Bool, Doc: doc, ReadOnly: set == nil,
		get: func() any { return get() }}
	if set != nil {
		f.set = func(v any) error {
			b, ok := v.(bool)
			if !ok {
				return fmt.Errorf("internal: %s.%s got %T, want bool", o.Path, name, v)
			}
			set(b)
			return nil
		}
	}
	o.fields[name] = f
	o.order = append(o.order, name)
	return o
}

// Text declares a string field.
func (o *Object) Text(name, doc string, get func() string, set func(string)) *Object {
	f := &Field{Name: name, Kind: String, Doc: doc, ReadOnly: set == nil,
		get: func() any { return get() }}
	if set != nil {
		f.set = func(v any) error {
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("internal: %s.%s got %T, want string", o.Path, name, v)
			}
			set(s)
			return nil
		}
	}
	o.fields[name] = f
	o.order = append(o.order, name)
	return o
}

// Act declares a callable action. The argument is whatever the tool sent in
// "value", so "play" with "run" and "zoom" with "2" are the same verb shape.
func (o *Object) Act(name, doc string, run func(arg string) (any, error)) *Object {
	o.Actions = append(o.Actions, Action{Name: name, Doc: doc, Run: run})
	return o
}

// ---------------------------------------------------------------------------
// The four verbs

// Get reads one field by "object/field".
func (r *Registry) Get(path string) (any, error) {
	_, f, err := r.field(path)
	if err != nil {
		return nil, err
	}
	return f.get(), nil
}

// Set parses value as the field's type, checks its range and writes it. It
// returns the value as stored, so a caller can echo what actually happened
// instead of what it asked for.
func (r *Registry) Set(path, value string) (any, error) {
	_, f, err := r.field(path)
	if err != nil {
		return nil, err
	}
	if f.ReadOnly {
		return nil, fmt.Errorf("%s is read-only", path)
	}
	parsed, err := parse(f, value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Kind == Number {
		n := parsed.(float64)
		if (f.Min != 0 || f.Max != 0) && (n < f.Min || n > f.Max) {
			return nil, fmt.Errorf("%s: %v is outside [%v, %v]", path, n, f.Min, f.Max)
		}
	}
	old := f.get()
	if err := f.set(parsed); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r.undo = append(r.undo, undoEntry{path: path, old: old})
	if len(r.undo) > r.maxUnd {
		r.undo = r.undo[len(r.undo)-r.maxUnd:]
	}
	return f.get(), nil
}

// Call runs an action on the object at path. The object part is the path up to
// the last slash, so "world/anim" + "play" reads as one sentence.
func (r *Registry) Call(path, action, arg string) (any, error) {
	o, ok := r.objs[path]
	if !ok {
		return nil, fmt.Errorf("no object %q (try inspect)", path)
	}
	for _, a := range o.Actions {
		if a.Name != action {
			continue
		}
		return a.Run(arg)
	}
	return nil, fmt.Errorf("%s has no action %q (has %s)", path, action, actionList(o))
}

// Undo puts the last written field back. It reports the path it restored and
// whether there was anything to undo.
func (r *Registry) Undo() (path string, ok bool, err error) {
	if len(r.undo) == 0 {
		return "", false, nil
	}
	e := r.undo[len(r.undo)-1]
	r.undo = r.undo[:len(r.undo)-1]
	_, f, ferr := r.field(e.path)
	if ferr != nil {
		return "", false, ferr
	}
	if err := f.set(e.old); err != nil {
		return "", false, fmt.Errorf("%s: undo: %w", e.path, err)
	}
	return e.path, true, nil
}

// UndoDepth is how many writes can still be taken back.
func (r *Registry) UndoDepth() int { return len(r.undo) }

// ---------------------------------------------------------------------------
// Describing the tree

// FieldInfo is one field as a tool sees it.
type FieldInfo struct {
	Name     string  `json:"name"`
	Kind     Kind    `json:"kind"`
	Doc      string  `json:"doc,omitempty"`
	Min      float64 `json:"min,omitempty"`
	Max      float64 `json:"max,omitempty"`
	ReadOnly bool    `json:"readOnly,omitempty"`
	Value    any     `json:"value"`
}

// ActionInfo is one action as a tool sees it.
type ActionInfo struct {
	Name string `json:"name"`
	Doc  string `json:"doc,omitempty"`
}

// ObjectInfo is one object with its fields and their current values.
type ObjectInfo struct {
	Path    string       `json:"path"`
	Doc     string       `json:"doc,omitempty"`
	Fields  []FieldInfo  `json:"fields"`
	Actions []ActionInfo `json:"actions,omitempty"`
}

// Tree describes every object in declaration order, with values. Declaration
// order and not map order: a tool diffing two dumps must not see the tree
// reshuffle between calls.
func (r *Registry) Tree() any {
	out := make([]ObjectInfo, 0, len(r.order))
	for _, path := range r.order {
		o := r.objs[path]
		info := ObjectInfo{Path: o.Path, Doc: o.Doc}
		for _, name := range o.order {
			f := o.fields[name]
			info.Fields = append(info.Fields, FieldInfo{
				Name: f.Name, Kind: f.Kind, Doc: f.Doc,
				Min: f.Min, Max: f.Max, ReadOnly: f.ReadOnly, Value: f.get(),
			})
		}
		for _, a := range o.Actions {
			info.Actions = append(info.Actions, ActionInfo{Name: a.Name, Doc: a.Doc})
		}
		out = append(out, info)
	}
	return out
}

// Paths lists every "object/field" path, sorted. It is the answer to "what can I
// poke?" when a tool has a typo and needs the real names.
func (r *Registry) Paths() []string {
	var out []string
	for _, path := range r.order {
		o := r.objs[path]
		for _, name := range o.order {
			out = append(out, path+"/"+name)
		}
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// helpers

var errNoPath = errors.New("empty path")

func (r *Registry) field(path string) (*Object, *Field, error) {
	if path == "" {
		return nil, nil, errNoPath
	}
	i := strings.LastIndex(path, "/")
	if i <= 0 || i == len(path)-1 {
		return nil, nil, fmt.Errorf("%q is not an object/field path (try inspect)", path)
	}
	objPath, name := path[:i], path[i+1:]
	o, ok := r.objs[objPath]
	if !ok {
		return nil, nil, fmt.Errorf("no object %q (try inspect)", objPath)
	}
	f, ok := o.fields[name]
	if !ok {
		return nil, nil, fmt.Errorf("%s has no field %q (has %s)", objPath, name, fieldList(o))
	}
	return o, f, nil
}

func fieldList(o *Object) string {
	if len(o.order) == 0 {
		return "none"
	}
	return strings.Join(o.order, ", ")
}

func actionList(o *Object) string {
	if len(o.Actions) == 0 {
		return "none"
	}
	names := make([]string, len(o.Actions))
	for i, a := range o.Actions {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// parse turns a tool's string into the field's type. Errors name the type and
// echo what arrived, because "invalid value" tells a caller nothing.
func parse(f *Field, s string) (any, error) {
	switch f.Kind {
	case Number:
		n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", s)
		}
		return n, nil
	case Bool:
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "1", "on", "yes":
			return true, nil
		case "false", "0", "off", "no":
			return false, nil
		}
		return nil, fmt.Errorf("%q is not a bool (true/false)", s)
	case String:
		return s, nil
	}
	return nil, fmt.Errorf("unknown kind %q", f.Kind)
}
