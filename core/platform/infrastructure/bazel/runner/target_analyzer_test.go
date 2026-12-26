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

func TestBuild_Success(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/pkg.golangci.sarif", errcheckSARIF)
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: bepHook(t, dir, []string{"pkg/pkg.golangci.sarif"}, false)}
	analyzer := NewTargetBuilder(fake)

	reported, err := analyzer.Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	require.Len(t, reported, 1)
	assert.Equal(t, "go_golangci_lint_submission_aspect", reported[0].Tool)
	assert.JSONEq(t, errcheckSARIF, string(reported[0].Data))
	require.Len(t, fake.calls, 1, "no bazel info round trip")
	assert.Contains(t, fake.calls[0].Args, "--remote_download_toplevel")
}

func TestBuild_IgnoresSARIFOnDiskThatTheBuildDidNotReport(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pkg/stale.golangci.sarif", errcheckSARIF)
	fake := &fakeRunner{results: []fakeResult{{}}, runHook: emptyBEP(t)}

	reported, err := NewTargetBuilder(fake).Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, reported)
}

func TestBuild_AReportTheBuildNamedThatCannotBeOpenedIsAnError(t *testing.T) {
	dir := t.TempDir()
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: bepHook(t, dir, []string{"pkg/pkg.golangci.sarif"}, false)}

	_, err := NewTargetBuilder(fake).Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pkg/pkg.golangci.sarif")
	assert.Contains(t, err.Error(), "reported by the build")
}

func TestBuild_BuildError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("compilation failed"), Err: fmt.Errorf("exit 1")},
	}}
	analyzer := NewTargetBuilder(fake)

	_, err := analyzer.Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel")
}

func TestBuild_MissingEventStreamIsAnError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}}

	_, err := NewTargetBuilder(fake).Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "build event stream")
}

func TestBuild_NoSARIFFiles(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: emptyBEP(t)}

	reported, err := NewTargetBuilder(fake).Build(t.Context(), "/ws", "//pkg:lib", []string{"go"})

	require.NoError(t, err)
	assert.Empty(t, reported)
}

func TestBuild_RulesRsConsumer_BuildsWithTheVariantAspect(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "MODULE.bazel"), []byte(`bazel_dep(name = "rules_rs", version = "0.2.4")`+"\n"), 0o644))
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("build ok\n")}}, runHook: emptyBEP(t)}

	_, err := NewTargetBuilder(fake).Build(t.Context(), workspace, "//pkg:lib", []string{"rust"})

	require.NoError(t, err)
	require.NotEmpty(t, fake.calls)
	assert.Contains(t, fake.calls[0].Args, "--aspects=@gavel_tools_rust_rs//lint/aspects:defs.bzl%rust_clippy_submission_aspect")
}
