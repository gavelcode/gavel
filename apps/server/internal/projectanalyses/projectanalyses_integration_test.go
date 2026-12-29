package projectanalyses_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/projectanalyses"
	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectgetfollowedbranches "github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var integrationTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func seededDB(t *testing.T) *database.DB {
	t.Helper()
	testDB := testkit.TestDB(t)
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		integrationTenant.UUID(), "test-tenant", "Test Tenant", "active", database.Now())
	require.NoError(t, err)
	return testDB
}

func savedProject(t *testing.T, testDB *database.DB, key string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(integrationTenant, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(testDB).Save(context.Background(), project))
	return project
}

func savedPassingCaseFile(t *testing.T, testDB *database.DB, project projectagg.Project) {
	t.Helper()
	startedAt := time.Now().UTC()
	commit, err := casefilevo.NewCommitSHA("sha-pass")
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(integrationTenant, project.ID(), commit, branch, startedAt, startedAt)
	require.NoError(t, err)
	fingerprint, err := finding.NewFingerprintID("fp-sha-pass")
	require.NoError(t, err)
	reported, err := finding.NewFinding("pmd", "Rule1", finding.SeverityError, "Foo.java", 1, "msg", fingerprint)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{reported})
	require.NoError(t, err)
	proof, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), content, startedAt)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(proof, startedAt))
	ruling := verdict.NewRuling(evidence.SubtypeCodeQuality, true, "0 errors")
	passing, err := verdict.Compose([]verdict.Ruling{ruling}, startedAt)
	require.NoError(t, err)
	repo := casefilepostgres.NewRepository(testDB)
	require.NoError(t, repo.Save(context.Background(), caseFile))
	judged, err := casefileagg.ReconstituteCaseFile(
		caseFile.ID(), integrationTenant, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.CommitSeenAt(), caseFile.Evidences(), &passing, nil, false,
		1,
	)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
}

func TestOfProjectsAnswersWithTheVerdictOfTheJudgedRunStoredForTheProject(t *testing.T) {
	testDB := seededDB(t)
	judged := savedProject(t, testDB, "judged")
	unjudged := savedProject(t, testDB, "unjudged")
	savedPassingCaseFile(t, testDB, judged)
	projects := projectpostgres.NewProjectFinder(testDB)
	resolver := projectanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(testDB), followedbranches.New(projectgetfollowedbranches.NewHandler(projects))))

	analyses, err := resolver.OfProjects(context.Background(), integrationTenant, []latestanalysis.Followed{
		{ProjectID: judged.ID().String(), Branch: "main"},
		{ProjectID: unjudged.ID().String(), Branch: "main"},
	})

	require.NoError(t, err)
	assert.Equal(t, "pass", analyses[judged.ID().String()].Verdict)
	assert.True(t, analyses[judged.ID().String()].JudgedByGate)
	assert.NotContains(t, analyses, unjudged.ID().String())
}
