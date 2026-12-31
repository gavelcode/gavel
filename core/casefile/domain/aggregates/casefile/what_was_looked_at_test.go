package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func scopeOf(t *testing.T, pattern string, excludes ...string) projectvo.Scope {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	parsedExcludes := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		each, err := projectvo.NewTargetPattern(exclude)
		require.NoError(t, err)
		parsedExcludes = append(parsedExcludes, each)
	}
	scope, err := projectvo.NewScope(parsed, parsedExcludes)
	require.NoError(t, err)
	return scope
}

func caseFileLookingAt(t *testing.T, scope projectvo.Scope) *casefileagg.CaseFile {
	t.Helper()
	caseF, err := casefileagg.NewCaseFile(testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime, casefileagg.LookingAt(scope))
	require.NoError(t, err)
	return &caseF
}

func origin(t *testing.T, source, place string) standing.Origin {
	t.Helper()
	return standing.NewOrigin(casefiletest.Source(t, source), place)
}

func referenceFiled(t *testing.T, findings map[string]standing.Origin, violations map[string]standing.Origin) standing.Standing {
	t.Helper()
	fingerprints := make([]string, 0, len(findings))
	ids := make([]string, 0, len(violations))
	for fingerprint := range findings {
		fingerprints = append(fingerprints, fingerprint)
	}
	for id := range violations {
		ids = append(ids, id)
	}
	return standing.New(casefiletest.KnownFindings(fingerprints).WithOrigins(findings), standing.KnownViolations(ids).WithOrigins(violations), standing.Unmeasured())
}

func reported(t *testing.T, tool, file string, fingerprints ...string) []finding.Finding {
	t.Helper()
	listed := make([]finding.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		listed = append(listed, mustFinding(t, tool, "rule", finding.SeverityError, file, 1, "message", mustFingerprintID(t, fingerprint)))
	}
	return listed
}

func TestJudgeResolvesNothingOfAToolThatIsNoLongerInTheRun(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{
		"rust-1":  origin(t, "clippy", "backend/a.rs"),
		"rust-2":  origin(t, "clippy", "backend/b.rs"),
		"typed-1": origin(t, "eslint", "frontend/a.ts"),
		"typed-2": origin(t, "eslint", "frontend/b.ts"),
		"typed-3": origin(t, "eslint", "frontend/c.ts"),
	}, nil)
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, reported(t, "clippy", "backend/b.rs", "rust-2")), testTime))

	verdictOf, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	require.NotNil(t, compared)
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount(), "only the fix of the tool that ran counts")
	found, _ := caseF.Changes()
	assert.Equal(t, 1, found.ResolvedCount())
	assert.Equal(t, 1, found.ExistingCount())
	assert.True(t, rulingFor(verdictOf, evidence.SubtypeToolExecution).Passed())
}

func TestJudgeEvaluatesMinResolvedOnlyOverWhatTheRunLookedAt(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{
		"typed-1": origin(t, "eslint", "frontend/a.ts"),
		"typed-2": origin(t, "eslint", "frontend/b.ts"),
	}, nil)
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))
	gate := gateOf(t, ruleOf(t, evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance(), qualitygate.WithMinResolved(1)))

	verdictOf, _, err := caseF.Judge(gate, comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.False(t, rulingFor(verdictOf, evidence.SubtypeCodeQuality).Passed())
	assert.Equal(t, "resolved 0 (min 1)", rulingFor(verdictOf, evidence.SubtypeCodeQuality).Detail())
}

func TestJudgeResolvesNothingOutsideTheScopeTheRunLookedAt(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{
		"inside":  origin(t, "clippy", "backend/a.rs"),
		"outside": origin(t, "clippy", "frontend/a.rs"),
		"gen":     origin(t, "clippy", "backend/gen/a.rs"),
	}, map[string]standing.Origin{
		"v-inside":  origin(t, "archtest", "backend/core"),
		"v-outside": origin(t, "archtest", "frontend/app"),
	})
	caseF := caseFileLookingAt(t, scopeOf(t, "//backend/...", "//backend/gen/..."))
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))
	require.NoError(t, caseF.AddEvidence(mustArchitectureEvidence(t), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
	violations, evaluated := compared.Violations()
	require.True(t, evaluated)
	assert.Equal(t, 1, violations.ResolvedCount())
}

func TestJudgeKeepsResolvingWhatWasFixedInsideTheScope(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{"inside": origin(t, "clippy", "backend/a.rs")}, nil)
	caseF := caseFileLookingAt(t, scopeOf(t, "//backend/..."))
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestJudgeResolvesAViolationOnlyWhenTheRunEvaluatedItsSource(t *testing.T) {
	violation, err := architecture.NewViolation("deps", "backend/core", "backend/db", "message")
	require.NoError(t, err)
	reference := referenceFiled(t, nil, map[string]standing.Origin{violation.ID(): origin(t, "archtest-rust", "backend/core")})
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustArchitectureEvidence(t), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	violations, evaluated := compared.Violations()
	require.True(t, evaluated)
	assert.Zero(t, violations.ResolvedCount(), "archtest did not submit what archtest-rust reported")
}

func TestObservedSaysTheScopeAndTheSourcesOfTheRun(t *testing.T) {
	caseF := caseFileLookingAt(t, scopeOf(t, "//backend/..."))
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, reported(t, "clippy", "backend/a.rs", "a")), testTime))

	observed, err := caseF.Observed()

	require.NoError(t, err)
	scope, scoped := observed.Scope()
	assert.True(t, scoped)
	assert.Equal(t, "//backend/...", scope.Pattern().String())
	assert.Equal(t, map[string]standing.Origin{"a": origin(t, "clippy", "backend/a.rs")}, observed.Findings().Origins())
	_, scoped = mustNewCaseFile(t).Scope()
	assert.False(t, scoped)
}

func TestJudgeResolvesNothingOfWhatTheRunSaysItDidNotLookAt(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{
		"left":  origin(t, "clippy", "backend/left.rs"),
		"fixed": origin(t, "clippy", "backend/fixed.rs"),
	}, nil)
	left := []standing.Origin{origin(t, "clippy", "backend/left.rs")}
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference).NotLookingAt(left), testTime)

	require.NoError(t, err)
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
	found, _ := caseF.Changes()
	assert.Equal(t, 1, found.ResolvedCount())
	assert.Equal(t, left, caseF.NotLookedAt())
	observed, err := caseF.Observed()
	require.NoError(t, err)
	assert.Equal(t, []string{"left"}, reference.RatchetedBy(observed).Fingerprints())
}

func TestWhatTheRunDidNotLookAtIsStillNotLookedAtWhenTheCaseFileIsReconstituted(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{"left": origin(t, "clippy", "backend/left.rs")}, nil)
	left := []standing.Origin{origin(t, "clippy", "backend/left.rs")}
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))
	_, _, err := caseF.Judge(gateOf(t), comparedWith(reference).NotLookingAt(left), testTime)
	require.NoError(t, err)
	judged, _ := caseF.Verdict()
	found, _ := caseF.Changes()

	stored, err := casefileagg.ReconstituteCaseFile(caseF.ID(), caseF.TenantID(), caseF.ProjectID(), caseF.CommitSHA(), caseF.Branch(), caseF.StartedAt(), caseF.CommitSeenAt(), caseF.Evidences(), &judged, &found, false, 2, casefileagg.NotLookingAt(caseF.NotLookedAt()))
	require.NoError(t, err)

	observed, err := stored.Observed()
	require.NoError(t, err)
	assert.Equal(t, left, stored.NotLookedAt())
	assert.Equal(t, []string{"left"}, reference.RatchetedBy(observed).Fingerprints())
}

func TestACaseFileThatWasNotToldWhatWasNotLookedAtLooksAtEverything(t *testing.T) {
	reference := referenceFiled(t, map[string]standing.Origin{"left": origin(t, "clippy", "backend/left.rs")}, nil)
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "clippy", testTime, nil), testTime))

	_, compared, err := caseF.Judge(gateOf(t), comparedWith(reference), testTime)

	require.NoError(t, err)
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
	assert.Empty(t, caseF.NotLookedAt())
}
