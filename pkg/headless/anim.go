package headless

// The animation command: read and drive a game's state machine without a window.
//
// Why this is a verb and not part of "state": an FSM is the one subsystem where
// "what is the game doing" and "what made it do that" are different questions. A
// state snapshot says the fox is running; this says it entered run from idle two
// frames ago because speed crossed 40, which is the question a harness (or a
// person staring at F3) actually has.
//
// The write half is deliberately narrow — one parameter by name — because that is
// the whole surface a tool needs to reproduce a bug: set jump, step, look at the
// frame. Anything more would be a second script language.

import (
	"fmt"

	"github.com/frank-515/fox-engine/pkg/anim"
)

// Animator is a world whose animation is a state machine.
//
// Optional, by the same rule as Overlay: a demo with one looping clip should not
// have to invent an FSM to satisfy the host. A world that does not implement it
// answers the anim command with a plain error, which reads as "this game has no
// machine" instead of "the protocol failed".
type Animator interface {
	// Anim is the machine's current state, its parameters, its arrows and the
	// sprites it is contributing this frame.
	Anim() *anim.Snapshot
	// AnimSetParam writes one parameter by name: a number for a float, true/false
	// for a bool, fire/clear for a trigger.
	AnimSetParam(name, value string) error
}

// handleAnim serves {"cmd":"anim"} (read) and {"cmd":"anim","key":"speed","value":"40"} (write, then read).
func (s *Session) handleAnim(req Request, rep *Reply) (Reply, bool) {
	an, ok := As[Animator](s.World)
	if !ok {
		return s.fail(req, fmt.Errorf("%s has no animation state machine", s.World.Name())), false
	}
	if req.Key != "" {
		if err := an.AnimSetParam(req.Key, req.Value); err != nil {
			return s.fail(req, err), false
		}
	}
	rep.OK = true
	rep.Anim = an.Anim()
	return *rep, false
}
