package valueobjects

import (
	"fmt"
	"time"
)

type JudgedRun struct {
	commit       Commit
	branch       RunBranch
	commitSeenAt time.Time
	startedAt    time.Time
}

func NewJudgedRun(commit Commit, branch RunBranch, commitSeenAt, startedAt time.Time) (JudgedRun, error) {
	if commit.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs a commit", ErrInvalidPleading)
	}
	if branch.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs the branch it was recorded under", ErrInvalidPleading)
	}
	if commitSeenAt.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs the time its commit was first seen", ErrInvalidPleading)
	}
	if startedAt.IsZero() {
		return JudgedRun{}, fmt.Errorf("%w: a judged run needs the time it started", ErrInvalidPleading)
	}
	return JudgedRun{commit: commit, branch: branch, commitSeenAt: commitSeenAt.UTC(), startedAt: startedAt.UTC()}, nil
}

func (run JudgedRun) Commit() Commit          { return run.commit }
func (run JudgedRun) Branch() RunBranch       { return run.branch }
func (run JudgedRun) CommitSeenAt() time.Time { return run.commitSeenAt }
func (run JudgedRun) StartedAt() time.Time    { return run.startedAt }

func (run JudgedRun) OlderThan(other JudgedRun) bool {
	if !run.commitSeenAt.Equal(other.commitSeenAt) {
		return run.commitSeenAt.Before(other.commitSeenAt)
	}
	if !run.startedAt.Equal(other.startedAt) {
		return run.startedAt.Before(other.startedAt)
	}
	if run.commit.String() != other.commit.String() {
		return run.commit.String() < other.commit.String()
	}
	return run.branch.String() < other.branch.String()
}

func (run JudgedRun) Equal(other JudgedRun) bool {
	return run.commit.Equal(other.commit) && run.branch.Equal(other.branch) &&
		run.commitSeenAt.Equal(other.commitSeenAt) && run.startedAt.Equal(other.startedAt)
}
