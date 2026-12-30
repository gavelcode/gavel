package recordbaseline_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	epoch       = time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC)
)

type scriptedBaselines struct {
	*casefiletest.Baselines
	saveFailsOn map[string]error
	findFailsOn map[string]error
}

func (scripted *scriptedBaselines) Save(ctx context.Context, toSave baseline.Baseline) error {
	if err := scripted.saveFailsOn[toSave.Branch().String()]; err != nil {
		return err
	}
	if err := scripted.Baselines.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func (scripted *scriptedBaselines) FindByBranch(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, branch casefilevo.Branch) (baseline.Baseline, error) {
	if err := scripted.findFailsOn[branch.String()]; err != nil {
		return baseline.Baseline{}, err
	}
	found, err := scripted.Baselines.FindByBranch(ctx, tenantID, projectID, branch)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("find: %w", err)
	}
	return found, nil
}

type fixedPolicies struct {
	defaultBranch string
	former        []string
}

func (policies fixedPolicies) ForProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID) (judgingpolicy.Policy, error) {
	gate, err := qualitygate.NewGate(nil)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("empty gate: %w", err)
	}
	name := policies.defaultBranch
	if name == "" {
		name = "main"
	}
	branch, err := casefilevo.NewBranch(name)
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("default branch: %w", err)
	}
	former := make([]casefilevo.Branch, 0, len(policies.former))
	for _, formerName := range policies.former {
		formerBranch, err := casefilevo.NewBranch(formerName)
		if err != nil {
			return judgingpolicy.Policy{}, fmt.Errorf("former default branch: %w", err)
		}
		former = append(former, formerBranch)
	}
	policy, err := judgingpolicy.New(branch, gate, judgingpolicy.WithFormerDefaultBranches(former))
	if err != nil {
		return judgingpolicy.Policy{}, fmt.Errorf("judging policy: %w", err)
	}
	return policy, nil
}

type world struct {
	cases     *memory.CaseFileRepository
	baselines *scriptedBaselines
	logs      *strings.Builder
	handler   *recordbaseline.Handler
}

func newWorld() *world {
	return newWorldFollowing("main")
}

func newWorldFollowing(defaultBranch string, former ...string) *world {
	logs := &strings.Builder{}
	baselines := &scriptedBaselines{Baselines: casefiletest.NewBaselines(), saveFailsOn: map[string]error{}, findFailsOn: map[string]error{}}
	cases := memory.NewCaseFileRepository()
	logger := slog.New(slog.NewTextHandler(logs, nil))
	return &world{
		cases:     cases,
		baselines: baselines,
		logs:      logs,
		handler:   recordbaseline.NewHandler(cases, fixedPolicies{defaultBranch: defaultBranch, former: former}, baselines, recordbaseline.WithLogger(logger)),
	}
}

const (
	passes     = "pass"
	fails      = "fail"
	incomplete = "incomplete"
)

type run struct {
	branch     string
	startedAt  time.Time
	seenAt     time.Time
	findings   []string
	sast       []string
	violations []string
	between    []architecture.Violation
	coverage   *float64
	outcome    string
	fresh      bool
	unjudged   bool
	degraded   bool
	partial    bool
	noCoverage casefilevo.CoverageGapReason
}

func percent(value float64) *float64 { return &value }

func (world *world) judged(t *testing.T, spec run) string {
	t.Helper()
	if spec.branch == "" {
		spec.branch = "main"
	}
	if spec.startedAt.IsZero() {
		spec.startedAt = epoch
	}
	commit, err := casefilevo.NewCommitSHA(fmt.Sprintf("abc%d", spec.startedAt.Unix()))
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch(spec.branch)
	require.NoError(t, err)
	var opts []casefileagg.Option
	if spec.fresh {
		opts = append(opts, casefileagg.Absolute())
	}
	if !spec.seenAt.IsZero() {
		opts = append(opts, casefileagg.CommitFirstSeenAt(spec.seenAt))
	}
	caseFile, err := casefileagg.NewCaseFile(testTenant, testProject, commit, branch, spec.startedAt, spec.startedAt, opts...)
	require.NoError(t, err)
	addFindings(t, &caseFile, evidence.SubtypeCodeQuality, spec.findings)
	addFindings(t, &caseFile, evidence.SubtypeSAST, spec.sast)
	addViolations(t, &caseFile, spec.violations)
	addViolationValues(t, &caseFile, spec.between)
	addCoverage(t, &caseFile, spec.coverage)
	circumstance := circumstances.New()
	if spec.partial {
		circumstance = circumstance.OverPartOfTheProject()
	}
	if spec.noCoverage != "" {
		circumstance = circumstance.WithoutCoverage(spec.noCoverage)
	}
	if spec.degraded {
		failed, err := toolexecution.NewDegradedFailure("linter", "analysed part")
		require.NoError(t, err)
		content, err := toolexecution.NewContent([]toolexecution.Failure{failed})
		require.NoError(t, err)
		collected, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, "linter"), content, spec.startedAt)
		require.NoError(t, err)
		require.NoError(t, caseFile.AddEvidence(collected, spec.startedAt))
	}
	switch spec.outcome {
	case fails:
		circumstance = circumstance.WithTests(casefilevo.TestsFailed)
	case incomplete:
		failed, err := toolexecution.NewFailure("linter", "crashed")
		require.NoError(t, err)
		content, err := toolexecution.NewContent([]toolexecution.Failure{failed})
		require.NoError(t, err)
		collected, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, "linter"), content, spec.startedAt)
		require.NoError(t, err)
		require.NoError(t, caseFile.AddEvidence(collected, spec.startedAt))
	}
	if !spec.unjudged {
		_, _, err = caseFile.Judge(gateLookingAt(t, spec), circumstance, spec.startedAt)
		require.NoError(t, err)
	}
	require.NoError(t, world.cases.Save(context.Background(), caseFile))
	return caseFile.ID().String()
}

func gateLookingAt(t *testing.T, spec run) qualitygate.Gate {
	t.Helper()
	const lenient = 1000000
	var rules []qualitygate.Rule
	for subtype, looked := range map[evidence.Subtype]bool{evidence.SubtypeCodeQuality: spec.findings != nil, evidence.SubtypeSAST: spec.sast != nil} {
		if !looked {
			continue
		}
		strategy, err := qualitygate.NewCountBySeverity(lenient, lenient, lenient)
		require.NoError(t, err)
		rule, err := qualitygate.NewRule(subtype, strategy)
		require.NoError(t, err)
		rules = append(rules, rule)
	}
	if spec.violations != nil || spec.between != nil {
		strategy, err := qualitygate.NewMaxViolations(lenient)
		require.NoError(t, err)
		rule, err := qualitygate.NewRule(evidence.SubtypeArchitecture, strategy)
		require.NoError(t, err)
		rules = append(rules, rule)
	}
	gate, err := qualitygate.NewGate(rules)
	require.NoError(t, err)
	return gate
}

func addFindings(t *testing.T, caseFile *casefileagg.CaseFile, subtype evidence.Subtype, fingerprints []string) {
	t.Helper()
	if fingerprints == nil {
		return
	}
	found := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		id, err := finding.NewFingerprintID(fingerprint)
		require.NoError(t, err)
		one, err := finding.NewFinding("tool", "rule", finding.SeverityWarning, "file.go", 1, "msg", id)
		require.NoError(t, err)
		found = append(found, one)
	}
	content, err := finding.NewContent(subtype, found)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(subtype, casefiletest.Source(t, "tool-"+subtype.String()), content, epoch)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(collected, epoch))
}

func addViolations(t *testing.T, caseFile *casefileagg.CaseFile, ids []string) {
	t.Helper()
	if ids == nil {
		return
	}
	violations := make([]architecture.Violation, 0, len(ids))
	for _, id := range ids {
		parts := strings.SplitN(id, ":", 3)
		require.Len(t, parts, 3)
		violation, err := architecture.NewViolation(parts[0], parts[1], parts[2], "forbidden")
		require.NoError(t, err)
		violations = append(violations, violation)
	}
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, epoch)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(collected, epoch))
}

func addViolationValues(t *testing.T, caseFile *casefileagg.CaseFile, violations []architecture.Violation) {
	t.Helper()
	if violations == nil {
		return
	}
	content, err := architecture.NewContent(violations)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, epoch)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(collected, epoch))
}

func betweenLayers(t *testing.T, rule, sourcePkg, targetPkg, sourceLayer, targetLayer string) architecture.Violation {
	t.Helper()
	violation, err := architecture.NewViolation(rule, sourcePkg, targetPkg, "forbidden", architecture.BetweenLayers(sourceLayer, targetLayer))
	require.NoError(t, err)
	return violation
}

func addCoverage(t *testing.T, caseFile *casefileagg.CaseFile, covered *float64) {
	t.Helper()
	if covered == nil {
		return
	}
	content, err := coverage.NewContent(100, int(*covered), nil)
	require.NoError(t, err)
	collected, err := casefileagg.NewEvidence(evidence.SubtypeCoverage, casefiletest.Source(t, "test"), content, epoch)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(collected, epoch))
}

func (world *world) seed(t *testing.T, branch string, first standing.Standing) {
	t.Helper()
	casefiletest.SeedBaseline(t, world.baselines, testTenant, testProject, branch, first)
	world.baselines.SaveAttempts = map[string]int{}
}

func (world *world) stored(t *testing.T, branch string) standing.Standing {
	t.Helper()
	return casefiletest.LoadBaseline(t, world.baselines, testTenant, testProject, branch).Standing()
}

func (world *world) has(t *testing.T, branch string) bool {
	t.Helper()
	return casefiletest.HasBaseline(t, world.baselines, testTenant, testProject, branch)
}

func (world *world) record(t *testing.T, caseFileID string, opts ...recordbaseline.Option) (recordbaseline.Result, error) {
	t.Helper()
	cmd, err := recordbaseline.NewCommand(testTenant.String(), caseFileID, opts...)
	require.NoError(t, err)
	result, err := world.handler.Execute(context.Background(), cmd)
	if err != nil {
		return result, fmt.Errorf("record baseline: %w", err)
	}
	return result, nil
}

func measuring(fingerprints ...string) standing.Standing {
	return standing.New(casefiletest.KnownFindings(fingerprints), standing.UnknownViolations(), standing.Unmeasured())
}

func bySubtype(findings map[evidence.Subtype][]string) standing.Standing {
	return standing.New(casefiletest.FindingsOf(findings), standing.UnknownViolations(), standing.Unmeasured())
}
