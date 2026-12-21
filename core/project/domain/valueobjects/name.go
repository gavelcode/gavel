package valueobjects

import (
	"fmt"
	"strings"
)

type Name struct {
	value string
}

func NewName(value string) (Name, error) {
	if strings.TrimSpace(value) == "" {
		return Name{}, fmt.Errorf("%w: name must not be empty", ErrInvalidProject)
	}
	return Name{value: value}, nil
}

func (name Name) String() string { return name.value }

func (name Name) IsZero() bool { return name.value == "" }

func (name Name) Equal(other Name) bool { return name.value == other.value }
