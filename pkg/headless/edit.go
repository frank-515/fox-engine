package headless

import (
	"encoding/json"
	"fmt"

	"github.com/frank-515/fox-engine/pkg/edit"
)

// Editor is a world that exposes its content documents for reading and writing
// while it runs: the zones, the dialogue, the props — the things a level editor
// would drag, addressed by path instead of by mouse.
//
// It is the second half of the answer to "there is no visual editor". The
// inspector (Inspector) covers live state — a position, a velocity, a flag. This
// covers the *document* behind that state: change a zone's width and the world
// rebuilds; save and the file on disk changes; revert and the file wins.
type Editor interface {
	Edits() *edit.Set
}

func (s *Session) editor() (*edit.Set, error) {
	e, ok := As[Editor](s.World)
	if !ok {
		return nil, fmt.Errorf("%s has no documents (nothing here is editable)", s.World.Name())
	}
	set := e.Edits()
	if set == nil {
		return nil, fmt.Errorf("%s returned no document set", s.World.Name())
	}
	return set, nil
}

// editCmd serves the whole family:
//
//	{"cmd":"edit","arg":"list"}
//	{"cmd":"edit","arg":"get","key":"platformer/zones","path":"zones[0].rect"}
//	{"cmd":"edit","arg":"set","key":"…zones","path":"zones[0].id","value":"\"x\""}
//	{"cmd":"edit","arg":"insert","key":"…","path":"zones","index":2,"value":"{…}"}
//	{"cmd":"edit","arg":"delete","key":"…","path":"zones[1]"}
//	{"cmd":"edit","arg":"save","key":"…"}
//	{"cmd":"edit","arg":"revert","key":"…"}
//	{"cmd":"edit","arg":"json","key":"…"}
//
// Value is JSON text, not a string: "140" sets a number, "\"140\"" sets text, and
// the document's existing type decides which is legal. Parsing here instead of
// in the tool means every caller — MCP, a shell pipe, a test — gets the same rule.
func (s *Session) editCmd(req Request, rep Reply) Reply {
	// Same reason as inspectCmd: a document's Apply reads the live world, and the
	// world initialises on its first step.
	if _, err := s.World.Step(0); err != nil {
		return s.fail(req, err)
	}
	set, err := s.editor()
	if err != nil {
		return s.fail(req, err)
	}
	rep.Docs = set.Infos()
	switch req.Arg {
	case "list", "":
		rep.OK = true
		return rep
	}

	d, err := set.Doc(req.Key)
	if err != nil {
		return s.fail(req, err)
	}
	info := d.Info()
	rep.Doc = &info

	switch req.Arg {
	case "get":
		v, err := d.Get(req.Path)
		if err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Field = v
		rep.Path = req.Path

	case "set":
		v, err := parseValue(req.Value)
		if err != nil {
			return s.fail(req, err)
		}
		if err := d.Set(req.Path, v); err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Field = v
		rep.Path = req.Path
		info := d.Info()
		rep.Doc = &info
		rep.Docs = set.Infos()

	case "insert":
		v, err := parseValue(req.Value)
		if err != nil {
			return s.fail(req, err)
		}
		if err := d.Insert(req.Path, req.Index, v); err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Path = req.Path
		info := d.Info()
		rep.Doc = &info
		rep.Docs = set.Infos()

	case "delete":
		if err := d.Delete(req.Path); err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Path = req.Path
		info := d.Info()
		rep.Doc = &info
		rep.Docs = set.Infos()

	case "save":
		if err := d.Save(); err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		info := d.Info()
		rep.Doc = &info
		rep.Docs = set.Infos()

	case "revert":
		if err := d.Revert(); err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		info := d.Info()
		rep.Doc = &info
		rep.Docs = set.Infos()

	case "json":
		rep.OK = true
		rep.Text = d.JSON()

	default:
		return s.fail(req, fmt.Errorf("edit: unknown verb %q (list get set insert delete save revert json)", req.Arg))
	}
	return rep
}

// parseValue reads the JSON text a tool sent. An empty string is an error rather
// than null: "set this to nothing" and "I forgot to send a value" must not look
// the same.
func parseValue(s string) (any, error) {
	if s == "" {
		return nil, fmt.Errorf("edit: no value (send JSON, e.g. 140 or \"text\")")
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil, fmt.Errorf("edit: value is not JSON: %w", err)
	}
	return v, nil
}
