package list_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakePleadingLister struct {
	mu         sync.Mutex
	items      []list.PleadingSummary
	total      int
	err        error
	calls      int
	inProjects []projectvo.ProjectID
	project    projectvo.ProjectID
}

func (f *fakePleadingLister) ListByProject(_ context.Context, _ tenant.TenantID, project projectvo.ProjectID, inProjects []projectvo.ProjectID, _, _ int) ([]list.PleadingSummary, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.inProjects = inProjects
	f.project = project
	if f.err != nil {
		return nil, 0, f.err
	}
	return f.items, f.total, nil
}

type fakeGavelspaces struct {
	ids   []projectvo.ProjectID
	err   error
	asked string
}

func (f *fakeGavelspaces) ProjectIDsOf(_ context.Context, _ tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error) {
	f.asked = gavelspace
	return f.ids, f.err
}

type fakeVerdicts struct {
	byRun map[list.ProjectCommit]list.GateResult
	err   error
	calls int
	asked []list.ProjectCommit
}

func (f *fakeVerdicts) VerdictsOf(_ context.Context, _ tenant.TenantID, runs []list.ProjectCommit) (map[list.ProjectCommit]list.GateResult, error) {
	f.calls++
	f.asked = runs
	return f.byRun, f.err
}

type fakeKeys struct {
	byProject map[string]string
	err       error
	calls     int
	asked     []string
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	f.calls++
	f.asked = f.asked[:0]
	for _, id := range projectIDs {
		f.asked = append(f.asked, id.String())
	}
	return f.byProject, f.err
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
