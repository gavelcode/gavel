package circumstances_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestNewSaysNothingAboutTheRun(t *testing.T) {
	circumstance := circumstances.New()

	_, hasStanding := circumstance.Standing()
	_, hasTests := circumstance.Tests()
	_, hasCoverageGap := circumstance.CoverageGap()
	_, hasNewCodeGap := circumstance.NewCodeGap()

	assert.False(t, hasStanding)
	assert.False(t, hasTests)
	assert.False(t, hasCoverageGap)
	assert.False(t, hasNewCodeGap)
}

func TestComparedWithKeepsTheStandingAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()
	reference := standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured())

	compared := original.ComparedWith(reference)

	got, ok := compared.Standing()
	assert.True(t, ok)
	assert.Equal(t, []string{"fp"}, got.Fingerprints())
	_, originalHas := original.Standing()
	assert.False(t, originalHas)
}

func TestAnEmptyStandingIsStillAStandingToCompareWith(t *testing.T) {
	compared := circumstances.New().ComparedWith(standing.Standing{})

	_, ok := compared.Standing()

	assert.True(t, ok)
}

func TestWithTestsKeepsTheResultAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()

	failed := original.WithTests(casefilevo.TestsFailed)

	result, ok := failed.Tests()
	assert.True(t, ok)
	assert.Equal(t, casefilevo.TestsFailed, result)
	_, originalHas := original.Tests()
	assert.False(t, originalHas)
}

func TestWithoutCoverageKeepsTheReasonAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()

	gap := original.WithoutCoverage(casefilevo.CoverageNoData)

	reason, ok := gap.CoverageGap()
	assert.True(t, ok)
	assert.Equal(t, casefilevo.CoverageNoData, reason)
	_, originalHas := original.CoverageGap()
	assert.False(t, originalHas)
}

func TestWithoutNewCodeCoverageKeepsTheReasonAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()

	gap := original.WithoutNewCodeCoverage(casefilevo.CoverageNewCodeUndetermined)

	reason, ok := gap.NewCodeGap()
	assert.True(t, ok)
	assert.Equal(t, casefilevo.CoverageNewCodeUndetermined, reason)
	_, originalHas := original.NewCodeGap()
	assert.False(t, originalHas)
}

func TestEveryMethodKeepsWhatTheOthersSet(t *testing.T) {
	circumstance := circumstances.New().
		ComparedWith(standing.Standing{}).
		WithTests(casefilevo.TestsPassed).
		WithoutCoverage(casefilevo.CoverageNoTests).
		WithoutNewCodeCoverage(casefilevo.CoverageNewCodeUndetermined)

	_, hasStanding := circumstance.Standing()
	tests, hasTests := circumstance.Tests()
	coverage, hasCoverageGap := circumstance.CoverageGap()
	newCode, hasNewCodeGap := circumstance.NewCodeGap()

	assert.True(t, hasStanding)
	assert.True(t, hasTests)
	assert.Equal(t, casefilevo.TestsPassed, tests)
	assert.True(t, hasCoverageGap)
	assert.Equal(t, casefilevo.CoverageNoTests, coverage)
	assert.True(t, hasNewCodeGap)
	assert.Equal(t, casefilevo.CoverageNewCodeUndetermined, newCode)
}

func TestAWholeProjectRunIsTheDefault(t *testing.T) {
	assert.False(t, circumstances.New().PartOfTheProject())
}

func TestOverPartOfTheProjectSaysSoAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()

	partial := original.OverPartOfTheProject()

	assert.True(t, partial.PartOfTheProject())
	assert.False(t, original.PartOfTheProject())
}

func TestComparedWithKeepsThatTheRunWasOverPartOfTheProject(t *testing.T) {
	partial := circumstances.New().OverPartOfTheProject().ComparedWith(standing.Standing{})

	assert.True(t, partial.PartOfTheProject())
}

func TestACircumstanceExcusesNoRuleByDefault(t *testing.T) {
	for _, subtype := range []evidence.Subtype{evidence.SubtypeCoverage, evidence.SubtypeNewCodeCoverage, evidence.SubtypeArchitecture, evidence.SubtypeCodeQuality, evidence.SubtypeLicense} {
		assert.False(t, circumstances.New().Excuses(subtype), subtype.String())
	}
}

func TestARunWithoutTestsExcusesOnlyTheRulesThatNeedTheTests(t *testing.T) {
	withoutTests := circumstances.New().WithoutTests()

	assert.True(t, withoutTests.Excuses(evidence.SubtypeCoverage))
	assert.True(t, withoutTests.Excuses(evidence.SubtypeNewCodeCoverage))
	assert.False(t, withoutTests.Excuses(evidence.SubtypeArchitecture))
	assert.False(t, withoutTests.Excuses(evidence.SubtypeCodeQuality))
	assert.False(t, withoutTests.Excuses(evidence.SubtypeLicense))
}

func TestARunOverPartOfTheProjectExcusesEveryRule(t *testing.T) {
	partial := circumstances.New().OverPartOfTheProject()

	for _, subtype := range []evidence.Subtype{evidence.SubtypeCoverage, evidence.SubtypeNewCodeCoverage, evidence.SubtypeArchitecture, evidence.SubtypeCodeQuality, evidence.SubtypeLicense} {
		assert.True(t, partial.Excuses(subtype), subtype.String())
	}
}

func TestTheCoverageOfARunMayBecomeTheBaselineByDefault(t *testing.T) {
	assert.True(t, circumstances.New().CoverageMayBecomeTheBaseline())
	assert.True(t, circumstances.New().WithTests(casefilevo.TestsPassed).CoverageMayBecomeTheBaseline())
	assert.True(t, circumstances.New().WithoutNewCodeCoverage(casefilevo.CoverageNewCodeUndetermined).CoverageMayBecomeTheBaseline())
}

func TestTheCoverageOfARunMayNotBecomeTheBaselineWhenItHasAGapFailedOrIncompleteTestsOrNoTestsAtAll(t *testing.T) {
	for name, circumstance := range map[string]circumstances.Circumstances{
		"a gap":            circumstances.New().WithoutCoverage(casefilevo.CoverageNoData),
		"failed tests":     circumstances.New().WithTests(casefilevo.TestsFailed),
		"incomplete tests": circumstances.New().WithTests(casefilevo.TestsIncomplete),
		"without tests":    circumstances.New().WithoutTests(),
	} {
		t.Run(name, func(t *testing.T) {
			assert.False(t, circumstance.CoverageMayBecomeTheBaseline())
		})
	}
}

func TestWhatWasSeenMayBecomeTheBaselineUnlessTheRunWasOverPartOfTheProject(t *testing.T) {
	assert.True(t, circumstances.New().WhatWasSeenMayBecomeTheBaseline())
	assert.True(t, circumstances.New().WithTests(casefilevo.TestsFailed).WhatWasSeenMayBecomeTheBaseline())
	assert.False(t, circumstances.New().OverPartOfTheProject().WhatWasSeenMayBecomeTheBaseline())
}

func TestCircumstancesSayThatTheTestsWereLeftOutOnlyWhenTheRunSaidIt(t *testing.T) {
	assert.False(t, circumstances.New().TestsWereLeftOut())
	assert.False(t, circumstances.New().OverPartOfTheProject().TestsWereLeftOut())
	assert.True(t, circumstances.New().WithoutTests().TestsWereLeftOut())
}

func TestNotLookingAtKeepsThePlacesAndLeavesTheOriginalAlone(t *testing.T) {
	original := circumstances.New()
	place := standing.NewOrigin(casefiletest.Source(t, "clippy"), "src/lib.rs")

	left := original.NotLookingAt([]standing.Origin{place})

	assert.Equal(t, []standing.Origin{place}, left.NotLookedAt())
	assert.Empty(t, original.NotLookedAt())
}

func TestWhatWasNotLookedAtCannotBeChangedFromOutside(t *testing.T) {
	place := standing.NewOrigin(casefiletest.Source(t, "clippy"), "src/lib.rs")
	given := []standing.Origin{place}
	left := circumstances.New().NotLookingAt(given)

	given[0] = standing.NewOrigin(casefiletest.Source(t, "eslint"), "x.ts")
	left.NotLookedAt()[0] = standing.NewOrigin(casefiletest.Source(t, "eslint"), "y.ts")

	assert.Equal(t, []standing.Origin{place}, left.NotLookedAt())
}
