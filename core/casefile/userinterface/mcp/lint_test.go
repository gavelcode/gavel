package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLintFiltering(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"},
		{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"other.go","line":5,"message":"unchecked error","fingerprint":"fp2"},
		{"tool":"golangci-lint","rule_id":"govet","severity":"warning","file_path":"main.go","line":20,"message":"shadow","fingerprint":"fp3","status":"new"}
	]}]}`)

	var resp lintResponse
	require.NoError(t, json.Unmarshal(input, &resp))

	var matched []lintFinding
	for _, p := range resp.Projects {
		for _, f := range p.Findings {
			if f.FilePath == "main.go" {
				matched = append(matched, f)
			}
		}
	}

	require.Len(t, matched, 2)
	assert.Equal(t, 10, matched[0].Line)
	assert.Equal(t, 20, matched[1].Line)
	assert.Equal(t, "new", matched[1].Status)
}

func TestLintFiltering_NoMatches(t *testing.T) {
	input := []byte(`{"projects":[{"name":"core","findings":[
		{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"other.go","line":10,"message":"x","fingerprint":"fp1"}
	]}]}`)

	var resp lintResponse
	require.NoError(t, json.Unmarshal(input, &resp))

	var matched []lintFinding
	for _, p := range resp.Projects {
		for _, f := range p.Findings {
			if f.FilePath == "main.go" {
				matched = append(matched, f)
			}
		}
	}

	assert.Empty(t, matched)
}

const failedBuildProject = `{"name":"core","findings":[],"violations_count":0,"violations":[],"tool_failures":[{"tool":"bazel","reason":"some targets failed to build, so they were not analyzed","degraded":false,"provenance":"catalog"}]}`

const degradedProject = `{"name":"core","findings":[],"violations_count":0,"tool_failures":[{"tool":"golangci-lint","reason":"timed out after 300s","degraded":true,"provenance":"catalog"}]}`

func TestRunLintFile_AnIncompleteAnalysisIsNotReportedAsNoFindings(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
	assert.Contains(t, result, "core")
}

func TestRunLintFile_TheIncompleteNoticeComesBeforeTheFindingsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"}],"tool_failures":[{"tool":"bazel","reason":"some targets failed to build","degraded":false,"provenance":"catalog"}]}]}`, 1)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "unused var"))
	assert.Contains(t, result, "unused var")
}

func TestRunLintFile_ADegradedToolIsIncompleteToo(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[`+degradedProject+`]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "timed out after 300s")
}

func TestRunLintFile_ACompleteAnalysisWithoutFindingsStillSaysSo(t *testing.T) {
	cli := fakeCLI(t, `{"projects":[{"name":"core","findings":[]}]}`)

	result, err := runLintFile(context.Background(), cli, LintFileInput{File: "main.go"})

	require.NoError(t, err)
	assert.Contains(t, result, "No findings in main.go")
	assert.NotContains(t, result, "incomplete")
}

func TestRunFindings_AnIncompleteAnalysisIsNotReportedAsNoFindings(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No findings")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
}

func TestRunFindings_TheIncompleteNoticeComesBeforeTheFindingsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","findings":[{"tool":"golangci-lint","rule_id":"unused","severity":"warning","file_path":"main.go","line":10,"message":"unused var","fingerprint":"fp1"}],"tool_failures":[{"tool":"bazel","reason":"some targets failed to build","degraded":false,"provenance":"catalog"}]}]}`, 1)

	result, err := runFindings(context.Background(), cli, FindingsInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "# Findings"))
}

func TestRunArch_AnIncompleteAnalysisIsNotReportedAsNoViolations(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[`+failedBuildProject+`]}`, 1)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.NotContains(t, result, "No architecture violations")
	assert.Contains(t, result, "Analysis incomplete")
	assert.Contains(t, result, "some targets failed to build")
}

func TestRunArch_TheIncompleteNoticeComesBeforeTheViolationsThatWereFound(t *testing.T) {
	cli := fakeCLIWithExitCode(t, `{"projects":[{"name":"core","violations_count":1,"violations":[{"rule":"layer","source_pkg":"api","target_pkg":"domain","message":"forbidden"}],"tool_failures":[{"tool":"bazel","reason":"some targets failed to build","degraded":false,"provenance":"catalog"}]}]}`, 1)

	result, err := runArch(context.Background(), cli, ArchInput{})

	require.NoError(t, err)
	assert.Contains(t, result, "Analysis incomplete")
	assert.Less(t, indexOf(result, "Analysis incomplete"), indexOf(result, "layer"))
}

func indexOf(text, part string) int { return strings.Index(text, part) }
