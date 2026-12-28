package judge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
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
	ctx, cancel := context.WithTimeout(cmd.Context(), opts.Timeout)
	defer cancel()
	writer := cmd.OutOrStdout()

	workspace, err := runner.resolveWorkspace()
	if err != nil {
		return err
	}
	runner.log.Debug("resolved workspace", "path", workspace)

	command, err := commandOf(workspace, opts)
	if err != nil {
		return err
	}
	progress := terminal{log: runner.log, writer: writer, stderr: cmd.ErrOrStderr(), opts: opts.Options, interactive: !opts.JSONOutput && ui.IsTerminal(writer)}
	result, err := runner.handler.Execute(ctx, command, progress)
	if err != nil {
		var unbuilt judgeworkspace.NoTargetBuildsFileError
		if opts.JSONOutput && errors.As(err, &unbuilt) {
			if written := outputjson.WriteNoTargetBuilds(writer, unbuilt.File, err.Error()); written != nil {
				return fmt.Errorf("write the answer for %s: %w", unbuilt.File, written)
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

func commandOf(workspace string, opts RunOptions) (judgeworkspace.Command, error) {
	options := []judgeworkspace.CommandOption{
		judgeworkspace.WithConfig(opts.Config),
		judgeworkspace.WithProject(opts.Project),
		judgeworkspace.WithTargetFile(opts.TargetFile),
		judgeworkspace.WithServer(opts.ServerURL, opts.ServerToken),
		judgeworkspace.WithCommit(opts.CommitSHA),
		judgeworkspace.WithBranch(opts.Branch),
		judgeworkspace.WithPullRequest(judgeworkspace.PullRequest{
			Number: max(opts.PRNumber, 0),
			Title:  opts.PRTitle,
			Author: opts.PRAuthor,
			Branch: opts.PRBranch,
			Target: opts.PRTarget,
		}),
	}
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
	if err != nil {
		return judgeworkspace.Command{}, fmt.Errorf("build the judge command: %w", err)
	}
	return command, nil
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

			NewViolations: projResult.Newness.NewViolations,
			NotCompared:   notComparedOf(projResult.Newness),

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

func emitResults(writer io.Writer, results []judgeworkspace.ProjectResult, opts Options, startedAt time.Time) error {
	if opts.JSONOutput {
		return outputjson.Write(writer, results)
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
		if _, err := fmt.Fprint(writer, render.JudgeVerdict(projResult.Verdict, projResult.Name, countsOf(projResult), projResult.CoveragePercent, coverageDisplay(projResult), elapsed)); err != nil {
			return err
		}
		if _, err := fmt.Fprint(writer, render.DeltaSummary(projResult.FindingsCount, projResult.Delta.FindingsDelta, projResult.CoveragePercent, projResult.Delta.CoverageDelta, projResult.Delta.NewCount, projResult.Delta.FixedCount, projResult.Delta.ExistingCount, projResult.Delta.HasPreviousFindings, projResult.Delta.NewViolationsCount, projResult.Delta.FixedViolationsCount, projResult.Delta.ExistingViolationsCount, projResult.Delta.HasArchPrevious)); err != nil {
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
		if projResult.BuildWarning != "" {
			if _, err := fmt.Fprint(writer, render.BuildWarning()); err != nil {
				return err
			}
		}
		if warning := render.CoverageNotes(projResult.CoverageNotes); warning != "" {
			if _, err := fmt.Fprint(writer, render.CoverageWarning(warning)); err != nil {
				return err
			}
		}
		if projResult.NobodyLooked() {
			if _, err := fmt.Fprint(writer, render.NoAnalyzerLooked(projResult.Name, projResult.TargetFile)); err != nil {
				return err
			}
		}
		if unsaid := toolsNotYetSaid(projResult.UnanalyzedTools, projResult.ToolFailures); len(unsaid) > 0 {
			if _, err := fmt.Fprint(writer, render.MissingTargetsWarning(projResult.Name, unsaid)); err != nil {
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
	if result.JudgedBy == judgeworkspace.JudgedByServer {
		return render.JudgedByServer(result.ServerURL)
	}
	return render.JudgedWithGate(result.Name, result.GateFrom, result.ServerURL)
}

func toolsNotYetSaid(unanalyzed []string, failures []evidencedto.ToolFailure) []string {
	said := make(map[string]bool, len(failures))
	for _, failed := range failures {
		said[failed.Tool] = true
	}
	var unsaid []string
	for _, tool := range unanalyzed {
		if !said[tool] {
			unsaid = append(unsaid, tool)
		}
	}
	return unsaid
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
	docs := make([][]byte, 0)
	for _, r := range results {
		docs = append(docs, r.RawSARIFDocs...)
	}
	if err := sarif.Write(opts.OutputSARIF, docs); err != nil {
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
	var merged []byte
	for _, r := range results {
		if len(r.RawLCOV) == 0 {
			continue
		}
		merged = append(merged, r.RawLCOV...)
		if merged[len(merged)-1] != '\n' {
			merged = append(merged, '\n')
		}
	}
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
	case errors.Is(err, judgeworkspace.ErrStructureInvalid):
		return errors.New("gavel structure invalid — run `gavel init` first")
	case errors.As(err, &baseline):
		return fmt.Errorf("%w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run compares against .gavel/baseline", err)
	case errors.As(err, &gate):
		return fmt.Errorf("%w; without a server (--server, GAVEL_SERVER_URL or server.url in gavel.yaml) this run uses the gate of gavel.yaml", err)
	}
	return err
}
