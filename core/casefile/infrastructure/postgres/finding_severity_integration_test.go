package postgres_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func evidenceReporting(t *testing.T, source, fingerprint string, severity finding.Severity) casefileagg.Evidence {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	reported, err := finding.NewFinding(source, "Rule", severity, "src/Foo.java", 10, "reported by "+source, id)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{reported})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, source), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestAFindingTwoToolsReportWithTwoSeveritiesIsKeptWithTheWorst(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	caseFile := newCaseFileAt(t, project.ID(), "severities", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "pmd", "fp-mixed", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "spotbugs", "fp-mixed", finding.SeverityError), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "checkstyle", "fp-mixed", finding.SeverityWarning), time.Now().UTC()))
	repo := casefilepostgres.NewRepository(testDB)
	judged, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))

	listed, total, err := casefilepostgres.NewFindingFinder(testDB).List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: judged.ID()}, 100, 0)
	require.NoError(t, err)
	analyses, err := casefilepostgres.NewLatestAnalysisFinder(testDB).LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)

	assert.Equal(t, 1, total)
	require.Len(t, listed, 1)
	assert.Equal(t, "error", listed[0].Severity)
	assert.Equal(t, "spotbugs", listed[0].Tool)
	assert.Equal(t, map[string]int{"error": 1}, analyses[project.ID().String()].SeverityCounts)
}

func TestTwoReportsOfAFindingWithTheSameSeverityKeepTheOneTheDomainKeeps(t *testing.T) {
	for _, order := range [][]string{{"pmd", "spotbugs"}, {"spotbugs", "pmd"}} {
		t.Run(order[0]+" first", func(t *testing.T) {
			testDB := setupDB(t)
			project := insertProjectNamed(t, testDB, testTenantID, "alpha")
			caseFile := newCaseFileAt(t, project.ID(), "ties", "main", analysisEpoch)
			for _, tool := range order {
				require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, tool, "fp-tie", finding.SeverityWarning), time.Now().UTC()))
			}
			require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), caseFile))

			listed, _, err := casefilepostgres.NewFindingFinder(testDB).List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)

			require.NoError(t, err)
			require.Len(t, listed, 1)
			assert.Equal(t, "pmd", listed[0].Tool)
		})
	}
}

func reportsThatStand(t *testing.T, testDB *dbpkg.DB, caseFile casefileagg.CaseFile) []string {
	t.Helper()
	rows, err := testDB.QueryContext(context.Background(),
		`SELECT fingerprint || ' by ' || tool FROM findings WHERE casefile_id = ? AND stands ORDER BY fingerprint, tool`, caseFile.ID().String())
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var standing []string
	for rows.Next() {
		var each string
		require.NoError(t, rows.Scan(&each))
		standing = append(standing, each)
	}
	require.NoError(t, rows.Err())
	return standing
}

func TestTheRepositoryMarksTheReportThatTheDomainChoseWhenItSavesTheRun(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	caseFile := newCaseFileAt(t, project.ID(), "marks", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "pmd", "fp-mixed", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "spotbugs", "fp-mixed", finding.SeverityWarning), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "checkstyle", "fp-alone", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	assert.Equal(t, []string{"fp-alone by checkstyle", "fp-mixed by spotbugs"}, reportsThatStand(t, testDB, caseFile))

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	require.NoError(t, reloaded.AddEvidence(evidenceReporting(t, "errorprone", "fp-mixed", finding.SeverityError), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, reloaded))

	assert.Equal(t, []string{"fp-alone by checkstyle", "fp-mixed by errorprone"}, reportsThatStand(t, testDB, reloaded), "a later report that is worse takes the place of the one that stood")
}

func TestTheFindersTakeTheReportThatWasMarkedNotOneOfTheirOwn(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	caseFile := newCaseFileAt(t, project.ID(), "finders-read-the-mark", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "pmd", "fp-mixed", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "spotbugs", "fp-mixed", finding.SeverityError), time.Now().UTC()))
	require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), caseFile))
	_, err := testDB.ExecContext(context.Background(), `UPDATE findings SET stands = (tool = 'pmd')`)
	require.NoError(t, err)

	listed, _, err := casefilepostgres.NewFindingFinder(testDB).List(context.Background(), testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)

	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "pmd", listed[0].Tool)
}

func TestSearchingFindsAFindingReportedWithTwoSeveritiesOnce(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	caseFile := newCaseFileAt(t, project.ID(), "search", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "pmd", "fp-search", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "spotbugs", "fp-search", finding.SeverityError), time.Now().UTC()))
	saveJudgedRun(t, testDB, caseFile)

	matches, err := casefilepostgres.NewFindingSearchFinder(testDB).Find(context.Background(), testTenantID, onMain(t, project.ID()), "Foo", 10)

	require.NoError(t, err)
	assert.Len(t, matches, 1)
}

func TestJudgingARunStoredByAnOlderServerMarksTheReportThatStandsAndTheLines(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	caseFile := newCaseFileAt(t, project.ID(), "older-server", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "pmd", "fp-mixed", finding.SeverityNote), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(evidenceReporting(t, "spotbugs", "fp-mixed", finding.SeverityError), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(newCoverageEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))
	_, err := testDB.ExecContext(ctx, `UPDATE findings SET stands = FALSE WHERE casefile_id = ?`, caseFile.ID().String())
	require.NoError(t, err)
	_, err = testDB.ExecContext(ctx, `UPDATE casefiles SET covered_lines = NULL, total_lines = NULL WHERE id = ?`, caseFile.ID().String())
	require.NoError(t, err)

	reloaded, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	judgment := newTestVerdict(t)
	judged, err := casefileagg.ReconstituteCaseFile(reloaded.ID(), testTenantID, reloaded.ProjectID(), reloaded.CommitSHA(), reloaded.Branch(),
		reloaded.StartedAt(), reloaded.CommitSeenAt(), reloaded.Evidences(), &judgment, nil, false, reloaded.Version())
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, judged))

	assert.Equal(t, []string{"fp-mixed by spotbugs"}, reportsThatStand(t, testDB, judged))
	covered, total := storedLinesOfTheRun(t, testDB, judged)
	assert.Equal(t, sql.NullInt64{Int64: 80, Valid: true}, covered)
	assert.Equal(t, sql.NullInt64{Int64: 100, Valid: true}, total)
}
