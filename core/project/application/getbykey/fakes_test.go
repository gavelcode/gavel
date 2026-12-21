package getbykey_test

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getbykey"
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
