package judge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/console"
	outputjson "github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/output/json"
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
	workspace, err := runner.resolveWorkspace()
	if err != nil {
		return err
	}
	runner.log.Debug("resolved workspace", "path", workspace)
	if err := runner.handler.LeaveUnfinished(cmd.Context(), workspace, optionsOf(opts, cmd.Flags().Changed)...); err != nil {
		return explained(err)
	}
	if opts.Timeout <= 0 {
		return fmt.Errorf("--timeout must be longer than zero, got %s", opts.Timeout)
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), opts.Timeout)
	defer cancel()
	writer := cmd.OutOrStdout()

	command, err := commandOf(workspace, opts, cmd.Flags().Changed)
	if err != nil {
		return err
	}
	mode := console.Mode{JSON: opts.JSONOutput, Absolute: opts.Absolute, Summary: opts.Summary, SARIFPath: opts.OutputSARIF, LCOVPath: opts.OutputLCOV}
	progress := console.NewProgress(runner.log, writer, cmd.ErrOrStderr(), mode, !opts.JSONOutput && ui.IsTerminal(writer))
	result, err := runner.handler.Execute(ctx, command, progress)
	if err != nil {
		if opts.JSONOutput {
			if written := writeFileAnswer(writer, err); written != nil {
				return written
			}
		}
		return explained(err)
	}

	if err := console.Closing(writer, result.Projects, mode, result.StartedAt); err != nil {
		return fmt.Errorf("write the closing of the run: %w", err)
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
	command, err := judgeworkspace.NewCommand(workspace, optionsOf(opts, changed)...)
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

func optionsOf(opts RunOptions, changed func(string) bool) []judgeworkspace.CommandOption {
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
	return options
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
