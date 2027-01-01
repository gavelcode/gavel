package collectevidence_test

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

type fakeFindingsCollector struct {
	reports         []collectevidence.FindingsReport
	buildWarning    string
	unanalyzedTools []string
	err             error
}

func (f *fakeFindingsCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Reports: f.reports, BuildWarning: f.buildWarning, Unreported: f.unanalyzedTools}, f.err
}

type fakeCoverageCollector struct {
	data    []byte
	warning collectevidence.CoverageWarning
	reason  string
	tests   collectevidence.TestOutcome
	err     error
	calls   int
	options collectevidence.CoverageOptions

	buildWarning string
}

func (f *fakeCoverageCollector) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, options collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	f.calls++
	f.options = options
	return collectevidence.CoverageResult{Data: f.data, Warning: f.warning, Reason: f.reason, Tests: f.tests, BuildWarning: f.buildWarning}, f.err
}

type fakeArchCollector struct {
	evidence     *evidencedto.Evidence
	more         []evidencedto.Evidence
	docs         [][]byte
	buildWarning string
	unreported   []string
	dependencies []evidencedto.LayerDependency
	withoutThem  []string
	packages     map[string][]string
	err          error
}

func (f *fakeArchCollector) CollectViolations(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) ([]evidencedto.Evidence, collectevidence.ArchitectureRun, error) {
	var found []evidencedto.Evidence
	if f.evidence != nil {
		found = append(found, *f.evidence)
	}
	found = append(found, f.more...)
	return found, collectevidence.ArchitectureRun{SARIFDocs: f.docs, BuildWarning: f.buildWarning, Unreported: f.unreported, LayerDependencies: f.dependencies, WithoutLayerDependencies: f.withoutThem, Packages: f.packages}, f.err
}

type fakeSourceCode struct {
	executable map[string][]int
}

func (fakeSourceCode) HoldsFile(string, string) bool { return false }

func (fakeSourceCode) DeclaresItselfGenerated(_, file string) (bool, error) {
	return strings.HasSuffix(file, ".gen.go"), nil
}

func (c fakeSourceCode) ExecutableLinesOf(_, file string) ([]int, error) {
	return c.executable[file], nil
}

func (fakeSourceCode) TestLinesOf(string, string) ([]int, error) { return nil, nil }

func (fakeSourceCode) PackageOf(_, file string) (string, bool) { return path.Dir(file), true }

func (fakeSourceCode) ExecutableLines(_, _ string, lines []int) ([]int, error) { return lines, nil }

type fakeChangedLinesSource struct {
	lines map[string][]int
	err   error
}

func (f *fakeChangedLinesSource) ChangedLines(_ context.Context, _, _ string) (map[string][]int, error) {
	return f.lines, f.err
}

type capturingFindingsCollector struct {
	capturedTargets      []string
	capturedBazelConfigs []string
}

func (c *capturingFindingsCollector) CollectFindings(_ context.Context, _ string, targets []string, _ map[string][]string, bazelConfigs []string) (collectevidence.FindingsRun, error) {
	c.capturedTargets = targets
	c.capturedBazelConfigs = bazelConfigs
	return collectevidence.FindingsRun{}, nil
}

func newHandlerWith(findings *fakeFindingsCollector, opts ...collectevidence.HandlerOption) *collectevidence.Handler {
	return newHandlerWithArch(findings, &fakeArchCollector{}, opts...)
}

func newHandlerWithArch(findings *fakeFindingsCollector, arch *fakeArchCollector, opts ...collectevidence.HandlerOption) *collectevidence.Handler {
	lcovParser := lcov.NewParser()
	return collectevidence.NewHandler(
		findings, &fakeCoverageCollector{}, arch,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		opts...,
	)
}

func newHandler(findings *fakeFindingsCollector, coverage *fakeCoverageCollector, arch *fakeArchCollector) *collectevidence.Handler {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser})
	coverageHandler := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{})
	nccHandler := measurenewcode.NewHandler(fakeSourceCode{})

	return collectevidence.NewHandler(
		findings, coverage, arch,
		findingsHandler, coverageHandler,
		nccHandler,
	)
}

func TestExecute_SaysWhichToolsReportedOnTheTargets(t *testing.T) {
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{
		{Source: "golangci-lint", Data: []byte(golangciReport)},
		{Source: "golangci-lint", Data: []byte(golangciReport)},
	}}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"golangci-lint"}, result.ReportedTools)
}

func TestExecute_WithoutReportsNoToolReportedOnTheTargets(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := newHandler(&fakeFindingsCollector{unanalyzedTools: []string{"golangci-lint"}}, &fakeCoverageCollector{}, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.ReportedTools)
}

func TestExecute_FindingsOnly_QuickMode(t *testing.T) {
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{{Source: "golangci-lint", Data: []byte(golangciReport)}}}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.FindingsCount)
	require.Len(t, result.Findings, 1)
	assert.Equal(t, "errcheck", result.Findings[0].RuleID)
}

func TestExecute_QuickModeCollectsArchitectureButNotCoverage(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Len(t, result.Violations, 1)
	assert.Equal(t, 0, coverage.calls, "quick mode must not collect coverage")
	assert.False(t, result.NoCoverageData)
}

func TestExecute_PropagatesBuildWarning(t *testing.T) {
	findings := &fakeFindingsCollector{
		buildWarning: "bazel build had failures",
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_WhenTheBuildFailedNoToolIsSaidToHaveAnalysedNothing(t *testing.T) {
	findings := &fakeFindingsCollector{
		buildWarning:    "the build failed for //core:lib: core/broken.go:3:14: syntax error",
		unanalyzedTools: []string{"golangci-lint"},
	}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{unreported: []string{"archtest"}})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.UnanalyzedTools)
	for _, failed := range toolFailuresOf(result) {
		assert.NotContains(t, failed.Reason, "analysed nothing", "the reason is the build, not the targets")
		assert.NotContains(t, failed.Reason, "take it out of tooling")
	}
	assert.Equal(t, "the build failed for //core:lib: core/broken.go:3:14: syntax error", result.BuildWarning)
}

func TestExecute_PropagatesUnanalyzedTools(t *testing.T) {
	findings := &fakeFindingsCollector{
		unanalyzedTools: []string{"typescript_eslint_submission_aspect"},
	}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"typescript_eslint_submission_aspect"}, result.UnanalyzedTools)
}

func toolFailuresOf(result collectevidence.Result) []evidencedto.ToolFailure {
	var failures []evidencedto.ToolFailure
	for _, collected := range result.Evidences {
		if collected.ToolExecution != nil {
			failures = append(failures, collected.ToolExecution.Failures...)
		}
	}
	return failures
}

func TestExecute_AToolThatAnalysedNothingIsADegradedToolFailure(t *testing.T) {
	findings := &fakeFindingsCollector{
		unanalyzedTools: []string{"golangci-lint", "eslint"},
	}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	failures := toolFailuresOf(result)
	require.Len(t, failures, 2)
	assert.Equal(t, "golangci-lint", failures[0].Tool)
	assert.Equal(t, "eslint", failures[1].Tool)
	for _, failed := range failures {
		assert.True(t, failed.Degraded)
		assert.Equal(t, "analysed nothing in this project: take it out of tooling, or correct the pattern of the project", failed.Reason)
	}
	assert.Equal(t, []string{"golangci-lint", "eslint"}, result.UnanalyzedTools)
}

func TestExecute_ARunOverPartOfTheProjectDoesNotBlameTheToolsThatHadNothingToDo(t *testing.T) {
	findings := &fakeFindingsCollector{
		unanalyzedTools: []string{"golangci-lint"},
	}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true,
		collectevidence.WithScopedTargets([]string{"//core/a:a"}))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, toolFailuresOf(result))
	assert.Equal(t, []string{"golangci-lint"}, result.UnanalyzedTools)
}

func TestExecute_NoToolFailureWhenEveryToolAnalysedSomething(t *testing.T) {
	findings := &fakeFindingsCollector{}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, toolFailuresOf(result))
}

func TestExecute_NoBuildWarning_WhenCleanBuild(t *testing.T) {
	findings := &fakeFindingsCollector{}

	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.BuildWarning)
}

func TestExecute_WithCoverage(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")
	findings := &fakeFindingsCollector{}
	coverage := &fakeCoverageCollector{data: lcovData}

	handler := newHandler(findings, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.InDelta(t, 66.6, result.CovPercent, 1.0)
}

func TestExecute_WithArchitecture(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
			},
		},
	}

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Len(t, result.Violations, 1)
}

func TestExecute_ArchitectureEvidenceCarriesEveryViolationWhateverTheBaselineKnows(t *testing.T) {
	archEv := &evidencedto.Evidence{
		Subtype: "architecture",
		Architecture: &evidencedto.Architecture{
			Violations: []evidencedto.Violation{
				{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "web", TargetPkg: "domain", Message: "forbidden"},
				{Rule: "layer", SourcePkg: "ui", TargetPkg: "infra", Message: "forbidden"},
			},
		},
	}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: archEv, docs: [][]byte{[]byte("{}")}})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 3, result.ViolationsCount)
	assert.Len(t, result.Violations, 3)
	require.Len(t, architectureEvidencesOf(result), 1)
	assert.Len(t, architectureEvidencesOf(result)[0].Architecture.Violations, 3)
}

func architectureEvidencesOf(result collectevidence.Result) []evidencedto.Evidence {
	var found []evidencedto.Evidence
	for _, item := range result.Evidences {
		if item.Subtype == "architecture" {
			found = append(found, item)
		}
	}
	return found
}

func emptyArchEvidence() *evidencedto.Evidence {
	return &evidencedto.Evidence{Subtype: "architecture", Architecture: &evidencedto.Architecture{}}
}

func TestExecute_EvaluatedArchitectureWithoutViolationsStillYieldsItsEvidence(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{evidence: emptyArchEvidence()})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, architectureEvidencesOf(result), 1)
	assert.Empty(t, architectureEvidencesOf(result)[0].Architecture.Violations)
	assert.Zero(t, result.ViolationsCount)
}

func TestExecute_ArchitectureThatWasNotEvaluatedYieldsNoEvidence(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, architectureEvidencesOf(result))
	assert.Nil(t, result.Violations)
}

func TestExecute_WithScopedTargets_PassesToCollectors(t *testing.T) {
	capturing := &capturingFindingsCollector{}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		capturing, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)

	scoped := []string{"//core/domain:model", "//core/application:app"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true,
		collectevidence.WithScopedTargets(scoped),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, scoped, capturing.capturedTargets)
}

func TestExecute_WithBazelConfigs_PassesToCollectors(t *testing.T) {
	capturing := &capturingFindingsCollector{}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		capturing, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true,
		collectevidence.WithBazelConfigs([]string{"remote", "ci"}),
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"remote", "ci"}, capturing.capturedBazelConfigs)
}

func TestExecute_WithChangedLinesSource_InvokesNCC(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")
	cls := &fakeChangedLinesSource{
		lines: map[string][]int{"main.go": {1, 2, 3}},
	}

	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		collectevidence.WithChangedLinesSource(cls),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Greater(t, result.NCCPercent, 0.0)
}

func TestExecute_TheCoverageByFileIsTheOneOfTheCoverageEvidence(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.CoverageByFile, 1)
	assert.Equal(t, "main.go", result.CoverageByFile[0].FilePath)
	assert.Equal(t, []int{1, 2}, result.CoverageByFile[0].Covered)
	assert.Equal(t, []int{3}, result.CoverageByFile[0].Uncovered)
	assert.Equal(t, result.CoverageByFile, coverageEvidenceOf(result).ByFile)
}

func coverageEvidenceOf(result collectevidence.Result) *evidencedto.Coverage {
	for _, ev := range result.Evidences {
		if ev.Coverage != nil {
			return ev.Coverage
		}
	}
	return nil
}

func executeWithSources(t *testing.T, code fakeSourceCode, lcovData string, languages []string, opts ...collectevidence.CommandOption) collectevidence.Result {
	t.Helper()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(lcovData)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, code),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", languages, false, opts...)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_AFileOfTheReportWithoutLinesCountsAsNotCovered(t *testing.T) {
	code := fakeSourceCode{executable: map[string][]int{"cmd/main.go": {3, 4, 8}}}
	lcovData := "TN:\nSF:a.go\nDA:1,1\nDA:2,1\nend_of_record\nSF:cmd/main.go\nend_of_record\n"

	result := executeWithSources(t, code, lcovData, []string{"go"})

	coverage := coverageEvidenceOf(result)
	assert.Equal(t, 5, coverage.TotalLines)
	assert.Equal(t, 2, coverage.CoveredLines)
	assert.Equal(t, []string{"cmd/main.go"}, coverage.UntestedFiles)
	assert.InDelta(t, 40.0, result.CovPercent, 0.001)
	require.Len(t, result.CoverageByFile, 2)
	assert.Equal(t, []int{3, 4, 8}, result.CoverageByFile[1].Uncovered)
}

func TestExecute_TheLanguagesTheProjectDeclaresDecideWhichFilesWithoutLinesCount(t *testing.T) {
	code := fakeSourceCode{executable: map[string][]int{"x/App.java": {1, 2}}}
	lcovData := "TN:\nSF:a.go\nDA:1,1\nend_of_record\nSF:x/App.java\nend_of_record\n"

	declared := executeWithSources(t, code, lcovData, []string{"go", "java"})
	undeclared := executeWithSources(t, code, lcovData, []string{"go"})

	assert.Equal(t, 3, coverageEvidenceOf(declared).TotalLines)
	assert.Equal(t, 1, coverageEvidenceOf(undeclared).TotalLines)
}

func TestExecute_GeneratedFilesOfTheReportDoNotCount(t *testing.T) {
	lcovData := "TN:\nSF:a.go\nDA:1,1\nend_of_record\nSF:api.gen.go\nDA:1,0\nDA:2,0\nend_of_record\n"

	result := executeWithSources(t, fakeSourceCode{}, lcovData, []string{"go"})

	assert.Equal(t, 1, coverageEvidenceOf(result).TotalLines)
	assert.InDelta(t, 100.0, result.CovPercent, 0.001)
	require.Len(t, result.CoverageByFile, 1)
}

func TestExecute_NilChangedLinesSource_SkipsNCC(t *testing.T) {
	lcovData := []byte("TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n")

	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{data: lcovData}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 0.0, result.NCCPercent)
}

func TestExecute_FindingsError(t *testing.T) {
	findings := &fakeFindingsCollector{err: errors.New("build failed")}
	handler := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "findings")
}

func TestExecute_CoverageCollectorError(t *testing.T) {
	coverage := &fakeCoverageCollector{err: errors.New("coverage failed")}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

func TestExecute_ArchitectureCollectorError(t *testing.T) {
	arch := &fakeArchCollector{err: errors.New("arch failed")}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "architecture")
}

func TestExecute_NilFindingsCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		nil, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0, result.FindingsCount)
}

func TestExecute_NilCoverageCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, nil, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0.0, result.CovPercent)
}

func TestExecute_NilArchCollector(t *testing.T) {
	sarifParser := sarif.NewParser()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{}, nil,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarifParser}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
	)

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, 0, result.ViolationsCount)
}

func TestExecute_CoverageEmptyData(t *testing.T) {
	coverage := &fakeCoverageCollector{data: []byte{}}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

func TestExecute_CoverageParseError(t *testing.T) {
	malformedLCOV := []byte("TN:\nSF:main.go\nLF:notanumber\nend_of_record\n")
	coverage := &fakeCoverageCollector{data: malformedLCOV}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})

	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coverage")
}

func executeFull(t *testing.T, coverage *fakeCoverageCollector, quick bool) collectevidence.Result {
	t.Helper()
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, quick)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_CarriesTheCoverageWarningOut(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{warning: collectevidence.CoverageWarningTestsFailed}, false)

	assert.Equal(t, collectevidence.CoverageWarningTestsFailed, result.CoverageWarning)
	assert.True(t, result.NoCoverageData)
}

func TestExecute_CarriesTheCoverageWarningWhenCoverageWasStillCollected(t *testing.T) {
	lcov := []byte("TN:\nSF:main.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")

	result := executeFull(t, &fakeCoverageCollector{data: lcov, warning: collectevidence.CoverageWarningPartial}, false)

	assert.Equal(t, collectevidence.CoverageWarningPartial, result.CoverageWarning)
	assert.False(t, result.NoCoverageData)
}

func TestExecute_CarriesTheReasonWhyCoverageCouldNotBeRead(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{warning: collectevidence.CoverageWarningPartial, reason: "//pkg:lib did not build"}, false)

	assert.Equal(t, "//pkg:lib did not build", result.CoverageReason)
}

func TestExecute_WhenNoTestWasFoundTheReasonNamesTheSizesInForce(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{warning: collectevidence.CoverageWarningNoTests}, false)

	assert.Equal(t, `no test of the sizes "small,medium" was found; change them with coverage_options.test_size_filters in gavel.yaml`, result.CoverageReason)
}

func TestExecute_WhenNoTestWasFoundTheReasonNamesTheSizesAndTheTagsInForce(t *testing.T) {
	coverage := &fakeCoverageCollector{warning: collectevidence.CoverageWarningNoTests}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{TestSizeFilters: "large", TestTagFilters: "-slow"}))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, `no test of the sizes "large" with the tags "-slow" was found; change them with coverage_options.test_size_filters and coverage_options.test_tag_filters in gavel.yaml`, result.CoverageReason)
}

func TestExecute_TheReasonTheCollectorGaveIsNotReplacedWhenNoTestWasFound(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{warning: collectevidence.CoverageWarningNoTests, reason: "from the adapter"}, false)

	assert.Equal(t, "from the adapter", result.CoverageReason)
}

func TestExecute_ACoverageReportWithNoLineToCountIsNotAMeasure(t *testing.T) {
	lcov := []byte("TN:\nend_of_record\n")

	result := executeFull(t, &fakeCoverageCollector{data: lcov}, false)

	assert.True(t, result.CoverageEmpty)
	assert.False(t, result.NoCoverageData, "what is sent to the gate does not change")
}

func TestExecute_ACoverageReportWithLinesIsMeasured(t *testing.T) {
	lcov := []byte("TN:\nSF:main.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")

	result := executeFull(t, &fakeCoverageCollector{data: lcov}, false)

	assert.False(t, result.CoverageEmpty)
}

func TestExecute_NoCoverageDataIsNotSetWhenCoverageIsSkipped(t *testing.T) {
	assert.False(t, executeFull(t, &fakeCoverageCollector{}, true).NoCoverageData)
}

func TestExecute_NoCoverageDataWhenTheRunProducedNone(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{}, false)

	assert.True(t, result.NoCoverageData)
	assert.Equal(t, collectevidence.CoverageWarningNone, result.CoverageWarning)
}

func TestExecute_CarriesTheTestOutcomeOfTheCoverageRun(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{tests: collectevidence.TestsFailed}, false)

	assert.Equal(t, collectevidence.TestsFailed, result.Tests)
}

func TestExecute_CarriesAnIncompleteTestRun(t *testing.T) {
	result := executeFull(t, &fakeCoverageCollector{tests: collectevidence.TestsIncomplete}, false)

	assert.Equal(t, collectevidence.TestsIncomplete, result.Tests)
}

const nccLCOV = "TN:\nSF:main.go\nDA:1,1\nDA:2,1\nDA:3,0\nLF:3\nLH:2\nend_of_record\n"

func executeWithChangedLines(t *testing.T, cls *fakeChangedLinesSource) (collectevidence.Result, error) {
	t.Helper()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		collectevidence.WithChangedLinesSource(cls),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	if err != nil {
		return collectevidence.Result{}, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestExecute_RecordsThatNewCodeWasNotMeasuredWhenChangedLinesFail(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: errors.New("no base")})

	require.NoError(t, err)
	assert.True(t, result.NewCodeUnmeasured)
	assert.Zero(t, result.NCCPercent)
}

type missingBranchError struct{}

func (missingBranchError) Error() string { return "no common history with main" }

func (missingBranchError) BranchNotFound() bool { return true }

func TestExecute_SaysWhyTheChangedLinesAreUnknownWhenTheBranchIsNotThere(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: missingBranchError{}})

	require.NoError(t, err)
	assert.True(t, result.NewCodeUnmeasured)
	assert.True(t, result.NewCodeBranchMissing)
	assert.Equal(t, "no common history with main", result.NewCodeReason)
}

func TestExecute_SaysWhyTheChangedLinesAreUnknownWhenGitOrTheDiskRefuse(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: errors.New("git show-ref: fatal: detected dubious ownership")})

	require.NoError(t, err)
	assert.True(t, result.NewCodeUnmeasured)
	assert.False(t, result.NewCodeBranchMissing)
	assert.Equal(t, "git show-ref: fatal: detected dubious ownership", result.NewCodeReason)
}

func TestExecute_NewCodeIsMeasuredWhenChangedLinesAreKnown(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{"main.go": {1, 2, 3}}})

	require.NoError(t, err)
	assert.False(t, result.NewCodeUnmeasured)
}

func TestExecute_NoChangedLinesIsNotAnUnmeasuredNewCode(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{}})

	require.NoError(t, err)
	assert.False(t, result.NewCodeUnmeasured)
}

func newCodeEvidenceOf(result collectevidence.Result) *evidencedto.NewCodeCoverage {
	for _, evidence := range result.Evidences {
		if evidence.NewCodeCoverage != nil {
			return evidence.NewCodeCoverage
		}
	}
	return nil
}

func TestExecute_NoChangedLinesYieldsNewCodeCoverageEvidenceWithNothingCoverable(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{lines: map[string][]int{}})

	require.NoError(t, err)
	measured := newCodeEvidenceOf(result)
	require.NotNil(t, measured)
	assert.Zero(t, measured.CoverableLines)
	assert.Zero(t, measured.CoveredLines)
}

func TestExecute_UnknownChangedLinesYieldNoNewCodeCoverageEvidence(t *testing.T) {
	result, err := executeWithChangedLines(t, &fakeChangedLinesSource{err: errors.New("no base")})

	require.NoError(t, err)
	assert.Nil(t, newCodeEvidenceOf(result))
}

func TestExecute_QuickRunDoesNotLookForChangedLines(t *testing.T) {
	handler := newHandlerWith(&fakeFindingsCollector{}, collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{err: errors.New("no base")}))
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, result.NewCodeUnmeasured)
}

const failedBuildReason = "the build failed, so what did not build was not analysed"

func executeCatalogRun(t *testing.T, findings *fakeFindingsCollector, arch *fakeArchCollector) collectevidence.Result {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)
	result, err := newHandler(findings, &fakeCoverageCollector{}, arch).Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result
}

func TestExecute_AFailedBuildOfTheFindingsRunIsAHardToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{buildWarning: "bazel build had failures"}, &fakeArchCollector{})

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	assert.Equal(t, []evidencedto.ToolFailure{{Tool: "bazel", Reason: failedBuildReason, Degraded: false, Provenance: "catalog"}}, failures)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_AFailedBuildOfTheArchitectureRunIsAHardToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{}, &fakeArchCollector{buildWarning: "bazel build had failures"})

	failures := evidencedto.ExtractToolFailures(result.Evidences)
	require.Len(t, failures, 1)
	assert.Equal(t, "bazel", failures[0].Tool)
	assert.Equal(t, failedBuildReason, failures[0].Reason)
	assert.False(t, failures[0].Degraded)
	assert.Equal(t, "bazel build had failures", result.BuildWarning)
}

func TestExecute_AFileArchtestCouldNotAnalyseIsAHardToolFailure(t *testing.T) {
	broken := []byte(`{"runs":[{"tool":{"driver":{"name":"gavel-archtest"}},"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"level":"error","message":{"text":"could not analyze core/a.go: ambiguous layer"}}]}],"results":[]}]}`)
	clean := []byte(`{"runs":[{"tool":{"driver":{"name":"gavel-archtest"}},"invocations":[{"executionSuccessful":true}],"results":[]}]}`)
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), docs: [][]byte{clean, broken}}
	handler := newHandlerWithArch(&fakeFindingsCollector{}, arch, collectevidence.WithToolExecutionParser(sarif.NewParser()))
	for _, quick := range []bool{true, false} {
		cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, quick)
		require.NoError(t, err)

		result, err := handler.Execute(context.Background(), cmd)

		require.NoError(t, err)
		assert.Equal(t, []evidencedto.ToolFailure{{Tool: "gavel-archtest", Reason: "could not analyze core/a.go: ambiguous layer"}}, evidencedto.ExtractToolFailures(result.Evidences))
		assert.Len(t, architectureEvidencesOf(result), 1)
	}
}

func TestExecute_ABuildFailureReportedByBothRunsIsRecordedOnce(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{buildWarning: "failed"}, &fakeArchCollector{buildWarning: "failed"})

	assert.Len(t, evidencedto.ExtractToolFailures(result.Evidences), 1)
}

func TestExecute_ACleanBuildRecordsNoToolFailure(t *testing.T) {
	result := executeCatalogRun(t, &fakeFindingsCollector{}, &fakeArchCollector{})

	assert.Empty(t, evidencedto.ExtractToolFailures(result.Evidences))
}

func TestExecute_WithCoverageOptions_PassesToTheCoverageCollector(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	options := collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//core/..."}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithCoverageOptions(options))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, options, coverage.options)
}

func TestExecute_WithoutCoverageOptions_PassesTheDefaultOnes(t *testing.T) {
	coverage := &fakeCoverageCollector{options: collectevidence.CoverageOptions{TestSizeFilters: "stale"}}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, collectevidence.CoverageOptions{TestSizeFilters: "small,medium", InstrumentationFilter: `^//core[/:]`}, coverage.options)
}

func TestExecute_WithoutAnInstrumentationFilterTheCoverageRunMeasuresWhatTheProjectAnalyses(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//apps/server/...", "server", "main", []string{"go"}, false,
		collectevidence.WithExcludePatterns([]string{"//apps/server/gen/..."}),
		collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{TestSizeFilters: "small"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, `^//apps/server[/:],-^//apps/server/gen[/:]`, coverage.options.InstrumentationFilter)
	assert.Equal(t, "small", coverage.options.TestSizeFilters)
}

func TestExecute_AScopedRunMeasuresOnlyItsTargets(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithScopedTargets([]string{"//core/a:a"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, `^//core/a:`, coverage.options.InstrumentationFilter)
}

func executeWithPattern(t *testing.T, pattern string, excludes []string, instrumentationFilter string, changed map[string][]int) *evidencedto.NewCodeCoverage {
	t.Helper()
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{lines: changed}),
	)
	cmd, err := collectevidence.NewCommand("/ws", pattern, "core", "main", []string{"go"}, false,
		collectevidence.WithExcludePatterns(excludes),
		collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{InstrumentationFilter: instrumentationFilter}),
	)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	measured := newCodeEvidenceOf(result)
	require.NotNil(t, measured)
	return measured
}

func TestExecute_ANewFileOfTheProjectThatTheReportDoesNotKnowIsNotMeasured(t *testing.T) {
	measured := executeWithPattern(t, "//core/...", nil, "", map[string][]int{"core/refund/refund.go": {1, 2, 3, 4}})

	assert.Equal(t, 4, measured.CoverableLines)
	assert.Zero(t, measured.CoveredLines)
	assert.Equal(t, []string{"core/refund/refund.go"}, measured.UnmeasuredFiles)
}

func TestExecute_FilesOutsideTheProjectDoNotCountAsUnmeasured(t *testing.T) {
	measured := executeWithPattern(t, "//core/...", []string{"//core/gen/..."}, "", map[string][]int{
		"apps/cli/main.go": {1, 2},
		"core/gen/api.go":  {1},
	})

	assert.Zero(t, measured.CoverableLines)
	assert.Empty(t, measured.UnmeasuredFiles)
}

func TestExecute_FilesOfAnExcludedPackageDoNotCountAsUnmeasured(t *testing.T) {
	measured := executeWithPattern(t, "//core/...", []string{"//core/gen:all"}, "", map[string][]int{
		"core/gen/api.go": {1},
		"core/app/a.go":   {1},
	})

	assert.Equal(t, []string{"core/app/a.go"}, measured.UnmeasuredFiles)
}

func TestExecute_FilesOfAPackageWhoseOneTargetIsExcludedStillCount(t *testing.T) {
	measured := executeWithPattern(t, "//core/...", []string{"//core/gen"}, "", map[string][]int{
		"core/gen/api.go": {1},
	})

	assert.Equal(t, []string{"core/gen/api.go"}, measured.UnmeasuredFiles)
}

func TestExecute_AnExcludeThatIsNotAPatternIsAnErrorBeforeAnythingRuns(t *testing.T) {
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithExcludePatterns([]string{"nope"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"nope"`)
}

func TestExecute_AScopedRunOfAPackageNamedAsAnNpmScopeIsAnalysed(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//packages/...", "ui", "main", []string{"typescript"}, false,
		collectevidence.WithScopedTargets([]string{"//packages/@acme/ui:all"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, `^//packages/@acme/ui:`, coverage.options.InstrumentationFilter)
}

func TestExecute_FilesTheInstrumentationFilterLeavesOutDoNotCount(t *testing.T) {
	measured := executeWithPattern(t, "//core/...", nil, "^//core/domain", map[string][]int{
		"core/domain/a.go": {1},
		"core/infra/b.go":  {1},
	})

	assert.Equal(t, []string{"core/domain/a.go"}, measured.UnmeasuredFiles)
}

func TestExecute_AScopedRunOnlyCountsTheFilesOfItsTargets(t *testing.T) {
	lcovParser := lcov.NewParser()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcovParser}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{lines: map[string][]int{"core/a/a.go": {1}, "core/b/b.go": {1}}}),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithScopedTargets([]string{"//core/a:a"}))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"core/a/a.go"}, newCodeEvidenceOf(result).UnmeasuredFiles)
}

func TestExecute_AnArchtestThatLeftNoReportIsADegradedToolFailureNamedAfterIt(t *testing.T) {
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), unreported: []string{"archtest (typescript)"}}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch)
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go", "typescript"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	failures := toolFailuresOf(result)
	require.Len(t, failures, 1)
	assert.Equal(t, "archtest (typescript)", failures[0].Tool)
	assert.True(t, failures[0].Degraded)
	assert.Equal(t, []string{"archtest (typescript)"}, result.UnanalyzedTools)
	assert.Len(t, architectureEvidencesOf(result), 1)
}

func TestExecute_ARunOverPartOfTheProjectDoesNotBlameAnArchtestThatHadNothingToDo(t *testing.T) {
	arch := &fakeArchCollector{unreported: []string{"archtest (go)"}}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch)
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go"}, true,
		collectevidence.WithScopedTargets([]string{"//core/a:a"}))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, toolFailuresOf(result))
	assert.Equal(t, []string{"archtest (go)"}, result.UnanalyzedTools)
}

func TestExecute_TheViolationsOfEveryArchtestAreCountedOnce(t *testing.T) {
	shared := evidencedto.Violation{Rule: "layer", SourcePkg: "a", TargetPkg: "b", Message: "forbidden"}
	other := evidencedto.Violation{Rule: "layer", SourcePkg: "c", TargetPkg: "d", Message: "forbidden"}
	arch := &fakeArchCollector{
		evidence: &evidencedto.Evidence{Subtype: "architecture", Source: "archtest (go)", Architecture: &evidencedto.Architecture{Violations: []evidencedto.Violation{shared}}},
		more:     []evidencedto.Evidence{{Subtype: "architecture", Source: "archtest (typescript)", Architecture: &evidencedto.Architecture{Violations: []evidencedto.Violation{shared, other}}}},
	}
	handler := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch)
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go", "typescript"}, true)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 2, result.ViolationsCount)
	assert.Len(t, architectureEvidencesOf(result), 2)
}

type unreadableReports struct{}

func (unreadableReports) ParseToolExecutions([]byte) ([]evidencedto.ToolFailure, error) {
	return nil, errors.New("not a report")
}

func TestExecute_AReportWhoseToolFailuresCannotBeReadStopsTheRun(t *testing.T) {
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{{Source: "golangci-lint", Data: []byte(golangciReport)}}}
	arch := &fakeArchCollector{evidence: emptyArchEvidence(), docs: [][]byte{[]byte("x")}}

	_, err = newHandlerWithArch(findings, &fakeArchCollector{}, collectevidence.WithToolExecutionParser(unreadableReports{})).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "golangci-lint.sarif")

	_, err = newHandlerWithArch(&fakeFindingsCollector{}, arch, collectevidence.WithToolExecutionParser(unreadableReports{})).Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "architecture report")
}

const golangciReport = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[
{"ruleId":"errcheck","message":{"text":"unchecked"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"app/a.go"},"region":{"startLine":3}}}]}]}]}`

func executeQuick(t *testing.T, handler *collectevidence.Handler) (collectevidence.Result, error) {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	if err != nil {
		return result, fmt.Errorf("execute the quick run: %w", err)
	}
	return result, nil
}

func TestExecute_EachReportOfTheCollectorBecomesEvidenceAndARawFileNamedAfterItsTool(t *testing.T) {
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{
		{Source: "golangci-lint", Data: []byte(golangciReport)},
		{Source: "pmd", Data: []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[]}]}`)},
	}}

	result, err := executeQuick(t, newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}))

	require.NoError(t, err)
	require.Len(t, result.Evidences, 2)
	assert.Equal(t, "golangci-lint", result.Evidences[0].Source)
	assert.Equal(t, "pmd", result.Evidences[1].Source)
	require.Len(t, result.RawSARIF, 2)
	assert.Equal(t, collectevidence.RawFile{Format: "sarif", Source: "golangci-lint.sarif", Data: []byte(golangciReport)}, result.RawSARIF[0])
	assert.Equal(t, "pmd.sarif", result.RawSARIF[1].Source)
	assert.Len(t, result.SARIFDocs, 2)
}

func TestExecute_AReportThatCannotBeReadEndsTheRunNamingItsTool(t *testing.T) {
	for name, data := range map[string][]byte{"empty": {}, "not json": []byte("{nope")} {
		t.Run(name, func(t *testing.T) {
			findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{{Source: "golangci-lint", Data: data}}}

			_, err := executeQuick(t, newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "parse report of golangci-lint")
		})
	}
}

func TestExecute_AProjectThatDeclaresNoTestSizesGetsTheDefaultOnes(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{TestTagFilters: "-slow"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "small,medium", coverage.options.TestSizeFilters)
	assert.Equal(t, "-slow", coverage.options.TestTagFilters)
}

func TestExecute_AProjectWithOnlyLargeTestsKeepsItsSizes(t *testing.T) {
	coverage := &fakeCoverageCollector{}
	handler := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{})
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false,
		collectevidence.WithCoverageOptions(collectevidence.CoverageOptions{TestSizeFilters: "large"}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "large", coverage.options.TestSizeFilters)
}

func TestExecute_ChangedLinesCutByTheEndOfTheRunStopTheWorkspaceInsteadOfBeingUnknown(t *testing.T) {
	expired, cancel := context.WithCancel(context.Background())
	cancel()
	handler := collectevidence.NewHandler(
		&fakeFindingsCollector{}, &fakeCoverageCollector{data: []byte(nccLCOV)}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": lcov.NewParser()}, fakeSourceCode{}),
		measurenewcode.NewHandler(fakeSourceCode{}),
		collectevidence.WithChangedLinesSource(&fakeChangedLinesSource{err: errors.New("signal: killed")}),
	)
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	_, err = handler.Execute(expired, cmd)

	var stops ofTheWorkspace
	require.ErrorAs(t, err, &stops)
	assert.True(t, stops.OfTheWorkspace())
	assert.Contains(t, err.Error(), "interrupted")
}

func TestExecute_AFailedBuildOfTheCoverageRunAloneIsAHardToolFailureWithItsReason(t *testing.T) {
	coverage := &fakeCoverageCollector{buildWarning: "the build failed: //core:lib_test: core/lib_test.go:3:14: undefined: Missing"}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := newHandler(&fakeFindingsCollector{}, coverage, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, "the build failed: //core:lib_test: core/lib_test.go:3:14: undefined: Missing", result.BuildWarning)
	failures := evidencedto.ExtractToolFailures(result.Evidences)
	assert.Equal(t, []evidencedto.ToolFailure{{Tool: "bazel", Reason: failedBuildReason, Degraded: false, Provenance: "catalog"}}, failures)
}

func TestExecute_SaysWhichTargetsEachToolReportedOnOnceEach(t *testing.T) {
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{
		{Source: "golangci-lint", Data: []byte(golangciReport), Labels: []string{"//core:a", "//core:b"}},
		{Source: "golangci-lint", Data: []byte(golangciReport), Labels: []string{"//core:b", "//core:c"}},
	}}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"golangci-lint": {"//core:a", "//core:b", "//core:c"}}, result.LabelsBySource)
}

func TestExecute_SaysInWhichPackagesTheCheckerReportedOnceEach(t *testing.T) {
	arch := &fakeArchCollector{evidence: &evidencedto.Evidence{Subtype: "architecture", Source: "archtest (go)", Architecture: &evidencedto.Architecture{}}, packages: map[string][]string{"archtest (go)": {"arch/b", "arch/a", "arch/b"}}}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, false)
	require.NoError(t, err)

	result, err := newHandler(&fakeFindingsCollector{}, &fakeCoverageCollector{}, arch).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"archtest (go)": {"arch/a", "arch/b"}}, result.PackagesBySource)
}

func TestExecute_ThousandsOfTargetsAreCollectedInReasonableTime(t *testing.T) {
	labels := make([]string, 0, 40000)
	for index := range 20000 {
		labels = append(labels, fmt.Sprintf("//p%d:lib", index), fmt.Sprintf("//p%d:lib", index))
	}
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{{Source: "golangci-lint", Data: []byte(golangciReport), Labels: labels}}}
	cmd, err := collectevidence.NewCommand("/ws", "//...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)
	started := time.Now()

	result, err := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Len(t, result.LabelsBySource["golangci-lint"], 20000)
	assert.Less(t, time.Since(started), 2*time.Second)
}

func TestExecute_WithoutLabelsNoSourceIsSaidToHaveReportedOnAnyTarget(t *testing.T) {
	findings := &fakeFindingsCollector{reports: []collectevidence.FindingsReport{{Source: "golangci-lint", Data: []byte(golangciReport)}}}
	cmd, err := collectevidence.NewCommand("/ws", "//core/...", "core", "main", []string{"go"}, true)
	require.NoError(t, err)

	result, err := newHandler(findings, &fakeCoverageCollector{}, &fakeArchCollector{}).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, result.LabelsBySource)
}
