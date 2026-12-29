package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNameLength = 200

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
	if utf8.RuneCountInString(value) > MaxNameLength {
		return Name{}, fmt.Errorf("%w: name has more than %d characters", ErrInvalidProject, MaxNameLength)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return Name{}, fmt.Errorf("%w: name %q has a control character", ErrInvalidProject, value)
		}
		if changesDirection(r) {
			return Name{}, fmt.Errorf("%w: name has the character U+%04X, which changes the direction of the text", ErrInvalidProject, r)
		}
	}
	return Name{value: value}, nil
}

func ReconstituteName(value string) (Name, error) {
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

func changesDirection(r rune) bool {
	return r >= '\u202A' && r <= '\u202E' || r >= '\u2066' && r <= '\u2069'
}

func (name Name) String() string { return name.value }

func (name Name) IsZero() bool { return name.value == "" }

func (name Name) Equal(other Name) bool { return name.value == other.value }
