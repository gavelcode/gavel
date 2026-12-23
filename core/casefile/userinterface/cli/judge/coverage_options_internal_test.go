package judge

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/collector"
)

const fakeBazelScript = `#!/bin/sh
if [ "$1" = "info" ]; then
  echo "$GAVEL_FAKE_TESTLOGS"
  exit 0
fi
echo "bazel $*" >> "$GAVEL_FAKE_BAZEL_LOG"
for arg in "$@"; do
  case "$arg" in
    --build_event_json_file=*) : > "${arg#--build_event_json_file=}" ;;
  esac
done
exit 0
`

type declarationFinder struct {
	declaration loadgavelspace.Declaration
}

func (f declarationFinder) LoadFromConfig(string) (loadgavelspace.Declaration, error) {
	return f.declaration, nil
}

func coverageRunsOf(t *testing.T, logPath string) [][]string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	require.NoError(t, err)
	var runs [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[1] == "coverage" {
			runs = append(runs, fields)
		}
	}
	return runs
}

func judgeAgainstFakeBazel(t *testing.T, gavelYAML string, batched bool) [][]string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel"), 0o755))
	configPath := filepath.Join(workspace, ".gavel", "gavel.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(gavelYAML), 0o644))

	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "bazel"), []byte(fakeBazelScript), 0o755))
	logPath := filepath.Join(t.TempDir(), "bazel.log")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GAVEL_FAKE_BAZEL_LOG", logPath)
	t.Setenv("GAVEL_FAKE_TESTLOGS", t.TempDir())

	declaration, err := gavelconfig.NewWorkspaceFinder().LoadFromConfig(configPath)
	require.NoError(t, err)
	dependencies := newRunDeps(t, fakeFinder{gavelspace: declaration.Gavelspace, projects: declaration.Projects})
	dependencies.loadWorkspace = loadgavelspace.NewHandler(declarationFinder{declaration: declaration})
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	bazel := collector.NewBatchRunner(collector.NewBazelRunner())
	var options []collectevidence.HandlerOption
	if batched {
		options = append(options, collectevidence.WithBatcher(bazel))
	}
	dependencies.collectEvH = collectevidence.NewHandler(
		stubFindingsCollector{}, collector.NewBazelCoverageCollector(bazel), nil,
		testFindingsHandler(), testCoverageHandler(), nil,
		options...,
	)

	cmd, args := commandFor(dependencies, []string{"--absolute", "--no-baseline-update"})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())

	return coverageRunsOf(t, logPath)
}

const optionsYAML = `name: test
projects:
  - name: web
    pattern: //apps/web/...
    coverage_options:
      test_size_filters: small,medium,large
      test_tag_filters: -slow,-flaky
      instrumentation_filter: //apps/web/...
`

const noOptionsYAML = `name: test
projects:
  - name: web
    pattern: //apps/web/...
`

func TestRun_TheCoverageOptionsOfGavelYamlReachTheBazelCoverageRun(t *testing.T) {
	for name, batched := range map[string]bool{"batched": true, "direct": false} {
		t.Run(name, func(t *testing.T) {
			runs := judgeAgainstFakeBazel(t, optionsYAML, batched)

			require.Len(t, runs, 1)
			assert.Contains(t, runs[0], "--test_size_filters=small,medium,large")
			assert.Contains(t, runs[0], "--test_tag_filters=-slow,-flaky")
			assert.Contains(t, runs[0], "--instrumentation_filter=//apps/web/...")
			assert.NotContains(t, runs[0], "--test_size_filters=small,medium")
		})
	}
}

func TestRun_WithoutCoverageOptionsBazelGetsTheDefaultTestSizes(t *testing.T) {
	for name, batched := range map[string]bool{"batched": true, "direct": false} {
		t.Run(name, func(t *testing.T) {
			runs := judgeAgainstFakeBazel(t, noOptionsYAML, batched)

			require.Len(t, runs, 1)
			assert.Contains(t, runs[0], "--test_size_filters=small,medium")
			for _, arg := range runs[0] {
				assert.NotContains(t, arg, "test_tag_filters")
				assert.NotContains(t, arg, "instrumentation_filter")
			}
		})
	}
}
