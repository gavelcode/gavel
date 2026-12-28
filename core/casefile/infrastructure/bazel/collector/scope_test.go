package collector_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/bazel/collector"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func packagesWithBuildFiles(t *testing.T, packages ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, pkg := range packages {
		require.NoError(t, os.MkdirAll(filepath.Join(root, pkg), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, pkg, "BUILD.bazel"), nil, 0o644))
	}
	return root
}

func reportOf(name string) runner.SARIFFile {
	return runner.SARIFFile{Name: name, Data: []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[],"properties":{"report":"` + name + `"}}]}`)}
}

func namesOf(reports []collectevidence.FindingsReport) []string {
	var names []string
	for _, report := range reports {
		var file struct {
			Runs []struct {
				Properties struct {
					Report string `json:"report"`
				} `json:"properties"`
			} `json:"runs"`
		}
		if err := json.Unmarshal(report.Data, &file); err == nil && len(file.Runs) > 0 {
			names = append(names, file.Runs[0].Properties.Report)
		}
	}
	return names
}

func TestFindingsInTheScopeOfTheProject(t *testing.T) {
	cases := []struct {
		name     string
		packages []string
		targets  []string
		reported []string
		want     []string
	}{
		{
			name:     "a package excluded counts for nothing even when an included one depends on it",
			packages: []string{"payments/app", "payments/gen"},
			targets:  []string{"//payments/...", "-//payments/gen/..."},
			reported: []string{"payments/app/app.lint.sarif", "payments/gen/gen.lint.sarif"},
			want:     []string{"payments/app/app.lint.sarif"},
		},
		{
			name:     "the packages below an excluded one are excluded too",
			packages: []string{"payments/app", "payments/gen", "payments/gen/deep"},
			targets:  []string{"//payments/...", "-//payments/gen/..."},
			reported: []string{"payments/app/app.lint.sarif", "payments/gen/deep/deep.lint.sarif"},
			want:     []string{"payments/app/app.lint.sarif"},
		},
		{
			name:     "all of a package does not take the packages below it",
			packages: []string{"app", "app/sub"},
			targets:  []string{"//app:all"},
			reported: []string{"app/app.lint.sarif", "app/sub/sub.lint.sarif"},
			want:     []string{"app/app.lint.sarif"},
		},
		{
			name:     "all of the root package does not take everything",
			packages: []string{".", "app"},
			targets:  []string{"//:all"},
			reported: []string{"root.lint.sarif", "app/app.lint.sarif"},
			want:     []string{"root.lint.sarif"},
		},
		{
			name:     "the name of a target with slashes belongs to the package that holds it",
			packages: []string{"app"},
			targets:  []string{"//app:all"},
			reported: []string{"app/sub/x.lint.sarif"},
			want:     []string{"app/sub/x.lint.sarif"},
		},
		{
			name:     "an excluded target does not take out its whole package",
			packages: []string{"payments/app", "payments/gen"},
			targets:  []string{"//payments/...", "-//payments/gen:one"},
			reported: []string{"payments/app/app.lint.sarif", "payments/gen/one.lint.sarif"},
			want:     []string{"payments/app/app.lint.sarif", "payments/gen/one.lint.sarif"},
		},
		{
			name:     "a project of one target keeps its package and drops the packages it depends on",
			packages: []string{"app", "lib"},
			targets:  []string{"//app:server"},
			reported: []string{"app/server.lint.sarif", "lib/lib.lint.sarif"},
			want:     []string{"app/server.lint.sarif"},
		},
		{
			name:     "a package that is not in the pattern is not in the project",
			packages: []string{"payments", "other"},
			targets:  []string{"//payments/..."},
			reported: []string{"payments/p.lint.sarif", "other/o.lint.sarif"},
			want:     []string{"payments/p.lint.sarif"},
		},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			workspace := packagesWithBuildFiles(t, scenario.packages...)
			var files []runner.SARIFFile
			for _, name := range scenario.reported {
				files = append(files, reportOf(name))
			}
			c := collector.NewBazelFindingsCollector(&fakeAnalysisRunner{files: map[string][]runner.SARIFFile{lintAspect: files}})

			run, err := c.CollectFindings(context.Background(), workspace, scenario.targets, map[string][]string{"go": {"golangci-lint"}}, nil)

			require.NoError(t, err)
			assert.Equal(t, scenario.want, namesOf(run.Reports))
		})
	}
}

func TestAToolWhoseOnlyReportsWereExcludedAnalysedNothingInTheProject(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	c := collector.NewBazelFindingsCollector(&fakeAnalysisRunner{files: map[string][]runner.SARIFFile{
		lintAspect: {reportOf("payments/gen/gen.lint.sarif")},
	}})

	run, err := c.CollectFindings(context.Background(), workspace, []string{"//payments/...", "-//payments/gen/..."}, map[string][]string{"go": {"golangci-lint"}}, nil)

	require.NoError(t, err)
	assert.Empty(t, run.Reports)
	assert.Equal(t, []string{"golangci-lint"}, run.Unreported)
}

func TestViolationsInTheScopeOfTheProject(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	violation := func(name string) runner.SARIFFile {
		return runner.SARIFFile{Name: name, Data: []byte(`{"runs":[{"results":[{"ruleId":"r","message":{"text":"` + name + `"},"properties":{"sourcePkg":"a","targetPkg":"b"}}]}]}`)}
	}
	c := collector.NewBazelArchitectureCollector(&fakeAnalysisRunner{files: map[string][]runner.SARIFFile{
		archAspect: {violation("payments/app/app.archtest.sarif"), violation("payments/gen/gen.archtest.sarif")},
	}})

	_, run, err := c.CollectViolations(context.Background(), workspace, []string{"//payments/...", "-//payments/gen/..."}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Len(t, run.SARIFDocs, 1, "the report of the excluded package is not read")
	assert.Contains(t, string(run.SARIFDocs[0]), "payments/app/app.archtest.sarif")
}

func TestAnArchitectureToolWhoseOnlyReportsWereExcludedAnalysedNothingInTheProject(t *testing.T) {
	workspace := packagesWithBuildFiles(t, "payments/app", "payments/gen")
	c := collector.NewBazelArchitectureCollector(&fakeAnalysisRunner{files: map[string][]runner.SARIFFile{
		archAspect: {{Name: "payments/gen/gen.archtest.sarif", Data: []byte(`{"runs":[{"results":[]}]}`)}},
	}})

	found, run, err := c.CollectViolations(context.Background(), workspace, []string{"//payments/...", "-//payments/gen/..."}, map[string][]string{"go": {"archtest"}}, nil)

	require.NoError(t, err)
	assert.Empty(t, found)
	assert.Equal(t, []string{"archtest (go)"}, run.Unreported)
}
