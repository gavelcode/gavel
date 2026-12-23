package collectevidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
)

func TestNewCommand_Valid(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)

	require.NoError(t, err)
	assert.Equal(t, "/ws", cmd.Workspace())
	assert.Equal(t, "//core/...", cmd.TargetPattern())
	assert.Equal(t, "core", cmd.ProjectName())
	assert.Equal(t, "main", cmd.DefaultBranch())
	assert.Equal(t, []string{"go"}, cmd.Languages())
	assert.False(t, cmd.Quick())
}

func TestNewCommand_EmptyWorkspace(t *testing.T) {
	_, err := collectevidence.NewCommand("", "//core/...", "core", "main", nil, false)

	assert.ErrorIs(t, err, collectevidence.ErrInvalidCommand)
}

func TestNewCommand_EmptyPattern(t *testing.T) {
	_, err := collectevidence.NewCommand("/ws", "", "core", "main", nil, false)

	assert.ErrorIs(t, err, collectevidence.ErrInvalidCommand)
}

func TestNewCommand_QuickMode(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)

	require.NoError(t, err)
	assert.True(t, cmd.Quick())
}

func TestNewCommand_WithScopedTargets(t *testing.T) {
	targets := []string{"//core/domain:model", "//core/application:app"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithScopedTargets(targets),
	)

	require.NoError(t, err)
	assert.Equal(t, targets, cmd.ScopedTargets())
	assert.Equal(t, "//core/...", cmd.TargetPattern())
}

func TestNewCommand_WithToolSelection(t *testing.T) {
	selection := map[string][]string{"go": {"golangci-lint", "archtest"}}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithToolSelection(selection),
	)

	require.NoError(t, err)
	assert.Equal(t, selection, cmd.ToolSelection())
}

func TestNewCommand_ToolSelectionIsDefensivelyCopied(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithToolSelection(map[string][]string{"go": {"golangci-lint"}}),
	)
	require.NoError(t, err)

	mutated := cmd.ToolSelection()
	mutated["go"][0] = "tampered"

	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, cmd.ToolSelection())
}

func TestNewCommand_WithoutScopedTargets_ReturnsNil(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)

	require.NoError(t, err)
	assert.Nil(t, cmd.ScopedTargets())
}

func TestNewCommand_WithCoverageOptions(t *testing.T) {
	options := collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//core/..."}

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", nil, false, collectevidence.WithCoverageOptions(options))

	require.NoError(t, err)
	assert.Equal(t, options, cmd.CoverageOptions())
}

func TestNewCommand_WithoutCoverageOptions_HasTheDefaultOnes(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", nil, false)

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageOptions{}, cmd.CoverageOptions())
}
