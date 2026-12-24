package listserverruns_test

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
)

type fakeKeys struct {
	keys  map[string]string
	err   error
	asked []string
}

func (f *fakeKeys) KeyOf(_ context.Context, name string) (string, bool, error) {
	f.asked = append(f.asked, name)
	if f.err != nil {
		return "", false, f.err
	}
	key, ok := f.keys[name]
	return key, ok, nil
}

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
