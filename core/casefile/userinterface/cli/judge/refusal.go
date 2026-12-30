package judge

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func (r Runner) MarkWhenRefused(cmd *cobra.Command) {
	validate := cmd.Args
	cmd.Args = func(command *cobra.Command, args []string) error {
		if validate == nil {
			return nil
		}
		return r.markBecause(command, validate(command, args))
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return r.markBecause(command, err)
	})
}

func (r Runner) markBecause(cmd *cobra.Command, refusal error) error {
	if refusal == nil {
		return nil
	}
	workspace, err := r.resolveWorkspace()
	if err != nil {
		return refusal
	}
	options := []judgeworkspace.CommandOption{judgeworkspace.OfUnknownScope()}
	if dry, readErr := cmd.Flags().GetBool("dry-run"); readErr == nil && dry {
		options = append(options, judgeworkspace.DryRun())
	}
	if err := r.handler.LeaveUnfinished(cmd.Context(), workspace, options...); err != nil {
		return fmt.Errorf("%w; %w", refusal, err)
	}
	return refusal
}
