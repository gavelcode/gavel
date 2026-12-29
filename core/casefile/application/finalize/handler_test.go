package finalize_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func newHandler(cfRepo *fakeCaseFileRepo, env *environment, opts ...finalize.HandlerOption) *finalize.Handler {
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(env.projects)))
	recorder := recordbaseline.NewHandler(cfRepo, policies, env.baselines)
	return finalize.NewHandler(cfRepo, policies, env.baselines, recorder, opts...)
}

func TestExecuteDeltaComputedAgainstBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
	assert.True(t, result.Delta.HasPrevious)
	assert.True(t, result.Delta.NewFingerprints["fp-new"])
}

func TestExecuteSurfacesPreviousCoverageFromBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	prevPct := 80.0
	entry, err := standing.NewFileCoverage("a.go", []int{1, 2}, []int{3, 4})
	require.NoError(t, err)
	env.baseline(t, project, "main", []string{"fp-1"}, nil, &prevPct, []standing.FileCoverage{entry})
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, result.Delta.PreviousCoveragePercent)
	assert.InDelta(t, 80.0, *result.Delta.PreviousCoveragePercent, 0.001)
	assert.True(t, result.Delta.BaselineHasFiles)
	require.Len(t, result.Delta.PreviousFileCoverage, 1)
	assert.Equal(t, "a.go", result.Delta.PreviousFileCoverage[0].FilePath)
	assert.Equal(t, []int{1, 2}, result.Delta.PreviousFileCoverage[0].Covered)
	assert.Equal(t, []int{3, 4}, result.Delta.PreviousFileCoverage[0].Uncovered)
}

func TestExecuteDeltaEmptyWhenNoBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, result.Delta.HasPrevious)
	assert.Equal(t, 1, result.Delta.NewCount, "first run: all fingerprints are new")
	assert.Equal(t, 0, result.Delta.FixedCount)
}

func TestExecuteArchDeltaIncludedInResult(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	kept := mustViolation(t, "layer", "api", "domain", "forbidden import")
	gone := mustViolation(t, "layer", "web", "domain", "forbidden import")
	added := mustViolation(t, "layer", "cli", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{kept.ID(), gone.ID()}, nil, nil)
	env.seed(t, project)

	result := executeFinalizeOutcome(t, env, project, caseFileWithArchitectureEvidence(t, project, kept, added))

	assert.Equal(t, 1, result.Delta.NewViolationsCount)
	assert.Equal(t, 1, result.Delta.FixedViolationsCount)
	assert.True(t, result.Delta.HasArchPrevious)
}

func TestExecuteABaselineThatKnowsOnlyViolationsIsAPreviousButNotOfTheFindings(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	kept := mustViolation(t, "layer", "api", "domain", "forbidden import")
	env.baseline(t, project, "main", nil, []string{kept.ID()}, nil, nil)
	env.seed(t, project)

	result := executeFinalizeOutcome(t, env, project, caseFileWithArchitectureEvidence(t, project, kept))

	assert.True(t, result.Delta.HasPrevious, "there is a baseline")
	assert.False(t, result.Delta.HasPreviousFindings, "but it knows no finding")
	assert.True(t, result.Delta.HasArchPrevious)
}

func TestExecuteQuickRunEvaluatesTheArchitectureRuleButNotTheCoverageRule(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	archRule, err := gatepolicy.NewRule("architecture", gatepolicy.StrategyMaxViolations,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0))
	require.NoError(t, err)
	covRule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{archRule, covRule})
	require.NoError(t, err)

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	now := time.Now().UTC()
	commitSHA1, err := casefilevo.NewCommitSHA("abc")
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, project.ID(), commitSHA1, branch1, now, now)
	require.NoError(t, err)
	archContent, err := architecture.NewContent([]architecture.Violation{
		mustViolation(t, "layer", "api", "domain", "forbidden import"),
	})
	require.NoError(t, err)
	archEv, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), archContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"}, finalize.WithoutTests())
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	bySubtype := map[string]finalize.RulingView{}
	for _, ruling := range result.Verdict.Rulings {
		bySubtype[ruling.Subtype] = ruling
	}
	assert.False(t, bySubtype[evidence.SubtypeArchitecture.String()].Passed, "the architecture rule must fail on the new violation")
	assert.Equal(t, "failed", bySubtype[evidence.SubtypeArchitecture.String()].State)
	assert.True(t, bySubtype[evidence.SubtypeCoverage.String()].WasNotEvaluated(), "the coverage rule is not evaluated by a run that collected no coverage")
	assert.Equal(t, "not_evaluated", bySubtype[evidence.SubtypeCoverage.String()].State)
	assert.True(t, bySubtype[evidence.SubtypeArchitecture.String()].FailedForWhatIsNew, "new violations are what the architecture rule counts")
	assert.False(t, bySubtype[evidence.SubtypeCoverage.String()].FailedForWhatIsNew)
	assert.True(t, bySubtype[evidence.SubtypeCoverage.String()].Passed, "a ruling not evaluated keeps passed for older readers")
}

func TestExecuteAbsoluteSkipsDeltaAndBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, nil, nil)
	gate := mustFailingGate(t)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"}, casefileagg.Absolute())
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome, "absolute mode evaluates ALL findings, not just new")
	assert.Equal(t, finalize.Delta{}, result.Delta, "absolute mode should not compute delta")
	assert.Zero(t, env.saves(), "absolute mode should not save project (no baseline update)")
}

func mustProject(t *testing.T, key, name, target string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(testTenant, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, target), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func mustCaseFileWithFindings(t *testing.T, projectID projectvo.ProjectID, branch string, fingerprints []string, opts ...casefileagg.Option) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	commitSHA2, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch2, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA2, branch2, now, now, opts...)
	require.NoError(t, err)

	{
		findings := make([]finding.Finding, 0, len(fingerprints))
		for _, fp := range fingerprints {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			f, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, f)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "test"), content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	return caseF
}

func mustCaseFileWithCoverage(t *testing.T, projectID projectvo.ProjectID, branch string, fingerprints []string, coveragePct float64, opts ...casefileagg.Option) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	commitSHA3, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch3, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA3, branch3, now, now, opts...)
	require.NoError(t, err)

	if len(fingerprints) > 0 {
		findings := make([]finding.Finding, 0, len(fingerprints))
		for _, fp := range fingerprints {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, found)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "test"), content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	covContent, err := coverage.NewContent(100, int(coveragePct), nil)
	require.NoError(t, err)
	covEv, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "test"), covContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(covEv, now))

	return caseF
}

func coverageEvidence(t *testing.T, total, covered int) casefileagg.Evidence {
	t.Helper()
	content, err := coverage.NewContent(total, covered, nil)
	require.NoError(t, err)
	ev, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "test"), content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestExecuteMergesTheCoverageOfEveryCoverageEvidence(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, caseF.AddEvidence(coverageEvidence(t, 100, 100), time.Now().UTC()))
	require.NoError(t, caseF.AddEvidence(coverageEvidence(t, 100, 0), time.Now().UTC()))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, result.Counters.CoveragePercent)
	assert.InDelta(t, 50.0, *result.Counters.CoveragePercent, 0.001)
}

func TestExecuteMinResolvedFailsWhenBelowThreshold(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance,
		gatepolicy.WithMinResolved(2))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)
	require.NotEmpty(t, result.Verdict.Rulings)
	assert.Contains(t, result.Verdict.Rulings[0].Detail, "resolved 1")
	assert.Contains(t, result.Verdict.Rulings[0].Detail, "min 2")
}

func TestExecuteMinResolvedPassesWhenAboveThreshold(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance,
		gatepolicy.WithMinResolved(1))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteCoverageMinDeltaFailsWhenCoverageDrops(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 50),
		gatepolicy.WithMinDelta(0))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)

	prevCov := 80.0
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", nil, nil, &prevCov, nil)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", nil, 75.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)
	require.NotEmpty(t, result.Verdict.Rulings)
	assert.Contains(t, result.Verdict.Rulings[0].Detail, "coverage delta")
}

func TestExecuteCoverageMinDeltaPassesWhenCoverageSame(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 50),
		gatepolicy.WithMinDelta(0))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)

	prevCov := 80.0
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", nil, nil, &prevCov, nil)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", nil, 80.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteDerivesFingerprointsFromEvidenceWhenNotProvided(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
	assert.True(t, result.Delta.HasPrevious)
}

func TestExecuteKeepsWhatIsNewInTheSavedCaseFile(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	saved := cfRepo.store[caseF.ID().String()]
	found, compared := saved.Changes()
	require.True(t, compared)
	assert.Equal(t, []string{"fp-new"}, found.NewFingerprints())
	assert.Equal(t, 1, found.ExistingCount())
	assert.Equal(t, 1, found.ResolvedCount())
	assert.Equal(t, 2, result.Counters.FindingsCount)
	assert.True(t, result.Counters.HasTracking)
	assert.Equal(t, found.NewCount(), result.Counters.NewCount)
	assert.Equal(t, found.ExistingCount(), result.Counters.ExistingCount)
	assert.Equal(t, found.ResolvedCount(), result.Counters.ResolvedCount)
	assert.Equal(t, 1, cfRepo.saveCalls-1, "the verdict, the counters and the statuses go in one save")
}

func TestExecuteKeepsNoNewFingerprintWhenNothingIsNewAgainstAPreviousBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	saved := cfRepo.store[caseF.ID().String()]
	found, compared := saved.Changes()
	require.True(t, compared)
	assert.Zero(t, found.NewCount())
	assert.Equal(t, 1, found.ExistingCount())
}

func TestExecuteKeepsNoChangesOfAnAbsoluteRun(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, casefileagg.Absolute())
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	saved := cfRepo.store[caseF.ID().String()]
	_, compared := saved.Changes()
	assert.False(t, compared)
	assert.False(t, result.Counters.HasTracking)
}

func TestExecuteDeduplicatesFingerprintsAcrossEvidence(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseFile := mustCaseFileWithDuplicateFindings(t, project.ID(), "main",
		[]string{"fp-existing", "fp-new"},
		[]string{"fp-existing", "fp-new"},
	)
	require.NoError(t, cfRepo.Save(context.Background(), caseFile))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseFile.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, result.Delta.NewCount, "fp-new counted once despite appearing in two evidence objects")
	assert.Equal(t, 1, result.Delta.ExistingCount, "fp-existing counted once")
	assert.Equal(t, 1, result.Delta.FixedCount, "fp-resolved no longer present")

	assert.Equal(t, 2, result.Counters.FindingsCount, "deduplicated finding count")
}

func mustCaseFileWithDuplicateFindings(t *testing.T, projectID projectvo.ProjectID, branch string, fps1, fps2 []string) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	commitSHA4, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch4, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA4, branch4, now, now)
	require.NoError(t, err)

	for i, fps := range [][]string{fps1, fps2} {
		findings := make([]finding.Finding, 0, len(fps))
		for _, fp := range fps {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", i+1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, found)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "test"), content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	return caseF
}

func mustFailingGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return gate
}

func TestNewHandlerPanicsOnNilDeps(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	policies := judgingPolicies(env.projects)

	recorder := recordbaseline.NewHandler(cfRepo, policies, env.baselines)

	assert.Panics(t, func() { finalize.NewHandler(nil, policies, env.baselines, recorder) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, nil, env.baselines, recorder) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, policies, nil, recorder) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, policies, env.baselines, nil) })
}

func TestNewHandlerWithLoggerOption(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env, finalize.WithLogger(logger))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
}

func TestExecuteCaseFileNotFound(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	cfRepo.findErr = errors.New("db error")
	handler := newHandler(cfRepo, newEnvironment())

	cmd, err := finalize.NewCommand(testTenant.String(), "00000000-0000-0000-0000-000000000001", finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load case file")
}

func TestExecuteAgainOfARunAnotherRunReplacedSaysSo(t *testing.T) {
	handler := newHandler(newFakeCaseFileRepo(), newEnvironment())
	cmd, err := finalize.NewCommand(testTenant.String(), "00000000-0000-0000-0000-000000000001", finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	assert.Contains(t, err.Error(), "replaced by a run of the same commit and branch that started later")
}

func TestExecuteProjectNotFound(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	env.projects = projectmemory.NewProjectRepository()

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load project")
}

func TestExecuteReferenceBaselineLoadError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-old"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	env.baselines.FindErr = errors.New("db timeout")

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load reference baseline")
}

func TestExecuteExtractsArchIDsFromEvidence(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	now := time.Now().UTC()
	commitSHA5, err := casefilevo.NewCommitSHA("abc")
	require.NoError(t, err)
	branch5, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, project.ID(), commitSHA5, branch5, now, now)
	require.NoError(t, err)

	archContent, err := architecture.NewContent([]architecture.Violation{
		mustViolation(t, "layer", "api", "domain", "forbidden import"),
	})
	require.NoError(t, err)
	archEv, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), archContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteCountsTheViolationsByIdentityNotByFile(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp"})
	now := time.Now().UTC()
	content, err := architecture.NewContent([]architecture.Violation{
		mustViolation(t, "layer", "api", "domain", "a.go imports domain"),
		mustViolation(t, "layer", "api", "domain", "b.go imports domain"),
		mustViolation(t, "layer", "web", "domain", "c.go imports domain"),
	})
	require.NoError(t, err)
	archEv, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Counters.ViolationsCount)
}

func mustViolation(t *testing.T, rule, sourcePkg, targetPkg, message string) architecture.Violation {
	t.Helper()
	v, err := architecture.NewViolation(rule, sourcePkg, targetPkg, message)
	require.NoError(t, err)
	return v
}

func addArchitecture(t *testing.T, caseF *casefileagg.CaseFile, ids ...string) {
	t.Helper()
	violations := make([]architecture.Violation, 0, len(ids))
	for _, id := range ids {
		parts := strings.SplitN(id, ":", 3)
		require.Len(t, parts, 3)
		violation, err := architecture.NewViolation(parts[0], parts[1], parts[2], "forbidden")
		require.NoError(t, err)
		violations = append(violations, violation)
	}
	now := time.Now().UTC()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	archEv, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
}

func executeFinalize(t *testing.T, env *environment, project projectagg.Project) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	res, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return res
}

func coverageGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return gate
}

func executeUnmeasured(t *testing.T, project projectagg.Project, env *environment, opts ...casefileagg.Option) finalize.Result {
	t.Helper()
	return executeUnmeasuredWithViolations(t, project, env, nil, opts...)
}

func executeUnmeasuredWithViolations(t *testing.T, project projectagg.Project, env *environment, violations []string, opts ...casefileagg.Option) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, opts...)
	if violations != nil {
		addArchitecture(t, &caseF, violations...)
	}
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run", CoverageGap: "tests_failed"})
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecuteUnmeasuredCoverageFailsTheCoverageRule(t *testing.T) {
	for name, opts := range map[string][]casefileagg.Option{
		"delta mode":    nil,
		"absolute mode": {casefileagg.Absolute()},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			project := mustProject(t, "test", "test", "//test/...")
			projecttest.EnforceGate(t, &project, coverageGate(t), time.Now())
			env.seed(t, project)

			result := executeUnmeasured(t, project, env, opts...)

			assert.Equal(t, "fail", result.Verdict.Outcome)
			var detail string
			for _, ruling := range result.Verdict.Rulings {
				if ruling.Subtype == "coverage" {
					assert.False(t, ruling.Passed)
					detail = ruling.Detail
				}
			}
			assert.Equal(t, "coverage was not measured: tests failed during the coverage run", detail)
		})
	}
}

func TestExecuteFailedTestsFailTheVerdictWithoutAnyCoverageRule(t *testing.T) {
	for name, opts := range map[string][]casefileagg.Option{
		"delta mode":    nil,
		"absolute mode": {casefileagg.Absolute()},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			cfRepo := newFakeCaseFileRepo()
			project := mustProject(t, "test", "test", "//test/...")
			env.seed(t, project)
			caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, opts...)
			require.NoError(t, cfRepo.Save(context.Background(), caseF))
			cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "failed"})
			require.NoError(t, err)

			result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)

			require.NoError(t, err)
			assert.Equal(t, "fail", result.Verdict.Outcome)
			var found bool
			for _, ruling := range result.Verdict.Rulings {
				if ruling.Subtype == "tests" {
					found = true
					assert.False(t, ruling.Passed)
					assert.Equal(t, "tests failed", ruling.Detail)
				}
			}
			assert.True(t, found)
		})
	}
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}

func executeFinalizeOutcome(t *testing.T, env *environment, project projectagg.Project, caseF casefileagg.CaseFile) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	res, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return res
}

func caseFileWithArchitectureEvidence(t *testing.T, project projectagg.Project, violations ...architecture.Violation) casefileagg.CaseFile {
	t.Helper()
	return absoluteOrNot(t, project, nil, violations...)
}

func absoluteOrNot(t *testing.T, project projectagg.Project, opts []casefileagg.Option, violations ...architecture.Violation) casefileagg.CaseFile {
	t.Helper()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, opts...)
	now := time.Now().UTC()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	archEv, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	return caseF
}

func TestExecuteAPreviousCleanBaselineWithKnownViolationsCountsAsPrevious(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", nil, []string{}, nil, nil)
	env.seed(t, project)

	result := executeFinalize(t, env, project)

	assert.True(t, result.Delta.HasPrevious)
}

func TestExecuteDoesNotCountCoverageThatWasNotMeasuredAsZero(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	result := executeUnmeasured(t, project, env)

	assert.Nil(t, result.Counters.CoveragePercent)
}

func scopeOver(t *testing.T, pattern string) projectvo.Scope {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(parsed, nil)
	require.NoError(t, err)
	return scope
}

func TestExecuteSaysNoChangeOfCoverageWhenTheBaselineMeasuredAnotherScope(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	narrow := casefiletest.Measured(t, 66.0).MeasuredOver(scopeOver(t, "//test/a/..."))
	casefiletest.SeedBaseline(t, env.baselines, testTenant, project.ID(), "main", standing.New(casefiletest.Findings([]string{"fp-1"}), casefiletest.Violations(nil), narrow))
	env.seed(t, project)
	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1"}, 40, casefileagg.LookingAt(scopeOver(t, "//test/...")))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Nil(t, result.Delta.CoverageChange, "a baseline over another scope has no lines to compare")
	assert.Equal(t, "the baseline measured another scope", result.Delta.WhyNoCoverageChange)
	assert.Empty(t, result.Delta.PreviousFileCoverage, "the files of another scope are not the files of this run")
	assert.False(t, result.Delta.BaselineHasFiles)
}

func TestExecuteSaysTheChangeOfCoverageWhenBothMeasuredTheSameScope(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	same := casefiletest.Measured(t, 66.0).MeasuredOver(scopeOver(t, "//test/..."))
	casefiletest.SeedBaseline(t, env.baselines, testTenant, project.ID(), "main", standing.New(casefiletest.Findings([]string{"fp-1"}), casefiletest.Violations(nil), same))
	env.seed(t, project)
	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1"}, 40, casefileagg.LookingAt(scopeOver(t, "//test/...")))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.NotNil(t, result.Delta.CoverageChange)
	assert.InDelta(t, -26.0, *result.Delta.CoverageChange, 0.001)
	assert.Empty(t, result.Delta.WhyNoCoverageChange)
}
