package collector_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

type noCalls struct{}

func (*noCalls) Run(context.Context, string, string, ...string) ([]byte, []byte, error) {
	return nil, nil, nil
}

func TestNewBazelRunner_WithoutABazelIsAProgrammingError(t *testing.T) {
	assert.Panics(t, func() { collector.NewBazelRunner(nil, slog.New(slog.DiscardHandler)) })
}

func TestNewBazelRunner_WithoutALoggerIsAProgrammingError(t *testing.T) {
	assert.Panics(t, func() { collector.NewBazelRunner(runner.NewBazel(&noCalls{}), nil) })
}
