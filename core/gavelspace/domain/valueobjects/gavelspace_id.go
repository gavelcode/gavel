package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxGavelspaceNameLength = 100

type GavelspaceID struct {
	value string
}

func NewGavelspaceID(value string) (GavelspaceID, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return GavelspaceID{}, fmt.Errorf("%w: gavelspace name must not be empty", ErrInvalidGavelspace)
	}
	if !utf8.ValidString(trimmed) {
		return GavelspaceID{}, fmt.Errorf("%w: gavelspace name is not valid UTF-8", ErrInvalidGavelspace)
	}
	if utf8.RuneCountInString(trimmed) > MaxGavelspaceNameLength {
		return GavelspaceID{}, fmt.Errorf("%w: gavelspace name has more than %d characters", ErrInvalidGavelspace, MaxGavelspaceNameLength)
	}
	for _, character := range trimmed {
		if unicode.IsControl(character) {
			return GavelspaceID{}, fmt.Errorf("%w: gavelspace name %q has a control character", ErrInvalidGavelspace, trimmed)
		}
	}
	if trimmed == "." || trimmed == ".." {
		return GavelspaceID{}, fmt.Errorf("%w: gavelspace name must not be %q", ErrInvalidGavelspace, trimmed)
	}
	return GavelspaceID{value: trimmed}, nil
}

func (n GavelspaceID) String() string {
	return n.value
}

func (n GavelspaceID) Equal(other GavelspaceID) bool {
	return n.value == other.value
}

func (n GavelspaceID) IsZero() bool {
	return n.value == ""
}
