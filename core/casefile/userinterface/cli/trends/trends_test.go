package trends_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/trends"
)

func TestNewCommand_ReturnsCobraCommand(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, unusedConnector)

	assert.Equal(t, "trends", cmd.Use)
	assert.NotNil(t, cmd.RunE)
}

func TestNewCommand_HasProjectFlag(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, unusedConnector)

	f := cmd.Flags().Lookup("project")
	require.NotNil(t, f)
	assert.Equal(t, "", f.DefValue)
}

func TestNewCommand_HasLimitFlag(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, unusedConnector)

	f := cmd.Flags().Lookup("limit")
	require.NotNil(t, f)
	assert.Equal(t, "10", f.DefValue)
}

func TestNewCommand_RequiresProject(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, unusedConnector)
	cmd.SetArgs([]string{"--server", "http://localhost:8080", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "project")
}

func TestNewCommand_RequiresServer(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, unusedConnector)
	cmd.SetArgs([]string{"--project", "core"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "server")
}

type caseFileItem struct {
	CommitSHA        string
	Branch           string
	CoveragePercent  *float64
	TotalFindings    int
	NewFindings      int
	ResolvedFindings int
	VerdictOutcome   string
	CreatedAt        string
	ID               string
	ProjectID        string
	ExistingFindings int
	StartedAt        string
	NobodyLooked     bool
	JudgedByGate     bool
}

type fakeFinder struct {
	runs          []listserverruns.RunView
	err           error
	project       string
	branch        string
	limit         int
	defaultBranch string
}

func (f *fakeFinder) ListRuns(_ context.Context, project, branch string, limit int) ([]listserverruns.RunView, error) {
	f.project = project
	f.branch = branch
	f.limit = limit
	return f.runs, f.err
}

func (f *fakeFinder) DefaultBranch(context.Context, string) (string, error) {
	return f.defaultBranch, nil
}

const serverURL = "http://gavel.test"

func connectorFor(t *testing.T, items []caseFileItem) (trends.RunsConnector, *fakeFinder) {
	t.Helper()
	runs := make([]listserverruns.RunView, 0, len(items))
	for _, item := range items {
		createdAt, err := time.Parse(time.RFC3339, item.CreatedAt)
		require.NoError(t, err)
		var found *int
		if !item.NobodyLooked {
			count := item.TotalFindings
			found = &count
		}
		runs = append(runs, listserverruns.RunView{
			CommitSHA: item.CommitSHA, Branch: item.Branch, CoveragePercent: item.CoveragePercent,
			TotalFindings: found, NewFindings: item.NewFindings, ResolvedFindings: item.ResolvedFindings,
			VerdictOutcome: item.VerdictOutcome, JudgedByGate: item.JudgedByGate, CreatedAt: createdAt,
		})
	}
	finder := &fakeFinder{runs: runs, defaultBranch: "main"}
	return connectorOver(finder), finder
}

type undeclaredProjects struct{}

func (undeclaredProjects) KeyOf(context.Context, string) (string, bool, error) { return "", false, nil }

func connectorOver(finder listserverruns.Finder) trends.RunsConnector {
	return func(string, string) (*listserverruns.Handler, error) {
		return listserverruns.NewHandler(finder, undeclaredProjects{}), nil
	}
}

type echoServers struct{}

func (echoServers) Resolve(_ context.Context, address, token string) (listserverruns.Server, error) {
	return listserverruns.Server{Address: address, Token: token}, nil
}

type fixedServers struct {
	server listserverruns.Server
	err    error
	asked  *[2]string
}

func (f fixedServers) Resolve(_ context.Context, address, token string) (listserverruns.Server, error) {
	if f.asked != nil {
		*f.asked = [2]string{address, token}
	}
	return f.server, f.err
}

func unusedConnector(string, string) (*listserverruns.Handler, error) {
	return nil, errors.New("the server must not be contacted")
}

func sampleItems() []caseFileItem {
	cov1 := 92.5
	cov2 := 90.0
	now := time.Now()
	return []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "abc1234567890", Branch: "main", CoveragePercent: &cov1,
			TotalFindings: 5, NewFindings: 1, ResolvedFindings: 2, ExistingFindings: 2,
			VerdictOutcome: "pass", JudgedByGate: true, CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
			StartedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
		},
		{
			ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "def5678901234", Branch: "main", CoveragePercent: &cov2,
			TotalFindings: 7, NewFindings: 0, ResolvedFindings: 0, ExistingFindings: 7,
			VerdictOutcome: "fail", JudgedByGate: true, CreatedAt: now.Add(-48 * time.Hour).Format(time.RFC3339),
			StartedAt: now.Add(-48 * time.Hour).Format(time.RFC3339),
		},
	}
}

func TestTrends_ServerUnreachableGivesActionableError(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main", err: fmt.Errorf("list project casefiles: %w", &url.Error{Op: "Get", URL: serverURL, Err: errors.New("connection refused")})}
	connect := connectorOver(finder)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "test-token"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not reach Gavel server")
	assert.Contains(t, err.Error(), serverURL)
	assert.Contains(t, err.Error(), "connection refused")
}

func TestTrends_AForbiddenAnswerSaysTheTokenNeedsTheReadScope(t *testing.T) {
	connect := connectorOver(&fakeFinder{defaultBranch: "main", err: fmt.Errorf("list project casefiles: %w", refusedWithError{reason: "this token may not read the casefiles of a project: it has no read scope", missing: true})})
	cmd := trends.NewCommand(echoServers{}, connect)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create a token with the read scope")
	assert.ErrorIs(t, err, listserverruns.ErrForbidden)
}

func TestTrends_ARefusalThatIsNotAMissingScopeSaysWhatTheServerSaidAndNotTheScope(t *testing.T) {
	connect := connectorOver(&fakeFinder{defaultBranch: "main", err: fmt.Errorf("list project casefiles: %w", refusedWithError{reason: "the password must be changed before anything else"})})
	cmd := trends.NewCommand(echoServers{}, connect)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the password must be changed before anything else")
	assert.NotContains(t, err.Error(), "read scope")
	assert.ErrorIs(t, err, listserverruns.ErrForbidden)
}

func TestTrends_TableOutput(t *testing.T) {
	connect, _ := connectorFor(t, sampleItems())

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "test-token"})

	err := cmd.Execute()

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "Trends — core")
	assert.Contains(t, output, "abc1234")
	assert.Contains(t, output, "def5678")
	assert.Contains(t, output, "92.5%")
	assert.Contains(t, output, "pass")
	assert.Contains(t, output, "fail")
	assert.Contains(t, output, "Coverage:")
	assert.Contains(t, output, "Findings:")
	assert.Contains(t, output, "Pass rate: 1/2")
}

func TestTrends_JSONOutput(t *testing.T) {
	connect, _ := connectorFor(t, sampleItems())

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "test-token", "--json"})

	err := cmd.Execute()

	require.NoError(t, err)
	var answer struct {
		Runs    []map[string]interface{} `json:"runs"`
		Summary map[string]interface{}   `json:"summary"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &answer))
	entries := answer.Runs
	assert.Len(t, entries, 2)
	assert.InDelta(t, 2, answer.Summary["runs"], 0)
	assert.InDelta(t, 1, answer.Summary["passed"], 0)
	assert.Contains(t, answer.Summary, "findings")
	assert.Equal(t, "abc1234567890", entries[0]["commit_sha"])
	approved := 0
	for _, each := range entries {
		if each["approved"] == true {
			approved++
		}
	}
	assert.Equal(t, 1, approved, "the JSON says which runs were approved")
}

func TestTrends_TheJSONCarriesTheSummaryTheTableTells(t *testing.T) {
	now := time.Now()
	newest, oldest := 95.0, 85.0
	connect, _ := connectorFor(t, []caseFileItem{
		{ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222", CommitSHA: "newer", Branch: "main", CoveragePercent: &newest, TotalFindings: 3, VerdictOutcome: "pass", JudgedByGate: true, CreatedAt: now.Format(time.RFC3339), StartedAt: now.Format(time.RFC3339)},
		{ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222", CommitSHA: "older", Branch: "main", CoveragePercent: &oldest, TotalFindings: 8, VerdictOutcome: "fail", JudgedByGate: true, CreatedAt: now.Add(-time.Hour).Format(time.RFC3339), StartedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	})

	output, err := runTrends(t, connect, "--json")

	require.NoError(t, err)
	var answer struct {
		Summary struct {
			Runs     int `json:"runs"`
			Passed   int `json:"passed"`
			Coverage struct {
				Latest    float64 `json:"latest"`
				Change    float64 `json:"change"`
				Direction string  `json:"direction"`
			} `json:"coverage"`
			Findings struct {
				Latest    int    `json:"latest"`
				Change    int    `json:"change"`
				Direction string `json:"direction"`
			} `json:"findings"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &answer))
	assert.Equal(t, 2, answer.Summary.Runs)
	assert.Equal(t, 1, answer.Summary.Passed)
	assert.InDelta(t, 95.0, answer.Summary.Coverage.Latest, 0.001)
	assert.InDelta(t, 10.0, answer.Summary.Coverage.Change, 0.001)
	assert.Equal(t, "improving", answer.Summary.Coverage.Direction)
	assert.Equal(t, 3, answer.Summary.Findings.Latest)
	assert.Equal(t, -5, answer.Summary.Findings.Change)
	assert.Equal(t, "improving", answer.Summary.Findings.Direction)
}

func TestTrends_EmptyHistory(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "test-token"})

	err := cmd.Execute()

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "No analysis history")
}

func runTrends(t *testing.T, connect trends.RunsConnector, args ...string) (string, error) {
	t.Helper()
	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(append([]string{"--server", serverURL, "--project", "core", "--token", "tok"}, args...))
	err := cmd.Execute()
	return buf.String(), err
}

func twoBranches() []caseFileItem {
	cov := 85.0
	now := time.Now()
	return []caseFileItem{
		{
			CommitSHA: "aaa1111", Branch: "main", CoveragePercent: &cov, VerdictOutcome: "pass",
			CreatedAt: now.Format(time.RFC3339),
		},
		{
			CommitSHA: "bbb2222", Branch: "feat/x", CoveragePercent: &cov, TotalFindings: 3, VerdictOutcome: "fail",
			CreatedAt: now.Add(-time.Hour).Format(time.RFC3339),
		},
	}
}

func TestTrends_FollowsTheDefaultBranchOfTheServerWithoutFlags(t *testing.T) {
	connect, finder := connectorFor(t, twoBranches())
	finder.defaultBranch = "trunk"

	output, err := runTrends(t, connect)

	require.NoError(t, err)
	assert.Equal(t, "trunk", finder.branch)
	assert.Contains(t, output, "branch: trunk")
	assert.NotContains(t, output, "all branches")
}

func TestTrends_AServerWithoutADefaultBranchSaysWhatToAskFor(t *testing.T) {
	connect, finder := connectorFor(t, twoBranches())
	finder.defaultBranch = ""

	_, err := runTrends(t, connect)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch trends: the server has no default branch for project")
	assert.Contains(t, err.Error(), ": ask for a branch with --branch or for every branch with --all-branches")
}

func TestTrends_BranchAsksTheServerForThatBranch(t *testing.T) {
	connect, finder := connectorFor(t, twoBranches())

	output, err := runTrends(t, connect, "--branch", "feat/x", "--limit", "20")

	require.NoError(t, err)
	assert.Equal(t, "feat/x", finder.branch)
	assert.Equal(t, 20, finder.limit)
	assert.Contains(t, output, "branch: feat/x")
}

func TestTrends_ShowsEveryRunTheServerGivesWithoutFilteringAgain(t *testing.T) {
	connect, _ := connectorFor(t, twoBranches())

	output, err := runTrends(t, connect, "--branch", "main")

	require.NoError(t, err)
	assert.Contains(t, output, "aaa1111")
	assert.Contains(t, output, "bbb2222")
}

func TestTrends_AllBranchesAsksForEveryBranchAndAddsABranchColumn(t *testing.T) {
	connect, finder := connectorFor(t, twoBranches())

	output, err := runTrends(t, connect, "--all-branches")

	require.NoError(t, err)
	assert.Empty(t, finder.branch)
	assert.Contains(t, output, "all branches")
	assert.Contains(t, output, "Branch")
	assert.Contains(t, output, "feat/x")
	assert.Contains(t, output, "main")
}

func TestTrends_ABranchTableHasNoBranchColumn(t *testing.T) {
	connect, _ := connectorFor(t, twoBranches())

	output, err := runTrends(t, connect)

	require.NoError(t, err)
	assert.NotContains(t, output, "Branch")
}

func TestTrends_RefusesABranchTogetherWithAllBranchesWithoutContactingTheServer(t *testing.T) {
	_, err := runTrends(t, unusedConnector, "--branch", "main", "--all-branches")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--branch")
	assert.Contains(t, err.Error(), "--all-branches")
}

func TestTrends_JSONKeepsItsShapeWhateverTheBranchChoice(t *testing.T) {
	for _, args := range [][]string{{"--json"}, {"--json", "--all-branches"}, {"--json", "--branch", "main"}} {
		connect, _ := connectorFor(t, twoBranches())

		output, err := runTrends(t, connect, args...)

		require.NoError(t, err)
		var answer struct {
			Runs []map[string]any `json:"runs"`
		}
		require.NoError(t, json.Unmarshal([]byte(output), &answer))
		entries := answer.Runs
		require.Len(t, entries, 2)
		assert.Equal(t, "main", entries[0]["branch"])
		assert.Contains(t, entries[0], "commit_sha")
	}
}

func TestTrends_EmptyHistoryNamesTheBranch(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	output, err := runTrends(t, connect, "--branch", "nonexistent")

	require.NoError(t, err)
	assert.Contains(t, output, "No analysis history")
	assert.Contains(t, output, "branch: nonexistent")
}

func TestTrends_EmptyHistoryOfABranchPointsToTheOtherBranches(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	output, err := runTrends(t, connect)

	require.NoError(t, err)
	assert.Contains(t, output, "(branch: main)")
	assert.Contains(t, output, "Use --all-branches to see the runs of other branches, or run `gavel judge --server` on this one.")
}

func TestTrends_EmptyHistoryOfEveryBranchKeepsTheRunHint(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	output, err := runTrends(t, connect, "--all-branches")

	require.NoError(t, err)
	assert.NotContains(t, output, "Use --all-branches")
	assert.Contains(t, output, "Run `gavel judge --server` to start collecting data.")
}

func TestTrends_EmptyHistoryOfEveryBranchSaysSo(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	output, err := runTrends(t, connect, "--all-branches")

	require.NoError(t, err)
	assert.Contains(t, output, "No analysis history")
	assert.Contains(t, output, "all branches")
}

func TestTrends_CoverageDirectionArrows(t *testing.T) {
	now := time.Now()
	cov1 := 95.0
	cov2 := 85.0
	items := []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "newer", Branch: "main", CoveragePercent: &cov1,
			TotalFindings: 3, VerdictOutcome: "pass", JudgedByGate: true,
			CreatedAt: now.Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
		{
			ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "older", Branch: "main", CoveragePercent: &cov2,
			TotalFindings: 8, VerdictOutcome: "fail", JudgedByGate: true,
			CreatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), StartedAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
		},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "95.0%")
	assert.Contains(t, output, fmt.Sprintf("%+.1f%%", 10.0))
	assert.Contains(t, output, "Pass rate: 1/2")
}

func TestTrends_NoCoverage(t *testing.T) {
	now := time.Now()
	items := []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "aaa", Branch: "main", TotalFindings: 0, VerdictOutcome: "pass",
			CreatedAt: now.Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "Findings:")
	assert.NotContains(t, output, "Coverage:")
}

func TestTrends_ServerError(t *testing.T) {
	connect := connectorOver(&fakeFinder{defaultBranch: "main", err: errors.New("list project casefiles: status 500")})

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "list project casefiles: status 500")
}

func TestTrends_ConnectorFailureIsReported(t *testing.T) {
	cmd := trends.NewCommand(echoServers{}, func(string, string) (*listserverruns.Handler, error) { return nil, errors.New("bad url") })
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--server", "::", "--project", "core"})

	err := cmd.Execute()

	require.EqualError(t, err, "bad url")
}

func TestNewCommand_PanicsWithoutConnector(t *testing.T) {
	assert.Panics(t, func() { trends.NewCommand(echoServers{}, nil) })
}

func TestNewCommand_PanicsWithoutServers(t *testing.T) {
	assert.Panics(t, func() { trends.NewCommand(nil, unusedConnector) })
}

type connection struct{ address, token string }

func runWith(t *testing.T, servers listserverruns.Servers, args ...string) (connection, string, error) {
	t.Helper()
	var seen connection
	finder := &fakeFinder{defaultBranch: "main"}
	cmd := trends.NewCommand(servers, func(address, token string) (*listserverruns.Handler, error) {
		seen = connection{address, token}
		return listserverruns.NewHandler(finder, undeclaredProjects{}), nil
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(append([]string{"--project", "core"}, args...))
	err := cmd.Execute()
	return seen, buf.String(), err
}

func TestTrends_TheServerOfTheFileIsTheOneConnected(t *testing.T) {
	var asked [2]string
	servers := fixedServers{server: listserverruns.Server{Address: "https://file.example", Token: "file-token"}, asked: &asked}

	seen, _, err := runWith(t, servers)

	require.NoError(t, err)
	assert.Equal(t, connection{"https://file.example", "file-token"}, seen)
	assert.Equal(t, [2]string{"", ""}, asked)
}

func TestTrends_WhatWasGivenIsWhatTheResolverIsAsked(t *testing.T) {
	var asked [2]string
	servers := fixedServers{server: listserverruns.Server{Address: "https://flag.example", Token: "flag-token"}, asked: &asked}

	seen, _, err := runWith(t, servers, "--server", "https://flag.example", "--token", "flag-token")

	require.NoError(t, err)
	assert.Equal(t, [2]string{"https://flag.example", "flag-token"}, asked)
	assert.Equal(t, connection{"https://flag.example", "flag-token"}, seen)
}

func TestTrends_TheTokenOfTheEnvironmentIsGivenLikeTheFlag(t *testing.T) {
	t.Setenv("GAVEL_TOKEN", "env-token")
	var asked [2]string
	servers := fixedServers{server: listserverruns.Server{Address: "https://file.example", Token: "env-token"}, asked: &asked}

	_, _, err := runWith(t, servers)

	require.NoError(t, err)
	assert.Equal(t, [2]string{"", "env-token"}, asked)
}

func TestTrends_WithoutAServerTheWaysToGiveOneAreSaid(t *testing.T) {
	seen, _, err := runWith(t, fixedServers{}, "--token", "tok")

	require.EqualError(t, err, "trends require a Gavel server: set server.url in gavel.yaml, GAVEL_SERVER_URL or --server")
	assert.Equal(t, connection{}, seen)
}

func TestTrends_AReasonToFindNoServerIsSaidAsItIs(t *testing.T) {
	seen, _, err := runWith(t, fixedServers{err: errors.New("gavel.yaml cannot be read: yaml: broken")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gavel.yaml cannot be read: yaml: broken")
	assert.NotContains(t, err.Error(), "trends require a Gavel server")
	assert.Equal(t, connection{}, seen)
}

func TestTrends_UnreachableServerNamesTheOneResolved(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main", err: fmt.Errorf("list: %w", &url.Error{Op: "Get", URL: "x", Err: errors.New("refused")})}
	cmd := trends.NewCommand(fixedServers{server: listserverruns.Server{Address: "https://file.example"}}, connectorOver(finder))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--project", "core"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not reach Gavel server at https://file.example")
}

func TestTrends_TimeAgoDisplay(t *testing.T) {
	now := time.Now()
	cov := 80.0
	items := []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "recent", Branch: "main", CoveragePercent: &cov,
			TotalFindings: 0, VerdictOutcome: "pass",
			CreatedAt: now.Add(-30 * time.Second).Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
		{
			ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "hoursag", Branch: "main", CoveragePercent: &cov,
			TotalFindings: 0, VerdictOutcome: "pass",
			CreatedAt: now.Add(-5 * time.Hour).Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "just now")
	assert.Contains(t, output, "5h ago")
}

func TestTrends_CustomLimit(t *testing.T) {
	connect, finder := connectorFor(t, nil)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok", "--limit", "5"})

	err := cmd.Execute()

	require.NoError(t, err)
	assert.Equal(t, 5, finder.limit)
	assert.Equal(t, "core", finder.project)
}

func TestTrends_ALimitThatAsksForNothingIsRefusedBeforeAskingTheServer(t *testing.T) {
	for _, limit := range []string{"0", "-3"} {
		connect, finder := connectorFor(t, nil)
		cmd := trends.NewCommand(echoServers{}, connect)
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetErr(&buf)
		cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok", "--limit=" + limit})

		err := cmd.Execute()

		require.ErrorContains(t, err, "limit must be at least 1")
		assert.Empty(t, finder.project)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type failOnNthWriter struct {
	n       int
	written int
}

func (w *failOnNthWriter) Write(p []byte) (int, error) {
	w.written++
	if w.written >= w.n {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func singleItemWithCoverage() []caseFileItem {
	cov := 85.0
	now := time.Now()
	return []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "abc1234", Branch: "main", CoveragePercent: &cov,
			TotalFindings: 3, NewFindings: 1, ResolvedFindings: 0, ExistingFindings: 2,
			VerdictOutcome: "pass", CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
			StartedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
		},
	}
}

func TestTrendsDownwardArrow(t *testing.T) {
	covNew := 80.0
	covOld := 90.0
	now := time.Now()
	items := []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "newer", Branch: "main", CoveragePercent: &covNew,
			TotalFindings: 10, VerdictOutcome: "fail",
			CreatedAt: now.Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
		{
			ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "older", Branch: "main", CoveragePercent: &covOld,
			TotalFindings: 3, VerdictOutcome: "pass",
			CreatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), StartedAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
		},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "Coverage: 80.0% (↓ -10.0% over 2 runs, worsening)")
	assert.Contains(t, buf.String(), "Findings: 10 (↑ +7 over 2 runs, worsening)")
}

func TestTrendsTimeAgoMinutes(t *testing.T) {
	cov := 80.0
	now := time.Now()
	items := []caseFileItem{
		{
			ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222",
			CommitSHA: "minutesago", Branch: "main", CoveragePercent: &cov,
			TotalFindings: 0, VerdictOutcome: "pass",
			CreatedAt: now.Add(-5 * time.Minute).Format(time.RFC3339), StartedAt: now.Format(time.RFC3339),
		},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "5m ago")
}

func TestTrendsWriteErrorOnEmptyHistory(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	cmd := trends.NewCommand(echoServers{}, connect)
	cmd.SetOut(failWriter{})
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTrendsWriteErrorOnEmptyHistoryBranch(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	cmd := trends.NewCommand(echoServers{}, connect)
	cmd.SetOut(&failOnNthWriter{n: 2})
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok", "--branch", "main"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTrendsWriteErrorOnEmptyHistoryRunHint(t *testing.T) {
	connect, _ := connectorFor(t, nil)

	cmd := trends.NewCommand(echoServers{}, connect)
	cmd.SetOut(&failOnNthWriter{n: 2})
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestTrendsWriteErrorOnTableOutput(t *testing.T) {
	tests := []struct {
		name string
		n    int
	}{
		{"header", 1},
		{"column_headers", 2},
		{"separator", 3},
		{"entry_row", 4},
		{"blank_line", 5},
		{"coverage_summary", 6},
		{"findings_summary", 7},
		{"pass_rate", 8},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			connect, _ := connectorFor(t, singleItemWithCoverage())

			cmd := trends.NewCommand(echoServers{}, connect)
			cmd.SetOut(&failOnNthWriter{n: testCase.n})
			cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

			err := cmd.Execute()

			require.Error(t, err)
			assert.Contains(t, err.Error(), "write failed")
		})
	}
}

func TestEnvOrDefaultUsesEnvVar(t *testing.T) {
	t.Setenv("GAVEL_SERVER_URL", "http://env.example.com")

	cmd := trends.NewCommand(echoServers{}, unusedConnector)

	f := cmd.Flags().Lookup("server")
	require.NotNil(t, f)
	assert.Equal(t, "http://env.example.com", f.DefValue)
}

func TestTrendsAnArrowOfNoChangeNeverSitsNextToALoss(t *testing.T) {
	covNew, covOld := 80.0, 80.004
	now := time.Now()
	items := []caseFileItem{
		{ID: "11111111-1111-1111-1111-111111111111", ProjectID: "22222222-2222-2222-2222-222222222222", CommitSHA: "newer", Branch: "main", CoveragePercent: &covNew, TotalFindings: 3, VerdictOutcome: "pass", CreatedAt: now.Format(time.RFC3339), StartedAt: now.Format(time.RFC3339)},
		{ID: "33333333-3333-3333-3333-333333333333", ProjectID: "22222222-2222-2222-2222-222222222222", CommitSHA: "older", Branch: "main", CoveragePercent: &covOld, TotalFindings: 3, VerdictOutcome: "pass", CreatedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), StartedAt: now.Add(-24 * time.Hour).Format(time.RFC3339)},
	}
	connect, _ := connectorFor(t, items)
	cmd := trends.NewCommand(echoServers{}, connect)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	require.NoError(t, cmd.Execute())

	assert.Contains(t, buf.String(), "↓ -0.1%")
	assert.NotContains(t, buf.String(), "= -")
}

type refusedWithError struct {
	reason  string
	missing bool
}

func (e refusedWithError) Error() string           { return "status 403: " + e.reason }
func (e refusedWithError) Is(target error) bool    { return target == listserverruns.ErrForbidden }
func (e refusedWithError) Reason() string          { return e.reason }
func (e refusedWithError) MissingPermission() bool { return e.missing }

func TestNewCommand_AnOptionGivenEmptyIsRefusedNotReadAsTheDefault(t *testing.T) {
	cases := map[string][]string{
		"--branch":  {"--project", "core", "--branch", ""},
		"--project": {"--project", ""},
	}
	for _, flag := range []string{"--server", "--token"} {
		cases[flag] = []string{"--project", "core", flag, ""}
	}
	for flag, args := range cases {
		t.Run(flag, func(t *testing.T) {
			cmd := trends.NewCommand(echoServers{}, unusedConnector)
			given := append([]string{"--server", "http://localhost:8080", "--token", "tok"}, args...)
			if flag == "--server" || flag == "--token" {
				given = args
			}
			cmd.SetArgs(given)

			err := cmd.Execute()

			require.Error(t, err)
			assert.Contains(t, err.Error(), flag+" was given empty")
		})
	}
}

func TestTrendsSaysNobodyLookedInsteadOfZeroFindings(t *testing.T) {
	now := time.Now()
	items := []caseFileItem{
		{CommitSHA: "newer", Branch: "main", NobodyLooked: true, VerdictOutcome: "pass", CreatedAt: now.Format(time.RFC3339)},
		{CommitSHA: "older", Branch: "main", TotalFindings: 4, VerdictOutcome: "pass", CreatedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	}
	connect, _ := connectorFor(t, items)

	cmd := trends.NewCommand(echoServers{}, connect)
	var table bytes.Buffer
	cmd.SetOut(&table)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})
	require.NoError(t, cmd.Execute())

	assert.Contains(t, table.String(), "—")
	assert.Contains(t, table.String(), "Findings: 4 (= +0 over 2 runs, steady)")

	cmd = trends.NewCommand(echoServers{}, connect)
	var asJSON bytes.Buffer
	cmd.SetOut(&asJSON)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok", "--json"})
	require.NoError(t, cmd.Execute())
	var answer struct {
		Runs []struct {
			TotalFindings *int `json:"total_findings"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(asJSON.Bytes(), &answer))
	require.Len(t, answer.Runs, 2)
	assert.Nil(t, answer.Runs[0].TotalFindings)
	require.NotNil(t, answer.Runs[1].TotalFindings)
}

func TestTrendsWithoutAnyMeasuredRunHasNoFindingsFigure(t *testing.T) {
	now := time.Now()
	items := []caseFileItem{
		{CommitSHA: "a", Branch: "main", NobodyLooked: true, VerdictOutcome: "pass", CreatedAt: now.Format(time.RFC3339)},
		{CommitSHA: "b", Branch: "main", NobodyLooked: true, VerdictOutcome: "pass", CreatedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	}
	connect, _ := connectorFor(t, items)
	cmd := trends.NewCommand(echoServers{}, connect)
	var table bytes.Buffer
	cmd.SetOut(&table)
	cmd.SetArgs([]string{"--server", serverURL, "--project", "core", "--token", "tok"})

	require.NoError(t, cmd.Execute())

	assert.Contains(t, table.String(), "Findings: not measured")
	assert.NotContains(t, table.String(), "improving")
}

const noGateNote = "No quality gate judged the run of abc1234: nothing was demanded of it."

func outputOf(t *testing.T, items []caseFileItem, args ...string) string {
	t.Helper()
	connect, _ := connectorFor(t, items)
	output, err := runTrends(t, connect, args...)
	require.NoError(t, err)
	return output
}

func rowOfCommit(t *testing.T, output, commit string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, commit) {
			return line
		}
	}
	t.Fatalf("no row for %s in %s", commit, output)
	return ""
}

func TestTrends_ARunNoGateJudgedSaysNoGateInsteadOfPass(t *testing.T) {
	items := sampleItems()
	items[0].JudgedByGate = false

	output := outputOf(t, items)

	assert.Contains(t, rowOfCommit(t, output, "abc1234"), "| no gate |")
	assert.NotContains(t, rowOfCommit(t, output, "abc1234"), "pass")
	assert.Contains(t, output, noGateNote)
}

func TestTrends_ARunNoGateJudgedThatFailedStillSaysFail(t *testing.T) {
	items := sampleItems()
	items[1].JudgedByGate = false

	output := outputOf(t, items)

	assert.Contains(t, rowOfCommit(t, output, "def5678"), "| fail ")
	assert.Contains(t, rowOfCommit(t, output, "abc1234"), "| pass ")
	assert.Contains(t, output, "No quality gate judged the run of def5678: nothing was demanded of it.")
}

func TestTrends_ARunAGateJudgedHasNoSuchNote(t *testing.T) {
	output := outputOf(t, sampleItems())

	assert.NotContains(t, output, "No quality gate")
	assert.NotContains(t, output, "no gate")
}

func TestTrends_ThePassRateCountsOnlyTheRunsAGateJudgedAndSaysHowManyWereNot(t *testing.T) {
	items := sampleItems()
	items[1].JudgedByGate = false

	assert.Contains(t, outputOf(t, items), "Pass rate: 1/1 (1 run was not judged by a quality gate)\n")
}

func TestTrends_ThePassRateSaysHowManyRunsWereNotJudgedWhenThereAreSeveral(t *testing.T) {
	items := append(sampleItems(), sampleItems()[0], sampleItems()[0])
	items[0].JudgedByGate = false
	items[1].JudgedByGate = false
	items[2].JudgedByGate = false

	assert.Contains(t, outputOf(t, items), "Pass rate: 1/1 (3 runs were not judged by a quality gate)\n")
}

func TestTrends_ThePassRateHasNoFractionWhenNoRunWasJudgedByAGate(t *testing.T) {
	items := sampleItems()
	items[0].JudgedByGate = false
	items[1].JudgedByGate = false

	output := outputOf(t, items)

	assert.Contains(t, output, "Pass rate: no run was judged by a quality gate\n")
	assert.NotContains(t, output, "Pass rate: 0/")
}

func TestTrends_ThePassRateOfRunsAGateJudgedSaysNothingMore(t *testing.T) {
	assert.Contains(t, outputOf(t, sampleItems()), "Pass rate: 1/2\n")
}

func TestTrends_TheJSONCountsWhatTheTableCounts(t *testing.T) {
	items := sampleItems()
	items[1].JudgedByGate = false
	var answer struct {
		Summary map[string]any `json:"summary"`
	}

	require.NoError(t, json.Unmarshal([]byte(outputOf(t, items, "--json")), &answer))

	assert.Equal(t, float64(2), answer.Summary["runs"])
	assert.Equal(t, float64(1), answer.Summary["passed"])
	assert.Equal(t, float64(1), answer.Summary["without_gate"])
}

func TestTrends_TheJSONKeepsTheVerdictOfARunNoGateJudged(t *testing.T) {
	items := sampleItems()
	items[0].JudgedByGate = false
	var answer struct {
		Runs []map[string]any `json:"runs"`
	}

	require.NoError(t, json.Unmarshal([]byte(outputOf(t, items, "--json")), &answer))

	assert.Equal(t, "pass", answer.Runs[0]["verdict_outcome"])
	assert.Equal(t, true, answer.Runs[0]["approved"])
	assert.Equal(t, false, answer.Runs[0]["judged_by_gate"])
}

func TestTrends_TheJSONSaysWhichRunsAGateJudged(t *testing.T) {
	items := sampleItems()
	items[1].JudgedByGate = false
	var answer struct {
		Runs []map[string]any `json:"runs"`
	}

	require.NoError(t, json.Unmarshal([]byte(outputOf(t, items, "--json")), &answer))

	assert.Equal(t, true, answer.Runs[0]["judged_by_gate"])
	assert.Equal(t, false, answer.Runs[1]["judged_by_gate"])
}

func TestTrends_TheJSONCarriesTheNoteTheTableTells(t *testing.T) {
	items := sampleItems()
	items[0].JudgedByGate = false
	var answer struct {
		Notes []string `json:"notes"`
	}

	require.NoError(t, json.Unmarshal([]byte(outputOf(t, items, "--json")), &answer))

	assert.Equal(t, []string{noGateNote}, answer.Notes)
}
