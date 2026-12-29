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
		"a negative pull request": {workspace: "/ws", opts: []judgeworkspace.CommandOption{judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{Number: -1})}, reason: "the number must be positive"},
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

func TestNewCommand_APullRequestIsAskedForWhatItNeedsAndNamesTheFieldThatIsWrong(t *testing.T) {
	cases := map[string]struct {
		pullRequest judgeworkspace.PullRequest
		field       judgeworkspace.PullRequestField
		problem     judgeworkspace.PullRequestProblem
	}{
		"a negative number":          {pullRequest: judgeworkspace.PullRequest{Number: -3, Title: "t"}, field: judgeworkspace.PullRequestNumber, problem: judgeworkspace.NumberNotPositive},
		"a number that does not fit": {pullRequest: judgeworkspace.PullRequest{Number: 4294967303, Title: "t"}, field: judgeworkspace.PullRequestNumber, problem: judgeworkspace.NumberTooLarge},
		"a number without a title":   {pullRequest: judgeworkspace.PullRequest{Number: 7}, field: judgeworkspace.PullRequestTitle, problem: judgeworkspace.NeedsTheTitle},
		"a blank title":              {pullRequest: judgeworkspace.PullRequest{Number: 7, Title: "  "}, field: judgeworkspace.PullRequestTitle, problem: judgeworkspace.NeedsTheTitle},
		"a title without a number":   {pullRequest: judgeworkspace.PullRequest{Title: "t"}, field: judgeworkspace.PullRequestTitle, problem: judgeworkspace.NeedsTheNumber},
		"an author without number":   {pullRequest: judgeworkspace.PullRequest{Author: "a"}, field: judgeworkspace.PullRequestAuthor, problem: judgeworkspace.NeedsTheNumber},
		"a branch without a number":  {pullRequest: judgeworkspace.PullRequest{Branch: "b"}, field: judgeworkspace.PullRequestBranch, problem: judgeworkspace.NeedsTheNumber},
		"a target without a number":  {pullRequest: judgeworkspace.PullRequest{Target: "t"}, field: judgeworkspace.PullRequestTarget, problem: judgeworkspace.NeedsTheNumber},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := judgeworkspace.NewCommand("/ws", judgeworkspace.WithPullRequest(each.pullRequest))

			require.ErrorIs(t, err, judgeworkspace.ErrInvalidCommand)
			var invalid judgeworkspace.PullRequestError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, each.field, invalid.Field)
			assert.Equal(t, each.problem, invalid.Problem)
		})
	}
}

func TestNewCommand_NoPullRequestAndACompleteOneAreAccepted(t *testing.T) {
	_, none := judgeworkspace.NewCommand("/ws")
	_, complete := judgeworkspace.NewCommand("/ws", judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{Number: 7, Title: "t", Author: "a", Branch: "b", Target: "main"}))

	require.NoError(t, none)
	require.NoError(t, complete)
}

func TestNewCommand_AnOptionGivenEmptyIsAnErrorThatNamesIt(t *testing.T) {
	cases := map[string]judgeworkspace.CommandOption{
		"project":     judgeworkspace.WithProject(""),
		"branch":      judgeworkspace.WithBranch("  "),
		"commit":      judgeworkspace.WithCommit(""),
		"target-file": judgeworkspace.WithTargetFile(""),
	}
	for name, option := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := judgeworkspace.NewCommand("/ws", option)

			require.ErrorIs(t, err, judgeworkspace.ErrInvalidCommand)
			var empty judgeworkspace.EmptyOptionError
			require.ErrorAs(t, err, &empty)
			assert.Equal(t, name, empty.Option)
			assert.Contains(t, err.Error(), "--"+name)
		})
	}
}
