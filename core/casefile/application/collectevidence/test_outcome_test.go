package collectevidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

func TestTestOutcomeWorstOrdersFailedIncompletePassedNotRun(t *testing.T) {
	ordered := []collectevidence.TestOutcome{
		collectevidence.TestsFailed,
		collectevidence.TestsIncomplete,
		collectevidence.TestsPassed,
		collectevidence.TestsNotRun,
	}
	for i, worse := range ordered {
		for _, better := range ordered[i:] {
			assert.Equal(t, worse, worse.Worst(better), "%q against %q", worse, better)
			assert.Equal(t, worse, better.Worst(worse), "%q against %q", better, worse)
		}
	}
}
