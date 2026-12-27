package tenant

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
		return DisplayName{}, fmt.Errorf("%w: display name must not be empty", ErrInvalidTenant)
	}
	if !utf8.ValidString(trimmed) {
		return DisplayName{}, fmt.Errorf("%w: display name is not valid UTF-8", ErrInvalidTenant)
	}
	if utf8.RuneCountInString(trimmed) > MaxDisplayNameLength {
		return DisplayName{}, fmt.Errorf("%w: display name has more than %d characters", ErrInvalidTenant, MaxDisplayNameLength)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return DisplayName{}, fmt.Errorf("%w: display name %q has a control character", ErrInvalidTenant, trimmed)
		}
	}
	return DisplayName{value: trimmed}, nil
}

func (name DisplayName) String() string { return name.value }

func (name DisplayName) IsZero() bool { return name.value == "" }

func (name DisplayName) Equal(other DisplayName) bool { return name.value == other.value }
