package recordbaseline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestExecuteReplacesTheOldNameOfTheViolationsBetweenLayersWhenTheRunPasses(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp"}, between: []architecture.Violation{
		betweenLayers(t, "r", "ui/a", "infra/x", "ui", "infra"),
		betweenLayers(t, "r", "ui/b", "infra/y", "ui", "infra"),
	}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, world.stored(t, "main").ViolationIDs())
}

func TestExecuteReplacesTheOldNameOfTheViolationsBetweenLayersWhenTheRunFailsForAnotherReason(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp"}, outcome: fails, between: []architecture.Violation{
		betweenLayers(t, "r", "ui/a", "infra/x", "ui", "infra"),
		betweenLayers(t, "r", "ui/b", "infra/y", "ui", "infra"),
	}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, world.stored(t, "main").ViolationIDs())
}

func TestExecuteForgetsTheOldNameWhenNoViolationBetweenTheLayersRemains(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp"}, violations: []string{}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Empty(t, world.stored(t, "main").ViolationIDs())
}

func TestExecuteADegradedRunThatPassesKeepsWhatItDidNotSee(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2"}), standing.KnownViolations([]string{"a:s:t", "b:s:t"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp-1", "fp-3"}, violations: []string{"a:s:t"}, degraded: true})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1", "fp-2", "fp-3"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"a:s:t", "b:s:t"}, world.stored(t, "main").ViolationIDs())
}

func TestExecuteADegradedRunThatFailsRemovesNothing(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2"}), standing.KnownViolations([]string{"a:s:t", "b:s:t"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp-1"}, violations: []string{"a:s:t"}, degraded: true, outcome: fails})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1", "fp-2"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"a:s:t", "b:s:t"}, world.stored(t, "main").ViolationIDs())
}

func TestExecuteACompleteRunStillRemovesWhatItDidNotSee(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1", "fp-2"}), standing.KnownViolations([]string{"a:s:t", "b:s:t"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp-1"}, violations: []string{"a:s:t"}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-1"}, world.stored(t, "main").Fingerprints())
	assert.Equal(t, []string{"a:s:t"}, world.stored(t, "main").ViolationIDs())
}

func TestExecuteADegradedRunThatSawOneOfTwoViolationsOfAFormerNameLeavesNothingNewForTheNextCompleteRun(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
	degradedRun := world.judged(t, run{findings: []string{"fp"}, degraded: true, between: []architecture.Violation{
		betweenLayers(t, "r", "ui/a", "infra/x", "ui", "infra"),
	}})
	_, err := world.record(t, degradedRun)
	require.NoError(t, err)
	completeRun := world.judged(t, run{startedAt: epoch.Add(time.Hour), findings: []string{"fp"}, between: []architecture.Violation{
		betweenLayers(t, "r", "ui/a", "infra/x", "ui", "infra"),
		betweenLayers(t, "r", "ui/b", "infra/y", "ui", "infra"),
	}})

	_, err = world.record(t, completeRun)

	require.NoError(t, err)
	assert.Equal(t, []string{"r:ui/a->infra/x", "r:ui/b->infra/y"}, world.stored(t, "main").ViolationIDs())
}
