package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/percent"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestCaseFileQueryListByProject(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()

	for i := range 3 {
		caseFile := newTestCaseFile(t, project.ID(), "sha"+string(rune('a'+i)), "main")
		require.NoError(t, cfRepo.Save(ctx, caseFile))
	}

	items, total, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, items, 2)

	items2, total2, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 2, 2)
	require.NoError(t, err)
	assert.Equal(t, 3, total2)
	assert.Len(t, items2, 1)
}

func TestCaseFileQueryGetByID(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	var err error
	verdict := newTestVerdict(t)
	caseFile, err = judgedCaseFile(t, cfRepo, caseFile, verdict)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Equal(t, caseFile.ID().String(), detail.ID)
	assert.Equal(t, "abc123", detail.CommitSHA)
	assert.Equal(t, "fail", detail.VerdictOutcome)

	require.Len(t, detail.Evidences, 1)
	assert.Equal(t, "code_quality", detail.Evidences[0].Subtype)
	assert.Equal(t, "pmd", detail.Evidences[0].Source)

	require.Len(t, detail.Rulings, 2)
	assert.True(t, detail.Rulings[0].Passed)
	assert.False(t, detail.Rulings[1].Passed)
}

func TestCaseFileQueryListSaysWhichRunsWereIncomplete(t *testing.T) {
	conn := setupDB(t)
	project := insertTestProject(t, conn)
	cfRepo := casefilepostgres.NewRepository(conn)
	query := casefilepostgres.NewCaseFileFinder(conn)
	ctx := context.Background()

	whole := newTestCaseFile(t, project.ID(), "whole", "main")
	partial, err := judgedCaseFile(t, cfRepo, newTestCaseFile(t, project.ID(), "partial", "main"), newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, whole))
	require.NoError(t, cfRepo.Save(ctx, partial))
	_, err = conn.ExecContext(ctx, "UPDATE rulings SET state = 'incomplete' WHERE casefile_id = $1", partial.ID().String())
	require.NoError(t, err)

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)

	require.NoError(t, err)
	incomplete := map[string]bool{}
	for _, item := range items {
		incomplete[item.CommitSHA] = item.Incomplete
	}
	assert.Equal(t, map[string]bool{"whole": false, "partial": true}, incomplete)

	detail, err := query.GetByID(ctx, testTenantID, partial.ID())
	require.NoError(t, err)
	assert.True(t, detail.Incomplete, "the detail of a run says what its list entry says")
	detail, err = query.GetByID(ctx, testTenantID, whole.ID())
	require.NoError(t, err)
	assert.False(t, detail.Incomplete)
}

func TestCaseFileQueryGetByIDNotFound(t *testing.T) {
	db := setupDB(t)
	query := casefilepostgres.NewCaseFileFinder(db)

	_, err := query.GetByID(context.Background(), testTenantID, casefilevo.NewCaseFileID(uuid.New()))
	assert.Error(t, err)
}

func TestFindingQueryList(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := query.List(ctx, testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)
}

func TestFindingQueryListOfARunThatIsNotStoredIsNotFound(t *testing.T) {
	db := setupDB(t)
	query := casefilepostgres.NewFindingFinder(db)

	_, _, err := query.List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: casefilevo.NewCaseFileID(uuid.New())}, 100, 0)

	require.ErrorIs(t, err, findinglist.ErrUnknownRun)
}

func TestFindingQueryList_IncludesCommitAndProjectID(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123commit", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, _, err := query.List(ctx, testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)
	require.NoError(t, err)
	require.NotEmpty(t, items)

	for _, item := range items {
		assert.Equal(t, "abc123commit", item.CommitSHA, "every finding row must carry its case file commit sha")
		assert.Equal(t, project.ID().String(), item.ProjectID, "every finding row must carry its project id")
		assert.Empty(t, item.ProjectKey, "the key of the project is not this table's to read")
	}
}

func TestFindingQueryListWithFilters(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := query.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		Severity:   finding.SeverityError,
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "spotbugs", items[0].Tool)
	assert.Equal(t, "NP_NULL_DEREF", items[0].RuleID)
}

func TestFindingQueryListFilterByTool(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	finder := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		Tool:       "pmd",
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "pmd", items[0].Tool)
	assert.Equal(t, "UnusedVariable", items[0].RuleID)
}

func TestFindingQueryListFilterByStatus(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	finder := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		Status:     changes.StatusNotCompared,
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)

	items, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		Status:     changes.StatusNew,
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestFindingQueryListFilterByFilePath(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	finder := casefilepostgres.NewFindingFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		FilePath:   "src/Foo",
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "src/Foo.java", items[0].FilePath)

	items, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		FilePath:   "src/",
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)

	items, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		FilePath:   "OO.JAV",
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total, "any part of the path, whatever the case")
	require.Len(t, items, 1)
	assert.Equal(t, "src/Foo.java", items[0].FilePath)

	_, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		CaseFileID: caseFile.ID(),
		FilePath:   "%",
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total, "a percent sign is a character of the path, not a wildcard")
}

func TestFindingQueryListFilterByProjectID(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	finder := casefilepostgres.NewFindingFinder(database)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	saveJudgedRun(t, database, caseFile)

	items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{
		ProjectID: project.ID(),
		Followed:  onMain(t, project.ID()),
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)

	unknown := mustGenerateProjectID(t)
	items, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		ProjectID: unknown,
		Followed:  onMain(t, unknown),
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestFindingQueryListFilterByProjectIDs(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	other := insertProjectKeyed(t, database, "other-project")
	finder := casefilepostgres.NewFindingFinder(database)
	ctx := context.Background()

	for _, owner := range []projectvo.ProjectID{project.ID(), other.ID()} {
		caseFile := newTestCaseFile(t, owner, "abc123", "main")
		require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
		saveJudgedRun(t, database, caseFile)
	}

	items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{
		ProjectIDs: []projectvo.ProjectID{project.ID()},
		Followed:   onMain(t, project.ID()),
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)
	for _, item := range items {
		assert.Equal(t, project.ID().String(), item.ProjectID)
	}

	_, total, err = finder.List(ctx, testTenantID, findinglist.Filters{
		ProjectIDs: []projectvo.ProjectID{project.ID(), other.ID()},
		Followed:   onMain(t, project.ID(), other.ID()),
	}, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 4, total)
}

func TestCaseFileQueryListByProjectIDs(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	other := insertProjectKeyed(t, database, "other-project")
	cfRepo := casefilepostgres.NewRepository(database)
	cfFinder := casefilepostgres.NewCaseFileFinder(database)
	ctx := context.Background()

	inside := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, cfRepo.Save(ctx, inside))
	require.NoError(t, cfRepo.Save(ctx, newTestCaseFile(t, other.ID(), "def456", "main")))

	items, total, err := cfFinder.List(ctx, testTenantID, casefilelist.Filters{ProjectID: projectvo.ProjectID{}, InProjects: []projectvo.ProjectID{project.ID()}}, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, inside.ID().String(), items[0].ID)

	_, total, err = cfFinder.List(ctx, testTenantID, casefilelist.Filters{ProjectID: other.ID(), InProjects: []projectvo.ProjectID{project.ID()}}, 10, 0)
	require.NoError(t, err)
	assert.Zero(t, total, "the project filter and the project list both apply")
}

func TestCaseFileQueryGetByIDWithCoverage(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	cfFinder := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newCoverageEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	detail, err := cfFinder.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.NotNil(t, detail.CoveragePercent)
	assert.InDelta(t, 80.0, *detail.CoveragePercent, 0.01)
}

func coverageEvidenceOf(t *testing.T, total, covered int) casefileagg.Evidence {
	t.Helper()
	content, err := coverage.NewContent(total, covered, nil)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "jacoco"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestCaseFileFinderSumsEveryCoverageEvidenceIntoOneRow(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "two-coverages", "main")
	require.NoError(t, caseFile.AddEvidence(coverageEvidenceOf(t, 100, 100), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(coverageEvidenceOf(t, 100, 0), time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	assert.Equal(t, 1, total)
	require.Len(t, items, 1, "the case file is listed once, not once per coverage evidence")
	require.NotNil(t, items[0].CoveragePercent)
	assert.InDelta(t, 50.0, *items[0].CoveragePercent, 0.001)
	require.NotNil(t, detail.CoveragePercent)
	assert.InDelta(t, 50.0, *detail.CoveragePercent, 0.001)
}

func storedLinesOfTheRun(t *testing.T, testDB *dbpkg.DB, caseFile casefileagg.CaseFile) (sql.NullInt64, sql.NullInt64) {
	t.Helper()
	var covered, total sql.NullInt64
	require.NoError(t, testDB.QueryRowContext(context.Background(),
		`SELECT covered_lines, total_lines FROM casefiles WHERE id = ?`, caseFile.ID().String()).Scan(&covered, &total))
	return covered, total
}

func TestTheRepositoryStoresTheLinesThatTheDomainCountsWhenItSavesTheRun(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "stored-lines-of-the-run", "main")
	require.NoError(t, repo.Save(ctx, caseFile))

	covered, total := storedLinesOfTheRun(t, testDB, caseFile)
	assert.False(t, covered.Valid, "a run without coverage stores that nothing was measured")
	assert.False(t, total.Valid)

	for _, lines := range [][2]int{{10, 8}, {5, 1}} {
		reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
		require.NoError(t, err)
		require.NoError(t, reloaded.AddEvidence(coverageEvidenceOf(t, lines[0], lines[1]), time.Now().UTC()))
		require.NoError(t, repo.Save(ctx, reloaded))
	}

	covered, total = storedLinesOfTheRun(t, testDB, caseFile)
	assert.Equal(t, sql.NullInt64{Int64: 9, Valid: true}, covered)
	assert.Equal(t, sql.NullInt64{Int64: 15, Valid: true}, total)
}

func TestTheFindersReadTheLinesThatWereStoredNotTheSumOfTheEvidence(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	query := casefilepostgres.NewCaseFileFinder(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "finder-reads-stored", "main")
	require.NoError(t, caseFile.AddEvidence(coverageEvidenceOf(t, 100, 100), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))
	_, err := testDB.ExecContext(ctx, `UPDATE coverage_data SET covered_lines = 0`)
	require.NoError(t, err)

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.Len(t, items, 1)
	require.NotNil(t, items[0].CoveragePercent)
	assert.InDelta(t, 100.0, *items[0].CoveragePercent, 0.001)
	require.NotNil(t, detail.CoveragePercent)
	assert.InDelta(t, 100.0, *detail.CoveragePercent, 0.001)
}

func TestCaseFileFinderReportsNoCoverageWithoutCoverageEvidence(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "no-coverage", "main")
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.Len(t, items, 1)
	assert.Nil(t, items[0].CoveragePercent)
	assert.Nil(t, detail.CoveragePercent)
}

func manyFindingsEvidence(t *testing.T, count int) casefileagg.Evidence {
	t.Helper()
	items := make([]finding.Finding, 0, count)
	for i := range count {
		fp, err := finding.NewFingerprintID(fmt.Sprintf("fp-%04d", i))
		require.NoError(t, err)
		item, err := finding.NewFinding("pmd", "rule", finding.SeverityWarning, "src/Foo.java", i+1, "msg", fp)
		require.NoError(t, err)
		items = append(items, item)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, items)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestFindingFinderPagesEveryFindingExactlyOnce(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	query := casefilepostgres.NewFindingFinder(database)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "paging", "main")
	require.NoError(t, caseFile.AddEvidence(manyFindingsEvidence(t, 500), time.Now().UTC()))
	saveJudgedRun(t, database, caseFile)

	seen := map[string]int{}
	for offset := 0; offset < 500; offset += 50 {
		items, total, err := query.List(ctx, testTenantID, findinglist.Filters{Followed: onMain(t, project.ID())}, 50, offset)
		require.NoError(t, err)
		require.Equal(t, 500, total)
		for _, item := range items {
			seen[item.FingerprintID]++
		}
	}

	assert.Len(t, seen, 500)
}

func TestCaseFileFinderListsTheNewestStartedFirst(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	january := newCaseFileAt(t, project.ID(), "jan", "main", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	march := newCaseFileAt(t, project.ID(), "mar", "main", time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
	february := newCaseFileAt(t, project.ID(), "feb", "main", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	for _, caseFile := range []casefileagg.CaseFile{january, march, february} {
		require.NoError(t, cfRepo.Save(ctx, caseFile))
	}

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)

	require.NoError(t, err)
	require.Len(t, items, 3)
	assert.Equal(t, []string{"mar", "feb", "jan"}, []string{items[0].CommitSHA, items[1].CommitSHA, items[2].CommitSHA})
}

func TestCaseFileRepoLoadsEvidencesInCollectionOrder(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	repo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	earlier := evidenceCollectedAt(t, newCoverageEvidence(t), time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	later := evidenceCollectedAt(t, newArchitectureEvidence(t), time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC))
	caseFile := newTestCaseFile(t, project.ID(), "evidence-order", "main")
	require.NoError(t, caseFile.AddEvidence(later, time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(earlier, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	loaded := found.Evidences()
	require.Len(t, loaded, 2)
	assert.Equal(t, earlier.ID(), loaded[0].ID())
	assert.Equal(t, later.ID(), loaded[1].ID())
	require.Len(t, detail.Evidences, 2)
	assert.Equal(t, earlier.ID().String(), detail.Evidences[0].ID)
	assert.Equal(t, later.ID().String(), detail.Evidences[1].ID)
}

func evidenceCollectedAt(t *testing.T, original casefileagg.Evidence, collectedAt time.Time) casefileagg.Evidence {
	t.Helper()
	ev, err := casefileagg.ReconstituteEvidence(original.ID(), original.Subtype(), original.Source(), original.Content(), collectedAt)
	require.NoError(t, err)
	return ev
}

func repeatedFindingEvidence(t *testing.T, source string, fingerprints ...string) casefileagg.Evidence {
	t.Helper()
	findings := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		id, err := finding.NewFingerprintID(fingerprint)
		require.NoError(t, err)
		reported, err := finding.NewFinding(source, "UnusedVariable", finding.SeverityWarning, "src/Foo.java", 10, "reported by "+source, id)
		require.NoError(t, err)
		findings = append(findings, reported)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, source), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func saveCaseFileWithAFindingReportedTwice(t *testing.T, db *dbpkg.DB, project projectagg.Project) casefileagg.CaseFile {
	t.Helper()
	caseFile := newTestCaseFile(t, project.ID(), "twice", "main")
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "pmd", "fp-twice", "fp-once"), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "spotbugs", "fp-twice"), time.Now().UTC()))
	require.NoError(t, casefilepostgres.NewRepository(db).Save(context.Background(), caseFile))
	return caseFile
}

func TestFindingFinderListsAFindingReportedTwiceOnce(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	caseFile := saveCaseFileWithAFindingReportedTwice(t, db, project)

	items, total, err := casefilepostgres.NewFindingFinder(db).List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)
	seen := map[string]string{}
	for _, item := range items {
		seen[item.FingerprintID] = item.Tool
	}
	assert.Equal(t, map[string]string{"fp-twice": "pmd", "fp-once": "pmd"}, seen)
}

func TestFindingSearchFinderReturnsAFindingReportedTwiceOnce(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	caseFile := newTestCaseFile(t, project.ID(), "twice", "main")
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "pmd", "fp-twice", "fp-once"), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "spotbugs", "fp-twice"), time.Now().UTC()))
	saveJudgedRun(t, connection, caseFile)

	matches, err := casefilepostgres.NewFindingSearchFinder(connection).Find(context.Background(), testTenantID, onMain(t, project.ID()), "UnusedVariable", 10)

	require.NoError(t, err)
	assert.Len(t, matches, 2)
}

func TestCaseFileStoresTheTotalOfDistinctFindings(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	caseFile := saveCaseFileWithAFindingReportedTwice(t, db, project)

	var total int
	require.NoError(t, db.QueryRowContext(context.Background(), "SELECT total_findings FROM casefiles WHERE id = ?", caseFile.ID().UUID()).Scan(&total))

	assert.Equal(t, 2, total)
}

func saveRunWithFindings(t *testing.T, database *dbpkg.DB, owner projectvo.ProjectID, commit string, startedAt time.Time, evidences ...casefileagg.Evidence) casefileagg.CaseFile {
	t.Helper()
	caseFile := newCaseFileAt(t, owner, commit, "main", startedAt)
	for _, ev := range evidences {
		require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	}
	return saveJudgedRun(t, database, caseFile)
}

func saveJudgedRun(t *testing.T, db *dbpkg.DB, caseFile casefileagg.CaseFile) casefileagg.CaseFile {
	t.Helper()
	repo := casefilepostgres.NewRepository(db)
	require.NoError(t, repo.Save(context.Background(), caseFile))
	judgment := newTestVerdict(t)
	judged, err := casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.CommitSeenAt(), caseFile.Evidences(), &judgment, nil, false, 1)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	return judged
}

func TestFindingFinderWithoutACaseFileListsOnlyTheLatestRunOfEachProject(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	other := insertProjectKeyed(t, database, "other-project")
	start := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	for run := range 4 {
		saveRunWithFindings(t, database, project.ID(), fmt.Sprintf("alpha%d", run), start.Add(time.Duration(run)*time.Hour), newFindingsEvidence(t))
	}
	saveRunWithFindings(t, database, other.ID(), "beta0", start, newFindingsEvidence(t))
	saveRunWithFindings(t, database, other.ID(), "beta1", start.Add(time.Hour), newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{Followed: onMain(t, project.ID(), other.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 4, total)
	require.Len(t, items, 4)
	commits := map[string]int{}
	for _, item := range items {
		commits[item.CommitSHA]++
	}
	assert.Equal(t, map[string]int{"alpha3": 2, "beta1": 2}, commits)
}

func TestFindingFinderWithACaseFileListsThatRunEvenWhenItIsNotTheLatest(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	start := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	older := saveRunWithFindings(t, database, project.ID(), "older", start, newFindingsEvidence(t))
	saveRunWithFindings(t, database, project.ID(), "newer", start.Add(time.Hour), newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: older.ID()}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 2, total)
	for _, item := range items {
		assert.Equal(t, "older", item.CommitSHA)
	}
}

func TestFindingFinderPicksTheLatestRunBeforeApplyingTheMetadataFilters(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	start := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	saveRunWithFindings(t, database, project.ID(), "older", start, newFindingsEvidence(t))
	saveRunWithFindings(t, database, project.ID(), "newer", start.Add(time.Hour), repeatedFindingEvidence(t, "eslint", "fp-eslint"))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{Tool: "pmd", Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func TestFindingFinderLatestRunRespectsTheScopeOfTheProjects(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	other := insertProjectKeyed(t, database, "other-project")
	start := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	saveRunWithFindings(t, database, project.ID(), "alpha", start, newFindingsEvidence(t))
	saveRunWithFindings(t, database, other.ID(), "beta", start.Add(time.Hour), newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{ProjectIDs: []projectvo.ProjectID{project.ID()}, Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 2, total)
	for _, item := range items {
		assert.Equal(t, "alpha", item.CommitSHA)
	}
}

func TestFindingFinderFiltersByFingerprint(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	caseFile := saveRunWithFindings(t, db, project.ID(), "only", time.Now().UTC(), newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(db).List(context.Background(), testTenantID, findinglist.Filters{Fingerprint: "fp-bbb", Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "fp-bbb", items[0].FingerprintID)
	assert.Equal(t, caseFile.ID().String(), items[0].CaseFileID)
}

func TestFindingFinderIgnoresARunThatWasNeverJudged(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	start := time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
	saveRunWithFindings(t, database, project.ID(), "judged", start, newFindingsEvidence(t))
	open := newCaseFileAt(t, project.ID(), "open", "main", start.Add(time.Hour))
	require.NoError(t, casefilepostgres.NewRepository(database).Save(context.Background(), open))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 2, total)
	for _, item := range items {
		assert.Equal(t, "judged", item.CommitSHA)
	}
}

func TestAStartInTheFutureDoesNotHideTheFindingsOfTheNextRun(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	now := time.Now().UTC()
	commit, err := casefilevo.NewCommitSHA("skewed")
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	opened, err := casefileagg.NewCaseFile(testTenantID, project.ID(), commit, branch, time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), now.Add(-time.Hour))
	require.NoError(t, err)
	require.NoError(t, opened.AddEvidence(repeatedFindingEvidence(t, "pmd", "fp-skewed"), now))
	saveJudgedRun(t, database, opened)
	saveRunWithFindings(t, database, project.ID(), "next", now, newFindingsEvidence(t))

	items, _, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	require.Len(t, items, 2)
	for _, item := range items {
		assert.Equal(t, "next", item.CommitSHA)
	}
}

func lookedAt(t *testing.T, pattern string, excludes ...string) casefileagg.Option {
	t.Helper()
	parsedPattern, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	parsedExcludes := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsedExclude, err := projectvo.NewTargetPattern(exclude)
		require.NoError(t, err)
		parsedExcludes = append(parsedExcludes, parsedExclude)
	}
	scope, err := projectvo.NewScope(parsedPattern, parsedExcludes)
	require.NoError(t, err)
	return casefileagg.LookingAt(scope)
}

func TestCaseFileQueryListAndGetPublishWhatTheRunLookedAt(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	looked := newCaseFileAt(t, project.ID(), "looked", "main", time.Now().UTC(), lookedAt(t, "//backend/...", "//backend/legacy/...", "//backend/gen/..."))
	require.NoError(t, cfRepo.Save(ctx, looked))

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, looked.ID())

	require.NoError(t, err)
	require.Len(t, items, 1)
	require.NotNil(t, items[0].Scope)
	assert.Equal(t, "//backend/...", items[0].Scope.Pattern)
	assert.Equal(t, []string{"//backend/legacy/...", "//backend/gen/..."}, items[0].Scope.Excludes)
	require.NotNil(t, detail.Scope)
	assert.Equal(t, "//backend/...", detail.Scope.Pattern)
	assert.Equal(t, []string{"//backend/legacy/...", "//backend/gen/..."}, detail.Scope.Excludes)
}

func TestCaseFileQueryListAndGetPublishNoScopeForARunThatDidNotSayIt(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	silent := newTestCaseFile(t, project.ID(), "silent", "main")
	require.NoError(t, cfRepo.Save(ctx, silent))

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, silent.ID())

	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Nil(t, items[0].Scope)
	assert.Nil(t, detail.Scope)
}

func TestCaseFileQueryPublishesTheScopeOfARunWithoutExcludesAsAnEmptyList(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	whole := newCaseFileAt(t, project.ID(), "whole", "main", time.Now().UTC(), lookedAt(t, "//..."))
	require.NoError(t, cfRepo.Save(ctx, whole))

	detail, err := query.GetByID(ctx, testTenantID, whole.ID())

	require.NoError(t, err)
	require.NotNil(t, detail.Scope)
	assert.Equal(t, "//...", detail.Scope.Pattern)
	assert.Empty(t, detail.Scope.Excludes)
}

func TestCaseFileFinderReportsTheSamePercentageTheDomainComputes(t *testing.T) {
	db := setupDB(t)
	project := insertTestProject(t, db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := casefilepostgres.NewCaseFileFinder(db)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "four-of-twenty-nine", "main")
	require.NoError(t, caseFile.AddEvidence(coverageEvidenceOf(t, 29, 4), time.Now().UTC()))
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, _, err := query.List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	detail, err := query.GetByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)

	require.Len(t, items, 1)
	require.NotNil(t, items[0].CoveragePercent)
	assert.Equal(t, percent.Of(4, 29).Float(), *items[0].CoveragePercent)
	require.NotNil(t, detail.CoveragePercent)
	assert.Equal(t, percent.Of(4, 29).Float(), *detail.CoveragePercent)
}
