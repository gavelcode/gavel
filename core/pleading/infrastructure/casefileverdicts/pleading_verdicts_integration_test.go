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
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	coverageevidence "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefilejudgedruns"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	"github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	"github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	"github.com/usegavel/gavel/core/pleading/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	projectgetid "github.com/usegavel/gavel/core/project/application/getid"
	projectgetkeys "github.com/usegavel/gavel/core/project/application/getkeys"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	gavelspacepostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var epoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

type wiring struct {
	db       *database.DB
	projects *projectids.Resolver
	list     *pleadinglist.Handler
	get      *pleadingget.Handler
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
	projectFinder := projectpostgres.NewProjectFinder(testDB)
	keys := projectkeys.New(projectgetkeys.NewHandler(projectFinder))
	projects := projectids.New(projectgetid.NewHandler(projectFinder))
	return wiring{db: testDB, projects: projects, list: pleadinglist.NewHandler(finder, gavelspaces, verdicts, keys, projects), get: pleadingget.NewHandler(finder, verdicts, keys)}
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
	pleading, err := pleadingagg.FilePleading(testTenant, project.ID(), pleadingtest.Number(t, number),
		pleadingtest.Proposal(t, fmt.Sprintf("PR #%d", number), "alice", "feature", "main"),
		pleadingtest.Run(t, sha, "feature", epoch), epoch)
	require.NoError(t, err)
	require.NoError(t, pleadingpostgres.NewRepository(world.db).Save(context.Background(), pleading))
	return pleading
}

func (world wiring) caseFile(t *testing.T, project projectagg.Project, sha string, startedAt time.Time, judged, passed bool) string {
	t.Helper()
	return world.caseFileOfACommitSeenAt(t, project, sha, startedAt, startedAt, judged, passed)
}

func (world wiring) caseFileOfACommitSeenAt(t *testing.T, project projectagg.Project, sha string, seenAt, startedAt time.Time, judged, passed bool) string {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA(sha)
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("feature")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenant, project.ID(), commit, branch, startedAt, startedAt, casefileagg.CommitFirstSeenAt(seenAt))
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
		caseFile.StartedAt(), caseFile.CommitSeenAt(), caseFile.Evidences(), &judgment, nil, false, 1)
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
	query, err := pleadinglist.NewQuery(testTenant.String(), projectID, gavelspace, 50, 0)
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
	assert.Equal(t, "code_quality", detailAlpha.GateResult.Conditions[0].Subject)
	assert.Equal(t, "passed", detailAlpha.GateResult.Conditions[0].State)
	require.NotNil(t, detailBeta.GateResult)
	assert.False(t, detailBeta.GateResult.Passed)
	assert.Equal(t, "failed", detailBeta.GateResult.Conditions[0].State)
}

func TestTheJudgedRunThatStartedLastOnTheCommitDecides(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	world.caseFile(t, project, "sha-1", epoch.Add(time.Hour), true, true)
	world.caseFile(t, project, "sha-1", epoch, true, false)

	require.NotNil(t, world.detail(t, pleading).GateResult)
	assert.True(t, world.detail(t, pleading).GateResult.Passed)
	assert.True(t, gateOf(world.listAll(t, "", "").Items, pleading.ID().String()).Passed)
}

func TestASecondRunThatIsStillOpenDoesNotHideTheVerdictOfTheCommit(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	world.caseFile(t, project, "sha-1", epoch, true, true)
	world.caseFile(t, project, "sha-1", epoch.Add(time.Hour), false, false)

	require.NotNil(t, world.detail(t, pleading).GateResult)
	assert.True(t, world.detail(t, pleading).GateResult.Passed)
	require.NotNil(t, gateOf(world.listAll(t, "", "").Items, pleading.ID().String()))
	assert.True(t, gateOf(world.listAll(t, "", "").Items, pleading.ID().String()).Passed)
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

func TestTheGavelspaceFilterKeepsOnlyItsProjectsAndAnUnknownOneIsNotFound(t *testing.T) {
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

	result = world.listAll(t, "", "empty")
	assert.Zero(t, result.Total)
	assert.Empty(t, result.Items)

	query, err := pleadinglist.NewQuery(testTenant.String(), "", "unknown", 50, 0)
	require.NoError(t, err)
	_, err = world.list.Execute(context.Background(), query)
	require.Error(t, err)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func (world wiring) judgedWith(t *testing.T, project projectagg.Project, sha string, gate qualitygate.Gate, circumstance circumstances.Circumstances, evidences ...casefileagg.Evidence) {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA(sha)
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("feature")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenant, project.ID(), commit, branch, epoch, epoch)
	require.NoError(t, err)
	for _, collected := range evidences {
		require.NoError(t, caseFile.AddEvidence(collected, epoch))
	}
	_, _, err = caseFile.Judge(gate, circumstance, epoch)
	require.NoError(t, err)
	require.NoError(t, casefilepostgres.NewRepository(world.db).Save(context.Background(), caseFile))
}

func coverageGate(t *testing.T, min float64, options ...qualitygate.RuleOption) qualitygate.Gate {
	t.Helper()
	strategy, err := qualitygate.NewMinPercentage(min)
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCoverage, strategy, options...)
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)
	return gate
}

func coverageEvidence(t *testing.T, covered int) casefileagg.Evidence {
	t.Helper()
	content, err := coverageevidence.NewContent(100, covered, nil)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "test"), content, epoch)
	require.NoError(t, err)
	return collected
}

func standingWithCoverage(t *testing.T, percent float64) circumstances.Circumstances {
	t.Helper()
	measured, err := standing.NewCoverage(percent, nil)
	require.NoError(t, err)
	return circumstances.New().ComparedWith(standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured))
}

func TestACoverageRuleThatFailsByItsMinimumShowsEachNumberOfTheRealRuling(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	world.judgedWith(t, project, "sha-1", coverageGate(t, 90, qualitygate.WithMinDelta(0)), standingWithCoverage(t, 89), coverageEvidence(t, 88))

	conditions := world.detail(t, pleading).GateResult.Conditions

	assert.Equal(t, []pleadingget.GateCondition{
		{Subject: "coverage", Name: "coverage", Operator: "at_least", MeasuredText: "88.0%", LimitText: "90.0%", State: "failed"},
		{Subject: "coverage", Name: "coverage change", Operator: "at_least", MeasuredText: "-1.0%", LimitText: "0.0%", State: "failed"},
		{Subject: "tool_execution", State: "passed"},
	}, conditions)
}

func TestACoverageRuleThatPassesByItsDeltaShowsItsNumbersToo(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	world.judgedWith(t, project, "sha-1", coverageGate(t, 80, qualitygate.WithMinDelta(0)), standingWithCoverage(t, 84), coverageEvidence(t, 85))

	detail := world.detail(t, pleading)

	assert.True(t, detail.GateResult.Passed)
	assert.Equal(t, []pleadingget.GateCondition{
		{Subject: "coverage", Name: "coverage", Operator: "at_least", MeasuredText: "85.0%", LimitText: "80.0%", State: "passed"},
		{Subject: "coverage", Name: "coverage change", Operator: "at_least", MeasuredText: "1.0%", LimitText: "0.0%", State: "passed"},
		{Subject: "tool_execution", State: "passed"},
	}, detail.GateResult.Conditions)
}

func TestAPassingCodeQualityRuleShowsWhatWasCounted(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	clean, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "linter"), content, epoch)
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance())
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)
	world.judgedWith(t, project, "sha-1", gate, circumstances.New(), clean)

	detail := world.detail(t, pleading)

	assert.True(t, detail.GateResult.Passed)
	assert.Equal(t, []pleadingget.GateCondition{
		{Subject: "code_quality", Name: "findings", Operator: "at_most", MeasuredText: "0", LimitText: "0", State: "passed"},
		{Subject: "tool_execution", State: "passed"},
	}, detail.GateResult.Conditions)
}

func TestCoverageThatWasNotMeasuredShowsItsReasonWithoutAnOperator(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	pleading := world.pleading(t, project, 1, "sha-1")
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	clean, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "linter"), content, epoch)
	require.NoError(t, err)
	world.judgedWith(t, project, "sha-1", coverageGate(t, 80), circumstances.New().WithoutCoverage(casefilevo.CoverageNoTests), clean)

	detail := world.detail(t, pleading)

	assert.False(t, detail.GateResult.Passed)
	assert.Equal(t, []pleadingget.GateCondition{
		{Subject: "coverage", Detail: "coverage was not measured: no tests found", State: "failed"},
		{Subject: "tool_execution", State: "passed"},
	}, detail.GateResult.Conditions)
}

func TestAPullRequestShowsTheNewestCommitWhenAnOlderOneIsJudgedAgain(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	filer := pleadingfile.NewHandler(pleadingpostgres.NewRepository(world.db),
		casefilejudgedruns.New(latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(world.db))), world.projects)
	fileCommit := func(sha string) {
		t.Helper()
		command, err := pleadingfile.NewCommand(testTenant.String(), project.ID().String(), 7, "Add login", "alice", "feature", "main", sha, "feature")
		require.NoError(t, err)
		_, err = filer.Execute(context.Background(), command)
		require.NoError(t, err)
	}
	shown := func() *pleadingget.PleadingDetail {
		t.Helper()
		items := world.listAll(t, project.ID().String(), "").Items
		require.Len(t, items, 1)
		query, err := pleadingget.NewQuery(testTenant.String(), items[0].ID)
		require.NoError(t, err)
		detail, err := world.get.Execute(context.Background(), query)
		require.NoError(t, err)
		return detail
	}

	world.caseFile(t, project, "commit-a", epoch, true, true)
	fileCommit("commit-a")
	assert.Equal(t, "commit-a", shown().CommitSHA)

	seenB := epoch.Add(time.Hour)
	world.caseFile(t, project, "commit-b", seenB, true, false)
	fileCommit("commit-b")
	detail := shown()
	assert.Equal(t, "commit-b", detail.CommitSHA)
	require.NotNil(t, detail.GateResult)
	assert.False(t, detail.GateResult.Passed)

	world.caseFileOfACommitSeenAt(t, project, "commit-a", epoch, epoch.Add(2*time.Hour), true, true)
	fileCommit("commit-a")
	detail = shown()
	assert.Equal(t, "commit-b", detail.CommitSHA, "the CI of the older commit ran again, later")
	require.NotNil(t, detail.GateResult)
	assert.False(t, detail.GateResult.Passed)

	rerunOfB := world.caseFileOfACommitSeenAt(t, project, "commit-b", seenB, epoch.Add(3*time.Hour), true, true)
	fileCommit("commit-b")
	detail = shown()
	assert.Equal(t, "commit-b", detail.CommitSHA)
	assert.Equal(t, rerunOfB, detail.CaseFileID, "the same commit judged again does change it")
	require.NotNil(t, detail.GateResult)
	assert.True(t, detail.GateResult.Passed)
}

func TestAProjectIsListedAndFiledByItsKeyThroughTheRealProjectContext(t *testing.T) {
	world := setup(t)
	project := world.project(t, "alpha")
	other := world.project(t, "beta")
	world.pleading(t, project, 1, "sha-1")
	world.pleading(t, other, 2, "sha-2")
	world.caseFile(t, project, "sha-3", epoch, true, true)
	filer := pleadingfile.NewHandler(pleadingpostgres.NewRepository(world.db),
		casefilejudgedruns.New(latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(world.db))), world.projects)
	command, err := pleadingfile.NewCommandByKey(testTenant.String(), "alpha", 3, "Add login", "alice", "feature", "main", "sha-3", "feature")
	require.NoError(t, err)

	filed, err := filer.Execute(context.Background(), command)
	require.NoError(t, err)
	query, err := pleadinglist.NewQueryByKey(testTenant.String(), "alpha", 50, 0)
	require.NoError(t, err)
	listed, err := world.list.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, filed.Created)
	numbers := make([]int, 0, len(listed.Items))
	for _, item := range listed.Items {
		numbers = append(numbers, item.Number)
		assert.Equal(t, project.ID().String(), item.ProjectID)
	}
	assert.ElementsMatch(t, []int{1, 3}, numbers)
}

func TestAKeyOfAProjectThatDoesNotExistIsNotFoundWhenListingOrFiling(t *testing.T) {
	world := setup(t)
	query, err := pleadinglist.NewQueryByKey(testTenant.String(), "missing", 50, 0)
	require.NoError(t, err)
	_, err = world.list.Execute(context.Background(), query)
	assert.Equal(t, failure.NotFound, failure.Of(err))

	filer := pleadingfile.NewHandler(pleadingpostgres.NewRepository(world.db),
		casefilejudgedruns.New(latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(world.db))), world.projects)
	command, err := pleadingfile.NewCommandByKey(testTenant.String(), "missing", 1, "Add login", "alice", "feature", "main", "sha-1", "feature")
	require.NoError(t, err)
	_, err = filer.Execute(context.Background(), command)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}
