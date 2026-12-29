package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestCoreProjectRepoSaveAndFindByID(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "Backend Service"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
	assert.Equal(t, "backend", found.Key().String())
	assert.Equal(t, "Backend Service", found.Name().String())
	assert.Equal(t, "//backend/...", found.Pattern().String())
	assert.Equal(t, "main", found.DefaultBranch().String())
}

func TestCoreProjectRepoFindByIDNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	_, err := repo.FindByID(context.Background(), testTenantID, mustGenerateProjectID(t))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestCoreProjectRepoFindByIDOfAStoredProjectThatCannotBeBuiltIsAFaultOfTheData(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	storedID := uuid.New()
	_, err := testDB.ExecContext(ctx, `
		INSERT INTO projects (id, key, name, target_pattern, default_branch, tenant_id, version)
		VALUES (?, 'broken', 'Broken', 'not-a-pattern', 'main', ?, 1)
	`, storedID, testTenantID.UUID())
	require.NoError(t, err)
	projectID, err := valueobjects.ParseProjectID(storedID.String())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, projectID)

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Contains(t, err.Error(), "stored project "+storedID.String()+" cannot be read: ")
}

func TestCoreProjectRepoFindByIDOfAStoredValueThatBreaksARuleIsAFaultOfTheData(t *testing.T) {
	stored := []struct {
		name   string
		key    string
		pname  string
		branch string
	}{
		{name: "key", key: "Bad Key", pname: "Name", branch: "main"},
		{name: "name", key: "good-key", pname: "   ", branch: "main"},
		{name: "default branch", key: "good-key", pname: "Name", branch: "HEAD"},
	}
	for _, scenario := range stored {
		t.Run(scenario.name, func(t *testing.T) {
			testDB := setupDB(t)
			repo := projectpostgres.NewRepository(testDB)
			ctx := context.Background()
			storedID := uuid.New()
			_, err := testDB.ExecContext(ctx, `
				INSERT INTO projects (id, key, name, target_pattern, default_branch, tenant_id, version)
				VALUES (?, ?, ?, '//...', ?, ?, 1)
			`, storedID, scenario.key, scenario.pname, scenario.branch, testTenantID.UUID())
			require.NoError(t, err)
			projectID, err := valueobjects.ParseProjectID(storedID.String())
			require.NoError(t, err)

			_, err = repo.FindByID(ctx, testTenantID, projectID)

			require.Error(t, err)
			assert.Equal(t, failure.Internal, failure.Of(err))
			require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
			assert.Contains(t, err.Error(), "stored project "+storedID.String()+" cannot be read: ")
			assert.Contains(t, err.Error(), scenario.name)
		})
	}
}

func TestCoreProjectRepoFindByIDOfAStoredRuleThatIsNoLongerValidIsAFaultOfTheData(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	storedID := uuid.New()
	_, err := testDB.ExecContext(ctx, `
		INSERT INTO projects (id, key, name, target_pattern, default_branch, tenant_id, version)
		VALUES (?, 'old-rule', 'Old rule', '//...', 'main', ?, 1)
	`, storedID, testTenantID.UUID())
	require.NoError(t, err)
	_, err = testDB.ExecContext(ctx, `
		INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order, min_resolved)
		VALUES (?, 'coverage', 'min_percentage', '{"min": 80}', 0, 5)
	`, storedID)
	require.NoError(t, err)
	projectID, err := valueobjects.ParseProjectID(storedID.String())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, projectID)

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.Contains(t, err.Error(), "stored project "+storedID.String()+" cannot be read: ")
}

func TestCoreProjectRepoSaveWithLanguages(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "polyglot"), projecttest.Name(t, "Polyglot"), projecttest.TargetPattern(t, "//..."), projecttest.Moment)
	require.NoError(t, err)

	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java, golang}, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.Len(t, found.Languages(), 2)

	langNames := map[string]bool{}
	for _, l := range found.Languages() {
		langNames[l.String()] = true
	}
	assert.True(t, langNames["java"])
	assert.True(t, langNames["go"])
}

func TestCoreProjectRepoSaveWithQualityGate(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	qualityGate := mustPolicy(t,
		mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance),
		mustRule(t, "sast", gatepolicy.StrategyCountBySeverity,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 10)),
		mustRule(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)),
		mustRule(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"eval", "exec"})),
		mustRule(t, "architecture", gatepolicy.StrategyMaxViolations,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 3)),
		mustRule(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 70)),
	)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "gated"), projecttest.Name(t, "Gated Project"), projecttest.TargetPattern(t, "//gated/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, qualityGate, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	assert.True(t, qualityGate.Equal(found.GatePolicy()))
	rules := found.GatePolicy().Rules()
	require.Len(t, rules, 6)
	assert.Equal(t, "code_quality", rules[0].Subtype())
	assert.Equal(t, gatepolicy.StrategyZeroTolerance, rules[0].Strategy())
	assert.Equal(t, map[string]float64{"maxError": 0, "maxWarning": 5, "maxNote": 10}, rules[1].Thresholds())
	assert.Equal(t, []string{"eval", "exec"}, rules[3].Forbidden())
}

func TestCoreProjectRepoReadsBackTheWholeAggregateItStored(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "whole"), projecttest.Name(t, "Whole"),
		projecttest.TargetPattern(t, "//whole/..."), projecttest.Moment, projectagg.FollowingBranch(mustBranch(t, "trunk")))
	require.NoError(t, err)
	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java, golang}, time.Now().UTC())
	gate := zeroToleranceCodeQualityPolicy(t)
	projecttest.EnforceGate(t, &project, gate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())

	require.NoError(t, err)
	assert.True(t, project.ID().Equal(found.ID()))
	assert.True(t, testTenantID.Equal(found.TenantID()))
	assert.Equal(t, "whole", found.Key().String())
	assert.Equal(t, "Whole", found.Name().String())
	assert.Equal(t, "//whole/...", found.Pattern().String())
	assert.Equal(t, "trunk", found.DefaultBranch().String())
	assert.ElementsMatch(t, project.Languages(), found.Languages())
	assert.True(t, gate.Equal(found.GatePolicy()))
	assert.Equal(t, 1, found.Version())
	assert.Empty(t, found.Events())
}

func TestCoreProjectRepoSaveUpdatesExisting(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "svc"), projecttest.Name(t, "Service V1"), projecttest.TargetPattern(t, "//svc/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	stored, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	changed, err := stored.FollowDefaultBranch(mustBranch(t, "develop"), time.Now().UTC())
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "Service V1", found.Name().String())
	assert.Equal(t, "develop", found.DefaultBranch().String())
	assert.Equal(t, 2, found.Version())
}

func TestCoreProjectRepoDuplicateKeyConflict(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	p1, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "shared-key"), projecttest.Name(t, "Project One"), projecttest.TargetPattern(t, "//one/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, p1))

	p2, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "shared-key"), projecttest.Name(t, "Project Two"), projecttest.TargetPattern(t, "//two/..."), projecttest.Moment)
	require.NoError(t, err)

	err = repo.Save(ctx, p2)
	require.ErrorIs(t, err, projectagg.ErrDuplicateProjectKey)
	assert.Equal(t, failure.Conflict, failure.Of(err))
}

func TestCoreProjectRepoSaveReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-cancel"), projecttest.Name(t, "Ctx Cancel"), projecttest.TargetPattern(t, "//ctx/..."), projecttest.Moment)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = repo.Save(ctx, project)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "begin tx")
}

func TestCoreProjectRepoFindByIDReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-find"), projecttest.Name(t, "Ctx Find"), projecttest.TargetPattern(t, "//ctx/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(cancelledCtx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "begin read of project")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedStrategyType(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "corrupt-strat"), projecttest.Name(t, "Corrupt Strategy"), projecttest.TargetPattern(t, "//corrupt/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, qualityGate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_quality_gate_rules SET strategy_type = 'garbage_type' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load quality gate")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedStrategyParams(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	strategies := []struct {
		name string
		key  string
		rule gatepolicy.Rule
	}{
		{"count_by_severity", "bad-cbs", mustRule(t, "code_quality", gatepolicy.StrategyCountBySeverity,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 5),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 10))},
		{"min_percentage", "bad-mp", mustRule(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80))},
		{"forbidden_list", "bad-fl", mustRule(t, "license", gatepolicy.StrategyForbiddenList,
			gatepolicy.WithForbidden([]string{"eval"}))},
		{"max_violations", "bad-mv", mustRule(t, "architecture", gatepolicy.StrategyMaxViolations,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 3))},
		{"min_new_code_coverage", "bad-mncc", mustRule(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 70))},
	}

	for _, tc := range strategies {
		t.Run(tc.name, func(t *testing.T) {
			key := tc.key
			qualityGate := mustPolicy(t, tc.rule)

			project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, "Bad Params"), projecttest.TargetPattern(t, "//bad/..."), projecttest.Moment)
			require.NoError(t, err)
			projecttest.EnforceGate(t, &project, qualityGate, time.Now().UTC())
			require.NoError(t, repo.Save(ctx, project))

			_, err = testDB.ExecContext(ctx,
				"UPDATE project_quality_gate_rules SET strategy_params = '<<<invalid-json>>>' WHERE project_id = ?",
				project.ID().UUID())
			require.NoError(t, err)

			_, err = repo.FindByID(ctx, testTenantID, project.ID())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "load quality gate")
		})
	}
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedSubtype(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-subtype"), projecttest.Name(t, "Bad Subtype"), projecttest.TargetPattern(t, "//bad/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, qualityGate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_quality_gate_rules SET subtype = 'invalid_subtype' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load quality gate")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedLanguage(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-lang"), projecttest.Name(t, "Bad Lang"), projecttest.TargetPattern(t, "//bad/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_languages SET language = '' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load languages")
}

func TestCoreProjectRepoFindReturnsErrorOnCancelledContextForLanguages(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-lang"), projecttest.Name(t, "Ctx Lang"), projecttest.TargetPattern(t, "//ctx/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(cancelledCtx, testTenantID, project.ID())
	assert.Error(t, err)
}

func TestCoreProjectRepoLanguageReplacement(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "lang-replace"), projecttest.Name(t, "Lang Replace"), projecttest.TargetPattern(t, "//lang/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java, golang}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.Len(t, found.Languages(), 2)

	python, err := language.NewLanguage("python")
	require.NoError(t, err)
	typescript, err := language.NewLanguage("typescript")
	require.NoError(t, err)
	rust, err := language.NewLanguage("rust")
	require.NoError(t, err)

	projecttest.AdoptLanguages(t, &found, []language.Language{python, typescript, rust}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, found))

	reloaded, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.Len(t, reloaded.Languages(), 3)

	langNames := map[string]bool{}
	for _, l := range reloaded.Languages() {
		langNames[l.String()] = true
	}
	assert.True(t, langNames["python"])
	assert.True(t, langNames["typescript"])
	assert.True(t, langNames["rust"])
	assert.False(t, langNames["java"], "old language should be removed")
	assert.False(t, langNames["go"], "old language should be removed")
}

func TestCoreProjectRepoLanguageClearedOnUpdate(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "lang-clear"), projecttest.Name(t, "Lang Clear"), projecttest.TargetPattern(t, "//lang/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &project, []language.Language{java}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	cleared, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &cleared, nil, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, cleared))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Empty(t, found.Languages())
}

func TestCoreProjectRepoQualityGateReplacement(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	gate1 := zeroToleranceCodeQualityPolicy(t)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "qg-replace"), projecttest.Name(t, "QG Replace"), projecttest.TargetPattern(t, "//qg/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate1, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	gate2 := mustPolicy(t,
		mustRule(t, "sast", gatepolicy.StrategyCountBySeverity,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3)),
		mustRule(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 75)),
	)

	updated, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.True(t, projecttest.EnforceGate(t, &updated, gate2, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, updated))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	rules := found.GatePolicy().Rules()
	require.Len(t, rules, 2, "old rule should be replaced, not appended")

	assert.True(t, gate2.Equal(found.GatePolicy()))
	assert.Equal(t, "sast", rules[0].Subtype())
	assert.Equal(t, "coverage", rules[1].Subtype())
}

func TestCoreProjectRepoSaveReturnsErrorOnLanguageInsertFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	lang, err := language.NewLanguage("go")
	require.NoError(t, err)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "lang-fail"), projecttest.Name(t, "Lang Fail"), projecttest.TargetPattern(t, "//lang/..."), projecttest.Moment)
	require.NoError(t, err)
	now := time.Now().UTC()
	projecttest.AdoptLanguages(t, &project, []language.Language{lang}, now)

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_languages ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE project_languages DROP COLUMN extra")
		require.NoError(t, cleanupErr)
	})

	err = repo.Save(ctx, project)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replace languages")
}

func TestCoreProjectRepoSaveReturnsErrorOnQualityGateInsertFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "qg-fail"), projecttest.Name(t, "QG Fail"), projecttest.TargetPattern(t, "//qg/..."), projecttest.Moment)
	require.NoError(t, err)
	gate := zeroToleranceCodeQualityPolicy(t)
	projecttest.EnforceGate(t, &project, gate, time.Now().UTC())

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_quality_gate_rules ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE project_quality_gate_rules DROP COLUMN extra")
		require.NoError(t, cleanupErr)
	})

	err = repo.Save(ctx, project)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replace quality gate rules")
}

func TestCoreProjectRepoFindReturnsErrorOnLanguagesQueryFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "lang-query"), projecttest.Name(t, "Lang Query"), projecttest.TargetPattern(t, "//lang/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_languages RENAME TO project_languages_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE project_languages_corrupted RENAME TO project_languages")
		require.NoError(t, cleanupErr)
	})

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load languages")
}

func TestCoreProjectRepoFindReturnsErrorOnQualityGateQueryFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "qg-query"), projecttest.Name(t, "QG Query"), projecttest.TargetPattern(t, "//qg/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_quality_gate_rules RENAME TO project_quality_gate_rules_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE project_quality_gate_rules_corrupted RENAME TO project_quality_gate_rules")
		require.NoError(t, cleanupErr)
	})

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load quality gate")
}

func TestCoreProjectRepoSaveStoresANewProjectAtVersionOne(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "versioned"), projecttest.Name(t, "Versioned"), projecttest.TargetPattern(t, "//versioned/..."), projecttest.Moment)
	require.NoError(t, err)
	require.Equal(t, 0, project.Version())
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, found.Version())
}

func TestCoreProjectRepoSaveRejectsCreatingAProjectTwice(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "twice"), projecttest.Name(t, "Twice"), projecttest.TargetPattern(t, "//twice/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	err = repo.Save(ctx, project)

	assert.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
}

func TestCoreProjectRepoSaveRejectsUpdatingAProjectThatWasNeverStored(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ghost"), projecttest.Name(t, "Ghost"), projecttest.TargetPattern(t, "//ghost/..."), projecttest.Moment)
	require.NoError(t, err)
	stored, err := projectagg.ReconstituteProject(project.ID(), testTenantID, project.Key(), project.Name(), project.DefaultBranch(), project.Pattern(), project.Languages(), project.GatePolicy(), project.GateDecided(), nil, 1)
	require.NoError(t, err)

	err = repo.Save(context.Background(), stored)

	assert.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
}

func TestCoreProjectRepoConcurrentChangesAreNotLost(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	created, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "race"), projecttest.Name(t, "Race"), projecttest.TargetPattern(t, "//race/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, created))

	gateEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	languageEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)

	projecttest.EnforceGate(t, &gateEditor, zeroToleranceCodeQualityPolicy(t), time.Now().UTC())
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &languageEditor, []language.Language{golang}, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, gateEditor))
	err = repo.Save(ctx, languageEditor)

	require.Error(t, err, "the second writer worked on a stale copy and must not overwrite the gate")
	require.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
	found, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	assert.Len(t, found.GatePolicy().Rules(), 1, "the gate change survives")
	assert.Empty(t, found.Languages(), "the rejected language change leaves no trace")
	assert.Equal(t, 2, found.Version())
}

func TestCoreProjectRepoRetryAfterConflictKeepsBothChanges(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	created, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "retry"), projecttest.Name(t, "Retry"), projecttest.TargetPattern(t, "//retry/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, created))
	gateEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	languageEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	projecttest.EnforceGate(t, &gateEditor, zeroToleranceCodeQualityPolicy(t), time.Now().UTC())
	require.NoError(t, repo.Save(ctx, gateEditor))
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &languageEditor, []language.Language{golang}, time.Now().UTC())
	require.ErrorIs(t, repo.Save(ctx, languageEditor), projectagg.ErrConcurrentUpdate)

	reloaded, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	projecttest.AdoptLanguages(t, &reloaded, []language.Language{golang}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, reloaded))

	found, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	assert.Len(t, found.GatePolicy().Rules(), 1)
	assert.Len(t, found.Languages(), 1)
	assert.Equal(t, 3, found.Version())
}

func TestCoreProjectRepoKeepsRuleConditions(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	policy := mustPolicy(t,
		mustRule(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80), gatepolicy.WithMinDelta(0)),
		mustRule(t, "code_quality", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(3)),
		mustRule(t, "sast", gatepolicy.StrategyZeroTolerance),
	)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "conditions"), projecttest.Name(t, "Conditions"), projecttest.TargetPattern(t, "//c/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	assert.True(t, policy.Equal(found.GatePolicy()))
	rules := found.GatePolicy().Rules()
	require.NotNil(t, rules[0].MinDelta())
	assert.Equal(t, 0.0, *rules[0].MinDelta())
	assert.Nil(t, rules[0].MinResolved())
	require.NotNil(t, rules[1].MinResolved())
	assert.Equal(t, 3, *rules[1].MinResolved())
	assert.Nil(t, rules[2].MinResolved())
	assert.Nil(t, rules[2].MinDelta())
}

func TestApplyingTheSameGateTwiceReportsNoChange(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	handler := updatequalitygate.NewHandler(repo)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "idempotent"), projecttest.Name(t, "Idempotent"), projecttest.TargetPattern(t, "//i/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	minResolved := 2
	minDelta := 0.0
	command, err := updatequalitygate.NewCommand(testTenantID.String(), project.ID().String(), gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype:  "coverage",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: projecttest.Number(80)}},
				MinDelta: &minDelta,
			},
			{
				Subtype:     "code_quality",
				Strategy:    gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
				MinResolved: &minResolved,
			},
		},
	})
	require.NoError(t, err)

	first, err := handler.Execute(ctx, command)
	require.NoError(t, err)
	second, err := handler.Execute(ctx, command)
	require.NoError(t, err)

	assert.NotEmpty(t, first.Events)
	assert.Empty(t, second.Events)
}

func mustBranch(t *testing.T, name string) valueobjects.Branch {
	t.Helper()
	branch, err := valueobjects.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func TestCoreProjectRepoKeepsTheBranchesTheProjectFollowedBefore(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "former"), projecttest.Name(t, "Former"), projecttest.TargetPattern(t, "//former/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))
	stored, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Empty(t, stored.FormerDefaultBranches())
	for _, name := range []string{"trunk", "dev"} {
		_, err = stored.FollowDefaultBranch(mustBranch(t, name), time.Now().UTC())
		require.NoError(t, err)
	}
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())

	require.NoError(t, err)
	former := found.FormerDefaultBranches()
	require.Len(t, former, 2)
	assert.Equal(t, "trunk", former[0].String())
	assert.Equal(t, "main", former[1].String())
	assert.Equal(t, "dev", found.DefaultBranch().String())
}

func TestCoreProjectRepoRefusesAStoredListOfFormerBranchesThatIncludesTheCurrentOne(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "corrupt"), projecttest.Name(t, "Corrupt"), projecttest.TargetPattern(t, "//corrupt/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))
	_, err = testDB.ExecContext(ctx, `UPDATE projects SET former_default_branches = '["main"]' WHERE id = ?`, project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())

	require.Error(t, err)
}

func TestCoreProjectRepoRemembersThatTheGateWasDecided(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	undecided, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "undecided"), projecttest.Name(t, "Undecided"), projecttest.TargetPattern(t, "//u/..."), projecttest.Moment)
	require.NoError(t, err)
	emptied, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "emptied"), projecttest.Name(t, "Emptied"), projecttest.TargetPattern(t, "//e/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, emptied.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, undecided))
	require.NoError(t, repo.Save(ctx, emptied))
	stored, err := repo.FindByID(ctx, testTenantID, emptied.ID())
	require.NoError(t, err)
	require.True(t, projecttest.EnforceGate(t, &stored, gatepolicy.Policy{}, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, stored))

	foundUndecided, err := repo.FindByID(ctx, testTenantID, undecided.ID())
	require.NoError(t, err)
	foundEmptied, err := repo.FindByID(ctx, testTenantID, emptied.ID())
	require.NoError(t, err)

	assert.False(t, foundUndecided.GateDecided())
	assert.True(t, foundEmptied.GateDecided())
	assert.Empty(t, foundEmptied.GatePolicy().Rules())
	assert.ErrorIs(t, foundEmptied.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()), projectagg.ErrGateAlreadySet)
}

func TestCoreProjectRepoLetsOnlyOneOfTwoFirstRunsAdoptTheGate(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "two-runs"), projecttest.Name(t, "Two Runs"), projecttest.TargetPattern(t, "//t/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))
	first, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	second, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.NoError(t, first.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()))
	require.NoError(t, second.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, first))
	err = repo.Save(ctx, second)

	assert.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
}

func TestCoreProjectRepoDoesNotLetAdoptionOverwriteAnAdministratorWhoEmptiedTheGate(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "race-empty"), projecttest.Name(t, "Race Empty"), projecttest.TargetPattern(t, "//r/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))
	adopting, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	administrator, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	projecttest.EnforceGate(t, &administrator, gatepolicy.Policy{}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, administrator))
	require.NoError(t, adopting.AdoptInitialGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC()))

	err = repo.Save(ctx, adopting)

	require.ErrorIs(t, err, projectagg.ErrConcurrentUpdate)
	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.True(t, found.GateDecided())
	assert.Empty(t, found.GatePolicy().Rules())
}

func TestCoreProjectRepoFindByKeyReadsTheWholeAggregate(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "Backend Service"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByKey(ctx, testTenantID, projecttest.Key(t, "backend"))

	require.NoError(t, err)
	byID, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, byID, found)
}

func TestCoreProjectRepoFindByKeyOfAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	_, err := repo.FindByKey(context.Background(), testTenantID, projecttest.Key(t, "missing"))

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}
