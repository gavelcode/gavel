package openworkspace

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var ErrInvalidQuery = failure.New("invalid openworkspace query", failure.Validation)

type UnusableArchitectureError struct {
	reason string
}

func (e UnusableArchitectureError) Error() string {
	return fmt.Sprintf(".gavel/architecture.yml cannot be used: %s", e.reason)
}

func (e UnusableArchitectureError) Kind() failure.Kind { return failure.Validation }
