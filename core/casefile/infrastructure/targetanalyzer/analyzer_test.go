package targetanalyzer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	findings, err := targetanalyzer.New(builder).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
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

func TestAnalyzeSkipsASARIFThatCannotBeRead(t *testing.T) {
	builder := &fakeBuilder{reported: []runner.TargetSARIF{{Tool: "golangci", Data: []byte("not json")}}}

	findings, err := targetanalyzer.New(builder).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestAnalyzeReportsAFailureOfTheBuild(t *testing.T) {
	cause := errors.New("bazel build failed")

	_, err := targetanalyzer.New(&fakeBuilder{err: cause}).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.ErrorIs(t, err, cause)
}

func TestNewPanicsOnNilBuilder(t *testing.T) {
	assert.Panics(t, func() { targetanalyzer.New(nil) })
}
