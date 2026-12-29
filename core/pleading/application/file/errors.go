package file

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	ErrInvalidCommand = failure.New("invalid file pleading command", failure.Validation)
	ErrNoJudgedRun    = failure.New("no judged run", failure.Conflict)
	ErrUnknownProject = failure.New("project not found", failure.NotFound)
)

func noJudgedRun(commit, branch string) error {
	return fmt.Errorf("%w of commit %s on branch %s: run `gavel judge` for that commit on that branch and send it to the server first (a run made with --absolute does not count)", ErrNoJudgedRun, commit, branch)
}

type branchRefusedError struct {
	field string
	cause error
}

func refusedBranch(field string, cause error) error {
	return &branchRefusedError{field: field, cause: cause}
}

func (e *branchRefusedError) Error() string {
	return e.field + ": " + strings.TrimPrefix(e.cause.Error(), projectvo.ErrInvalidProject.Error()+": ")
}

func (e *branchRefusedError) Unwrap() error { return e.cause }
