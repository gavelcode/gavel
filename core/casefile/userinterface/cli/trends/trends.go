package trends

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/platform/application/figures"
)

const (
	shortSHALength = 7
	hoursPerDay    = 24
)

type summaryDTO struct {
	Runs        int          `json:"runs"`
	Passed      int          `json:"passed"`
	WithoutGate int          `json:"without_gate"`
	Coverage    *coverageDTO `json:"coverage,omitempty"`
	Findings    *findingsDTO `json:"findings,omitempty"`
}

type coverageDTO struct {
	Latest    float64 `json:"latest"`
	Change    float64 `json:"change"`
	Direction string  `json:"direction"`
}

type findingsDTO struct {
	Latest    int    `json:"latest"`
	Change    int    `json:"change"`
	Direction string `json:"direction"`
}

type answerDTO struct {
	Runs    []entry     `json:"runs"`
	Summary *summaryDTO `json:"summary,omitempty"`
	Notes   []string    `json:"notes,omitempty"`
}

func summaryOf(trend listserverruns.Trend) *summaryDTO {
	if trend.Runs == 0 {
		return nil
	}
	summary := &summaryDTO{
		Runs:        trend.Runs,
		Passed:      trend.Passed,
		WithoutGate: trend.WithoutGate,
	}
	if trend.LatestFindings != nil && trend.FindingsChange != nil {
		summary.Findings = &findingsDTO{Latest: *trend.LatestFindings, Change: *trend.FindingsChange, Direction: string(trend.FindingsDirection)}
	}
	if trend.CoverageChange != nil && trend.LatestCoverage != nil {
		summary.Coverage = &coverageDTO{Latest: *trend.LatestCoverage, Change: *trend.CoverageChange, Direction: string(trend.CoverageDirection)}
	}
	return summary
}

type RunsConnector func(serverURL, token string) (*listserverruns.Handler, error)

type entry struct {
	CommitSHA        string    `json:"commit_sha"`
	Branch           string    `json:"branch"`
	CoveragePercent  *float64  `json:"coverage_percent,omitempty"`
	TotalFindings    *int      `json:"total_findings"`
	NewFindings      int       `json:"new_findings"`
	ResolvedFindings int       `json:"resolved_findings"`
	VerdictOutcome   string    `json:"verdict_outcome"`
	Approved         bool      `json:"approved"`
	JudgedByGate     bool      `json:"judged_by_gate"`
	CreatedAt        time.Time `json:"created_at"`
}

func NewCommand(servers listserverruns.Servers, connect RunsConnector) *cobra.Command {
	if servers == nil {
		panic("trends: Servers must not be nil")
	}
	if connect == nil {
		panic("trends: RunsConnector must not be nil")
	}
	opts := Options{}
	cmd := &cobra.Command{
		Use:   "trends",
		Short: "Show quality trends for a project (requires server)",
		Long: `Fetch historical analysis data from the Gavel server and display
coverage, findings, and verdict trends over recent runs.

Shows the default branch of the project on the server unless --branch or
--all-branches says otherwise.

The server is the one of --server or GAVEL_SERVER_URL, or else the server.url
of gavel.yaml. The token is the one of --token or GAVEL_TOKEN, or else the
server.token of gavel.yaml, which is only sent to the server declared in that
file. Put the token in GAVEL_TOKEN: do not write it in a file that is committed.`,
		Example: `  gavel trends --project=core
  gavel trends --project=core --limit=20 --branch=release
  gavel trends --project=core --all-branches`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, opts, servers, connect)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts Options, servers listserverruns.Servers, connect RunsConnector) error {
	changed := cmd.Flags().Changed
	for _, name := range []string{"server", "token"} {
		value := opts.ServerURL
		if name == "token" {
			value = opts.ServerToken
		}
		if changed(name) && strings.TrimSpace(value) == "" {
			return emptyOption(name)
		}
	}
	if changed("project") && strings.TrimSpace(opts.Project) == "" {
		return emptyOption("project")
	}
	if opts.Project == "" {
		return fmt.Errorf("--project is required")
	}
	if changed("branch") && strings.TrimSpace(opts.Branch) == "" {
		return emptyOption("branch")
	}
	if opts.Branch != "" && opts.AllBranches {
		return fmt.Errorf("--branch and --all-branches cannot be used together")
	}
	server, err := servers.Resolve(cmd.Context(), opts.ServerURL, opts.ServerToken)
	if err != nil {
		return fmt.Errorf("find the Gavel server: %w", err)
	}
	if !server.Configured() {
		return fmt.Errorf("trends require a Gavel server: set server.url in gavel.yaml, GAVEL_SERVER_URL or --server")
	}

	handler, err := connect(server.Address, server.Token)
	if err != nil {
		return err
	}
	var queryOpts []listserverruns.QueryOption
	if opts.Branch != "" {
		queryOpts = append(queryOpts, listserverruns.WithBranch(opts.Branch))
	}
	if opts.AllBranches {
		queryOpts = append(queryOpts, listserverruns.WithAllBranches())
	}
	query, err := listserverruns.NewQuery(opts.Project, opts.Limit, queryOpts...)
	if err != nil {
		return fmt.Errorf("build the trends query: %w", err)
	}

	result, err := handler.Execute(cmd.Context(), query)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("could not reach Gavel server at %s (is it running?): %w", server.Address, err)
		}
		var refused listserverruns.RefusedError
		if errors.As(err, &refused) {
			return refusalExplained(refused, err)
		}
		var noBranch listserverruns.NoDefaultBranchError
		if errors.As(err, &noBranch) {
			err = fmt.Errorf("%w: ask for a branch with --branch or for every branch with --all-branches", err)
		}
		return fmt.Errorf("fetch trends: %w", err)
	}

	entries := entriesOf(result.Runs)

	writer := cmd.OutOrStdout()
	if opts.JSONOutput {
		return writeJSON(writer, answerDTO{Runs: entries, Summary: summaryOf(result.Trend), Notes: result.Notes})
	}
	return writeTable(writer, entries, opts.Project, result)
}

func refusalExplained(refused listserverruns.RefusedError, err error) error {
	if refused.LacksPermission() {
		return fmt.Errorf("the server refused to give the trends (%s): create a token with the read scope (an administrator token also reads) and set it in GAVEL_TOKEN: %w", refused.Reason(), err)
	}
	return fmt.Errorf("the server refused to give the trends: %s: %w", refused.Reason(), err)
}

func entriesOf(runs []listserverruns.RunView) []entry {
	entries := make([]entry, 0, len(runs))
	for _, run := range runs {
		entries = append(entries, entry{
			CommitSHA:        run.CommitSHA,
			Branch:           run.Branch,
			CoveragePercent:  run.CoveragePercent,
			TotalFindings:    run.TotalFindings,
			NewFindings:      run.NewFindings,
			ResolvedFindings: run.ResolvedFindings,
			VerdictOutcome:   run.VerdictOutcome,
			Approved:         run.Approved(),
			JudgedByGate:     run.JudgedByGate,
			CreatedAt:        run.CreatedAt,
		})
	}
	return entries
}

func writeJSON(writer io.Writer, answer answerDTO) error {
	enc := json.NewEncoder(writer)
	enc.SetIndent("", "  ")
	if err := enc.Encode(answer); err != nil {
		return fmt.Errorf("write the trends as JSON: %w", err)
	}
	return nil
}

func scopeOf(result listserverruns.Result) string {
	if result.AllBranches {
		return "all branches"
	}
	return "branch: " + result.Branch
}

func writeTable(writer io.Writer, entries []entry, project string, result listserverruns.Result) error {
	scope := scopeOf(result)
	if len(entries) == 0 {
		if _, err := fmt.Fprintf(writer, "No analysis history found for project %s (%s).", project, scope); err != nil {
			return fmt.Errorf("write the empty history message: %w", err)
		}
		hint := " Run `gavel judge --server` to start collecting data."
		if !result.AllBranches {
			hint = " Use --all-branches to see the runs of other branches, or run `gavel judge --server` on this one."
		}
		if _, err := fmt.Fprintln(writer, hint); err != nil {
			return fmt.Errorf("write the empty history hint: %w", err)
		}
		return nil
	}

	header := fmt.Sprintf("# Trends — %s (last %d runs, %s)\n\n", project, len(entries), scope)
	if _, err := fmt.Fprint(writer, header); err != nil {
		return fmt.Errorf("write the trends title: %w", err)
	}

	columns := newColumns(entries, result.AllBranches)
	if _, err := fmt.Fprintln(writer, columns.header()); err != nil {
		return fmt.Errorf("write the trends header: %w", err)
	}
	if _, err := fmt.Fprintln(writer, columns.separator()); err != nil {
		return fmt.Errorf("write the trends separator: %w", err)
	}
	for _, entry := range entries {
		cov := "  —"
		if entry.CoveragePercent != nil {
			cov = figures.Figure(*entry.CoveragePercent).Text()
		}
		sha := entry.CommitSHA
		if len(sha) > shortSHALength {
			sha = sha[:shortSHALength]
		}
		if _, err := fmt.Fprintln(writer, columns.row(sha, entry, cov)); err != nil {
			return fmt.Errorf("write a trends row: %w", err)
		}
	}

	if _, err := fmt.Fprintln(writer); err != nil {
		return fmt.Errorf("write the trends spacing: %w", err)
	}
	for _, note := range result.Notes {
		if _, err := fmt.Fprintln(writer, note); err != nil {
			return fmt.Errorf("write a note of the trends: %w", err)
		}
	}
	return writeSummary(writer, result.Trend)
}

type columns struct {
	branchWidth int
	withBranch  bool
}

func newColumns(entries []entry, withBranch bool) columns {
	width := len("Branch")
	for _, entry := range entries {
		width = max(width, len(entry.Branch))
	}
	return columns{branchWidth: width, withBranch: withBranch}
}

func (c columns) header() string {
	if c.withBranch {
		return fmt.Sprintf("Commit   | %-*s | Coverage | Findings | New | Fixed | Verdict | When", c.branchWidth, "Branch")
	}
	return "Commit   | Coverage | Findings | New | Fixed | Verdict | When"
}

func (c columns) separator() string {
	if c.withBranch {
		return "---------|-" + strings.Repeat("-", c.branchWidth) + "-|----------|----------|-----|-------|---------|-----"
	}
	return "---------|----------|----------|-----|-------|---------|-----"
}

func (c columns) row(sha string, entry entry, cov string) string {
	rest := fmt.Sprintf("%8s | %8s | %3d | %5d | %-7s | %s",
		cov, findingsText(entry.TotalFindings), entry.NewFindings, entry.ResolvedFindings, verdictText(entry), timeAgo(entry.CreatedAt))
	if c.withBranch {
		return fmt.Sprintf("%-8s | %-*s | %s", sha, c.branchWidth, entry.Branch, rest)
	}
	return fmt.Sprintf("%-8s | %s", sha, rest)
}

func writeSummary(writer io.Writer, trend listserverruns.Trend) error {
	if summary := summaryOf(trend); summary != nil && summary.Coverage != nil {
		if _, err := fmt.Fprintf(writer, "Coverage: %s (%s %s over %d runs, %s)\n",
			figures.Figure(summary.Coverage.Latest).Text(), figures.Figure(summary.Coverage.Change).Direction().Arrow(), figures.Figure(summary.Coverage.Change).Signed(), trend.Runs, summary.Coverage.Direction); err != nil {
			return fmt.Errorf("write the coverage of the trends: %w", err)
		}
	}
	if trend.LatestFindings == nil || trend.FindingsChange == nil {
		if _, err := fmt.Fprintln(writer, "Findings: not measured"); err != nil {
			return fmt.Errorf("write the findings of the trends: %w", err)
		}
	} else if _, err := fmt.Fprintf(writer, "Findings: %d (%s %+d over %d runs, %s)\n",
		*trend.LatestFindings, figures.Figure(float64(*trend.FindingsChange)).Direction().Arrow(), *trend.FindingsChange, trend.Runs, trend.FindingsDirection); err != nil {
		return fmt.Errorf("write the findings of the trends: %w", err)
	}
	if _, err := fmt.Fprintln(writer, passRateText(trend)); err != nil {
		return fmt.Errorf("write the pass rate: %w", err)
	}
	return nil
}

const noGateVerdict = "no gate"

func verdictText(entry entry) string {
	if entry.Approved && !entry.JudgedByGate {
		return noGateVerdict
	}
	return entry.VerdictOutcome
}

func passRateText(trend listserverruns.Trend) string {
	judged := trend.Runs - trend.WithoutGate
	switch {
	case judged == 0:
		return "Pass rate: no run was judged by a quality gate"
	case trend.WithoutGate == 0:
		return fmt.Sprintf("Pass rate: %d/%d", trend.Passed, judged)
	case trend.WithoutGate == 1:
		return fmt.Sprintf("Pass rate: %d/%d (1 run was not judged by a quality gate)", trend.Passed, judged)
	default:
		return fmt.Sprintf("Pass rate: %d/%d (%d runs were not judged by a quality gate)", trend.Passed, judged, trend.WithoutGate)
	}
}

func timeAgo(t time.Time) string {
	dur := time.Since(t)
	switch {
	case dur < time.Minute:
		return "just now"
	case dur < time.Hour:
		return fmt.Sprintf("%dm ago", int(dur.Minutes()))
	case dur < hoursPerDay*time.Hour:
		return fmt.Sprintf("%dh ago", int(dur.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(dur.Hours()/hoursPerDay))
	}
}

func emptyOption(name string) error {
	return fmt.Errorf("--%s was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)", name)
}

func findingsText(count *int) string {
	if count == nil {
		return "—"
	}
	return fmt.Sprint(*count)
}
