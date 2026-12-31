package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func architectureRun(t *testing.T, seen ...string) standing.Standing {
	t.Helper()
	return standing.New(standing.UnknownFindings(),
		standing.KnownViolations(seen).SubmittedBy([]evidence.Source{casefiletest.Source(t, "archtest")}),
		standing.Unmeasured())
}

func TestAFindingOfAPlaceTheRunDidNotLookAtIsNotResolvedByThatRun(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"left":  originOf(t, "clippy", "src/left.rs"),
		"fixed": originOf(t, "clippy", "src/fixed.rs"),
	})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}).NotLookingAt([]standing.Origin{originOf(t, "clippy", "src/left.rs")})

	assert.Equal(t, []string{"left"}, baseline.RatchetedBy(run).Fingerprints())
	assert.Equal(t, []string{"left"}, run.KeepingUnknownOf(baseline).Fingerprints())
	assert.Equal(t, []string{"fixed"}, baseline.SpokenAboutBy(run).Fingerprints())
}

func TestAPlaceNobodyLookedAtIsOnlyThatPlaceOfThatSource(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"other place":  originOf(t, "clippy", "src/other.rs"),
		"other source": originOf(t, "eslint", "src/left.rs"),
	})
	run := lookedAt(t, standing.Standing{}, []string{"clippy", "eslint"}).NotLookingAt([]standing.Origin{originOf(t, "clippy", "src/left.rs")})

	assert.Empty(t, baseline.RatchetedBy(run).Fingerprints())
	assert.Empty(t, run.KeepingUnknownOf(baseline).Fingerprints())
}

func TestAFindingTheRunSeesAgainIsSeenEvenInAPlaceItSaysItDidNotLookAt(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"a": originOf(t, "clippy", "src/left.rs")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}, "a").NotLookingAt([]standing.Origin{originOf(t, "clippy", "src/left.rs")})

	assert.Equal(t, []string{"a"}, baseline.RatchetedBy(run).Fingerprints())
	assert.Equal(t, []string{"a"}, baseline.SpokenAboutBy(run).Fingerprints())
}

func TestAViolationInAPackageTheRunDidNotLookAtIsNotResolvedByThatRun(t *testing.T) {
	baseline := violationsBaselineOf(t, map[string]standing.Origin{
		"left":  originOf(t, "archtest", "arch/left"),
		"fixed": originOf(t, "archtest", "arch/fixed"),
	})
	run := architectureRun(t).NotLookingAt([]standing.Origin{originOf(t, "archtest", "arch/left")})

	assert.Equal(t, []string{"left"}, baseline.RatchetedBy(run).ViolationIDs())
	assert.Equal(t, []string{"left"}, run.KeepingUnknownOf(baseline).ViolationIDs())
	assert.Equal(t, []string{"fixed"}, baseline.SpokenAboutBy(run).ViolationIDs())
}

func TestWhatARunDidNotLookAtSurvivesTheCoverageThatIsOfferedWithIt(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"left": originOf(t, "clippy", "src/left.rs")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}).NotLookingAt([]standing.Origin{originOf(t, "clippy", "src/left.rs")})

	offered := run.WithCoverage(casefiletest.Measured(t, 80))

	assert.Equal(t, []string{"left"}, offered.KeepingUnknownOf(baseline).Fingerprints())
}

func TestWhatARunDidNotLookAtIsAStatementAboutTheRunAndNotPartOfTheBaselineItMakes(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"left": originOf(t, "clippy", "src/left.rs")})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}).NotLookingAt([]standing.Origin{originOf(t, "clippy", "src/left.rs")})

	next := run.KeepingUnknownOf(baseline)
	laterRun := lookedAt(t, standing.Standing{}, []string{"clippy"})

	assert.Empty(t, next.RatchetedBy(laterRun).Fingerprints())
}

func TestARunWouldResolveWhatItDoesNotSeeAgainOfWhatItSubmittedWithinItsScope(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"seen again":   originOf(t, "clippy", "src/seen.rs"),
		"gone":         originOf(t, "clippy", "src/gone.rs"),
		"same place":   originOf(t, "clippy", "src/gone.rs"),
		"not looked":   originOf(t, "eslint", "web/app.ts"),
		"outside":      originOf(t, "clippy", "frontend/a.rs"),
		"no place":     originOf(t, "clippy", ""),
		"no source":    originOf(t, "", "src/old.rs"),
		"other source": originOf(t, "pmd", "src/A.java"),
	})
	run := lookedAt(t, standing.Standing{}, []string{"clippy"}, "seen again").LookingAt(scopeOf(t, "//src/..."))

	asked, violations := run.WhatItWouldResolveOf(baseline)

	assert.Equal(t, []standing.Origin{originOf(t, "clippy", "src/gone.rs")}, asked)
	assert.Empty(t, violations)
}

func TestARunWouldResolveTheViolationsOfThePackagesItDoesNotSeeAgain(t *testing.T) {
	baseline := violationsBaselineOf(t, map[string]standing.Origin{
		"seen":    originOf(t, "archtest", "arch/seen"),
		"gone":    originOf(t, "archtest", "arch/gone"),
		"no dir":  originOf(t, "archtest", ""),
		"another": originOf(t, "archtest-ts", "arch/ts"),
	})

	findings, asked := architectureRun(t, "seen").WhatItWouldResolveOf(baseline)

	assert.Empty(t, findings)
	assert.Equal(t, []standing.Origin{originOf(t, "archtest", "arch/gone")}, asked)
}

func TestARunThatCannotResolveAnythingHasNothingToAskAbout(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{"gone": originOf(t, "clippy", "src/gone.rs")})

	assertAsksNothing(t, lookedAt(t, standing.Standing{}, []string{"clippy"}).OfAnIncompleteAnalysis(), baseline)
	assertAsksNothing(t, lookedAt(t, standing.Standing{}, []string{"eslint"}), baseline)
	assertAsksNothing(t, standing.Standing{}, baseline)
	assertAsksNothing(t, lookedAt(t, standing.Standing{}, []string{"clippy"}), standing.Standing{})
}

func TestWhatARunWouldResolveIsListedOnceInOrder(t *testing.T) {
	baseline := baselineOf(t, map[string]standing.Origin{
		"b1": originOf(t, "clippy", "src/b.rs"),
		"b2": originOf(t, "clippy", "src/b.rs"),
		"a":  originOf(t, "clippy", "src/a.rs"),
	})

	asked, _ := lookedAt(t, standing.Standing{}, []string{"clippy"}).WhatItWouldResolveOf(baseline)

	assert.Equal(t, []standing.Origin{originOf(t, "clippy", "src/a.rs"), originOf(t, "clippy", "src/b.rs")}, asked)
}

func assertAsksNothing(t *testing.T, run, reference standing.Standing) {
	t.Helper()
	findings, violations := run.WhatItWouldResolveOf(reference)
	assert.Empty(t, findings)
	assert.Empty(t, violations)
}
