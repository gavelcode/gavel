package listfindings_test

import (
	"context"
	"sync"

	list "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type fakeFindingLister struct {
	mu      sync.Mutex
	items   []list.FindingView
	total   int
	err     error
	calls   int
	filters list.Filters
}

func (f *fakeFindingLister) List(_ context.Context, _ tenant.TenantID, filters list.Filters, _, _ int) ([]list.FindingView, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.filters = filters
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

type fakeKeys struct {
	keys  map[string]string
	err   error
	calls [][]projectvo.ProjectID
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	f.calls = append(f.calls, projectIDs)
	return f.keys, f.err
}
