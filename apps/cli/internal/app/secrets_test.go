package app_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/cli/internal/app"
)

const (
	dummyGavelToken  = "dummy-gavel-token-0001"
	dummyGithubToken = "dummy-github-token-0002"
)

func walk(command *cobra.Command, visit func(*cobra.Command)) {
	visit(command)
	for _, child := range command.Commands() {
		walk(child, visit)
	}
}

func TestNoHelpTextPrintsTheValueOfASecretInTheEnvironment(t *testing.T) {
	t.Setenv("GAVEL_TOKEN", dummyGavelToken)
	t.Setenv("GITHUB_TOKEN", dummyGithubToken)
	root := app.NewRootCommand(minimalDeps())

	walk(root, func(command *cobra.Command) {
		help := strings.Join([]string{command.UsageString(), command.Long, command.Short, command.Example}, "\n")
		assert.NotContains(t, help, dummyGavelToken, command.CommandPath())
		assert.NotContains(t, help, dummyGithubToken, command.CommandPath())
	})
}

func TestASecretFlagStillTakesTheValueOfTheEnvironment(t *testing.T) {
	t.Setenv("GAVEL_TOKEN", dummyGavelToken)
	t.Setenv("GITHUB_TOKEN", dummyGithubToken)
	root := app.NewRootCommand(minimalDeps())

	for path, wanted := range map[string]map[string]string{
		"judge":    {"token": dummyGavelToken},
		"lint":     {"token": dummyGavelToken},
		"trends":   {"token": dummyGavelToken},
		"report":   {"github-token": dummyGithubToken},
		"config":   {"token": dummyGavelToken},
		"projects": {"token": dummyGavelToken},
	} {
		command, _, err := root.Find([]string{path})
		require.NoError(t, err, path)
		for name, value := range wanted {
			flag := command.Flags().Lookup(name)
			require.NotNil(t, flag, path+" --"+name)
			assert.Equal(t, value, flag.Value.String(), path+" --"+name)
			assert.Empty(t, flag.DefValue, path+" --"+name)
		}
	}
}
