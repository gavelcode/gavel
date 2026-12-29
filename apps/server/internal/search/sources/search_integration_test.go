package sources_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/apps/server/internal/search/sources"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectgetfollowedbranches "github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	projectgetkeys "github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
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

func seedCaseFile(t *testing.T, connection *database.DB, owner tenantvo.TenantID, project projectagg.Project, commitSHA, branch string, withFindings, judged bool) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	sha, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	name, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(owner, project.ID(), sha, name, now, now)
	require.NoError(t, err)
	if withFindings {
		fingerprint, err := finding.NewFingerprintID("fp-unused")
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
	if judged {
		_, err := connection.ExecContext(context.Background(), "UPDATE casefiles SET verdict_outcome = 'pass', commit_seen_at = ? WHERE id = ?", now, caseFile.ID().UUID())
		require.NoError(t, err)
	}
	return caseFile
}

func newHandler(connection *database.DB) *find.Handler {
	projectQuery := projectpostgres.NewProjectFinder(connection)
	keys := projectkeys.New(projectgetkeys.NewHandler(projectQuery))
	followed := followedbranches.New(projectgetfollowedbranches.NewHandler(projectQuery))
	return find.NewHandler(
		sources.NewProjectSource(searchprojects.NewHandler(projectpostgres.NewProjectSearchFinder(connection))),
		sources.NewCaseFileSource(searchcasefiles.NewHandler(casefilepostgres.NewCaseFileSearchFinder(connection), keys)),
		sources.NewFindingSource(searchfindings.NewHandler(casefilepostgres.NewFindingSearchFinder(connection), followed, keys)),
	)
}

func run(t *testing.T, handler *find.Handler, tenantID tenantvo.TenantID, text string, limit int) []find.SearchResult {
	t.Helper()
	query, err := find.NewQuery(tenantID.String(), text, limit)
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
	myCaseFile := seedCaseFile(t, connection, mine, myProject, "pay0001", "main", true, true)
	theirProject := seedProject(t, connection, theirs, "payments-theirs", "Payments Theirs")
	seedCaseFile(t, connection, theirs, theirProject, "pay0002", "main", true, true)
	handler := newHandler(connection)

	results := run(t, handler, mine, "pay", 10)

	require.Len(t, results, 2)
	assert.Equal(t, find.SearchResult{Type: find.KindProject, ID: myProject.ID().String(), ProjectName: "Payments Service", ProjectKey: "payments"}, results[0])
	assert.Equal(t, find.SearchResult{Type: find.KindCaseFile, ID: myCaseFile.ID().String(), CommitSHA: "pay0001", Branch: "main", Outcome: "pass", Judged: true, ProjectKey: "payments", CaseFileID: myCaseFile.ID().String()}, results[1])

	findings := run(t, handler, mine, "UnusedVariable", 10)
	require.Len(t, findings, 1)
	assert.Equal(t, find.KindFinding, findings[0].Type)
	assert.Equal(t, "src/Foo.java", findings[0].FilePath)
	assert.Equal(t, 10, findings[0].Line)
	assert.Equal(t, "payments", findings[0].ProjectKey)
	assert.Equal(t, myCaseFile.ID().String(), findings[0].CaseFileID)

	assert.Empty(t, run(t, handler, seedTenant(t, connection, "empty"), "pay", 10))
	assert.Empty(t, run(t, handler, theirs, "payments Service", 10))
}

func TestSearchIgnoresTheCaseAndTheSpacesAroundWhatWasTyped(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	project := seedProject(t, connection, mine, "payments", "Payments Service")
	seedCaseFile(t, connection, mine, project, "pay0001", "main", true, true)
	handler := newHandler(connection)

	results := run(t, handler, mine, "  PAYMENTS  ", 10)
	findings := run(t, handler, mine, " unusedvariable ", 10)

	assert.Len(t, results, 1)
	assert.Len(t, findings, 1)
}

func TestSearchAnswersAFindingOnceNoMatterHowManyRunsReportedIt(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	project := seedProject(t, connection, mine, "payments", "Payments Service")
	for _, sha := range []string{"run00001", "run00002", "run00003", "run00004"} {
		seedCaseFile(t, connection, mine, project, sha, "main", true, true)
	}

	findings := run(t, newHandler(connection), mine, "UnusedVariable", 10)

	assert.Len(t, findings, 1)
}

func TestSearchDoesNotLetCaseFilesThatMatchByBranchHideTheFindings(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	project := seedProject(t, connection, mine, "service", "Service")
	for index := range 30 {
		seedCaseFile(t, connection, mine, project, fmt.Sprintf("core%04d", index), "feat/core", false, false)
	}
	seedCaseFile(t, connection, mine, project, "main0001", "main", true, true)
	_, err := connection.ExecContext(context.Background(), "UPDATE findings SET rule_id = 'CoreRule'")
	require.NoError(t, err)

	results := run(t, newHandler(connection), mine, "core", 10)

	counts := map[find.Kind]int{}
	for _, result := range results {
		counts[result.Type]++
	}
	assert.Len(t, results, 10)
	assert.Equal(t, 1, counts[find.KindFinding])
	assert.Equal(t, 9, counts[find.KindCaseFile])
}

func TestSearchFailsWhenASourceFails(t *testing.T) {
	connection := testkit.TestDB(t)
	mine := seedTenant(t, connection, "mine")
	query, err := find.NewQuery(mine.String(), "anything", 10)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = newHandler(connection).Execute(ctx, query)

	require.Error(t, err)
}
