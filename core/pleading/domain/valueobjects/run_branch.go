package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
)

type RunBranch struct {
	value string
}

func NewRunBranch(value string) (RunBranch, error) {
	if strings.TrimSpace(value) == "" {
		return RunBranch{}, fmt.Errorf("%w: the branch of a run must not be empty", ErrInvalidPleading)
	}
	for _, character := range value {
		if !unicode.IsGraphic(character) {
			return RunBranch{}, fmt.Errorf("%w: the branch of a run %q has a character that is not printable", ErrInvalidPleading, value)
		}
	}
	return RunBranch{value: value}, nil
}

func (branch RunBranch) String() string { return branch.value }

func (branch RunBranch) IsZero() bool { return branch.value == "" }

func (branch RunBranch) Equal(other RunBranch) bool { return branch.value == other.value }
