package report

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

const sinkGitHubChecks = "github-checks"

type WorkspaceResolver func() (string, error)

type PublisherFactory func(token, repo string) (reportchecks.Publisher, error)

func NewCommand(verdicts storedverdicts.Verdicts, resolveWorkspace WorkspaceResolver, newPublisher PublisherFactory) *cobra.Command {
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
			return run(cmd.Context(), cmd.OutOrStdout(), opts, resolveWorkspace, verdicts, newPublisher)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

type skippedWarning struct{ writer io.Writer }

func (w skippedWarning) Skipped(location string) error {
	_, err := fmt.Fprintf(w.writer, "warning: skipped unparseable %s\n", location)
	return err
}

func run(ctx context.Context, writer io.Writer, opts Options, resolveWorkspace WorkspaceResolver, stored storedverdicts.Verdicts, newPublisher PublisherFactory) error {
	if opts.To != sinkGitHubChecks {
		return fmt.Errorf("unsupported sink %q (only %q is supported)", opts.To, sinkGitHubChecks)
	}

	publisher, err := newPublisher(opts.GithubToken, opts.Repo)
	if err != nil {
		return err
	}

	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}

	cmd, err := reportchecks.NewCommand(workspace, commandOptions(opts)...)
	if err != nil {
		return err
	}
	result, err := reportchecks.NewHandler(stored, publisher).Execute(ctx, cmd, skippedWarning{writer: writer})
	if err != nil {
		return explained(err)
	}

	if _, err := fmt.Fprintf(writer, "Reported %d project(s) to %s: %s\n",
		result.Projects, opts.To, result.URL); err != nil {
		return err
	}
	return nil
}

func commandOptions(opts Options) []reportchecks.CommandOption {
	chosen := []reportchecks.CommandOption{
		reportchecks.WithProject(opts.Project),
		reportchecks.WithCommit(opts.Commit),
		reportchecks.WithCheckName(opts.CheckName),
		reportchecks.WithPullRequest(max(opts.PR, 0)),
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
