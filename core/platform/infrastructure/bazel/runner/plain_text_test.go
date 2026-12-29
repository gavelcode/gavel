package runner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func assertPlainText(t *testing.T, args []string) {
	t.Helper()
	assert.Contains(t, args, "--color=no")
	assert.Contains(t, args, "--noshow_timestamps")
}

func TestEveryBazelCommandWhoseTextIsReadAsksForPlainText(t *testing.T) {
	t.Run("build", func(t *testing.T) {
		args, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}}, "bep.json")
		require.NoError(t, err)
		assert.Equal(t, "build", args[0])
		assertPlainText(t, args)
	})
	t.Run("coverage", func(t *testing.T) {
		args, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true}, "bep.json")
		require.NoError(t, err)
		assert.Equal(t, "coverage", args[0])
		assertPlainText(t, args)
	})
	t.Run("bridge", func(t *testing.T) {
		args, err := bridgeArgs(runner.BridgeConfig{Targets: []string{"//..."}}, "bep.json")
		require.NoError(t, err)
		assertPlainText(t, args)
	})
	t.Run("query of kinds", func(t *testing.T) {
		fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//a:b\n")}}}
		_, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "//...", []string{"go_library"})
		require.NoError(t, err)
		assertPlainText(t, fake.calls[0].Args)
	})
	t.Run("query of the owner", func(t *testing.T) {
		fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("pkg\n")}}}
		_, err := runner.NewBazel(fake).FindOwnerTarget(t.Context(), "/ws", "pkg/a.go")
		require.NoError(t, err)
		assertPlainText(t, fake.calls[0].Args)
	})
}
