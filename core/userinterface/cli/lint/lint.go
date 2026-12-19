package lint

import (
	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/userinterface/cli/judge"
)

type Runner interface {
	Run(cmd *cobra.Command, opts judge.RunOptions) error
}

func NewCommand(runner Runner) *cobra.Command {
	opts := Options{}

	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Run lint and architecture analyzers and report findings",
		Long: `Run the lint aspects (per-language: golangci-lint, PMD, SpotBugs, etc.) for each
project defined in gavel.yaml, check the architecture rules, and evaluate the quality
gate on findings and architecture violations.

Tests and coverage collection are skipped, so it is faster than gavel judge,
and the cached verdict read by gavel report is left untouched.

By default, the quality gate evaluates only NEW findings (compared against the
baseline in .gavel/baseline/). Use --absolute to evaluate all findings regardless.
Use --affected or --target-file to narrow the run to the Bazel targets that matter.

Exit code 0 means all projects passed. Exit code 1 means one or more failed.`,
		Example: `  gavel lint
  gavel lint --project=payments
  gavel lint --affected
  gavel lint --target-file=core/domain/model.go
  gavel lint --json
  gavel lint --output-sarif report.sarif`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runner.Run(cmd, toRunOptions(opts))
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func toRunOptions(opts Options) judge.RunOptions {
	return judge.RunOptions{
		Options: judge.Options{
			Absolute:         opts.Absolute,
			Branch:           opts.Branch,
			CommitSHA:        opts.CommitSHA,
			Config:           opts.Config,
			Gavelspace:       opts.Gavelspace,
			JSONOutput:       opts.JSONOutput,
			NoBaselineUpdate: opts.NoBaselineUpdate,
			OutputSARIF:      opts.OutputSARIF,
			PRAuthor:         opts.PRAuthor,
			PRBranch:         opts.PRBranch,
			PRNumber:         opts.PRNumber,
			PRTitle:          opts.PRTitle,
			Project:          opts.Project,
			RequireSubmit:    opts.RequireSubmit,
			ServerURL:        opts.ServerURL,
			Summary:          opts.Summary,
			Timeout:          opts.Timeout,
			ServerToken:      opts.ServerToken,
		},
		Quick:      true,
		Affected:   opts.Affected,
		TargetFile: opts.TargetFile,
		BaseRef:    opts.BaseRef,
	}
}
