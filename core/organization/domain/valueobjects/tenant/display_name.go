package tenant

import (
	"fmt"
	"strings"
)

type DisplayName struct {
	value string
}

func NewDisplayName(value string) (DisplayName, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return DisplayName{}, fmt.Errorf("%w: display name must not be empty", ErrInvalidTenant)
	}
	return DisplayName{value: trimmed}, nil
}

func (name DisplayName) String() string { return name.value }

func (name DisplayName) IsZero() bool { return name.value == "" }

func (name DisplayName) Equal(other DisplayName) bool { return name.value == other.value }
