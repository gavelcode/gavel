package console_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/judgeworkspacetest"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/console"
)

type failWriter struct{}

func (f failWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("write failed")
}

type countFailWriter struct {
	n   int
	max int
}

func (w *countFailWriter) Write(p []byte) (int, error) {
	if w.n >= w.max {
		return 0, errors.New("write failed")
	}
	w.n++
	return len(p), nil
}

func covered(path string) []evidencedto.FileCoverage {
	return []evidencedto.FileCoverage{{FilePath: path, Covered: []int{1}}}
}

func emitResults(writer io.Writer, results []judgeworkspace.ProjectResult, skipped []judgeworkspace.SkippedProject, mode console.Mode, startedAt time.Time) error {
	if err := console.NewProgress(nil, writer, io.Discard, mode, false).Judged(judgeworkspace.Result{Projects: results, Skipped: skipped, StartedAt: startedAt}); err != nil {
		return fmt.Errorf("judged: %w", err)
	}
	return nil
}

func emitSARIF(writer io.Writer, results []judgeworkspace.ProjectResult, mode console.Mode) error {
	if err := console.Closing(writer, results, mode, time.Now()); err != nil {
		return fmt.Errorf("closing: %w", err)
	}
	return nil
}

func emitLCOV(writer io.Writer, results []judgeworkspace.ProjectResult, mode console.Mode) error {
	if err := console.Closing(writer, results, mode, time.Now()); err != nil {
		return fmt.Errorf("closing: %w", err)
	}
	return nil
}

func TestEmitResults_ATargetFileThatNoAnalyzerLooksAtIsNotSaidAsClean(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", TargetFile: "docs/notes.md"}}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	assert.Contains(t, out.String(), "No analyzer of core looks at docs/notes.md")
}

func TestEmitResults_ATargetFileThatSomeAnalyzerLookedAtSaysNothingAboutIt(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", TargetFile: "main.go", ReportedTools: []string{"golangci-lint"}}}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	assert.NotContains(t, out.String(), "No analyzer")
}

func TestEmitResults_AWholeProjectRunThatNoAnalyzerReportedOnIsNotSaidAsClean(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass"}}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	assert.Contains(t, out.String(), "No analyzer looked for findings in core: 0 findings does not mean that the code is clean")
}

func TestEmitResults_AWholeProjectRunThatAnAnalyzerReportedOnSaysNothingAboutIt(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", ReportedTools: []string{"golangci-lint"}}}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	assert.NotContains(t, out.String(), "No analyzer")
}

func TestEmitResults_EveryNoteOfEveryProjectIsPrintedWhateverTheOutputAsksFor(t *testing.T) {
	projects := judgeworkspacetest.ProjectsWithEveryNote(t)
	for name, opts := range map[string]console.Mode{"full": {}, "summary": {Summary: true}} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer

			require.NoError(t, emitResults(&out, projects, nil, opts, time.Now()))

			for _, text := range judgeworkspacetest.EveryNoteText(projects) {
				assert.Contains(t, out.String(), text)
			}
		})
	}
}

func TestEmitResults_TheNotesComeBeforeTheVerdictTheyQualify(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", Newness: judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline}, ReportedTools: []string{"revive"}}}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	assert.Less(t, strings.Index(out.String(), "No baseline to compare with"), strings.Index(out.String(), "VERDICT: PASS"))
}

func TestEmitResults_TextWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 0}, results, nil, opts, time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestEmitResults_RulingsWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{
			Name:    "core",
			Verdict: "pass",
			Rulings: []finalize.RulingView{
				{Subtype: "code_quality", Passed: true, Detail: "ok"},
			},
		},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestEmitResults_FirstRunHintWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", FirstRun: true},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_JudgedByServerWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", JudgedBy: judgeworkspace.JudgedByServer, ServerURL: "https://gavel.example"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_BuildWarningWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", BuildWarning: "partial failure"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitSARIF_WriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Findings: []evidencedto.Finding{{Tool: "revive", RuleID: "r", FilePath: "a.go", Message: "m"}}},
	}
	opts := console.Mode{SARIFPath: "/dev/null/bad/report.sarif"}

	err := emitSARIF(io.Discard, results, opts)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write SARIF output")
}

func TestEmitSARIF_ConfirmationWriteError(t *testing.T) {
	sarifDir := t.TempDir()
	sarifPath := filepath.Join(sarifDir, "report.sarif")

	results := []judgeworkspace.ProjectResult{{}}
	opts := console.Mode{SARIFPath: sarifPath, JSON: false}

	err := emitSARIF(failWriter{}, results, opts)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestEmitResults_CoverageSummaryWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 1}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_JudgeVerdictWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 2}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_SaysWhyWhatWasFixedIsNotKnown(t *testing.T) {
	for reason, project := range map[string]judgeworkspace.ProjectResult{
		"the run is over part of the project": {Name: "core", Verdict: "pass", Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 1, WhyFixedUnknown: "the run is over part of the project"}},
		"the analysis is incomplete":          {Name: "core", Verdict: "pass", Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 1, WhyFixedUnknown: "the analysis is incomplete"}},
	} {
		var out bytes.Buffer

		require.NoError(t, emitResults(&out, []judgeworkspace.ProjectResult{project}, nil, console.Mode{}, time.Now()))

		assert.Contains(t, out.String(), "("+reason+", so what was fixed is not known)")
	}
}

func TestEmitResults_DeltaSummaryWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := console.Mode{JSON: false}

	err := emitResults(&countFailWriter{max: 3}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_SummaryOmitsFindingList(t *testing.T) {
	result := judgeworkspace.ProjectResult{
		Name:    "api",
		Verdict: "fail",
		Findings: []evidencedto.Finding{
			{FilePath: "internal/foo.go", Line: 10, Severity: "error", Message: "boom", Tool: "golangci-lint", RuleID: "errcheck"},
		},
	}

	var full, summary bytes.Buffer
	require.NoError(t, emitResults(&full, []judgeworkspace.ProjectResult{result}, nil, console.Mode{}, time.Now()))
	require.NoError(t, emitResults(&summary, []judgeworkspace.ProjectResult{result}, nil, console.Mode{Summary: true}, time.Now()))

	assert.Contains(t, full.String(), "internal/foo.go", "default output lists each finding")
	assert.NotContains(t, summary.String(), "internal/foo.go", "summary omits the per-finding list")
	assert.Contains(t, summary.String(), "VERDICT", "summary still shows the verdict")
}

func TestEmitResults_ShowsTheCoverageWarningWithoutTheBuildWarning(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "web", Verdict: "fail", NoCoverageData: true, CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed}}},
	}
	var buf bytes.Buffer

	err := emitResults(&buf, results, nil, console.Mode{}, time.Now())

	require.NoError(t, err)
	out := buf.String()
	assert.Contains(t, out, "coverage is incomplete — some tests failed")
	assert.Contains(t, out, "coverage not measured")
	assert.NotContains(t, out, "verdict is unreliable")
	assert.NotContains(t, out, "0.0%")
}

func TestEmitLCOV_MergesProjectsInOrder(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")
	results := []judgeworkspace.ProjectResult{
		{CoverageByFile: covered("a.go")},
		{CoverageByFile: []evidencedto.FileCoverage{{FilePath: "b.go", Uncovered: []int{1}}}},
	}

	err := emitLCOV(io.Discard, results, console.Mode{LCOVPath: lcovPath})

	require.NoError(t, err)
	got, readErr := os.ReadFile(lcovPath)
	require.NoError(t, readErr)
	assert.Equal(t, "SF:a.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\nSF:b.go\nDA:1,0\nLF:1\nLH:0\nend_of_record\n", string(got))
}

func TestEmitLCOV_FlagUnsetWritesNothing(t *testing.T) {
	dir := t.TempDir()
	results := []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}

	err := emitLCOV(io.Discard, results, console.Mode{})

	require.NoError(t, err)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestEmitLCOV_NoCoverageDataCreatesNoFile(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")

	err := emitLCOV(io.Discard, []judgeworkspace.ProjectResult{{}, {}}, console.Mode{LCOVPath: lcovPath})

	require.NoError(t, err)
	_, statErr := os.Stat(lcovPath)
	assert.True(t, os.IsNotExist(statErr))
}

func TestEmitLCOV_PrintsConfirmation(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")
	var out strings.Builder

	err := emitLCOV(&out, []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}, console.Mode{LCOVPath: lcovPath})

	require.NoError(t, err)
	assert.Contains(t, out.String(), "LCOV report written to "+lcovPath)
}

func TestEmitLCOV_WriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}

	err := emitLCOV(io.Discard, results, console.Mode{LCOVPath: "/dev/null/bad/coverage.lcov"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write LCOV output")
}

func TestEmitResults_SaysWhichServerJudgedTheRun(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "fail", JudgedBy: judgeworkspace.JudgedByServer, ServerURL: "https://gavel.example"},
		{Name: "cli", Verdict: "pass", JudgedBy: judgeworkspace.JudgedByLocal},
	}

	require.NoError(t, emitResults(&out, results, nil, console.Mode{Summary: true}, time.Now()))

	assert.Equal(t, 1, strings.Count(out.String(), "judged by the quality gate of https://gavel.example"))
}

func TestEmitResults_AProjectThatWasNotJudgedSaysSoInsteadOfCountingNothing(t *testing.T) {
	results := []judgeworkspace.ProjectResult{{Name: "ghost", Verdict: "fail", NotJudged: "no target matches //ghost/...: check the pattern of the project in gavel.yaml"}}
	var out bytes.Buffer

	require.NoError(t, emitResults(&out, results, nil, console.Mode{}, time.Now()))

	text := out.String()
	assert.Contains(t, text, "Project ghost was not judged: no target matches //ghost/...")
	assert.Contains(t, text, "VERDICT: FAIL")
	assert.Contains(t, text, "not judged")
	assert.NotContains(t, text, "0 findings")
	assert.NotContains(t, text, "judged without a quality gate")
}

func TestEmitResults_WhenEveryProjectWasSkippedItSaysNothingWasLookedAt(t *testing.T) {
	var out bytes.Buffer

	require.NoError(t, emitResults(&out, nil, []judgeworkspace.SkippedProject{{Name: "free", Reason: "no analyzer"}}, console.Mode{}, time.Now()))

	assert.Contains(t, out.String(), "Nothing was looked at")
}
