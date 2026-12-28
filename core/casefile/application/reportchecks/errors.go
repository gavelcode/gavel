package reportchecks

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand  = failure.New("invalid reportchecks command", failure.Validation)
	ErrNothingToReport = failure.New("nothing to report: run `gavel judge` first", failure.NotFound)
	ErrNoCommit        = failure.New("no commit SHA to attach the check run to: pass --commit, or run `gavel judge` where it can detect the commit", failure.Validation)
)

type NoVerdictForProjectError struct{ Project string }

func (e NoVerdictForProjectError) Error() string {
	return fmt.Sprintf("no cached verdict for project %q", e.Project)
}

func (NoVerdictForProjectError) Kind() failure.Kind { return failure.NotFound }
