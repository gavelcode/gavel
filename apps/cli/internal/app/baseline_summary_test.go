package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/cli/internal/app"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	summaryTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	summaryProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fixedPolicies struct {
	t   *testing.T
	err error
}

func (policies fixedPolicies) ForProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID) (judgingpolicy.Policy, error) {
	if policies.err != nil {
		return judgingpolicy.Policy{}, policies.err
	}
	gate, err := qualitygate.NewGate(nil)
	require.NoError(policies.t, err)
	policy, err := judgingpolicy.New(casefiletest.Branch(policies.t, "main"), gate)
	require.NoError(policies.t, err)
	return policy, nil
}

func TestBaselineSummaryCountsTheKnownFindingsAndViolations(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, summaryTenant, summaryProject, "main", casefiletest.Standing([]string{"fp-1", "fp-2"}, []string{"arch-1"}))
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t}, baselinefinder.New(baselines), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	counts, err := summary.CountsOf(context.Background(), summaryTenant.String(), summaryProject.String())

	require.NoError(t, err)
	assert.Equal(t, 2, counts.Findings)
	assert.Equal(t, 1, counts.Violations)
	assert.True(t, counts.Known)
	assert.True(t, counts.FindingsKnown)
	assert.True(t, counts.ViolationsKnown)
}

func TestBaselineSummaryKnowsABaselineThatAcceptsNothing(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, summaryTenant, summaryProject, "main", casefiletest.Standing([]string{}, []string{}))
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t}, baselinefinder.New(baselines), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	counts, err := summary.CountsOf(context.Background(), summaryTenant.String(), summaryProject.String())

	require.NoError(t, err)
	assert.Zero(t, counts.Findings)
	assert.Zero(t, counts.Violations)
	assert.True(t, counts.Known)
}

func TestBaselineSummarySaysWhichKindsTheBaselineKnows(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, summaryTenant, summaryProject, "main", standing.New(standing.UnknownFindings(), standing.UnknownViolations(), casefiletest.Measured(t, 80)))
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t}, baselinefinder.New(baselines), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	counts, err := summary.CountsOf(context.Background(), summaryTenant.String(), summaryProject.String())

	require.NoError(t, err)
	assert.True(t, counts.Known)
	assert.False(t, counts.FindingsKnown)
	assert.False(t, counts.ViolationsKnown)
}

func TestBaselineSummaryCountsNothingWhenThereIsNoBaseline(t *testing.T) {
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t}, baselinefinder.New(casefiletest.NewBaselines()), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	counts, err := summary.CountsOf(context.Background(), summaryTenant.String(), summaryProject.String())

	require.NoError(t, err)
	assert.Zero(t, counts.Findings)
	assert.Zero(t, counts.Violations)
	assert.False(t, counts.Known)
	assert.False(t, counts.FindingsKnown)
	assert.False(t, counts.ViolationsKnown)
}

func TestBaselineSummaryReportsWhenTheBaselineCannotBeRead(t *testing.T) {
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t, err: errors.New("down")}, baselinefinder.New(casefiletest.NewBaselines()), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	_, err := summary.CountsOf(context.Background(), summaryTenant.String(), summaryProject.String())

	require.ErrorContains(t, err, "down")
}

func TestBaselineSummaryReportsAnInvalidQuery(t *testing.T) {
	summary := app.NewBaselineSummary(getbaseline.NewHandler(fixedPolicies{t: t}, baselinefinder.New(casefiletest.NewBaselines()), casefilememory.LocalRegistry{}, casefilememory.LocalRegistry{}))

	_, err := summary.CountsOf(context.Background(), "", "")

	require.Error(t, err)
}
