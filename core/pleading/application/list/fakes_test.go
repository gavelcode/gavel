package list_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/list"
)

type fakePleadingLister struct {
	mu         sync.Mutex
	items      []list.PleadingSummary
	total      int
	err        error
	calls      int
	inProjects []string
}

func (f *fakePleadingLister) ListByProject(_ context.Context, _ tenant.TenantID, _, _ string, inProjects []string, _, _ int) ([]list.PleadingSummary, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.inProjects = inProjects
	if f.err != nil {
		return nil, 0, f.err
	}
	return f.items, f.total, nil
}

type fakeGavelspaces struct {
	ids   []string
	err   error
	asked string
}

func (f *fakeGavelspaces) ProjectIDsOf(_ context.Context, _ tenant.TenantID, gavelspace string) ([]string, error) {
	f.asked = gavelspace
	return f.ids, f.err
}

type fakeVerdicts struct {
	byCommit map[list.ProjectCommit]list.GateResult
	err      error
	calls    int
	asked    []list.ProjectCommit
}

func (f *fakeVerdicts) VerdictsOf(_ context.Context, _ tenant.TenantID, commits []list.ProjectCommit) (map[list.ProjectCommit]list.GateResult, error) {
	f.calls++
	f.asked = commits
	return f.byCommit, f.err
}
