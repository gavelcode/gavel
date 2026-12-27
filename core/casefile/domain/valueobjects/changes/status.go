package changes

import (
	"fmt"
	"strings"
)

type Status struct {
	value string
}

var (
	StatusNew         = Status{value: "new"}
	StatusExisting    = Status{value: "existing"}
	StatusNotCompared = Status{value: "not_compared"}
)

var statuses = []Status{StatusNew, StatusExisting, StatusNotCompared}

func NewStatus(text string) (Status, error) {
	for _, status := range statuses {
		if status.value == text {
			return status, nil
		}
	}
	accepted := make([]string, 0, len(statuses))
	for _, status := range statuses {
		accepted = append(accepted, status.value)
	}
	return Status{}, fmt.Errorf("%w: %q is not one of %s", ErrInvalidStatus, text, strings.Join(accepted, ", "))
}

func (status Status) String() string { return status.value }

func (status Status) IsZero() bool { return status.value == "" }

func (status Status) Equal(other Status) bool { return status.value == other.value }
