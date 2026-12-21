package valueobjects

import (
	"fmt"
	"regexp"
)

var keyRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

const keyMaxLength = 64

type Key struct {
	value string
}

func NewKey(value string) (Key, error) {
	if len(value) < 1 || len(value) > keyMaxLength {
		return Key{}, fmt.Errorf("%w: key must be 1-%d characters", ErrInvalidProject, keyMaxLength)
	}
	if !keyRegex.MatchString(value) {
		return Key{}, fmt.Errorf("%w: key must be lowercase alphanumeric with hyphens", ErrInvalidProject)
	}
	return Key{value: value}, nil
}

func (key Key) String() string { return key.value }

func (key Key) IsZero() bool { return key.value == "" }

func (key Key) Equal(other Key) bool { return key.value == other.value }
