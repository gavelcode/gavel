package reportchecks

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand  = failure.New("invalid reportchecks command", failure.Validation)
	ErrNothingToReport = failure.New("nothing to report", failure.NotFound)
	ErrNoCommit        = failure.New("no commit SHA to attach the check run to", failure.Validation)
)

type NoVerdictForProjectError struct{ Project string }

func (e NoVerdictForProjectError) Error() string {
	return fmt.Sprintf("no cached verdict for project %q", e.Project)
}

func (NoVerdictForProjectError) Kind() failure.Kind { return failure.NotFound }

type UnfinishedRunError struct{ Runs []storedverdicts.Unfinished }

func (e UnfinishedRunError) Error() string {
	described := make([]string, 0, len(e.Runs))
	for _, run := range e.Runs {
		described = append(described, describeRun(run))
	}
	return "a gavel judge did not finish (" + strings.Join(described, "; ") + "), so what is stored may not be what was judged: run `gavel judge` again"
}

func (UnfinishedRunError) Kind() failure.Kind { return failure.Conflict }

type UncommittedChangesError struct {
	Projects []string
	Files    []string
}

func (e UncommittedChangesError) Error() string {
	what := "the verdict of project " + e.Projects[0] + " was"
	if len(e.Projects) > 1 {
		what = "the verdicts of projects " + strings.Join(e.Projects, ", ") + " were"
	}
	return what + " judged with changes that are not committed (" + storedverdicts.NamedFiles(e.Files) + "), so nothing is published on the commit: commit them and run `gavel judge` again"
}

func (UncommittedChangesError) Kind() failure.Kind { return failure.Conflict }

func describeRun(run storedverdicts.Unfinished) string {
	what := "project " + run.Project
	if run.NotKnown() {
		what = "a run that could not tell which projects it was asked to judge"
	}
	if run.StartedAt.IsZero() {
		return what
	}
	return what + ", started " + run.StartedAt.Format("2006-01-02 15:04:05 MST")
}

func Blocking(runs []storedverdicts.Unfinished, project string) []storedverdicts.Unfinished {
	var blocking []storedverdicts.Unfinished
	for _, run := range runs {
		switch {
		case project == "", run.Project == project, run.NotKnown() && run.Full:
			blocking = append(blocking, run)
		}
	}
	return blocking
}
