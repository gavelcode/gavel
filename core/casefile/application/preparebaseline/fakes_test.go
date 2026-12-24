package preparebaseline_test

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

var testProjectID = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))

type fakeFetcher struct {
	baselines map[string]*preparebaseline.RemoteBaseline
	failures  map[string]error
}

func (f *fakeFetcher) FetchBaseline(_ context.Context, projectKey, branch string) (*preparebaseline.RemoteBaseline, error) {
	if failure, ok := f.failures[projectKey+"|"+branch]; ok {
		return nil, failure
	}
	bl, ok := f.baselines[projectKey+"|"+branch]
	if !ok {
		return nil, fmt.Errorf("status 404: %w", preparebaseline.ErrRemoteBaselineNotFound)
	}
	return bl, nil
}
