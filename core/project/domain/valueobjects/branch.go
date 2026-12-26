package valueobjects

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var notInBranchNameRegex = regexp.MustCompile(`[\x00-\x20\x7f~^:?*\[\\]|\.\.|@\{|//|/\.|\.lock(/|$)|[/.]$|^[-/.]`)

type Branch struct {
	value string
}

func NewBranch(value string) (Branch, error) {
	if strings.TrimSpace(value) == "" {
		return Branch{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidProject)
	}
	for _, character := range value {
		if !unicode.IsGraphic(character) {
			return Branch{}, fmt.Errorf("%w: branch %q has the character U+%04X, which is not printable", ErrInvalidProject, value, character)
		}
	}
	if value == "HEAD" || value == "@" || notInBranchNameRegex.MatchString(value) {
		return Branch{}, fmt.Errorf("%w: %q is not a valid branch name", ErrInvalidProject, value)
	}
	return Branch{value: value}, nil
}

func (branch Branch) String() string { return branch.value }

func (branch Branch) IsZero() bool { return branch.value == "" }

func (branch Branch) Equal(other Branch) bool { return branch.value == other.value }
