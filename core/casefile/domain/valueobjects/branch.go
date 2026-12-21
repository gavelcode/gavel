package valueobjects

import (
	"fmt"
	"strings"
)

type Branch struct {
	value string
}

func NewBranch(value string) (Branch, error) {
	if strings.TrimSpace(value) == "" {
		return Branch{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCaseFile)
	}
	return Branch{value: value}, nil
}

func (branch Branch) String() string { return branch.value }

func (branch Branch) IsZero() bool { return branch.value == "" }

func (branch Branch) Equal(other Branch) bool { return branch.value == other.value }
