package get_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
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

type fakeProjectRefs struct {
	mu    sync.Mutex
	refs  []get.ProjectRefView
	err   error
	calls [][]string
}

func (f *fakeProjectRefs) RefsOf(_ context.Context, _ tenant.TenantID, projectIDs []string) ([]get.ProjectRefView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, projectIDs)
	return f.refs, f.err
}

const testTenant = "22222222-2222-2222-2222-222222222222"
