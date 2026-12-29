package collectevidence

import (
	"context"
	"errors"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var ErrInvalidCommand = failure.New("invalid collectevidence command", failure.Validation)

type InterruptedError struct {
	Doing string
	Cause error
	ended error
}

func (e InterruptedError) Error() string {
	if errors.Is(e.ended, context.DeadlineExceeded) {
		return "the time allowed for the run (--timeout) ran out while " + e.Doing
	}
	return "the run was interrupted while " + e.Doing
}

func (e InterruptedError) Unwrap() error { return e.Cause }

func (e InterruptedError) OfTheWorkspace() bool { return true }

func interruptedBy(ctx context.Context, doing string, cause error) error {
	if ctx.Err() == nil {
		return nil
	}
	return InterruptedError{Doing: doing, Cause: cause, ended: ctx.Err()}
}
