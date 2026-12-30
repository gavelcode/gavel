package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type serverJudging struct {
	db        *dbpkg.DB
	project   projectagg.Project
	caseFiles *casefilepostgres.Repository
	baselines *casefilepostgres.BaselineRepository
	finalize  *finalize.Handler
	recorder  *recordbaseline.Handler
}

func newServerJudging(t *testing.T, defaultBranch string, rules ...gatepolicy.Rule) serverJudging {
	t.Helper()
	testDB := setupDB(t)
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "judged"), projecttest.Name(t, "Judged"), projecttest.TargetPattern(t, "//judged/..."), projecttest.Moment)
	require.NoError(t, err)
	projectBranch, err := projectvo.NewBranch(defaultBranch)
	require.NoError(t, err)
	_, err = project.FollowDefaultBranch(projectBranch, time.Now())
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy(rules)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, time.Now())
	projects := projectpostgres.NewRepository(testDB)
	require.NoError(t, projects.Save(context.Background(), project))
	caseFiles := casefilepostgres.NewRepository(testDB)
	baselines := casefilepostgres.NewBaselineRepository(testDB)
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectpostgres.NewPolicyFinder(testDB)))
	handler := finalize.NewHandler(caseFiles, policies, baselines, recordbaseline.NewHandler(caseFiles, policies, baselines))
	recorder := recordbaseline.NewHandler(caseFiles, policies, baselines)
	return serverJudging{db: testDB, project: project, caseFiles: caseFiles, baselines: baselines, finalize: handler, recorder: recorder}
}

func (s serverJudging) judge(t *testing.T, branch string, evidences ...casefileagg.Evidence) finalize.Result {
	t.Helper()
	caseFile := newTestCaseFile(t, s.project.ID(), "sha-"+branch+time.Now().Format("150405.000000"), branch)
	for _, item := range evidences {
		require.NoError(t, caseFile.AddEvidence(item, time.Now().UTC()))
	}
	require.NoError(t, s.caseFiles.Save(context.Background(), caseFile))
	cmd, err := finalize.NewCommand(testTenantID.String(), caseFile.ID().String(), finalize.Reported{Tests: "passed"})
	require.NoError(t, err)
	result, err := s.finalize.Execute(context.Background(), cmd)
	require.NoError(t, err)
	recordCmd, err := recordbaseline.NewCommand(testTenantID.String(), caseFile.ID().String())
	require.NoError(t, err)
	_, err = s.recorder.Execute(context.Background(), recordCmd)
	require.NoError(t, err)
	return result
}

func (s serverJudging) fingerprintsOn(t *testing.T, branch string) []string {
	t.Helper()
	found, err := s.baselines.FindByBranch(context.Background(), testTenantID, s.project.ID(), branchOf(t, branch))
	require.NoError(t, err)
	return found.Standing().Fingerprints()
}

func findingsOf(t *testing.T, fingerprints ...string) casefileagg.Evidence {
	t.Helper()
	items := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		id, err := finding.NewFingerprintID(fingerprint)
		require.NoError(t, err)
		item, err := finding.NewFinding("pmd", "UnusedVariable", finding.SeverityWarning, "src/Foo.java", 10, "unused var", id)
		require.NoError(t, err)
		items = append(items, item)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, items)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func toolFailureOf(t *testing.T, tool, reason string) casefileagg.Evidence {
	t.Helper()
	failed, err := toolexecution.NewFailure(tool, reason)
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{failed})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, tool), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func minResolvedRule(t *testing.T, minimum int) gatepolicy.Rule {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance, gatepolicy.WithMinResolved(minimum))
	require.NoError(t, err)
	return rule
}

func TestServerJudgingAgainstPostgresUsesTheBaselineOfTheDefaultBranchForEveryPush(t *testing.T) {
	judging := newServerJudging(t, "master", minResolvedRule(t, 1))
	judging.judge(t, "master", findingsOf(t, "fp-a", "fp-b"))

	first := judging.judge(t, "feature", findingsOf(t, "fp-a"))
	second := judging.judge(t, "feature", findingsOf(t, "fp-a"))

	assert.Equal(t, "pass", first.Verdict.Outcome)
	assert.Equal(t, "pass", second.Verdict.Outcome)
	assert.Equal(t, first.Verdict.Rulings, second.Verdict.Rulings)
	assert.Equal(t, 1, second.Counters.ResolvedCount)
	assert.Equal(t, []string{"fp-a", "fp-b"}, judging.fingerprintsOn(t, "master"), "the default branch baseline does not follow a feature branch")
}

func TestServerJudgingAgainstPostgresLeavesTheBaselineAloneOnAnIncompleteAnalysis(t *testing.T) {
	judging := newServerJudging(t, "main", minResolvedRule(t, 0))
	judging.judge(t, "main", findingsOf(t, "fp-a"))

	broken := judging.judge(t, "main", findingsOf(t, "fp-b"), toolFailureOf(t, "bazel", "some targets failed to build, so they were not analyzed"))

	assert.Equal(t, "fail", broken.Verdict.Outcome)
	assert.Equal(t, []string{"fp-a"}, judging.fingerprintsOn(t, "main"))
}

func degradedFailureOf(t *testing.T, tool, reason string) casefileagg.Evidence {
	t.Helper()
	failed, err := toolexecution.NewDegradedFailure(tool, reason)
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{failed})
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, tool), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func violationsOf(t *testing.T, violations ...architecture.Violation) casefileagg.Evidence {
	t.Helper()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func violationBetween(t *testing.T, sourcePkg, targetPkg string, layers ...string) architecture.Violation {
	t.Helper()
	var opts []architecture.ViolationOption
	if len(layers) == 2 {
		opts = append(opts, architecture.BetweenLayers(layers[0], layers[1]))
	}
	violation, err := architecture.NewViolation("r", sourcePkg, targetPkg, "forbidden", opts...)
	require.NoError(t, err)
	return violation
}

func (s serverJudging) violationsOn(t *testing.T, branch string) []string {
	t.Helper()
	found, err := s.baselines.FindByBranch(context.Background(), testTenantID, s.project.ID(), branchOf(t, branch))
	require.NoError(t, err)
	return found.Standing().ViolationIDs()
}

func TestServerJudgingAgainstPostgresKeepsWhatADegradedAnalysisDidNotSee(t *testing.T) {
	judging := newServerJudging(t, "main", minResolvedRule(t, 0))
	judging.judge(t, "main", findingsOf(t, "fp-a", "fp-b"))

	partial := judging.judge(t, "main", findingsOf(t, "fp-a"), degradedFailureOf(t, "pmd", "analysed part of the project"))

	assert.Equal(t, "pass", partial.Verdict.Outcome)
	assert.Equal(t, []string{"fp-a", "fp-b"}, judging.fingerprintsOn(t, "main"))
}

func TestServerJudgingAgainstPostgresLeavesNothingNewAfterADegradedRunOverAFormerName(t *testing.T) {
	architecture, err := gatepolicy.NewRule("architecture", gatepolicy.StrategyMaxViolations, gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 100))
	require.NoError(t, err)
	judging := newServerJudging(t, "main", minResolvedRule(t, 0), architecture)
	judging.judge(t, "main", findingsOf(t, "fp-a"), violationsOf(t, violationBetween(t, "ui", "infra")))
	judging.judge(t, "main", findingsOf(t, "fp-a"), degradedFailureOf(t, "archtest", "analysed part"),
		violationsOf(t, violationBetween(t, "ui/a", "infra/x", "ui", "infra")))
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui:infra"}, judging.violationsOn(t, "main"))

	complete := judging.judge(t, "main", findingsOf(t, "fp-a"),
		violationsOf(t, violationBetween(t, "ui/a", "infra/x", "ui", "infra"), violationBetween(t, "ui/b", "infra/y", "ui", "infra")))

	assert.Zero(t, complete.Delta.NewViolationsCount)
	assert.Equal(t, 2, complete.Delta.ExistingViolationsCount)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, judging.violationsOn(t, "main"))
}
