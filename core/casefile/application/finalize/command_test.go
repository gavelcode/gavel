package finalize_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

func TestNewCommandRejectsEmptyCaseFileID(t *testing.T) {
	_, err := finalize.NewCommand(testTenant.String(), "", finalize.Reported{Tests: "not_run"})
	assert.ErrorIs(t, err, finalize.ErrInvalidCommand)
}

func TestReportedCoverageIsUnmeasuredWithAnyGap(t *testing.T) {
	assert.False(t, finalize.Reported{Tests: "passed"}.CoverageUnmeasured())
	for _, gap := range []string{"tests_failed", "no_tests", "no_data"} {
		assert.True(t, finalize.Reported{Tests: "not_run", CoverageGap: gap}.CoverageUnmeasured(), gap)
	}
}
