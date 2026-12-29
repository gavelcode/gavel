package user

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxDisplayNameLength = 100

type DisplayName struct {
	value string
}

func NewDisplayName(value string) (DisplayName, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return DisplayName{}, fmt.Errorf("%w: display name must not be empty", ErrInvalidUser)
	}
	if !utf8.ValidString(trimmed) {
		return DisplayName{}, fmt.Errorf("%w: display name is not valid UTF-8", ErrInvalidUser)
	}
	if utf8.RuneCountInString(trimmed) > MaxDisplayNameLength {
		return DisplayName{}, fmt.Errorf("%w: display name has more than %d characters", ErrInvalidUser, MaxDisplayNameLength)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return DisplayName{}, fmt.Errorf("%w: display name %q has a control character", ErrInvalidUser, trimmed)
		}
		if changesDirection(r) {
			return DisplayName{}, fmt.Errorf("%w: display name has the character U+%04X, which changes the direction of the text", ErrInvalidUser, r)
		}
	}
	return DisplayName{value: trimmed}, nil
}

func ReconstituteDisplayName(stored string) (DisplayName, error) {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" {
		return DisplayName{}, fmt.Errorf("%w: display name must not be empty", ErrInvalidUser)
	}
	if !utf8.ValidString(trimmed) {
		return DisplayName{}, fmt.Errorf("%w: display name is not valid UTF-8", ErrInvalidUser)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return DisplayName{}, fmt.Errorf("%w: display name %q has a control character", ErrInvalidUser, trimmed)
		}
	}
	return DisplayName{value: trimmed}, nil
}

func changesDirection(r rune) bool {
	return r >= '\u202A' && r <= '\u202E' || r >= '\u2066' && r <= '\u2069'
}

func (name DisplayName) String() string { return name.value }

func (name DisplayName) IsZero() bool { return name.value == "" }

func (name DisplayName) Equal(other DisplayName) bool { return name.value == other.value }
