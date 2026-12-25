package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Name struct {
	value string
}

func NewName(value string) (Name, error) {
	if strings.TrimSpace(value) == "" {
		return Name{}, fmt.Errorf("%w: name must not be empty", ErrInvalidProject)
	}
	if !utf8.ValidString(value) {
		return Name{}, fmt.Errorf("%w: name is not valid UTF-8", ErrInvalidProject)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return Name{}, fmt.Errorf("%w: name %q has a control character", ErrInvalidProject, value)
		}
	}
	return Name{value: value}, nil
}

func (name Name) String() string { return name.value }

func (name Name) IsZero() bool { return name.value == "" }

func (name Name) Equal(other Name) bool { return name.value == other.value }
