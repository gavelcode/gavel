package verdict

import "fmt"

type State struct {
	value string
}

var (
	StatePassed       = State{value: "passed"}
	StateFailed       = State{value: "failed"}
	StateNotEvaluated = State{value: "not_evaluated"}
	StateIncomplete   = State{value: "incomplete"}
)

var validStates = map[string]State{
	"passed":        StatePassed,
	"failed":        StateFailed,
	"not_evaluated": StateNotEvaluated,
	"incomplete":    StateIncomplete,
}

func NewState(text string) (State, error) {
	state, known := validStates[text]
	if !known {
		return State{}, fmt.Errorf("%w: invalid ruling state %q", ErrInvalidVerdict, text)
	}
	return state, nil
}

func (state State) ForCondition(met bool) State {
	switch {
	case state.Equal(StateNotEvaluated):
		return state
	case met:
		return StatePassed
	}
	return state
}

func (state State) String() string { return state.value }

func (state State) Equal(other State) bool { return state.value == other.value }
