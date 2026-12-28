package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/report/checks"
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

	loaded, err := stored.Load(ctx, workspace)
	if errors.Is(err, storedverdicts.ErrNoResults) && len(loaded.Unreadable) == 0 {
		return errors.New("nothing to report: run `gavel judge` first")
	}
	if err != nil && !errors.Is(err, storedverdicts.ErrNoResults) {
		return err
	}
	for _, skipped := range loaded.Unreadable {
		if _, err := fmt.Fprintf(writer, "warning: skipped unparseable %s\n", skipped.Location); err != nil {
			return err
		}
	}

	verdicts := loaded.Verdicts
	unreadable := unreadableProjects(loaded.Unreadable)
	if opts.Project != "" {
		verdicts = filterByProject(verdicts, opts.Project)
		unreadable = filterNames(unreadable, opts.Project)
		if len(verdicts) == 0 && len(unreadable) == 0 {
			return fmt.Errorf("no cached verdict for project %q", opts.Project)
		}
	} else {
		verdicts = commitOfNewestRun(verdicts)
	}

	checkRun := checks.Build(verdicts, checks.Options{
		CheckName:  opts.CheckName,
		HeadSHA:    opts.Commit,
		NewOnly:    opts.NewOnly,
		Unreadable: unreadable,
	})
	if checkRun.HeadSHA == "" {
		return errors.New("no commit SHA to attach the check run to: pass --commit, " +
			"or run `gavel judge` where it can detect the commit")
	}

	publishCmd, err := reportchecks.NewCommand(checkRun, max(opts.PR, 0))
	if err != nil {
		return err
	}
	result, err := reportchecks.NewHandler(publisher).Execute(ctx, publishCmd)
	if err != nil {
		return err
	}

	if _, err := fmt.Fprintf(writer, "Reported %d project(s) to %s: %s\n",
		len(verdicts), opts.To, result.URL); err != nil {
		return err
	}
	return nil
}

func commitOfNewestRun(verdicts []storedverdicts.Verdict) []storedverdicts.Verdict {
	var newest time.Time
	commit := ""
	for position, verdict := range verdicts {
		if position == 0 || verdict.StartedAt.After(newest) {
			newest = verdict.StartedAt
			commit = verdict.CommitSHA
		}
	}
	filtered := make([]storedverdicts.Verdict, 0, len(verdicts))
	for _, verdict := range verdicts {
		if verdict.CommitSHA == commit {
			filtered = append(filtered, verdict)
		}
	}
	return filtered
}

func unreadableProjects(skipped []storedverdicts.Unreadable) []string {
	names := make([]string, 0, len(skipped))
	for _, each := range skipped {
		names = append(names, each.Project)
	}
	return names
}

func filterNames(names []string, wanted string) []string {
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if name == wanted {
			filtered = append(filtered, name)
		}
	}
	return filtered
}

func filterByProject(verdicts []storedverdicts.Verdict, project string) []storedverdicts.Verdict {
	filtered := make([]storedverdicts.Verdict, 0, len(verdicts))
	for _, verdict := range verdicts {
		if verdict.Name == project {
			filtered = append(filtered, verdict)
		}
	}
	return filtered
}
