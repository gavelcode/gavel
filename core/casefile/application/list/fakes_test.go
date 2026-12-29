package list_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeCaseFileLister struct {
	mu         sync.Mutex
	items      []list.CaseFileSummary
	total      int
	err        error
	calls      int
	projectID  projectvo.ProjectID
	branch     string
	inProjects []projectvo.ProjectID
}

func (f *fakeCaseFileLister) List(_ context.Context, _ tenant.TenantID, filters list.Filters, _, _ int) ([]list.CaseFileSummary, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.projectID = filters.ProjectID
	f.branch = filters.Branch.String()
	f.inProjects = filters.InProjects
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

type fakeProjects struct {
	id    projectvo.ProjectID
	err   error
	asked []string
}

func (f *fakeProjects) IDOf(_ context.Context, _ tenant.TenantID, key projectvo.Key) (projectvo.ProjectID, error) {
	f.asked = append(f.asked, key.String())
	return f.id, f.err
}

type fakeProjectKeys struct {
	known map[string]string
	all   bool
	err   error
	asked [][]projectvo.ProjectID
}

func everyProjectIsKnown() *fakeProjectKeys { return &fakeProjectKeys{all: true} }

func (f *fakeProjectKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	f.asked = append(f.asked, projectIDs)
	if f.err != nil {
		return nil, f.err
	}
	answered := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		if key, ok := f.known[id.String()]; ok {
			answered[id.String()] = key
		} else if f.all {
			answered[id.String()] = "any"
		}
	}
	return answered, nil
}
