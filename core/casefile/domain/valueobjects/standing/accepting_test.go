package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func acceptingScene(t *testing.T) (previous, seen standing.Standing) {
	t.Helper()
	previous = standing.New(casefiletest.KnownFindings([]string{"old", "fixed"}), standing.KnownViolations([]string{"v-old", "v-fixed"}), measured(t, 70))
	seen = standing.New(casefiletest.KnownFindings([]string{"old", "new"}), standing.KnownViolations([]string{"v-old", "v-new"}), measured(t, 90))
	return previous, seen
}

func TestAcceptingOnlyWhatARuleLookedAtTakesInTheNewAndTakesOutTheFixed(t *testing.T) {
	previous, seen := acceptingScene(t)

	got := seen.AcceptingOnly(previous, true, true)

	assert.Equal(t, []string{"new", "old"}, got.Fingerprints())
	assert.Equal(t, []string{"v-new", "v-old"}, got.ViolationIDs())
	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001)
}

func TestAcceptingOnlyFindingsLeavesTheNewViolationOutAndTakesTheFixedOneOut(t *testing.T) {
	previous, seen := acceptingScene(t)

	got := seen.AcceptingOnly(previous, true, false)

	assert.Equal(t, []string{"new", "old"}, got.Fingerprints())
	assert.Equal(t, []string{"v-old"}, got.ViolationIDs())
}

func TestAcceptingOnlyViolationsLeavesTheNewFindingOutAndTakesTheFixedOneOut(t *testing.T) {
	previous, seen := acceptingScene(t)

	got := seen.AcceptingOnly(previous, false, true)

	assert.Equal(t, []string{"old"}, got.Fingerprints())
	assert.Equal(t, []string{"v-new", "v-old"}, got.ViolationIDs())
}

func TestAcceptingNothingOnlyTakesOutWhatWasFixedAndKeepsTheCoverageItAccepts(t *testing.T) {
	previous, seen := acceptingScene(t)

	got := seen.AcceptingOnly(previous, false, false)

	assert.Equal(t, []string{"old"}, got.Fingerprints())
	assert.Equal(t, []string{"v-old"}, got.ViolationIDs())
	percent, _ := got.Coverage().Percent()
	assert.InDelta(t, 90, percent, 0.001, "the coverage is recorded as in any run that passes")
}

func TestAcceptingOnlyIsCompleteAndForgetsTheScope(t *testing.T) {
	previous, seen := acceptingScene(t)

	got := seen.OfAnIncompleteAnalysis().AcceptingOnly(previous, false, true)

	assert.True(t, got.IsComplete())
	assert.Equal(t, []string{"fixed", "old"}, got.Fingerprints(), "an incomplete analysis takes nothing out")
}
