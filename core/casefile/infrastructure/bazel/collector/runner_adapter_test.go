package collector_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
)

func TestNewBazelRunner_WithoutALoggerIsAProgrammingError(t *testing.T) {
	assert.Panics(t, func() { collector.NewBazelRunner(nil) })
}
