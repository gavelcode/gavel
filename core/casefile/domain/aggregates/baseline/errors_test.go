package baseline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestErrorKinds(t *testing.T) {
	assert.Equal(t, failure.Validation, failure.Of(baseline.ErrInvalidBaseline))
	assert.Equal(t, failure.NotFound, failure.Of(baseline.ErrBaselineNotFound))
	assert.Equal(t, failure.Conflict, failure.Of(baseline.ErrConcurrentUpdate))
}
