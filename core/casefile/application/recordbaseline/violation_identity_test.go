package recordbaseline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestExecuteReplacesTheOldNameOfTheViolationsBetweenLayersWhenTheRunPasses(t *testing.T) {
	world := newWorld()
	world.seed(t, "main", standing.New(standing.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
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
	world.seed(t, "main", standing.New(standing.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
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
	world.seed(t, "main", standing.New(standing.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), standing.Unmeasured()))
	id := world.judged(t, run{findings: []string{"fp"}, violations: []string{}})

	_, err := world.record(t, id)

	require.NoError(t, err)
	assert.Empty(t, world.stored(t, "main").ViolationIDs())
}
