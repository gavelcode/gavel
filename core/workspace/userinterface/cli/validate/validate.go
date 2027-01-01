package validate

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
)

type WorkspaceResolver func() (string, error)

func NewCommand(resolveWorkspace WorkspaceResolver, handler *validateworkspace.Handler) *cobra.Command {
	if handler == nil {
		panic("validate: handler must not be nil")
	}
	var opts Options
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Check gavel.yaml, the Bazel files and architecture.yml",
		Long: `Read gavel.yaml as a run does, check that the Bazel files gavel installs are in
place (.bazelrc includes, MODULE.bazel entries) and that .gavel/architecture.yml,
when present, can be used. It also asks Bazel (analysis only: nothing is built
and no file is written) whether it accepts the workspace, which can take a while
with a cold cache. What it calls valid can be run.

Bazel runs code of the workspace to answer, as in gavel judge: use it on a
repository that you trust.

Run this after 'gavel init' or when troubleshooting a broken setup.`,
		Example: `  gavel validate`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, opts, resolveWorkspace, handler)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts Options, resolveWorkspace WorkspaceResolver, handler *validateworkspace.Handler) error {
	writer := cmd.OutOrStdout()

	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}
	var queryOptions []validateworkspace.QueryOption
	if cmd.Flags().Changed("config") {
		queryOptions = append(queryOptions, validateworkspace.WithGivenConfigPath(opts.Config))
	}
	query, err := validateworkspace.NewQuery(workspace, queryOptions...)
	if err != nil {
		return fmt.Errorf("build the query to validate %s: %w", workspace, err)
	}
	result, err := handler.Execute(cmd.Context(), query)
	if err != nil {
		return fmt.Errorf("validate %s: %w", workspace, err)
	}

	if len(result.Issues) == 0 {
		return printValid(writer, result)
	}
	return printInvalid(writer, result)
}

func printValid(writer io.Writer, result validateworkspace.Result) error {
	if err := writef(writer, "%s  Gavel structure is valid\n", ui.Success.Render("VALID")); err != nil {
		return err
	}
	for _, layer := range result.Libraries {
		if err := writef(writer, "  %s\n", ui.Dim.Render(fmt.Sprintf("layer %q matches no folder: it can only be a library that rules deny", layer))); err != nil {
			return err
		}
	}
	return writeNotes(writer, result)
}

func writeNotes(writer io.Writer, result validateworkspace.Result) error {
	for _, note := range result.Notes {
		if err := writef(writer, "  %s\n", ui.Dim.Render(note)); err != nil {
			return err
		}
	}
	return nil
}

func printInvalid(writer io.Writer, result validateworkspace.Result) error {
	if err := writef(writer, "%s  Gavel structure has issues\n", ui.Error.Render("INVALID")); err != nil {
		return err
	}
	for _, issue := range result.Issues {
		if err := writef(writer, "  %s %s\n", ui.Dim.Render("·"), issue.Text); err != nil {
			return err
		}
	}
	if err := writeNotes(writer, result); err != nil {
		return err
	}
	for _, advice := range adviceFor(result) {
		if err := writef(writer, "\n%s\n", advice); err != nil {
			return err
		}
	}
	return fmt.Errorf("validation failed")
}

func adviceFor(result validateworkspace.Result) []string {
	present := map[validateworkspace.IssueKind]bool{}
	for _, issue := range result.Issues {
		present[issue.Kind] = true
	}
	var advice []string
	if present[validateworkspace.MissingDeclaration] {
		advice = append(advice, fmt.Sprintf("Run %s to create it.", result.Repair))
	}
	declarationIsGood := !present[validateworkspace.MissingDeclaration] && !present[validateworkspace.Declaration]
	if present[validateworkspace.Structure] && declarationIsGood && result.InitRepairs {
		advice = append(advice, fmt.Sprintf("Run %s to install the Bazel files again.", result.Repair))
	}
	if present[validateworkspace.MissingArchitecture] {
		if result.InitRepairs {
			advice = append(advice, fmt.Sprintf("Write .gavel/architecture.yml, or run %s to propose one from the folders it knows.", result.Repair))
		} else {
			advice = append(advice, "Write .gavel/architecture.yml: gavel init has no folder it knows to propose one from.")
		}
	}
	if present[validateworkspace.Declaration] || present[validateworkspace.Architecture] || present[validateworkspace.ByHand] || present[validateworkspace.BazelRefuses] {
		advice = append(advice, "Correct it by hand: gavel init does not rewrite it.")
	}
	if present[validateworkspace.BazelUnchecked] {
		advice = append(advice, "Make Bazel runnable (or give it the time it needs) and run gavel validate again: what Bazel says about the files is part of the check.")
	}
	return advice
}
