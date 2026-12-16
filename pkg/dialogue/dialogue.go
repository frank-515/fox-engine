// Package dialogue runs branching, typewritten conversations out of data.
//
// A conversation is a graph: each node is one screen (speaker, portrait, one
// paragraph, zero or more choices), and Next is where it goes. That is small
// enough to write by hand in JSON and to test without a window, which is the
// point — a dialogue system that needs an editor before it can be used is an
// editor, not a system.
//
// Three properties are what make it usable rather than merely present:
//
//   - The typewriter advances by runes, not bytes: half a Chinese character is a
//     hollow box, and a hollow box gets blamed on the font.
//   - "Which scenes were seen" is state; "which character" is not. A save file
//     remembers that the gate conversation happened, never that it stopped on
//     the 12th character.
//   - Choices are filtered by condition before they are numbered, so index 0 is
//     always the first choice the player can actually pick.
//
// Layering: this package imports pkg/script and nothing else from the module. The
// on-screen box lives in pkg/ui (DialogueBox) and knows nothing about this package.
package dialogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/frank-515/fox-engine/pkg/script"
)

// Choice is one option at a node.
type Choice struct {
	Text string       `json:"text"`
	Next string       `json:"next,omitempty"`
	When *script.Cond `json:"when,omitempty"`
}

// Node is one screen of a conversation.
type Node struct {
	ID       string          `json:"id"`
	Speaker  string          `json:"speaker,omitempty"`
	Portrait string          `json:"portrait,omitempty"`
	Text     string          `json:"text"`
	When     *script.Cond    `json:"when,omitempty"`
	Set      []script.Action `json:"set,omitempty"`
	Choices  []Choice        `json:"choices,omitempty"`
	Next     string          `json:"next,omitempty"`
}

// Script is one conversation.
type Script struct {
	ID    string `json:"id"`
	Start string `json:"start,omitempty"`
	Nodes []Node `json:"nodes"`
}

// Book is every script a game has loaded, by id.
type Book struct {
	scripts map[string]*Script
	nodes   map[string]map[string]*Node
	order   []string
}

// NewBook validates the scripts and returns the book.
//
// Validation is load-time on purpose: a dialogue pointing at a node that does
// not exist is a typo, and the player would otherwise reach it twenty minutes in.
func NewBook(scripts ...Script) (*Book, error) {
	b := &Book{scripts: map[string]*Script{}, nodes: map[string]map[string]*Node{}}
	var errs []error
	for _, sc := range scripts {
		if sc.ID == "" {
			errs = append(errs, fmt.Errorf("dialogue: a script has no id"))
			continue
		}
		if _, dup := b.scripts[sc.ID]; dup {
			errs = append(errs, fmt.Errorf("dialogue: duplicate script id %q", sc.ID))
			continue
		}
		if len(sc.Nodes) == 0 {
			errs = append(errs, fmt.Errorf("dialogue: script %q has no nodes", sc.ID))
			continue
		}
		cp := sc
		nodes := map[string]*Node{}
		for i := range cp.Nodes {
			n := &cp.Nodes[i]
			if n.ID == "" {
				errs = append(errs, fmt.Errorf("dialogue: script %q has a node with no id", sc.ID))
				continue
			}
			if _, dup := nodes[n.ID]; dup {
				errs = append(errs, fmt.Errorf("dialogue: script %q has duplicate node %q", sc.ID, n.ID))
				continue
			}
			if n.Text == "" {
				errs = append(errs, fmt.Errorf("dialogue: %s/%s has no text", sc.ID, n.ID))
			}
			nodes[n.ID] = n
		}
		start := cp.Start
		if start == "" {
			start = cp.Nodes[0].ID
			cp.Start = start
		}
		if _, ok := nodes[start]; !ok {
			errs = append(errs, fmt.Errorf("dialogue: script %q starts at %q, which it does not have", sc.ID, start))
		}
		for _, n := range cp.Nodes {
			if err := n.When.Validate(fmt.Sprintf("%s/%s.when", sc.ID, n.ID)); err != nil {
				errs = append(errs, err)
			}
			for j, a := range n.Set {
				if err := a.Validate(fmt.Sprintf("%s/%s.set[%d]", sc.ID, n.ID, j)); err != nil {
					errs = append(errs, err)
				}
			}
			if n.Next != "" && nodes[n.Next] == nil {
				errs = append(errs, fmt.Errorf("dialogue: %s/%s goes to %q, which it does not have", sc.ID, n.ID, n.Next))
			}
			for j, c := range n.Choices {
				if strings.TrimSpace(c.Text) == "" {
					errs = append(errs, fmt.Errorf("dialogue: %s/%s choice %d has no text", sc.ID, n.ID, j))
				}
				if c.Next != "" && nodes[c.Next] == nil {
					errs = append(errs, fmt.Errorf("dialogue: %s/%s choice %d goes to %q, which it does not have",
						sc.ID, n.ID, j, c.Next))
				}
			}
		}
		b.scripts[sc.ID] = &cp
		b.nodes[sc.ID] = nodes
		b.order = append(b.order, sc.ID)
	}
	if err := script.JoinErrors(errs); err != nil {
		return nil, err
	}
	sort.Strings(b.order)
	return b, nil
}

// IDs lists the scripts, sorted.
func (b *Book) IDs() []string { return append([]string(nil), b.order...) }

// Script looks a script up.
func (b *Book) Script(id string) (*Script, bool) {
	s, ok := b.scripts[id]
	return s, ok
}

// Size is the number of scripts.
func (b *Book) Size() int { return len(b.scripts) }

// LoadBook decodes {"scripts":[...]} and validates it.
func LoadBook(data []byte) (*Book, error) {
	var doc struct {
		Scripts []Script `json:"scripts"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("dialogue: json: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("dialogue: json has trailing data")
	}
	return NewBook(doc.Scripts...)
}

// SaveBook encodes a book's scripts, for a round-trip test or a tool.
func SaveBook(b *Book) ([]byte, error) {
	doc := struct {
		Scripts []Script `json:"scripts"`
	}{}
	for _, id := range b.order {
		doc.Scripts = append(doc.Scripts, *b.scripts[id])
	}
	return json.MarshalIndent(doc, "", "  ")
}

// --- runner -------------------------------------------------------------

// DefaultCPS is a comfortable reading speed for a 12px pixel font.
const DefaultCPS = 45

// Runner is one conversation in progress.
type Runner struct {
	book *Book
	env  *script.Env
	h    script.Handler

	script *Script
	node   *Node

	// revealed is the number of runes on screen. It is a float so a 60Hz and a
	// 30Hz tick land on the same rune boundary, and it is the only clock in the
	// typewriter.
	revealed float64
	cps      float64

	done bool
	seen map[string]bool
}

// NewRunner returns a runner over a book. env may be nil (an empty one is made);
// handler may be nil for scripts whose nodes only set flags.
func NewRunner(book *Book, env *script.Env, h script.Handler) *Runner {
	if env == nil {
		env = script.NewEnv()
	}
	return &Runner{book: book, env: env, h: h, cps: DefaultCPS, seen: map[string]bool{}}
}

// SetCPS changes the typewriter speed; 0 or less restores the default.
func (r *Runner) SetCPS(cps float64) {
	if cps <= 0 {
		cps = DefaultCPS
	}
	r.cps = cps
}

// Start opens a script at its start node.
func (r *Runner) Start(scriptID string) error {
	sc, ok := r.book.Script(scriptID)
	if !ok {
		return fmt.Errorf("dialogue: no script %q", scriptID)
	}
	r.script, r.done = sc, false
	return r.enter(sc.Start)
}

// enter moves to a node and runs its Set actions and its "seen" mark.
func (r *Runner) enter(id string) error {
	if r.script == nil {
		return fmt.Errorf("dialogue: no script running")
	}
	n, ok := r.book.nodes[r.script.ID][id]
	if !ok {
		return fmt.Errorf("dialogue: %s has no node %q", r.script.ID, id)
	}
	// A node whose condition fails is skipped along Next, so a branch that only
	// applies to a player who has the key does not have to be duplicated.
	if ok, err := n.When.Eval(r.env); err != nil {
		return err
	} else if !ok {
		if n.Next == "" {
			r.done = true
			return nil
		}
		return r.enter(n.Next)
	}
	if err := script.ApplyAll(r.env, n.Set, r.h); err != nil {
		return fmt.Errorf("dialogue: %s/%s: %w", r.script.ID, n.ID, err)
	}
	r.node = n
	r.revealed = 0
	r.seen[r.script.ID] = true
	return nil
}

// Open reports whether a conversation is on screen.
func (r *Runner) Open() bool { return r.node != nil && !r.done }

// Done reports that the conversation reached its end.
func (r *Runner) Done() bool { return r.done }

// Script is the running script's id.
func (r *Runner) Script() string {
	if r.script == nil {
		return ""
	}
	return r.script.ID
}

// Node is the current node, or nil.
func (r *Runner) Node() *Node { return r.node }

// NodeID is the current node's id.
func (r *Runner) NodeID() string {
	if r.node == nil {
		return ""
	}
	return r.node.ID
}

// Speaker is the current speaker.
func (r *Runner) Speaker() string {
	if r.node == nil {
		return ""
	}
	return r.node.Speaker
}

// Portrait is the current portrait key.
func (r *Runner) Portrait() string {
	if r.node == nil {
		return ""
	}
	return r.node.Portrait
}

// FullText is the node's text with {vars} substituted, before the typewriter.
func (r *Runner) FullText() string {
	if r.node == nil {
		return ""
	}
	return substitute(r.node.Text, r.env)
}

// Text is the visible part of the text.
func (r *Runner) Text() string {
	full := []rune(r.FullText())
	n := int(r.revealed)
	if n > len(full) {
		n = len(full)
	}
	if n < 0 {
		n = 0
	}
	return string(full[:n])
}

// Typing reports that the typewriter is still mid-node.
func (r *Runner) Typing() bool {
	return r.node != nil && int(r.revealed) < len([]rune(r.FullText()))
}

// Reveal advances the typewriter by dt seconds.
func (r *Runner) Reveal(dt float64) {
	if r.node == nil || dt <= 0 {
		return
	}
	r.revealed += dt * r.cps
	if max := float64(len([]rune(r.FullText()))); r.revealed > max {
		r.revealed = max
	}
}

// Skip shows the whole node at once.
func (r *Runner) Skip() { r.revealed = float64(len([]rune(r.FullText()))) }

// Choices returns the choices the player may pick right now, in declared order.
// Conditions are applied here, so an index from this list is stable and 0 is
// always pickable.
func (r *Runner) Choices() []Choice {
	if r.node == nil {
		return nil
	}
	out := make([]Choice, 0, len(r.node.Choices))
	for _, c := range r.node.Choices {
		if c.When.True(r.env) {
			out = append(out, c)
		}
	}
	return out
}

// AtChoice reports whether the node is waiting on a choice.
func (r *Runner) AtChoice() bool { return r.node != nil && len(r.Choices()) > 0 }

// Advance is "the player pressed the talk key": it finishes the typewriter, then
// moves along Next, then closes.
func (r *Runner) Advance() error {
	if r.node == nil || r.done {
		return nil
	}
	if r.Typing() {
		r.Skip()
		return nil
	}
	if r.AtChoice() {
		return fmt.Errorf("dialogue: %s/%s is waiting on a choice", r.script.ID, r.node.ID)
	}
	if r.node.Next == "" {
		r.Close()
		return nil
	}
	return r.enter(r.node.Next)
}

// Choose picks a choice by its index in Choices().
func (r *Runner) Choose(i int) error {
	if r.node == nil || r.done {
		return fmt.Errorf("dialogue: no conversation is open")
	}
	// Choosing is not advancing: pressing "去找" means "去找", even while the
	// question is still typing out. The alternative — finishing the line first —
	// makes a choice index mean two different things depending on a frame timer,
	// which is exactly the kind of ambiguity a tool cannot debug.
	cs := r.Choices()
	if len(cs) == 0 {
		return fmt.Errorf("dialogue: %s/%s has no choices", r.script.ID, r.node.ID)
	}
	if i < 0 || i >= len(cs) {
		return fmt.Errorf("dialogue: choice %d out of range (0..%d)", i, len(cs)-1)
	}
	if cs[i].Next == "" {
		r.Close()
		return nil
	}
	return r.enter(cs[i].Next)
}

// Close ends the conversation.
func (r *Runner) Close() {
	r.node = nil
	r.done = true
}

// Seen lists the scripts that have been opened, sorted: the part that goes in a
// save file.
func (r *Runner) Seen() []string {
	out := make([]string, 0, len(r.seen))
	for id := range r.seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// MarkSeen seeds the seen list from a save file, so a replay does not consider
// every conversation new.
func (r *Runner) MarkSeen(ids []string) {
	for _, id := range ids {
		r.seen[id] = true
	}
}

// substitute replaces {name} with a text variable, then {var} with a number.
// An unknown placeholder is left alone on purpose: a visible "{player}" is a
// bug report, an empty string is a mystery.
func substitute(text string, env *script.Env) string {
	if !strings.ContainsRune(text, '{') {
		return text
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(text, '{')
		if i < 0 {
			b.WriteString(text)
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 {
			b.WriteString(text)
			break
		}
		j += i
		key := text[i+1 : j]
		b.WriteString(text[:i])
		if v := env.Text(key); v != "" {
			b.WriteString(v)
		} else if num := env.Var(key); num != 0 {
			fmt.Fprintf(&b, "%g", num)
		} else if env.Flag(key) {
			b.WriteString("yes")
		} else {
			b.WriteString(text[i : j+1])
		}
		text = text[j+1:]
	}
	return b.String()
}
