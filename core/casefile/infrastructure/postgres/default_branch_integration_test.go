package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gspostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

var branchEpoch = time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)

func saveRunOn(t *testing.T, database *dbpkg.DB, owner projectvo.ProjectID, branch, commit string, startedAt time.Time, judged bool, evidences ...casefileagg.Evidence) {
	t.Helper()
	caseFile := newCaseFileAt(t, owner, commit, branch, startedAt)
	for _, ev := range evidences {
		require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	}
	if judged {
		saveJudgedRun(t, database, caseFile)
		return
	}
	require.NoError(t, casefilepostgres.NewRepository(database).Save(context.Background(), caseFile))
}

func branchNamed(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func followed(t *testing.T, id projectvo.ProjectID, branch string) findinglist.ProjectBranch {
	t.Helper()
	return findinglist.ProjectBranch{ProjectID: id, Branch: branchNamed(t, branch)}
}

func commitsOf(items []string) map[string]int {
	counted := map[string]int{}
	for _, item := range items {
		counted[item]++
	}
	return counted
}

func TestCaseFileFinderFiltersByBranch(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	saveRunOn(t, database, project.ID(), "main", "on-main", branchEpoch, true)
	saveRunOn(t, database, project.ID(), "feature/x", "on-feature", branchEpoch.Add(time.Hour), true)
	finder := casefilepostgres.NewCaseFileFinder(database)

	onMain, total, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID(), Branch: branchNamed(t, "main")}, 10, 0)
	require.NoError(t, err)
	everything, allTotal, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)

	assert.Equal(t, 1, total)
	require.Len(t, onMain, 1)
	assert.Equal(t, "on-main", onMain[0].CommitSHA)
	assert.Equal(t, 2, allTotal)
	assert.Len(t, everything, 2)
}

func TestCaseFileFinderFiltersByBranchInTheProjectsOfAGavelspace(t *testing.T) {
	database := setupDB(t)
	first := insertProjectKeyed(t, database, "first")
	second := insertProjectKeyed(t, database, "second")
	saveRunOn(t, database, first.ID(), "main", "first-main", branchEpoch, true)
	saveRunOn(t, database, second.ID(), "feature/x", "second-feature", branchEpoch, true)

	items, total, err := casefilepostgres.NewCaseFileFinder(database).List(context.Background(), testTenantID,
		casefilelist.Filters{InProjects: []projectvo.ProjectID{first.ID(), second.ID()}, Branch: branchNamed(t, "main")}, 10, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, "first-main", items[0].CommitSHA)
}

func TestFindingFinderFollowsTheBranchOfEachProject(t *testing.T) {
	database := setupDB(t)
	alpha := insertProjectKeyed(t, database, "alpha")
	beta := insertProjectKeyed(t, database, "beta")
	saveRunOn(t, database, alpha.ID(), "main", "alpha-main", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, database, alpha.ID(), "feature/x", "alpha-feature", branchEpoch.Add(time.Hour), true, newFindingsEvidence(t))
	saveRunOn(t, database, beta.ID(), "main", "beta-main", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, database, beta.ID(), "trunk", "beta-trunk", branchEpoch.Add(time.Hour), true, newFindingsEvidence(t))
	saveRunOn(t, database, beta.ID(), "trunk", "beta-trunk-later-open", branchEpoch.Add(2*time.Hour), false)

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID,
		findinglist.Filters{Followed: []findinglist.ProjectBranch{followed(t, alpha.ID(), "main"), followed(t, beta.ID(), "trunk")}}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 4, total)
	commits := make([]string, 0, len(items))
	for _, item := range items {
		commits = append(commits, item.CommitSHA)
	}
	assert.Equal(t, map[string]int{"alpha-main": 2, "beta-trunk": 2}, commitsOf(commits))
}

func TestFindingFinderAnswersNothingForAProjectNeverAnalysedOnItsBranch(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	saveRunOn(t, database, project.ID(), "feature/x", "only-feature", branchEpoch, true, newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID,
		findinglist.Filters{Followed: []findinglist.ProjectBranch{followed(t, project.ID(), "main")}}, 100, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func TestFindingFinderShowsTheFormerBranchUntilTheNewOneHasARun(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	saveRunOn(t, database, project.ID(), "master", "old-master", branchEpoch, true, newFindingsEvidence(t))
	renamed := followed(t, project.ID(), "main")
	renamed.Former = []casefilevo.Branch{branchNamed(t, "master")}
	finder := casefilepostgres.NewFindingFinder(database)

	before, _, err := finder.List(context.Background(), testTenantID, findinglist.Filters{Followed: []findinglist.ProjectBranch{renamed}}, 100, 0)
	require.NoError(t, err)
	saveRunOn(t, database, project.ID(), "main", "new-main", branchEpoch.Add(time.Hour), true, newFindingsEvidence(t))
	after, _, err := finder.List(context.Background(), testTenantID, findinglist.Filters{Followed: []findinglist.ProjectBranch{renamed}}, 100, 0)
	require.NoError(t, err)

	require.NotEmpty(t, before)
	for _, item := range before {
		assert.Equal(t, "old-master", item.CommitSHA)
		assert.Equal(t, "master", item.Branch, "the answer says which branch it comes from")
	}
	require.NotEmpty(t, after)
	for _, item := range after {
		assert.Equal(t, "new-main", item.CommitSHA)
		assert.Equal(t, "main", item.Branch)
	}
}

func TestFindingFinderAnswersNothingWithoutAnyFollowedBranch(t *testing.T) {
	database := setupDB(t)
	project := insertTestProject(t, database)
	saveRunOn(t, database, project.ID(), "main", "on-main", branchEpoch, true, newFindingsEvidence(t))

	items, total, err := casefilepostgres.NewFindingFinder(database).List(context.Background(), testTenantID, findinglist.Filters{}, 100, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, items)
}

func onMain(t *testing.T, ids ...projectvo.ProjectID) []findinglist.ProjectBranch {
	t.Helper()
	pairs := make([]findinglist.ProjectBranch, 0, len(ids))
	for _, id := range ids {
		pairs = append(pairs, followed(t, id, "main"))
	}
	return pairs
}

func TestFindingsOfAProjectAreThoseOfItsDefaultBranchWhileAPullRequestIsRed(t *testing.T) {
	database := setupDB(t)
	ctx := context.Background()
	project := insertProjectKeyed(t, database, "service")
	saveRunOn(t, database, project.ID(), "main", "good-on-main", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, database, project.ID(), "feature/x", "red-pull-request", branchEpoch.Add(time.Hour), true, newFindingsEvidence(t), repeatedFindingEvidence(t, "eslint", "fp-pr-only"))
	keys := projectkeys.New(getkeys.NewHandler(projectpostgres.NewProjectFinder(database)))
	followedResolver := followedbranches.New(getfollowedbranches.NewHandler(projectpostgres.NewProjectFinder(database)))
	listFindings := findinglist.NewHandler(casefilepostgres.NewFindingFinder(database), gavelspaceprojects.New(getprojectids.NewHandler(gspostgres.NewGavelspaceFinder(database))), keys, followedResolver)

	byProject, err := findinglist.NewQuery(testTenantID.String(), findinglist.Criteria{ProjectID: project.ID().String()}, 100, 0)
	require.NoError(t, err)
	found, err := listFindings.Execute(ctx, byProject)
	require.NoError(t, err)
	everything, err := findinglist.NewQuery(testTenantID.String(), findinglist.Criteria{}, 100, 0)
	require.NoError(t, err)
	all, err := listFindings.Execute(ctx, everything)
	require.NoError(t, err)

	for _, result := range []findinglist.Result{found, all} {
		assert.Equal(t, 2, result.Total)
		for _, item := range result.Items {
			assert.Equal(t, "good-on-main", item.CommitSHA)
			assert.Equal(t, "service", item.ProjectKey)
		}
	}
}

func TestCaseFilesCanBeListedByBranchThroughTheHandler(t *testing.T) {
	database := setupDB(t)
	project := insertProjectKeyed(t, database, "service")
	saveRunOn(t, database, project.ID(), "main", "on-main", branchEpoch, true)
	saveRunOn(t, database, project.ID(), "feature/x", "on-feature", branchEpoch.Add(time.Hour), true)
	listCaseFiles := casefilelist.NewHandler(casefilepostgres.NewCaseFileFinder(database), gavelspaceprojects.New(getprojectids.NewHandler(gspostgres.NewGavelspaceFinder(database))), memory.LocalRegistry{}, projectkeys.New(getkeys.NewHandler(projectpostgres.NewProjectFinder(database))))

	query, err := casefilelist.NewQuery(testTenantID.String(), casefilelist.Criteria{ProjectID: project.ID().String(), Branch: "feature/x"}, 10, 0)
	require.NoError(t, err)
	result, err := listCaseFiles.Execute(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	assert.Equal(t, "on-feature", result.Items[0].CommitSHA)
}

func TestFindingsOfTheTenantSurviveAProjectStoredWithABranchTheDomainRefuses(t *testing.T) {
	database := setupDB(t)
	detached := insertProjectKeyed(t, database, "detached")
	healthy := insertProjectKeyed(t, database, "healthy")
	saveRunOn(t, database, detached.ID(), "main", "detached-main", branchEpoch, true, newFindingsEvidence(t))
	saveRunOn(t, database, healthy.ID(), "main", "healthy-main", branchEpoch, true, newFindingsEvidence(t))
	_, err := database.ExecContext(context.Background(), "UPDATE projects SET default_branch = 'HEAD' WHERE id = ?", detached.ID().UUID())
	require.NoError(t, err)
	listFindings := findinglist.NewHandler(casefilepostgres.NewFindingFinder(database),
		gavelspaceprojects.New(getprojectids.NewHandler(gspostgres.NewGavelspaceFinder(database))),
		projectkeys.New(getkeys.NewHandler(projectpostgres.NewProjectFinder(database))),
		followedbranches.New(getfollowedbranches.NewHandler(projectpostgres.NewProjectFinder(database))))

	query, err := findinglist.NewQuery(testTenantID.String(), findinglist.Criteria{}, 100, 0)
	require.NoError(t, err)
	result, err := listFindings.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Total)
	for _, item := range result.Items {
		assert.Equal(t, "healthy-main", item.CommitSHA)
	}
}
