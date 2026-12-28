package postgres_test

import (
	"context"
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
