package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var otherTenantID = tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))

func seedOtherTenantWithProject(t *testing.T, connection *dbpkg.DB) projectagg.Project {
	t.Helper()
	_, err := connection.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenantID.UUID(), "other-tenant", "Other Tenant", "active", dbpkg.Now())
	require.NoError(t, err)
	project, err := projectagg.NewProject(otherTenantID, projecttest.Key(t, "other"), projecttest.Name(t, "Other"), projecttest.TargetPattern(t, "//other/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(connection).Save(context.Background(), project))
	return project
}

func otherTenantCaseFile(t *testing.T, project projectagg.Project, commitSHA, branch string) casefileagg.CaseFile {
	t.Helper()
	sha, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	name, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	now := time.Now().UTC()
	caseFile, err := casefileagg.NewCaseFile(otherTenantID, project.ID(), sha, name, now, now)
	require.NoError(t, err)
	return caseFile
}

func TestCaseFileSearchFinderMatchesByCommitOrBranch(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	repo := casefilepostgres.NewRepository(connection)
	byCommit := newTestCaseFile(t, project.ID(), "abc123def456", "main")
	byBranch := newTestCaseFile(t, project.ID(), "deadbeef", "feat/search-test")
	other := newTestCaseFile(t, project.ID(), "ffff0000", "release")
	for _, caseFile := range []casefileagg.CaseFile{byCommit, byBranch, other} {
		require.NoError(t, repo.Save(context.Background(), caseFile))
	}
	finder := casefilepostgres.NewCaseFileSearchFinder(connection)

	matches, err := finder.Find(context.Background(), testTenantID, "abc123", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, byCommit.ID().String(), matches[0].ID)
	assert.Equal(t, "abc123def456", matches[0].CommitSHA)
	assert.Equal(t, "main", matches[0].Branch)
	assert.Empty(t, matches[0].Outcome)

	matches, err = finder.Find(context.Background(), testTenantID, "feat/search", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, byBranch.ID().String(), matches[0].ID)
}

func TestCaseFileSearchFinderReportsTheVerdictOutcome(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	repo := casefilepostgres.NewRepository(connection)
	judged, err := judgedCaseFile(t, repo, newTestCaseFile(t, project.ID(), "judged00", "main"), newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))

	matches, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "judged00", 10)

	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "fail", matches[0].Outcome)
}

func TestCaseFileSearchFinderNeverReturnsAnotherTenantsCaseFiles(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	foreign := seedOtherTenantWithProject(t, connection)
	repo := casefilepostgres.NewRepository(connection)
	require.NoError(t, repo.Save(context.Background(), otherTenantCaseFile(t, foreign, "shared01", "feat/shared")))
	mine := newTestCaseFile(t, project.ID(), "shared02", "feat/shared")
	require.NoError(t, repo.Save(context.Background(), mine))

	matches, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "feat/shared", 10)

	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, mine.ID().String(), matches[0].ID)
}

func TestCaseFileSearchFinderTreatsLikeWildcardsAsText(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	repo := casefilepostgres.NewRepository(connection)
	require.NoError(t, repo.Save(context.Background(), newTestCaseFile(t, project.ID(), "wild0001", "feat_x")))
	require.NoError(t, repo.Save(context.Background(), newTestCaseFile(t, project.ID(), "wild0002", "featYx")))

	matches, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "feat_x", 10)

	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "feat_x", matches[0].Branch)
}

func TestCaseFileSearchFinderReturnsTheMostRecentFirstUpToTheLimit(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	repo := casefilepostgres.NewRepository(connection)
	base := time.Now().UTC().Add(-time.Hour)
	for index, sha := range []string{"order001", "order002", "order003"} {
		caseFile := newCaseFileAt(t, project.ID(), sha, "main", base.Add(time.Duration(index)*time.Minute))
		require.NoError(t, repo.Save(context.Background(), caseFile))
	}

	matches, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "order", 2)

	require.NoError(t, err)
	require.Len(t, matches, 2)
	assert.Equal(t, "order003", matches[0].CommitSHA)
	assert.Equal(t, "order002", matches[1].CommitSHA)
}

func TestCaseFileSearchFinderFailsOnACancelledContext(t *testing.T) {
	connection := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(ctx, testTenantID, "anything", 10)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "search case files")
}

func TestCaseFileSearchFinderIgnoresTheCaseOfWhatWasTyped(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	require.NoError(t, casefilepostgres.NewRepository(connection).Save(context.Background(), newTestCaseFile(t, project.ID(), "AbC123def", "Feature/Core")))

	byCommit, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "abc123DEF", 10)
	require.NoError(t, err)
	byBranch, err := casefilepostgres.NewCaseFileSearchFinder(connection).Find(context.Background(), testTenantID, "FEATURE/core", 10)
	require.NoError(t, err)

	assert.Len(t, byCommit, 1)
	require.Len(t, byBranch, 1)
	assert.Equal(t, project.ID().String(), byBranch[0].ProjectID)
}

func mainOfProjects(t *testing.T, ids ...projectvo.ProjectID) []listfindings.ProjectBranch {
	t.Helper()
	return onMain(t, ids...)
}

func TestFindingSearchFinderMatchesByRuleOrFile(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	saveRunOn(t, connection, project.ID(), "main", "find0001", branchEpoch, true, newFindingsEvidence(t))
	finder := casefilepostgres.NewFindingSearchFinder(connection)
	followed := mainOfProjects(t, project.ID())

	matches, err := finder.Find(context.Background(), testTenantID, followed, "UnusedVariable", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "UnusedVariable", matches[0].RuleID)
	assert.Equal(t, "src/Foo.java", matches[0].FilePath)
	assert.Equal(t, 10, matches[0].Line)
	assert.Equal(t, project.ID().String(), matches[0].ProjectID)
	assert.NotEmpty(t, matches[0].CaseFileID)
	assert.NotEmpty(t, matches[0].ID)

	matches, err = finder.Find(context.Background(), testTenantID, followed, "src/Bar.java", 10)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "NP_NULL_DEREF", matches[0].RuleID)
	assert.Equal(t, 25, matches[0].Line)
}

func TestFindingSearchFinderIgnoresTheCaseOfWhatWasTyped(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	saveRunOn(t, connection, project.ID(), "main", "case0001", branchEpoch, true, newFindingsEvidence(t))
	finder := casefilepostgres.NewFindingSearchFinder(connection)

	byRule, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "unusedvariable", 10)
	require.NoError(t, err)
	byFile, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "SRC/BAR.java", 10)
	require.NoError(t, err)

	assert.Len(t, byRule, 1)
	assert.Len(t, byFile, 1)
}

func TestFindingSearchFinderAnswersOnceAFindingThatEveryRunReported(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	for index, sha := range []string{"every001", "every002", "every003"} {
		saveRunOn(t, connection, project.ID(), "main", sha, branchEpoch.Add(time.Duration(index)*time.Hour), true, newFindingsEvidence(t))
	}

	matches, err := casefilepostgres.NewFindingSearchFinder(connection).Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "UnusedVariable", 10)

	require.NoError(t, err)
	require.Len(t, matches, 1)
	var seenIn string
	require.NoError(t, connection.QueryRowContext(context.Background(), "SELECT commit_sha FROM casefiles WHERE id = ?", matches[0].CaseFileID).Scan(&seenIn))
	assert.Equal(t, "every003", seenIn)
}

func TestFindingSearchFinderLooksOnlyAtTheBranchTheProjectFollows(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	saveRunOn(t, connection, project.ID(), "main", "onmain01", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, connection, project.ID(), "feature/x", "onpr0001", branchEpoch.Add(time.Hour), true, repeatedFindingEvidence(t, "eslint", "fp-pr-only"))

	matches, err := casefilepostgres.NewFindingSearchFinder(connection).Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "Foo", 10)

	require.NoError(t, err)
	assert.Len(t, matches, 1)
	assert.Equal(t, "UnusedVariable", matches[0].RuleID)
}

func TestFindingSearchFinderSkipsRunsThatAreNotTheStateOfTheProject(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	saveRunOn(t, connection, project.ID(), "main", "judged01", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, connection, project.ID(), "main", "pending1", branchEpoch.Add(time.Hour), false, repeatedFindingEvidence(t, "eslint", "fp-not-judged"))

	matches, err := casefilepostgres.NewFindingSearchFinder(connection).Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "Foo", 10)

	require.NoError(t, err)
	assert.Len(t, matches, 1)
}

func TestFindingSearchFinderTreatsLikeWildcardsAsText(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	saveRunOn(t, connection, project.ID(), "main", "wild0001", branchEpoch, true, newFindingsEvidence(t))
	finder := casefilepostgres.NewFindingSearchFinder(connection)

	wildcard, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "NP%DEREF", 10)
	require.NoError(t, err)
	literal, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, project.ID()), "NP_NULL", 10)
	require.NoError(t, err)

	assert.Empty(t, wildcard)
	assert.Len(t, literal, 1)
}

func TestFindingSearchFinderNeverReturnsAnotherTenantsFindings(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	foreign := seedOtherTenantWithProject(t, connection)
	foreignCaseFile := otherTenantCaseFile(t, foreign, "foreign1", "main")
	require.NoError(t, foreignCaseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	require.NoError(t, casefilepostgres.NewRepository(connection).Save(context.Background(), foreignCaseFile))
	_, err := connection.ExecContext(context.Background(), "UPDATE casefiles SET verdict_outcome = 'pass' WHERE id = ?", foreignCaseFile.ID().UUID())
	require.NoError(t, err)
	finder := casefilepostgres.NewFindingSearchFinder(connection)

	matches, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, project.ID(), foreign.ID()), "UnusedVariable", 10)
	require.NoError(t, err)
	assert.Empty(t, matches)

	var foreignFindings int
	require.NoError(t, connection.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM findings WHERE casefile_id = ?", foreignCaseFile.ID().UUID()).Scan(&foreignFindings))
	assert.Positive(t, foreignFindings)
}

func TestFindingSearchFinderReturnsTheMostRecentFirstUpToTheLimit(t *testing.T) {
	connection := setupDB(t)
	older := insertProjectKeyed(t, connection, "older")
	newer := insertProjectKeyed(t, connection, "newer")
	saveRunOn(t, connection, older.ID(), "main", "older001", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, connection, newer.ID(), "main", "newer001", branchEpoch.Add(time.Hour), true, newFindingsEvidence(t))
	finder := casefilepostgres.NewFindingSearchFinder(connection)

	one, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, older.ID(), newer.ID()), "UnusedVariable", 1)
	require.NoError(t, err)
	both, err := finder.Find(context.Background(), testTenantID, mainOfProjects(t, older.ID(), newer.ID()), "UnusedVariable", 10)
	require.NoError(t, err)

	require.Len(t, one, 1)
	assert.Equal(t, newer.ID().String(), one[0].ProjectID)
	require.Len(t, both, 2)
	assert.Equal(t, older.ID().String(), both[1].ProjectID)
}

func TestFindingSearchFinderFailsOnACancelledContext(t *testing.T) {
	connection := setupDB(t)
	project := insertTestProject(t, connection)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := casefilepostgres.NewFindingSearchFinder(connection).Find(ctx, testTenantID, mainOfProjects(t, project.ID()), "anything", 10)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "search findings")
}
