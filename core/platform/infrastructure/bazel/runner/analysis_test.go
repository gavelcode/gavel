package runner_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func TestToolsWithoutSubmissions_FlagsConfiguredAspectThatProducedNoSarif(t *testing.T) {
	result := &runner.AnalysisResult{
		SARIFFiles: map[string][]runner.SARIFFile{
			"clippy": {{Name: "a.sarif", Data: []byte("{}")}},
		},
	}
	aspects := []catalog.Aspect{
		{Name: "clippy"},
		{Name: "eslint"},
	}

	got := runner.ToolsWithoutSubmissions(result, aspects)

	assert.Equal(t, []string{"eslint"}, got,
		"an enabled aspect that emitted no SARIF attached to zero targets; surfacing it keeps a 0-findings verdict from silently implying the tool ran")
}

func TestToolsWithoutSubmissions_EmptyWhenEveryAspectProducedSarif(t *testing.T) {
	result := &runner.AnalysisResult{
		SARIFFiles: map[string][]runner.SARIFFile{
			"clippy": {{Name: "a.sarif", Data: []byte("{}")}},
			"eslint": {{Name: "a.sarif", Data: []byte("{}")}},
		},
	}
	aspects := []catalog.Aspect{{Name: "clippy"}, {Name: "eslint"}}

	assert.Empty(t, runner.ToolsWithoutSubmissions(result, aspects))
}

func TestBuildBazelArgs_TargetsAfterOptionsMarker(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets: []string{"//core/...", "-//core/gen/..."},
		Aspects: []catalog.Aspect{{Path: "p"}},
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	marker := slices.Index(args, "--")
	require.GreaterOrEqual(t, marker, 0, "args must contain the -- options-end marker")
	assert.Greater(t, slices.Index(args, "//core/..."), marker, "positive target must follow --")
	assert.Greater(t, slices.Index(args, "-//core/gen/..."), marker, "negative target must follow -- so Bazel does not read it as an option")
	for i, a := range args {
		if i > marker && len(a) > 1 && a[0] == '-' && a[1] == '-' {
			t.Fatalf("flag %q must appear before the -- marker", a)
		}
	}
}

func TestBuildBazelArgs_IncludesAspectBuildFlagsBeforeMarker(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets: []string{"//core/..."},
		Aspects: []catalog.Aspect{
			{Path: "golangci", BuildFlags: []string{"--@rules_go//go/config:export_stdlib=True"}},
			{Path: "archtest"},
		},
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	idx := slices.Index(args, "--@rules_go//go/config:export_stdlib=True")
	require.GreaterOrEqual(t, idx, 0, "golangci's build flag must reach the combined invocation")
	assert.Less(t, idx, slices.Index(args, "--"), "the flag must come before the -- marker")
}

func TestBuildBazelArgs_DeduplicatesSharedBuildFlags(t *testing.T) {
	flag := "--@rules_go//go/config:export_stdlib=True"
	config := runner.AnalysisConfig{
		Targets: []string{"//core/..."},
		Aspects: []catalog.Aspect{
			{Path: "a", BuildFlags: []string{flag}},
			{Path: "b", BuildFlags: []string{flag}},
		},
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	count := 0
	for _, arg := range args {
		if arg == flag {
			count++
		}
	}
	assert.Equal(t, 1, count, "a flag shared by two aspects must appear once")
}

func TestBuildBazelArgs_CoverageMode(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:         []string{"//..."},
		Aspects:         []catalog.Aspect{{Path: "@gavel//a:defs.bzl%lint_a"}},
		IncludeCoverage: true,
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	assert.Equal(t, "coverage", args[0])
	assert.Contains(t, args, "--combined_report=lcov")
	for _, a := range args {
		assert.NotContains(t, a, "instrumentation_filter")
	}
}

func TestBuildBazelArgs_CoverageBoundsMemory(t *testing.T) {
	cov, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true}, "bep.json")
	require.NoError(t, err)
	assert.Contains(t, cov, "--local_resources=memory=HOST_RAM*0.67")

	build, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: false}, "bep.json")
	require.NoError(t, err)
	for _, a := range build {
		assert.NotContains(t, a, "local_resources")
	}
}

func TestBuildBazelArgs_BuildMode(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:         []string{"//..."},
		Aspects:         []catalog.Aspect{{Path: "@gavel//a:defs.bzl%lint_a"}},
		IncludeCoverage: false,
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	assert.Equal(t, "build", args[0])
	for _, a := range args {
		assert.NotContains(t, a, "combined_report")
		assert.NotContains(t, a, "test_size_filters")
	}
}

func TestBuildBazelArgs_WithoutTestSizeFiltersTheRunnerPassesNone(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:         []string{"//..."},
		Aspects:         []catalog.Aspect{{Path: "p"}},
		IncludeCoverage: true,
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	for _, arg := range args {
		assert.NotContains(t, arg, "--test_size_filters", "the default of the sizes is decided by the application")
	}
}

func TestBuildBazelArgs_CustomTestSizeFilters(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:         []string{"//..."},
		Aspects:         []catalog.Aspect{{Path: "p"}},
		IncludeCoverage: true,
		TestSizeFilters: "small",
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	assert.Contains(t, args, "--test_size_filters=small")
	assert.NotContains(t, args, "--test_size_filters=small,medium")
}

func TestBuildBazelArgs_TestTagFilters(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:        []string{"//..."},
		Aspects:        []catalog.Aspect{{Path: "p"}},
		TestTagFilters: "-integration,-manual",
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	assert.Contains(t, args, "--test_tag_filters=-integration,-manual")
}

func TestBuildBazelArgs_CoverageWithoutOptionsIsTheCommandLineItAlwaysWas(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:         []string{"//core/...", "-//core/gen/..."},
		Aspects:         []catalog.Aspect{{Path: "@gavel//a:defs.bzl%lint_a"}},
		IncludeCoverage: true,
		BazelConfigs:    []string{"ci"},
	}

	args, err := bazelArgs(config, "bep.json")

	require.NoError(t, err)
	assert.Equal(t, []string{
		"coverage",
		"--config=ci",
		"--color=no",
		"--noshow_timestamps",
		"--ui_event_filters=+info",
		"--aspects=@gavel//a:defs.bzl%lint_a",
		"--output_groups=gavel_submissions",
		"--keep_going",
		"--build_event_json_file=bep.json",
		"--remote_download_toplevel",
		"--local_resources=memory=HOST_RAM*0.67",
		"--platform_suffix=gavel-coverage",
		"--combined_report=lcov",
		"--",
		"//core/...", "-//core/gen/...",
	}, args)
}

func TestBuildBazelArgs_CoverageWithEveryOption(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:               []string{"//core/..."},
		Aspects:               []catalog.Aspect{{Path: "p"}},
		IncludeCoverage:       true,
		TestSizeFilters:       "small,medium,large",
		TestTagFilters:        "-integration",
		InstrumentationFilter: "//core/...",
	}

	args, err := bazelArgs(config, "bep.json")

	require.NoError(t, err)
	assert.Contains(t, args, "--test_size_filters=small,medium,large")
	assert.Contains(t, args, "--test_tag_filters=-integration")
	assert.Contains(t, args, "--instrumentation_filter=//core/...")
	assert.Less(t, slices.Index(args, "--instrumentation_filter=//core/..."), slices.Index(args, "--"))
}

func TestBuildBazelArgs_BuildModeIgnoresTheInstrumentationFilter(t *testing.T) {
	args, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, InstrumentationFilter: "//core/..."}, "bep.json")

	require.NoError(t, err)
	for _, arg := range args {
		assert.NotContains(t, arg, "instrumentation_filter")
	}
}

func TestBuildBazelArgs_BazelConfigsAfterVerbBeforeGavelFlags(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets:      []string{"//..."},
		Aspects:      []catalog.Aspect{{Path: "p"}},
		BazelConfigs: []string{"remote", "ci"},
	}

	args, err := bazelArgs(config, "bep.json")

	require.NoError(t, err)
	verbIdx := slices.Index(args, "build")
	require.GreaterOrEqual(t, verbIdx, 0, "args must start with the bazel verb")

	remoteIdx := slices.Index(args, "--config=remote")
	ciIdx := slices.Index(args, "--config=ci")
	require.GreaterOrEqual(t, remoteIdx, 0, "expected --config=remote in args")
	require.GreaterOrEqual(t, ciIdx, 0, "expected --config=ci in args")
	assert.Greater(t, remoteIdx, verbIdx, "--config=remote must come after the bazel verb")
	assert.Greater(t, ciIdx, verbIdx, "--config=ci must come after the bazel verb")

	aspectsIdx := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "--aspects=") })
	require.GreaterOrEqual(t, aspectsIdx, 0)
	assert.Less(t, remoteIdx, aspectsIdx, "--config flags must come before gavel's own --aspects flag")
	assert.Less(t, ciIdx, aspectsIdx, "--config flags must come before gavel's own --aspects flag")

	outputGroupsIdx := slices.Index(args, "--output_groups=gavel_submissions")
	keepGoingIdx := slices.Index(args, "--keep_going")
	assert.Less(t, remoteIdx, outputGroupsIdx)
	assert.Less(t, remoteIdx, keepGoingIdx)

	markerIdx := slices.Index(args, "--")
	require.GreaterOrEqual(t, markerIdx, 0)
	assert.Less(t, aspectsIdx, markerIdx, "-- separator and targets must stay at the very end")
	assert.Greater(t, slices.Index(args, "//..."), markerIdx)
}

func TestBazelConfigArgs_ANameIsOnlyEverTheValueOfTheOption(t *testing.T) {
	names := []string{"remote", "--output_base=/elsewhere", "-c", "two words"}

	args, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, BazelConfigs: names}, "bep.json")
	require.NoError(t, err)

	require.Greater(t, len(args), len(names))
	assert.Equal(t, []string{"--config=remote", "--config=--output_base=/elsewhere", "--config=-c", "--config=two words"}, args[1:len(names)+1])
}

func TestBuildBazelArgs_MultipleAspects(t *testing.T) {
	config := runner.AnalysisConfig{
		Targets: []string{"//..."},
		Aspects: []catalog.Aspect{
			{Path: "@gavel//a:defs.bzl%lint_a"},
			{Path: "@gavel//a:defs.bzl%lint_b"},
		},
	}

	args, err := bazelArgs(config, "bep.json")
	require.NoError(t, err)

	found := false
	for _, a := range args {
		if a == "--aspects=@gavel//a:defs.bzl%lint_a,@gavel//a:defs.bzl%lint_b" {
			found = true
		}
	}
	assert.True(t, found, "expected combined --aspects flag")
}

func TestSARIFReportsFromResult_SkipsMissingAspects(t *testing.T) {
	result := &runner.AnalysisResult{
		SARIFFiles: map[string][]runner.SARIFFile{
			"golangci": {{Name: "a.sarif", Data: []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}`)}},
		},
	}
	aspects := []catalog.Aspect{
		{Name: "golangci"},
		{Name: "nonexistent"},
	}

	reports := runner.SARIFReportsFromResult(result, aspects)

	require.Len(t, reports, 1)
	assert.Equal(t, "golangci-lint", reports[0].Source)
}

func TestSARIFReportsFromResult_EmptySARIFFiles(t *testing.T) {
	result := &runner.AnalysisResult{SARIFFiles: map[string][]runner.SARIFFile{}}

	reports := runner.SARIFReportsFromResult(result, []catalog.Aspect{{Name: "asp"}})

	assert.Nil(t, reports)
}

func analysisConfig(targets ...string) runner.AnalysisConfig {
	return runner.AnalysisConfig{
		Workspace: "/ws",
		Targets:   targets,
		Aspects:   []catalog.Aspect{{Name: "golangci", SARIFSuffix: ".golangci.sarif"}, {Name: "archtest", SARIFSuffix: ".archtest.sarif"}},
	}
}

func TestRunAnalysis_CollectsTheReportedSARIFWithASingleBazelCall(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.golangci.sarif", `{"runs":[]}`)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: bepHook(t, dir, []string{"core/core.golangci.sarif"}, false)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Len(t, result.SARIFFiles["golangci"], 1)
	require.NoError(t, result.BuildWarning)
	require.Len(t, fake.calls, 1, "no bazel info round trip")
	assert.Equal(t, "build", fake.calls[0].Args[0])
}

func TestRunAnalysis_IgnoresSARIFOnDiskThatTheBuildDidNotReport(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/fresh.golangci.sarif", `{"fresh":true}`)
	writeFile(t, dir, "core/deleted.golangci.sarif", `{"stale":true}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"core/fresh.golangci.sarif"}, false)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["golangci"], 1)
	assert.JSONEq(t, `{"fresh":true}`, string(result.SARIFFiles["golangci"][0].Data))
}

func TestRunAnalysis_GroupsReportedFilesByAspectSuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/a.golangci.sarif", `{}`)
	writeFile(t, dir, "core/b.golangci.sarif", `{}`)
	writeFile(t, dir, "core/a.archtest.sarif", `{}`)
	writeFile(t, dir, "core/a.other.sarif", `{}`)
	reported := []string{"core/a.golangci.sarif", "core/b.golangci.sarif", "core/a.archtest.sarif", "core/a.other.sarif"}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, reported, true)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["golangci"], 2)
	assert.Len(t, result.SARIFFiles["archtest"], 1)
}

func TestRunAnalysis_EmptySuffixMeansDotSARIF(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/a.sarif", `{}`)
	writeFile(t, dir, "core/a.txt", `x`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"core/a.sarif", "core/a.txt"}, false)}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//core/..."}, Aspects: []catalog.Aspect{{Name: "plain"}}}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["plain"], 1)
}

func TestRunAnalysis_ReturnsEveryReportTheBuildReportedWhateverTheTargets(t *testing.T) {
	dir := t.TempDir()
	reported := []string{"apps/web/web.archtest.sarif", "apps/web/deep/x.archtest.sarif", "core/core.archtest.sarif", "tools/t.archtest.sarif"}
	for _, name := range reported {
		writeFile(t, dir, name, `{}`)
	}
	for _, targets := range [][]string{{"//apps/web/..."}, {"//core:all", "-//core/gen/..."}, nil} {
		fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, reported, false)}

		result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig(targets...))

		require.NoError(t, err)
		assert.Len(t, result.SARIFFiles["archtest"], 4, "what is in the scope of the project is decided by the application, targets %v", targets)
	}
}

func TestRunAnalysis_ReadsRemoteCachedFilesFromTheExecRoot(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "bazel-out/k8-fastbuild/bin/core/core.golangci.sarif", `{"remote":true}`)
	hook := bepStream{dir: dir, reported: []string{"core/core.golangci.sarif"}, execRoot: true, bytestream: true, workspaceLast: true}.hook(t)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: hook}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["golangci"], 1)
	assert.JSONEq(t, `{"remote":true}`, string(result.SARIFFiles["golangci"][0].Data))
}

func TestRunAnalysis_BuildFailedWithoutAnEventFileReturnsTheBazelOutput(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("ERROR: no such package"), Err: fmt.Errorf("build error")}}}

	_, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "bazel failed: no such package", err.Error())
	assert.Contains(t, failed.Detail(), "bazel build")
	assert.ErrorContains(t, failed.Cause, "build error")
}

func TestRunAnalysis_SuccessfulBuildWithoutAnEventFileIsAnError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{}}}

	_, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "build event stream")
}

func TestRunAnalysis_BuildErrorNoSARIF(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("build failed"), Err: fmt.Errorf("build error")}}, runHook: bepHook(t, t.TempDir(), nil, false)}

	_, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//..."))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "build error")
}

func TestRunAnalysis_BuildErrorWithReportedSARIFKeepsThemWithAWarning(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.golangci.sarif", `{"runs":[]}`)
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("partial"), Err: fmt.Errorf("build error")}}, runHook: bepHook(t, dir, []string{"core/core.golangci.sarif"}, false)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Error(t, result.BuildWarning)
	assert.Len(t, result.SARIFFiles["golangci"], 1)
}

func TestBuildBazelArgs_AsksForTheBuildEventStreamBeforeTheMarker(t *testing.T) {
	args, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//core/..."}, Aspects: []catalog.Aspect{{Path: "p"}}}, "/tmp/bep.json")

	require.NoError(t, err)
	marker := slices.Index(args, "--")
	require.GreaterOrEqual(t, marker, 0)
	assert.Less(t, slices.Index(args, "--build_event_json_file=/tmp/bep.json"), marker)
	assert.Less(t, slices.Index(args, "--remote_download_toplevel"), marker)
	assert.GreaterOrEqual(t, slices.Index(args, "--build_event_json_file=/tmp/bep.json"), 0)
	assert.GreaterOrEqual(t, slices.Index(args, "--remote_download_toplevel"), 0)
}

func TestRunAnalysis_WithCoverage(t *testing.T) {
	workspace := t.TempDir()
	outDir := t.TempDir()
	stream := bepStream{dir: outDir, testLCOV: []string{lcovFile(t, outDir, "pkg/coverage.dat", "SF:main.go\nDA:1,1\nend_of_record\n")}}

	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("coverage ok\n")},
	}, runHook: stream.hook(t)}
	config := runner.AnalysisConfig{
		Workspace:       workspace,
		Targets:         []string{"//..."},
		Aspects:         []catalog.Aspect{{Name: "golangci", SARIFSuffix: ".golangci.sarif"}},
		IncludeCoverage: true,
	}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Contains(t, string(result.CoverageData), "SF:main.go")
}

func TestRunAnalysis_CoverageOfOtherProjectsIsNotThisProjects(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "core/pkg/main_test", "SF:core.go\nDA:1,1\nend_of_record\n")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "bazel-testlogs", "apps/web/lint"), 0o755))

	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("coverage ok\n")},
	}, runHook: emptyBEP(t)}
	config := runner.AnalysisConfig{
		Workspace:       workspace,
		Targets:         []string{"//apps/web/..."},
		Aspects:         []catalog.Aspect{{Name: "golangci", SARIFSuffix: ".golangci.sarif"}},
		IncludeCoverage: true,
	}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
}

type exitStatusError struct{ code int }

func (e exitStatusError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func (e exitStatusError) ExitCode() int { return e.code }

func coverageRunWithExit(t *testing.T, code int, includeCoverage bool) (*runner.AnalysisResult, error) {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "bazel-testlogs", "apps/web/lint"), 0o755))
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("Executed 2 out of 2 tests: 2 fail locally."), Err: exitStatusError{code}},
	}, runHook: emptyBEP(t)}
	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{
		Workspace:       workspace,
		Targets:         []string{"//apps/web/..."},
		IncludeCoverage: includeCoverage,
	})
	if err != nil {
		return nil, fmt.Errorf("run the analysis: %w", err)
	}
	return result, nil
}

func TestRunAnalysis_FailedTestsWithoutCoverageDoNotAbortTheProject(t *testing.T) {
	result, err := coverageRunWithExit(t, bazelExitTestsFailed, true)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.ErrorIs(t, result.CoverageWarning, runner.ErrCoverageTestsFailed)
}

func TestRunAnalysis_NoTestsFoundWithoutCoverageDoNotAbortTheProject(t *testing.T) {
	result, err := coverageRunWithExit(t, bazelExitNoTestsFound, true)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	assert.ErrorIs(t, result.CoverageWarning, runner.ErrCoverageNoTests)
}

func TestRunAnalysis_ACoverageRunThatFailedToBuildIsAResultWithoutCoverage(t *testing.T) {
	result, err := coverageRunWithExit(t, 1, true)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	assert.Equal(t, runner.TestsIncomplete, result.Tests)
	require.Error(t, result.BuildWarning)
	assert.Contains(t, result.BuildWarning.Error(), "exit status 1")
	require.Error(t, result.CoverageWarning)
	require.NotErrorIs(t, result.CoverageWarning, runner.ErrCoverageTestsFailed)
	require.NotErrorIs(t, result.CoverageWarning, runner.ErrCoverageNoTests)
}

func TestRunAnalysis_AnyOtherFailureOfTheCoverageRunWithoutResultsStaysAnError(t *testing.T) {
	for _, code := range []int{2, 8, 36, 37, 38} {
		t.Run(fmt.Sprintf("exit %d", code), func(t *testing.T) {
			_, err := coverageRunWithExit(t, code, true)

			var failed runner.RunFailedError
			require.ErrorAs(t, err, &failed)
			assert.Equal(t, fmt.Sprintf("run the analysis: bazel failed: exit status %d", code), err.Error())
			assert.Contains(t, failed.Detail(), "bazel coverage")
			assert.Contains(t, failed.Detail(), "Executed 2 out of 2 tests")
		})
	}
}

func TestRunAnalysis_ACoverageRunThatCouldNotStartStaysAnError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: fmt.Errorf("bazel: not found")}}, runHook: emptyBEP(t)}

	_, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}, IncludeCoverage: true})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel: not found")
}

func TestRunAnalysis_ACoverageRunWithAnUnreadableStreamStaysAnErrorEvenOnABuildFailure(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Err: exitStatusError{1}}}}

	_, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}, IncludeCoverage: true})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel failed")
}

func TestRunAnalysis_AnAspectRunThatCollectedNothingAndFailedStaysAnError(t *testing.T) {
	_, err := coverageRunWithExit(t, 1, false)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel failed")
}

func TestRunAnalysis_NonCoverageRunKeepsAbortingOnFailureWithNothingCollected(t *testing.T) {
	_, err := coverageRunWithExit(t, bazelExitTestsFailed, false)

	require.Error(t, err)
}

func TestRunAnalysis_ReportsTheTestOutcomeOfTheCoverageRun(t *testing.T) {
	cases := map[string]struct {
		exit int
		want runner.TestOutcome
	}{
		"tests failed":   {bazelExitTestsFailed, runner.TestsFailed},
		"no tests found": {bazelExitNoTestsFound, runner.TestsNotRun},
		"tests passed":   {0, runner.TestsPassed},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			var runErr error
			if scenario.exit != 0 {
				runErr = exitStatusError{scenario.exit}
			}
			workspace := t.TempDir()
			fake := &fakeRunner{results: []fakeResult{{Err: runErr}}, runHook: emptyBEP(t)}

			result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//apps/web/..."}, IncludeCoverage: true})

			require.NoError(t, err)
			assert.Equal(t, scenario.want, result.Tests)
		})
	}
}

func TestRunAnalysis_NonCoverageRunSaysNothingAboutTests(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: emptyBEP(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//apps/web/..."}})

	require.NoError(t, err)
	assert.Equal(t, runner.TestsNotRun, result.Tests)
}

func TestTestOutcome_ABuildThatFailedMeansTheTestsCouldNotBeFullyRun(t *testing.T) {
	result, err := coverageRunWithExit(t, bazelExitBuildFailed, true)
	require.NoError(t, err)
	assert.Equal(t, runner.TestsIncomplete, result.Tests)

}

func TestRunAnalysis_ReportedFileGoesOnlyToTheLongestMatchingSuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/a.golangci.sarif", `{}`)
	writeFile(t, dir, "core/a.todo.sarif", `{}`)
	reported := []string{"core/a.golangci.sarif", "core/a.todo.sarif"}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, reported, false)}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//core/..."}, Aspects: []catalog.Aspect{
		{Name: "golangci", SARIFSuffix: ".golangci.sarif"},
		{Name: "bridge:todo", SARIFSuffix: ".sarif"},
	}}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["golangci"], 1, "the short .sarif suffix must not swallow x.golangci.sarif")
	assert.Len(t, result.SARIFFiles["bridge:todo"], 1, "only the file no longer suffix matches")
}

func TestRunAnalysis_TiedSuffixesBothReceiveTheFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/a.x.sarif", `{}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"core/a.x.sarif"}, false)}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//core/..."}, Aspects: []catalog.Aspect{
		{Name: "one", SARIFSuffix: ".x.sarif"},
		{Name: "two", SARIFSuffix: ".x.sarif"},
	}}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["one"], 1)
	assert.Len(t, result.SARIFFiles["two"], 1)
}

func twoBridgesNamedTodo() runner.AnalysisConfig {
	return runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//core/..."}, Aspects: []catalog.Aspect{
		{Name: "bridge:a", Path: "//tools/a.bzl%todo", SARIFSuffix: ".a.sarif"},
		{Name: "bridge:b", Path: "//tools/b.bzl%todo", SARIFSuffix: ".b.sarif"},
	}}
}

func TestRunAnalysis_TwoBridgesWithAspectsOfTheSameNameAreToldApartBySuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/x.a.sarif", `{}`)
	writeFile(t, dir, "core/x.b.sarif", `{}`)
	hook := bepStream{dir: dir, reported: []string{"core/x.a.sarif", "core/x.b.sarif"}, aspect: "//tools/a.bzl%todo"}.hook(t)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: hook}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), twoBridgesNamedTodo())

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["bridge:a"], 1)
	assert.Equal(t, "core/x.a.sarif", result.SARIFFiles["bridge:a"][0].Name)
	require.Len(t, result.SARIFFiles["bridge:b"], 1)
	assert.Equal(t, "core/x.b.sarif", result.SARIFFiles["bridge:b"][0].Name)
}

func TestRunAnalysis_AFileThatTheAspectReportedWithoutItsSuffixIsNeverRead(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/x.json", `{}`)
	hook := bepStream{dir: dir, reported: []string{"core/x.json"}, aspect: "//tools/a.bzl%todo"}.hook(t)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: hook}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), twoBridgesNamedTodo())

	require.NoError(t, err)
	assert.Empty(t, result.SARIFFiles)
}

func TestRunAnalysis_CarriesTheReportedFileName(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.golangci.sarif", `{}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepHook(t, dir, []string{"core/core.golangci.sarif"}, false)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), analysisConfig("//core/..."))

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["golangci"], 1)
	assert.Equal(t, "core/core.golangci.sarif", result.SARIFFiles["golangci"][0].Name)
}

func TestNoBridgeSubmissionsError_NamesTheSuffix(t *testing.T) {
	err := runner.NoBridgeSubmissionsError(".todo.sarif")

	assert.Contains(t, err.Error(), `no SARIF files ending in ".todo.sarif"`)
}

func TestBuildBazelArgs_CoverageGetsItsOwnOutputDirectory(t *testing.T) {
	cov, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true}, "bep.json")
	require.NoError(t, err)
	assert.Contains(t, cov, "--platform_suffix="+"gavel-coverage")

	build, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}}, "bep.json")
	require.NoError(t, err)
	for _, arg := range build {
		assert.NotContains(t, arg, "platform_suffix")
	}
}

func TestRunAnalysis_ReadsCoverageFromTheFilesTheBuildReported(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:stale.go\nend_of_record\n")
	outDir := t.TempDir()
	first := filepath.Join(outDir, "a", "coverage.dat")
	second := filepath.Join(outDir, "b", "coverage.dat")
	empty := filepath.Join(outDir, "c", "coverage.dat")
	writeFile(t, outDir, "a/coverage.dat", "SF:a.go\nend_of_record")
	writeFile(t, outDir, "b/coverage.dat", "SF:b.go\nend_of_record\n")
	writeFile(t, outDir, "c/coverage.dat", "")
	stream := bepStream{dir: outDir, testLCOV: []string{second, first, first, empty}, testLabels: []string{"//app:b_test", "//app:a_test", "//app:a_test", "//app:c_test"}}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Equal(t, "SF:a.go\nend_of_record\nSF:b.go\nend_of_record\n", string(result.CoverageData))
	require.Len(t, fake.calls, 1)
}

func TestRunAnalysis_ReportedCoverageWithFailedTestsStaysPartial(t *testing.T) {
	outDir := t.TempDir()
	writeFile(t, outDir, "a/coverage.dat", "SF:a.go\nend_of_record\n")
	stream := bepStream{dir: outDir, testLCOV: []string{filepath.Join(outDir, "a", "coverage.dat")}}
	fake := &fakeRunner{results: []fakeResult{{Err: exitStatusError{bazelExitTestsFailed}}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Contains(t, string(result.CoverageData), "SF:a.go")
	assert.ErrorIs(t, result.CoverageWarning, runner.ErrCoverageTestsFailed)
}

func lcovFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	writeFile(t, dir, name, content)
	return filepath.Join(dir, name)
}

func TestRunAnalysis_FailedTestsWithPartialCoverageKeepTheDataAndSayTestsFailed(t *testing.T) {
	outDir := t.TempDir()
	stream := bepStream{dir: outDir, testLCOV: []string{lcovFile(t, outDir, "ok/coverage.dat", "SF:a.ts\nDA:1,1\nend_of_record\n")}}
	fake := &fakeRunner{results: []fakeResult{{Err: exitStatusError{bazelExitTestsFailed}}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//apps/web/..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Contains(t, string(result.CoverageData), "SF:a.ts")
	assert.ErrorIs(t, result.CoverageWarning, runner.ErrCoverageTestsFailed)
}

func TestRunAnalysis_PartialCoverageWithABuildFailureIsAnIncompleteTestRun(t *testing.T) {
	outDir := t.TempDir()
	stream := bepStream{dir: outDir, testLCOV: []string{lcovFile(t, outDir, "ok/coverage.dat", "SF:a.ts\nDA:1,1\nend_of_record\n")}}
	fake := &fakeRunner{results: []fakeResult{{Err: exitStatusError{1}}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//apps/web/..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Equal(t, runner.TestsIncomplete, result.Tests)
	assert.Contains(t, string(result.CoverageData), "SF:a.ts")
}

func TestRunAnalysis_OldCoverageOnDiskIsNotCoverageWhenThisRunReportedNoTest(t *testing.T) {
	cases := map[string]struct {
		runErr  error
		warning error
	}{
		"no tests found": {exitStatusError{bazelExitNoTestsFound}, runner.ErrCoverageNoTests},
		"tests failed":   {exitStatusError{bazelExitTestsFailed}, runner.ErrCoverageTestsFailed},
		"clean exit":     {nil, nil},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:old.go\nDA:1,1\nend_of_record\n")
			fake := &fakeRunner{results: []fakeResult{{Err: scenario.runErr}}, runHook: emptyBEP(t)}

			result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

			require.NoError(t, err)
			assert.Nil(t, result.CoverageData)
			if scenario.warning == nil {
				require.NoError(t, result.CoverageWarning)
			} else {
				require.ErrorIs(t, result.CoverageWarning, scenario.warning)
			}
			require.Len(t, fake.calls, 1, "no bazel info nor any other command to look for files")
		})
	}
}

func TestRunAnalysis_OnlyTheTestsOfThisRunCountEvenWhenAnotherOneLeftFilesOnDisk(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/third_test", "SF:third.go\nDA:1,1\nend_of_record\n")
	outDir := t.TempDir()
	stream := bepStream{dir: outDir, testLCOV: []string{
		lcovFile(t, outDir, "a/coverage.dat", "SF:a.go\nend_of_record\n"),
		lcovFile(t, outDir, "b/coverage.dat", "SF:b.go\nend_of_record\n"),
	}, testLabels: []string{"//app:a_test", "//app:b_test"}}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Equal(t, "SF:a.go\nend_of_record\nSF:b.go\nend_of_record\n", string(result.CoverageData))
}

func TestRunAnalysis_ARemoteLCOVIsReadFromTheTestlogsOfItsLabelAndOnlyThose(t *testing.T) {
	workspace := t.TempDir()
	testlogs := filepath.Join(workspace, "bazel-testlogs")
	createCoverageFile(t, testlogs, "app/app_test", "SF:app.go\nend_of_record\n")
	createCoverageFile(t, testlogs, "lib/sub/lib_test", "SF:lib.go\nend_of_record\n")
	createCoverageFile(t, testlogs, "other/other_test", "SF:other.go\nend_of_record\n")
	stream := bepStream{dir: t.TempDir(), testLCOV: []string{"x", "y"}, testLabels: []string{"//app:app_test", "//lib/sub:lib_test"}, lcovRemote: true}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Equal(t, "SF:app.go\nend_of_record\nSF:lib.go\nend_of_record\n", string(result.CoverageData))
	assert.NoError(t, result.CoverageWarning)
}

func TestRunAnalysis_ARemoteLCOVThatIsNotOnDiskMeansNoCoverageAtAll(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:app.go\nend_of_record\n")
	stream := bepStream{dir: t.TempDir(), testLCOV: []string{"x", "y"}, testLabels: []string{"//app:app_test", "//lib:lib_test"}, lcovRemote: true}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}

	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.Contains(t, result.CoverageWarning.Error(), "//lib:lib_test")
	require.NotErrorIs(t, result.CoverageWarning, runner.ErrCoverageTestsFailed)
	require.NotErrorIs(t, result.CoverageWarning, runner.ErrCoverageNoTests)
}

func TestCollectCoverage_AnUnreadableStreamMeansNoCoverageAndSaysWhy(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:old.go\nend_of_record\n")

	for name, hook := range map[string]func(string, []string){
		"missing": nil,
		"garbled": func(_ string, args []string) {
			for _, arg := range args {
				if value, ok := strings.CutPrefix(arg, "--build_event_json_file="); ok {
					require.NoError(t, os.WriteFile(value, []byte("{not json\n"), 0o600))
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRunner{results: []fakeResult{{}}, runHook: hook}

			result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})

			assert.Nil(t, result)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "build event")
		})
	}
}

func runWithTestResults(t *testing.T, workspace string, results ...testResultSpec) *runner.AnalysisResult {
	t.Helper()
	stream := bepStream{dir: t.TempDir(), testResults: results}
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: stream.hook(t)}
	result, err := bazelOf(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: workspace, Targets: []string{"//..."}, IncludeCoverage: true})
	require.NoError(t, err)
	return result
}

func TestRunAnalysis_EveryShardOfATestCounts(t *testing.T) {
	outDir := t.TempDir()
	first := lcovFile(t, outDir, "s1/coverage.dat", "SF:a.go\nend_of_record\n")
	second := lcovFile(t, outDir, "s2/coverage.dat", "SF:b.go\nend_of_record\n")

	result := runWithTestResults(t, t.TempDir(),
		testResultSpec{label: "//app:app_test", run: 1, shard: 2, attempt: 1, lcov: second},
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 1, lcov: first})

	assert.Equal(t, "SF:a.go\nend_of_record\nSF:b.go\nend_of_record\n", string(result.CoverageData))
}

func TestRunAnalysis_ThePassedAttemptReplacesTheFailedOneOfTheSameShard(t *testing.T) {
	outDir := t.TempDir()
	failed := lcovFile(t, outDir, "attempt1/coverage.dat", "SF:failed.go\nend_of_record\n")
	passed := lcovFile(t, outDir, "coverage.dat", "SF:passed.go\nend_of_record\n")

	result := runWithTestResults(t, t.TempDir(),
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 1, lcov: failed},
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 2, lcov: passed})

	assert.Equal(t, "SF:passed.go\nend_of_record\n", string(result.CoverageData))
}

func TestRunAnalysis_ASameFileReportedTwiceCountsOnce(t *testing.T) {
	outDir := t.TempDir()
	file := lcovFile(t, outDir, "coverage.dat", "SF:a.go\nend_of_record\n")

	result := runWithTestResults(t, t.TempDir(),
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 1, lcov: file},
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 1, lcov: file})

	assert.Equal(t, "SF:a.go\nend_of_record\n", string(result.CoverageData))
}

func TestRunAnalysis_RemoteLCOVsLiveInTheFolderOfTheirRunAndShard(t *testing.T) {
	cases := map[string]struct {
		runs, shards int
		folders      []string
	}{
		"plain":           {1, 1, []string{""}},
		"shards":          {1, 2, []string{"shard_1_of_2", "shard_2_of_2"}},
		"runs":            {2, 1, []string{"run_1_of_2", "run_2_of_2"}},
		"runs and shards": {2, 2, []string{"shard_1_of_2_run_1_of_2", "shard_2_of_2_run_1_of_2", "shard_1_of_2_run_2_of_2", "shard_2_of_2_run_2_of_2"}},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := t.TempDir()
			testlogs := filepath.Join(workspace, "bazel-testlogs")
			var results []testResultSpec
			var want string
			for run := 1; run <= scenario.runs; run++ {
				for shard := 1; shard <= scenario.shards; shard++ {
					folder := scenario.folders[(run-1)*scenario.shards+shard-1]
					content := fmt.Sprintf("SF:r%ds%d.go\nend_of_record\n", run, shard)
					createCoverageFile(t, testlogs, filepath.Join("app", "app_test", folder), content)
					results = append(results, testResultSpec{label: "//app:app_test", run: run, shard: shard, attempt: 1, remote: true})
					want += content
				}
			}

			result := runWithTestResults(t, workspace, results...)

			assert.Len(t, strings.Split(strings.TrimSpace(string(result.CoverageData)), "\n"), 2*len(results))
			for _, line := range strings.Split(want, "\n") {
				assert.Contains(t, string(result.CoverageData), line)
			}
			assert.NoError(t, result.CoverageWarning)
		})
	}
}

func TestRunAnalysis_ARemoteShardThatIsNotOnDiskMeansNoCoverageAtAll(t *testing.T) {
	workspace := t.TempDir()
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test/shard_1_of_2", "SF:a.go\nend_of_record\n")
	createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:merged.go\nend_of_record\n")

	result := runWithTestResults(t, workspace,
		testResultSpec{label: "//app:app_test", run: 1, shard: 1, attempt: 1, remote: true},
		testResultSpec{label: "//app:app_test", run: 1, shard: 2, attempt: 1, remote: true})

	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.Contains(t, result.CoverageWarning.Error(), "//app:app_test")
}

func TestRunAnalysis_CanonicalLabelsOfTheMainRepositoryAreReadFromItsFolder(t *testing.T) {
	for _, label := range []string{"//app:app_test", "@//app:app_test", "@@//app:app_test"} {
		t.Run(label, func(t *testing.T) {
			workspace := t.TempDir()
			createCoverageFile(t, filepath.Join(workspace, "bazel-testlogs"), "app/app_test", "SF:a.go\nend_of_record\n")

			result := runWithTestResults(t, workspace, testResultSpec{label: label, run: 1, shard: 1, attempt: 1, remote: true})

			assert.Equal(t, "SF:a.go\nend_of_record\n", string(result.CoverageData))
		})
	}
}

func TestRunAnalysis_ATestOfAnExternalRepositoryIsNeverReadFromTheMainRepositoryFolders(t *testing.T) {
	for _, label := range []string{"@@repo//pkg:t", "@repo//pkg:t", "@@repo+//pkg:t"} {
		t.Run(label, func(t *testing.T) {
			workspace := t.TempDir()
			testlogs := filepath.Join(workspace, "bazel-testlogs")
			createCoverageFile(t, testlogs, "pkg/t", "SF:wrong.go\nend_of_record\n")
			createCoverageFile(t, testlogs, "repo/pkg/t", "SF:wrong.go\nend_of_record\n")
			createCoverageFile(t, testlogs, "@repo/pkg/t", "SF:wrong.go\nend_of_record\n")

			result := runWithTestResults(t, workspace, testResultSpec{label: label, run: 1, shard: 1, attempt: 1, remote: true})

			assert.Nil(t, result.CoverageData)
			require.Error(t, result.CoverageWarning)
			assert.Contains(t, result.CoverageWarning.Error(), label)
		})
	}
}

func TestRunAnalysis_ARunCutWhenSomeTargetsHadReportedIsNeverJudged(t *testing.T) {
	cases := map[string]struct {
		timedOut bool
		reason   string
	}{
		"the time allowed ran out": {timedOut: true, reason: "the time allowed for the run (--timeout) ran out while bazel was working"},
		"interrupted":              {reason: "the run was interrupted while bazel was working"},
	}
	for name, each := range cases {
		for _, coverage := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s with coverage %t", name, coverage), func(t *testing.T) {
				dir := t.TempDir()
				writeFile(t, dir, "core/core.golangci.sarif", `{"runs":[]}`)
				ctx, cancel := context.WithCancel(t.Context())
				if each.timedOut {
					cancel()
					ctx, cancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
				}
				defer cancel()
				stream := bepHook(t, dir, []string{"core/core.golangci.sarif"}, false)
				fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("INFO: Elapsed time"), Err: errors.New("signal: killed")}}, runHook: func(dir string, args []string) {
					stream(dir, args)
					cancel()
				}}
				config := analysisConfig("//core/...")
				config.IncludeCoverage = coverage

				result, err := bazelOf(fake).RunAnalysis(ctx, config)

				assert.Nil(t, result)
				var failed runner.RunFailedError
				require.ErrorAs(t, err, &failed)
				assert.True(t, failed.OfTheWorkspace())
				assert.Equal(t, each.reason, failed.Reason)
			})
		}
	}
}

func TestSARIFReportsFromResult_CarryTheTargetsThatReportedThem(t *testing.T) {
	result := &runner.AnalysisResult{SARIFFiles: map[string][]runner.SARIFFile{
		"clippy": {{Name: "a.sarif", Data: []byte("{}"), Labels: []string{"//a:a"}}, {Name: "b.sarif", Data: []byte("{}"), Labels: []string{"//b:b"}}},
	}}

	reports := runner.SARIFReportsFromResult(result, []catalog.Aspect{{Name: "clippy"}})

	require.Len(t, reports, 2)
	assert.Equal(t, []string{"//a:a"}, reports[0].Labels)
	assert.Equal(t, []string{"//b:b"}, reports[1].Labels)
}
