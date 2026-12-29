package runner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertPlainText(t *testing.T, args []string) {
	t.Helper()
	assert.Contains(t, args, "--color=no")
	assert.Contains(t, args, "--noshow_timestamps")
}

func TestEveryBazelCommandWhoseTextIsReadAsksForPlainText(t *testing.T) {
	t.Run("build", func(t *testing.T) {
		args, err := buildBazelArgs(AnalysisConfig{Targets: []string{"//..."}}, "bep.json")
		require.NoError(t, err)
		assert.Equal(t, "build", args[0])
		assertPlainText(t, args)
	})
	t.Run("coverage", func(t *testing.T) {
		args, err := buildBazelArgs(AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true}, "bep.json")
		require.NoError(t, err)
		assert.Equal(t, "coverage", args[0])
		assertPlainText(t, args)
	})
	t.Run("bridge", func(t *testing.T) {
		args, err := buildBridgeArgs(BridgeConfig{Targets: []string{"//..."}}, "bep.json")
		require.NoError(t, err)
		assertPlainText(t, args)
	})
	t.Run("query of kinds", func(t *testing.T) {
		fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//a:b\n")}}}
		_, err := queryTargetsOfKind(t.Context(), fake, "/ws", "//...", []string{"go_library"})
		require.NoError(t, err)
		assertPlainText(t, fake.calls[0].Args)
	})
	t.Run("query of the owner", func(t *testing.T) {
		fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("pkg\n")}}}
		_, err := NewBazelTargetResolver(fake).FindOwnerTarget(t.Context(), "/ws", "pkg/a.go")
		require.NoError(t, err)
		assertPlainText(t, fake.calls[0].Args)
	})
	t.Run("info", func(t *testing.T) {
		fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("/out\n")}}}
		_, err := bazelOutputPathWith(t.Context(), fake, "/ws")
		require.NoError(t, err)
		assertPlainText(t, fake.calls[0].Args)
	})
}
