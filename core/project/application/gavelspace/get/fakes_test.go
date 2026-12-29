package get_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeGavelspaceGetter struct {
	mu     sync.Mutex
	result *get.Record
	err    error
	asked  []string
}

func (f *fakeGavelspaceGetter) GetByName(_ context.Context, _ tenant.TenantID, name string) (*get.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, name)
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeSummaries struct {
	mu        sync.Mutex
	summaries []list.ProjectSummary
	err       error
	tenantID  tenant.TenantID
	calls     [][]string
}

func (f *fakeSummaries) SummariesOrderedByName(_ context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]list.ProjectSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	asked := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		asked = append(asked, projectID.String())
	}
	f.tenantID = tenantID
	f.calls = append(f.calls, asked)
	return f.summaries, f.err
}

type fakeAnalyses map[string]latestanalysis.Analysis

func (f fakeAnalyses) OfProjects(context.Context, tenant.TenantID, []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	return f, nil
}

func projectsOf(summaries *fakeSummaries, analyses latestanalysis.Finder) *getsummaries.Handler {
	return getsummaries.NewHandler(summaries, analyses)
}

const testTenant = "22222222-2222-2222-2222-222222222222"
