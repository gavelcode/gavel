package runner

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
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
	config := AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runAnalysis(t.Context(), fake, config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.Empty(t, result.SARIFFiles["typescript_archtest_submission_aspect"])
	assert.Equal(t, []string{"typescript_archtest_submission_aspect"}, ToolsWithoutSubmissions(result, config.Aspects))
}

func TestRunAnalysis_EveryAspectKeepsTheReportsItMade(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "core/core.archtest.sarif", `{"go":true}`)
	writeFile(t, dir, "web/web.archtest.sarif", `{"ts":true}`)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: bepOfAspects(t, dir, map[string][]string{
		"go_archtest_submission_aspect":         {"core/core.archtest.sarif"},
		"typescript_archtest_submission_aspect": {"web/web.archtest.sarif"},
	})}
	config := AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runAnalysis(t.Context(), fake, config)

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
	config := AnalysisConfig{Workspace: "/ws", Targets: []string{"//..."}, Aspects: archtestsOfTwoLanguages()}

	result, err := runAnalysis(t.Context(), fake, config)

	require.NoError(t, err)
	assert.Len(t, result.SARIFFiles["go_archtest_submission_aspect"], 1)
	assert.Len(t, result.SARIFFiles["typescript_archtest_submission_aspect"], 1)
}

func TestReadReported_AReportBelongsToTheAspectThatReportedItAndNotToEveryAspectOfItsSuffix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/pkg.archtest.sarif", `{"go":true}`)
	reported := []reportedFile{{name: "pkg/pkg.archtest.sarif", path: filepath.Join(dir, "pkg/pkg.archtest.sarif"), aspects: []string{"go_archtest_submission_aspect"}}}

	files, err := readReported(reported, archtestsOfTwoLanguages())

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "go_archtest_submission_aspect", files[0].Tool)
}

func TestReadReported_AReportIsNamedByTheToolThatWroteItAsJudgeNamesIt(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/pkg.golangci.sarif", `{"runs":[{"tool":{"driver":{"name":"golangci-lint"}}}]}`)
	reported := []reportedFile{{name: "pkg/pkg.golangci.sarif", path: filepath.Join(dir, "pkg/pkg.golangci.sarif"), aspects: []string{"go_golangci_lint_submission_aspect"}}}
	aspects := []catalog.Aspect{{Name: "go_golangci_lint_submission_aspect", SARIFSuffix: ".golangci.sarif"}}

	files, err := readReported(reported, aspects)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "golangci-lint", files[0].Tool)
}
