package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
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
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	gspostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectrefs"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectgetfollowedbranches "github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	projectgetsummaries "github.com/usegavel/gavel/core/project/application/getsummaries"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectcasefileanalyses "github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func setupDB(t *testing.T) *database.DB {
	t.Helper()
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
	now := time.Now().UTC()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, name), now)
	require.NoError(t, err)
	for _, project := range projects {
		require.NoError(t, gavelspace.Register(project.ID(), now))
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

	now := time.Now().UTC()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"), now)
	require.NoError(t, err)
	require.NoError(t, gavelspace.Register(project.ID(), now))

	require.NoError(t, repo.Save(ctx, gavelspace))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, gavelspace.ID(), found.ID())
	assert.Equal(t, 1, found.Version())
	require.Len(t, found.Projects(), 1)
	assert.Equal(t, project.ID(), found.Projects()[0])
}

func TestRepoSaveUpdatesExistingGavelspace(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	projectAlpha := insertProject(t, testDB, "alpha", "Alpha")
	projectBeta := insertProject(t, testDB, "beta", "Beta")

	now := time.Now().UTC()
	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "evolving"), now)
	require.NoError(t, err)
	require.NoError(t, gavelspace.Register(projectAlpha.ID(), now))
	require.NoError(t, repo.Save(ctx, gavelspace))

	saved, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	require.NoError(t, saved.Register(projectBeta.ID(), now))
	require.NoError(t, repo.Save(ctx, saved))

	found, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Len(t, found.Projects(), 2)
	assert.Equal(t, 2, found.Version())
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

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "will-fail"), time.Now().UTC())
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

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "empty"), time.Now().UTC())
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
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read of the gavelspace list")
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
		projectrefs.New(projectgetsummaries.NewHandler(projectpostgres.NewProjectFinder(testDB), projectcasefileanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(testDB), followedbranches.New(projectgetfollowedbranches.NewHandler(projectpostgres.NewProjectFinder(testDB))))))),
	)
	query, err := gsget.NewQuery(testTenantID.String(), "verdict-test")
	require.NoError(t, err)

	detail, err := handler.Execute(ctx, query)

	require.NoError(t, err)
	assert.Equal(t, "verdict-test", detail.Name)
	assert.Equal(t, []gsget.ProjectRefView{
		{ID: judged.ID().String(), Key: "z-key", Name: "Judged", DefaultBranch: "main", LatestVerdict: "pass", JudgedByGate: true},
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
	require.Error(t, err)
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
	require.Error(t, err)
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
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspaces RENAME COLUMN created_at_corrupted TO created_at")
		require.NoError(t, cleanupErr)
	})

	finder := gspostgres.NewGavelspaceFinder(testDB)
	_, _, err = finder.List(ctx, testTenantID, 10, 0)
	require.Error(t, err)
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
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspace_projects_corrupted RENAME TO gavelspace_projects")
		require.NoError(t, cleanupErr)
	})

	finder := gspostgres.NewGavelspaceFinder(testDB)
	_, err = finder.GetByName(ctx, testTenantID, "proj-ref-break")
	assert.Error(t, err)
}

func TestRepoSaveReturnsErrorOnForeignKeyViolation(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	gavelspace, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "fk-fail"), time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, gavelspace))

	saved, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	require.NoError(t, saved.Register(projectvo.NewProjectID(uuid.New()), time.Now().UTC()))

	err = repo.Save(ctx, saved)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replace project refs")
	after, err := repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, after.Version(), "a save that fails leaves the gavelspace as it was")
}

func TestRepoFindByNameReturnsErrorOnProjectRefSchemaCorruption(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()

	project := insertProject(t, testDB, "repo-break", "Repo Break")
	gavelspace := insertGavelspaceWithProjects(t, testDB, "repo-schema", []projectagg.Project{project})

	_, err := testDB.ExecContext(ctx,
		"ALTER TABLE gavelspace_projects RENAME COLUMN project_id TO project_id_corrupted")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := testDB.ExecContext(context.Background(),
			"ALTER TABLE gavelspace_projects RENAME COLUMN project_id_corrupted TO project_id")
		require.NoError(t, cleanupErr)
	})

	_, err = repo.FindByName(ctx, testTenantID, gavelspace.ID())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query gavelspace")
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

func TestFinderProjectIDsOfAGavelspaceWithoutProjectsIsEmptyNotAnError(t *testing.T) {
	testDB := setupDB(t)
	insertGavelspaceWithProjects(t, testDB, "bare", nil)

	ids, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), testTenantID, "bare")

	require.NoError(t, err)
	assert.Empty(t, ids)
}

func TestFinderProjectIDsOfAnUnknownGavelspaceIsNotFound(t *testing.T) {
	testDB := setupDB(t)

	_, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), testTenantID, "nowhere")

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestFinderProjectIDsOfIgnoresTheGavelspaceOfAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	project := insertProject(t, testDB, "inside", "Inside")
	insertGavelspaceWithProjects(t, testDB, "mine", []projectagg.Project{project})

	_, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(context.Background(), tenant.NewTenantID(uuid.New()), "mine")

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestFinderProjectIDsOfReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := gspostgres.NewGavelspaceFinder(testDB).ProjectIDsOf(ctx, testTenantID, "mine")

	require.Error(t, err)
}

func TestSavingANewGavelspaceWhoseNameIsTakenIsRefusedAndKeepsTheOneThatWasThere(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	project := insertProject(t, testDB, "core", "Core")
	insertGavelspaceWithProjects(t, testDB, "taken", []projectagg.Project{project})
	again, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "taken"), time.Now().UTC())
	require.NoError(t, err)

	err = repo.Save(context.Background(), again)

	require.ErrorIs(t, err, gavelspaceagg.ErrNameTaken)
	kept, err := repo.FindByName(context.Background(), testTenantID, again.ID())
	require.NoError(t, err)
	assert.Equal(t, []projectvo.ProjectID{project.ID()}, kept.Projects())
}

func TestTheSameNameInAnotherTenantIsAnotherGavelspace(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	otherTenant := tenant.NewTenantID(uuid.MustParse("44444444-4444-4444-4444-444444444444"))
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other", "active", database.Now())
	require.NoError(t, err)
	insertGavelspaceWithProjects(t, testDB, "shared-name", nil)
	theirs, err := gavelspaceagg.NewGavelspace(otherTenant, gavelspacetest.ID(t, "shared-name"), time.Now().UTC())
	require.NoError(t, err)

	require.NoError(t, repo.Save(context.Background(), theirs))
}

func TestTwoSavesOfTheSameVersionLeaveOneAndRefuseTheOther(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	first := insertProject(t, testDB, "first", "First")
	second := insertProject(t, testDB, "second", "Second")
	insertGavelspaceWithProjects(t, testDB, "race", nil)
	name := gavelspacetest.ID(t, "race")
	one, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	other, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, one.Register(first.ID(), time.Now().UTC()))
	require.NoError(t, other.Register(second.ID(), time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, one))
	err = repo.Save(ctx, other)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	kept, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	assert.Equal(t, []projectvo.ProjectID{first.ID()}, kept.Projects())
	assert.Equal(t, 2, kept.Version())
}

func TestSavingAGavelspaceDeletedMeanwhileIsAConflictAndDoesNotBringItBack(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	insertGavelspaceWithProjects(t, testDB, "gone", nil)
	name := gavelspacetest.ID(t, "gone")
	held, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, testTenantID, name))
	require.NoError(t, held.Register(project.ID(), time.Now().UTC()))

	err = repo.Save(ctx, held)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	_, err = repo.FindByName(ctx, testTenantID, name)
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestTwoCreatedAtOnceLeaveOneAndRefuseTheOtherWithTheNameTaken(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	results := make(chan error, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			created, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "twin"), time.Now().UTC())
			if err != nil {
				results <- err
				return
			}
			results <- repo.Save(context.Background(), created)
		}()
	}
	group.Wait()
	close(results)

	taken := 0
	for err := range results {
		if err != nil {
			require.ErrorIs(t, err, gavelspaceagg.ErrNameTaken)
			taken++
		}
	}
	assert.Equal(t, 1, taken)
}

func TestDeleteRemovesTheGavelspaceAndItsLinksButKeepsTheProjectsAndTheirRuns(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	survivor := insertProject(t, testDB, "cli", "Cli")
	insertGavelspaceWithProjects(t, testDB, "doomed", []projectagg.Project{project})
	insertGavelspaceWithProjects(t, testDB, "kept", []projectagg.Project{survivor})
	insertCaseFileWithPassingVerdict(t, testDB, project.ID(), "sha-kept")

	require.NoError(t, repo.Delete(ctx, testTenantID, gavelspacetest.ID(t, "doomed")))

	_, err := repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, "doomed"))
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	var links, projects, runs int
	require.NoError(t, testDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gavelspace_projects WHERE gavelspace_name = 'doomed'").Scan(&links))
	require.NoError(t, testDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM projects").Scan(&projects))
	require.NoError(t, testDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM casefiles").Scan(&runs))
	assert.Equal(t, 0, links)
	assert.Equal(t, 2, projects)
	assert.Equal(t, 1, runs)
	kept, err := repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, "kept"))
	require.NoError(t, err)
	assert.Equal(t, []projectvo.ProjectID{survivor.ID()}, kept.Projects())
}

func TestDeleteOfAGavelspaceThatIsNotThereOrIsAnotherTenantsIsNotFound(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	insertGavelspaceWithProjects(t, testDB, "mine", nil)

	err := repo.Delete(context.Background(), testTenantID, gavelspacetest.ID(t, "nowhere"))
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)

	err = repo.Delete(context.Background(), tenant.NewTenantID(uuid.New()), gavelspacetest.ID(t, "mine"))
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	_, err = repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, "mine"))
	require.NoError(t, err)
}

func TestFindByNameReadsTheProjectsInOneView(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	alpha := insertProject(t, testDB, "alpha", "Alpha")
	beta := insertProject(t, testDB, "beta", "Beta")
	insertGavelspaceWithProjects(t, testDB, "whole", []projectagg.Project{alpha, beta})

	found, err := repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, "whole"))

	require.NoError(t, err)
	assert.ElementsMatch(t, []projectvo.ProjectID{alpha.ID(), beta.ID()}, found.Projects())
}

func TestRepoAGavelspaceDeletedAndCreatedAgainIsNotTheOneThatWasRead(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	now := time.Now().UTC()
	name := gavelspacetest.ID(t, "my-monorepo")
	insertGavelspaceWithProjects(t, testDB, "my-monorepo", nil)
	read, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, testTenantID, name))
	insertGavelspaceWithProjects(t, testDB, "my-monorepo", nil)
	require.NoError(t, read.Register(project.ID(), now))

	err = repo.Save(ctx, read)

	require.ErrorIs(t, err, gavelspaceagg.ErrConcurrentUpdate)
	found, err := repo.FindByName(ctx, testTenantID, name)
	require.NoError(t, err)
	assert.Empty(t, found.Projects())
}

func TestRepoTheVersionOfAGavelspaceIsNeverUsedAgain(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	name := gavelspacetest.ID(t, "my-monorepo")
	seen := map[int]bool{}
	for range 3 {
		insertGavelspaceWithProjects(t, testDB, "my-monorepo", nil)
		created, err := repo.FindByName(ctx, testTenantID, name)
		require.NoError(t, err)
		require.False(t, seen[created.Version()], "version %d was already used", created.Version())
		seen[created.Version()] = true
		require.NoError(t, created.Register(insertProject(t, testDB, fmt.Sprintf("p%d", len(seen)), "P").ID(), time.Now().UTC()))
		require.NoError(t, repo.Save(ctx, created))
		updated, err := repo.FindByName(ctx, testTenantID, name)
		require.NoError(t, err)
		require.False(t, seen[updated.Version()], "version %d was already used", updated.Version())
		seen[updated.Version()] = true
		require.NoError(t, repo.Delete(ctx, testTenantID, name))
	}
}

func TestRepoAProjectBelongsToOneGavelspaceAtMostAndTheRefusalNamesIt(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	insertGavelspaceWithProjects(t, testDB, "shop", []projectagg.Project{project})
	backend, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "backend"), time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, backend.Register(project.ID(), time.Now().UTC()))

	err = repo.Save(ctx, backend)

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
	var taken *gavelspaceagg.ProjectTakenError
	require.ErrorAs(t, err, &taken)
	assert.Equal(t, "shop", taken.Gavelspace().String())
	assert.Equal(t, failure.Conflict, failure.Of(err))
	_, findErr := repo.FindByName(ctx, testTenantID, backend.ID())
	require.ErrorIs(t, findErr, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestRepoAGavelspaceKeepsItsProjectsWhenItIsSavedAgain(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	other := insertProject(t, testDB, "cli", "Cli")
	shop := insertGavelspaceWithProjects(t, testDB, "shop", []projectagg.Project{project})
	read, err := repo.FindByName(ctx, testTenantID, shop.ID())
	require.NoError(t, err)
	require.NoError(t, read.Register(other.ID(), time.Now().UTC()))

	require.NoError(t, repo.Save(ctx, read))
}

func TestRepoTwoGavelspacesRegisteringTheSameProjectAtOnceLeaveOneOwner(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	project := insertProject(t, testDB, "core", "Core")
	names := []string{"alpha", "beta", "gamma", "delta"}
	for _, name := range names {
		insertGavelspaceWithProjects(t, testDB, name, nil)
	}
	var group sync.WaitGroup
	results := make(chan error, len(names))
	for _, name := range names {
		group.Add(1)
		go func() {
			defer group.Done()
			read, err := repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, name))
			if err != nil {
				results <- err
				return
			}
			if err := read.Register(project.ID(), time.Now().UTC()); err != nil {
				results <- err
				return
			}
			results <- repo.Save(ctx, read)
		}()
	}
	group.Wait()
	close(results)

	won, refused := 0, 0
	for err := range results {
		switch {
		case err == nil:
			won++
		case errors.Is(err, gavelspaceagg.ErrProjectInAnotherGavelspace):
			refused++
		default:
			t.Errorf("unexpected: %v", err)
		}
	}
	assert.Equal(t, 1, won)
	assert.Equal(t, len(names)-1, refused)
}

func TestFinderSaysWhichGavelspaceHasAProjectAndOnlyOfItsTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()
	inShop := insertProject(t, testDB, "core", "Core")
	free := insertProject(t, testDB, "cli", "Cli")
	insertGavelspaceWithProjects(t, testDB, "shop", []projectagg.Project{inShop})

	owner, owned, err := finder.OwnerOf(ctx, testTenantID, inShop.ID())
	require.NoError(t, err)
	assert.True(t, owned)
	assert.Equal(t, "shop", owner)

	_, owned, err = finder.OwnerOf(ctx, testTenantID, free.ID())
	require.NoError(t, err)
	assert.False(t, owned)

	_, owned, err = finder.OwnerOf(ctx, tenant.NewTenantID(uuid.New()), inShop.ID())
	require.NoError(t, err)
	assert.False(t, owned, "a gavelspace of another organization is not asked")
}

func TestRepoMoreRefusalsAtOnceThanConnectionsAllEndWithTheOwnerNamed(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	project := insertProject(t, testDB, "core", "Core")
	insertGavelspaceWithProjects(t, testDB, "shop", []projectagg.Project{project})
	names := make([]string, 0, 8)
	for index := range 8 {
		names = append(names, fmt.Sprintf("late-%d", index))
	}
	pending := make([]gavelspaceagg.Gavelspace, 0, len(names))
	for _, name := range names {
		late, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, name), time.Now().UTC())
		require.NoError(t, err)
		require.NoError(t, late.Register(project.ID(), time.Now().UTC()))
		pending = append(pending, late)
	}
	testDB.SetMaxOpenConns(2)
	t.Cleanup(func() { testDB.SetMaxOpenConns(0) })

	results := make(chan error, len(pending))
	var group sync.WaitGroup
	for _, late := range pending {
		group.Add(1)
		go func() {
			defer group.Done()
			results <- repo.Save(ctx, late)
		}()
	}
	group.Wait()
	close(results)

	for err := range results {
		require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
		var taken *gavelspaceagg.ProjectTakenError
		require.ErrorAs(t, err, &taken)
		assert.Equal(t, "shop", taken.Gavelspace().String())
	}
}

func settleSaves(t *testing.T, saves ...func() error) {
	t.Helper()
	results := make(chan error, len(saves))
	var group sync.WaitGroup
	for _, save := range saves {
		group.Add(1)
		go func() {
			defer group.Done()
			results <- save()
		}()
	}
	group.Wait()
	close(results)
	for err := range results {
		if err == nil || errors.Is(err, gavelspaceagg.ErrProjectInAnotherGavelspace) || errors.Is(err, gavelspaceagg.ErrConcurrentUpdate) {
			continue
		}
		t.Errorf("a save ended with something other than success or a refusal: %v", err)
	}
}

func registering(t *testing.T, repo *gspostgres.Repository, name string, projects ...projectvo.ProjectID) func() error {
	t.Helper()
	return func() error {
		read, err := repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, name))
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		for _, project := range projects {
			if err := read.Register(project, time.Now().UTC()); err != nil {
				return fmt.Errorf("register in %s: %w", name, err)
			}
		}
		if err := repo.Save(context.Background(), read); err != nil {
			return fmt.Errorf("save %s: %w", name, err)
		}
		return nil
	}
}

func TestRepoSavesThatCrossNeverDeadlock(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	for round := range 40 {
		first := insertProject(t, testDB, fmt.Sprintf("a%d", round), "A")
		second := insertProject(t, testDB, fmt.Sprintf("b%d", round), "B")
		left, right := fmt.Sprintf("left-%d", round), fmt.Sprintf("right-%d", round)
		insertGavelspaceWithProjects(t, testDB, left, nil)
		insertGavelspaceWithProjects(t, testDB, right, nil)

		settleSaves(t,
			registering(t, repo, left, first.ID(), second.ID()),
			registering(t, repo, right, second.ID(), first.ID()),
		)
	}
}

func TestRepoTwoGavelspacesThatSwapTheirProjectsNeverDeadlock(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	for round := range 40 {
		first := insertProject(t, testDB, fmt.Sprintf("a%d", round), "A")
		second := insertProject(t, testDB, fmt.Sprintf("b%d", round), "B")
		left, right := fmt.Sprintf("left-%d", round), fmt.Sprintf("right-%d", round)
		insertGavelspaceWithProjects(t, testDB, left, []projectagg.Project{first})
		insertGavelspaceWithProjects(t, testDB, right, []projectagg.Project{second})
		swap := func(name string, give, take projectvo.ProjectID) func() error {
			return func() error {
				read, err := repo.FindByName(ctx, testTenantID, gavelspacetest.ID(t, name))
				if err != nil {
					return fmt.Errorf("read %s: %w", name, err)
				}
				if err := read.Remove(give, time.Now().UTC()); err != nil {
					return fmt.Errorf("remove from %s: %w", name, err)
				}
				if err := read.Register(take, time.Now().UTC()); err != nil {
					return fmt.Errorf("register in %s: %w", name, err)
				}
				if err := repo.Save(ctx, read); err != nil {
					return fmt.Errorf("save %s: %w", name, err)
				}
				return nil
			}
		}

		settleSaves(t, swap(left, first.ID(), second.ID()), swap(right, second.ID(), first.ID()))
	}
}

func TestRepoADeleteAndASaveThatCrossNeverDeadlock(t *testing.T) {
	testDB := setupDB(t)
	repo := gspostgres.NewRepository(testDB)
	ctx := context.Background()
	for round := range 40 {
		first := insertProject(t, testDB, fmt.Sprintf("a%d", round), "A")
		left, right := fmt.Sprintf("left-%d", round), fmt.Sprintf("right-%d", round)
		insertGavelspaceWithProjects(t, testDB, left, []projectagg.Project{first})
		insertGavelspaceWithProjects(t, testDB, right, nil)

		settleSaves(t,
			func() error {
				if err := repo.Delete(ctx, testTenantID, gavelspacetest.ID(t, left)); err != nil {
					return fmt.Errorf("delete %s: %w", left, err)
				}
				return nil
			},
			registering(t, repo, right, first.ID()),
		)
	}
}
