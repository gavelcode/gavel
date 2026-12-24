package casefile_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
)

func TestACaseFileIsAbandonedADayAfterItWasOpened(t *testing.T) {
	opened, err := casefileagg.NewCaseFile(testTenant, mustProjectID(t), mustCommitSHA(t, "abc123"), mustBranch(t, "main"), testTime, testTime)
	require.NoError(t, err)
	now := testTime.Add(100 * time.Hour)

	assert.Equal(t, now.Add(-24*time.Hour), opened.AbandonmentCutoff(now))
}
