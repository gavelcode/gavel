package runner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func TestAFileBelongsToTheBridgeWhoseAspectNameIsTheOneItWasReportedBy(t *testing.T) {
	tests := []struct {
		configured string
		reported   string
		belongs    bool
	}{
		{"//tools:lint.bzl%lint_aspect", "lint_aspect", true},
		{"//tools:lint.bzl%lint_aspect", `lint_aspect[strict="true"]`, true},
		{`@gavel//a:defs.bzl%lint_a[level="x",mode="y"]`, "lint_a", true},
		{`//tools:lint.bzl%lint_aspect[path="a%b[0]"]`, "lint_aspect", true},
		{"//tools:lint.bzl%lint_aspect", "other_aspect", false},
		{"//tools:lint.bzl", "lint_aspect", false},
	}
	for _, each := range tests {
		dir := t.TempDir()
		writeFile(t, dir, "a/a.todo.sarif", `{}`)
		fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{each.reported: {"a/a.todo.sarif"}})}
		config := bridgeConfig()
		config.Aspect = each.configured

		result, err := runner.NewBazel(fake).RunBridge(t.Context(), config)

		if each.belongs {
			require.NoError(t, err, each.configured)
			assert.Len(t, result.Files, 1, each.configured)
		} else {
			require.Error(t, err, each.configured)
			assert.True(t, runner.IsNoBridgeSubmissions(err), each.configured)
		}
	}
}
