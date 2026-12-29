package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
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

func baselineOf(t *testing.T, origins map[string]standing.Origin) standing.Standing {
	t.Helper()
	fingerprints := make([]string, 0, len(origins))
	for fingerprint := range origins {
		fingerprints = append(fingerprints, fingerprint)
	}
	return standing.New(casefiletest.KnownFindings(fingerprints).WithOrigins(origins), standing.UnknownViolations(), standing.Unmeasured())
}

func violationsBaselineOf(t *testing.T, origins map[string]standing.Origin) standing.Standing {
	t.Helper()
	ids := make([]string, 0, len(origins))
	for id := range origins {
		ids = append(ids, id)
	}
	return standing.New(standing.UnknownFindings(), standing.KnownViolations(ids).WithOrigins(origins), standing.Unmeasured())
}

func lookedAt(t *testing.T, seen standing.Standing, sources []string, fingerprints ...string) standing.Standing {
	t.Helper()
	submitting := make([]evidence.Source, 0, len(sources))
	for _, name := range sources {
		submitting = append(submitting, casefiletest.Source(t, name))
	}
	findings := casefiletest.KnownFindings(fingerprints).SubmittedBy(map[evidence.Subtype][]evidence.Source{evidence.SubtypeCodeQuality: submitting})
	return standing.New(findings, seen.Violations(), seen.Coverage())
}

func TestAnOriginSaysWhatItKnows(t *testing.T) {
	both := originOf(t, "clippy", "src/lib.rs")
	source, hasSource := both.Source()
	place, hasPlace := both.Place()

	assert.True(t, hasSource)
	assert.Equal(t, "clippy", source.String())
	assert.True(t, hasPlace)
	assert.Equal(t, "src/lib.rs", place)
	assert.False(t, both.IsUnknown())
	assert.True(t, originOf(t, "", "").IsUnknown())
	_, hasSource = originOf(t, "", "a.rs").Source()
	assert.False(t, hasSource)
	_, hasPlace = originOf(t, "clippy", "").Place()
	assert.False(t, hasPlace)
	assert.True(t, both.Equal(originOf(t, "clippy", "src/lib.rs")))
	assert.False(t, both.Equal(originOf(t, "eslint", "src/lib.rs")))
}

func TestFindingsKeepTheOriginOfEachKnownFindingAndOnlyTheKnownOnes(t *testing.T) {
	findings := casefiletest.KnownFindings([]string{"a", "b"}).WithOrigins(map[string]standing.Origin{
		"a":     originOf(t, "clippy", "src/lib.rs"),
		"b":     originOf(t, "", ""),
		"ghost": originOf(t, "eslint", "x.ts"),
	})

	assert.Equal(t, map[string]standing.Origin{"a": originOf(t, "clippy", "src/lib.rs")}, findings.Origins())
}

func TestAFindingAnotherRunSawAgainTakesTheOriginOfThatRun(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"a": originOf(t, "", "")})
	run := baselineOf(t, map[string]standing.Origin{"a": originOf(t, "clippy", "src/lib.rs")})

	for name, result := range map[string]standing.Standing{
		"ratcheted by a failing run": baseline.RatchetedBy(run),
		"replaced by a passing run":  run.KeepingUnknownOf(baseline),
	} {
		assert.Equal(t, map[string]standing.Origin{"a": originOf(t, "clippy", "src/lib.rs")}, result.Findings().Origins(), name)
	}
}

func TestARunThatDidNotSubmitTheSourceOfAFindingResolvesNothingOfIt(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"rust":  originOf(t, "clippy", "src/lib.rs"),
		"typed": originOf(t, "eslint", "web/app.ts"),
	})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"})

	ratcheted := baseline.RatchetedBy(run)
	replaced := run.KeepingUnknownOf(baseline)

	assert.Equal(t, []string{"typed"}, ratcheted.Fingerprints())
	assert.Equal(t, []string{"typed"}, replaced.Fingerprints())
}

func TestARunThatSubmittedTheSourceResolvesWhatItDoesNotSeeAnymore(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "src/lib.rs"), "typed": originOf(t, "eslint", "web/app.ts")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy", "eslint"})

	assert.Empty(t, baseline.RatchetedBy(run).Fingerprints())
	assert.Empty(t, run.KeepingUnknownOf(baseline).Fingerprints())
}

func TestAFindingOfAnUnknownSourceIsAnsweredByEveryRunOfItsKind(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"old": originOf(t, "", "")})
	run := lookedAt(t, standing.Standing{}, []string{"eslint"})

	assert.Empty(t, baseline.RatchetedBy(run).Fingerprints())
}

func TestARunWhoseSourcesAreUnknownAnswersForEverySourceOfTheKind(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "src/lib.rs")})
	run := standing.New(casefiletest.KnownFindings(nil), standing.UnknownViolations(), standing.Unmeasured())

	assert.Empty(t, baseline.RatchetedBy(run).Fingerprints())
}

func TestARunSpeaksOnlyAboutTheKindsItSubmittedEvenIfTheSourceMatches(t *testing.T) {
	baseline := standing.New(
		casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeSAST: {"s"}}).WithOrigins(map[string]standing.Origin{"s": originOf(t, "clippy", "a.rs")}),
		standing.UnknownViolations(), standing.Unmeasured())
	run := lookedAt(t, standing.Standing{}, []string{"clippy"})

	assert.Equal(t, []string{"s"}, baseline.RatchetedBy(run).Fingerprints())
}

func TestARunSpeaksOnlyAboutTheFilesWithinTheScopeItLookedAt(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"inside":  originOf(t, "clippy", "backend/src/lib.rs"),
		"outside": originOf(t, "clippy", "frontend/src/app.rs"),
		"nowhere": originOf(t, "clippy", ""),
	})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}).LookingAt(scopeOf(t, "//backend/..."))

	assert.Equal(t, []string{"outside"}, baseline.RatchetedBy(run).Fingerprints())
	assert.Equal(t, []string{"outside"}, run.KeepingUnknownOf(baseline).Fingerprints())
}

func TestAnExcludedPlaceIsNotWithinTheScope(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"gen": originOf(t, "clippy", "backend/gen/a.rs"), "kept": originOf(t, "clippy", "backend/src/a.rs")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}).LookingAt(scopeOf(t, "//backend/...", "//backend/gen/..."))

	assert.Equal(t, []string{"gen"}, baseline.RatchetedBy(run).Fingerprints())
}

func TestARunWithoutAScopeLookedAtEverything(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"far": originOf(t, "clippy", "anywhere/a.rs")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"})

	_, scoped := run.Scope()
	assert.False(t, scoped)
	assert.Empty(t, baseline.RatchetedBy(run).Fingerprints())
}

func TestAFindingTheRunSeesIsAnsweredWhateverItsOriginAndScope(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"a": originOf(t, "eslint", "frontend/a.ts")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}, "a").LookingAt(scopeOf(t, "//backend/..."))

	assert.Equal(t, []string{"a"}, baseline.RatchetedBy(run).Fingerprints())
	assert.Equal(t, []string{"a"}, run.KeepingUnknownOf(baseline).Fingerprints())
}

func TestAViolationIsAnsweredOnlyByARunThatSubmittedItsSourceWithinItsScope(t *testing.T) {
	baseline := violationsBaselineOf(t, map[string]standing.Origin{
		"rust":     originOf(t, "archtest-rust", "backend/core"),
		"ts":       originOf(t, "archtest-ts", "frontend/app"),
		"outside":  originOf(t, "archtest-rust", "tools/x"),
		"nowhere":  originOf(t, "archtest-rust", ""),
		"unsource": originOf(t, "", "backend/core"),
	})
	run := standing.New(standing.UnknownFindings(),
		standing.KnownViolations(nil).SubmittedBy([]evidence.Source{casefiletest.Source(t, "archtest-rust")}),
		standing.Unmeasured()).LookingAt(scopeOf(t, "//backend/..."))

	assert.Equal(t, []string{"outside", "ts"}, baseline.RatchetedBy(run).ViolationIDs())
	assert.Equal(t, []string{"outside", "ts"}, run.KeepingUnknownOf(baseline).ViolationIDs())
}

func TestARunThatDoesNotEvaluateArchitectureAnswersForNoViolation(t *testing.T) {
	baseline := violationsBaselineOf(t, map[string]standing.Origin{"v": originOf(t, "archtest", "a")})
	run := standing.New(casefiletest.KnownFindings(nil), standing.UnknownViolations(), standing.Unmeasured())

	assert.Equal(t, []string{"v"}, baseline.RatchetedBy(run).ViolationIDs())
	assert.Equal(t, []string{"v"}, run.KeepingUnknownOf(baseline).ViolationIDs())
}

func TestAViolationTheRunSeesAgainTakesItsOriginAndKeepsTheOnesItCouldNotSee(t *testing.T) {
	baseline := violationsBaselineOf(t, map[string]standing.Origin{"seen": originOf(t, "", ""), "ts": originOf(t, "archtest-ts", "frontend/app")})
	run := standing.New(standing.UnknownFindings(),
		standing.KnownViolations([]string{"seen"}).WithOrigins(map[string]standing.Origin{"seen": originOf(t, "archtest-rust", "backend/core")}).SubmittedBy([]evidence.Source{casefiletest.Source(t, "archtest-rust")}),
		standing.Unmeasured())

	result := run.KeepingUnknownOf(baseline)

	assert.Equal(t, []string{"seen", "ts"}, result.ViolationIDs())
	assert.Equal(t, map[string]standing.Origin{
		"seen": originOf(t, "archtest-rust", "backend/core"),
		"ts":   originOf(t, "archtest-ts", "frontend/app"),
	}, result.Violations().Origins())
}

func TestWhatASourceNoLongerSeesCountsAsResolvedOnlyForItsOwnSource(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"rust": originOf(t, "clippy", "a.rs"), "typed": originOf(t, "eslint", "a.ts")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"})

	answered := baseline.SpokenAboutBy(run)

	assert.Equal(t, []string{"rust"}, answered.Fingerprints())
}

func TestAnOriginWithoutItsPlaceKeepsItsSource(t *testing.T) {
	origin := standing.NewOrigin(casefiletest.Source(t, "eslint"), "apps/web/x.ts").WithoutPlace()

	source, knownSource := origin.Source()
	_, knownPlace := origin.Place()
	assert.True(t, knownSource)
	assert.Equal(t, "eslint", source.String())
	assert.False(t, knownPlace)
}

func TestAViolationWithoutAPlaceIsAnsweredOnlyByARunOverTheScopeTheBaselineKnows(t *testing.T) {
	archtest := []evidence.Source{casefiletest.Source(t, "archtest")}
	baselineOver := func(scope projectvo.Scope) standing.Standing {
		origins := map[string]standing.Origin{"detect_cycles": originOf(t, "archtest", "")}
		return standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"detect_cycles"}).WithOrigins(origins), casefiletest.Measured(t, 50).MeasuredOver(scope))
	}
	runOver := func(scope projectvo.Scope) standing.Standing {
		return standing.New(standing.UnknownFindings(), standing.KnownViolations(nil).SubmittedBy(archtest), standing.Unmeasured()).LookingAt(scope)
	}
	wide, narrow := scopeOf(t, "//internal/..."), scopeOf(t, "//internal/domain/order/...")

	assert.Equal(t, []string{"detect_cycles"}, baselineOver(wide).RatchetedBy(runOver(narrow)).ViolationIDs(), "a narrower run does not look at the whole, where a cycle is found")
	assert.Equal(t, []string{"detect_cycles"}, runOver(narrow).KeepingUnknownOf(baselineOver(wide)).ViolationIDs())
	assert.Empty(t, baselineOver(wide).RatchetedBy(runOver(wide)).ViolationIDs(), "the same scope looked at the whole and did not find it")
	assert.Empty(t, runOver(wide).KeepingUnknownOf(baselineOver(wide)).ViolationIDs())
	assert.Empty(t, baselineOver(projectvo.Scope{}).RatchetedBy(runOver(narrow)).ViolationIDs(), "a baseline that knows no scope is answered as before")
}
