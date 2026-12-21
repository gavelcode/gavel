package evidence

import (
	"fmt"
	"strings"
)

type Source struct {
	value string
}

func NewSource(value string) (Source, error) {
	if strings.TrimSpace(value) == "" {
		return Source{}, fmt.Errorf("%w: source must not be empty", ErrInvalidEvidence)
	}
	return Source{value: value}, nil
}

func (source Source) String() string { return source.value }

func (source Source) Equal(other Source) bool { return source.value == other.value }
