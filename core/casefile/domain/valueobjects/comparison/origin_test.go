package comparison_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func originFrom(t *testing.T, source, place string) standing.Origin {
	t.Helper()
	return standing.NewOrigin(casefiletest.Source(t, source), place)
}

func referenceOf(findings map[string]standing.Origin, violations map[string]standing.Origin) standing.Standing {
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

func runOf(t *testing.T, sources []string, architecture []string, seen ...string) standing.Standing {
	t.Helper()
	submitting := make([]evidence.Source, 0, len(sources))
	submittingArchitecture := make([]evidence.Source, 0, len(architecture))
	for _, name := range sources {
		submitting = append(submitting, casefiletest.Source(t, name))
	}
	for _, name := range architecture {
		submittingArchitecture = append(submittingArchitecture, casefiletest.Source(t, name))
	}
	findings := casefiletest.KnownFindings(seen).SubmittedBy(map[evidence.Subtype][]evidence.Source{evidence.SubtypeCodeQuality: submitting})
	return standing.New(findings, standing.KnownViolations(nil).SubmittedBy(submittingArchitecture), standing.Unmeasured())
}

func scopeOf(t *testing.T, pattern string) projectvo.Scope {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	scope, err := projectvo.NewScope(parsed, nil)
	require.NoError(t, err)
	return scope
}

func TestAToolThatLeftTheRunResolvesNothingOfItsFindings(t *testing.T) {
	reference := referenceOf(map[string]standing.Origin{"rust": originFrom(t, "clippy", "a.rs"), "typed": originFrom(t, "eslint", "a.ts")}, nil)
	current := runOf(t, []string{"clippy"}, nil, "rust")

	compared := comparison.Between(reference, current)

	assert.Zero(t, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Zero(t, compared.Fingerprints().ResolvedCount())
	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
}

func TestInAProjectWithTwoToolsOneRealFixAndOneToolTakenOutCountOne(t *testing.T) {
	reference := referenceOf(map[string]standing.Origin{
		"fixed": originFrom(t, "clippy", "a.rs"), "kept": originFrom(t, "clippy", "b.rs"),
		"typed": originFrom(t, "eslint", "a.ts"), "typed-2": originFrom(t, "eslint", "b.ts"),
	}, nil)
	current := runOf(t, []string{"clippy"}, nil, "kept")

	compared := comparison.Between(reference, current)

	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
}

func TestANarrowerPatternResolvesNothingOutsideIt(t *testing.T) {
	reference := referenceOf(map[string]standing.Origin{"inside": originFrom(t, "clippy", "backend/a.rs"), "outside": originFrom(t, "clippy", "frontend/a.rs")}, nil)
	current := runOf(t, []string{"clippy"}, nil).LookingAt(scopeOf(t, "//backend/..."))

	compared := comparison.Between(reference, current)

	assert.Equal(t, 1, compared.Fingerprints().ResolvedCount())
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeCodeQuality))
}

func TestAViolationOfAnotherSourceOrOutsideTheScopeIsNotResolved(t *testing.T) {
	reference := referenceOf(nil, map[string]standing.Origin{
		"inside":  originFrom(t, "archtest", "backend/core"),
		"outside": originFrom(t, "archtest", "frontend/app"),
		"other":   originFrom(t, "archtest-ts", "backend/core"),
	})
	current := runOf(t, []string{"clippy"}, []string{"archtest"}).LookingAt(scopeOf(t, "//backend/..."))

	compared := comparison.Between(reference, current)

	violations, evaluated := compared.Violations()
	require.True(t, evaluated)
	assert.Equal(t, 1, violations.ResolvedCount())
	assert.Equal(t, 1, compared.Resolved(evidence.SubtypeArchitecture))
	assert.Zero(t, violations.ExistingCount())
}

func TestWhatAToolNoLongerSeesStaysExistingWhenItComesBack(t *testing.T) {
	reference := referenceOf(map[string]standing.Origin{"typed": originFrom(t, "eslint", "a.ts")}, nil)
	comeBack := runOf(t, []string{"clippy", "eslint"}, nil, "typed")

	compared := comparison.Between(reference, comeBack)

	assert.Equal(t, 1, compared.Fingerprints().ExistingCount())
	assert.Zero(t, compared.Fingerprints().NewCount())
}
