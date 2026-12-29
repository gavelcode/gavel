package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func branchOf(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func coverageOf(t *testing.T, percent float64, files ...standing.FileCoverage) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, files)
	require.NoError(t, err)
	return coverage
}

func fileOf(t *testing.T, path string, covered, uncovered []int) standing.FileCoverage {
	t.Helper()
	file, err := standing.NewFileCoverage(path, covered, uncovered)
	require.NoError(t, err)
	return file
}

func seedBaseline(t *testing.T, repo *casefilepostgres.BaselineRepository, project projectagg.Project, branch string, first standing.Standing) {
	t.Helper()
	seeded, err := baseline.Seed(testTenantID, project.ID(), branchOf(t, branch), first)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), seeded))
}

func loadBaseline(t *testing.T, repo *casefilepostgres.BaselineRepository, project projectagg.Project, branch string) baseline.Baseline {
	t.Helper()
	found, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, branch))
	require.NoError(t, err)
	return found
}

func TestBaselineRepositoryRoundTrip(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	first := standing.New(casefiletest.KnownFindings([]string{"fp-2", "fp-1"}), standing.KnownViolations([]string{"arch-b", "arch-a"}), coverageOf(t, 85.5,
		fileOf(t, "pkg/a.go", []int{1, 2}, []int{3}),
		fileOf(t, "pkg/b.go", nil, nil),
	))

	seedBaseline(t, repo, project, "main", first)
	found := loadBaseline(t, repo, project, "main")

	assert.Equal(t, testTenantID, found.TenantID())
	assert.Equal(t, project.ID(), found.ProjectID())
	assert.Equal(t, "main", found.Branch().String())
	assert.Equal(t, 1, found.Version())
	assert.Equal(t, []string{"fp-1", "fp-2"}, found.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-a", "arch-b"}, found.Standing().ViolationIDs())
	percent, measured := found.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 85.5, percent, 0.001)
	files := found.Standing().Coverage().Files()
	require.Len(t, files, 2)
	assert.Equal(t, "pkg/a.go", files[0].Path())
	assert.Equal(t, []int{1, 2}, files[0].Covered())
	assert.Equal(t, []int{3}, files[0].Uncovered())
	assert.Equal(t, "pkg/b.go", files[1].Path())
}

func TestBaselineRepositoryRoundTripOfAnUnmeasuredBaselineWithoutViolations(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)

	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2"}), standing.UnknownViolations(), standing.Unmeasured()))
	found := loadBaseline(t, repo, project, "main")

	assert.Equal(t, []string{"fp-1", "fp-2"}, found.Standing().Fingerprints())
	assert.Empty(t, found.Standing().ViolationIDs())
	assert.False(t, found.Standing().Coverage().IsMeasured())
	assert.Empty(t, found.Standing().Coverage().Files())
}

func TestBaselineRepositoryKeepsTheColumnFormat(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-b", "fp-a"}), standing.KnownViolations([]string{"v-1"}), coverageOf(t, 50, fileOf(t, "pkg/a.go", []int{1}, nil))))

	var fingerprints, archIDs, byFile string
	var percent float64
	var version int
	require.NoError(t, testDB.QueryRowContext(context.Background(),
		"SELECT fingerprints, arch_ids, coverage_percent, coverage_by_file, version FROM project_baselines WHERE project_id = ? AND branch = ?",
		project.ID().UUID(), "main").Scan(&fingerprints, &archIDs, &percent, &byFile, &version))

	assert.JSONEq(t, `{"code_quality":["fp-a","fp-b"]}`, fingerprints)
	assert.JSONEq(t, `["v-1"]`, archIDs)
	assert.InDelta(t, 50, percent, 0.001)
	assert.JSONEq(t, `[{"file_path":"pkg/a.go","covered":[1]}]`, byFile)
	assert.Equal(t, 1, version)
}

func TestBaselineRepositoryStoresNoCoverageColumnsWhenUnmeasured(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured()))

	var percent *float64
	var byFile *string
	require.NoError(t, testDB.QueryRowContext(context.Background(),
		"SELECT coverage_percent, coverage_by_file FROM project_baselines WHERE project_id = ?", project.ID().UUID()).Scan(&percent, &byFile))

	assert.Nil(t, percent)
	assert.Nil(t, byFile)
}

func TestBaselineRepositoryFindReportsNotFound(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)

	_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestBaselineRepositoryReadsAreScopedByTenant(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured()))

	_, err := repo.FindByBranch(context.Background(), tenant.NewTenantID(uuid.New()), project.ID(), branchOf(t, "main"))

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestBaselineRepositorySeedingAnExistingBranchConflicts(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"first"}), standing.UnknownViolations(), standing.Unmeasured()))
	second, err := baseline.Seed(testTenantID, project.ID(), branchOf(t, "main"), standing.New(casefiletest.KnownFindings([]string{"second"}), standing.UnknownViolations(), standing.Unmeasured()))
	require.NoError(t, err)

	err = repo.Save(context.Background(), second)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, []string{"first"}, loadBaseline(t, repo, project, "main").Standing().Fingerprints())
}

func TestBaselineRepositoryUpdateBumpsTheVersion(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
	loaded := loadBaseline(t, repo, project, "main")

	loaded.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"fp-2"}), standing.KnownViolations([]string{"v-2"}), coverageOf(t, 70)), time.Time{}))
	require.NoError(t, repo.Save(context.Background(), loaded))

	reloaded := loadBaseline(t, repo, project, "main")
	assert.Equal(t, 2, reloaded.Version())
	assert.Equal(t, []string{"fp-2"}, reloaded.Standing().Fingerprints())
	assert.Equal(t, []string{"v-2"}, reloaded.Standing().ViolationIDs())
}

func TestBaselineRepositoryUpdateClearsCoverageWhenTheNewStandingHasNone(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), coverageOf(t, 70, fileOf(t, "a.go", []int{1}, nil))))
	loaded := loadBaseline(t, repo, project, "main")

	cleared, err := baseline.Reconstitute(loaded.TenantID(), loaded.ProjectID(), loaded.Branch(), standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}, loaded.Version())
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), cleared))

	reloaded := loadBaseline(t, repo, project, "main")
	assert.False(t, reloaded.Standing().Coverage().IsMeasured())
	assert.Empty(t, reloaded.Standing().Coverage().Files())
}

func TestBaselineRepositoryRejectsAnUpdateFromAStaleCopy(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
	first := loadBaseline(t, repo, project, "main")
	second := loadBaseline(t, repo, project, "main")

	first.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"from-first"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	second.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"from-second"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	require.NoError(t, repo.Save(context.Background(), first))
	err := repo.Save(context.Background(), second)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, []string{"from-first"}, loadBaseline(t, repo, project, "main").Standing().Fingerprints())
}

func TestBaselineRepositoryRejectsAnUpdateFromAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
	foreign, err := baseline.Reconstitute(tenant.NewTenantID(uuid.New()), project.ID(), branchOf(t, "main"), standing.New(casefiletest.KnownFindings([]string{"hijack"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}, 1)
	require.NoError(t, err)

	err = repo.Save(context.Background(), foreign)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, []string{"fp-1"}, loadBaseline(t, repo, project, "main").Standing().Fingerprints())
}

func TestBaselineRepositoryLetsOnlyOneOfManyConcurrentUpdatesWin(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-0"}), standing.UnknownViolations(), standing.Unmeasured()))

	const writers = 8
	copies := make([]baseline.Baseline, writers)
	for index := range copies {
		copies[index] = loadBaseline(t, repo, project, "main")
		copies[index].ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"writer-" + string(rune('a'+index))}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	}
	results := make([]error, writers)
	var group sync.WaitGroup
	for index := range copies {
		group.Add(1)
		go func() {
			defer group.Done()
			results[index] = repo.Save(context.Background(), copies[index])
		}()
	}
	group.Wait()

	succeeded := 0
	for _, result := range results {
		if result == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, result, baseline.ErrConcurrentUpdate)
	}
	assert.Equal(t, 1, succeeded)
	assert.Equal(t, 2, loadBaseline(t, repo, project, "main").Version())
}

func TestBaselinesOfDifferentBranchesSavedFromTwoCopiesBothSurvive(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)

	seedBaseline(t, repo, project, "branch-a", standing.New(casefiletest.KnownFindings([]string{"fp-a"}), standing.UnknownViolations(), standing.Unmeasured()))
	seedBaseline(t, repo, project, "branch-b", standing.New(casefiletest.KnownFindings([]string{"fp-b"}), standing.UnknownViolations(), standing.Unmeasured()))

	assert.Equal(t, []string{"fp-a"}, loadBaseline(t, repo, project, "branch-a").Standing().Fingerprints())
	assert.Equal(t, []string{"fp-b"}, loadBaseline(t, repo, project, "branch-b").Standing().Fingerprints())
}

func TestSavingABaselineKeepsTheGatePolicyChangedMeanwhile(t *testing.T) {
	testDB := setupDB(t)
	projects := projectpostgres.NewRepository(testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	ctx := context.Background()
	project := insertTestProject(t, testDB)
	editor, err := projects.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &editor, policy, time.Now())
	require.NoError(t, projects.Save(ctx, editor))

	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))

	reloaded, err := projects.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	assert.Len(t, reloaded.GatePolicy().Rules(), 1, "the gate policy changed meanwhile must survive a baseline save")
}

func TestSavingAProjectKeepsItsBaselines(t *testing.T) {
	testDB := setupDB(t)
	projects := projectpostgres.NewRepository(testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	ctx := context.Background()
	project := insertTestProject(t, testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
	seedBaseline(t, repo, project, "feature", standing.New(casefiletest.KnownFindings([]string{"fp-2"}), standing.UnknownViolations(), standing.Unmeasured()))

	stored, err := projects.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)
	moved, err := projectvo.NewBranch("develop")
	require.NoError(t, err)
	_, err = stored.FollowDefaultBranch(moved, time.Now())
	require.NoError(t, err)
	require.NoError(t, projects.Save(ctx, stored))

	assert.Equal(t, []string{"fp-1"}, loadBaseline(t, repo, project, "main").Standing().Fingerprints())
	assert.Equal(t, []string{"fp-2"}, loadBaseline(t, repo, project, "feature").Standing().Fingerprints())
}

func TestBaselineRepositoryFindFailsOnCorruptedFingerprints(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
	corrupt(t, testDB, project, "fingerprints = '[\"bad\"]'")

	_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal fingerprints")
}

func TestBaselineRepositoryFindFailsOnCorruptedViolations(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))
	corrupt(t, testDB, project, "arch_ids = '{\"bad\": true}'")

	_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal arch ids")
}

func TestBaselineRepositoryFindFailsOnCorruptedFileCoverage(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), coverageOf(t, 50, fileOf(t, "a.go", []int{1}, nil))))

	for _, broken := range []string{"'42'", `'[{"file_path":"","covered":[],"uncovered":[]}]'`} {
		corrupt(t, testDB, project, "coverage_by_file = "+broken)

		_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

		require.Error(t, err, broken)
		assert.Contains(t, err.Error(), "file coverage")
	}
}

func TestBaselineRepositoryFindFailsOnOutOfRangeCoverage(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), coverageOf(t, 50)))
	corrupt(t, testDB, project, "coverage_percent = 250")

	_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

	require.ErrorIs(t, err, standing.ErrInvalidStanding)
}

func TestBaselineRepositoryReportsStorageFailures(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	_, findErr := repo.FindByBranch(cancelled, testTenantID, project.ID(), branchOf(t, "main"))
	seeded, err := baseline.Seed(testTenantID, project.ID(), branchOf(t, "main"), standing.Standing{})
	require.NoError(t, err)
	saveErr := repo.Save(cancelled, seeded)

	require.Error(t, findErr)
	require.NotErrorIs(t, findErr, baseline.ErrBaselineNotFound)
	require.Error(t, saveErr)
	require.NotErrorIs(t, saveErr, baseline.ErrConcurrentUpdate)
}

func TestBaselineRepositorySaveFailsWhenTheTableRejectsTheRow(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	_, err := testDB.ExecContext(context.Background(), "ALTER TABLE project_baselines ADD COLUMN extra TEXT NOT NULL")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := testDB.ExecContext(context.Background(), "ALTER TABLE project_baselines DROP COLUMN extra")
		require.NoError(t, dropErr)
	})
	seeded, err := baseline.Seed(testTenantID, project.ID(), branchOf(t, "main"), plain([]string{"fp-1"}))
	require.NoError(t, err)

	err = repo.Save(context.Background(), seeded)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "save baseline")
	assert.NotErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestBaselineRepositoryFindFailsWhenTheTableIsMissing(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	_, err := testDB.ExecContext(context.Background(), "ALTER TABLE project_baselines RENAME TO project_baselines_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, renameErr := testDB.ExecContext(context.Background(), "ALTER TABLE project_baselines_corrupted RENAME TO project_baselines")
		require.NoError(t, renameErr)
	})

	_, err = repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "query baseline")
}

func plain(fingerprints []string) standing.Standing {
	return standing.New(casefiletest.KnownFindings(fingerprints), standing.UnknownViolations(), standing.Unmeasured())
}

func corrupt(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, assignment string) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(),
		"UPDATE project_baselines SET "+assignment+" WHERE project_id = ?", project.ID().UUID())
	require.NoError(t, err)
}

func storedArchIDs(t *testing.T, testDB *dbpkg.DB, project projectagg.Project) string {
	t.Helper()
	var archIDs string
	require.NoError(t, testDB.QueryRowContext(context.Background(),
		"SELECT arch_ids FROM project_baselines WHERE project_id = ?", project.ID().UUID()).Scan(&archIDs))
	return archIDs
}

func TestBaselineRepositoryRoundTripKeepsUnknownViolationsUnknown(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured()))

	found := loadBaseline(t, repo, project, "main")

	assert.JSONEq(t, `null`, storedArchIDs(t, testDB, project))
	assert.False(t, found.Standing().Violations().IsKnown())
}

func TestBaselineRepositoryRoundTripKeepsAnEmptyListOfViolationsKnown(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{}), standing.Unmeasured()))

	found := loadBaseline(t, repo, project, "main")

	assert.JSONEq(t, `[]`, storedArchIDs(t, testDB, project))
	assert.True(t, found.Standing().Violations().IsKnown())
	assert.Empty(t, found.Standing().ViolationIDs())
}

func TestBaselineRepositoryReadsARawNullRowAsUnknownViolations(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))
	corrupt(t, testDB, project, "arch_ids = 'null'")

	found := loadBaseline(t, repo, project, "main")

	assert.False(t, found.Standing().Violations().IsKnown())
}

func TestBaselineRepositoryReadsARawEmptyArrayRowAsKnownViolations(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured()))
	corrupt(t, testDB, project, "arch_ids = '[]'")

	found := loadBaseline(t, repo, project, "main")

	assert.True(t, found.Standing().Violations().IsKnown())
	assert.Empty(t, found.Standing().ViolationIDs())
}

func TestBaselineRepositoryContract(t *testing.T) {
	casefiletest.VerifyBaselineRepositoryContract(t, func(t *testing.T) casefiletest.BaselineSubject {
		t.Helper()
		testDB := setupDB(t)
		project := insertTestProject(t, testDB)
		return casefiletest.BaselineSubject{Repository: casefilepostgres.NewBaselineRepository(testDB), TenantID: testTenantID, ProjectID: project.ID(), Branch: "main"}
	})
}

func TestBaselineRepositoryKeepsFindingsBySubtype(t *testing.T) {
	casefiletest.VerifyBaselineFindingsBySubtype(t, func(t *testing.T) casefiletest.BaselineSubject {
		t.Helper()
		testDB := setupDB(t)
		project := insertTestProject(t, testDB)
		return casefiletest.BaselineSubject{Repository: casefilepostgres.NewBaselineRepository(testDB), TenantID: testTenantID, ProjectID: project.ID(), Branch: "main"}
	})
}

func TestBaselineRepositoryFindFailsOnAFingerprintsSubtypeThatIsNotValid(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", plain([]string{"fp-1"}))
	for _, stored := range []string{`{"nonsense": ["a"]}`, `{"architecture": ["a"]}`} {
		corrupt(t, testDB, project, "fingerprints = '"+stored+"'")

		_, err := repo.FindByBranch(context.Background(), testTenantID, project.ID(), branchOf(t, "main"))

		require.Error(t, err, stored)
	}
}

func TestBaselineRepositoryStoresUnknownFindingsAsAnEmptyObjectAndFilesBySubtype(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	seedBaseline(t, repo, project, "main", standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"v"}), standing.Unmeasured()))
	seedBaseline(t, repo, project, "dev", standing.New(casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: nil, evidence.SubtypeSAST: {"s1"}}), standing.UnknownViolations(), standing.Unmeasured()))

	stored := func(branch string) string {
		var fingerprints string
		require.NoError(t, testDB.QueryRowContext(context.Background(),
			"SELECT fingerprints FROM project_baselines WHERE project_id = ? AND branch = ?", project.ID().UUID(), branch).Scan(&fingerprints))
		return fingerprints
	}

	assert.JSONEq(t, `{}`, stored("main"))
	assert.JSONEq(t, `{"code_quality":[],"sast":["s1"]}`, stored("dev"))
	assert.False(t, loadBaseline(t, repo, project, "main").Standing().Findings().IsKnown())
}

func TestBaselineRepositoryKeepsTheScopeTheCoverageWasMeasuredOver(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)
	pattern, err := projectvo.NewTargetPattern("//core/...")
	require.NoError(t, err)
	exclude, err := projectvo.NewTargetPattern("//core/gen/...")
	require.NoError(t, err)
	scope, err := projectvo.NewScope(pattern, []projectvo.TargetPattern{exclude})
	require.NoError(t, err)

	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), coverageOf(t, 50).MeasuredOver(scope)))
	found := loadBaseline(t, repo, project, "main")

	read, known := found.Standing().Coverage().Scope()
	require.True(t, known)
	assert.True(t, scope.Equal(read))
}

func TestBaselineRepositoryReadsACoverageStoredWithoutScope(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewBaselineRepository(testDB)

	seedBaseline(t, repo, project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.UnknownViolations(), coverageOf(t, 50)))
	found := loadBaseline(t, repo, project, "main")

	_, known := found.Standing().Coverage().Scope()
	assert.False(t, known)
}
