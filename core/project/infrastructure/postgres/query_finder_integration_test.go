package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestProjectQueryList(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	projectAlpha, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "alpha"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."), projecttest.Moment)
	require.NoError(t, err)
	p2, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "beta"), projecttest.Name(t, "Beta"), projecttest.TargetPattern(t, "//beta/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, projectAlpha))
	require.NoError(t, projRepo.Save(ctx, p2))

	items, total, err := query.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)

	found := false
	for _, item := range items {
		if item.Key == "alpha" {
			assert.Equal(t, projectAlpha.ID().String(), item.ID)
			assert.Equal(t, "Alpha", item.Name)
			assert.Equal(t, "main", item.DefaultBranch)
			found = true
		}
	}
	assert.True(t, found)
}

func TestProjectQueryGetByKey(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "by-key"), projecttest.Name(t, "By Key"), projecttest.TargetPattern(t, "//key/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "by-key")
	require.NoError(t, err)
	assert.Equal(t, project.ID().String(), detail.ID)
	assert.Equal(t, "By Key", detail.Name)
}

func TestProjectQueryReturnsEmptySlicesNotNil(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "no-extras"), projecttest.Name(t, "No Extras"), projecttest.TargetPattern(t, "//bare/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "no-extras")
	require.NoError(t, err)

	assert.NotNil(t, detail.Languages, "Languages must be empty slice, not nil")
	assert.Empty(t, detail.Languages)
	assert.NotNil(t, detail.QualityGateRules, "QualityGateRules must be empty slice, not nil")
	assert.Empty(t, detail.QualityGateRules)
}

func TestProjectQueryGetByKeyNotFound(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	_, err := query.GetByKey(context.Background(), testTenantID, "nonexistent-key")

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestProjectQueryListReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := query.List(ctx, testTenantID, 10, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "begin read of the project list")
}

func TestProjectQueryGetByKeyReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-get-key"), projecttest.Name(t, "Ctx Get Key"), projecttest.TargetPattern(t, "//ctx/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = query.GetByKey(cancelledCtx, testTenantID, "ctx-get-key")
	assert.Error(t, err)
}

func TestProjectQueryListPagination(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	for i := range 3 {
		key := fmt.Sprintf("page-%d", i)
		p, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//page/..."), projecttest.Moment)
		require.NoError(t, err)
		require.NoError(t, projRepo.Save(ctx, p))
	}

	items, total, err := query.List(ctx, testTenantID, 2, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 3)
	assert.Len(t, items, 2)

	items2, total2, err := query.List(ctx, testTenantID, 2, 2)
	require.NoError(t, err)
	assert.Equal(t, total, total2)
	assert.GreaterOrEqual(t, len(items2), 1)
}

func TestProjectQueryGetByKeyWithQualityGateRules(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "qg-key"), projecttest.Name(t, "QG Key Project"), projecttest.TargetPattern(t, "//qg/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java}, time.Now().UTC())
	projecttest.EnforceGate(t, &project, qualityGate, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "qg-key")
	require.NoError(t, err)
	assert.Equal(t, "QG Key Project", detail.Name)
	require.Len(t, detail.QualityGateRules, 1)
	assert.Equal(t, "code_quality", detail.QualityGateRules[0].Subtype)
	assert.Equal(t, "zero_tolerance", detail.QualityGateRules[0].StrategyType)
}

func TestProjectQueryGetByKeyPublishesEveryRuleWithItsThresholdsAndConditions(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	findings, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 2),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 7),
		gatepolicy.WithMinResolved(3))
	require.NoError(t, err)
	coverage, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 85.5), gatepolicy.WithMinDelta(-1.5))
	require.NoError(t, err)
	licenses, err := gatepolicy.NewRule("license", gatepolicy.StrategyForbiddenList, gatepolicy.WithForbidden([]string{"GPL-3.0", "AGPL-3.0"}))
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{findings, coverage, licenses})
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "full-rules"), projecttest.Name(t, "Full Rules"), projecttest.TargetPattern(t, "//full/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "full-rules")

	require.NoError(t, err)
	require.Len(t, detail.QualityGateRules, 3)
	first, second, third := detail.QualityGateRules[0], detail.QualityGateRules[1], detail.QualityGateRules[2]
	assert.Equal(t, map[string]float64{"maxError": 2, "maxWarning": 5, "maxNote": 7}, first.Thresholds)
	require.NotNil(t, first.MinResolved)
	assert.Equal(t, 3, *first.MinResolved)
	assert.Nil(t, first.MinDelta)
	assert.Equal(t, map[string]float64{"min": 85.5}, second.Thresholds)
	require.NotNil(t, second.MinDelta)
	assert.InDelta(t, -1.5, *second.MinDelta, 0.0001)
	assert.Nil(t, second.MinResolved)
	assert.Equal(t, []string{"GPL-3.0", "AGPL-3.0"}, third.Forbidden)
}

func TestProjectQueryGetByKeyReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-date-key"), projecttest.Name(t, "Bad Date Key"), projecttest.TargetPattern(t, "//bad/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE projects SET created_at = 'not-a-date' WHERE id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = query.GetByKey(ctx, testTenantID, "bad-date-key")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestProjectQueryListReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-date-list"), projecttest.Name(t, "Bad Date List"), projecttest.TargetPattern(t, "//bad/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE projects SET created_at = 'not-a-date' WHERE id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, _, err = query.List(ctx, testTenantID, 10, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestProjectQueryListWithNoProjects(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	items, total, err := query.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestProjectQueryListPagesEveryProjectExactlyOnceWhenCreatedAtTies(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	const total = 60
	for i := range total {
		key := fmt.Sprintf("tie-%02d", i)
		p, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//tie/..."), projecttest.Moment)
		require.NoError(t, err)
		require.NoError(t, projRepo.Save(ctx, p))
	}
	_, err := testDB.ExecContext(ctx, "UPDATE projects SET created_at = (SELECT MIN(created_at) FROM projects)")
	require.NoError(t, err)

	seen := make(map[string]int, total)
	const pageSize = 7
	for offset := 0; offset < total; offset += pageSize {
		items, count, err := query.List(ctx, testTenantID, pageSize, offset)
		require.NoError(t, err)
		require.Equal(t, total, count)
		for _, item := range items {
			seen[item.ID]++
		}
	}

	assert.Len(t, seen, total)
	for id, times := range seen {
		assert.Equal(t, 1, times, "project %s appeared %d times", id, times)
	}
}

func TestProjectFinderKeysOfReturnsTheKeyOfEveryAskedProject(t *testing.T) {
	database := setupDB(t)
	projRepo := projectpostgres.NewRepository(database)
	ctx := context.Background()
	alpha, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "alpha"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."), projecttest.Moment)
	require.NoError(t, err)
	beta, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "beta"), projecttest.Name(t, "Beta"), projecttest.TargetPattern(t, "//beta/..."), projecttest.Moment)
	require.NoError(t, err)
	unasked, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gamma"), projecttest.Name(t, "Gamma"), projecttest.TargetPattern(t, "//gamma/..."), projecttest.Moment)
	require.NoError(t, err)
	for _, project := range []projectagg.Project{alpha, beta, unasked} {
		require.NoError(t, projRepo.Save(ctx, project))
	}

	keys, err := projectpostgres.NewProjectFinder(database).KeysOf(ctx, testTenantID, []valueobjects.ProjectID{alpha.ID(), beta.ID(), mustGenerateProjectID(t)})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{alpha.ID().String(): "alpha", beta.ID().String(): "beta"}, keys)
}

func TestProjectFinderKeysOfIgnoresTheProjectsOfAnotherTenant(t *testing.T) {
	database := setupDB(t)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "alpha"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(database).Save(ctx, project))

	keys, err := projectpostgres.NewProjectFinder(database).KeysOf(ctx, tenant.NewTenantID(uuid.New()), []valueobjects.ProjectID{project.ID()})

	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestProjectFinderKeysOfReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := projectpostgres.NewProjectFinder(db).KeysOf(ctx, testTenantID, []valueobjects.ProjectID{mustGenerateProjectID(t)})

	require.Error(t, err)
}

func TestProjectFinderSummariesOrderedByNameReturnsTheAskedProjectsOrderedByName(t *testing.T) {
	database := setupDB(t)
	projRepo := projectpostgres.NewRepository(database)
	ctx := context.Background()
	zeta, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "a-key"), projecttest.Name(t, "Zeta"), projecttest.TargetPattern(t, "//zeta/..."), projecttest.Moment)
	require.NoError(t, err)
	alpha, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "z-key"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."), projecttest.Moment)
	require.NoError(t, err)
	unasked, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gamma"), projecttest.Name(t, "Gamma"), projecttest.TargetPattern(t, "//gamma/..."), projecttest.Moment)
	require.NoError(t, err)
	for _, project := range []projectagg.Project{zeta, alpha, unasked} {
		require.NoError(t, projRepo.Save(ctx, project))
	}

	summaries, err := projectpostgres.NewProjectFinder(database).SummariesOrderedByName(ctx, testTenantID, []valueobjects.ProjectID{zeta.ID(), alpha.ID(), mustGenerateProjectID(t)})

	require.NoError(t, err)
	require.Len(t, summaries, 2)
	assert.Equal(t, alpha.ID().String(), summaries[0].ID)
	assert.Equal(t, "z-key", summaries[0].Key)
	assert.Equal(t, "Alpha", summaries[0].Name)
	assert.False(t, summaries[0].CreatedAt.IsZero())
	assert.Equal(t, zeta.ID().String(), summaries[1].ID)
}

func TestProjectFinderSummariesOrderedByNameIgnoresTheProjectsOfAnotherTenant(t *testing.T) {
	database := setupDB(t)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "alpha"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(database).Save(ctx, project))

	summaries, err := projectpostgres.NewProjectFinder(database).SummariesOrderedByName(ctx, tenant.NewTenantID(uuid.New()), []valueobjects.ProjectID{project.ID()})

	require.NoError(t, err)
	assert.Empty(t, summaries)
}

func TestProjectFinderSummariesOrderedByNameReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := projectpostgres.NewProjectFinder(db).SummariesOrderedByName(ctx, testTenantID, []valueobjects.ProjectID{mustGenerateProjectID(t)})

	require.Error(t, err)
}

func TestProjectQueryIDOfAnswersTheIdOfTheKeyOfTheTenant(t *testing.T) {
	db := setupDB(t)
	repo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "Backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))

	id, err := query.IDOf(context.Background(), testTenantID, "backend")

	require.NoError(t, err)
	assert.Equal(t, project.ID().String(), id)
}

func TestProjectQueryIDOfOfAnUnknownKeyIsNotFound(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	_, err := query.IDOf(context.Background(), testTenantID, "nonexistent-key")

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestProjectQueryIDOfNeverAnswersTheProjectOfAnotherTenant(t *testing.T) {
	db := setupDB(t)
	repo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "Backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), project))
	other := tenant.NewTenantID(uuid.New())

	_, err = query.IDOf(context.Background(), other, "backend")

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
}

func TestProjectQueryGetByKeySaysWhetherTheGateWasDecided(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()
	fresh, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gate-fresh"), projecttest.Name(t, "Gate Fresh"), projecttest.TargetPattern(t, "//f/..."), projecttest.Moment)
	require.NoError(t, err)
	emptied, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gate-emptied"), projecttest.Name(t, "Gate Emptied"), projecttest.TargetPattern(t, "//e/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &emptied, gatepolicy.Policy{}, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, fresh))
	require.NoError(t, projRepo.Save(ctx, emptied))

	freshDetail, err := query.GetByKey(ctx, testTenantID, "gate-fresh")
	require.NoError(t, err)
	emptiedDetail, err := query.GetByKey(ctx, testTenantID, "gate-emptied")
	require.NoError(t, err)

	assert.False(t, freshDetail.QualityGateDecided)
	assert.True(t, emptiedDetail.QualityGateDecided)
	assert.Empty(t, emptiedDetail.QualityGateRules)
}

func TestProjectQueryGetByKeyCallsTheGateDecidedWhenItHasRulesWhateverTheColumnSays(t *testing.T) {
	store := setupDB(t)
	projRepo := projectpostgres.NewRepository(store)
	query := projectpostgres.NewProjectFinder(store)
	ctx := context.Background()
	ruled, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gate-ruled"), projecttest.Name(t, "Gate Ruled"), projecttest.TargetPattern(t, "//r/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, ruled.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()))
	require.NoError(t, projRepo.Save(ctx, ruled))
	_, err = store.ExecContext(ctx, `UPDATE projects SET quality_gate_decided = false WHERE key = 'gate-ruled'`)
	require.NoError(t, err)

	detail, err := query.GetByKey(ctx, testTenantID, "gate-ruled")

	require.NoError(t, err)
	assert.NotEmpty(t, detail.QualityGateRules)
	assert.True(t, detail.QualityGateDecided)
}
