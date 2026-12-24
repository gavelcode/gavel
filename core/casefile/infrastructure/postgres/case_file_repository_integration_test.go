package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

func TestCaseFileRepoSaveAndFindByID(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	startedAt := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)
	caseFile := newCaseFileAt(t, project.ID(), "abc123", "main", startedAt)
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Equal(t, caseFile.ID(), found.ID())
	assert.Equal(t, project.ID(), found.ProjectID())
	assert.Equal(t, "abc123", found.CommitSHA().String())
	assert.Equal(t, "main", found.Branch().String())
	assert.Equal(t, startedAt, found.StartedAt())
}

func TestCaseFileRepoRoundTripPreservesAbsolute(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newCaseFileAt(t, project.ID(), "fresh123", "main", time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC), casefileagg.Absolute())
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.True(t, found.IsAbsolute())

	cf2 := newCaseFileAt(t, project.ID(), "normal456", "main", time.Date(2024, 6, 15, 11, 30, 0, 0, time.UTC))
	require.NoError(t, repo.Save(ctx, cf2))

	found2, err := repo.FindByID(ctx, testTenantID, cf2.ID())
	require.NoError(t, err)
	assert.False(t, found2.IsAbsolute())
}

func TestCaseFileRepoFindByIDNotFound(t *testing.T) {
	db := setupDB(t)
	repo := casefilepostgres.NewRepository(db)

	id := valueobjects.NewCaseFileID(uuid.New())

	_, err := repo.FindByID(context.Background(), testTenantID, id)
	assert.Error(t, err)
	assert.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
}

func TestCaseFileRepoSaveWithFindingsEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)

	loadedEv := found.Evidences()[0]
	assert.Equal(t, evidence.SubtypeCodeQuality, loadedEv.Subtype())
	assert.Equal(t, "pmd", loadedEv.Source())

	fc, ok := loadedEv.Content().(finding.Content)
	require.True(t, ok)
	require.Len(t, fc.Findings(), 2)

	findings := fc.Findings()
	toolSet := map[string]bool{findings[0].Tool(): true, findings[1].Tool(): true}
	assert.True(t, toolSet["pmd"])
	assert.True(t, toolSet["spotbugs"])
}

func TestCaseFileRepoSaveWithCoverageEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newCoverageEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)

	loadedEv := found.Evidences()[0]
	assert.Equal(t, evidence.SubtypeCoverage, loadedEv.Subtype())

	covContent, ok := loadedEv.Content().(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, 100, covContent.TotalLines())
	assert.Equal(t, 80, covContent.CoveredLines())
	require.Len(t, covContent.ByLanguage(), 1)
	assert.Equal(t, "java", covContent.ByLanguage()[0].Language().String())
	assert.Equal(t, 100, covContent.ByLanguage()[0].TotalLines())
	assert.Equal(t, 80, covContent.ByLanguage()[0].CoveredLines())
}

func TestCaseFileRepoSaveWithArchitectureEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newArchitectureEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)

	loadedEv := found.Evidences()[0]
	assert.Equal(t, evidence.SubtypeArchitecture, loadedEv.Subtype())

	ac, ok := loadedEv.Content().(architecture.Content)
	require.True(t, ok)
	require.Len(t, ac.Violations(), 2)
	assert.Equal(t, "no-domain-to-infra", ac.Violations()[0].Rule())
	assert.Equal(t, "domain.user", ac.Violations()[0].SourcePkg())
	assert.Equal(t, "infra.db", ac.Violations()[0].TargetPkg())
}

func TestCaseFileRepoSaveWithToolExecutionEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newToolExecutionEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)

	loadedEv := found.Evidences()[0]
	assert.Equal(t, evidence.SubtypeToolExecution, loadedEv.Subtype())

	tec, ok := loadedEv.Content().(toolexecution.Content)
	require.True(t, ok)
	require.Len(t, tec.Failures(), 2)

	byTool := map[string]string{}
	for _, failed := range tec.Failures() {
		byTool[failed.Tool()] = failed.Reason()
	}
	assert.Equal(t, "exit code 1: analyzer crashed", byTool["pmd"])
	assert.Equal(t, "timed out after 300s", byTool["spotbugs"])
}

func TestCaseFileRepoSaveWithNewCodeCoverageEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newNewCodeCoverageEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)

	loadedEv := found.Evidences()[0]
	assert.Equal(t, evidence.SubtypeNewCodeCoverage, loadedEv.Subtype())

	ncc, ok := loadedEv.Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, 45, ncc.CoveredLines())
	assert.Equal(t, 50, ncc.CoverableLines())
}

func TestCaseFileRepoKeepsTheFilesThatNewCodeCoverageDidNotMeasure(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	patch, err := coverage.NewPatchContent(0, 12, coverage.NotMeasured("core/b.go", "core/a.go"))
	require.NoError(t, err)
	unmeasured, err := evidence.NewEvidence(evidence.SubtypeNewCodeCoverage, "gavel", patch, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(unmeasured, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded, ok := found.Evidences()[0].Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, []string{"core/a.go", "core/b.go"}, loaded.UnmeasuredFiles())
	assert.Equal(t, 12, loaded.CoverableLines())
}

func TestCaseFileRepoLoadsNewCodeCoverageStoredWithoutAFileList(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(newNewCodeCoverageEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded, ok := found.Evidences()[0].Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Empty(t, loaded.UnmeasuredFiles())
}

func TestCaseFileRepoSaveWithVerdict(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	evaluatedAt := time.Date(2024, 6, 15, 11, 0, 0, 0, time.UTC)
	verdict := newTestVerdict(t)

	caseFile := newCaseFileAt(t, project.ID(), "abc123", "main", time.Date(2024, 6, 15, 10, 0, 0, 0, time.UTC))

	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	reconstituted, err := judgedCaseFile(t, repo, caseFile, verdict)
	require.NoError(t, err)
	_ = evaluatedAt

	require.NoError(t, repo.Save(ctx, reconstituted))

	found, err := repo.FindByID(ctx, testTenantID, reconstituted.ID())
	require.NoError(t, err)

	loadedVerdict, ok := found.Verdict()
	require.True(t, ok)
	assert.Equal(t, "fail", loadedVerdict.Outcome().String())
	require.Len(t, loadedVerdict.Rulings(), 2)
	assert.True(t, loadedVerdict.Rulings()[0].Passed())
	assert.False(t, loadedVerdict.Rulings()[1].Passed())
	assert.Equal(t, "code_quality", loadedVerdict.Rulings()[0].Subtype().String())
	assert.Equal(t, "coverage", loadedVerdict.Rulings()[1].Subtype().String())
}

func TestCaseFileRepoSaveUpdatesExisting(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := savedCaseFile(t, repo, project, "abc123")

	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Len(t, found.Evidences(), 1)
}

func TestCaseFileRepoSaveIsIdempotentForFindings(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, found.Evidences(), 1)
	fc, matched := found.Evidences()[0].Content().(finding.Content)
	require.True(t, matched)
	require.Len(t, fc.Findings(), 2)

	require.NoError(t, repo.Save(ctx, found))

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, reloaded.Evidences(), 1)
	fc2, ok := reloaded.Evidences()[0].Content().(finding.Content)
	require.True(t, ok)
	assert.Len(t, fc2.Findings(), 2, "findings must not duplicate on re-save")
}

func TestCaseFileRepoSaveIsIdempotentForArchViolations(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newArchitectureEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, caseFile))
	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, found))

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, reloaded.Evidences(), 1)
	ac, ok := reloaded.Evidences()[0].Content().(architecture.Content)
	require.True(t, ok)
	assert.Len(t, ac.Violations(), 2, "arch violations must not duplicate on re-save")
}

func TestCaseFileRepoSaveIsIdempotentForCoverageByLanguage(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newCoverageEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, caseFile))
	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.NoError(t, repo.Save(ctx, found))

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, reloaded.Evidences(), 1)
	cc, ok := reloaded.Evidences()[0].Content().(coverage.Content)
	require.True(t, ok)
	assert.Len(t, cc.ByLanguage(), 1, "coverage by language must not duplicate on re-save")
}

func TestCaseFileRepoSaveWithNewEvidencePreservesExistingFindings(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	loaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	covEv := newCoverageEvidence(t)
	require.NoError(t, loaded.AddEvidence(covEv, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, loaded))

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.Len(t, reloaded.Evidences(), 2)

	for _, e := range reloaded.Evidences() {
		if fc, ok := e.Content().(finding.Content); ok {
			assert.Len(t, fc.Findings(), 2, "findings must not duplicate when adding new evidence")
		}
	}
}

func TestCaseFileRepoSaveReplacesExistingForSameCommit(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	first := newTestCaseFile(t, project.ID(), "same-commit", "main")
	require.NoError(t, repo.Save(ctx, first))

	second := newTestCaseFile(t, project.ID(), "same-commit", "main")
	require.NotEqual(t, first.ID(), second.ID(), "precondition: different UUIDs")
	require.NoError(t, repo.Save(ctx, second), "saving a new casefile for the same project+commit must not fail")

	_, err := repo.FindByID(ctx, testTenantID, first.ID())
	assert.Error(t, err, "old casefile should no longer exist")

	found, err := repo.FindByID(ctx, testTenantID, second.ID())
	require.NoError(t, err)
	assert.Equal(t, "same-commit", found.CommitSHA().String())
}

func TestCaseFileRepoSaveReplacesExistingWithFindings(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()

	first := newTestCaseFile(t, project.ID(), "same-commit", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, first.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, first))

	second := newTestCaseFile(t, project.ID(), "same-commit", "main")
	require.NoError(t, repo.Save(ctx, second), "replacing a casefile that has findings must not fail")

	found, err := repo.FindByID(ctx, testTenantID, second.ID())
	require.NoError(t, err)
	assert.Equal(t, "same-commit", found.CommitSHA().String())
}

func TestCaseFileRepoWriteDeltaStoresTheCounters(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	cfFinder := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, repo.Save(ctx, caseFile))

	counters := finalize.Counters{
		NewCount:      5,
		ExistingCount: 3,
		ResolvedCount: 2,
	}
	require.NoError(t, repo.WriteDelta(ctx, caseFile.ID().String(), counters, nil))

	detail, err := cfFinder.GetByID(ctx, testTenantID, caseFile.ID().String())
	require.NoError(t, err)
	assert.Equal(t, 5, detail.NewFindings)
	assert.Equal(t, 3, detail.ExistingFindings)
	assert.Equal(t, 2, detail.ResolvedFindings)
}

func savedCaseFile(t *testing.T, repo *casefilepostgres.Repository, project projectagg.Project, commitSHA string) casefileagg.CaseFile {
	t.Helper()
	created := newTestCaseFile(t, project.ID(), commitSHA, "main")
	require.NoError(t, repo.Save(context.Background(), created))
	loaded, err := repo.FindByID(context.Background(), testTenantID, created.ID())
	require.NoError(t, err)
	return loaded
}

func TestCaseFileRepoVersionAdvancesOnEachSave(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()

	caseFile := savedCaseFile(t, repo, project, "versions")
	assert.Equal(t, 1, caseFile.Version())
	require.NoError(t, repo.Save(ctx, caseFile))

	again, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, again.Version())
}

func TestCaseFileRepoSaveRejectsAStaleCopy(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	first := savedCaseFile(t, repo, project, "stale")
	second, err := repo.FindByID(ctx, testTenantID, first.ID())
	require.NoError(t, err)
	require.NoError(t, first.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	require.NoError(t, second.AddEvidence(newCoverageEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, first))

	err = repo.Save(ctx, second)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	stored, err := repo.FindByID(ctx, testTenantID, first.ID())
	require.NoError(t, err)
	require.Len(t, stored.Evidences(), 1)
	assert.Equal(t, evidence.SubtypeCodeQuality, stored.Evidences()[0].Subtype())
}

func TestCaseFileRepoSaveRejectsANewCaseFileThatAlreadyExists(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	created := newTestCaseFile(t, project.ID(), "twice", "main")
	require.NoError(t, repo.Save(ctx, created))

	err := repo.Save(ctx, created)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
}

func TestCaseFileRepoLateSaveDoesNotDeleteTheNewerCaseFileOfTheCommit(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	older := savedCaseFile(t, repo, project, "same-commit")
	newer := newTestCaseFile(t, project.ID(), "same-commit", "main")
	require.NoError(t, repo.Save(ctx, newer))

	err := repo.Save(ctx, older)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	_, err = repo.FindByID(ctx, testTenantID, newer.ID())
	require.NoError(t, err, "the newer case file must survive")
	_, err = repo.FindByID(ctx, testTenantID, older.ID())
	assert.Error(t, err, "the replaced case file stays replaced")
}

func TestCaseFileRepoSavingAnExistingCaseFileKeepsTheOthersOfTheProject(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	first := savedCaseFile(t, repo, project, "commit-a")
	other := savedCaseFile(t, repo, project, "commit-b")

	require.NoError(t, repo.Save(ctx, first))

	_, err := repo.FindByID(ctx, testTenantID, other.ID())
	assert.NoError(t, err)
}

func TestCaseFileRepoSimultaneousCreationsForTheSameCommitConflict(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	const racers = 6
	files := make([]casefileagg.CaseFile, racers)
	for index := range files {
		files[index] = newTestCaseFile(t, project.ID(), "race", "main")
	}

	errs := make([]error, racers)
	var uploads sync.WaitGroup
	for i := range files {
		uploads.Add(1)
		go func() {
			defer uploads.Done()
			errs[i] = repo.Save(ctx, files[i])
		}()
	}
	uploads.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	}
	assert.GreaterOrEqual(t, succeeded, 1)
	var stored int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM casefiles WHERE project_id = ? AND commit_sha = 'race'", project.ID().UUID()).Scan(&stored))
	assert.Equal(t, 1, stored)
}

func findingsDTO(prefix string, count int) evidencedto.Evidence {
	items := make([]evidencedto.Finding, 0, count)
	for i := range count {
		items = append(items, evidencedto.Finding{
			Tool: "pmd", RuleID: "r", Severity: "warning", FilePath: "f.go", Line: i + 1,
			Message: "m", FingerprintID: fmt.Sprintf("%s-%d", prefix, i),
		})
	}
	return evidencedto.Evidence{Subtype: "code_quality", Source: prefix, CollectedAt: time.Now().UTC(), Findings: items}
}

func TestConcurrentEvidenceUploadsKeepEveryFindingAndTheTotal(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	created := savedCaseFile(t, repo, project, "uploads")
	handler := ingestevidence.NewHandler(repo)

	var uploads sync.WaitGroup
	errs := make([]error, 2)
	for index, dto := range []evidencedto.Evidence{findingsDTO("a", 3), findingsDTO("b", 4)} {
		cmd, err := ingestevidence.NewCommand(testTenantID.String(), created.ID().String(), []evidencedto.Evidence{dto})
		require.NoError(t, err)
		uploads.Add(1)
		go func() {
			defer uploads.Done()
			_, errs[index] = handler.Execute(ctx, cmd)
		}()
	}
	uploads.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	var total, stored int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT total_findings FROM casefiles WHERE id = ?", created.ID().UUID()).Scan(&total))
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM findings WHERE casefile_id = ?", created.ID().UUID()).Scan(&stored))
	assert.Equal(t, 7, total)
	assert.Equal(t, 7, stored)
}

func TestCaseFileRepoEvidenceIdOfAnotherCaseFileIsRejectedAndStealsNothing(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	owner := savedCaseFile(t, repo, project, "owner")
	thief := savedCaseFile(t, repo, project, "thief")
	shared := newFindingsEvidence(t)
	require.NoError(t, owner.AddEvidence(shared, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, owner))
	require.NoError(t, thief.AddEvidence(shared, time.Now().UTC()))

	err := repo.Save(ctx, thief)

	require.ErrorIs(t, err, casefileagg.ErrEvidenceTaken)
	var ownerFindings, thiefFindings, thiefEvidences int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM findings WHERE casefile_id = ?", owner.ID().UUID()).Scan(&ownerFindings))
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM findings WHERE casefile_id = ?", thief.ID().UUID()).Scan(&thiefFindings))
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM evidences WHERE casefile_id = ?", thief.ID().UUID()).Scan(&thiefEvidences))
	assert.Equal(t, 2, ownerFindings)
	assert.Equal(t, 0, thiefFindings)
	assert.Equal(t, 0, thiefEvidences)
}

func TestCaseFileRepoSavingTheSameEvidenceAgainChangesNothing(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	ctx := context.Background()
	caseFile := savedCaseFile(t, repo, project, "idempotent")
	shared := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(shared, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))
	again, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.NoError(t, again.AddEvidence(shared, time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, again))

	var findings int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM findings WHERE casefile_id = ?", caseFile.ID().UUID()).Scan(&findings))
	assert.Equal(t, 2, findings)
}

func findingStatuses(t *testing.T, conn *dbpkg.DB, caseFileID string) map[string]string {
	t.Helper()
	rows, err := conn.QueryContext(context.Background(), "SELECT fingerprint, status FROM findings WHERE casefile_id = ?", caseFileID)
	require.NoError(t, err)
	statuses := map[string]string{}
	for rows.Next() {
		var fingerprint, status string
		require.NoError(t, rows.Scan(&fingerprint, &status))
		statuses[fingerprint] = status
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	return statuses
}

func savedWithFindings(t *testing.T, repo *casefilepostgres.Repository, project projectagg.Project, commitSHA string) casefileagg.CaseFile {
	t.Helper()
	caseFile := newTestCaseFile(t, project.ID(), commitSHA, "main")
	require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(context.Background(), caseFile))
	return caseFile
}

func TestCaseFileRepoWriteDeltaMarksTheFindingsThatAreNotNewAsExisting(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	caseFile := savedWithFindings(t, repo, project, "statuses")

	err := repo.WriteDelta(context.Background(), caseFile.ID().String(), finalize.Counters{NewCount: 1, ExistingCount: 1}, map[string]bool{"fp-aaa": true})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"fp-aaa": "new", "fp-bbb": "existing"}, findingStatuses(t, conn, caseFile.ID().String()))
}

func TestCaseFileRepoWriteDeltaWithNoNewFindingMarksEveryFindingExisting(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	caseFile := savedWithFindings(t, repo, project, "none-new")

	err := repo.WriteDelta(context.Background(), caseFile.ID().String(), finalize.Counters{ExistingCount: 2}, map[string]bool{})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"fp-aaa": "existing", "fp-bbb": "existing"}, findingStatuses(t, conn, caseFile.ID().String()))
}

func TestCaseFileRepoWriteDeltaWithoutAClassificationLeavesTheStatuses(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	caseFile := savedWithFindings(t, repo, project, "no-previous")

	err := repo.WriteDelta(context.Background(), caseFile.ID().String(), finalize.Counters{NewCount: 2}, nil)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"fp-aaa": "new", "fp-bbb": "new"}, findingStatuses(t, conn, caseFile.ID().String()))
}

func TestCaseFileRepoWriteDeltaHandlesThousandsOfFingerprints(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	caseFile := savedWithFindings(t, repo, project, "many")
	fingerprints := make(map[string]bool, 40000)
	for i := range 40000 {
		fingerprints[fmt.Sprintf("other-%d", i)] = true
	}

	err := repo.WriteDelta(context.Background(), caseFile.ID().String(), finalize.Counters{}, fingerprints)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"fp-aaa": "existing", "fp-bbb": "existing"}, findingStatuses(t, conn, caseFile.ID().String()))
}

func TestCaseFileRepoWriteDeltaRollsBackTheCountersWhenTheStatusesFail(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	caseFile := savedWithFindings(t, repo, project, "atomic")
	_, err := conn.ExecContext(context.Background(), "ALTER TABLE findings RENAME COLUMN status TO status_gone")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, restoreErr := conn.ExecContext(context.Background(), "ALTER TABLE findings RENAME COLUMN status_gone TO status")
		require.NoError(t, restoreErr)
	})

	err = repo.WriteDelta(context.Background(), caseFile.ID().String(), finalize.Counters{NewCount: 9}, map[string]bool{})

	require.Error(t, err)
	var newFindings int
	require.NoError(t, conn.QueryRowContext(context.Background(), "SELECT new_findings FROM casefiles WHERE id = ?", caseFile.ID().UUID()).Scan(&newFindings))
	assert.Equal(t, 0, newFindings)
}
