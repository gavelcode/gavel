package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func measured(t *testing.T, percent float64, files ...standing.FileCoverage) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, files)
	require.NoError(t, err)
	return coverage
}

func TestNewSortsAndDeduplicates(t *testing.T) {
	got := standing.New(
		casefiletest.KnownFindings([]string{"c", "a", "b", "a"}),
		standing.KnownViolations([]string{"z:x:y", "a:b:c", "z:x:y"}),
		standing.Unmeasured(),
	)

	assert.Equal(t, []string{"a", "b", "c"}, got.Fingerprints())
	assert.Equal(t, []string{"a:b:c", "z:x:y"}, got.ViolationIDs())
}

func TestNewDropsBlankIdentifiers(t *testing.T) {
	got := standing.New(casefiletest.KnownFindings([]string{"", "a", "  "}), standing.KnownViolations([]string{" ", "v"}), standing.Unmeasured())

	assert.Equal(t, []string{"a"}, got.Fingerprints())
	assert.Equal(t, []string{"v"}, got.ViolationIDs())
}

func TestNewWithoutIdentifiersHasNone(t *testing.T) {
	got := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())

	assert.Empty(t, got.Fingerprints())
	assert.Empty(t, got.ViolationIDs())
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		got  standing.Standing
		want bool
	}{
		{name: "nothing at all", got: standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()), want: true},
		{name: "known findings that were all blank", got: standing.New(casefiletest.KnownFindings([]string{" "}), standing.UnknownViolations(), standing.Unmeasured())},
		{name: "known violations that were all blank", got: standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{""}), standing.Unmeasured())},
		{name: "fingerprints", got: standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured())},
		{name: "violations", got: standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"v"}), standing.Unmeasured())},
		{name: "only coverage", got: standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured(t, 50))},
		{name: "zero value", got: standing.Standing{}, want: true},
		{name: "known violations without any entry", got: standing.New(standing.UnknownFindings(), known(), standing.Unmeasured())},
		{name: "unknown violations without any entry", got: standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()), want: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, testCase.got.IsEmpty())
		})
	}
}

func TestStandingDefensiveCopy(t *testing.T) {
	const mutated = "mutated"
	fingerprints := []string{"b", "a"}
	violations := []string{"y", "x"}
	got := standing.New(casefiletest.KnownFindings(fingerprints), standing.KnownViolations(violations), standing.Unmeasured())

	fingerprints[0] = mutated
	violations[0] = mutated
	assert.Equal(t, []string{"a", "b"}, got.Fingerprints())
	assert.Equal(t, []string{"x", "y"}, got.ViolationIDs())

	read := got.Fingerprints()
	read[0] = mutated
	read = got.ViolationIDs()
	read[0] = mutated
	assert.Equal(t, []string{"a", "b"}, got.Fingerprints())
	assert.Equal(t, []string{"x", "y"}, got.ViolationIDs())
}

func TestStandingExposesItsCoverage(t *testing.T) {
	got := standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), measured(t, 66.7, mustFile(t, "f.go", []int{1, 2}, []int{3})))

	percent, ok := got.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 66.7, percent, 0.001)
	require.Len(t, got.Coverage().Files(), 1)
}

func TestKeepingCoverageOfTakesPreviousWhenUnmeasured(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"old-v"}), measured(t, 75, mustFile(t, "f.go", []int{1}, nil)))
	current := standing.New(casefiletest.KnownFindings([]string{"new"}), standing.KnownViolations([]string{"new-v"}), standing.Unmeasured())

	got := current.KeepingCoverageOf(previous)

	assert.Equal(t, []string{"new"}, got.Fingerprints())
	assert.Equal(t, []string{"new-v"}, got.ViolationIDs())
	percent, ok := got.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 75, percent, 0.001)
	require.Len(t, got.Coverage().Files(), 1)
	assert.False(t, current.Coverage().IsMeasured(), "the receiver is not changed")
}

func TestKeepingCoverageOfKeepsOwnWhenMeasured(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured(t, 75))
	current := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured(t, 90))

	got := current.KeepingCoverageOf(previous)

	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
}

func TestKeepingCoverageOfStaysUnmeasuredWhenNeitherMeasured(t *testing.T) {
	got := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.UnknownViolations(), standing.Unmeasured()).KeepingCoverageOf(standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()))

	assert.False(t, got.Coverage().IsMeasured())
}

func TestKeepingViolationsOfTakesPreviousWhenNoneListed(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"old-v"}), measured(t, 75))
	current := standing.New(casefiletest.KnownFindings([]string{"new"}), standing.UnknownViolations(), measured(t, 90))

	got := current.KeepingViolationsOf(previous)

	assert.Equal(t, []string{"new"}, got.Fingerprints())
	assert.Equal(t, []string{"old-v"}, got.ViolationIDs())
	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
	assert.Empty(t, current.ViolationIDs(), "the receiver is not changed")
}

func TestKeepingViolationsOfKeepsOwnWhenListed(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"old-v"}), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"new-v"}), standing.Unmeasured())

	got := current.KeepingViolationsOf(previous)

	assert.Equal(t, []string{"new-v"}, got.ViolationIDs())
}

func TestKeepingViolationsOfStaysEmptyWhenNeitherListsAny(t *testing.T) {
	got := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.UnknownViolations(), standing.Unmeasured()).KeepingViolationsOf(standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()))

	assert.Empty(t, got.ViolationIDs())
}

func TestRetainingOnlyIntersectsFingerprints(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"fp1", "fp2", "fp3"}), standing.UnknownViolations(), standing.Unmeasured())

	got := previous.RetainingOnly(standing.New(casefiletest.KnownFindings([]string{"fp2", "fp3", "fp4"}), standing.UnknownViolations(), standing.Unmeasured()))

	assert.Equal(t, []string{"fp2", "fp3"}, got.Fingerprints())
}

func TestRetainingOnlyIntersectsViolations(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"a1", "a2", "a3"}), standing.Unmeasured())

	got := previous.RetainingOnly(standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"a2", "a4"}), standing.Unmeasured()))

	assert.Equal(t, []string{"a2"}, got.ViolationIDs())
}

func TestRetainingOnlyKeepsOwnCoverage(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), measured(t, 75, mustFile(t, "f.go", []int{1}, nil)))
	current := standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), measured(t, 99))

	got := previous.RetainingOnly(current)

	percent, ok := got.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 75, percent, 0.001)
	assert.Len(t, got.Coverage().Files(), 1)
}

func TestRetainingOnlyEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		previous standing.Standing
		current  standing.Standing
		wantFps  []string
		wantVios []string
	}{
		{name: "empty previous", previous: standing.New(standing.UnknownFindings(), known(), standing.Unmeasured()), current: standing.New(casefiletest.KnownFindings([]string{"fp1"}), known("a1"), standing.Unmeasured())},
		{name: "empty current", previous: standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.KnownViolations([]string{"a1"}), standing.Unmeasured()), current: standing.New(casefiletest.KnownFindings(nil), known(), standing.Unmeasured())},
		{name: "no overlap", previous: standing.New(casefiletest.KnownFindings([]string{"fp1", "fp2"}), standing.KnownViolations([]string{"a1"}), standing.Unmeasured()), current: standing.New(casefiletest.KnownFindings([]string{"fp3"}), standing.KnownViolations([]string{"a2"}), standing.Unmeasured())},
		{name: "full overlap", previous: standing.New(casefiletest.KnownFindings([]string{"fp1", "fp2"}), standing.KnownViolations([]string{"a1"}), standing.Unmeasured()), current: standing.New(casefiletest.KnownFindings([]string{"fp1", "fp2"}), standing.KnownViolations([]string{"a1"}), standing.Unmeasured()), wantFps: []string{"fp1", "fp2"}, wantVios: []string{"a1"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := testCase.previous.RetainingOnly(testCase.current)

			assert.Equal(t, testCase.wantFps, nilIfEmpty(got.Fingerprints()))
			assert.Equal(t, testCase.wantVios, nilIfEmpty(got.ViolationIDs()))
		})
	}
}

func nilIfEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return values
}

func known(ids ...string) standing.Violations { return standing.KnownViolations(ids) }

func TestStandingExposesItsViolations(t *testing.T) {
	assert.True(t, standing.New(standing.UnknownFindings(), known("v"), standing.Unmeasured()).Violations().IsKnown())
	assert.True(t, standing.New(standing.UnknownFindings(), known(), standing.Unmeasured()).Violations().IsKnown())
	assert.False(t, standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()).Violations().IsKnown())
	assert.False(t, standing.Standing{}.Violations().IsKnown())
}

func TestKeepingViolationsOfKeepsKnownEmptyOwn(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), known("old-v"), standing.Unmeasured())
	current := standing.New(casefiletest.KnownFindings([]string{"new"}), known(), standing.Unmeasured())

	got := current.KeepingViolationsOf(previous)

	assert.True(t, got.Violations().IsKnown())
	assert.Empty(t, got.ViolationIDs())
}

func TestKeepingViolationsOfStaysUnknownWhenNeitherKnowsThem(t *testing.T) {
	got := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()).
		KeepingViolationsOf(standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()))

	assert.False(t, got.Violations().IsKnown())
}

func TestKeepingViolationsOfTakesTheKnownEmptyOfThePrevious(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), known(), standing.Unmeasured())

	got := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()).KeepingViolationsOf(previous)

	assert.True(t, got.Violations().IsKnown())
}

func TestRetainingOnlyKeepsOwnViolationsUnknownWhenTheCurrentOnesAreKnown(t *testing.T) {
	own := standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured())

	got := own.RetainingOnly(standing.New(casefiletest.KnownFindings([]string{"fp"}), known("v1"), standing.Unmeasured()))

	assert.False(t, got.Violations().IsKnown())
	assert.Empty(t, got.ViolationIDs())
}

func TestRetainingOnlyKeepsOwnViolationsWhenTheCurrentOnesAreUnknown(t *testing.T) {
	own := standing.New(casefiletest.KnownFindings([]string{"fp"}), known("v1", "v2"), standing.Unmeasured())

	got := own.RetainingOnly(standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.UnknownViolations(), standing.Unmeasured()))

	assert.True(t, got.Violations().IsKnown())
	assert.Equal(t, []string{"v1", "v2"}, got.ViolationIDs())
}

func TestRetainingOnlyIntersectsKnownViolationsAndKeepsThemKnown(t *testing.T) {
	own := standing.New(standing.UnknownFindings(), known("v1", "v2"), standing.Unmeasured())

	got := own.RetainingOnly(standing.New(standing.UnknownFindings(), known("v3"), standing.Unmeasured()))

	assert.True(t, got.Violations().IsKnown())
	assert.Empty(t, got.ViolationIDs())
}

func TestRetainingOnlyStaysUnknownWhenNeitherKnowsThem(t *testing.T) {
	own := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())

	got := own.RetainingOnly(standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()))

	assert.False(t, got.Violations().IsKnown())
}

func TestKeepingFindingsOfTakesThePreviousWhenTheOwnAreUnknown(t *testing.T) {
	own := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), measured(t, 50))
	previous := standing.New(casefiletest.KnownFindings([]string{"a", "b"}), standing.UnknownViolations(), standing.Unmeasured())

	got := own.KeepingFindingsOf(previous)

	assert.True(t, got.Findings().IsKnown())
	assert.Equal(t, []string{"a", "b"}, got.Fingerprints())
	assert.True(t, got.Coverage().IsMeasured())
}

func TestKeepingFindingsOfKeepsTheOwnWhenKnownEvenIfEmpty(t *testing.T) {
	own := standing.New(casefiletest.KnownFindings(nil), standing.UnknownViolations(), standing.Unmeasured())
	previous := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.UnknownViolations(), standing.Unmeasured())

	got := own.KeepingFindingsOf(previous)

	assert.True(t, got.Findings().IsKnown())
	assert.Empty(t, got.Fingerprints())
}

func TestKeepingFindingsOfStaysUnknownWhenNeitherKnowsThem(t *testing.T) {
	got := standing.Standing{}.KeepingFindingsOf(standing.Standing{})

	assert.False(t, got.Findings().IsKnown())
}

func TestRetainingOnlyKeepsTheOwnFindingsWhenTheCurrentOnesAreUnknown(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"a", "b"}), standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())

	got := previous.RetainingOnly(current)

	assert.True(t, got.Findings().IsKnown())
	assert.Equal(t, []string{"a", "b"}, got.Fingerprints())
}

func TestRetainingOnlyKeepsUnknownFindingsUnknown(t *testing.T) {
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	current := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.UnknownViolations(), standing.Unmeasured())

	got := previous.RetainingOnly(current)

	assert.False(t, got.Findings().IsKnown())
}

func TestWithCoverageKeepsTheFindingsAndTheViolations(t *testing.T) {
	own := standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"v"}), standing.Unmeasured())

	got := own.WithCoverage(measured(t, 80))

	assert.False(t, got.Findings().IsKnown())
	assert.Equal(t, []string{"v"}, got.ViolationIDs())
	assert.True(t, got.Coverage().IsMeasured())
}

func TestKeepingUnknownOfTakesFromThePreviousOnlyWhatTheRunDidNotObserve(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"a:b:c"}), measured(t, 80))
	observedFindingsOnly := standing.New(casefiletest.KnownFindings([]string{"new"}), standing.UnknownViolations(), standing.Unmeasured())

	got := observedFindingsOnly.KeepingUnknownOf(previous)

	assert.Equal(t, []string{"new"}, got.Fingerprints())
	assert.Equal(t, []string{"a:b:c"}, got.ViolationIDs())
	percent, isMeasured := got.Coverage().Percent()
	assert.True(t, isMeasured)
	assert.InDelta(t, 80.0, percent, 0.001)
}

func TestKeepingUnknownOfKeepsAnEmptyListTheRunObserved(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"a:b:c"}), standing.Unmeasured())
	observed := standing.New(casefiletest.KnownFindings([]string{}), standing.KnownViolations([]string{}), standing.Unmeasured())

	got := observed.KeepingUnknownOf(previous)

	assert.True(t, got.Findings().IsKnown())
	assert.Empty(t, got.Fingerprints())
	assert.True(t, got.Violations().IsKnown())
	assert.Empty(t, got.ViolationIDs())
}
