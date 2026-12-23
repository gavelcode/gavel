package valueobjects

import (
	"fmt"
	"regexp"
	"strings"
)

var notInBranchNameRegex = regexp.MustCompile(`[\x00-\x20\x7f~^:?*\[\\]|\.\.|@\{|//|/\.|\.lock(/|$)|[/.]$|^[-/.]`)

type Branch struct {
	value string
}

func NewBranch(value string) (Branch, error) {
	if strings.TrimSpace(value) == "" {
		return Branch{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidProject)
	}
	if value == "HEAD" || value == "@" || notInBranchNameRegex.MatchString(value) {
		return Branch{}, fmt.Errorf("%w: %q is not a valid branch name", ErrInvalidProject, value)
	}
	return Branch{value: value}, nil
}

func (branch Branch) String() string { return branch.value }

func (branch Branch) IsZero() bool { return branch.value == "" }

func (branch Branch) Equal(other Branch) bool { return branch.value == other.value }
