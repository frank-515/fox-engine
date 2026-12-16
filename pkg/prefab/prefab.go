// Package prefab stores entity templates as named bags of numbers and strings,
// built in code and then overridden by JSON.
//
// The shape is deliberately untyped. Fox Engine has no idea what "hp" or "speed"
// mean, and it should not: the game's spawn function reads the fields it knows
// and ignores the rest. What the engine does provide is the boring part that
// every game rewrites badly — merge order, typo protection and a stable listing.
//
// Merge order, lowest priority first:
//
//	code builder  ->  JSON override  ->  per-spawn tweak (the caller's job)
//
// Layering rule (enforced by internal/archtest): this package may import
// pkg/core and nothing else from the module.
package prefab

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// Def is one template. Numbers and Tags are private so the only way in is the
// builder, which is what lets Define reject a nameless template.
type Def struct {
	name    string
	numbers map[string]float64
	tags    map[string]string
}

// Name is the template key.
func (d Def) Name() string { return d.name }

// Num reads a number; missing keys read as 0, like attr.Set.
func (d Def) Num(key string) float64 { return d.numbers[key] }

// HasNum reports whether the key exists — for the cases where "unset" and "zero"
// must differ.
func (d Def) HasNum(key string) bool {
	_, ok := d.numbers[key]
	return ok
}

// Tag reads a string field; missing keys read as "".
func (d Def) Tag(key string) string { return d.tags[key] }

// Numbers returns a copy of the numeric fields, which is what a scene dump or a
// debug overlay prints.
func (d Def) Numbers() map[string]float64 {
	out := make(map[string]float64, len(d.numbers))
	for k, v := range d.numbers {
		out[k] = v
	}
	return out
}

// Tags returns a copy of the string fields.
func (d Def) Tags() map[string]string {
	out := make(map[string]string, len(d.tags))
	for k, v := range d.tags {
		out[k] = v
	}
	return out
}

// Builder constructs a Def in code: the "code constructor" half of the design.
type Builder struct{ d Def }

// New starts a template.
func New(name string) *Builder {
	return &Builder{d: Def{name: name, numbers: map[string]float64{}, tags: map[string]string{}}}
}

// Num sets a numeric field and returns the builder for chaining.
func (b *Builder) Num(key string, v float64) *Builder {
	if key != "" {
		b.d.numbers[key] = v
	}
	return b
}

// Tag sets a string field.
func (b *Builder) Tag(key, v string) *Builder {
	if key != "" {
		b.d.tags[key] = v
	}
	return b
}

// Build returns the template. A template with no name is the caller's bug, and
// Define reports it.
func (b *Builder) Build() Def { return b.d.Clone() }

// Clone deep-copies a template, so a caller cannot mutate a registered one.
func (d Def) Clone() Def {
	out := Def{name: d.name, numbers: make(map[string]float64, len(d.numbers)), tags: make(map[string]string, len(d.tags))}
	for k, v := range d.numbers {
		out.numbers[k] = v
	}
	for k, v := range d.tags {
		out.tags[k] = v
	}
	return out
}

// Registry holds the templates by name.
type Registry struct {
	defs map[string]Def
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{defs: map[string]Def{}}
}

// Define registers a template. Redefining the same name replaces it, which is
// what a hot reload of the JSON wants; a nameless template is an error because it
// could never be looked up.
func (r *Registry) Define(d Def) error {
	if d.name == "" {
		return fmt.Errorf("prefab: template without a name")
	}
	r.defs[d.name] = d.Clone()
	return nil
}

// Get returns a copy of the template. Copies matter: a spawn function that
// tweaks "hp" for one instance must not change the template for the next.
func (r *Registry) Get(name string) (Def, bool) {
	d, ok := r.defs[name]
	if !ok {
		return Def{}, false
	}
	return d.Clone(), true
}

// Names lists the templates in sorted order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.defs))
	for n := range r.defs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Len is the template count.
func (r *Registry) Len() int { return len(r.defs) }

// overrideDoc is the JSON shape: template name -> fields to change.
type overrideDoc map[string]struct {
	Numbers map[string]float64 `json:"numbers"`
	Tags    map[string]string  `json:"tags"`
}

// Override applies a JSON document on top of the registered templates.
//
// Two mistakes are refused instead of being silently ignored, because both are
// invisible at runtime and expensive to find:
//
//   - a template name that does not exist (a typo, or JSON out of sync with code)
//   - a numeric key the template does not declare (same reason)
//
// String tags may be changed but not invented, so a mistyped tag key fails too.
// The whole document is validated before anything is written: a bad line leaves
// the registry exactly as it was.
func (r *Registry) Override(data []byte) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc overrideDoc
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("prefab: parse overrides: %w", err)
	}
	if len(doc) == 0 {
		return nil
	}

	// Validate against a copy first.
	next := make(map[string]Def, len(r.defs))
	for k, v := range r.defs {
		next[k] = v.Clone()
	}
	for name, patch := range doc {
		def, ok := next[name]
		if !ok {
			return fmt.Errorf("prefab: override for unknown template %q (known: %v)", name, r.Names())
		}
		for k, v := range patch.Numbers {
			if !def.HasNum(k) {
				return fmt.Errorf("prefab: template %q has no number %q (has: %v)", name, k, sortedKeys(def.numbers))
			}
			def.numbers[k] = v
		}
		for k, v := range patch.Tags {
			if _, ok := def.tags[k]; !ok {
				return fmt.Errorf("prefab: template %q has no tag %q (has: %v)", name, k, sortedKeys(def.tags))
			}
			def.tags[k] = v
		}
		next[name] = def
	}
	r.defs = next
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
