package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"

	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func TestCoreProjectRepoSaveAndFindByID(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "Backend Service"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
	assert.Equal(t, "backend", found.Key())
	assert.Equal(t, "Backend Service", found.Name())
	assert.Equal(t, "//backend/...", found.TargetPattern())
	assert.Equal(t, "main", found.DefaultBranch())
}

func TestCoreProjectRepoFindByKey(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "frontend"), projecttest.Name(t, "Frontend App"), projecttest.TargetPattern(t, "//web/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByKey(ctx, testTenantID, "frontend")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestCoreProjectRepoFindByName(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "api"), projecttest.Name(t, "API Gateway"), projecttest.TargetPattern(t, "//api/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByName(ctx, testTenantID, "API Gateway")
	require.NoError(t, err)
	assert.Equal(t, project.ID(), found.ID())
}

func TestCoreProjectRepoFindByIDNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	_, err := repo.FindByID(context.Background(), testTenantID, mustGenerateProjectID(t))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestCoreProjectRepoFindByKeyNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	_, err := repo.FindByKey(context.Background(), testTenantID, "nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestCoreProjectRepoSaveWithLanguages(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "polyglot"), projecttest.Name(t, "Polyglot"), projecttest.TargetPattern(t, "//..."))
	require.NoError(t, err)

	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java, golang}, time.Now().UTC())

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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "gated"), projecttest.Name(t, "Gated Project"), projecttest.TargetPattern(t, "//gated/..."))
	require.NoError(t, err)
	project.EnforceGate(qualityGate, time.Now().UTC())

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

func TestCoreProjectRepoSaveUpdatesExisting(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "svc"), projecttest.Name(t, "Service V1"), projecttest.TargetPattern(t, "//svc/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	stored, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Retarget(projecttest.TargetPattern(t, "//svc/v2/..."), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, stored))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "Service V1", found.Name())
	assert.Equal(t, "//svc/v2/...", found.TargetPattern())
	assert.Equal(t, 2, found.Version())
}

func TestCoreProjectRepoDuplicateKeyConflict(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	p1, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "shared-key"), projecttest.Name(t, "Project One"), projecttest.TargetPattern(t, "//one/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, p1))

	p2, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "shared-key"), projecttest.Name(t, "Project Two"), projecttest.TargetPattern(t, "//two/..."))
	require.NoError(t, err)

	err = repo.Save(ctx, p2)
	require.ErrorIs(t, err, aggregates.ErrDuplicateProjectKey)
	assert.Equal(t, failure.Conflict, failure.Of(err))
}

func TestCoreProjectRepoSaveReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-cancel"), projecttest.Name(t, "Ctx Cancel"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = repo.Save(ctx, project)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "begin tx")
}

func TestCoreProjectRepoFindByIDReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-find"), projecttest.Name(t, "Ctx Find"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(cancelledCtx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "query project")
}

func TestCoreProjectRepoFindByKeyReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-key"), projecttest.Name(t, "Ctx Key"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByKey(cancelledCtx, testTenantID, "ctx-key")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "query project")
}

func TestCoreProjectRepoFindByNameReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-name"), projecttest.Name(t, "Ctx Name"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByName(cancelledCtx, testTenantID, "Ctx Name")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "query project")
}

func TestCoreProjectRepoFindByNameNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	_, err := repo.FindByName(context.Background(), testTenantID, "nonexistent-name")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedStrategyType(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "corrupt-strat"), projecttest.Name(t, "Corrupt Strategy"), projecttest.TargetPattern(t, "//corrupt/..."))
	require.NoError(t, err)
	project.EnforceGate(qualityGate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_quality_gate_rules SET strategy_type = 'garbage_type' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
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

			project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, "Bad Params"), projecttest.TargetPattern(t, "//bad/..."))
			require.NoError(t, err)
			project.EnforceGate(qualityGate, time.Now().UTC())
			require.NoError(t, repo.Save(ctx, project))

			_, err = testDB.ExecContext(ctx,
				"UPDATE project_quality_gate_rules SET strategy_params = '<<<invalid-json>>>' WHERE project_id = ?",
				project.ID().UUID())
			require.NoError(t, err)

			_, err = repo.FindByID(ctx, testTenantID, project.ID())
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "load quality gate")
		})
	}
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedSubtype(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bad-subtype"), projecttest.Name(t, "Bad Subtype"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	project.EnforceGate(qualityGate, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_quality_gate_rules SET subtype = 'invalid_subtype' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load quality gate")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedLanguage(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bad-lang"), projecttest.Name(t, "Bad Lang"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_languages SET language = '' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load languages")
}

func TestCoreProjectRepoFindReturnsErrorOnCancelledContextForLanguages(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-lang"), projecttest.Name(t, "Ctx Lang"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "lang-replace"), projecttest.Name(t, "Lang Replace"), projecttest.TargetPattern(t, "//lang/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java, golang}, time.Now().UTC())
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

	found.AdoptLanguages([]language.Language{python, typescript, rust}, time.Now().UTC())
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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "lang-clear"), projecttest.Name(t, "Lang Clear"), projecttest.TargetPattern(t, "//lang/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
	require.NoError(t, repo.Save(ctx, project))

	cleared, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	cleared.AdoptLanguages(nil, time.Now().UTC())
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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "qg-replace"), projecttest.Name(t, "QG Replace"), projecttest.TargetPattern(t, "//qg/..."))
	require.NoError(t, err)
	project.EnforceGate(gate1, time.Now().UTC())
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
	require.True(t, updated.EnforceGate(gate2, time.Now().UTC()))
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
	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "lang-fail"), projecttest.Name(t, "Lang Fail"), projecttest.TargetPattern(t, "//lang/..."))
	require.NoError(t, err)
	now := time.Now().UTC()
	project.AdoptLanguages([]language.Language{lang}, now)

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_languages ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_languages DROP COLUMN extra")
	})

	err = repo.Save(ctx, project)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "replace languages")
}

func TestCoreProjectRepoSaveReturnsErrorOnQualityGateInsertFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "qg-fail"), projecttest.Name(t, "QG Fail"), projecttest.TargetPattern(t, "//qg/..."))
	require.NoError(t, err)
	gate := zeroToleranceCodeQualityPolicy(t)
	project.EnforceGate(gate, time.Now().UTC())

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_quality_gate_rules ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_quality_gate_rules DROP COLUMN extra")
	})

	err = repo.Save(ctx, project)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "replace quality gate rules")
}

func TestCoreProjectRepoFindReturnsErrorOnLanguagesQueryFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "lang-query"), projecttest.Name(t, "Lang Query"), projecttest.TargetPattern(t, "//lang/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_languages RENAME TO project_languages_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_languages_corrupted RENAME TO project_languages")
	})

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load languages")
}

func TestCoreProjectRepoFindReturnsErrorOnQualityGateQueryFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "qg-query"), projecttest.Name(t, "QG Query"), projecttest.TargetPattern(t, "//qg/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_quality_gate_rules RENAME TO project_quality_gate_rules_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_quality_gate_rules_corrupted RENAME TO project_quality_gate_rules")
	})

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load quality gate")
}

func TestCoreProjectRepoSaveStoresANewProjectAtVersionOne(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "versioned"), projecttest.Name(t, "Versioned"), projecttest.TargetPattern(t, "//versioned/..."))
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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "twice"), projecttest.Name(t, "Twice"), projecttest.TargetPattern(t, "//twice/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	err = repo.Save(ctx, project)

	assert.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
}

func TestCoreProjectRepoSaveRejectsUpdatingAProjectThatWasNeverStored(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ghost"), projecttest.Name(t, "Ghost"), projecttest.TargetPattern(t, "//ghost/..."))
	require.NoError(t, err)
	stored, err := aggregates.ReconstituteProject(project.ID(), testTenantID, project.Key(), project.Name(), project.DefaultBranch(), project.Scope(), project.Tooling(), project.GatePolicy(), nil, 1)
	require.NoError(t, err)

	err = repo.Save(context.Background(), stored)

	assert.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
}

func TestCoreProjectRepoConcurrentChangesAreNotLost(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	created, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "race"), projecttest.Name(t, "Race"), projecttest.TargetPattern(t, "//race/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, created))

	gateEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	languageEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)

	gateEditor.EnforceGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC())
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	languageEditor.AdoptLanguages([]language.Language{golang}, time.Now().UTC())

	require.NoError(t, repo.Save(ctx, gateEditor))
	err = repo.Save(ctx, languageEditor)

	require.Error(t, err, "the second writer worked on a stale copy and must not overwrite the gate")
	require.ErrorIs(t, err, aggregates.ErrConcurrentUpdate)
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

	created, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "retry"), projecttest.Name(t, "Retry"), projecttest.TargetPattern(t, "//retry/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, created))
	gateEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	languageEditor, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	gateEditor.EnforceGate(zeroToleranceCodeQualityPolicy(t), time.Now().UTC())
	require.NoError(t, repo.Save(ctx, gateEditor))
	golang, err := language.NewLanguage("go")
	require.NoError(t, err)
	languageEditor.AdoptLanguages([]language.Language{golang}, time.Now().UTC())
	require.ErrorIs(t, repo.Save(ctx, languageEditor), aggregates.ErrConcurrentUpdate)

	reloaded, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	reloaded.AdoptLanguages([]language.Language{golang}, time.Now().UTC())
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
	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "conditions"), projecttest.Name(t, "Conditions"), projecttest.TargetPattern(t, "//c/..."))
	require.NoError(t, err)
	project.EnforceGate(policy, time.Now().UTC())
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

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "idempotent"), projecttest.Name(t, "Idempotent"), projecttest.TargetPattern(t, "//i/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	minResolved := 2
	minDelta := 0.0
	command, err := updatequalitygate.NewCommand(testTenantID.String(), project.ID().String(), gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype:  "coverage",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage, MinPercentage: &gateinput.MinPercentage{Min: 80}},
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

	assert.True(t, first.Changed)
	assert.False(t, second.Changed)
}
