package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func mustBridge(t *testing.T, name string) valueobjects.Bridge {
	t.Helper()
	bridge, err := valueobjects.NewBridge(name, "//tools/lint:"+name+".bzl%"+name, "."+name+".sarif", nil)
	require.NoError(t, err)
	return bridge
}

func TestProjectUpdateBridges(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "payments"), projecttest.Name(t, "payments"), projecttest.TargetPattern(t, "//payments/..."))
	require.NoError(t, err)
	project.ClearEvents()

	require.NoError(t, project.UpdateBridges([]valueobjects.Bridge{mustBridge(t, "shellcheck")}, testTime))

	require.Len(t, project.Bridges(), 1)
	assert.Equal(t, "shellcheck", project.Bridges()[0].Name())
	require.Len(t, project.Events(), 1)
	assert.Equal(t, aggregates.EventNameBridgesUpdated, project.Events()[0].EventName())
}

func TestProjectUpdateBridgesRejectsDuplicateNames(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "payments"), projecttest.Name(t, "payments"), projecttest.TargetPattern(t, "//payments/..."))
	require.NoError(t, err)

	err = project.UpdateBridges([]valueobjects.Bridge{mustBridge(t, "shellcheck"), mustBridge(t, "shellcheck")}, testTime)

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidBridge)
	assert.Contains(t, err.Error(), "duplicate")
	assert.Empty(t, project.Bridges())
}

func TestProjectUpdateBridgesRejectsClashWithCatalogToolOfTheProject(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "payments"), projecttest.Name(t, "payments"), projecttest.TargetPattern(t, "//payments/..."))
	require.NoError(t, err)
	project.UpdateToolSelection(map[string][]string{"go": {"golangci-lint"}}, testTime)

	err = project.UpdateBridges([]valueobjects.Bridge{mustBridge(t, "golangci-lint")}, testTime)

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidBridge)
	assert.Contains(t, err.Error(), "golangci-lint")
}

func TestProjectBridgesReturnsDefensiveCopy(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "payments"), projecttest.Name(t, "payments"), projecttest.TargetPattern(t, "//payments/..."))
	require.NoError(t, err)
	require.NoError(t, project.UpdateBridges([]valueobjects.Bridge{mustBridge(t, "shellcheck")}, testTime))

	project.Bridges()[0] = mustBridge(t, "tampered")

	assert.Equal(t, "shellcheck", project.Bridges()[0].Name())
}
