package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatTrendsOutput_WithData(t *testing.T) {
	input := `[
		{"commit_sha":"abc1234","branch":"main","coverage_percent":92.3,"total_findings":45,"new_findings":0,"resolved_findings":2,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"},
		{"commit_sha":"def5678","branch":"main","coverage_percent":91.8,"total_findings":47,"new_findings":3,"resolved_findings":1,"verdict_outcome":"fail","created_at":"2026-06-13T10:00:00Z"},
		{"commit_sha":"ghi9012","branch":"main","coverage_percent":92.1,"total_findings":45,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-12T10:00:00Z"}
	]`

	result, err := formatTrendsOutput([]byte(input), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "core")
	assert.Contains(t, result, "abc1234")
	assert.Contains(t, result, "92.3%")
	assert.Contains(t, result, "pass")
	assert.Contains(t, result, "fail")
	assert.Contains(t, result, "Pass rate: 2/3")
}

func TestFormatTrendsOutput_PassRateCountsTheRunsTheServerSaysWereApproved(t *testing.T) {
	input := `[
		{"commit_sha":"a","branch":"main","total_findings":1,"verdict_outcome":"accepted","approved":true,"created_at":"2026-06-14T10:00:00Z"},
		{"commit_sha":"b","branch":"main","total_findings":1,"verdict_outcome":"pass","approved":false,"created_at":"2026-06-13T10:00:00Z"}
	]`

	result, err := formatTrendsOutput([]byte(input), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "Pass rate: 1/2")
}

func TestFormatTrendsOutput_EmptyData(t *testing.T) {
	result, err := formatTrendsOutput([]byte("[]"), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "No analysis history")
	assert.Contains(t, result, "core")
}

func TestFormatTrendsOutput_ComputesCoverageTrend(t *testing.T) {
	input := `[
		{"commit_sha":"a","branch":"main","coverage_percent":95.0,"total_findings":10,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"},
		{"commit_sha":"b","branch":"main","coverage_percent":90.0,"total_findings":15,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-13T10:00:00Z"}
	]`

	result, err := formatTrendsOutput([]byte(input), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "+5.0%")
	assert.Contains(t, result, "Findings: 10")
}

func TestFormatTrendsOutput_InvalidJSON(t *testing.T) {
	_, err := formatTrendsOutput([]byte("not json"), "core", trendScope{})

	assert.Error(t, err)
}

const twoBranchRuns = `[
	{"commit_sha":"aaa1111","branch":"main","total_findings":1,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"},
	{"commit_sha":"bbb2222","branch":"feature/long-branch-name","total_findings":2,"new_findings":1,"resolved_findings":0,"verdict_outcome":"fail","created_at":"2026-06-13T10:00:00Z"}
]`

func TestFormatTrendsOutput_NamesTheBranchItWasAskedFor(t *testing.T) {
	result, err := formatTrendsOutput([]byte(twoBranchRuns), "core", trendScope{Branch: "release"})

	require.NoError(t, err)
	assert.Contains(t, result, "# Trends — core (last 2 runs, branch: release)")
	assert.NotContains(t, result, "Branch ")
}

func TestFormatTrendsOutput_NamesTheBranchOfTheRunsWhenNoneWasAsked(t *testing.T) {
	data := `[{"commit_sha":"a","branch":"trunk","total_findings":1,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"}]`

	result, err := formatTrendsOutput([]byte(data), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "# Trends — core (last 1 runs, branch: trunk)")
}

func TestFormatTrendsOutput_AllBranchesHasABranchColumn(t *testing.T) {
	result, err := formatTrendsOutput([]byte(twoBranchRuns), "core", trendScope{AllBranches: true})

	require.NoError(t, err)
	assert.Contains(t, result, "# Trends — core (last 2 runs, all branches)")
	assert.Contains(t, result, "Commit   | Branch")
	assert.Contains(t, result, "feature/long-branch-name")
}

func TestFormatTrendsOutput_EmptyHistoryNamesTheBranch(t *testing.T) {
	onBranch, err := formatTrendsOutput([]byte("[]"), "core", trendScope{Branch: "release"})
	require.NoError(t, err)
	onAll, err := formatTrendsOutput([]byte("[]"), "core", trendScope{AllBranches: true})
	require.NoError(t, err)
	onDefault, err := formatTrendsOutput([]byte("[]"), "core", trendScope{})
	require.NoError(t, err)

	assert.Contains(t, onBranch, "(branch: release)")
	assert.Contains(t, onAll, "(all branches)")
	assert.Contains(t, onDefault, "(branch: the default branch)")
}

func TestFormatTrendsOutput_EmptyHistoryOfABranchPointsToAllBranches(t *testing.T) {
	result, err := formatTrendsOutput([]byte("[]"), "core", trendScope{Branch: "release"})
	require.NoError(t, err)
	all, err := formatTrendsOutput([]byte("[]"), "core", trendScope{AllBranches: true})
	require.NoError(t, err)

	assert.Contains(t, result, "Use all_branches to see the runs of other branches, or run `gavel judge --server` on this one.")
	assert.NotContains(t, all, "all_branches")
	assert.Contains(t, all, "Run `gavel judge --server` to start collecting data.")
}

func TestRunTrends_AsksForEveryBranchWhenToldTo(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, twoBranchRuns)

	result, err := runTrends(context.Background(), cli, TrendsInput{Project: "core", AllBranches: true})

	require.NoError(t, err)
	assert.Contains(t, args(), "--all-branches")
	assert.NotContains(t, args(), "--branch")
	assert.Contains(t, result, "all branches")
}

func TestRunTrends_WithoutBranchChoiceAsksForNeitherFlag(t *testing.T) {
	cli, args := fakeCLICapturingArgs(t, `[]`)

	_, err := runTrends(context.Background(), cli, TrendsInput{Project: "core"})

	require.NoError(t, err)
	assert.NotContains(t, args(), "--branch")
	assert.NotContains(t, args(), "--all-branches")
}

func TestFormatTrendsOutput_ALossThatReadsAsALossHasNoArrowOfNoChange(t *testing.T) {
	input := `[
		{"commit_sha":"a","branch":"main","coverage_percent":80.0,"total_findings":10,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-14T10:00:00Z"},
		{"commit_sha":"b","branch":"main","coverage_percent":80.004,"total_findings":10,"new_findings":0,"resolved_findings":0,"verdict_outcome":"pass","approved":true,"created_at":"2026-06-13T10:00:00Z"}
	]`

	result, err := formatTrendsOutput([]byte(input), "core", trendScope{})

	require.NoError(t, err)
	assert.Contains(t, result, "▼ -0.1%")
	assert.NotContains(t, result, "→ -")
}
