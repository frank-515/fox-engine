package headless

import (
	"fmt"

	"github.com/frank-515/fox-engine/pkg/inspect"
)

// Inspector is a world that exposes named, live state a tool can read, write and
// act on while the game runs.
//
// It exists because "look at the picture" and "press the keys" are not enough to
// drive a game: a screenshot shows the fox at a cliff but not its velocity, and
// no keystroke can set a flag a cutscene is waiting for. Everything a debugger
// would want to poke is declared once, with a name and a range, so an agent can
// discover it (`inspect`), read it (`get`), change it (`set`), run it (`call`)
// and take the change back (`undo`).
//
// The registry is built per call from closures over live fields, so it is never
// stale and never a copy.
type Inspector interface {
	Inspect() *inspect.Registry
}

// inspector resolves the registry through the unwrap chain, so a demo behind a
// host adapter still answers.
func (s *Session) inspector() (*inspect.Registry, error) {
	ins, ok := As[Inspector](s.World)
	if !ok {
		return nil, fmt.Errorf("%s has no inspector (no live state to read or write)", s.World.Name())
	}
	r := ins.Inspect()
	if r == nil {
		return nil, fmt.Errorf("%s returned an empty inspector", s.World.Name())
	}
	return r, nil
}

// inspectCmd serves the four verbs. It is one function because they share the
// registry lookup and the same failure style; splitting them would repeat it five
// times.
func (s *Session) inspectCmd(req Request, rep Reply) Reply {
	// A world initialises on its first step, and a registry's getters read the
	// live world: asking for the tree before anything has run used to read a nil
	// physics space and panic. One step is cheap and makes every verb work as the
	// first command of a session.
	if _, err := s.World.Step(0); err != nil {
		return s.fail(req, err)
	}
	r, err := s.inspector()
	if err != nil {
		return s.fail(req, err)
	}
	switch req.Cmd {
	case "inspect":
		rep.OK = true
		rep.Tree = r.Tree()
		rep.Paths = r.Paths()
		rep.UndoDepth = r.UndoDepth()

	case "get":
		v, err := r.Get(req.Key)
		if err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Field = v
		rep.Path = req.Key

	case "set":
		v, err := r.Set(req.Key, req.Value)
		if err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Field = v
		rep.Path = req.Key
		rep.UndoDepth = r.UndoDepth()

	case "call":
		v, err := r.Call(req.Key, req.Value, req.Arg)
		if err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Field = v
		rep.Path = req.Key
		rep.UndoDepth = r.UndoDepth()

	case "undo":
		path, ok, err := r.Undo()
		if err != nil {
			return s.fail(req, err)
		}
		rep.OK = true
		rep.Undone = path
		rep.UndoneOK = ok
		rep.UndoDepth = r.UndoDepth()

	default:
		return s.fail(req, fmt.Errorf("inspectCmd: unknown verb %q", req.Cmd))
	}
	return s.decorate(rep)
}
