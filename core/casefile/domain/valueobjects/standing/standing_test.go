package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
		[]string{"c", "a", "b", "a"},
		[]string{"z:x:y", "a:b:c", "z:x:y"},
		standing.Unmeasured(),
	)

	assert.Equal(t, []string{"a", "b", "c"}, got.Fingerprints())
	assert.Equal(t, []string{"a:b:c", "z:x:y"}, got.ViolationIDs())
}

func TestNewDropsBlankIdentifiers(t *testing.T) {
	got := standing.New([]string{"", "a", "  "}, []string{" ", "v"}, standing.Unmeasured())

	assert.Equal(t, []string{"a"}, got.Fingerprints())
	assert.Equal(t, []string{"v"}, got.ViolationIDs())
}

func TestNewWithoutIdentifiersHasNone(t *testing.T) {
	got := standing.New(nil, nil, standing.Unmeasured())

	assert.Empty(t, got.Fingerprints())
	assert.Empty(t, got.ViolationIDs())
}

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		got  standing.Standing
		want bool
	}{
		{name: "nothing at all", got: standing.New(nil, nil, standing.Unmeasured()), want: true},
		{name: "only blank identifiers", got: standing.New([]string{" "}, []string{""}, standing.Unmeasured()), want: true},
		{name: "fingerprints", got: standing.New([]string{"fp"}, nil, standing.Unmeasured())},
		{name: "violations", got: standing.New(nil, []string{"v"}, standing.Unmeasured())},
		{name: "only coverage", got: standing.New(nil, nil, measured(t, 50))},
		{name: "zero value", got: standing.Standing{}, want: true},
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
	got := standing.New(fingerprints, violations, standing.Unmeasured())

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
	got := standing.New([]string{"fp"}, nil, measured(t, 66.7, mustFile(t, "f.go", []int{1, 2}, []int{3})))

	percent, ok := got.Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 66.7, percent, 0.001)
	require.Len(t, got.Coverage().Files(), 1)
}

func TestKeepingCoverageOfTakesPreviousWhenUnmeasured(t *testing.T) {
	previous := standing.New([]string{"old"}, []string{"old-v"}, measured(t, 75, mustFile(t, "f.go", []int{1}, nil)))
	current := standing.New([]string{"new"}, []string{"new-v"}, standing.Unmeasured())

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
	previous := standing.New(nil, nil, measured(t, 75))
	current := standing.New(nil, nil, measured(t, 90))

	got := current.KeepingCoverageOf(previous)

	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
}

func TestKeepingCoverageOfStaysUnmeasuredWhenNeitherMeasured(t *testing.T) {
	got := standing.New([]string{"a"}, nil, standing.Unmeasured()).KeepingCoverageOf(standing.New(nil, nil, standing.Unmeasured()))

	assert.False(t, got.Coverage().IsMeasured())
}

func TestKeepingViolationsOfTakesPreviousWhenNoneListed(t *testing.T) {
	previous := standing.New([]string{"old"}, []string{"old-v"}, measured(t, 75))
	current := standing.New([]string{"new"}, nil, measured(t, 90))

	got := current.KeepingViolationsOf(previous)

	assert.Equal(t, []string{"new"}, got.Fingerprints())
	assert.Equal(t, []string{"old-v"}, got.ViolationIDs())
	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
	assert.Empty(t, current.ViolationIDs(), "the receiver is not changed")
}

func TestKeepingViolationsOfKeepsOwnWhenListed(t *testing.T) {
	previous := standing.New(nil, []string{"old-v"}, standing.Unmeasured())
	current := standing.New(nil, []string{"new-v"}, standing.Unmeasured())

	got := current.KeepingViolationsOf(previous)

	assert.Equal(t, []string{"new-v"}, got.ViolationIDs())
}

func TestKeepingViolationsOfStaysEmptyWhenNeitherListsAny(t *testing.T) {
	got := standing.New([]string{"a"}, nil, standing.Unmeasured()).KeepingViolationsOf(standing.New(nil, nil, standing.Unmeasured()))

	assert.Empty(t, got.ViolationIDs())
}

func TestRetainingOnlyIntersectsFingerprints(t *testing.T) {
	previous := standing.New([]string{"fp1", "fp2", "fp3"}, nil, standing.Unmeasured())

	got := previous.RetainingOnly(standing.New([]string{"fp2", "fp3", "fp4"}, nil, standing.Unmeasured()))

	assert.Equal(t, []string{"fp2", "fp3"}, got.Fingerprints())
}

func TestRetainingOnlyIntersectsViolations(t *testing.T) {
	previous := standing.New(nil, []string{"a1", "a2", "a3"}, standing.Unmeasured())

	got := previous.RetainingOnly(standing.New(nil, []string{"a2", "a4"}, standing.Unmeasured()))

	assert.Equal(t, []string{"a2"}, got.ViolationIDs())
}

func TestRetainingOnlyKeepsOwnCoverage(t *testing.T) {
	previous := standing.New([]string{"fp1"}, nil, measured(t, 75, mustFile(t, "f.go", []int{1}, nil)))
	current := standing.New([]string{"fp1"}, nil, measured(t, 99))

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
		{name: "empty previous", previous: standing.New(nil, nil, standing.Unmeasured()), current: standing.New([]string{"fp1"}, []string{"a1"}, standing.Unmeasured())},
		{name: "empty current", previous: standing.New([]string{"fp1"}, []string{"a1"}, standing.Unmeasured()), current: standing.New(nil, nil, standing.Unmeasured())},
		{name: "no overlap", previous: standing.New([]string{"fp1", "fp2"}, []string{"a1"}, standing.Unmeasured()), current: standing.New([]string{"fp3"}, []string{"a2"}, standing.Unmeasured())},
		{name: "full overlap", previous: standing.New([]string{"fp1", "fp2"}, []string{"a1"}, standing.Unmeasured()), current: standing.New([]string{"fp1", "fp2"}, []string{"a1"}, standing.Unmeasured()), wantFps: []string{"fp1", "fp2"}, wantVios: []string{"a1"}},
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
