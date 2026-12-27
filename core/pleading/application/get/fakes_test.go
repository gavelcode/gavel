package get_test

import (
	"context"
	"sync"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/application/get"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakePleadingGetter struct {
	mu     sync.Mutex
	result *get.PleadingDetail
	err    error
}

func (f *fakePleadingGetter) GetByID(_ context.Context, _ tenant.TenantID, _ pleadingvo.PleadingID) (*get.PleadingDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeVerdicts struct {
	result    *get.GateResult
	err       error
	projectID string
	commitSHA string
	branch    string
}

func (f *fakeVerdicts) VerdictOf(_ context.Context, _ tenant.TenantID, projectID, commitSHA, branch string) (*get.GateResult, error) {
	f.projectID, f.commitSHA, f.branch = projectID, commitSHA, branch
	return f.result, f.err
}

type fakeKeys struct {
	byProject map[string]string
	err       error
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) (map[string]string, error) {
	return f.byProject, f.err
}
