package finalize_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func newHandler(cfRepo *fakeCaseFileRepo, env *environment) *finalize.Handler {
	return newHandlerWithDeltaWriter(cfRepo, env, nil)
}

func newHandlerWithDeltaWriter(cfRepo *fakeCaseFileRepo, env *environment, cw finalize.DeltaWriter) *finalize.Handler {
	policies := judgingPolicies(env.projects)
	return finalize.NewHandler(cfRepo, policies, env.baselines, classify.NewHandler(env.baselines), judge.NewHandler(cfRepo, policies), cw)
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

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-new", "fp-existing"}),
	)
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
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, result.Delta.PreviousCoveragePercent)
	assert.InDelta(t, 80.0, *result.Delta.PreviousCoveragePercent, 0.001)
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

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, result.Delta.HasPrevious)
	assert.Equal(t, 1, result.Delta.NewCount, "first run: all fingerprints are new")
	assert.Equal(t, 0, result.Delta.FixedCount)
}

func TestExecuteUpdatesBaselineWhenVerdictPasses(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	project.EnforceGate(gatepolicy.Policy{}, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1"}, 85.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithArchIDs([]string{"arch-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.False(t, baseline.Standing().IsEmpty())
	assert.Equal(t, []string{"fp-1"}, baseline.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-1"}, baseline.Standing().ViolationIDs())
	assert.InDelta(t, 85.0, measuredPercent(t, baseline), 0.001)
}

func TestExecuteWithoutBaselineUpdateSkipsPersistButKeepsDelta(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	prevPct := 80.0
	env.baseline(t, project, "main", []string{"fp-old"}, nil, &prevPct, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1"}, 85.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithoutBaselineUpdate(true),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, result.Delta.PreviousCoveragePercent)
	assert.InDelta(t, 80.0, *result.Delta.PreviousCoveragePercent, 0.001)
	assert.Zero(t, env.saves())
}

func TestExecuteSeedsBaselineOnFirstFailure(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	gate := mustFailingGate()
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1", "fp-2"}, 85.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1", "fp-2"}),
		finalize.WithArchIDs([]string{"arch-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.False(t, baseline.Standing().IsEmpty(), "baseline must be seeded on first failure")
	assert.Equal(t, []string{"fp-1", "fp-2"}, baseline.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-1"}, baseline.Standing().ViolationIDs())
	assert.InDelta(t, 85.0, measuredPercent(t, baseline), 0.001)
}

func TestExecuteRatchetsBaselineWhenVerdictFails(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	cov := 75.0
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, []string{"a1", "a-resolved"}, &cov, nil)
	gate := mustFailingGate()
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing", "fp-new"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing", "fp-new"}),
		finalize.WithArchIDs([]string{"a1", "a-new"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.Equal(t, []string{"fp-existing"}, baseline.Standing().Fingerprints(), "resolved items removed, new items NOT added")
	assert.Equal(t, []string{"a1"}, baseline.Standing().ViolationIDs(), "resolved arch IDs removed, new ones NOT added")
	assert.InDelta(t, 75.0, measuredPercent(t, baseline), 0.001)
}

func TestExecuteArchDeltaIncludedInResult(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithArchDelta(evidencedto.ViolationsDelta{
			NewCount:   2,
			FixedCount: 1,
			NewIDs:     map[string]bool{"v1": true, "v2": true},
		}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 2, result.Delta.NewViolationsCount)
	assert.Equal(t, 1, result.Delta.FixedViolationsCount)
	assert.True(t, result.Delta.HasArchPrevious)
}

func TestExecuteQuickUpdatesArchBaselineLikeFingerprints(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", nil, []string{"old-arch"}, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithArchIDs([]string{"new-arch"}),
		finalize.WithQuick(true),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.Equal(t, []string{"new-arch"}, baseline.Standing().ViolationIDs())
	assert.Equal(t, []string{"fp-1"}, baseline.Standing().Fingerprints())
}

func TestExecuteQuickRatchetsArchBaselineLikeFingerprintsWhenVerdictFails(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, []string{"a1", "a-resolved"}, nil, nil)
	project.EnforceGate(mustFailingGate(), time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing", "fp-new"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing", "fp-new"}),
		finalize.WithArchIDs([]string{"a1", "a-new"}),
		finalize.WithQuick(true),
	)
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.Equal(t, []string{"fp-existing"}, baseline.Standing().Fingerprints())
	assert.Equal(t, []string{"a1"}, baseline.Standing().ViolationIDs())
}

func TestExecuteQuickWithoutBaselineUpdateLeavesArchBaselineAlone(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, []string{"old-arch"}, nil, nil)
	env.seed(t, project)
	saves := env.saves()

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithArchIDs([]string{"new-arch"}),
		finalize.WithQuick(true),
		finalize.WithoutBaselineUpdate(true),
	)
	require.NoError(t, err)

	_, err = newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, saves, env.saves())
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
	project.EnforceGate(gate, time.Now())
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
	archEv, err := evidence.NewEvidence(evidence.SubtypeArchitecture, "archtest", archContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithArchDelta(evidencedto.ViolationsDelta{NewCount: 1, NewIDs: map[string]bool{"v1": true}}),
		finalize.WithQuick(true),
	)
	require.NoError(t, err)

	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	passedBySubtype := map[string]bool{}
	for _, ruling := range result.Verdict.Rulings {
		passedBySubtype[ruling.Subtype] = ruling.Passed
	}
	assert.False(t, passedBySubtype[evidence.SubtypeArchitecture.String()], "the architecture rule must fail on the new violation")
	assert.True(t, passedBySubtype[evidence.SubtypeCoverage.String()], "the coverage rule must not fail a run that measured no coverage")
}

func TestExecuteQuickPreservesCoverageBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	prevPct := 94.6
	entry, err := standing.NewFileCoverage("a.go", []int{1, 2, 3}, []int{4})
	require.NoError(t, err)
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, &prevPct, []standing.FileCoverage{entry})
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithQuick(true),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.InDelta(t, prevPct, measuredPercent(t, baseline), 0.001)
	assert.Len(t, baseline.Standing().Coverage().Files(), 1)
}

func TestExecuteAbsoluteSkipsDeltaAndBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, nil, nil)
	gate := mustFailingGate()
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing"}),
		finalize.WithAbsolute(true),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome, "absolute mode evaluates ALL findings, not just new")
	assert.Equal(t, finalize.Delta{}, result.Delta, "absolute mode should not compute delta")
	assert.Zero(t, env.saves(), "absolute mode should not save project (no baseline update)")
}

func TestExecuteAbsoluteDoesNotUpdateBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithAbsolute(true),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, casefiletest.HasBaseline(t, env.baselines, testTenant, project.ID(), "main"), "absolute mode must not update baseline")
}

func mustProject(t *testing.T, key, name, target string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(testTenant, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, target))
	require.NoError(t, err)
	return p
}

func mustCaseFileWithFindings(t *testing.T, projectID projectvo.ProjectID, branch string, fingerprints []string) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	commitSHA2, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch2, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA2, branch2, now, now)
	require.NoError(t, err)

	if len(fingerprints) > 0 {
		var findings []finding.Finding
		for _, fp := range fingerprints {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			f, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, f)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "test", content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	return caseF
}

func mustCaseFileWithCoverage(t *testing.T, projectID projectvo.ProjectID, branch string, fingerprints []string, coveragePct float64) casefileagg.CaseFile {
	t.Helper()
	now := time.Now().UTC()
	commitSHA3, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch3, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA3, branch3, now, now)
	require.NoError(t, err)

	if len(fingerprints) > 0 {
		var findings []finding.Finding
		for _, fp := range fingerprints {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, found)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "test", content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	covContent, err := coverage.NewContent(100, int(coveragePct), nil)
	require.NoError(t, err)
	covEv, err := evidence.NewEvidence(evidence.SubtypeCoverage, "test", covContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(covEv, now))

	return caseF
}

func coverageEvidence(t *testing.T, total, covered int) evidence.Evidence {
	t.Helper()
	content, err := coverage.NewContent(total, covered, nil)
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCoverage, "test", content, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func TestExecuteMergesTheCoverageOfEveryCoverageEvidence(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, caseF.AddEvidence(coverageEvidence(t, 100, 100), time.Now().UTC()))
	require.NoError(t, caseF.AddEvidence(coverageEvidence(t, 100, 0), time.Now().UTC()))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{Outcome: "pass", EvaluatedAt: time.Now().UTC()}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.InDelta(t, 50.0, measuredPercent(t, env.loaded(t, project, "main")), 0.001)
	assert.InDelta(t, 50.0, result.Counters.CoveragePercent, 0.001)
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
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing"}),
	)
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
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing"}),
	)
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
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", nil, 75.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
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
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", nil, 80.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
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

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
	assert.True(t, result.Delta.HasPrevious)

	baseline := env.loaded(t, project, "main")
	assert.False(t, baseline.Standing().IsEmpty())
	assert.Equal(t, []string{"fp-existing", "fp-new"}, baseline.Standing().Fingerprints())
}

func TestExecuteWritesCountersAfterEvaluation(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-new", "fp-existing"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, deltaWr.lastWritten, "DeltaWriter must be called after finalize")
	assert.Equal(t, caseF.ID().String(), deltaWr.lastCaseFileID)
	assert.Equal(t, 2, deltaWr.lastWritten.FindingsCount)
	assert.True(t, deltaWr.lastWritten.HasTracking)
}

func TestExecuteHandsTheNewFingerprintsToTheDeltaWriterWhenThereIsAPreviousBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-new", "fp-existing"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, map[string]bool{"fp-new": true}, deltaWr.lastFingerprint)
	assert.Equal(t, 1, deltaWr.calls)
}

func TestExecuteHandsTheNewFingerprintsOfAPrecomputedVerdictAgainstAPreviousBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{Outcome: "pass", EvaluatedAt: time.Now().UTC()}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, map[string]bool{"fp-new": true}, deltaWr.lastFingerprint)
}

func TestExecuteHandsAnEmptySetWhenNothingIsNewAgainstAPreviousBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, deltaWr.lastFingerprint)
	assert.Empty(t, deltaWr.lastFingerprint)
}

func TestExecuteLeavesTheStatusesAloneWithoutAPreviousBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{Outcome: "pass", EvaluatedAt: time.Now().UTC()}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, deltaWr.calls)
	assert.Nil(t, deltaWr.lastFingerprint)
}

func TestExecuteSeedsDefaultBranchBaselineWhenAbsent(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	gate := mustFailingGate()
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "feature-x", []string{"fp-1", "fp-2"}, 85.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1", "fp-2"}),
		finalize.WithArchIDs([]string{"arch-1"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	featureBL := env.loaded(t, project, "feature-x")
	assert.False(t, featureBL.Standing().IsEmpty(), "feature branch baseline must be seeded")

	mainBL := env.loaded(t, project, "main")
	assert.False(t, mainBL.Standing().IsEmpty(), "default branch baseline must be seeded from feature branch analysis")
	assert.Equal(t, []string{"fp-1", "fp-2"}, mainBL.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-1"}, mainBL.Standing().ViolationIDs())
	assert.InDelta(t, 85.0, measuredPercent(t, mainBL), 0.001)
}

func TestExecuteDoesNotSeedDefaultBranchWhenAlreadyPresent(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"original-fp"}, []string{"original-arch"}, nil, nil)
	gate := mustFailingGate()
	project.EnforceGate(gate, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "feature-y", []string{"fp-new"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-new"}),
		finalize.WithArchIDs([]string{"arch-new"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	mainBL := env.loaded(t, project, "main")
	assert.Equal(t, []string{"original-fp"}, mainBL.Standing().Fingerprints(), "existing main baseline must not be overwritten")
	assert.Equal(t, []string{"original-arch"}, mainBL.Standing().ViolationIDs(), "existing main arch IDs must not be overwritten")
}

func TestExecuteWithPrecomputedVerdictUsesProvidedOutcome(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	project.EnforceGate(gatepolicy.Policy{}, time.Now())
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "fail",
			Rulings:     []finalize.RulingInput{{Subtype: "code_quality", Passed: false, Detail: "1 error"}},
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome, "must use precomputed outcome, not re-evaluate")
}

func TestExecuteWithPrecomputedVerdictComputesDelta(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "fail",
			Rulings:     []finalize.RulingInput{{Subtype: "code_quality", Passed: false, Detail: "1 error"}},
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.True(t, result.Delta.HasPrevious)
	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
}

func TestExecuteWithPrecomputedVerdictSeedsBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithCoverage(t, project.ID(), "main", []string{"fp-1", "fp-2"}, 85.0)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "fail",
			Rulings:     []finalize.RulingInput{{Subtype: "code_quality", Passed: false, Detail: "1 error"}},
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.False(t, baseline.Standing().IsEmpty(), "baseline must be seeded on first precomputed failure")
	assert.Equal(t, []string{"fp-1", "fp-2"}, baseline.Standing().Fingerprints())
}

func TestExecuteWithPrecomputedVerdictRatchetsBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	cov := 75.0
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, &cov, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing", "fp-new"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-existing", "fp-new"}),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "fail",
			Rulings:     []finalize.RulingInput{{Subtype: "code_quality", Passed: false, Detail: "1 error"}},
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)

	baseline := env.loaded(t, project, "main")
	assert.Equal(t, []string{"fp-existing"}, baseline.Standing().Fingerprints(), "resolved items removed, new items NOT added")
}

func TestExecuteWithPrecomputedVerdictWritesCounters(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1", "fp-2"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)

	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "pass",
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.NotNil(t, deltaWr.lastWritten, "counters must be written for precomputed verdict")
	assert.Equal(t, caseF.ID().String(), deltaWr.lastCaseFileID)
	assert.Equal(t, 2, deltaWr.lastWritten.FindingsCount)
}

func TestNewCommandRejectsEmptyPrecomputedOutcome(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), "some-id",
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "",
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	assert.Error(t, err)
}

func TestExecuteDeduplicatesFingerprintsAcrossEvidence(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{}

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.seed(t, project)

	caseFile := mustCaseFileWithDuplicateFindings(t, project.ID(), "main",
		[]string{"fp-existing", "fp-new"},
		[]string{"fp-existing", "fp-new"},
	)
	require.NoError(t, cfRepo.Save(context.Background(), caseFile))

	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)

	cmd, err := finalize.NewCommand(testTenant.String(), caseFile.ID().String())
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, 1, result.Delta.NewCount, "fp-new counted once despite appearing in two evidence objects")
	assert.Equal(t, 1, result.Delta.ExistingCount, "fp-existing counted once")
	assert.Equal(t, 1, result.Delta.FixedCount, "fp-resolved no longer present")

	require.NotNil(t, deltaWr.lastWritten)
	assert.Equal(t, 2, deltaWr.lastWritten.FindingsCount, "deduplicated finding count")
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
		var findings []finding.Finding
		for _, fp := range fps {
			fpID, err := finding.NewFingerprintID(fp)
			require.NoError(t, err)
			found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", i+1, "msg", fpID)
			require.NoError(t, err)
			findings = append(findings, found)
		}
		content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
		require.NoError(t, err)
		ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "test", content, now)
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, now))
	}

	return caseF
}

func mustFailingGate() gatepolicy.Policy {
	rule, _ := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	gate, _ := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	return gate
}

func TestNewHandlerPanicsOnNilDeps(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	policies := judgingPolicies(env.projects)
	classifyH := classify.NewHandler(env.baselines)
	judgeH := judge.NewHandler(cfRepo, policies)

	assert.Panics(t, func() { finalize.NewHandler(nil, policies, env.baselines, classifyH, judgeH, nil) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, nil, env.baselines, classifyH, judgeH, nil) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, policies, nil, classifyH, judgeH, nil) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, policies, env.baselines, nil, judgeH, nil) })
	assert.Panics(t, func() { finalize.NewHandler(cfRepo, policies, env.baselines, classifyH, nil, nil) })
}

func TestNewHandlerWithLoggerOption(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	policies := judgingPolicies(env.projects)
	classifyH := classify.NewHandler(env.baselines)
	judgeH := judge.NewHandler(cfRepo, policies)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := finalize.NewHandler(cfRepo, policies, env.baselines, classifyH, judgeH, nil, finalize.WithLogger(logger))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
}

func TestExecuteInvalidCaseFileID(t *testing.T) {
	handler := newHandler(newFakeCaseFileRepo(), newEnvironment())
	cmd, err := finalize.NewCommand(testTenant.String(), "not-a-uuid")
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "case file id")
}

func TestExecuteCaseFileNotFound(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	cfRepo.findErr = errors.New("db error")
	handler := newHandler(cfRepo, newEnvironment())

	cmd, err := finalize.NewCommand(testTenant.String(), "00000000-0000-0000-0000-000000000001")
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load case file")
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
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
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
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load reference baseline")
}

func TestExecuteDeltaWriterError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	deltaWr := &fakeDeltaWriter{err: errors.New("write failed")}

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandlerWithDeltaWriter(cfRepo, env, deltaWr)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err, "counter writer error is logged, not propagated")
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteBaselineSaveError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	env.baselines.SaveErr = errors.New("disk full")

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err, "baseline save error is logged, not propagated")
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecuteBaselineSaveErrorOnUpdate(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-old"}, nil, nil, nil)
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	env.baselines.SaveErr = errors.New("disk full")

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err, "baseline save error on update is logged, not propagated")
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func TestExecutePrecomputedVerdictInvalidSubtype(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "pass",
			EvaluatedAt: time.Now().UTC(),
			Rulings:     []finalize.RulingInput{{Subtype: "INVALID", Passed: true}},
		}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ruling subtype")
}

func TestExecutePrecomputedVerdictSaveError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()

	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	cfRepo.saveErr = errors.New("disk full")

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
			Outcome:     "pass",
			EvaluatedAt: time.Now().UTC(),
		}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save case file")
}

func TestExecutePrecomputedVerdictReturnsTheConflictWithoutRetrying(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", nil)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cfRepo.saveErr = casefileagg.ErrConcurrentUpdate
	cfRepo.saveCalls = 0

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{Outcome: "pass", EvaluatedAt: time.Now().UTC()}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	assert.Equal(t, 1, cfRepo.saveCalls)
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
	archEv, err := evidence.NewEvidence(evidence.SubtypeArchitecture, "archtest", archContent, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	handler := newHandler(cfRepo, env)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String())
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)
}

func mustViolation(t *testing.T, rule, sourcePkg, targetPkg, message string) architecture.Violation {
	t.Helper()
	v, err := architecture.NewViolation(rule, sourcePkg, targetPkg, message)
	require.NoError(t, err)
	return v
}

func executeFinalize(t *testing.T, env *environment, project projectagg.Project, opts ...finalize.Option) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), append([]finalize.Option{finalize.WithFingerprints([]string{"fp-1"})}, opts...)...)
	require.NoError(t, err)
	res, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return res
}

func TestExecuteReportsBaselineCreatedOnTheFirstRun(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	assert.True(t, executeFinalize(t, env, project).BaselineCreated)
}

func TestExecuteReportsNoBaselineCreatedOnTheSecondRun(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	executeFinalize(t, env, project)

	assert.False(t, executeFinalize(t, env, project).BaselineCreated)
}

func TestExecuteReportsNoBaselineCreatedInAbsoluteMode(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	assert.False(t, executeFinalize(t, env, project, finalize.WithAbsolute(true)).BaselineCreated)
}

func TestExecuteReportsNoBaselineCreatedWhenBaselineUpdateIsDisabled(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	assert.False(t, executeFinalize(t, env, project, finalize.WithoutBaselineUpdate(true)).BaselineCreated)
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

func executeUnmeasured(t *testing.T, project projectagg.Project, env *environment, opts ...finalize.Option) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	all := append([]finalize.Option{
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithUnmeasuredCoverage(casefilevo.CoverageTestsFailed),
	}, opts...)
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), all...)
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecuteUnmeasuredCoverageFailsTheCoverageRule(t *testing.T) {
	for name, opts := range map[string][]finalize.Option{
		"delta mode":    nil,
		"absolute mode": {finalize.WithAbsolute(true)},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			project := mustProject(t, "test", "test", "//test/...")
			project.EnforceGate(coverageGate(t), time.Now())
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

func TestExecuteUnmeasuredCoverageKeepsTheBaselineCoverageUntouched(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	prevPct := 80.0
	entry, err := standing.NewFileCoverage("a.go", []int{1, 2}, []int{3, 4})
	require.NoError(t, err)
	env.baseline(t, project, "main", []string{"fp-1"}, nil, &prevPct, []standing.FileCoverage{entry})
	env.seed(t, project)

	executeUnmeasured(t, project, env)

	baseline := env.loaded(t, project, "main")
	assert.InDelta(t, 80.0, measuredPercent(t, baseline), 0.001, "an unmeasured run must not write 0% over the real baseline")
	require.Len(t, baseline.Standing().Coverage().Files(), 1)
	assert.Equal(t, "a.go", baseline.Standing().Coverage().Files()[0].Path())
}

func TestExecuteUnmeasuredCoverageSeedsAFirstBaselineWithoutCoverage(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	result := executeUnmeasured(t, project, env)

	baseline := env.loaded(t, project, "main")
	assert.False(t, baseline.Standing().IsEmpty())
	assert.False(t, baseline.Standing().Coverage().IsMeasured())
	assert.Empty(t, baseline.Standing().Coverage().Files())
	assert.Nil(t, result.Delta.PreviousCoveragePercent)
}

func TestExecuteUnmeasuredCoverageStillRatchetsFindingsAndArchitecture(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-1", "fp-gone"}, []string{"arch-old"}, nil, nil)
	env.seed(t, project)

	executeUnmeasured(t, project, env, finalize.WithArchIDs([]string{"arch-new"}))

	assert.NotContains(t, env.loaded(t, project, "main").Standing().Fingerprints(), "fp-gone")
}

func TestExecuteWithoutCoverageEvidenceNeverWritesZeroOverTheBaseline(t *testing.T) {
	env := newEnvironment()
	cfRepo := newFakeCaseFileRepo()
	project := mustProject(t, "test", "test", "//test/...")
	prevPct := 80.0
	env.baseline(t, project, "main", []string{"fp-1"}, nil, &prevPct, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
		finalize.WithFingerprints([]string{"fp-1"}),
		finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{Outcome: "pass", EvaluatedAt: time.Now().UTC()}),
	)
	require.NoError(t, err)

	_, err = newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.InDelta(t, 80.0, measuredPercent(t, env.loaded(t, project, "main")), 0.001)
}

func TestExecuteFailedTestsFailTheVerdictWithoutAnyCoverageRule(t *testing.T) {
	for name, opts := range map[string][]finalize.Option{
		"delta mode":    nil,
		"absolute mode": {finalize.WithAbsolute(true)},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			cfRepo := newFakeCaseFileRepo()
			project := mustProject(t, "test", "test", "//test/...")
			env.seed(t, project)
			caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
			require.NoError(t, cfRepo.Save(context.Background(), caseF))
			cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
				append([]finalize.Option{finalize.WithTestResult(casefilevo.TestsFailed)}, opts...)...)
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
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projects))
}

func measuredPercent(t *testing.T, stored baseline.Baseline) float64 {
	t.Helper()
	percent, measured := stored.Standing().Coverage().Percent()
	require.True(t, measured, "baseline coverage must be measured")
	return percent
}

func finalizeBranch(t *testing.T, env *environment, project projectagg.Project, branch string, fingerprints ...string) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	caseF := mustCaseFileWithFindings(t, project.ID(), branch, fingerprints)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.WithFingerprints(fingerprints))
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecuteRetriesTheBaselineUpdateWhenItConflicts(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	env.baseline(t, project, "main", []string{"fp-old"}, nil, nil, nil)
	env.baselines.ConflictsOn["main"] = 2

	finalizeBranch(t, env, project, "main", "fp-1")

	assert.Equal(t, 3, env.baselines.SaveAttempts["main"])
	assert.Equal(t, []string{"fp-1"}, env.loaded(t, project, "main").Standing().Fingerprints())
}

func TestExecuteGivesUpTheBaselineUpdateAfterThreeConflicts(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	env.baseline(t, project, "main", []string{"fp-old"}, nil, nil, nil)
	env.baselines.ConflictsOn["main"] = 10

	result := finalizeBranch(t, env, project, "main", "fp-1")

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, 3, env.baselines.SaveAttempts["main"])
	assert.Equal(t, []string{"fp-old"}, env.loaded(t, project, "main").Standing().Fingerprints())
}

func TestExecuteIgnoresAConflictSeedingTheDefaultBranch(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	env.baselines.ConflictsOn["main"] = 1

	result := finalizeBranch(t, env, project, "feature-z", "fp-1")

	assert.True(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-1"}, env.loaded(t, project, "feature-z").Standing().Fingerprints())
	assert.False(t, casefiletest.HasBaseline(t, env.baselines, testTenant, project.ID(), "main"))
}

func executeFinalizeOutcome(t *testing.T, env *environment, project projectagg.Project, caseF casefileagg.CaseFile, opts ...finalize.Option) finalize.Result {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), append([]finalize.Option{finalize.WithFingerprints([]string{"fp-1"})}, opts...)...)
	require.NoError(t, err)
	res, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return res
}

func caseFileWithArchitectureEvidence(t *testing.T, project projectagg.Project, violations ...architecture.Violation) casefileagg.CaseFile {
	t.Helper()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	now := time.Now().UTC()
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	archEv, err := evidence.NewEvidence(evidence.SubtypeArchitecture, "archtest", content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(archEv, now))
	return caseF
}

func projectWithArchBaseline(t *testing.T, env *environment, failing bool) projectagg.Project {
	t.Helper()
	project := mustProject(t, "test", "test", "//test/...")
	if failing {
		project.EnforceGate(mustFailingGate(), time.Now())
	}
	env.baseline(t, project, "main", []string{"fp-1"}, []string{"arch-old"}, nil, nil)
	env.seed(t, project)
	return project
}

func TestExecuteAnEvaluatedEmptyListOfViolationsClearsTheBaselineOnes(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, false)

	executeFinalize(t, env, project, finalize.WithArchIDs([]string{}))

	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Empty(t, stored.ViolationIDs())
}

func TestExecuteArchitectureEvidenceWithoutViolationsClearsTheBaselineOnes(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, false)

	executeFinalizeOutcome(t, env, project, caseFileWithArchitectureEvidence(t, project))

	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Empty(t, stored.ViolationIDs())
}

func TestExecuteWithoutArchitectureInformationKeepsTheBaselineViolationsOnAPass(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, false)

	result := executeFinalize(t, env, project)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, []string{"arch-old"}, env.loaded(t, project, "main").Standing().ViolationIDs())
}

func failingRunWithANewFinding(t *testing.T, env *environment, project projectagg.Project, opts ...finalize.Option) finalize.Result {
	t.Helper()
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1", "fp-new"})
	return executeFinalizeOutcome(t, env, project, caseF, append([]finalize.Option{finalize.WithFingerprints([]string{"fp-1", "fp-new"})}, opts...)...)
}

func TestExecuteWithoutArchitectureInformationKeepsTheBaselineViolationsOnAFailure(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, true)

	result := failingRunWithANewFinding(t, env, project)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Equal(t, []string{"arch-old"}, stored.ViolationIDs())
}

func TestExecuteAFailingRunKeepsTheViolationsKnownWhenItListsOnlyNewOnes(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, true)

	failingRunWithANewFinding(t, env, project, finalize.WithArchIDs([]string{"arch-new"}))

	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Empty(t, stored.ViolationIDs())
}

func TestExecuteABrokenArchitectureRunKeepsTheKnownViolationsOnAFailure(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, true)

	failingRunWithANewFinding(t, env, project)

	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Equal(t, []string{"arch-old"}, stored.ViolationIDs())
}

func TestExecuteAPreviousCleanBaselineWithKnownViolationsCountsAsPrevious(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", nil, []string{}, nil, nil)
	env.seed(t, project)

	result := executeFinalize(t, env, project)

	assert.True(t, result.Delta.HasPrevious)
}

func TestExecuteAFailingRunDoesNotMakeUnknownViolationsKnownButAPassingOneDoes(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	project.EnforceGate(mustFailingGate(), time.Now())
	env.baseline(t, project, "main", []string{"fp-1"}, nil, nil, nil)
	env.seed(t, project)

	failed := failingRunWithANewFinding(t, env, project, finalize.WithArchIDs([]string{"arch-1", "arch-2"}))

	assert.Equal(t, "fail", failed.Verdict.Outcome)
	assert.False(t, env.loaded(t, project, "main").Standing().Violations().IsKnown())

	passed := executeFinalize(t, env, project, finalize.WithArchIDs([]string{"arch-1", "arch-2"}))

	assert.Equal(t, "pass", passed.Verdict.Outcome)
	stored := env.loaded(t, project, "main").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Equal(t, []string{"arch-1", "arch-2"}, stored.ViolationIDs())
}

func TestExecuteSeedingABaselineWithoutArchitectureInformationLeavesTheViolationsUnknown(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	executeFinalize(t, env, project)

	assert.False(t, env.loaded(t, project, "main").Standing().Violations().IsKnown())
}

func TestExecuteSeedingABaselineWithAnEvaluatedEmptyListRecordsThemAsKnown(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)

	executeFinalize(t, env, project, finalize.WithArchIDs([]string{}))

	assert.True(t, env.loaded(t, project, "main").Standing().Violations().IsKnown())
}

func TestExecuteSeedingAFeatureBranchWithoutArchitectureInformationTakesTheReferenceViolations(t *testing.T) {
	env := newEnvironment()
	project := projectWithArchBaseline(t, env, false)

	finalizeBranch(t, env, project, "feature", "fp-1")

	stored := env.loaded(t, project, "feature").Standing()
	assert.True(t, stored.Violations().IsKnown())
	assert.Equal(t, []string{"arch-old"}, stored.ViolationIDs())
}

const failedBuildDetail = "bazel: some targets failed to build, so they were not analyzed"

func incompleteAnalysisVerdict() finalize.Option {
	return finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
		Outcome:     "fail",
		Rulings:     []finalize.RulingInput{{Subtype: "tool_execution", Passed: false, Detail: failedBuildDetail}},
		EvaluatedAt: time.Now().UTC(),
	})
}

func caseFileWithToolFailure(t *testing.T, project projectagg.Project, branch string, fingerprints []string, degraded bool) casefileagg.CaseFile {
	t.Helper()
	caseF := mustCaseFileWithFindings(t, project.ID(), branch, fingerprints)
	var failed toolexecution.Failure
	var err error
	if degraded {
		failed, err = toolexecution.NewDegradedFailure("golangci-lint", "timed out")
	} else {
		failed, err = toolexecution.NewFailure("bazel", "some targets failed to build, so they were not analyzed")
	}
	require.NoError(t, err)
	content, err := toolexecution.NewContent([]toolexecution.Failure{failed})
	require.NoError(t, err)
	now := time.Now().UTC()
	ev, err := evidence.NewEvidence(evidence.SubtypeToolExecution, "bazel", content, now)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(ev, now))
	return caseF
}

func TestExecuteIncompleteAnalysisLeavesTheBaselineUntouched(t *testing.T) {
	for name, build := range map[string]func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option){
		"judged": func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option) {
			t.Helper()
			return caseFileWithToolFailure(t, project, "main", []string{"fp-existing"}, false), nil
		},
		"precomputed": func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option) {
			t.Helper()
			return mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-existing"}), []finalize.Option{incompleteAnalysisVerdict()}
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			project := mustProject(t, "test", "test", "//test/...")
			cov := 75.0
			env.baseline(t, project, "main", []string{"fp-existing", "fp-other"}, []string{"a1"}, &cov, nil)
			env.seed(t, project)
			caseF, opts := build(t, project)

			result := executeFinalizeOutcome(t, env, project, caseF, append([]finalize.Option{finalize.WithFingerprints([]string{"fp-existing"})}, opts...)...)

			assert.Equal(t, "fail", result.Verdict.Outcome)
			stored := env.loaded(t, project, "main")
			assert.Equal(t, []string{"fp-existing", "fp-other"}, stored.Standing().Fingerprints())
			assert.Equal(t, []string{"a1"}, stored.Standing().ViolationIDs())
			assert.InDelta(t, 75.0, measuredPercent(t, stored), 0.001)
			assert.Zero(t, env.saves())
		})
	}
}

func TestExecuteIncompleteAnalysisSeedsNoBaseline(t *testing.T) {
	for _, branch := range []string{"main", "feature"} {
		for name, build := range map[string]func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option){
			"judged": func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option) {
				t.Helper()
				return caseFileWithToolFailure(t, project, branch, []string{"fp-1"}, false), nil
			},
			"precomputed": func(t *testing.T, project projectagg.Project) (casefileagg.CaseFile, []finalize.Option) {
				t.Helper()
				return mustCaseFileWithFindings(t, project.ID(), branch, []string{"fp-1"}), []finalize.Option{incompleteAnalysisVerdict()}
			},
		} {
			t.Run(branch+"/"+name, func(t *testing.T) {
				env := newEnvironment()
				project := mustProject(t, "test", "test", "//test/...")
				env.seed(t, project)
				caseF, opts := build(t, project)

				result := executeFinalizeOutcome(t, env, project, caseF, opts...)

				assert.False(t, result.BaselineCreated)
				assert.False(t, casefiletest.HasBaseline(t, env.baselines, testTenant, project.ID(), "main"))
				assert.False(t, casefiletest.HasBaseline(t, env.baselines, testTenant, project.ID(), "feature"))
			})
		}
	}
}

func TestExecuteADegradedToolFailureStillRecordsTheBaseline(t *testing.T) {
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-1", "fp-gone"}, nil, nil, nil)
	env.seed(t, project)
	caseF := caseFileWithToolFailure(t, project, "main", []string{"fp-1"}, true)

	result := executeFinalizeOutcome(t, env, project, caseF)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, []string{"fp-1"}, env.loaded(t, project, "main").Standing().Fingerprints())
}

func TestExecuteRejectsAVerdictThatContradictsItsRulings(t *testing.T) {
	tests := []struct {
		name    string
		outcome string
		rulings []finalize.RulingInput
	}{
		{
			name:    "pass with a failed ruling",
			outcome: "pass",
			rulings: []finalize.RulingInput{{Subtype: "code_quality", Passed: false, Detail: "5 errors"}},
		},
		{
			name:    "fail without a failed ruling",
			outcome: "fail",
			rulings: []finalize.RulingInput{{Subtype: "code_quality", Passed: true}},
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			cfRepo := newFakeCaseFileRepo()
			env := newEnvironment()
			project := mustProject(t, "test", "test", "//test/...")
			env.seed(t, project)
			caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
			require.NoError(t, cfRepo.Save(context.Background(), caseF))
			handler := newHandler(cfRepo, env)

			cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(),
				finalize.WithPrecomputedVerdict(finalize.PrecomputedVerdict{
					Outcome:     tcase.outcome,
					Rulings:     tcase.rulings,
					EvaluatedAt: time.Now().UTC(),
				}),
			)
			require.NoError(t, err)

			_, err = handler.Execute(context.Background(), cmd)

			require.ErrorIs(t, err, verdict.ErrInvalidVerdict)
			stored, findErr := cfRepo.FindByID(context.Background(), testTenant, caseF.ID())
			require.NoError(t, findErr)
			assert.False(t, stored.IsJudged())
			assert.Equal(t, 0, env.saves(), "baseline must not be touched")
		})
	}
}
