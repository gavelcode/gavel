package runner_test

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func printedReport(dir string) []byte {
	return []byte("INFO: Analyzed 3 targets\nINFO: LCOV coverage report is located at " + filepath.Join(dir, "_coverage_report.dat") + "\nINFO: Build completed successfully\n")
}

func writeReports(t *testing.T, dir, baseline, combined string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "_baseline_report.dat"), []byte(baseline), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "_coverage_report.dat"), []byte(combined), 0o600))
}

func coverageRunWithBaselineReport(t *testing.T, stderr []byte, log *slog.Logger) (*runner.AnalysisResult, error) {
	t.Helper()
	outDir := t.TempDir()
	stream := bepStream{dir: outDir, testLCOV: []string{lcovFile(t, outDir, "a/coverage.dat", "SF:tested.go\nDA:1,1\nend_of_record\n")}}
	fake := &fakeRunner{results: []fakeResult{{Stderr: stderr}}, runHook: stream.hook(t), printsNoReport: true}
	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}, IncludeCoverage: true, Log: log})
	if err != nil {
		return nil, fmt.Errorf("run the coverage analysis: %w", err)
	}
	return result, nil
}

func TestBuildBazelArgs_CoverageAsksForTheLCOVReportThatListsEveryInstrumentedFile(t *testing.T) {
	cov, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true}, "bep.json")
	require.NoError(t, err)
	assert.Contains(t, cov, "--combined_report=lcov")
	assert.Less(t, indexOf(cov, "--combined_report=lcov"), indexOf(cov, "--"))

	build, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}}, "bep.json")
	require.NoError(t, err)
	for _, arg := range build {
		assert.NotContains(t, arg, "combined_report")
	}
}

func TestBuildBazelArgs_CoverageShowsTheInfoLinesAfterEveryConfigThatMayHideThem(t *testing.T) {
	cov, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}, IncludeCoverage: true, BazelConfigs: []string{"ci", "remote"}}, "bep.json")
	require.NoError(t, err)
	filter := indexOf(cov, "--ui_event_filters=+info")
	require.GreaterOrEqual(t, filter, 0)
	assert.Greater(t, filter, indexOf(cov, "--config=remote"))
	assert.Less(t, filter, indexOf(cov, "--"))

	build, err := bazelArgs(runner.AnalysisConfig{Targets: []string{"//..."}}, "bep.json")
	require.NoError(t, err)
	for _, arg := range build {
		assert.NotContains(t, arg, "ui_event_filters")
	}
}

func TestRunAnalysis_ACoveredPackageAndAnUntestedOneBothAreInTheCoverage(t *testing.T) {
	dir := t.TempDir()
	writeReports(t, dir, "SF:tested.go\nend_of_record\nSF:untested.go\nend_of_record\n", "SF:combined.go\nDA:1,1\nend_of_record\n")

	result, err := coverageRunWithBaselineReport(t, printedReport(dir), nil)

	require.NoError(t, err)
	require.NoError(t, result.CoverageWarning)
	data := string(result.CoverageData)
	assert.Contains(t, data, "SF:tested.go\nDA:1,1\nend_of_record\n")
	assert.Contains(t, data, "SF:untested.go\nend_of_record\n")
	assert.NotContains(t, data, "combined.go", "the lines come from each test, not from the combined report")
}

func TestRunAnalysis_AReportThatIsNotNamedByThisRunIsNotRead(t *testing.T) {
	writeReports(t, filepath.Join(t.TempDir(), "_coverage"), "SF:stale.go\nend_of_record\n", "SF:stale.go\nend_of_record\n")

	result, err := coverageRunWithBaselineReport(t, []byte("INFO: Build completed successfully\n"), nil)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.Contains(t, result.CoverageWarning.Error(), "LCOV coverage report")
	assert.NotContains(t, result.CoverageWarning.Error(), "stale.go")
}

func TestRunAnalysis_ARunThatPrintsNoReportIsNotMeasuredEvenWithoutALogger(t *testing.T) {
	result, err := coverageRunWithBaselineReport(t, nil, nil)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
}

func TestRunAnalysis_APrintedReportThatCannotBeReadIsAnErrorThatNamesIt(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")

	result, err := coverageRunWithBaselineReport(t, printedReport(gone), nil)

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	require.Error(t, result.CoverageWarning)
	assert.Contains(t, result.CoverageWarning.Error(), filepath.Join(gone, "_baseline_report.dat"))
}

func TestRunAnalysis_TheLastReportThisRunPrintedIsTheOneThatCounts(t *testing.T) {
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")
	writeReports(t, first, "SF:first.go\nend_of_record\n", "")
	writeReports(t, second, "SF:second.go\nend_of_record", "")
	stderr := append(printedReport(first), printedReport(second)...)

	result, err := coverageRunWithBaselineReport(t, stderr, nil)

	require.NoError(t, err)
	assert.Contains(t, string(result.CoverageData), "SF:second.go\nend_of_record\n")
	assert.NotContains(t, string(result.CoverageData), "first.go")
}

func TestRunAnalysis_WithoutTestsThatRanThereIsNoCoverageEvenIfAReportWasPrinted(t *testing.T) {
	dir := t.TempDir()
	writeReports(t, dir, "SF:untested.go\nend_of_record\n", "")
	fake := &fakeRunner{results: []fakeResult{{Stderr: printedReport(dir), Err: exitStatusError{bazelExitNoTestsFound}}}, runHook: emptyBEP(t)}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), runner.AnalysisConfig{Workspace: t.TempDir(), Targets: []string{"//..."}, IncludeCoverage: true})

	require.NoError(t, err)
	assert.Nil(t, result.CoverageData)
	assert.ErrorIs(t, result.CoverageWarning, runner.ErrCoverageNoTests)
}
