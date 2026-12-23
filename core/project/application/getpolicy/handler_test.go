package getpolicy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/application/apperr"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func seedProject(t *testing.T, repo *projectmemory.ProjectRepository, policy gatepolicy.Policy) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "Service"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	project.EnforceGate(policy, testTime)
	project.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func TestNewQueryRejectsBlankInputs(t *testing.T) {
	_, err := getpolicy.NewQuery("", "p")
	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)

	_, err = getpolicy.NewQuery("t", "  ")
	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)
}

func TestNewQueryExposesIDs(t *testing.T) {
	query, err := getpolicy.NewQuery("t", "p")

	require.NoError(t, err)
	assert.Equal(t, "t", query.TenantID())
	assert.Equal(t, "p", query.ProjectID())
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getpolicy.NewHandler(nil) })
}

func TestExecutePublishesProjectAndEveryRuleField(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	coverage, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80),
		gatepolicy.WithMinDelta(-0.5))
	require.NoError(t, err)
	sast, err := gatepolicy.NewRule("sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(3))
	require.NoError(t, err)
	license, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList,
		gatepolicy.WithForbidden([]string{"GPL-3.0"}))
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{coverage, license, sast})
	require.NoError(t, err)
	project := seedProject(t, repo, policy)
	query, err := getpolicy.NewQuery(testTenant.String(), project.ID().String())
	require.NoError(t, err)

	result, err := getpolicy.NewHandler(repo).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, project.ID().String(), result.ProjectID)
	assert.Equal(t, "Service", result.Name)
	assert.Equal(t, "main", result.DefaultBranch)
	require.Len(t, result.GateRules, 3)
	bySubtype := map[string]getpolicy.GateRule{}
	for _, rule := range result.GateRules {
		bySubtype[rule.Subtype] = rule
	}
	cov := bySubtype["coverage"]
	assert.Equal(t, getpolicy.StrategyMinPercentage, cov.Strategy)
	assert.Equal(t, map[string]float64{getpolicy.ThresholdMin: 80}, cov.Thresholds)
	assert.Nil(t, cov.MinResolved)
	require.NotNil(t, cov.MinDelta)
	assert.InDelta(t, -0.5, *cov.MinDelta, 0)
	lic := bySubtype["license"]
	assert.Equal(t, getpolicy.StrategyForbiddenList, lic.Strategy)
	assert.Equal(t, []string{"GPL-3.0"}, lic.Forbidden)
	assert.Nil(t, lic.MinResolved)
	assert.Nil(t, lic.MinDelta)
	found := bySubtype["sast"]
	require.NotNil(t, found.MinResolved)
	assert.Equal(t, 3, *found.MinResolved)
	assert.Nil(t, found.MinDelta)
}

func TestExecuteEmptyPolicyYieldsNoRules(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	project := seedProject(t, repo, gatepolicy.Policy{})
	query, err := getpolicy.NewQuery(testTenant.String(), project.ID().String())
	require.NoError(t, err)

	result, err := getpolicy.NewHandler(repo).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.GateRules)
}

func TestExecuteUnknownProjectIsNotFound(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	query, err := getpolicy.NewQuery(testTenant.String(), valueobjects.NewProjectID(uuid.New()).String())
	require.NoError(t, err)

	_, err = getpolicy.NewHandler(repo).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestExecuteProjectOfAnotherTenantIsNotFound(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	project := seedProject(t, repo, gatepolicy.Policy{})
	other := tenant.NewTenantID(uuid.New())
	query, err := getpolicy.NewQuery(other.String(), project.ID().String())
	require.NoError(t, err)

	_, err = getpolicy.NewHandler(repo).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestExecuteRejectsMalformedIDs(t *testing.T) {
	handler := getpolicy.NewHandler(projectmemory.NewProjectRepository())

	badTenant, err := getpolicy.NewQuery("not-a-uuid", uuid.NewString())
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), badTenant)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tenant id")

	badProject, err := getpolicy.NewQuery(testTenant.String(), "not-a-uuid")
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), badProject)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "project id")
}
