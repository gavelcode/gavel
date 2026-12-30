//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runGavelWithoutTheEnvironmentOfCI(t *testing.T, dir string, args ...string) gavelResult {
	t.Helper()
	return runGavelWithEnvironment(t, dir, nil, args...)
}

func runGavelWithEnvironment(t *testing.T, dir string, extra []string, args ...string) gavelResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gavelBinary(t), args...)
	cmd.Dir = dir
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GITHUB_") || strings.HasPrefix(entry, "GAVEL_") || strings.HasPrefix(entry, "BUILD_WORKSPACE_DIRECTORY=") {
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return gavelResult{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: exitCode}
}

func givenEmpty(flag string) string {
	return "--" + flag + " was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)"
}

func TestEveryFlagThatRefusesAnEmptyValueSaysSoAndChangesNothing(t *testing.T) {
	workspace := usableWorkspace(t)
	run := []string{"--commit=c1", "--branch=main"}
	reporting := []string{"--github-token=token", "--repo=owner/repo"}
	configEmpty := "the config path was given empty: give the path of the gavel.yaml, or leave --config out"

	refusals := []struct {
		name    string
		args    []string
		message string
	}{
		{"judge --project", append([]string{"judge", "--project="}, run...), givenEmpty("project")},
		{"judge --project of spaces", append([]string{"judge", "--project=  "}, run...), givenEmpty("project")},
		{"judge --commit", []string{"judge", "--commit=", "--branch=main"}, givenEmpty("commit")},
		{"judge --branch", []string{"judge", "--commit=c1", "--branch="}, givenEmpty("branch")},
		{"judge --config", append([]string{"judge", "--config="}, run...), givenEmpty("config")},
		{"judge --server", append([]string{"judge", "--server="}, run...), givenEmpty("server")},
		{"judge --token", append([]string{"judge", "--token="}, run...), givenEmpty("token")},

		{"judge --output-sarif", append([]string{"judge", "--output-sarif="}, run...), givenEmpty("output-sarif")},
		{"judge --output-lcov", append([]string{"judge", "--output-lcov="}, run...), givenEmpty("output-lcov")},
		{"judge --pr-title", append([]string{"judge", "--pr-number=1", "--pr-title="}, run...), givenEmpty("pr-title")},
		{"judge --pr-author", append([]string{"judge", "--pr-number=1", "--pr-title=t", "--pr-author="}, run...), givenEmpty("pr-author")},
		{"judge --pr-branch", append([]string{"judge", "--pr-number=1", "--pr-title=t", "--pr-branch="}, run...), givenEmpty("pr-branch")},
		{"judge --pr-target", append([]string{"judge", "--pr-number=1", "--pr-title=t", "--pr-target="}, run...), givenEmpty("pr-target")},

		{"lint --project", append([]string{"lint", "--project="}, run...), givenEmpty("project")},
		{"lint --commit", []string{"lint", "--commit=", "--branch=main"}, givenEmpty("commit")},
		{"lint --branch", []string{"lint", "--commit=c1", "--branch="}, givenEmpty("branch")},
		{"lint --config", append([]string{"lint", "--config="}, run...), givenEmpty("config")},
		{"lint --server", append([]string{"lint", "--server="}, run...), givenEmpty("server")},
		{"lint --token", append([]string{"lint", "--token="}, run...), givenEmpty("token")},
		{"lint --target-file", append([]string{"lint", "--target-file="}, run...), givenEmpty("target-file")},

		{"lint --output-sarif", append([]string{"lint", "--output-sarif="}, run...), givenEmpty("output-sarif")},

		{"trends --project", []string{"trends", "--project="}, givenEmpty("project")},
		{"trends --branch", []string{"trends", "--project=api-gateway", "--branch="}, givenEmpty("branch")},
		{"trends --server", []string{"trends", "--project=api-gateway", "--server="}, givenEmpty("server")},
		{"trends --token", []string{"trends", "--project=api-gateway", "--token="}, givenEmpty("token")},

		{"report --project", append([]string{"report", "--project="}, reporting...), givenEmpty("project")},
		{"report --commit", append([]string{"report", "--commit="}, reporting...), givenEmpty("commit")},
		{"report --github-token", []string{"report", "--github-token=", "--repo=owner/repo"}, "github: token is required"},
		{"report --repo", []string{"report", "--github-token=token", "--repo="}, `github: repo must be in owner/name form: ""`},
		{"report --to", append([]string{"report", "--to="}, reporting...), `unsupported sink ""`},

		{"report --check-name", append([]string{"report", "--check-name="}, reporting...), givenEmpty("check-name")},

		{"init --config", []string{"init", "--config="}, configEmpty},
		{"init --from", []string{"init", "--from="}, "--from needs the path of the gavel.yaml to re-apply"},
		{"validate --config", []string{"validate", "--config="}, configEmpty},
		{"config --config", []string{"config", "--config="}, configEmpty},
		{"projects --config", []string{"projects", "--config="}, configEmpty},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			result := runGavelWithoutTheEnvironmentOfCI(t, workspace, refusal.args...)

			assert.Equal(t, 1, result.ExitCode, "stdout: %s\nstderr: %s", result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout+result.Stderr, refusal.message)
		})
	}

	t.Run("nothing was written", func(t *testing.T) {
		_, err := os.Stat(workspace + "/.gavel/baseline")
		assert.ErrorIs(t, err, os.ErrNotExist, ".gavel/baseline")
		assert.Empty(t, keysOf(storedVerdictsOf(t, workspace)), "a verdict in .gavel/results")
	})
}
