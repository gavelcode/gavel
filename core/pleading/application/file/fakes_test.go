package file_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeRuns struct {
	mu     sync.Mutex
	run    pleadingvo.JudgedRun
	judged bool
	err    error
	asked  []string
}

func (f *fakeRuns) JudgedRunOf(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, commit pleadingvo.Commit, branch pleadingvo.RunBranch) (pleadingvo.JudgedRun, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, commit.String()+"@"+branch.String())
	return f.run, f.judged, f.err
}

type fakeProjects struct {
	id    projectvo.ProjectID
	err   error
	asked string
}

func (f *fakeProjects) IDOf(_ context.Context, _ tenant.TenantID, key projectvo.Key) (projectvo.ProjectID, error) {
	f.asked = key.String()
	return f.id, f.err
}
