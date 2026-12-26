package apitoken

import (
	"fmt"
	"strings"
)

type Name struct {
	value string
}

func NewName(value string) (Name, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Name{}, fmt.Errorf("%w: name must not be empty", ErrInvalid)
	}
	return Name{value: trimmed}, nil
}

func (name Name) String() string { return name.value }

func (name Name) IsZero() bool { return name.value == "" }

func (name Name) Equal(other Name) bool { return name.value == other.value }
