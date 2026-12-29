package judge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/lcov"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/render"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/sarif"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

var ErrVerdictFail = errors.New("one or more projects failed the quality gate")

type RunOptions struct {
	Options
	Quick      bool
	TargetFile string
}

func NewRunner(handler *judgeworkspace.Handler, resolveWorkspace WorkspaceResolver, logger *slog.Logger) Runner {
	if handler == nil {
		panic("judge: Handler must not be nil")
	}
	if resolveWorkspace == nil {
		panic("judge: WorkspaceResolver must not be nil")
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return Runner{handler: handler, resolveWorkspace: resolveWorkspace, log: logger}
}

func (r Runner) Run(cmd *cobra.Command, opts RunOptions) error {
	return run(cmd, opts, r)
}

func NewCommand(runner Runner) *cobra.Command {
	opts := Options{}

	cmd := &cobra.Command{
		Use:   "judge",
		Short: "Run analyzers and evaluate quality gate",
		Long: `Run static analyzers as Bazel aspects, collect coverage, check architecture
constraints, and evaluate the quality gate for each project defined in gavel.yaml.

The pipeline for each project:
  1. Run lint aspects (per-language: golangci-lint, PMD, SpotBugs, etc.)
  2. Collect coverage via bazel coverage
  3. Check architecture constraints via archtest aspects
  4. Submit evidence, evaluate quality gate, render verdict

By default, the quality gate evaluates only NEW findings (compared against the
baseline in .gavel/baseline/). Use --absolute to evaluate all findings regardless.
Use --project to analyze a single project, or gavel lint for a findings-only run.

Exit code 0 means all projects passed. Exit code 1 means one or more failed.`,
		Example: `  gavel judge
  gavel judge --project=payments
  gavel judge --absolute
  gavel judge --json
  gavel judge --timeout=10m
  gavel judge --output-sarif report.sarif`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runner.Run(cmd, RunOptions{Options: opts})
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts RunOptions, runner Runner) error {
	if opts.Timeout <= 0 {
		return fmt.Errorf("--timeout must be longer than zero, got %s", opts.Timeout)
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), opts.Timeout)
	defer cancel()
	writer := cmd.OutOrStdout()

	workspace, err := runner.resolveWorkspace()
	if err != nil {
		return err
	}
	runner.log.Debug("resolved workspace", "path", workspace)

	command, err := commandOf(workspace, opts, cmd.Flags().Changed)
	if err != nil {
		return err
	}
	progress := terminal{log: runner.log, writer: writer, stderr: cmd.ErrOrStderr(), opts: opts.Options, interactive: !opts.JSONOutput && ui.IsTerminal(writer)}
	result, err := runner.handler.Execute(ctx, command, progress)
	if err != nil {
		if opts.JSONOutput {
			if written := writeFileAnswer(writer, err); written != nil {
				return written
			}
		}
		return explained(err)
	}

	if err := emitSARIF(writer, result.Projects, opts.Options); err != nil {
		return err
	}
	if err := emitLCOV(writer, result.Projects, opts.Options); err != nil {
		return err
	}
	if !opts.JSONOutput && len(result.Projects) > 1 {
		if _, err := fmt.Fprint(writer, render.SummaryTable(summariesOf(result.Projects), time.Since(result.StartedAt))); err != nil {
			return err
		}
	}
	if result.Unapproved() {
		return ErrVerdictFail
	}
	return nil
}

type flagValue struct{ flag, value string }

func refusedWhenEmpty(changed func(string) bool, given []flagValue) error {
	for _, each := range given {
		if changed(each.flag) && strings.TrimSpace(each.value) == "" {
			return fmt.Errorf("--%s was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)", each.flag)
		}
	}
	return nil
}

func commandOf(workspace string, opts RunOptions, changed func(string) bool) (judgeworkspace.Command, error) {
	if err := refusedWhenEmpty(changed, []flagValue{
		{"output-sarif", opts.OutputSARIF}, {"output-lcov", opts.OutputLCOV},
		{"pr-title", opts.PRTitle}, {"pr-author", opts.PRAuthor}, {"pr-branch", opts.PRBranch}, {"pr-target", opts.PRTarget},
	}); err != nil {
		return judgeworkspace.Command{}, err
	}
	if changed("pr-number") && opts.PRNumber == 0 {
		return judgeworkspace.Command{}, errors.New("--pr-number must be a positive number")
	}
	options := []judgeworkspace.CommandOption{
		judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{
			Number: opts.PRNumber,
			Title:  opts.PRTitle,
			Author: opts.PRAuthor,
			Branch: opts.PRBranch,
			Target: opts.PRTarget,
		}),
	}
	options = append(options, givenOptions(opts, changed)...)
	if opts.Absolute {
		options = append(options, judgeworkspace.Absolute())
	}
	if opts.Quick {
		options = append(options, judgeworkspace.FindingsOnly())
	}
	if opts.NoBaselineUpdate {
		options = append(options, judgeworkspace.WithoutBaselineUpdate())
	}
	if opts.DryRun {
		options = append(options, judgeworkspace.DryRun())
	}
	command, err := judgeworkspace.NewCommand(workspace, options...)
	var empty judgeworkspace.EmptyOptionError
	if errors.As(err, &empty) {
		return judgeworkspace.Command{}, fmt.Errorf("--%s was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)", empty.Option)
	}
	var invalid judgeworkspace.PullRequestError
	if errors.As(err, &invalid) {
		return judgeworkspace.Command{}, errors.New(pullRequestFlagMessage(invalid))
	}
	if err != nil {
		return judgeworkspace.Command{}, fmt.Errorf("build the judge command: %w", err)
	}
	return command, nil
}

func givenOptions(opts RunOptions, changed func(string) bool) []judgeworkspace.CommandOption {
	var given []judgeworkspace.CommandOption
	if changed("server") || opts.ServerURL != "" {
		given = append(given, judgeworkspace.WithServerAddress(opts.ServerURL))
	}
	if changed("token") || opts.ServerToken != "" {
		given = append(given, judgeworkspace.WithServerToken(opts.ServerToken))
	}
	if changed("config") || opts.Config != "" {
		given = append(given, judgeworkspace.WithConfig(opts.Config))
	}
	if changed("project") || opts.Project != "" {
		given = append(given, judgeworkspace.WithProject(opts.Project))
	}
	if changed("target-file") || opts.TargetFile != "" {
		given = append(given, judgeworkspace.WithTargetFile(opts.TargetFile))
	}
	if changed("commit") || opts.CommitSHA != "" {
		given = append(given, judgeworkspace.WithCommit(opts.CommitSHA))
	}
	if changed("branch") || opts.Branch != "" {
		given = append(given, judgeworkspace.WithBranch(opts.Branch))
	}
	return given
}

func pullRequestFlagMessage(invalid judgeworkspace.PullRequestError) string {
	flag := "--pr-" + string(invalid.Field)
	switch invalid.Problem {
	case judgeworkspace.NumberNotPositive:
		return flag + " must be a positive number"
	case judgeworkspace.NumberTooLarge:
		return flag + " must be a number from 1 to 2147483647"
	case judgeworkspace.NeedsTheTitle:
		return flag + " is required with --pr-number: a pull request is filed with a title"
	}
	return flag + " needs --pr-number: it only means something with the number of the pull request"
}

func summariesOf(results []judgeworkspace.ProjectResult) []render.ProjectSummary {
	summaries := make([]render.ProjectSummary, 0, len(results))
	for _, projResult := range results {
		summaries = append(summaries, render.ProjectSummary{
			Name:        projResult.Name,
			Verdict:     projResult.Verdict,
			Findings:    projResult.FindingsCount,
			NewFindings: projResult.Newness.NewFindings,
			Coverage:    projResult.CoveragePercent,
			Violations:  projResult.Newness.TotalViolations,

			NewViolations:        projResult.Newness.NewViolations,
			ArchitectureMeasured: projResult.ArchitectureCollected,
			NotCompared:          notComparedOf(projResult.Newness),

			NotJudged: !projResult.Judged(),

			CoverageDisplay: coverageDisplay(projResult),
		})
	}
	return summaries
}

func warnGateAdopted(stderr io.Writer, results []judgeworkspace.ProjectResult) error {
	for _, projResult := range results {
		if !projResult.GateAdopted {
			continue
		}
		if _, err := fmt.Fprintln(stderr, "warning: "+render.GateAdoptedText(projResult.Name)); err != nil {
			return fmt.Errorf("write warning: %w", err)
		}
	}
	return nil
}

func emitResults(writer io.Writer, results []judgeworkspace.ProjectResult, skipped []judgeworkspace.SkippedProject, opts Options, startedAt time.Time) error {
	if opts.JSONOutput {
		if err := outputjson.Write(writer, results, skipped); err != nil {
			return fmt.Errorf("write the JSON answer: %w", err)
		}
		return nil
	}
	if len(results) == 0 && len(skipped) > 0 {
		if _, err := fmt.Fprintln(writer, "Nothing was looked at: every project was skipped, see the warnings."); err != nil {
			return fmt.Errorf("write the answer: %w", err)
		}
		return nil
	}
	elapsed := time.Since(startedAt)
	for _, projResult := range results {
		if !opts.Summary {
			if _, err := fmt.Fprint(writer, render.Findings(projResult)); err != nil {
				return err
			}
			if _, err := fmt.Fprint(writer, render.CoverageSummary(projResult)); err != nil {
				return err
			}
		}
		for _, note := range projResult.Notes() {
			if _, err := fmt.Fprint(writer, render.Note(note.Text())); err != nil {
				return err
			}
		}
		if !projResult.Judged() {
			if _, err := fmt.Fprint(writer, render.NotJudgedVerdict(projResult.Name, elapsed)); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprint(writer, render.JudgeVerdict(projResult.Verdict, projResult.Name, countsOf(projResult), projResult.CoveragePercent, coverageDisplay(projResult), elapsed)); err != nil {
			return err
		}
		if _, err := fmt.Fprint(writer, render.DeltaSummary(projResult.FindingsCount, projResult.Delta.FindingsDelta, projResult.CoveragePercent, projResult.Delta.CoverageDelta, projResult.Delta.NewCount, projResult.Delta.FixedCount, projResult.Delta.ExistingCount, projResult.Delta.HasPreviousFindings, whyNotCompared(projResult), archSummaryOf(projResult))); err != nil {
			return err
		}
		for i, rl := range projResult.Rulings {
			last := i == len(projResult.Rulings)-1
			if _, err := fmt.Fprint(writer, rulingLine(rl, last)); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprint(writer, judgedLine(projResult)); err != nil {
			return err
		}
		if projResult.GateAdopted {
			if _, err := fmt.Fprint(writer, render.GateAdopted(projResult.Name)); err != nil {
				return err
			}
		}
		if projResult.FirstRun {
			if _, err := fmt.Fprint(writer, render.FirstRunHint()); err != nil {
				return err
			}
		}
	}
	return nil
}

func notComparedOf(newness judgeworkspace.Newness) string {
	if newness.Findings == judgeworkspace.AbsoluteRun {
		return newness.Findings.String()
	}
	return ""
}

func countsOf(result judgeworkspace.ProjectResult) render.Counts {
	return render.Counts{
		Findings:      result.FindingsCount,
		NewFindings:   result.Newness.NewFindings,
		Violations:    result.Newness.TotalViolations,
		NewViolations: result.Newness.NewViolations,
		NotCompared:   notComparedOf(result.Newness),
	}
}

func judgedLine(result judgeworkspace.ProjectResult) string {
	if result.JudgedBy == judgeworkspace.JudgedByServer && result.GateFrom != preparegate.FromNone {
		return render.JudgedByServer(result.ServerURL)
	}
	return render.JudgedWithGate(result.Name, result.GateFrom, result.ServerURL)
}

func coverageDisplay(result judgeworkspace.ProjectResult) render.CoverageDisplay {
	switch {
	case result.CoverageSkipped:
		return render.CoverageOmitted
	case result.NoCoverageData:
		return render.CoverageMissing
	}
	return render.CoverageShown
}

func emitSARIF(writer io.Writer, results []judgeworkspace.ProjectResult, opts Options) error {
	if opts.OutputSARIF == "" {
		return nil
	}
	var report sarif.Report
	for _, r := range results {
		report.Findings = append(report.Findings, r.Findings...)
		report.ToolFailures = append(report.ToolFailures, r.ToolFailures...)
		for _, reported := range r.ReportedTools {
			if !slices.Contains(report.ReportedTools, reported) {
				report.ReportedTools = append(report.ReportedTools, reported)
			}
		}
	}
	if err := sarif.Write(opts.OutputSARIF, report); err != nil {
		return fmt.Errorf("write SARIF output: %w", err)
	}
	if !opts.JSONOutput {
		if _, err := fmt.Fprintf(writer, "\n  SARIF report written to %s\n", opts.OutputSARIF); err != nil {
			return err
		}
	}
	return nil
}

const (
	lcovDirPermission  = 0o755
	lcovFilePermission = 0o644
)

func emitLCOV(writer io.Writer, results []judgeworkspace.ProjectResult, opts Options) error {
	if opts.OutputLCOV == "" {
		return nil
	}
	var files []evidencedto.FileCoverage
	for _, r := range results {
		files = append(files, r.CoverageByFile...)
	}
	merged := lcov.Of(files)
	if len(merged) == 0 {
		return nil
	}
	if err := writeLCOV(opts.OutputLCOV, merged); err != nil {
		return fmt.Errorf("write LCOV output: %w", err)
	}
	if !opts.JSONOutput {
		if _, err := fmt.Fprintf(writer, "\n  LCOV report written to %s\n", opts.OutputLCOV); err != nil {
			return err
		}
	}
	return nil
}

func writeLCOV(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), lcovDirPermission); err != nil {
		return fmt.Errorf("create lcov directory: %w", err)
	}
	return os.WriteFile(path, data, lcovFilePermission)
}

func rulingLine(ruling finalize.RulingView, last bool) string {
	if ruling.WasNotEvaluated() {
		return render.RulingNotEvaluatedLine(ruling.Subtype, last)
	}
	return render.RulingLine(ruling.Subtype, ruling.Passed, ruling.Detail, last)
}

func explained(err error) error {
	var baseline judgeworkspace.BaselineOnServerUnreadableError
	var gate judgeworkspace.GateOnServerUnreadableError
	switch {
	case errors.Is(err, sendtoserver.ErrNotAuthenticated):
		return err
	case errors.Is(err, judgeworkspace.ErrStructureInvalid):
		return errors.New("gavel structure invalid — run `gavel validate` to see what is missing and the command that repairs it")
	case errors.As(err, &baseline):
		return fmt.Errorf("%w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run compares against .gavel/baseline", err)
	case errors.As(err, &gate):
		return fmt.Errorf("%w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run uses the gate of gavel.yaml", err)
	}
	return err
}

func whyNotCompared(result judgeworkspace.ProjectResult) string {
	if result.AnalysisIncomplete() {
		return "the analysis is incomplete"
	}
	return ""
}

func archSummaryOf(result judgeworkspace.ProjectResult) render.ArchSummary {
	return render.ArchSummary{
		Compared: result.Delta.HasArchPrevious,
		Total:    result.Newness.TotalViolations,
		Net:      result.Delta.ViolationsDelta,
		New:      result.Delta.NewViolationsCount,
		Fixed:    result.Delta.FixedViolationsCount,
		Existing: result.Delta.ExistingViolationsCount,
	}
}

func writeFileAnswer(writer io.Writer, err error) error {
	var unbuilt judgeworkspace.NoTargetBuildsFileError
	if errors.As(err, &unbuilt) {
		if written := outputjson.WriteNoTargetBuilds(writer, unbuilt.File, err.Error()); written != nil {
			return fmt.Errorf("write the answer for %s: %w", unbuilt.File, written)
		}
	}
	var nobody judgeworkspace.NobodyAnalysesFileError
	if errors.As(err, &nobody) {
		if written := outputjson.WriteNobodyAnalyses(writer, nobody.File, err.Error()); written != nil {
			return fmt.Errorf("write the answer for %s: %w", nobody.File, written)
		}
	}
	return nil
}
