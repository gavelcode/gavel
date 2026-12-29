package lcov_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestTheCoverageOfTheChangedLinesOfACopiedSourceIsFound(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "apps/web/src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "apps/web/BUILD.bazel"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "apps/web/src/main.ts"), []byte("const a = 1;\nconst b = 2;\n"), 0o644))
	report := []byte("SF:/home/ci/.cache/bazel/abc/execroot/_main/bazel-out/k8-fastbuild/bin/apps/web/src/main.ts\nDA:1,1\nDA:2,1\nend_of_record\n")
	read, err := parsecoverage.NewQuery(report, "lcov", "bazel", parsecoverage.WithSources(workspace, nil))
	require.NoError(t, err)
	parsed, err := parsecoverage.NewHandler(map[string]parsecoverage.Parser{"lcov": lcov.NewParser()}, sourcecode.NewReader()).Execute(context.Background(), read)
	require.NoError(t, err)
	query, err := measurenewcode.NewQuery(parsed.Lines, map[string][]int{"apps/web/src/main.ts": {1, 2}},
		targetscope.New(projecttest.TargetPattern(t, "//apps/..."), nil), workspace, nil)
	require.NoError(t, err)

	result, err := measurenewcode.NewHandler(sourcecode.NewReader()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Evidence.NewCodeCoverage.CoverableLines)
	assert.Equal(t, 2, result.Evidence.NewCodeCoverage.CoveredLines)
}
