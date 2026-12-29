package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
)

const sinkGitHubChecks = "github-checks"

type WorkspaceResolver func() (string, error)

type ReportsConnector func(token, repo string) (*reportchecks.Handler, error)

func NewCommand(resolveWorkspace WorkspaceResolver, connect ReportsConnector) *cobra.Command {
	opts := Options{}
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Deliver a judged verdict to an external sink (GitHub PR checks)",
		Long: `Read the cached verdict written by 'gavel judge' and deliver it to an external
sink. The only sink today is GitHub Checks: a merge-blocking check run with new
findings annotated inline on the pull-request diff.

'gavel report' never re-runs analysis — run 'gavel judge' first. In GitHub
Actions the built-in GITHUB_TOKEN carries the checks:write permission, so
same-repo pull requests need no extra setup.`,
		Example: `  gavel report
  gavel report --project=payments`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.Context(), cmd.OutOrStdout(), opts, cmd.Flags().Changed, resolveWorkspace, connect)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

type skippedWarning struct{ writer io.Writer }

func (w skippedWarning) Skipped(location string) error {
	if _, err := fmt.Fprintf(w.writer, "warning: skipped unparseable %s\n", location); err != nil {
		return fmt.Errorf("write the warning about %s: %w", location, err)
	}
	return nil
}

func run(ctx context.Context, writer io.Writer, opts Options, changed func(string) bool, resolveWorkspace WorkspaceResolver, connect ReportsConnector) error {
	if opts.To != sinkGitHubChecks {
		return fmt.Errorf("unsupported sink %q (only %q is supported)", opts.To, sinkGitHubChecks)
	}

	if changed("check-name") && strings.TrimSpace(opts.CheckName) == "" {
		return errors.New("--check-name was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)")
	}

	handler, err := connect(opts.GithubToken, opts.Repo)
	if err != nil {
		return err
	}

	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}

	cmd, err := reportchecks.NewCommand(workspace, commandOptions(opts, changed)...)
	var empty reportchecks.EmptyOptionError
	if errors.As(err, &empty) {
		return fmt.Errorf("--%s was given empty: name a value, or leave the flag out (a variable that is not set expands to nothing)", empty.Option)
	}
	if err != nil {
		return fmt.Errorf("build the report command: %w", err)
	}
	result, err := handler.Execute(ctx, cmd, skippedWarning{writer: writer})
	if err != nil {
		return explained(err)
	}

	if _, err := fmt.Fprintf(writer, "Reported %d project(s) to %s: %s (the check %s)\n",
		result.Projects, opts.To, result.URL, passedOrFailed(result.Passed)); err != nil {
		return fmt.Errorf("write the report summary: %w", err)
	}
	return nil
}

func passedOrFailed(passed bool) string {
	if passed {
		return "passed"
	}
	return "failed"
}

func commandOptions(opts Options, changed func(string) bool) []reportchecks.CommandOption {
	chosen := []reportchecks.CommandOption{
		reportchecks.WithCheckName(opts.CheckName),
		reportchecks.WithPullRequest(max(opts.PR, 0)),
	}
	if changed("project") || opts.Project != "" {
		chosen = append(chosen, reportchecks.WithProject(opts.Project))
	}
	if changed("commit") || opts.Commit != "" {
		chosen = append(chosen, reportchecks.WithCommit(opts.Commit))
	}
	if opts.NewOnly {
		chosen = append(chosen, reportchecks.OnlyNew())
	}
	return chosen
}

func explained(err error) error {
	switch {
	case errors.Is(err, reportchecks.ErrNothingToReport):
		return fmt.Errorf("%w: run `gavel judge` first", err)
	case errors.Is(err, reportchecks.ErrNoCommit):
		return fmt.Errorf("%w: pass --commit, or run `gavel judge` where it can detect the commit", err)
	}
	return err
}
