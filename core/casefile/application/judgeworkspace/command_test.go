package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func TestNewCommand_RejectsWhatCannotBeJudged(t *testing.T) {
	cases := map[string]struct {
		workspace string
		opts      []judgeworkspace.CommandOption
		reason    string
	}{
		"no workspace":            {workspace: "", reason: "workspace must not be empty"},
		"a negative pull request": {workspace: "/ws", opts: []judgeworkspace.CommandOption{judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{Number: -1})}, reason: "pull request number must not be negative"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := judgeworkspace.NewCommand(each.workspace, each.opts...)

			require.ErrorIs(t, err, judgeworkspace.ErrInvalidCommand)
			assert.Contains(t, err.Error(), each.reason)
		})
	}
}

func TestNewCommand_KeepsTheWorkspace(t *testing.T) {
	command, err := judgeworkspace.NewCommand("/ws", judgeworkspace.WithProject("core"), judgeworkspace.FindingsOnly())

	require.NoError(t, err)
	assert.Equal(t, "/ws", command.Workspace())
}

func TestDryRun_ImpliesNoBaselineUpdate(t *testing.T) {
	command, err := judgeworkspace.NewCommand("/ws", judgeworkspace.DryRun())

	require.NoError(t, err)
	options := judgeworkspace.OptionsOf(command)
	assert.True(t, options.NoBaselineUpdate)
	assert.False(t, options.ServerJudges(true), "a dry run sends nothing to a server")
}

func TestWithoutDryRun_TheBaselineIsUpdatedAndTheServerJudges(t *testing.T) {
	command, err := judgeworkspace.NewCommand("/ws")

	require.NoError(t, err)
	options := judgeworkspace.OptionsOf(command)
	assert.False(t, options.NoBaselineUpdate)
	assert.True(t, options.ServerJudges(true))
}
