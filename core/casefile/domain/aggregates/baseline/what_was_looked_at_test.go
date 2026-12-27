package baseline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func originOf(t *testing.T, source, place string) standing.Origin {
	t.Helper()
	if source == "" {
		return standing.NewOrigin(evidence.Source{}, place)
	}
	return standing.NewOrigin(casefiletest.Source(t, source), place)
}

func filedBy(t *testing.T, origins map[string]standing.Origin) standing.Standing {
	t.Helper()
	fingerprints := make([]string, 0, len(origins))
	for fingerprint := range origins {
		fingerprints = append(fingerprints, fingerprint)
	}
	return standing.New(casefiletest.KnownFindings(fingerprints).WithOrigins(origins), standing.UnknownViolations(), standing.Unmeasured())
}

func runBy(t *testing.T, sources []string, origins map[string]standing.Origin) standing.Standing {
	t.Helper()
	fingerprints := make([]string, 0, len(origins))
	for fingerprint := range origins {
		fingerprints = append(fingerprints, fingerprint)
	}
	submitting := make([]evidence.Source, 0, len(sources))
	for _, name := range sources {
		submitting = append(submitting, casefiletest.Source(t, name))
	}
	findings := casefiletest.KnownFindings(fingerprints).WithOrigins(origins).SubmittedBy(map[evidence.Subtype][]evidence.Source{evidence.SubtypeCodeQuality: submitting})
	return standing.New(findings, standing.UnknownViolations(), standing.Unmeasured())
}

func lookingAt(t *testing.T, seen standing.Standing, pattern string) standing.Standing {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(parsed, nil)
	require.NoError(t, err)
	return seen.LookingAt(scope)
}

func TestAToolTakenOutOfTheRunResolvesNothingOfItsFindingsWhateverTheVerdict(t *testing.T) {
	start := filedBy(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "backend/a.rs"), "typed": originOf(t, "eslint", "frontend/a.ts")})
	run := runBy(t, []string{"clippy"}, nil)

	for _, result := range []string{"pass", "fail"} {
		stored := seeded(t, start)

		stored.ApplyVerdict(offer.Of(outcome(t, result), run, evaluatedAt))

		assert.Equal(t, []string{"typed"}, stored.Standing().Fingerprints(), result)
	}
}

func TestWhatWasKeptIsExistingWhenTheToolComesBack(t *testing.T) {
	stored := seeded(t, filedBy(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "backend/a.rs"), "typed": originOf(t, "eslint", "frontend/a.ts")}))
	stored.ApplyVerdict(offer.Of(outcome(t, "pass"), runBy(t, []string{"clippy"}, nil), evaluatedAt))

	comesBack := runBy(t, []string{"clippy", "eslint"}, map[string]standing.Origin{"typed": originOf(t, "eslint", "frontend/a.ts")})
	compared := comparison.Between(stored.Standing(), comesBack)

	assert.Zero(t, compared.Fingerprints().NewCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
}

func TestANarrowerPatternResolvesNothingOutsideItWhateverTheVerdict(t *testing.T) {
	start := filedBy(t, map[string]standing.Origin{"inside": originOf(t, "clippy", "backend/a.rs"), "outside": originOf(t, "clippy", "frontend/a.rs")})
	run := lookingAt(t, runBy(t, []string{"clippy"}, nil), "//backend/...")

	for _, result := range []string{"pass", "fail"} {
		stored := seeded(t, start)

		stored.ApplyVerdict(offer.Of(outcome(t, result), run, evaluatedAt))

		assert.Equal(t, []string{"outside"}, stored.Standing().Fingerprints(), result)
	}
}

func TestAFixedFindingOfAToolThatRanIsResolvedAsAlways(t *testing.T) {
	stored := seeded(t, filedBy(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "backend/a.rs"), "typed": originOf(t, "eslint", "frontend/a.ts")}))

	stored.ApplyVerdict(offer.Of(outcome(t, "pass"), runBy(t, []string{"clippy", "eslint"}, map[string]standing.Origin{"typed": originOf(t, "eslint", "frontend/a.ts")}), evaluatedAt))

	assert.Equal(t, []string{"typed"}, stored.Standing().Fingerprints())
}

func TestAFailingRunTeachesTheOriginToABaselineThatDidNotHaveIt(t *testing.T) {
	stored := seeded(t, filedBy(t, map[string]standing.Origin{"a": originOf(t, "", "")}))

	stored.ApplyVerdict(offer.Of(outcome(t, "fail"), runBy(t, []string{"clippy"}, map[string]standing.Origin{"a": originOf(t, "clippy", "backend/a.rs")}), evaluatedAt))

	assert.Equal(t, map[string]standing.Origin{"a": originOf(t, "clippy", "backend/a.rs")}, stored.Standing().Findings().Origins())
}

func TestTheFirstRunOfABranchKeepsWhatTheReferenceHasOfAToolTakenOut(t *testing.T) {
	reference := filedBy(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "backend/a.rs"), "typed": originOf(t, "eslint", "frontend/a.ts")})
	run := runBy(t, []string{"clippy"}, nil)

	first, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), offer.Of(outcome(t, "pass"), run, evaluatedAt), reference)

	require.NoError(t, err)
	assert.Equal(t, []string{"typed"}, first.Own().Standing().Fingerprints())
}

func observedOf(t *testing.T, pattern string, findings ...finding.Finding) standing.Standing {
	t.Helper()
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	made, err := dossier.Of([]dossier.Submission{dossier.Submitted(casefiletest.Source(t, "golangci-lint"), content)})
	require.NoError(t, err)
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(parsed, nil)
	require.NoError(t, err)
	observed, err := made.LookingAt(scope).Standing()
	require.NoError(t, err)
	return observed
}

func findingIn(t *testing.T, fingerprint, file string) finding.Finding {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	made, err := finding.NewFinding("golangci-lint", "rule", finding.SeverityWarning, file, 1, "msg", id)
	require.NoError(t, err)
	return made
}

func TestAFindingOutsideTheScopeOfTheRunThatSawItIsResolvedWhenItIsGone(t *testing.T) {
	learned := observedOf(t, "//apps/server/...", findingIn(t, "web", "apps/web/x.go"), findingIn(t, "server", "apps/server/a.go"))
	later := observedOf(t, "//apps/server/...", findingIn(t, "server", "apps/server/a.go"))

	compared := comparison.Between(learned, later)

	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestAFindingLearnedWithAWiderPatternStaysWhenThePatternGetsNarrower(t *testing.T) {
	learned := observedOf(t, "//apps/...", findingIn(t, "web", "apps/web/x.go"), findingIn(t, "server", "apps/server/a.go"))
	later := observedOf(t, "//apps/server/...", findingIn(t, "server", "apps/server/a.go"))

	compared := comparison.Between(learned, later)

	assert.Zero(t, compared.Fingerprints().ResolvedCount())
}
