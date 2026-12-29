package buildoutput_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/buildoutput"
)

func TestWorkspaceName_TakesOffWhereTheBuildRanAndTellsWhatCameFromItsOutput(t *testing.T) {
	cases := []struct {
		text       string
		name       string
		fromOutput bool
	}{
		{"core/a.go", "core/a.go", false},
		{"/home/ci/.cache/bazel/abc/sandbox/linux-sandbox/6/execroot/_main/core/a.go", "core/a.go", false},
		{"/home/ci/.cache/bazel/abc/execroot/_main/bazel-out/k8-fastbuild/bin/core/gen.go", "core/gen.go", true},
		{"bazel-out/darwin_arm64-opt-exec-ST-dfcdc739e953/bin/apps/web/main.ts", "apps/web/main.ts", true},
		{"bazel-out/k8-fastbuild/testlogs/x/test.log", "bazel-out/k8-fastbuild/testlogs/x/test.log", false},
		{"docs/bazel-out/k8-fastbuild/bin/notes.ts", "docs/bazel-out/k8-fastbuild/bin/notes.ts", false},
		{"bazel-out/k8-fastbuild/bin/", "bazel-out/k8-fastbuild/bin/", false},
	}
	for _, tc := range cases {
		name, fromOutput := buildoutput.WorkspaceName(tc.text)
		assert.Equal(t, tc.name, name, tc.text)
		assert.Equal(t, tc.fromOutput, fromOutput, tc.text)
	}
}
