package verdict_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func TestFailedForWhatIsNewInARunThatCountsWhatIsNew(t *testing.T) {
	assert.True(t, verdict.FailedForWhatIsNewIn(false, true))
	assert.False(t, verdict.FailedForWhatIsNewIn(false, false))
}

func TestNothingFailedForWhatIsNewInAnAbsoluteRun(t *testing.T) {
	assert.False(t, verdict.FailedForWhatIsNewIn(true, true))
	assert.False(t, verdict.FailedForWhatIsNewIn(true, false))
}
