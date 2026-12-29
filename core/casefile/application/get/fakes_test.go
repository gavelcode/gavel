package get_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/casefile/application/get"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeCaseFileGetter struct {
	mu     sync.Mutex
	result *get.CaseFileDetail
	err    error
}

func (f *fakeCaseFileGetter) GetByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (*get.CaseFileDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeKeys struct {
	byProject map[string]string
	err       error
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) (map[string]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.byProject, nil
}
