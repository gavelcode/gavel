package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	gspostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectrefs"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectgetsummaries "github.com/usegavel/gavel/core/project/application/getsummaries"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectcasefileanalyses "github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func setupDB(t *testing.T) *database.DB {
	testDB := testkit.TestDB(t)
	seedTenant(t, testDB)
	return testDB
}

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func seedTenant(t *testing.T, testDB *database.DB) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		testTenantID.UUID(), "test-tenant", "Test Tenant", "active", database.Now())
	require.NoError(t, err)
}

func insertProject(t *testing.T, testDB *database.DB, key, name string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	repo := projectpostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func insertGavelspaceWithProjects(t *testing.T, testDB *database.DB, name string, projects []projectagg.Project) gavelspaceagg.Gavelspace {
	t.Helper()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, name))
	require.NoError(t, err)
	now := time.Now().UTC()
	for _, project := range projects {
		ref, err := gavelspacevo.NewProjectRef(project.ID(), project.Pattern())
		require.NoError(t, err)
		require.NoError(t, gavelspace.AddProject(ref, now))
	}
	repo := gspostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), gavelspace))
	return gavelspace
}

func insertCaseFileWithPassingVerdict(t *testing.T, testDB *database.DB, projectID projectvo.ProjectID, commitSHA string) {
	t.Helper()
	startedAt := time.Now().UTC()
	commitSHA1, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenantID, projectID, commitSHA1, branch1, startedAt, startedAt)
	require.NoError(t, err)

	fp, err := finding.NewFingerprintID("fp-" + commitSHA)
	require.NoError(t, err)
	findingObj, err := finding.NewFinding("pmd", "Rule1", finding.SeverityError, "Foo.java", 1, "msg", fp)
	require.NoError(t, err)
	fc, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{findingObj})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), fc, startedAt)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(ev, startedAt))

	ruling := verdict.NewRuling(evidence.SubtypeCodeQuality, true, "0 errors")
	verdictResult, err := verdict.Compose([]verdict.Ruling{ruling}, startedAt)
	require.NoError(t, err)
	repo := casefilepostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(
		caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.CommitSeenAt(), caseFile.Evidences(), &verdictResult, nil, false,
		1,
	)
	require.NoError(t, err)

	require.NoError(t, repo.Save(context.Background(), caseFile))
}

func TestRepoSaveAndFindByName(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	project := insertProject(t, testDB, "core", "Core")

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"))
	require.NoError(t, err)
	now := time.Now().UTC()
	ref, err := gavelspacevo.NewProjectRef(project.ID(), project.Pattern())
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref, now))

	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, gavelspace.ID(), found.ID())
	require.Len(t, found.Projects(), 1)
	assert.Equal(t, project.ID(), found.Projects()[0].ID())
	assert.Equal(t, "//core/...", found.Projects()[0].TargetPattern())
}

func TestRepoSaveUpdatesExistingGavelspace(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	projectAlpha := insertProject(t, testDB, "alpha", "Alpha")
	projectBeta := insertProject(t, testDB, "beta", "Beta")

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "evolving"))
	require.NoError(t, err)
	now := time.Now().UTC()
	ref, err := gavelspacevo.NewProjectRef(projectAlpha.ID(), projectAlpha.Pattern())
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref, now))
	require.NoError(t, repo.Save(ctx, gavelspace))

	ref2, err := gavelspacevo.NewProjectRef(projectBeta.ID(), projectBeta.Pattern())
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref2, now))
	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Len(t, found.Projects(), 2)
}

func TestRepoFindByNameNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)

	name, err := gavelspacevo.NewGavelspaceID("nonexistent")
	require.NoError(t, err)

	_, err = repo.FindByName(context.Background(), testTenantID, name)
	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestRepoFindByNameReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)

	insertGavelspaceWithProjects(t, testDB, "ctx-test", nil)

	name, err := gavelspacevo.NewGavelspaceID("ctx-test")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByName(ctx, testTenantID, name)
	assert.Error(t, err)
}

func TestRepoSaveReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "will-fail"))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = repo.Save(ctx, gavelspace)
	assert.Error(t, err)
}

func TestRepoSaveWithEmptyProjects(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "empty"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Empty(t, found.Projects())
}

func TestFinderList(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()

	projectAlpha := insertProject(t, testDB, "alpha", "Alpha")
	projectBeta := insertProject(t, testDB, "beta", "Beta")
	insertGavelspaceWithProjects(t, testDB, "mono-a", []projectagg.Project{projectAlpha, projectBeta})
	insertGavelspaceWithProjects(t, testDB, "mono-b", nil)

	items, total, err := finder.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 2)

	assert.Equal(t, "mono-a", items[0].Name)
	assert.Equal(t, 2, items[0].ProjectCount)
	assert.False(t, items[0].CreatedAt.IsZero())

	assert.Equal(t, "mono-b", items[1].Name)
	assert.Equal(t, 0, items[1].ProjectCount)
}

func TestFinderListPagination(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()

	for index := range 3 {
		insertGavelspaceWithProjects(t, testDB, fmt.Sprintf("page-%d", index), nil)
	}

	items, total, err := finder.List(ctx, testTenantID, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, items, 2)

	items2, _, err := finder.List(ctx, testTenantID, 2, 2)
	require.NoError(t, err)
	assert.Len(t, items2, 1)
}

func TestFinderListReturnsEmptyWhenNoGavelspaces(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	items, total, err := finder.List(context.Background(), testTenantID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestFinderListReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := finder.List(ctx, testTenantID, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "count gavelspaces")
}

func TestFinderGetByName(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()

	project := insertProject(t, testDB, "core", "Core")
	insertGavelspaceWithProjects(t, testDB, "detail-test", []projectagg.Project{project})

	record, err := finder.GetByName(ctx, testTenantID, "detail-test")
	require.NoError(t, err)
	assert.Equal(t, "detail-test", record.Name)
	assert.False(t, record.CreatedAt.IsZero())
	assert.Equal(t, []string{project.ID().String()}, record.ProjectIDs)
}

func TestFinderGetByNameIgnoresTheProjectsOfAnotherGavelspace(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	mine := insertProject(t, testDB, "mine", "Mine")
	other := insertProject(t, testDB, "other", "Other")
	insertGavelspaceWithProjects(t, testDB, "first", []projectagg.Project{mine})
	insertGavelspaceWithProjects(t, testDB, "second", []projectagg.Project{other})

	record, err := finder.GetByName(context.Background(), testTenantID, "first")
	require.NoError(t, err)
	assert.Equal(t, []string{mine.ID().String()}, record.ProjectIDs)
}

func TestGetHandlerAnswersWithTheKeyNameAndLatestVerdictOfEachProjectOrderedByName(t *testing.T) {
	testDB := setupDB(t)
	ctx := context.Background()

	zeta := insertProject(t, testDB, "a-key", "Zeta")
	judged := insertProject(t, testDB, "z-key", "Judged")
	insertGavelspaceWithProjects(t, testDB, "verdict-test", []projectagg.Project{zeta, judged})
	insertCaseFileWithPassingVerdict(t, testDB, judged.ID(), "sha-pass")
	handler := gsget.NewHandler(
		gspostgres.NewGavelspaceFinder(testDB),
		projectrefs.New(projectgetsummaries.NewHandler(projectpostgres.NewProjectFinder(testDB), projectcasefileanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(testDB))))),
	)
	query, err := gsget.NewQuery(testTenantID.String(), "verdict-test")
	require.NoError(t, err)

	detail, err := handler.Execute(ctx, query)

	require.NoError(t, err)
	assert.Equal(t, "verdict-test", detail.Name)
	assert.Equal(t, []gsget.ProjectRefView{
		{ID: judged.ID().String(), Key: "z-key", Name: "Judged", DefaultBranch: "main", LatestVerdict: "pass"},
		{ID: zeta.ID().String(), Key: "a-key", Name: "Zeta", DefaultBranch: "main"},
	}, detail.Projects)
}

func TestFinderGetByNameNotFound(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	_, err := finder.GetByName(context.Background(), testTenantID, "nonexistent")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavelspace not found")
}

func TestFinderGetByNameReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	insertGavelspaceWithProjects(t, testDB, "ctx-get", nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := finder.GetByName(ctx, testTenantID, "ctx-get")
	assert.Error(t, err)
}

func TestFinderGetByNameWithEmptyProjects(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)

	insertGavelspaceWithProjects(t, testDB, "no-projects", nil)

	detail, err := finder.GetByName(context.Background(), testTenantID, "no-projects")
	require.NoError(t, err)
	assert.Equal(t, "no-projects", detail.Name)
	assert.Empty(t, detail.ProjectIDs)
}

func TestFinderListReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()

	insertGavelspaceWithProjects(t, testDB, "bad-ts", nil)

	_, err := testDB.ExecContext(ctx,
		"UPDATE gavelspaces SET created_at = 'not-a-date' WHERE name = ?", "bad-ts")
	require.NoError(t, err)

	_, _, err = finder.List(ctx, testTenantID, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestFinderGetByNameReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()

	insertGavelspaceWithProjects(t, testDB, "bad-ts-get", nil)

	_, err := testDB.ExecContext(ctx,
		"UPDATE gavelspaces SET created_at = 'not-a-date' WHERE name = ?", "bad-ts-get")
	require.NoError(t, err)

	_, err = finder.GetByName(ctx, testTenantID, "bad-ts-get")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestFinderListReturnsErrorOnDataQuerySchemaCorruption(t *testing.T) {
	testDB := setupDB(t)
	ctx := context.Background()

	insertGavelspaceWithProjects(t, testDB, "schema-break", nil)

	_, err := testDB.ExecContext(ctx,
		"ALTER TABLE gavelspaces RENAME COLUMN created_at TO created_at_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspaces RENAME COLUMN created_at_corrupted TO created_at")
	})

	finder := gspostgres.NewGavelspaceFinder(testDB)
	_, _, err = finder.List(ctx, testTenantID, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "list gavelspaces")
}

func TestFinderGetByNameReturnsErrorWhenItsProjectsCannotBeRead(t *testing.T) {
	testDB := setupDB(t)
	ctx := context.Background()

	project := insertProject(t, testDB, "ref-break", "Ref Break")
	insertGavelspaceWithProjects(t, testDB, "proj-ref-break", []projectagg.Project{project})

	_, err := testDB.ExecContext(ctx,
		"ALTER TABLE gavelspace_projects RENAME TO gavelspace_projects_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspace_projects_corrupted RENAME TO gavelspace_projects")
	})

	finder := gspostgres.NewGavelspaceFinder(testDB)
	_, err = finder.GetByName(ctx, testTenantID, "proj-ref-break")
	assert.Error(t, err)
}

func TestRepoSaveReturnsErrorOnForeignKeyViolation(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "fk-fail"))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, gavelspace))

	fakeID := projectvo.NewProjectID(uuid.New())
	ref, err := gavelspacevo.NewProjectRef(fakeID, projecttest.TargetPattern(t, "//fake/..."))
	require.NoError(t, err)
	require.NoError(t, gavelspace.AddProject(ref, time.Now().UTC()))

	err = repo.Save(ctx, gavelspace)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "replace project refs")
}

func TestRepoFindByNameReturnsErrorOnProjectRefSchemaCorruption(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	project := insertProject(t, testDB, "repo-break", "Repo Break")
	gavelspace := insertGavelspaceWithProjects(t, testDB, "repo-schema", []projectagg.Project{project})

	_, err := testDB.ExecContext(ctx,
		"ALTER TABLE gavelspace_projects RENAME COLUMN target_pattern TO target_pattern_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspace_projects RENAME COLUMN target_pattern_corrupted TO target_pattern")
	})

	_, err = repo.FindByName(ctx, testTenantID, gavelspace.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load project refs")
}

func TestRepoFindByNameReturnsErrorOnCorruptedTargetPattern(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	project := insertProject(t, testDB, "corrupt-ref", "Corrupt Ref")
	gavelspace := insertGavelspaceWithProjects(t, testDB, "corrupt-pattern", []projectagg.Project{project})

	_, err := testDB.ExecContext(ctx,
		"UPDATE gavelspace_projects SET target_pattern = '' WHERE gavelspace_name = ?",
		gavelspace.ID().String())
	require.NoError(t, err)

	_, err = repo.FindByName(ctx, testTenantID, gavelspace.ID())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "project ref")
}

func TestFinderProjectIDsOfListsTheProjectsOfTheGavelspaceOnly(t *testing.T) {
	testDB := setupDB(t)
	inside := insertProject(t, testDB, "inside", "Inside")
	other := insertProject(t, testDB, "other", "Other")
	insertGavelspaceWithProjects(t, testDB, "mine", []projectagg.Project{inside})
	insertGavelspaceWithProjects(t, testDB, "theirs", []projectagg.Project{other})

	ids, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), testTenantID, "mine")

	require.NoError(t, err)
	assert.Equal(t, []string{inside.ID().String()}, ids)
}

func TestFinderProjectIDsOfAnUnknownGavelspaceIsEmptyNotAnError(t *testing.T) {
	testDB := setupDB(t)

	ids, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), testTenantID, "nowhere")

	require.NoError(t, err)
	assert.Empty(t, ids)
}

func TestFinderProjectIDsOfIgnoresTheGavelspaceOfAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	project := insertProject(t, testDB, "inside", "Inside")
	insertGavelspaceWithProjects(t, testDB, "mine", []projectagg.Project{project})

	ids, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), tenant.NewTenantID(uuid.New()), "mine")

	require.NoError(t, err)
	assert.Empty(t, ids)
}

func TestFinderProjectIDsOfReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(ctx, testTenantID, "mine")

	require.Error(t, err)
}
