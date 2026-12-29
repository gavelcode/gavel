package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

func saveAbsoluteRun(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time, severities ...finding.Severity) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, "main", startedAt, casefileagg.Absolute())
	if len(severities) > 0 {
		require.NoError(t, caseFile.AddEvidence(severityEvidence(t, severities...), time.Now().UTC()))
	}
	require.NoError(t, repo.Save(context.Background(), caseFile))
	judgment := newTestVerdict(t)
	judged, err := casefileagg.ReconstituteCaseFile(
		caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.CommitSeenAt(), caseFile.Evidences(), &judgment, nil, true, 1,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	return judged.ID().String()
}

func TestLatestAnalysisFinderIgnoresAnAbsoluteRun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveAnalysis(t, testDB, project, "normal", analysisEpoch, true, finding.SeverityError)
	saveAbsoluteRun(t, testDB, project, "absolute", analysisEpoch.Add(time.Hour), finding.SeverityError, finding.SeverityError, finding.SeverityError)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	assert.Equal(t, 1, *analyses[project.ID().String()].TotalFindings)
}

func TestLatestVerdictFinderIgnoresAnAbsoluteRun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, true)
	saveAbsoluteRun(t, testDB, project, "sha-1", analysisEpoch.Add(time.Hour), finding.SeverityError)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	assert.Equal(t, "pass", verdicts[commitOf(t, project, "sha-1")].Outcome)
}

func TestLatestVerdictFinderOmitsACommitWhoseOnlyRunIsAbsolute(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveAbsoluteRun(t, testDB, project, "sha-1", analysisEpoch, finding.SeverityError)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	assert.Empty(t, verdicts)
}

func TestFindingsHistoryFinderIgnoresAnAbsoluteRun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, project, "normal", at, true, severities(4)...)
	saveAbsoluteRun(t, testDB, project, "absolute", at.Add(2*time.Hour), severities(90)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 2))

	require.NoError(t, err)
	assert.Equal(t, []int{4, 4}, totalsOf(items))
}

func TestFindingFinderWithoutACaseFileIgnoresTheFindingsOfAnAbsoluteRun(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	normal := saveAnalysis(t, testDB, project, "normal", analysisEpoch, true, finding.SeverityError)
	saveAbsoluteRun(t, testDB, project, "absolute", analysisEpoch.Add(time.Hour), finding.SeverityError, finding.SeverityError)

	items, total, err := casefilepostgres.NewFindingFinder(testDB).List(context.Background(), testTenantID, listfindings.Filters{Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, normal, items[0].CaseFileID)
}

func TestCaseFileFinderSaysWhichRunsAreAbsolute(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	normal := saveAnalysis(t, testDB, project, "normal", analysisEpoch, true)
	absolute := saveAbsoluteRun(t, testDB, project, "absolute", analysisEpoch.Add(time.Hour))

	items, _, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{}, 100, 0)

	require.NoError(t, err)
	flags := map[string]bool{}
	for _, item := range items {
		flags[item.ID] = item.Absolute
	}
	assert.Equal(t, map[string]bool{normal: false, absolute: true}, flags)
	for id, want := range flags {
		detail, err := finder.GetByID(context.Background(), testTenantID, mustID(t, id))
		require.NoError(t, err)
		assert.Equal(t, want, detail.Absolute)
	}
}

func mustID(t *testing.T, raw string) casefilevo.CaseFileID {
	t.Helper()
	parsed, err := uuid.Parse(raw)
	require.NoError(t, err)
	return casefilevo.NewCaseFileID(parsed)
}

func TestCaseFileFinderListsOnlyTheRunsThatAreTheStateWhenAskedTo(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	judged := saveJudged(t, testDB, project, "sha-judged", analysisEpoch, true)
	saveAnalysis(t, testDB, project, "sha-unjudged", analysisEpoch.Add(time.Hour), false, finding.SeverityError)
	saveAbsoluteRun(t, testDB, project, "sha-absolute", analysisEpoch.Add(2*time.Hour), finding.SeverityError)

	state, total, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID(), OnlyState: true}, 10, 0)
	require.NoError(t, err)
	everyRun, everyTotal, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)

	require.Len(t, state, 1)
	assert.Equal(t, 1, total)
	assert.Equal(t, judged, state[0].ID)
	assert.Equal(t, 3, everyTotal)
	assert.Len(t, everyRun, 3)
}
