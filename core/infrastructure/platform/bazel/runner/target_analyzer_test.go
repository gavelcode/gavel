package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const errcheckSARIF = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint","rules":[{"id":"errcheck","shortDescription":{"text":"errcheck"}}]}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"unchecked error"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":10}}}],"fingerprints":{"gavel/v1":"abc123"}}]}]}`

func TestAnalyze_Success(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/pkg.golangci.sarif", errcheckSARIF)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: bepHook(t, dir, []string{"pkg/pkg.golangci.sarif"}, false)}
	analyzer := NewBazelTargetAnalyzer(fake)

	findings, err := analyzer.Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	require.NotEmpty(t, findings)
	assert.Equal(t, "errcheck", findings[0].RuleID)
	assert.Equal(t, "main.go", findings[0].FilePath)
	require.Len(t, fake.calls, 1, "no bazel info round trip")
	assert.Contains(t, fake.calls[0].Args, "--remote_download_toplevel")
}

func TestAnalyze_IgnoresSARIFOnDiskThatTheBuildDidNotReport(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/stale.golangci.sarif", errcheckSARIF)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: emptyBEP(t)}

	findings, err := NewBazelTargetAnalyzer(fake).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestAnalyze_BuildError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("compilation failed"), Err: fmt.Errorf("exit 1")},
	}}
	analyzer := NewBazelTargetAnalyzer(fake)

	_, err := analyzer.Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel")
}

func TestAnalyze_MissingEventStreamIsAnError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}}

	_, err := NewBazelTargetAnalyzer(fake).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "build event stream")
}

func TestAnalyze_NoSARIFFiles(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: emptyBEP(t)}

	findings, err := NewBazelTargetAnalyzer(fake).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestAnalyze_InvalidSARIF(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/pkg.golangci.sarif", "not json")
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: bepHook(t, dir, []string{"pkg/pkg.golangci.sarif"}, false)}

	findings, err := NewBazelTargetAnalyzer(fake).Analyze(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestAnalyze_RulesRsConsumer_BuildsWithTheVariantAspect(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "MODULE.bazel"), []byte(`bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n"), 0o644))
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: emptyBEP(t)}

	_, _ = NewBazelTargetAnalyzer(fake).Analyze(t.Context(), workspace, "//pkg:lib", []string{"rust"})

	require.NotEmpty(t, fake.calls)
	assert.Contains(t, fake.calls[0].Args, "--aspects=@gavel_tools_rust_rs//lint/aspects:defs.bzl%rust_clippy_submission_aspect")
}
