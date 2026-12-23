package listserverruns_test

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
)

type fakeFinder struct {
	runs    []listserverruns.RunView
	err     error
	project string
	limit   int
}

func (f *fakeFinder) ListRuns(_ context.Context, project string, limit int) ([]listserverruns.RunView, error) {
	f.project = project
	f.limit = limit
	return f.runs, f.err
}
