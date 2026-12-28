package judge

import (
	"fmt"
	"io"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type terminal struct {
	writer      io.Writer
	stderr      io.Writer
	opts        Options
	interactive bool
}

func (t terminal) StructureIssue(issue string) error {
	if _, err := fmt.Fprintf(t.writer, "  %s %s\n", ui.Dim.Render("·"), issue); err != nil {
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

func (t terminal) Working(step judgeworkspace.Step) func() {
	if !t.interactive {
		return func() {}
	}
	spinner := ui.NewSpinnerWithMessage(t.writer, string(step))
	go spinner.Run()
	return spinner.Stop
}

func (t terminal) Warn(message string) error {
	if _, err := fmt.Fprintln(t.stderr, "warning: "+message); err != nil {
		return fmt.Errorf("write warning: %w", err)
	}
	return nil
}

func (t terminal) Judged(result judgeworkspace.Result) error {
	if err := emitResults(t.writer, result.Projects, t.opts, result.StartedAt); err != nil {
		return err
	}
	if t.opts.JSONOutput {
		return warnGateAdopted(t.stderr, result.Projects)
	}
	return nil
}
