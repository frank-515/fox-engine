// Package edit is the engine's answer to "where is the level editor".
//
// Fox Engine has no drag-and-drop editor and is not getting one. What it has
// instead is a document: a JSON tree that a game already owns (zones, dialogue,
// props), opened for reading and writing by path, checked against the game's own
// loader, applied to the live world, and saved back to the file it came from.
//
// The unit of work is one sentence an agent can write, a test can assert and a
// human can read:
//
//	set platformer/zones zones[0].rect[2] to 140 → the wind zone is wider
//	set platformer/actors actors[1].pos[0] to 340   → the owl is 40 units right
//
// Four rules, borrowed from pkg/inspect because they are what separates an
// editor from a pile of pointers:
//
//  1. A path that does not exist is an error naming the siblings. Creating
//     "oncee" beside "once" must fail at the edit, not silently default to false
//     on the next load.
//  2. A value has the type of the value it replaces. Setting a number to "abc" is
//     an error that names the type.
//  3. Validation is the game's loader, not a second opinion. A doc whose Apply
//     re-runs trigger.Load can never hold content the game would reject.
//  4. A failed edit changes nothing. The tree is copied, validated, and only then
//     swapped in; if Apply fails the old tree goes back.
package edit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Doc is one editable document.
//
// Root is a JSON object because every content file in the engine is one. Validate
// and Apply are the game's, not the package's: the package never guesses what a
// number means, it only moves values and asks.
type Doc struct {
	// ID is how a tool names the document: "platformer/zones".
	ID string
	// Doc is one sentence for a model: what this document is and what happens
	// when it changes.
	Doc string
	// File is where Save writes and Revert reads. Empty means the document is
	// generated from code and can only be read.
	File string
	// Root is the tree.
	Root map[string]any

	// Validate rejects a tree the game could not load. Called after every change,
	// before Apply.
	Validate func(root map[string]any) error
	// Apply makes the live world match Root. Called after a successful Validate.
	Apply func() error

	// saved is the tree as it was last loaded or written, for Dirty.
	saved []byte
}

// NewDoc starts a document from a tree. The tree is deep-copied, so the caller's
// map is not the document: a game that keeps handing out its own struct is how an
// editor reports success while the world ignores it.
func NewDoc(id, doc string, root map[string]any) *Doc {
	d := &Doc{ID: id, Doc: doc, Root: clone(root)}
	d.saved = canonical(d.Root)
	return d
}

// Clone returns a deep copy of the document's tree.
func (d *Doc) Clone() map[string]any { return clone(d.Root) }

// Dirty reports whether the tree differs from what was last loaded or saved.
func (d *Doc) Dirty() bool {
	return !bytes.Equal(canonical(d.Root), d.saved)
}

// JSON is the document as pretty JSON: what "show me this doc" returns.
func (d *Doc) JSON() string { return string(pretty(d.Root)) }

// Get reads one path.
func (d *Doc) Get(path string) (any, error) {
	steps, err := parse(path)
	if err != nil {
		return nil, err
	}
	return resolve(d.Root, steps)
}

// Set writes one path. The value must have the type of what is there.
func (d *Doc) Set(path string, v any) error {
	next := clone(d.Root)
	steps, err := parse(path)
	if err != nil {
		return err
	}
	if err := write(next, steps, v); err != nil {
		return err
	}
	return d.commit(next)
}

// Insert puts v into the array at path, before index. index == len means append.
func (d *Doc) Insert(path string, index int, v any) error {
	next := clone(d.Root)
	steps, err := parse(path)
	if err != nil {
		return err
	}
	cur, err := resolve(next, steps)
	if err != nil {
		return err
	}
	arr, ok := cur.([]any)
	if !ok {
		return fmt.Errorf("%s: is %s, an insert needs a list", d.ID+"."+path, kindOf(cur))
	}
	if index < 0 || index > len(arr) {
		return fmt.Errorf("%s: index %d is outside 0..%d", d.ID+"."+path, index, len(arr))
	}
	out := make([]any, 0, len(arr)+1)
	out = append(out, arr[:index]...)
	out = append(out, v)
	out = append(out, arr[index:]...)
	if err := write(next, steps, out); err != nil {
		return err
	}
	return d.commit(next)
}

// Delete removes the element or key at path. Deleting the last element of a list
// leaves an empty list rather than a missing one: a document's shape is part of
// its schema, and "zones" vanishing is worse than "no zones".
func (d *Doc) Delete(path string) error {
	steps, err := parse(path)
	if err != nil {
		return err
	}
	next := clone(d.Root)
	parent, key, idx, err := parentOf(next, steps)
	if err != nil {
		return err
	}
	switch {
	case key != "":
		m, ok := parent.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: parent of %q is %s, not an object", d.ID, key, kindOf(parent))
		}
		if _, ok := m[key]; !ok {
			return fmt.Errorf("%s: no field %q here; have %s", d.ID, key, keys(m))
		}
		delete(m, key)
	default:
		arr, ok := parent.([]any)
		if !ok {
			return fmt.Errorf("%s: %s is not a list", d.ID, path)
		}
		if idx < 0 || idx >= len(arr) {
			return fmt.Errorf("%s: index %d is outside 0..%d", d.ID, idx, len(arr)-1)
		}
		arr = append(arr[:idx:idx], arr[idx+1:]...)
		if err := write(next, steps[:len(steps)-1], arr); err != nil {
			return err
		}
	}
	return d.commit(next)
}

// Save writes the document to its file.
func (d *Doc) Save() error {
	if d.File == "" {
		return fmt.Errorf("%s is generated from code and has no file; edit it live or copy its JSON", d.ID)
	}
	b := append(pretty(d.Root), '\n')
	if err := os.WriteFile(d.File, b, 0o644); err != nil {
		return fmt.Errorf("%s: %w", d.ID, err)
	}
	d.saved = canonical(d.Root)
	return nil
}

// Revert replaces the tree with what is in the file now.
func (d *Doc) Revert() error {
	if d.File == "" {
		return fmt.Errorf("%s is generated from code and has no file to revert to", d.ID)
	}
	root, err := LoadFile(d.File)
	if err != nil {
		return fmt.Errorf("%s: %w", d.ID, err)
	}
	if err := d.commit(root); err != nil {
		return err
	}
	d.saved = canonical(d.Root)
	return nil
}

// commit validates a candidate tree and swaps it in.
//
// The order matters: validate the candidate, make it the document, then let the
// game rebuild. If Apply fails the previous tree goes back and Apply runs again,
// so a rejected edit leaves a world that still matches its document.
func (d *Doc) commit(next map[string]any) error {
	if d.Validate != nil {
		if err := d.Validate(next); err != nil {
			return err
		}
	}
	old := d.Root
	d.Root = next
	if d.Apply != nil {
		if err := d.Apply(); err != nil {
			d.Root = old
			_ = d.Apply()
			return fmt.Errorf("%s: applied nothing: %w", d.ID, err)
		}
	}
	return nil
}

// Info is the summary line a tool lists documents with.
type Info struct {
	ID       string `json:"id"`
	Doc      string `json:"doc"`
	File     string `json:"file,omitempty"`
	Dirty    bool   `json:"dirty"`
	Saveable bool   `json:"saveable"`
	// Nodes is how many leaf values the document has, so "is this the doc I want"
	// is answerable without dumping it.
	Nodes int `json:"nodes"`
}

// Info summarises the document.
func (d *Doc) Info() Info {
	return Info{
		ID: d.ID, Doc: d.Doc, File: d.File, Dirty: d.Dirty(),
		Saveable: d.File != "", Nodes: count(d.Root),
	}
}

// Set is the documents one world exposes.
type Set struct {
	docs  map[string]*Doc
	order []string
}

// NewSet returns an empty document set.
func NewSet() *Set { return &Set{docs: map[string]*Doc{}} }

// Add registers a document. Two documents with one name is a programming error in
// the game, and it is reported as one instead of the second silently winning.
func (s *Set) Add(d *Doc) error {
	if _, ok := s.docs[d.ID]; ok {
		return fmt.Errorf("edit: %s is already registered", d.ID)
	}
	s.docs[d.ID] = d
	s.order = append(s.order, d.ID)
	return nil
}

// IDs lists the documents in registration order, which is the order a harness
// prints them: stable output is what makes a diff of two runs readable.
func (s *Set) IDs() []string { return append([]string(nil), s.order...) }

// Infos summarises every document.
func (s *Set) Infos() []Info {
	out := make([]Info, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.docs[id].Info())
	}
	return out
}

// Doc looks one document up, naming what exists when it fails.
func (s *Set) Doc(id string) (*Doc, error) {
	if d, ok := s.docs[id]; ok {
		return d, nil
	}
	return nil, fmt.Errorf("no document %q; have %s", id, strings.Join(s.IDs(), ", "))
}

// Len is how many documents the world exposes.
func (s *Set) Len() int { return len(s.order) }

// LoadFile reads a JSON object from disk.
func LoadFile(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(b)
}

// Decode reads one JSON object. Trailing data is an error: a file with two
// objects in it is a mistake that would otherwise lose the second silently.
func Decode(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data after the document")
	}
	return root, nil
}

// --- paths -------------------------------------------------------------------

// step is one element of a path: a field name or a list index.
type step struct {
	key string
	idx int
}

// parse turns "zones[0].rect[2]" into its steps.
func parse(path string) ([]step, error) {
	if path == "" {
		return nil, errors.New("empty path")
	}
	var out []step
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, fmt.Errorf("bad path %q: empty segment", path)
		}
		name := part
		for {
			open := strings.IndexByte(name, '[')
			if open < 0 {
				if name != "" {
					out = append(out, step{key: name})
				}
				break
			}
			if open > 0 {
				out = append(out, step{key: name[:open]})
			}
			close := strings.IndexByte(name[open:], ']')
			if close < 0 {
				return nil, fmt.Errorf("bad path %q: unclosed [", path)
			}
			i, err := strconv.Atoi(name[open+1 : open+close])
			if err != nil {
				return nil, fmt.Errorf("bad path %q: %q is not an index", path, name[open+1:open+close])
			}
			out = append(out, step{idx: i})
			name = name[open+close+1:]
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("bad path %q", path)
	}
	return out, nil
}

// resolve walks to the value at steps.
func resolve(root any, steps []step) (any, error) {
	cur := root
	for i, s := range steps {
		switch v := cur.(type) {
		case map[string]any:
			if s.key == "" {
				return nil, fmt.Errorf("%s: need a field name, got an index", where(steps[:i]))
			}
			got, ok := v[s.key]
			if !ok {
				return nil, fmt.Errorf("no field %q in %s; have %s", s.key, where(steps[:i]), keys(v))
			}
			cur = got
		case []any:
			if s.key != "" {
				return nil, fmt.Errorf("%s: is a list, need an index", where(steps[:i]))
			}
			if s.idx < 0 || s.idx >= len(v) {
				return nil, fmt.Errorf("%s: index %d is outside 0..%d", where(steps[:i]), s.idx, len(v)-1)
			}
			cur = v[s.idx]
		default:
			return nil, fmt.Errorf("%s: is %s, cannot go deeper", where(steps[:i]), kindOf(cur))
		}
	}
	return cur, nil
}

// write sets the value at steps, checking the type against what is there.
func write(root map[string]any, steps []step, v any) error {
	if len(steps) == 1 && steps[0].key != "" {
		old, ok := root[steps[0].key]
		if !ok {
			return fmt.Errorf("no field %q at the top; have %s", steps[0].key, keys(root))
		}
		if err := sameType(old, v); err != nil {
			return err
		}
		root[steps[0].key] = v
		return nil
	}
	if len(steps) >= 1 && steps[0].key == "" {
		return fmt.Errorf("the document root is an object; %d is not a field", steps[0].idx)
	}
	cur, err := resolve(root, steps[:len(steps)-1])
	if err != nil {
		return err
	}
	last := steps[len(steps)-1]
	switch holder := cur.(type) {
	case map[string]any:
		if last.key == "" {
			return fmt.Errorf("%s: need a field name, got an index", where(steps[:len(steps)-1]))
		}
		old, ok := holder[last.key]
		if !ok {
			return fmt.Errorf("no field %q in %s; have %s", last.key, where(steps[:len(steps)-1]), keys(holder))
		}
		if err := sameType(old, v); err != nil {
			return err
		}
		holder[last.key] = v
		return nil
	case []any:
		if last.key != "" {
			return fmt.Errorf("%s: is a list, need an index", where(steps[:len(steps)-1]))
		}
		if last.idx < 0 || last.idx >= len(holder) {
			return fmt.Errorf("%s: index %d is outside 0..%d", where(steps[:len(steps)-1]), last.idx, len(holder)-1)
		}
		if err := sameType(holder[last.idx], v); err != nil {
			return err
		}
		holder[last.idx] = v
		return nil
	}
	return fmt.Errorf("%s: is %s, cannot write", where(steps[:len(steps)-1]), kindOf(cur))
}

// parentOf returns the container holding the last step.
func parentOf(root map[string]any, steps []step) (parent any, key string, idx int, err error) {
	if len(steps) == 0 {
		return nil, "", 0, errors.New("empty path")
	}
	last := steps[len(steps)-1]
	if len(steps) == 1 {
		return root, last.key, last.idx, nil
	}
	p, err := resolve(root, steps[:len(steps)-1])
	if err != nil {
		return nil, "", 0, err
	}
	return p, last.key, last.idx, nil
}

// sameType is the editor's central promise: a field keeps its type.
func sameType(old, v any) error {
	ok := false
	switch old.(type) {
	case float64:
		switch v.(type) {
		case float64:
			ok = true
		case int:
			ok = true
		}
	case string:
		_, ok = v.(string)
	case bool:
		_, ok = v.(bool)
	case map[string]any:
		_, ok = v.(map[string]any)
	case []any:
		_, ok = v.([]any)
	case nil:
		ok = true
	default:
		ok = true
	}
	if !ok {
		return fmt.Errorf("this holds %s, not %s", kindOf(old), kindOf(v))
	}
	return nil
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "nothing"
	case string:
		return "text"
	case bool:
		return "true/false"
	case float64, int:
		return "a number"
	case map[string]any:
		return "an object"
	case []any:
		return "a list"
	}
	return fmt.Sprintf("%T", v)
}

func keys(m map[string]any) string {
	if len(m) == 0 {
		return "no fields"
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// where names the position in the document a message is about.

func where(steps []step) string {
	if len(steps) == 0 {
		return "the document"
	}
	var b strings.Builder
	for _, s := range steps {
		if s.key != "" {
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s.key)
			continue
		}
		fmt.Fprintf(&b, "[%d]", s.idx)
	}
	return b.String()
}

// count is how many leaf values a tree holds.
func count(v any) int {
	switch t := v.(type) {
	case map[string]any:
		n := 0
		for _, e := range t {
			n += count(e)
		}
		return n
	case []any:
		n := 0
		for _, e := range t {
			n += count(e)
		}
		return n
	}
	return 1
}

// clone deep-copies through JSON, which is also the round trip a save takes.
func clone(root map[string]any) map[string]any {
	if root == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(root)
	if err != nil {
		return root
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return root
	}
	return out
}

func canonical(root map[string]any) []byte {
	b, err := json.Marshal(root)
	if err != nil {
		return nil
	}
	return b
}

func pretty(root map[string]any) []byte {
	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil
	}
	return b
}
