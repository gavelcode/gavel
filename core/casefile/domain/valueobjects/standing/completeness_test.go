package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func seeing(findings []string, violations []string) standing.Standing {
	return standing.New(casefiletest.KnownFindings(findings), standing.KnownViolations(violations), standing.Unmeasured())
}

func TestTheZeroValueOfStandingIsComplete(t *testing.T) {
	assert.True(t, standing.Standing{}.IsComplete())
	assert.True(t, seeing([]string{"a"}, nil).IsComplete())
}

func TestOfAnIncompleteAnalysisIsNotComplete(t *testing.T) {
	assert.False(t, seeing([]string{"a"}, nil).OfAnIncompleteAnalysis().IsComplete())
}

func TestOfAnIncompleteAnalysisKeepsWhatWasSeen(t *testing.T) {
	seen := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.KnownViolations([]string{"v"}), measured(t, 60)).OfAnIncompleteAnalysis()

	assert.Equal(t, []string{"a"}, seen.Fingerprints())
	assert.Equal(t, []string{"v"}, seen.ViolationIDs())
	assert.True(t, seen.Coverage().IsMeasured())
}

func TestWithCoverageKeepsTheMarkOfAnIncompleteAnalysis(t *testing.T) {
	seen := seeing([]string{"a"}, nil).OfAnIncompleteAnalysis().WithCoverage(measured(t, 50))

	assert.False(t, seen.IsComplete())
}

func TestKeepingUnknownOfAnIncompleteAnalysisJoinsWhatItSawToWhatItDidNotSee(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"a", "b"}), standing.KnownViolations([]string{"v1", "v2"}), measured(t, 70))
	seen := standing.New(casefiletest.KnownFindings([]string{"a", "c"}), standing.KnownViolations([]string{"v1", "v3"}), measured(t, 80)).OfAnIncompleteAnalysis()

	kept := seen.KeepingUnknownOf(previous)

	assert.Equal(t, []string{"a", "b", "c"}, kept.Fingerprints())
	assert.Equal(t, []string{"v1", "v2", "v3"}, kept.ViolationIDs())
	percent, _ := kept.Coverage().Percent()
	assert.InDelta(t, 80, percent, 0.001)
}

func TestKeepingUnknownOfAnIncompleteAnalysisIsComplete(t *testing.T) {
	seen := seeing([]string{"a"}, []string{"v"}).OfAnIncompleteAnalysis()

	assert.True(t, seen.KeepingUnknownOf(seeing([]string{"b"}, []string{"w"})).IsComplete())
	assert.True(t, seen.KeepingUnknownOf(standing.Standing{}).IsComplete())
}

func TestKeepingUnknownOfAnIncompleteAnalysisKeepsAnEmptyListTheRunObservedJoinedToThePrevious(t *testing.T) {
	previous := seeing([]string{"a"}, []string{"v"})
	seen := seeing([]string{}, []string{}).OfAnIncompleteAnalysis()

	kept := seen.KeepingUnknownOf(previous)

	assert.Equal(t, []string{"a"}, kept.Fingerprints())
	assert.Equal(t, []string{"v"}, kept.ViolationIDs())
}

func TestKeepingUnknownOfAnIncompleteAnalysisKeepsWhatItSawWhenThePreviousKnewNothing(t *testing.T) {
	seen := seeing([]string{"a"}, []string{"v"}).OfAnIncompleteAnalysis()

	kept := seen.KeepingUnknownOf(standing.Standing{})

	assert.Equal(t, []string{"a"}, kept.Fingerprints())
	assert.Equal(t, []string{"v"}, kept.ViolationIDs())
	assert.True(t, kept.Findings().IsKnown())
	assert.True(t, kept.Violations().IsKnown())
}

func TestKeepingUnknownOfAnIncompleteAnalysisKeepsTheUnknownUnknownWhenNeitherSideKnewIt(t *testing.T) {
	seen := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured()).OfAnIncompleteAnalysis()

	kept := seen.KeepingUnknownOf(standing.Standing{})

	assert.False(t, kept.Findings().IsKnown())
	assert.False(t, kept.Violations().IsKnown())
}

func TestKeepingUnknownOfACompleteAnalysisStillReplacesWhatItObserved(t *testing.T) {
	previous := seeing([]string{"a", "b"}, []string{"v1", "v2"})
	seen := seeing([]string{"a"}, []string{"v1"})

	kept := seen.KeepingUnknownOf(previous)

	assert.Equal(t, []string{"a"}, kept.Fingerprints())
	assert.Equal(t, []string{"v1"}, kept.ViolationIDs())
}

func TestKeepingUnknownOfAnIncompleteAnalysisKeepsTheOldNameOfWhatItSaw(t *testing.T) {
	previous := seeing(nil, []string{"r:ui:infra"})
	seen := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x").OfAnIncompleteAnalysis()

	kept := seen.KeepingUnknownOf(previous)

	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui:infra"}, kept.ViolationIDs())
}

func TestRetainingOnlyOfAnIncompleteAnalysisRemovesNothing(t *testing.T) {
	previous := standing.New(casefiletest.KnownFindings([]string{"a", "b"}), standing.KnownViolations([]string{"v1", "v2"}), measured(t, 70))
	seen := seeing([]string{"a"}, []string{"v1"}).OfAnIncompleteAnalysis()

	kept := previous.RetainingOnly(seen)

	assert.Equal(t, previous, kept)
}

func TestRatchetedByACompleteAnalysisRenamesAndRemovesWhatItDidNotSee(t *testing.T) {
	previous := seeing([]string{"a", "b"}, []string{"r:ui:infra", "r:db:infra"})
	seen := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.KnownViolations([]string{"r:ui/a->infra/x"}).FormerlyKnownAs(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}), standing.Unmeasured())

	kept := previous.RatchetedBy(seen)

	assert.Equal(t, []string{"a"}, kept.Fingerprints())
	assert.Equal(t, []string{"r:ui/a->infra/x"}, kept.ViolationIDs())
}

func TestRatchetedByAnIncompleteAnalysisChangesNothing(t *testing.T) {
	previous := seeing([]string{"a", "b"}, []string{"r:ui:infra"})
	seen := standing.New(casefiletest.KnownFindings([]string{"a"}), standing.KnownViolations([]string{"r:ui/a->infra/x"}).FormerlyKnownAs(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}), standing.Unmeasured()).OfAnIncompleteAnalysis()

	assert.Equal(t, previous, previous.RatchetedBy(seen))
}
