package bazel_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel"
)

func putFakeBazelOnPath(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bazel"), fmt.Appendf(nil, "#!/bin/sh\n%s", script), 0o755))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestVersion(t *testing.T) {
	cases := map[string]struct{ script, want string }{
		"label":         {`echo "Build label: 7.2.0"`, "7.2.0"},
		"failure":       {"exit 1", "unknown"},
		"without label": {`echo "some other output"`, "unknown"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			putFakeBazelOnPath(t, tc.script)

			assert.Equal(t, tc.want, bazel.Version(t.Context(), t.TempDir()))
		})
	}
}
