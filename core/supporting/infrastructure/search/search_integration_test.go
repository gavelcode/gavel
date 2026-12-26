package search_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/supporting/application/search"
	searchinfra "github.com/usegavel/gavel/core/supporting/infrastructure/search"
)

func seedTenant(t *testing.T, connection *database.DB, slugText string) tenantvo.TenantID {
	t.Helper()
	slug, err := tenantvo.NewSlug(slugText)
	require.NoError(t, err)
	tenant, err := tenantagg.NewTenant(slug, organizationtest.TenantDisplayName(t, "Tenant "+slugText), time.Now().UTC())
	require.NoError(t, err)
	tenant.ClearEvents()
	require.NoError(t, pgorg.NewTenantRepo(connection).Save(context.Background(), tenant))
	return tenant.ID()
}

func seedProject(t *testing.T, connection *database.DB, owner tenantvo.TenantID, key, name string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(owner, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(connection).Save(context.Background(), project))
	return project
}

func seedCaseFile(t *testing.T, connection *database.DB, owner tenantvo.TenantID, project projectagg.Project, commitSHA, branch string, withFindings bool) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	sha, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	name, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(owner, project.ID(), sha, name, now, now)
	require.NoError(t, err)
	if withFindings {
		fingerprint, err := finding.NewFingerprintID("fp-" + commitSHA)
		require.NoError(t, err)
		found, err := finding.NewFinding("pmd", "UnusedVariable", finding.SeverityWarning, "src/Foo.java", 10, "unused var x", fingerprint)
		require.NoError(t, err)
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{found})
		require.NoError(t, err)
		collected, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), content, now)
		require.NoError(t, err)
		require.NoError(t, caseFile.AddEvidence(collected, now))
	}
	require.NoError(t, casefilepostgres.NewRepository(connection).Save(context.Background(), caseFile))
	return caseFile
}

func newHandler(connection *database.DB) *search.Handler {
	return search.NewHandler(
		searchinfra.NewProjectSource(searchprojects.NewHandler(projectpostgres.NewProjectSearchFinder(connection))),
		searchinfra.NewCaseFileSource(searchcasefiles.NewHandler(casefilepostgres.NewCaseFileSearchFinder(connection))),
		searchinfra.NewFindingSource(searchfindings.NewHandler(casefilepostgres.NewFindingSearchFinder(connection))),
	)
}

func run(t *testing.T, handler *search.Handler, tenantID tenantvo.TenantID, text string, limit int) []search.SearchResult {
	t.Helper()
	query, err := search.NewQuery(tenantID.String(), text, limit)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	return result.Items
}

func TestSearchFindsEveryKindOfResultOfTheTenantAndNothingOfAnother(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	theirs := seedTenant(t, connection, "theirs")
	myProject := seedProject(t, connection, mine, "payments", "Payments Service")
	myCaseFile := seedCaseFile(t, connection, mine, myProject, "pay0001", "feat/payments", true)
	theirProject := seedProject(t, connection, theirs, "payments-theirs", "Payments Theirs")
	seedCaseFile(t, connection, theirs, theirProject, "pay0002", "feat/payments", true)
	handler := newHandler(connection)

	results := run(t, handler, mine, "pay", 10)

	require.Len(t, results, 2)
	assert.Equal(t, search.SearchResult{Type: "project", ID: myProject.ID().String(), Title: "Payments Service", Subtitle: "payments", URL: "/projects/payments"}, results[0])
	assert.Equal(t, search.SearchResult{Type: "casefile", ID: myCaseFile.ID().String(), Title: "pay0001", Subtitle: "feat/payments · pending", URL: "/casefiles/" + myCaseFile.ID().String()}, results[1])

	findings := run(t, handler, mine, "UnusedVariable", 10)
	require.Len(t, findings, 1)
	assert.Equal(t, "finding", findings[0].Type)
	assert.Equal(t, "src/Foo.java:10", findings[0].Subtitle)
	assert.Equal(t, "/casefiles/"+myCaseFile.ID().String(), findings[0].URL)

	assert.Empty(t, run(t, handler, seedTenant(t, connection, "empty"), "pay", 10))
	assert.Empty(t, run(t, handler, theirs, "UnusedVariable", 10)[1:])
}

func TestSearchFillsTheLimitSourceBySource(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	project := seedProject(t, connection, mine, "multi", "Multi Search")
	seedCaseFile(t, connection, mine, project, "multi001", "feat/multi", false)
	handler := newHandler(connection)

	assert.Len(t, run(t, handler, mine, "multi", 10), 2)
	limited := run(t, handler, mine, "multi", 1)
	require.Len(t, limited, 1)
	assert.Equal(t, "project", limited[0].Type)
}

func TestSearchFailsWhenASourceFails(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	query, err := search.NewQuery(mine.String(), "anything", 10)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = newHandler(connection).Execute(ctx, query)

	require.Error(t, err)
}
