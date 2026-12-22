package toolexecution

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Failure struct {
	tool       string
	reason     string
	degraded   bool
	provenance evidence.Provenance
}

func NewFailure(tool, reason string) (Failure, error) {
	return newFailure(tool, reason, false)
}

func NewDegradedFailure(tool, reason string) (Failure, error) {
	return newFailure(tool, reason, true)
}

func newFailure(tool, reason string, degraded bool) (Failure, error) {
	if strings.TrimSpace(tool) == "" {
		return Failure{}, fmt.Errorf("%w: tool must not be empty", ErrInvalidFailure)
	}
	if strings.TrimSpace(reason) == "" {
		return Failure{}, fmt.Errorf("%w: reason must not be empty", ErrInvalidFailure)
	}

	return Failure{
		tool:     tool,
		reason:   reason,
		degraded: degraded,
	}, nil
}

func (f Failure) Tool() string   { return f.tool }
func (f Failure) Reason() string { return f.reason }
func (f Failure) Degraded() bool { return f.degraded }

func (f Failure) Provenance() evidence.Provenance { return f.provenance }

func (f Failure) WithProvenance(provenance evidence.Provenance) Failure {
	f.provenance = provenance
	return f
}
