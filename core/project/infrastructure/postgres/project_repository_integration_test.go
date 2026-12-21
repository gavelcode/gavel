package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), []language.Language{java, golang},
		project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)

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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil, qualityGate, nil, nil,
	)
	require.NoError(t, err)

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

func TestCoreProjectRepoSaveOverwritesExisting(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "svc"), projecttest.Name(t, "Service V1"), projecttest.TargetPattern(t, "//svc/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	updated, err := aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), "Service V2", "//svc/v2/...",
		project.DefaultBranch(), nil, project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, updated))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Equal(t, "Service V2", found.Name())
	assert.Equal(t, "//svc/v2/...", found.TargetPattern())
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
	assert.Error(t, err)
}

func TestCoreProjectRepoBaselineRoundTrip(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-test"), projecttest.Name(t, "Baseline Test"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)

	cov := 85.5
	project.UpdateBaseline("main", []string{"fp-2", "fp-1"}, []string{"arch-b", "arch-a"}, &cov, nil)
	project.UpdateBaseline("develop", []string{"fp-3"}, nil, nil, nil)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	assert.Equal(t, []string{"fp-1", "fp-2"}, mainBL.Fingerprints())
	assert.Equal(t, []string{"arch-a", "arch-b"}, mainBL.ArchIDs())
	require.NotNil(t, mainBL.CoveragePercent())
	assert.InDelta(t, 85.5, *mainBL.CoveragePercent(), 0.01)
	assert.True(t, mainBL.HasPrevious())

	devBL := found.Baseline("develop")
	assert.Equal(t, []string{"fp-3"}, devBL.Fingerprints())
	assert.True(t, devBL.HasPrevious())

	featureBL := found.Baseline("feature")
	assert.True(t, featureBL.HasPrevious(), "unknown branch falls back to default-branch baseline")
	assert.Equal(t, []string{"fp-1", "fp-2"}, featureBL.Fingerprints())
}

func TestCoreProjectRepoBaselineUpdateReplacesExisting(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-update"), projecttest.Name(t, "BL Update"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)

	cov1 := 70.0
	project.UpdateBaseline("main", []string{"fp-old"}, nil, &cov1, nil)
	require.NoError(t, repo.Save(ctx, project))

	loaded, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	cov2 := 90.0
	loaded.UpdateBaseline("main", []string{"fp-new-1", "fp-new-2"}, []string{"arch-1"}, &cov2, nil)
	require.NoError(t, repo.Save(ctx, loaded))

	reloaded, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := reloaded.Baseline("main")
	assert.Equal(t, []string{"fp-new-1", "fp-new-2"}, mainBL.Fingerprints())
	assert.Equal(t, []string{"arch-1"}, mainBL.ArchIDs())
	require.NotNil(t, mainBL.CoveragePercent())
	assert.InDelta(t, 90.0, *mainBL.CoveragePercent(), 0.01)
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil, qualityGate, nil, nil,
	)
	require.NoError(t, err)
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
			project, err = aggregates.ReconstituteProject(
				project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
				project.DefaultBranch(), nil, qualityGate, nil, nil,
			)
			require.NoError(t, err)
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil, qualityGate, nil, nil,
	)
	require.NoError(t, err)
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), []language.Language{java}, project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_languages SET language = '' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load languages")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedBaselineFingerprints(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bad-bl-fp"), projecttest.Name(t, "Bad BL FP"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	project.UpdateBaseline("main", []string{"fp-1"}, nil, nil, nil)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_baselines SET fingerprints = '{\"bad\": true}' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal fingerprints")
}

func TestCoreProjectRepoFindReturnsErrorOnCorruptedBaselineArchIDs(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bad-bl-arch"), projecttest.Name(t, "Bad BL Arch"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	project.UpdateBaseline("main", []string{"fp-1"}, []string{"arch-1"}, nil, nil)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE project_baselines SET arch_ids = '{\"bad\": true}' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal arch ids")
}

func TestCoreProjectRepoFindReturnsErrorOnCancelledContextForLanguages(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "ctx-lang"), projecttest.Name(t, "Ctx Lang"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), []language.Language{java}, project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(cancelledCtx, testTenantID, project.ID())
	assert.Error(t, err)
}

func TestCoreProjectRepoBaselineNilCoverageRoundTrip(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "nil-cov"), projecttest.Name(t, "Nil Cov"), projecttest.TargetPattern(t, "//nil/..."))
	require.NoError(t, err)
	project.UpdateBaseline("main", []string{"fp-1"}, []string{"arch-1"}, nil, nil)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	assert.Nil(t, mainBL.CoveragePercent())
	assert.Equal(t, []string{"fp-1"}, mainBL.Fingerprints())
	assert.Equal(t, []string{"arch-1"}, mainBL.ArchIDs())
}

func TestCoreProjectRepoBaselineFileCoverageRoundTrip(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "fc-test"), projecttest.Name(t, "FC Test"), projecttest.TargetPattern(t, "//fc/..."))
	require.NoError(t, err)

	entry1, err := valueobjects.NewFileCoverageEntry("pkg/a.go", []int{1, 2, 3}, []int{4, 5})
	require.NoError(t, err)
	entry2, err := valueobjects.NewFileCoverageEntry("pkg/b.go", []int{10, 20}, nil)
	require.NoError(t, err)

	cov := 75.0
	project.UpdateBaseline("main", []string{"fp-1"}, nil, &cov, []valueobjects.FileCoverageEntry{entry1, entry2})
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	require.NotNil(t, mainBL.CoveragePercent())
	assert.InDelta(t, 75.0, *mainBL.CoveragePercent(), 0.01)

	fileCoverage := mainBL.FileCoverage()
	require.Len(t, fileCoverage, 2)
	assert.Equal(t, "pkg/a.go", fileCoverage[0].FilePath())
	assert.Equal(t, []int{1, 2, 3}, fileCoverage[0].Covered())
	assert.Equal(t, []int{4, 5}, fileCoverage[0].Uncovered())
	assert.Equal(t, "pkg/b.go", fileCoverage[1].FilePath())
	assert.Equal(t, []int{10, 20}, fileCoverage[1].Covered())
	assert.Nil(t, fileCoverage[1].Uncovered())
}

func TestCoreProjectRepoBaselineNilFileCoverageRoundTrip(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "no-fc"), projecttest.Name(t, "No FC"), projecttest.TargetPattern(t, "//no/..."))
	require.NoError(t, err)

	cov := 50.0
	project.UpdateBaseline("main", []string{"fp-1"}, nil, &cov, nil)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	assert.Nil(t, mainBL.FileCoverage())
	require.NotNil(t, mainBL.CoveragePercent())
	assert.InDelta(t, 50.0, *mainBL.CoveragePercent(), 0.01)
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), []language.Language{java, golang},
		project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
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

	updated, err := aggregates.ReconstituteProject(
		found.ID(), testTenantID, found.Key(), found.Name(), found.TargetPattern(),
		found.DefaultBranch(), []language.Language{python, typescript, rust},
		found.GatePolicy(), nil, found.Baselines(),
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, updated))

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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), []language.Language{java},
		project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	cleared, err := aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil,
		project.GatePolicy(), nil, nil,
	)
	require.NoError(t, err)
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
	project, err = aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil, gate1, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	gate2 := mustPolicy(t,
		mustRule(t, "sast", gatepolicy.StrategyCountBySeverity,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 2),
			gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 3)),
		mustRule(t, "coverage", gatepolicy.StrategyMinPercentage,
			gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 75)),
	)

	updated, err := aggregates.ReconstituteProject(
		project.ID(), testTenantID, project.Key(), project.Name(), project.TargetPattern(),
		project.DefaultBranch(), nil, gate2, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, updated))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	rules := found.GatePolicy().Rules()
	require.Len(t, rules, 2, "old rule should be replaced, not appended")

	assert.True(t, gate2.Equal(found.GatePolicy()))
	assert.Equal(t, "sast", rules[0].Subtype())
	assert.Equal(t, "coverage", rules[1].Subtype())
}

func TestCoreProjectRepoBaselineEmptyArchIDs(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-no-arch"), projecttest.Name(t, "BL No Arch"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)
	project.UpdateBaseline("main", []string{"fp-1", "fp-2"}, nil, nil, nil)
	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	assert.Equal(t, []string{"fp-1", "fp-2"}, mainBL.Fingerprints())
	assert.Nil(t, mainBL.ArchIDs())
	assert.Nil(t, mainBL.CoveragePercent())
	assert.True(t, mainBL.HasPrevious())
}

func TestCoreProjectRepoBaselineMultipleBranches(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-multi"), projecttest.Name(t, "BL Multi"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)

	cov1 := 80.0
	cov2 := 95.0
	project.UpdateBaseline("main", []string{"fp-a", "fp-b"}, []string{"arch-x"}, &cov1, nil)
	project.UpdateBaseline("develop", []string{"fp-c"}, []string{"arch-y", "arch-z"}, &cov2, nil)
	project.UpdateBaseline("release", []string{"fp-d"}, nil, nil, nil)

	require.NoError(t, repo.Save(ctx, project))

	found, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	mainBL := found.Baseline("main")
	assert.Equal(t, []string{"fp-a", "fp-b"}, mainBL.Fingerprints())
	assert.Equal(t, []string{"arch-x"}, mainBL.ArchIDs())
	require.NotNil(t, mainBL.CoveragePercent())
	assert.InDelta(t, 80.0, *mainBL.CoveragePercent(), 0.01)

	devBL := found.Baseline("develop")
	assert.Equal(t, []string{"fp-c"}, devBL.Fingerprints())
	assert.Equal(t, []string{"arch-y", "arch-z"}, devBL.ArchIDs())
	require.NotNil(t, devBL.CoveragePercent())
	assert.InDelta(t, 95.0, *devBL.CoveragePercent(), 0.01)

	relBL := found.Baseline("release")
	assert.Equal(t, []string{"fp-d"}, relBL.Fingerprints())
	assert.Nil(t, relBL.ArchIDs())
	assert.Nil(t, relBL.CoveragePercent())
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
	project.UpdateLanguages([]language.Language{lang}, now)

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
	project.UpdateGatePolicy(gate, time.Now().UTC())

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

func TestCoreProjectRepoSaveReturnsErrorOnBaselineInsertFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-fail"), projecttest.Name(t, "BL Fail"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)
	project.UpdateBaseline("main", []string{"fp-1"}, nil, nil, nil)

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_baselines ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_baselines DROP COLUMN extra")
	})

	err = repo.Save(ctx, project)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "replace baselines")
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

func TestCoreProjectRepoFindReturnsErrorOnBaselinesQueryFailure(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bl-query"), projecttest.Name(t, "BL Query"), projecttest.TargetPattern(t, "//bl/..."))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"ALTER TABLE project_baselines RENAME TO project_baselines_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE project_baselines_corrupted RENAME TO project_baselines")
	})

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load baselines")
}

func TestCoreProjectRepoFindReturnsErrorOnCoverageByFile(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "bad-fc"), projecttest.Name(t, "Bad FC"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	entry, err := valueobjects.NewFileCoverageEntry("pkg/a.go", []int{1}, nil)
	require.NoError(t, err)
	cov := 50.0
	project.UpdateBaseline("main", []string{"fp-1"}, nil, &cov, []valueobjects.FileCoverageEntry{entry})
	require.NoError(t, repo.Save(ctx, project))

	_, err = database.ExecContext(ctx,
		"UPDATE project_baselines SET coverage_by_file = '42' WHERE project_id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "file coverage")
}

func TestCoreProjectRepoFindReturnsErrorOnInvalidFileCoverageEntry(t *testing.T) {
	database := setupDB(t)
	repo := projectpostgres.NewRepository(database)
	ctx := context.Background()

	project, err := aggregates.NewProject(testTenantID, projecttest.Key(t, "empty-fp"), projecttest.Name(t, "Empty FP"), projecttest.TargetPattern(t, "//empty/..."))
	require.NoError(t, err)
	entry, err := valueobjects.NewFileCoverageEntry("pkg/a.go", []int{1}, nil)
	require.NoError(t, err)
	cov := 50.0
	project.UpdateBaseline("main", []string{"fp-1"}, nil, &cov, []valueobjects.FileCoverageEntry{entry})
	require.NoError(t, repo.Save(ctx, project))

	_, err = database.ExecContext(ctx,
		`UPDATE project_baselines SET coverage_by_file = '[{"file_path":"","covered":[],"uncovered":[]}]' WHERE project_id = ?`,
		project.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, testTenantID, project.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "file coverage")
}
