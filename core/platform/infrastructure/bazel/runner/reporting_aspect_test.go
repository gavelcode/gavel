package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func bepOfAspects(t *testing.T, dir string, reportedBy map[string][]string) func(string, []string) {
	t.Helper()
	return func(_ string, args []string) {
		var bepPath string
		for _, arg := range args {
			if value, ok := strings.CutPrefix(arg, "--build_event_json_file="); ok {
				bepPath = value
			}
		}
		require.NotEmpty(t, bepPath)
		lines := make([]string, 0, 2*len(reportedBy))
		index := 0
		for aspect, names := range reportedBy {
			setID := string(rune('a' + index))
			index++
			files := make([]map[string]any, 0, len(names))
			for _, name := range names {
				files = append(files, map[string]any{"name": name, "uri": "file://" + filepath.Join(dir, name)})
			}
			lines = append(lines,
				mustJSON(t, map[string]any{"id": map[string]any{"namedSet": map[string]any{"id": setID}}, "namedSetOfFiles": map[string]any{"files": files}}),
				mustJSON(t, map[string]any{
					"id": map[string]any{"targetCompleted": map[string]any{"label": "//app:app", "aspect": "@@gavel_tools+//:aspects.bzl%" + aspect}},
					"completed": map[string]any{"success": true, "outputGroup": []map[string]any{
						{"name": "gavel_submissions", "fileSets": []map[string]any{{"id": setID}}},
					}},
				}),
			)
		}
		writeFile(t, filepath.Dir(bepPath), filepath.Base(bepPath), strings.Join(lines, "\n")+"\n")
	}
}

func archtestsOfTwoLanguages() []catalog.Aspect {
	return []catalog.Aspect{
		{Name: "go_archtest_submission_aspect", SARIFSuffix: ".archtest.sarif"},
		{Name: "typescript_archtest_submission_aspect", SARIFSuffix: ".archtest.sarif"},
	}
}

func TestRunAnalysis_AReportBelongsToTheAspectThatReportedItAndNotToEveryAspectOfItsSuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.archtest.sarif", `{"go":true}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"go_archtest_submission_aspect": {"core/core.archtest.sarif"},
	})}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.Empty(t, result.SARIFFiles["typescript_archtest_submission_aspect"])
	assert.Equal(t, []string{"typescript_archtest_submission_aspect"}, runner.ToolsWithoutSubmissions(result, config.Aspects))
}

func TestRunAnalysis_EveryAspectKeepsTheReportsItMade(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.archtest.sarif", `{"go":true}`)
	writeFile(t, dir, "web/web.archtest.sarif", `{"ts":true}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"go_archtest_submission_aspect":         {"core/core.archtest.sarif"},
		"typescript_archtest_submission_aspect": {"web/web.archtest.sarif"},
	})}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.JSONEq(t, `{"go":true}`, string(result.SARIFFiles["go_archtest_submission_aspect"][0].Data))
	require.Len(t, result.SARIFFiles["typescript_archtest_submission_aspect"], 1)
	assert.JSONEq(t, `{"ts":true}`, string(result.SARIFFiles["typescript_archtest_submission_aspect"][0].Data))
}

func TestRunAnalysis_AReportOfAnAspectNoSelectedAspectHasTheNameOfFallsBackToItsSuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.archtest.sarif", `{}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"some_other_aspect": {"core/core.archtest.sarif"},
	})}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.Len(t, result.SARIFFiles["typescript_archtest_submission_aspect"], 1)
}

func bridgeAspect(label string) catalog.Aspect {
	_, name, _ := strings.Cut(label, "%")
	return catalog.Aspect{Name: "bridge:" + name, Path: label, SARIFSuffix: ".todo.sarif"}
}

func TestRunAnalysis_TwoBridgesWithTheSameSuffixKeepEachItsOwnReports(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/a.todo.sarif", `{"bridge":"first"}`)
	writeFile(t, dir, "app/b.todo.sarif", `{"bridge":"second"}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"first":  {"app/a.todo.sarif"},
		"second": {"app/b.todo.sarif"},
	})}
	first, second := bridgeAspect("//tools:first.bzl%first"), bridgeAspect("//tools:second.bzl%second")
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: []catalog.Aspect{first, second}}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles[first.Name], 1)
	assert.JSONEq(t, `{"bridge":"first"}`, string(result.SARIFFiles[first.Name][0].Data))
	require.Len(t, result.SARIFFiles[second.Name], 1)
	assert.JSONEq(t, `{"bridge":"second"}`, string(result.SARIFFiles[second.Name][0].Data))
}

func TestRunAnalysis_ABridgeWithTheSuffixOfACatalogToolDoesNotTakeItsReports(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.archtest.sarif", `{"catalog":true}`)
	writeFile(t, dir, "core/todo.archtest.sarif", `{"bridge":true}`)
	bridge := bridgeAspect("//tools:todo.bzl%todo")
	bridge.SARIFSuffix = ".archtest.sarif"
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"go_archtest_submission_aspect": {"core/core.archtest.sarif"},
		"todo":                          {"core/todo.archtest.sarif"},
	})}
	config := runner.AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: append(archtestsOfTwoLanguages()[:1], bridge)}

	result, err := runner.NewBazel(fake).RunAnalysis(t.Context(), config)

	require.NoError(t, err)
	require.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.JSONEq(t, `{"catalog":true}`, string(result.SARIFFiles["go_archtest_submission_aspect"][0].Data))
	require.Len(t, result.SARIFFiles[bridge.Name], 1)
	assert.JSONEq(t, `{"bridge":true}`, string(result.SARIFFiles[bridge.Name][0].Data))
}

func TestRunBridge_KeepsOnlyTheFilesTheAspectWroteWhenTheEventsNameThem(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app/a.todo.sarif", `{"by":"todo_gavel"}`)
	writeFile(t, dir, "app/b.todo.sarif", `{"by":"another"}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"todo_gavel": {"app/a.todo.sarif"},
		"another":    {"app/b.todo.sarif"},
	})}

	result, err := runner.NewBazel(fake).RunBridge(t.Context(), bridgeConfig())

	require.NoError(t, err)
	require.Len(t, result.Files, 1)
	assert.JSONEq(t, `{"by":"todo_gavel"}`, string(result.Files[0].Data))
}
