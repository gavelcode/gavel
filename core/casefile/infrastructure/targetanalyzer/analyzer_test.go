package targetanalyzer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/infrastructure/targetanalyzer"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const errcheckSARIF = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint","rules":[{"id":"errcheck","shortDescription":{"text":"errcheck"}}]}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"unchecked error"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":10}}}],"fingerprints":{"gavel/v1":"abc123"}}]}]}`

type fakeBuilder struct {
	reported  []runner.TargetSARIF
	err       error
	workspace string
	target    string
	languages []string
}

func (f *fakeBuilder) Build(_ context.Context, workspace, target string, languages []string) ([]runner.TargetSARIF, error) {
	f.workspace, f.target, f.languages = workspace, target, languages
	return f.reported, f.err
}

func TestAnalyzeTurnsTheSARIFOfEachToolIntoFindings(t *testing.T) {
	builder := &fakeBuilder{reported: []runner.TargetSARIF{{Tool: "golangci", Data: []byte(errcheckSARIF)}}}

	analysis, err := targetanalyzer.New(builder, sarif.NewParser()).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	findings := analysis.Findings
	require.Len(t, findings, 1)
	assert.Equal(t, "golangci", findings[0].Tool)
	assert.Equal(t, "errcheck", findings[0].RuleID)
	assert.Equal(t, "main.go", findings[0].FilePath)
	assert.Equal(t, 10, findings[0].Line)
	assert.Equal(t, "abc123", findings[0].Fingerprint)
	assert.Equal(t, "/ws", builder.workspace)
	assert.Equal(t, "//pkg:lib", builder.target)
	assert.Equal(t, []string{"go"}, builder.languages)
}

func TestAnalyzeIsAnErrorWhenAReportCannotBeRead(t *testing.T) {
	builder := &fakeBuilder{reported: []runner.TargetSARIF{{Tool: "golangci", Data: []byte(errcheckSARIF)}, {Tool: "eslint", Data: []byte("not json")}}}

	_, err := targetanalyzer.New(builder, sarif.NewParser()).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "eslint")
}

const failedToolSARIF = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"56 compile errors prevented analysis"}}]}]}]}`

func TestAnalyzeSaysWhichToolFailed(t *testing.T) {
	builder := &fakeBuilder{reported: []runner.TargetSARIF{{Tool: "golangci", Data: []byte(failedToolSARIF)}, {Tool: "eslint", Data: []byte(errcheckSARIF)}}}

	analysis, err := targetanalyzer.New(builder, sarif.NewParser()).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	require.Len(t, analysis.ToolFailures, 1)
	assert.Equal(t, "golangci-lint", analysis.ToolFailures[0].Tool)
	assert.Contains(t, analysis.ToolFailures[0].Reason, "56 compile errors")
	assert.False(t, analysis.ToolFailures[0].Degraded)
	assert.Len(t, analysis.Findings, 1)
}

const unfingerprintedSARIF = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"unchecked error"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"pkg/main.go"},"region":{"startLine":3}}}]}]}]}`

func TestAnalyzeGivesTheFingerprintsTheJudgeGives(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "pkg"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "pkg", "main.go"), []byte("package pkg\n\nfunc run() { work() }\n"), 0o644))
	parser := sarif.NewParser(sarif.WithSourceReader(sarif.NewFileSourceReader(workspace)))
	judged, err := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": parser}).Execute(t.Context(), mustQuery(t, []byte(unfingerprintedSARIF)))
	require.NoError(t, err)
	require.Len(t, judged.Evidence.Findings, 1)
	builder := &fakeBuilder{reported: []runner.TargetSARIF{{Tool: "golangci", Data: []byte(unfingerprintedSARIF)}}}

	analysis, err := targetanalyzer.New(builder, parser).Analyze(t.Context(), workspace, "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	require.Len(t, analysis.Findings, 1)
	assert.Equal(t, judged.Evidence.Findings[0].FingerprintID, analysis.Findings[0].Fingerprint)
	blind, err := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}).Execute(t.Context(), mustQuery(t, []byte(unfingerprintedSARIF)))
	require.NoError(t, err)
	assert.NotEqual(t, blind.Evidence.Findings[0].FingerprintID, analysis.Findings[0].Fingerprint, "the parser that reads the sources gives other fingerprints")
}

func mustQuery(t *testing.T, data []byte) parsefind.Query {
	t.Helper()
	query, err := parsefind.NewQuery(data, "sarif", "golangci-lint", "code_quality")
	require.NoError(t, err)
	return query
}

func TestAnalyzeReportsAFailureOfTheBuild(t *testing.T) {
	cause := errors.New("bazel build failed")

	_, err := targetanalyzer.New(&fakeBuilder{err: cause}, sarif.NewParser()).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.ErrorIs(t, err, cause)
}

func TestNewPanicsOnNilBuilder(t *testing.T) {
	assert.Panics(t, func() { targetanalyzer.New(nil, sarif.NewParser()) })
}

func TestNewPanicsOnNilParser(t *testing.T) {
	assert.Panics(t, func() { targetanalyzer.New(&fakeBuilder{}, nil) })
}
