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
