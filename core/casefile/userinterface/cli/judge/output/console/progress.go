package console

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type Progress struct {
	log         *slog.Logger
	writer      io.Writer
	stderr      io.Writer
	mode        Mode
	interactive bool
}

func NewProgress(log *slog.Logger, writer, stderr io.Writer, mode Mode, interactive bool) Progress {
	return Progress{log: log, writer: writer, stderr: stderr, mode: mode, interactive: interactive}
}

func (t Progress) StructureIssue(issue string) error {
	writer := t.writer
	if t.mode.JSON {
		writer = t.stderr
	}
	if _, err := fmt.Fprintf(writer, "  %s %s\n", ui.Dim.Render("·"), issue); err != nil {
		return fmt.Errorf("write the structure issue: %w", err)
	}
	return nil
}

func (t Progress) BaselinesPrepared(baselines []judgeworkspace.PreparedBaseline) error {
	if t.mode.JSON || t.mode.Absolute {
		return nil
	}
	return printBaselineStatus(t.writer, baselines)
}

func (t Progress) Started() error {
	if t.mode.JSON {
		return nil
	}
	if _, err := fmt.Fprint(t.writer, ui.Header("JUDGE")); err != nil {
		return fmt.Errorf("write the header: %w", err)
	}
	return nil
}

func (t Progress) ProjectStarted(name string, position, total int) error {
	if t.mode.JSON {
		return nil
	}
	if _, err := fmt.Fprintf(t.writer, "\n  %s %s (%d/%d)\n", ui.GoldBar.Render("▸"), name, position, total); err != nil {
		return fmt.Errorf("write the project: %w", err)
	}
	return nil
}

func (t Progress) ProjectSkipped(name, reason string) error {
	if _, err := fmt.Fprintf(t.stderr, "warning: project %s was skipped: %s\n", name, reason); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func (t Progress) Working(step judgeworkspace.Step) func() {
	if !t.interactive {
		return func() {}
	}
	spinner := ui.NewSpinnerWithMessage(t.writer, string(step))
	go func() {
		if err := spinner.Run(); err != nil {
			t.log.Warn("the progress indicator stopped drawing", "error", err)
		}
	}()
	return spinner.Stop
}

func (t Progress) CheckoutWithoutBranch(forThePullRequest bool) error {
	counts := "the run counts for neither the state nor the baseline of a branch"
	if forThePullRequest {
		counts = "the run counts for the pull request but not for the state nor the baseline of a branch"
	}
	if _, err := fmt.Fprintf(t.stderr, "warning: the checkout has no branch, so %s; pass --branch\n", counts); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func (t Progress) DefaultBranchDiffers(ctx context.Context, project string, difference judgeworkspace.DefaultBranchDifference) {
	t.log.With("project", project).WarnContext(ctx, "the default branch on the server differs from gavel.yaml; the server's one is used to judge",
		"server", difference.Server, "gavel.yaml", difference.Declared, "change it with", "PUT /api/v1/projects/"+difference.ProjectKey+"/default-branch")
}

func (t Progress) Judged(result judgeworkspace.Result) error {
	if err := emitResults(t.writer, result.Projects, result.Skipped, t.mode, result.StartedAt); err != nil {
		return err
	}
	if t.mode.JSON {
		return warnGateAdopted(t.stderr, result.Projects)
	}
	return nil
}
