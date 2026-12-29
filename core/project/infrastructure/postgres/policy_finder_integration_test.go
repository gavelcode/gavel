package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestPolicyFinderPublishesTheProjectAndEveryRuleField(t *testing.T) {
	testDB := setupDB(t)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "svc"), projecttest.Name(t, "Service"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	policy := mustPolicy(t,
		mustRule(t, "coverage", gatepolicy.StrategyMinPercentage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80), gatepolicy.WithMinDelta(-0.5)),
		mustRule(t, "sast", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(3)),
		mustRule(t, "license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden([]string{"GPL-3.0"})))
	projecttest.EnforceGate(t, &project, policy, projecttest.Moment)
	trunk, err := valueobjects.NewBranch("trunk")
	require.NoError(t, err)
	_, err = project.FollowDefaultBranch(trunk, projecttest.Moment)
	require.NoError(t, err)
	repo := projectpostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), project))

	found, err := projectpostgres.NewPolicyFinder(testDB).Policy(context.Background(), testTenantID, project.ID())

	require.NoError(t, err)
	assert.Equal(t, project.ID().String(), found.ProjectID)
	assert.Equal(t, "Service", found.Name)
	assert.Equal(t, "trunk", found.DefaultBranch)
	assert.Equal(t, []string{"main"}, found.FormerDefaultBranches)
	require.Len(t, found.GateRules, 3)
	bySubtype := map[string]getpolicy.GateRule{}
	for _, rule := range found.GateRules {
		bySubtype[rule.Subtype] = rule
	}
	assert.Equal(t, map[string]float64{getpolicy.ThresholdMin: 80}, bySubtype["coverage"].Thresholds)
	require.NotNil(t, bySubtype["coverage"].MinDelta)
	assert.InDelta(t, -0.5, *bySubtype["coverage"].MinDelta, 0)
	require.NotNil(t, bySubtype["sast"].MinResolved)
	assert.Equal(t, 3, *bySubtype["sast"].MinResolved)
	assert.Equal(t, []string{"GPL-3.0"}, bySubtype["license"].Forbidden)
}

func TestPolicyFinderSaysTheProjectIsNotFoundForAnUnknownOneOrAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	project := savedProject(t, testDB, "stored")
	finder := projectpostgres.NewPolicyFinder(testDB)

	_, unknown := finder.Policy(context.Background(), testTenantID, mustGenerateProjectID(t))
	_, elsewhere := finder.Policy(context.Background(), tenant.NewTenantID(uuid.New()), project.ID())

	require.ErrorIs(t, unknown, projectagg.ErrProjectNotFound)
	require.ErrorIs(t, elsewhere, projectagg.ErrProjectNotFound)
}

func TestPolicyFinderFailsAsTheServerWhenWhatIsStoredCannotBeRead(t *testing.T) {
	breakages := map[string]string{
		"a default branch that is not one":    `UPDATE projects SET default_branch = ''`,
		"former branches that are not a list": `UPDATE projects SET former_default_branches = '{"a":1}'`,
		"a rule of an unknown strategy":       `INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order) SELECT id, 'x', 'unknown', '{}', 0 FROM projects`,
	}
	for name, statement := range breakages {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			project := savedProject(t, testDB, "stored")
			_, err := testDB.ExecContext(context.Background(), statement)
			require.NoError(t, err)

			_, err = projectpostgres.NewPolicyFinder(testDB).Policy(context.Background(), testTenantID, project.ID())

			requireInternal(t, err)
		})
	}
}
