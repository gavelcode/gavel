package judge

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type terminal struct {
	log         *slog.Logger
	writer      io.Writer
	stderr      io.Writer
	opts        Options
	interactive bool
}

func (t terminal) StructureIssue(issue string) error {
	writer := t.writer
	if t.opts.JSONOutput {
		writer = t.stderr
	}
	if _, err := fmt.Fprintf(writer, "  %s %s\n", ui.Dim.Render("·"), issue); err != nil {
		return fmt.Errorf("write the structure issue: %w", err)
	}
	return nil
}

func (t terminal) BaselinesPrepared(baselines []judgeworkspace.PreparedBaseline) error {
	if t.opts.JSONOutput || t.opts.Absolute {
		return nil
	}
	return printBaselineStatus(t.writer, baselines)
}

func (t terminal) Started() error {
	if t.opts.JSONOutput {
		return nil
	}
	if _, err := fmt.Fprint(t.writer, ui.Header("JUDGE")); err != nil {
		return fmt.Errorf("write the header: %w", err)
	}
	return nil
}

func (t terminal) ProjectStarted(name string, position, total int) error {
	if t.opts.JSONOutput {
		return nil
	}
	if _, err := fmt.Fprintf(t.writer, "\n  %s %s (%d/%d)\n", ui.GoldBar.Render("▸"), name, position, total); err != nil {
		return fmt.Errorf("write the project: %w", err)
	}
	return nil
}

func (t terminal) ProjectSkipped(name, reason string) error {
	if _, err := fmt.Fprintf(t.stderr, "warning: project %s was skipped: %s\n", name, reason); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func (t terminal) Working(step judgeworkspace.Step) func() {
	if !t.interactive {
		return func() {}
	}
	spinner := ui.NewSpinnerWithMessage(t.writer, string(step))
	go spinner.Run()
	return spinner.Stop
}

func (t terminal) CheckoutWithoutBranch(forThePullRequest bool) error {
	counts := "the run counts for neither the state nor the baseline of a branch"
	if forThePullRequest {
		counts = "the run counts for the pull request but not for the state nor the baseline of a branch"
	}
	if _, err := fmt.Fprintf(t.stderr, "warning: the checkout has no branch, so %s; pass --branch\n", counts); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func (t terminal) DefaultBranchDiffers(ctx context.Context, project string, difference judgeworkspace.DefaultBranchDifference) {
	t.log.With("project", project).WarnContext(ctx, "the default branch on the server differs from gavel.yaml; the server's one is used to judge",
		"server", difference.Server, "gavel.yaml", difference.Declared, "change it with", "PUT /api/v1/projects/"+difference.ProjectKey+"/default-branch")
}

func (t terminal) Judged(result judgeworkspace.Result) error {
	if err := emitResults(t.writer, result.Projects, result.Skipped, t.opts, result.StartedAt); err != nil {
		return err
	}
	if t.opts.JSONOutput {
		return warnGateAdopted(t.stderr, result.Projects)
	}
	return nil
}
