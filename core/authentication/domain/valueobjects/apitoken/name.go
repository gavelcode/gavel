package apitoken

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNameLength = 100

type Name struct {
	value string
}

func NewName(value string) (Name, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Name{}, fmt.Errorf("%w: name must not be empty", ErrInvalid)
	}
	if !utf8.ValidString(trimmed) {
		return Name{}, fmt.Errorf("%w: name is not valid UTF-8", ErrInvalid)
	}
	if utf8.RuneCountInString(trimmed) > MaxNameLength {
		return Name{}, fmt.Errorf("%w: name has more than %d characters", ErrInvalid, MaxNameLength)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return Name{}, fmt.Errorf("%w: name %q has a control character", ErrInvalid, trimmed)
		}
	}
	return Name{value: trimmed}, nil
}

func (name Name) String() string { return name.value }

func (name Name) IsZero() bool { return name.value == "" }

func (name Name) Equal(other Name) bool { return name.value == other.value }
