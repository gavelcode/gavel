package file

import (
	"fmt"

	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var ErrInvalidCommand = failure.New("invalid file pleading command", failure.Validation)

type noJudgedRunError struct {
	commit string
	branch string
}

func (e noJudgedRunError) Error() string {
	return fmt.Sprintf("no judged run of commit %s on branch %s: run `gavel judge` for that commit on that branch and send it to the server first (a run that is only a baseline does not count)", e.commit, e.branch)
}

func (e noJudgedRunError) Kind() failure.Kind { return failure.Conflict }

type refusal struct{ cause error }

func (r refusal) Error() string { return r.cause.Error() }
func (r refusal) Unwrap() error { return r.cause }

func refused(err error) error { return refusal{cause: err} }
