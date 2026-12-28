package file

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand = failure.New("invalid file pleading command", failure.Validation)
	ErrNoJudgedRun    = failure.New("no judged run", failure.Conflict)
	ErrUnknownProject = failure.New("project not found", failure.NotFound)
)

func noJudgedRun(commit, branch string) error {
	return fmt.Errorf("%w of commit %s on branch %s: run `gavel judge` for that commit on that branch and send it to the server first (a run made with --absolute does not count)", ErrNoJudgedRun, commit, branch)
}
