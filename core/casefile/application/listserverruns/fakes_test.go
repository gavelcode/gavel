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
	runs          []listserverruns.RunView
	err           error
	project       string
	branch        string
	limit         int
	defaultBranch string
	defaultErr    error
	defaultAsked  []string
}

func (f *fakeFinder) ListRuns(_ context.Context, project, branch string, limit int) ([]listserverruns.RunView, error) {
	f.project = project
	f.branch = branch
	f.limit = limit
	return f.runs, f.err
}

func (f *fakeFinder) DefaultBranch(_ context.Context, project string) (string, error) {
	f.defaultAsked = append(f.defaultAsked, project)
	return f.defaultBranch, f.defaultErr
}
