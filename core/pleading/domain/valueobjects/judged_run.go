package valueobjects

import (
	"fmt"
	"time"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type JudgedRun struct {
	commit    Commit
	branch    projectvo.Branch
	startedAt time.Time
}

func NewJudgedRun(commit Commit, branch projectvo.Branch, startedAt time.Time) (JudgedRun, error) {
	if commit.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs a commit", ErrInvalidPleading)
	}
	if branch.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs the branch it was recorded under", ErrInvalidPleading)
	}
	if startedAt.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs the time it started", ErrInvalidPleading)
	}
	return JudgedRun{commit: commit, branch: branch, startedAt: startedAt.UTC()}, nil
}

func (run JudgedRun) Commit() Commit           { return run.commit }
func (run JudgedRun) Branch() projectvo.Branch { return run.branch }
func (run JudgedRun) StartedAt() time.Time     { return run.startedAt }

func (run JudgedRun) StartedBefore(other JudgedRun) bool {
	return run.startedAt.Before(other.startedAt)
}

func (run JudgedRun) Equal(other JudgedRun) bool {
	return run.commit.Equal(other.commit) && run.branch.Equal(other.branch) && run.startedAt.Equal(other.startedAt)
}
