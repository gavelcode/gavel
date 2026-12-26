package getbykey_test

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeProjectKeyGetter struct {
	mu     sync.Mutex
	result *getbykey.ProjectDetail
	err    error
}

func (f *fakeProjectKeyGetter) GetByKey(_ context.Context, _ tenant.TenantID, _ string) (*getbykey.ProjectDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeAnalyses struct {
	mu        sync.Mutex
	byProject map[string]latestanalysis.Analysis
	err       error
	calls     int
	tenantID  tenant.TenantID
	asked     []latestanalysis.Followed
}

func (f *fakeAnalyses) OfProjects(_ context.Context, tenantID tenant.TenantID, followed []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.tenantID = tenantID
	f.asked = followed
	if f.err != nil {
		return nil, f.err
	}
	return f.byProject, nil
}
