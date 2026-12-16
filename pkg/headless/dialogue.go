package headless

// The conversation half of the protocol.
//
// A dialogue is not a widget and it is not a sprite: an agent that wants to walk
// a branched conversation needs "what is on screen", "press space" and "pick
// option 0", and it needs the answer to be the same thing a player's key does.
// So a world that has conversations implements this optional interface the way a
// world with widgets implements Interactive — one that does not pays nothing.

import "fmt"

// DialogueState is one node as the game is showing it.
//
// Text is what is *visible*, not the whole line: a typewriter that reports the
// full paragraph would make a test pass on a frame where the player sees two
// characters. Typing says whether more is coming, so "wait until Typing is false"
// is expressible without knowing the speed.
type DialogueState struct {
	Open    bool     `json:"open"`
	Script  string   `json:"script,omitempty"`
	Node    string   `json:"node,omitempty"`
	Speaker string   `json:"speaker,omitempty"`
	Text    string   `json:"text,omitempty"`
	Typing  bool     `json:"typing,omitempty"`
	Choices []string `json:"choices,omitempty"`
}

// Dialoguer is a world with conversations a tool can drive.
type Dialoguer interface {
	// Dialogue is the current node, or Open=false when nothing is running.
	Dialogue() DialogueState
	// DialogueTalk opens the nearest conversation, or the one named by target
	// (an actor name such as "owl"). An empty target means "whatever is in reach".
	DialogueTalk(target string) error
	// DialogueAdvance is the talk key: finish the typewriter, then move on.
	DialogueAdvance() error
	// DialogueChoose picks a choice by its index in DialogueState.Choices.
	DialogueChoose(i int) error
}

// dialogue returns the world's conversation hook, or an error naming why there is
// none.
func (s *Session) dialogue() (Dialoguer, error) {
	d, ok := As[Dialoguer](s.World)
	if !ok {
		return nil, fmt.Errorf("this world has no conversations (it does not implement headless.Dialoguer)")
	}
	return d, nil
}

// dialogueState is the reply half: run one frame first, so a typewriter has moved
// and the state describes the frame a screenshot would show.
func (s *Session) dialogueState() (*DialogueState, error) {
	d, err := s.dialogue()
	if err != nil {
		return nil, err
	}
	if _, err := s.World.Step(1); err != nil {
		return nil, err
	}
	st := d.Dialogue()
	return &st, nil
}
