package casefileverdicts_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	gavelspacepostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	"github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var epoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

type wiring struct {
	db   *database.DB
	list *pleadinglist.Handler
	get  *pleadingget.Handler
}

func setup(t *testing.T) wiring {
	t.Helper()
	testDB := testkit.TestDB(t)
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		testTenant.UUID(), "test-tenant", "Test Tenant", "active", database.Now())
	require.NoError(t, err)
	finder := pleadingpostgres.NewPleadingFinder(testDB)
	verdicts := casefileverdicts.New(latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(testDB)))
	gavelspaces := gavelspaceprojects.New(getprojectids.NewHandler(gavelspacepostgres.NewGavelspaceFinder(testDB)))
	return wiring{db: testDB, list: pleadinglist.NewHandler(finder, gavelspaces, verdicts), get: pleadingget.NewHandler(finder, verdicts)}
}

func (world wiring) project(t *testing.T, key string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(world.db).Save(context.Background(), project))
	return project
}

func (world wiring) pleading(t *testing.T, project projectagg.Project, number int, sha string) pleadingagg.Pleading {
	t.Helper()
	pleading, err := pleadingagg.FilePleading(testTenant, project.ID(), number, fmt.Sprintf("PR #%d", number), "alice", "feature", "main", sha)
	require.NoError(t, err)
	require.NoError(t, pleadingpostgres.NewRepository(world.db).Save(context.Background(), pleading))
	return pleading
}

func (world wiring) caseFile(t *testing.T, project projectagg.Project, sha string, startedAt time.Time, judged, passed bool) string {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA(sha)
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenant, project.ID(), commit, branch, startedAt, startedAt)
	require.NoError(t, err)
	repo := casefilepostgres.NewRepository(world.db)
	require.NoError(t, repo.Save(context.Background(), caseFile))
	if !judged {
		return caseFile.ID().String()
	}
	judgment, err := verdict.Compose([]verdict.Ruling{
		verdict.NewRuling(evidence.SubtypeCodeQuality, passed, "1 error found (max 0)"),
		verdict.NewRuling(evidence.SubtypeCoverage, true, "85.3% coverage (min 80.0%)"),
	}, startedAt)
	require.NoError(t, err)
	reconstituted, err := casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenant, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.Evidences(), &judgment, false, 1)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), reconstituted))
	return caseFile.ID().String()
}

func (world wiring) gavelspace(t *testing.T, name string, projects ...projectagg.Project) {
	t.Helper()
	_, err := world.db.ExecContext(context.Background(), "INSERT INTO gavelspaces (name, tenant_id) VALUES (?, ?)", name, testTenant.UUID())
	require.NoError(t, err)
	for _, project := range projects {
		_, err = world.db.ExecContext(context.Background(),
			"INSERT INTO gavelspace_projects (gavelspace_name, project_id, tenant_id) VALUES (?, ?, ?)", name, project.ID().UUID(), testTenant.UUID())
		require.NoError(t, err)
	}
}

func (world wiring) listAll(t *testing.T, projectID, gavelspace string) pleadinglist.Result {
	t.Helper()
	query, err := pleadinglist.NewQuery(testTenant.String(), projectID, "", gavelspace, 50, 0)
	require.NoError(t, err)
	result, err := world.list.Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func (world wiring) detail(t *testing.T, pleading pleadingagg.Pleading) *pleadingget.PleadingDetail {
	t.Helper()
	query, err := pleadingget.NewQuery(testTenant.String(), pleading.ID().String())
	require.NoError(t, err)
	detail, err := world.get.Execute(context.Background(), query)
	require.NoError(t, err)
	return detail
}

func gateOf(items []pleadinglist.PleadingSummary, id string) *pleadinglist.GateResult {
	for _, item := range items {
		if item.ID == id {
			return item.GateResult
		}
	}
	return nil
}

func TestTwoProjectsAnalysedOnTheSameCommitEachShowTheirOwnVerdict(t *testing.T) {
	world := setup(t)
	alpha, beta := world.project(t, "alpha"), world.project(t, "beta")
	prAlpha, prBeta := world.pleading(t, alpha, 1, "shared-sha"), world.pleading(t, beta, 1, "shared-sha")
	world.caseFile(t, alpha, "shared-sha", epoch, true, true)
	world.caseFile(t, beta, "shared-sha", epoch.Add(time.Hour), true, false)

	items := world.listAll(t, "", "").Items

	require.Len(t, items, 2)
	require.NotNil(t, gateOf(items, prAlpha.ID().String()))
	assert.True(t, gateOf(items, prAlpha.ID().String()).Passed)
	require.NotNil(t, gateOf(items, prBeta.ID().String()))
	assert.False(t, gateOf(items, prBeta.ID().String()).Passed)

	detailAlpha, detailBeta := world.detail(t, prAlpha), world.detail(t, prBeta)
	require.NotNil(t, detailAlpha.GateResult)
	assert.True(t, detailAlpha.GateResult.Passed)
	require.Len(t, detailAlpha.GateResult.Conditions, 2)
	assert.Equal(t, "Code quality", detailAlpha.GateResult.Conditions[0].Label)
	assert.True(t, detailAlpha.GateResult.Conditions[0].Passed)
	require.NotNil(t, detailBeta.GateResult)
	assert.False(t, detailBeta.GateResult.Passed)
	assert.False(t, detailBeta.GateResult.Conditions[0].Passed)
}

func TestTheLatestCaseFileOfTheProjectOnTheCommitDecides(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	world.caseFile(t, project, "sha-1", epoch.Add(time.Hour), true, true)
	world.caseFile(t, project, "sha-1", epoch, true, false)

	require.NotNil(t, world.detail(t, pleading).GateResult)
	assert.False(t, world.detail(t, pleading).GateResult.Passed)
	assert.False(t, gateOf(world.listAll(t, "", "").Items, pleading.ID().String()).Passed)
}

func TestAPleadingWithoutCaseFileOrWithOneNotJudgedYetHasNoGateResult(t *testing.T) {
	world := setup(t)
	alpha, beta := world.project(t, "alpha"), world.project(t, "beta")
	withoutCaseFile := world.pleading(t, alpha, 1, "sha-none")
	notJudged := world.pleading(t, beta, 1, "sha-open")
	world.caseFile(t, beta, "sha-open", epoch, false, false)

	items := world.listAll(t, "", "").Items

	require.Len(t, items, 2)
	assert.Nil(t, gateOf(items, withoutCaseFile.ID().String()))
	assert.Nil(t, gateOf(items, notJudged.ID().String()))
	assert.Nil(t, world.detail(t, withoutCaseFile).GateResult)
	assert.Nil(t, world.detail(t, notJudged).GateResult)
}

func TestACaseFileOfAnotherTenantOnTheSameProjectAndCommitIsNotTheVerdict(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := world.db.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", database.Now())
	require.NoError(t, err)
	foreign := world.caseFile(t, project, "sha-1", epoch, true, true)
	_, err = world.db.ExecContext(context.Background(), "UPDATE casefiles SET tenant_id = ? WHERE id = ?", otherTenant.UUID(), foreign)
	require.NoError(t, err)

	assert.Nil(t, gateOf(world.listAll(t, "", "").Items, pleading.ID().String()))
	assert.Nil(t, world.detail(t, pleading).GateResult)
}

func TestTheGavelspaceFilterKeepsOnlyItsProjectsAndAnUnknownOneIsEmpty(t *testing.T) {
	world := setup(t)
	alpha, beta, gamma := world.project(t, "alpha"), world.project(t, "beta"), world.project(t, "gamma")
	world.pleading(t, alpha, 1, "sha-a")
	world.pleading(t, beta, 1, "sha-b")
	world.pleading(t, gamma, 1, "sha-c")
	world.gavelspace(t, "monorepo", alpha, gamma)
	world.gavelspace(t, "empty")

	result := world.listAll(t, "", "monorepo")

	assert.Equal(t, 2, result.Total)
	projects := make([]string, 0, 2)
	for _, item := range result.Items {
		projects = append(projects, item.ProjectID)
	}
	assert.ElementsMatch(t, []string{alpha.ID().String(), gamma.ID().String()}, projects)

	for _, name := range []string{"empty", "unknown"} {
		result = world.listAll(t, "", name)
		assert.Zero(t, result.Total, name)
		assert.Empty(t, result.Items, name)
	}
}
