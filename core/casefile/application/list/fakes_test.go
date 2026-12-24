package list_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeCaseFileLister struct {
	mu         sync.Mutex
	items      []list.CaseFileSummary
	total      int
	err        error
	calls      int
	projectID  projectvo.ProjectID
	inProjects []projectvo.ProjectID
}

func (f *fakeCaseFileLister) ListByProject(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID, inProjects []projectvo.ProjectID, _, _ int) ([]list.CaseFileSummary, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.projectID = projectID
	f.inProjects = inProjects
	if f.err != nil {
		return nil, 0, f.err
	}
	return f.items, f.total, nil
}

type fakeGavelspaces struct {
	ids   map[string][]projectvo.ProjectID
	err   error
	asked []string
}

func (f *fakeGavelspaces) ProjectIDsOf(_ context.Context, _ tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error) {
	f.asked = append(f.asked, gavelspace)
	return f.ids[gavelspace], f.err
}
