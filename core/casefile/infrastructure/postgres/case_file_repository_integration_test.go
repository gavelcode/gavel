package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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
	require.Error(t, err)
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
	assert.Equal(t, "pmd", loadedEv.Source().String())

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

func TestCaseFileRepoKeepsTheLayersOfTheViolations(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	between, err := architecture.NewViolation("r", "domain/order", "infrastructure/db", "m", architecture.BetweenLayers("domain", "infrastructure"))
	require.NoError(t, err)
	plain, err := architecture.NewViolation("r", "domain", "infrastructure", "from an older tool")
	require.NoError(t, err)
	content, err := architecture.NewContent([]architecture.Violation{between, plain})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, time.Now().UTC())
	require.NoError(t, err)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	violations := found.Evidences()[0].Content().(architecture.Content).Violations()
	require.Len(t, violations, 2)
	assert.Equal(t, architecture.LayersBetween("domain", "infrastructure"), violations[0].Layers())
	assert.Equal(t, "r:domain/order->infrastructure/db", violations[0].ID())
	assert.False(t, violations[1].Layers().AreStated())
	assert.Equal(t, "r:domain:infrastructure", violations[1].ID())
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

func TestCaseFileRepoKeepsTheFilesThatNoTestRuns(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	content, err := coverage.NewContent(40, 10, nil, coverage.Untested("cmd/main.go", "b.go"))
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "bazel"), content, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded, ok := found.Evidences()[0].Content().(coverage.Content)
	require.True(t, ok)
	assert.Equal(t, []string{"b.go", "cmd/main.go"}, loaded.UntestedFiles())
	assert.Equal(t, 40, loaded.TotalLines())
}

func TestCaseFileRepoLoadsCoverageStoredWithoutAFileList(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(newCoverageEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded, ok := found.Evidences()[0].Content().(coverage.Content)
	require.True(t, ok)
	assert.Empty(t, loaded.UntestedFiles())
}

func TestCaseFileRepoKeepsTheFilesThatNewCodeCoverageDidNotMeasure(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	patch, err := coverage.NewPatchContent(0, 12, coverage.NotMeasured("core/b.go", "core/a.go"))
	require.NoError(t, err)
	unmeasured, err := casefileagg.NewEvidence(evidence.SubtypeNewCodeCoverage, casefiletest.Source(t, "gavel"), patch, time.Now().UTC())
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

func TestCaseFileRepoKeepsTheFilesNoTestCovers(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	patch, err := coverage.NewPatchContent(4, 12, coverage.Uncovered("core/b.go", "core/a.go"))
	require.NoError(t, err)
	held, err := casefileagg.NewEvidence(evidence.SubtypeNewCodeCoverage, casefiletest.Source(t, "gavel"), patch, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(held, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())

	require.NoError(t, err)
	loaded, ok := found.Evidences()[0].Content().(coverage.PatchContent)
	require.True(t, ok)
	assert.Equal(t, []string{"core/a.go", "core/b.go"}, loaded.UncoveredFiles())
	assert.True(t, patch.Equal(loaded), "what was stored must equal what was sent")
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

func TestCaseFileRepoContract(t *testing.T) {
	casefiletest.VerifyCaseFileRepositoryContract(t, func(t *testing.T) casefiletest.CaseFileSubject {
		t.Helper()
		testDB := setupDB(t)
		keys := 0
		return casefiletest.CaseFileSubject{
			Repository: casefilepostgres.NewRepository(testDB),
			TenantID:   testTenantID,
			NewProjectID: func() projectvo.ProjectID {
				keys++
				return insertProjectKeyed(t, testDB, fmt.Sprintf("contract-%d", keys)).ID()
			},
		}
	})
}

func TestCaseFileRepoReplacingEarlierRunsRemovesTheirFindings(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	earlier := newCaseFileAt(t, project.ID(), "same-commit", "main", casefiletest.Epoch)
	require.NoError(t, earlier.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, earlier))
	judgedEarlier := casefiletest.JudgeRun(t, subject, earlier)
	later := casefiletest.JudgeRun(t, subject, casefiletest.OpenRun(t, subject, project.ID(), "same-commit", "main", casefiletest.Epoch.Add(time.Hour)))

	require.NoError(t, repo.ReplaceEarlierRuns(ctx, later))

	var left int
	require.NoError(t, testDB.QueryRowContext(ctx, "SELECT count(*) FROM findings WHERE casefile_id = ?", judgedEarlier.ID().UUID()).Scan(&left))
	assert.Zero(t, left)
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

func TestCaseFileRepoSimultaneousRunsOfTheSameCommitAreAllKept(t *testing.T) {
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

	for _, err := range errs {
		require.NoError(t, err)
	}
	var stored int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM casefiles WHERE project_id = ? AND commit_sha = 'race'", project.ID().UUID()).Scan(&stored))
	assert.Equal(t, racers, stored)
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
	handler := ingestevidence.NewHandler(repo, ingestevidence.DiscardedFileCoverage{})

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
	defer func() { require.NoError(t, rows.Close()) }()
	statuses := map[string]string{}
	for rows.Next() {
		var fingerprint, status string
		require.NoError(t, rows.Scan(&fingerprint, &status))
		statuses[fingerprint] = status
	}
	require.NoError(t, rows.Err())
	return statuses
}

func judgedWithChanges(t *testing.T, repo *casefilepostgres.Repository, run casefileagg.CaseFile, reference ...string) casefileagg.CaseFile {
	t.Helper()
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	return casefiletest.JudgeAgainst(t, subject, run, circumstances.New().ComparedWith(casefiletest.Standing(reference, nil)))
}

func TestCaseFileRepoSaveStoresTheCountersOfTheChanges(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "counters", "fp-aaa", "fp-bbb", "fp-ccc")

	judged := judgedWithChanges(t, repo, run, "fp-aaa", "fp-gone-1", "fp-gone-2")

	detail, err := casefilepostgres.NewCaseFileFinder(conn).GetByID(context.Background(), testTenantID, judged.ID())
	require.NoError(t, err)
	assert.Equal(t, 2, detail.NewFindings)
	assert.Equal(t, 1, detail.ExistingFindings)
	assert.Equal(t, 2, detail.ResolvedFindings)
	assert.Equal(t, 3, *detail.TotalFindings)
}

func TestCaseFileRepoSaveMarksTheFindingsThatAreNotNewAsExisting(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "statuses", "fp-aaa", "fp-bbb")

	judged := judgedWithChanges(t, repo, run, "fp-bbb")

	assert.Equal(t, map[string]string{"fp-aaa": "new", "fp-bbb": "existing"}, findingStatuses(t, conn, judged.ID().String()))
}

func TestCaseFileRepoSaveWithNothingNewMarksEveryFindingExisting(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "none-new", "fp-aaa", "fp-bbb")

	judged := judgedWithChanges(t, repo, run, "fp-aaa", "fp-bbb")

	assert.Equal(t, map[string]string{"fp-aaa": "existing", "fp-bbb": "existing"}, findingStatuses(t, conn, judged.ID().String()))
}

func TestCaseFileRepoSaveWithoutAComparisonMarksTheFindingsNotCompared(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "no-previous", "fp-aaa", "fp-bbb")

	judged := casefiletest.JudgeAgainst(t, subject, run, circumstances.New())

	assert.Equal(t, map[string]string{"fp-aaa": "not_compared", "fp-bbb": "not_compared"}, findingStatuses(t, conn, judged.ID().String()))
	detail, err := casefilepostgres.NewCaseFileFinder(conn).GetByID(context.Background(), testTenantID, judged.ID())
	require.NoError(t, err)
	assert.Zero(t, detail.NewFindings)
	assert.Zero(t, detail.ExistingFindings)
}

func TestCaseFileRepoSaveOfAnAbsoluteRunMarksTheFindingsNotCompared(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := newCaseFileAt(t, project.ID(), "absolute", "main", casefiletest.Epoch, casefileagg.Absolute())
	require.NoError(t, run.AddEvidence(newFindingsEvidence(t), casefiletest.Epoch))

	judged := casefiletest.JudgeAgainst(t, subject, run, circumstances.New().ComparedWith(casefiletest.Standing([]string{"fp-aaa"}, nil)))

	assert.Equal(t, map[string]string{"fp-aaa": "not_compared", "fp-bbb": "not_compared"}, findingStatuses(t, conn, judged.ID().String()))
}

func TestCaseFileRepoSaveBeforeTheJudgmentMarksTheFindingsNotCompared(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}

	run := casefiletest.RunWithFindings(t, subject, project.ID(), "not-judged", "fp-aaa", "fp-bbb")

	assert.Equal(t, map[string]string{"fp-aaa": "not_compared", "fp-bbb": "not_compared"}, findingStatuses(t, conn, run.ID().String()))
}

func TestCaseFileRepoSaveOfAFirstRunWithoutABaselineMarksTheFindingsNew(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "first-run", "fp-aaa", "fp-bbb")

	judged := judgedWithChanges(t, repo, run)

	assert.Equal(t, map[string]string{"fp-aaa": "new", "fp-bbb": "new"}, findingStatuses(t, conn, judged.ID().String()))
}

func TestCaseFileRepoSaveHandlesThousandsOfNewFingerprints(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	fingerprints := make([]string, 0, 3000)
	for i := range 3000 {
		fingerprints = append(fingerprints, fmt.Sprintf("many-%d", i))
	}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "many", fingerprints...)

	judged := judgedWithChanges(t, repo, run, "other")

	found, compared := judged.Changes()
	require.True(t, compared)
	assert.Equal(t, 3000, found.NewCount())
}

func TestCaseFileRepoSaveWritesTheVerdictAndTheChangesTogether(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "atomic", "fp-aaa", "fp-bbb")
	gate, err := qualitygate.NewGate(nil)
	require.NoError(t, err)
	_, _, err = run.Judge(gate, circumstances.New().ComparedWith(casefiletest.Standing([]string{"fp-bbb"}, nil)), time.Now().UTC())
	require.NoError(t, err)
	_, err = conn.ExecContext(context.Background(), "ALTER TABLE findings RENAME COLUMN status TO status_gone")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, restoreErr := conn.ExecContext(context.Background(), "ALTER TABLE findings RENAME COLUMN status_gone TO status")
		require.NoError(t, restoreErr)
	})

	err = repo.Save(context.Background(), run)

	require.Error(t, err)
	var outcome *string
	var newFindings int
	require.NoError(t, conn.QueryRowContext(context.Background(), "SELECT verdict_outcome, new_findings FROM casefiles WHERE id = ?", run.ID().UUID()).Scan(&outcome, &newFindings))
	assert.Nil(t, outcome, "the verdict was not stored without its changes")
	assert.Zero(t, newFindings)
}

func TestCaseFileRepoRefusesToReadChangesThatDisagreeWithTheStoredFindings(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	repo := casefilepostgres.NewRepository(conn)
	subject := casefiletest.CaseFileSubject{Repository: repo, TenantID: testTenantID}
	run := casefiletest.RunWithFindings(t, subject, project.ID(), "disagree", "fp-aaa", "fp-bbb")
	judged := judgedWithChanges(t, repo, run, "fp-bbb")
	_, err := conn.ExecContext(context.Background(), "UPDATE casefiles SET new_findings = 5 WHERE id = ?", judged.ID().UUID())
	require.NoError(t, err)

	_, err = repo.FindByID(context.Background(), testTenantID, judged.ID())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "changes")
}

func abandonedRunsSubject(t *testing.T) (casefiletest.CaseFileSubject, *dbpkg.DB, projectvo.ProjectID) {
	t.Helper()
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	subject := casefiletest.CaseFileSubject{Repository: casefilepostgres.NewRepository(testDB), TenantID: testTenantID}
	return subject, testDB, project.ID()
}

func setCreatedAt(t *testing.T, testDB *dbpkg.DB, run casefileagg.CaseFile, createdAt string) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(), "UPDATE casefiles SET created_at = ? WHERE id = ?", strings.Replace(createdAt, "Z", ".000000Z", 1), run.ID().UUID())
	require.NoError(t, err)
}

func TestCaseFileRepoDeleteAbandonedRunsComparesTheStoredTime(t *testing.T) {
	subject, testDB, project := abandonedRunsSubject(t)
	older := casefiletest.OpenRun(t, subject, project, "older", "main", casefiletest.Epoch)
	atCutoff := casefiletest.OpenRun(t, subject, project, "cutoff", "main", casefiletest.Epoch)
	newer := casefiletest.OpenRun(t, subject, project, "newer", "main", casefiletest.Epoch)
	setCreatedAt(t, testDB, older, "2026-03-01T23:59:59Z")
	setCreatedAt(t, testDB, atCutoff, "2026-03-02T00:00:00Z")
	setCreatedAt(t, testDB, newer, "2026-03-02T00:00:01Z")
	cutoff := time.Date(2026, 3, 2, 1, 0, 0, 0, time.FixedZone("UTC+1", 3600))

	require.NoError(t, subject.Repository.DeleteAbandonedRuns(context.Background(), testTenantID, project, casefiletest.AbandonedUntil(t, cutoff)))

	assert.False(t, casefiletest.Stored(t, subject, older))
	assert.False(t, casefiletest.Stored(t, subject, atCutoff))
	assert.True(t, casefiletest.Stored(t, subject, newer))
}

func TestCaseFileRepoDeleteAbandonedRunsRemovesWhatHangsFromTheRun(t *testing.T) {
	subject, testDB, project := abandonedRunsSubject(t)
	abandoned := casefiletest.RunWithFindings(t, subject, project, "abc", "fp-1", "fp-2")
	kept := casefiletest.RunWithFindings(t, subject, project, "def", "fp-3")
	setCreatedAt(t, testDB, abandoned, "2026-03-01T00:00:00Z")

	require.NoError(t, subject.Repository.DeleteAbandonedRuns(context.Background(), testTenantID, project, casefiletest.AbandonedUntil(t, time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC))))

	var evidences, findings int
	require.NoError(t, testDB.QueryRowContext(context.Background(), "SELECT count(*) FROM evidences WHERE casefile_id = ?", abandoned.ID().UUID()).Scan(&evidences))
	require.NoError(t, testDB.QueryRowContext(context.Background(), "SELECT count(*) FROM findings WHERE casefile_id = ?", abandoned.ID().UUID()).Scan(&findings))
	assert.Zero(t, evidences)
	assert.Zero(t, findings)
	assert.True(t, casefiletest.Stored(t, subject, kept))
}
