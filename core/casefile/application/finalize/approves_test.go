package finalize_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestApprovesOnlyWhatTheVerdictCallsPass(t *testing.T) {
	assert.True(t, finalize.Approves("pass"))
	for _, outcome := range []string{"fail", "warning", "PASS", "", "unknown"} {
		assert.False(t, finalize.Approves(outcome), outcome)
	}
}
