package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/services"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fakeBaselines struct {
	stored map[string]baseline.Baseline
	err    error
	asked  []string
}

func (fake *fakeBaselines) Save(_ context.Context, _ baseline.Baseline) error { return nil }

func (fake *fakeBaselines) FindByBranch(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	fake.asked = append(fake.asked, branch.String())
	if fake.err != nil {
		return baseline.Baseline{}, fake.err
	}
	found, ok := fake.stored[branch.String()]
	if !ok {
		return baseline.Baseline{}, baseline.ErrBaselineNotFound
	}
	return found, nil
}

func branchOf(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func storedOn(t *testing.T, branch, fingerprint string) baseline.Baseline {
	t.Helper()
	seeded, err := baseline.Seed(testTenant, testProject, branchOf(t, branch), standing.New(casefiletest.KnownFindings([]string{fingerprint}), standing.UnknownViolations(), standing.Unmeasured()))
	require.NoError(t, err)
	return seeded
}

func TestBaselineOfIgnoresTheBaselineOfOtherBranches(t *testing.T) {
	repository := &fakeBaselines{stored: map[string]baseline.Baseline{
		"feature": storedOn(t, "feature", "own"),
		"main":    storedOn(t, "main", "default"),
	}}

	got, found, err := services.BaselineOf(context.Background(), repository, testTenant, testProject, branchOf(t, "main"))

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []string{"default"}, got.Standing().Fingerprints())
	assert.Equal(t, []string{"main"}, repository.asked)
}

func TestBaselineOfIsNotFoundWhenTheDefaultBranchHasNone(t *testing.T) {
	repository := &fakeBaselines{stored: map[string]baseline.Baseline{"feature": storedOn(t, "feature", "own")}}

	_, found, err := services.BaselineOf(context.Background(), repository, testTenant, testProject, branchOf(t, "main"))

	require.NoError(t, err)
	assert.False(t, found)
}

func TestBaselineOfReportsRepositoryFailures(t *testing.T) {
	boom := errors.New("boom")
	repository := &fakeBaselines{err: boom}

	_, found, err := services.BaselineOf(context.Background(), repository, testTenant, testProject, branchOf(t, "main"))

	require.ErrorIs(t, err, boom)
	assert.False(t, found)
}
