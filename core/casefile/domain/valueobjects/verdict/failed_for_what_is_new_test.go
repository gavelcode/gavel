package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestFailedForWhatIsNewInARunThatCountsWhatIsNew(t *testing.T) {
	assert.True(t, verdict.RunOf(false).FailedForWhatIsNew(true))
	assert.False(t, verdict.RunOf(false).FailedForWhatIsNew(false))
}

func TestNothingFailedForWhatIsNewInAnAbsoluteRun(t *testing.T) {
	assert.False(t, verdict.RunOf(true).FailedForWhatIsNew(true))
	assert.False(t, verdict.RunOf(true).FailedForWhatIsNew(false))
}
