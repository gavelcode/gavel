package collector_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/collector"
)

func TestVitestCollectorEmptyTargets(t *testing.T) {
	c := collector.NewVitestCoverageCollector(slog.Default())

	res, err := c.CollectCoverage(context.Background(), t.TempDir(), nil, nil, nil, collectevidence.CoverageOptions{})

	require.NoError(t, err)
	assert.Nil(t, res.Data)
}
