package getpolicy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func seedProject(t *testing.T, repo *projectmemory.ProjectRepository, policy gatepolicy.Policy) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "svc"), projecttest.Name(t, "Service"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, testTime)
	project.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func TestNewQueryRejectsBlankInputs(t *testing.T) {
	_, err := getpolicy.NewQuery("", "p")
	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)

	_, err = getpolicy.NewQuery(testTenant.String(), "  ")
	require.ErrorIs(t, err, getpolicy.ErrInvalidQuery)
}

func TestNewQueryExposesIDs(t *testing.T) {
	projectID := uuid.NewString()
	query, err := getpolicy.NewQuery(testTenant.String(), projectID)

	require.NoError(t, err)
	assert.Equal(t, testTenant, query.TenantID())
	assert.Equal(t, projectID, query.ProjectID().String())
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

	result, err := getpolicy.NewHandler(projectmemory.NewPolicyFinder(repo)).Execute(context.Background(), query)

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

	result, err := getpolicy.NewHandler(projectmemory.NewPolicyFinder(repo)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.GateRules)
}

func TestExecuteUnknownProjectIsNotFound(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	query, err := getpolicy.NewQuery(testTenant.String(), valueobjects.NewProjectID(uuid.New()).String())
	require.NoError(t, err)

	_, err = getpolicy.NewHandler(projectmemory.NewPolicyFinder(repo)).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestExecuteProjectOfAnotherTenantIsNotFound(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	project := seedProject(t, repo, gatepolicy.Policy{})
	other := tenant.NewTenantID(uuid.New())
	query, err := getpolicy.NewQuery(other.String(), project.ID().String())
	require.NoError(t, err)

	_, err = getpolicy.NewHandler(projectmemory.NewPolicyFinder(repo)).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestExecutePublishesTheBranchesTheProjectFollowedBefore(t *testing.T) {
	repo := projectmemory.NewProjectRepository()
	project := seedProject(t, repo, gatepolicy.Policy{})
	stored, err := repo.FindByID(context.Background(), testTenant, project.ID())
	require.NoError(t, err)
	for _, name := range []string{"trunk", "dev"} {
		_, err = stored.FollowDefaultBranch(mustBranch(t, name), testTime)
		require.NoError(t, err)
	}
	require.NoError(t, repo.Save(context.Background(), stored))
	query, err := getpolicy.NewQuery(testTenant.String(), project.ID().String())
	require.NoError(t, err)

	result, err := getpolicy.NewHandler(projectmemory.NewPolicyFinder(repo)).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "dev", result.DefaultBranch)
	assert.Equal(t, []string{"trunk", "main"}, result.FormerDefaultBranches)
}

func mustBranch(t *testing.T, name string) valueobjects.Branch {
	t.Helper()
	branch, err := valueobjects.NewBranch(name)
	require.NoError(t, err)
	return branch
}
