package initgavel

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

type WorkspaceResolver func() (string, error)

const (
	gavelBazelrc        = ".gavel/gavel.bazelrc"
	gavelModule         = ".gavel/gavel.MODULE.bazel"
	architectureFile    = ".gavel/architecture.yml"
	totalPhases         = 3
	defaultProjectLabel = "gavel-project"
)

func NewCommand(resolveWorkspace WorkspaceResolver, handler *initworkspace.Handler, questions Questions) *cobra.Command {
	if handler == nil {
		panic("initgavel: handler must not be nil")
	}
	if questions == nil {
		panic("initgavel: questions must not be nil")
	}
	opts := Options{}
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize Gavel configuration for this Bazel workspace",
		Long: `Initialize Gavel in the current Bazel workspace. Creates gavel.yaml with
project definitions, registers analysis aspects in .bazelrc, and installs tool
dependencies in MODULE.bazel.

Interactive by default: prompts for the project name and project definitions.
Use --from to re-apply an existing gavel.yaml non-interactively (CI, scripting).
Use --keep-declaration with --from to install for the declaration of the workspace
without ever changing it: any difference is refused.`,
		Example: `  gavel init
  gavel init --from=gavel.yaml
  gavel init --from=gavel.yaml --keep-declaration
  gavel init --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, opts, resolveWorkspace, handler, questions)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts Options, resolveWorkspace WorkspaceResolver, handler *initworkspace.Handler, questions Questions) error {
	if cmd.Flags().Changed("from") && strings.TrimSpace(opts.From) == "" {
		return errors.New("--from needs the path of the gavel.yaml to re-apply; run gavel init without it to answer the questions")
	}
	if cmd.Flags().Changed("config") && strings.TrimSpace(opts.Config) == "" {
		return errors.New("the config path was given empty: give the path of the gavel.yaml, or leave --config out")
	}
	if opts.KeepDeclaration && opts.From == "" {
		return errors.New("--keep-declaration needs --from=<the gavel.yaml of the workspace>: it installs for a declaration that already exists and changes none")
	}
	writer := cmd.OutOrStdout()
	if err := write(writer, ui.Header("INIT")); err != nil {
		return err
	}

	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}
	placement := handler.Declaration(workspace, opts.Config)

	var command initworkspace.Command
	if opts.From != "" {
		command, err = reapplying(workspace, opts, cmd.Flags().Changed("config"))
	} else {
		if placement.Declared && !opts.Force {
			if err := printConfigPhase(writer); err != nil {
				return err
			}
			return write(writer, existingConfig(placement.DeclaredAt, placement.WrittenTo)+repairAdvice(loaddeclaration.ReapplyCommand(placement.DeclaredAt)))
		}
		command, err = asking(workspace, opts, cmd.Flags().Changed("config"), questions)
	}
	if err != nil {
		return err
	}

	if err := printConfigPhase(writer); err != nil {
		return err
	}
	result, err := handler.Execute(cmd.Context(), command)
	if err != nil {
		if wErr := write(writer, ui.PhaseItem(placement.WrittenTo, "FAILED", false)); wErr != nil {
			return wErr
		}
		return fmt.Errorf("write %s: %w", placement.WrittenTo, err)
	}
	if result.AlreadyDeclared {
		return write(writer, existingConfig(result.ConfigPath, result.WrittenWithForce)+repairAdvice(loaddeclaration.ReapplyCommand(result.ConfigPath)))
	}
	return printResult(writer, result)
}

func reapplying(workspace string, opts Options, configGiven bool) (initworkspace.Command, error) {
	var options []initworkspace.Option
	if configGiven {
		options = append(options, initworkspace.WithGivenConfigPath(opts.Config))
	}
	if opts.KeepDeclaration {
		options = append(options, initworkspace.KeepingDeclaration())
	}
	command, err := initworkspace.NewReapplyCommand(workspace, opts.From, options...)
	if err != nil {
		return initworkspace.Command{}, fmt.Errorf("reapply %s: %w", opts.From, err)
	}
	return command, nil
}

func asking(workspace string, opts Options, configGiven bool, questions Questions) (initworkspace.Command, error) {
	defaultName := filepath.Base(workspace)
	if defaultName == "." || defaultName == string(filepath.Separator) {
		defaultName = defaultProjectLabel
	}
	name, err := questions.ProjectName(defaultName)
	if err != nil {
		return initworkspace.Command{}, askFailure("ask the project name", err)
	}
	projects, err := questions.Projects()
	if err != nil {
		return initworkspace.Command{}, askFailure("ask the projects", err)
	}
	var options []initworkspace.Option
	if configGiven {
		options = append(options, initworkspace.WithGivenConfigPath(opts.Config))
	}
	if opts.Force {
		options = append(options, initworkspace.Overwriting())
	}
	command, err := initworkspace.NewStartCommand(workspace, name, projects, options...)
	if err != nil {
		return initworkspace.Command{}, fmt.Errorf("initialize %q: %w", name, err)
	}
	return command, nil
}

func askFailure(doing string, err error) error {
	if strings.Contains(err.Error(), "TTY") {
		return errors.New("gavel init needs answers, and there is no terminal to ask them: write the gavel.yaml and run gavel init --from=<its path>, or run gavel init in a terminal")
	}
	return fmt.Errorf("%s: %w", doing, err)
}

func printConfigPhase(writer io.Writer) error {
	if err := write(writer, ui.PhaseHeader(1, totalPhases, "CONFIG", "Writing project configuration")); err != nil {
		return err
	}
	return writef(writer, "  %s\n", ui.Dim.Render("Defines project name, Bazel targets, and language settings."))
}

func printResult(writer io.Writer, result initworkspace.Result) error {
	if err := write(writer, ui.PhaseItem(result.ConfigPath, "WRITTEN", true)); err != nil {
		return err
	}
	if err := printArchitecture(writer, result); err != nil {
		return err
	}

	const phaseBazel = 2
	if err := write(writer, ui.PhaseHeader(phaseBazel, totalPhases, "BAZEL", "Registering analysis aspects")); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem(gavelBazelrc, "WRITTEN", true)); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem(".bazelrc", fileStatus(result.Modified, ".bazelrc", "WRITTEN"), true)); err != nil {
		return err
	}
	for _, name := range otherFilesChanged(result.Modified) {
		if err := write(writer, ui.PhaseItem(name, "WRITTEN", true)); err != nil {
			return err
		}
	}
	for _, aspect := range result.Aspects {
		if err := write(writer, ui.PhaseItem(aspect, "ADDED", true)); err != nil {
			return err
		}
	}

	if err := write(writer, ui.PhaseHeader(totalPhases, totalPhases, "MODULE", "Installing tool dependencies")); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem(gavelModule, "WRITTEN", true)); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem("MODULE.bazel", fileStatus(result.Modified, "MODULE.bazel", "WRITTEN"), true)); err != nil {
		return err
	}
	for _, module := range result.Modules {
		if err := write(writer, ui.PhaseItem(module, "ADDED", true)); err != nil {
			return err
		}
	}

	for _, other := range result.ByHand {
		line := other + " is declared by hand at another version than the one gavel_tools has: gavel init leaves it alone."
		if err := writef(writer, "  %s\n", ui.Dim.Render(line)); err != nil {
			return err
		}
	}

	if err := writef(writer, "\n"); err != nil {
		return err
	}
	if err := writef(writer, "  %s  %s\n", ui.Dim.Render("Project"), ui.Label.Render(result.Name)); err != nil {
		return err
	}
	if err := printProjectSummary(writer, result.Projects); err != nil {
		return err
	}
	return write(writer, ui.Verdict(result.ConfigPath))
}

func printArchitecture(writer io.Writer, result initworkspace.Result) error {
	switch result.Architecture {
	case initworkspace.ArchitectureCreated:
		if err := write(writer, ui.PhaseItem(architectureFile, "WRITTEN", true)); err != nil {
			return err
		}
	case initworkspace.ArchitectureKept:
		if err := write(writer, ui.PhaseItem(architectureFile, "KEPT", true)); err != nil {
			return err
		}
	}
	for _, unchecked := range result.WithoutArchitecture {
		line := fmt.Sprintf("Architecture is not checked for %s: %s.", unchecked.Language, unchecked.Reason)
		if err := writef(writer, "  %s\n", ui.Dim.Render(line)); err != nil {
			return err
		}
	}
	if len(result.WithoutArchitecture) > 0 {
		advice := "Describe its layers in " + architectureFile + "."
		if len(result.ToolsLeftOut) > 0 {
			advice = "Describe your layers in " + architectureFile + " and add " + strings.Join(result.ToolsLeftOut, " and ") + " to the tooling of gavel.yaml."
		}
		if err := writef(writer, "  %s\n", ui.Dim.Render(advice)); err != nil {
			return err
		}
	}
	return nil
}

func otherFilesChanged(modified map[string]bool) []string {
	var names []string
	for name, changed := range modified {
		if changed && name != ".bazelrc" && name != "MODULE.bazel" && name != gavelBazelrc && name != gavelModule {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func fileStatus(modified map[string]bool, name, defaultStatus string) string {
	if modified[name] {
		return defaultStatus
	}
	return "UNCHANGED"
}

func printProjectSummary(writer io.Writer, projects []initworkspace.ProjectSummary) error {
	for _, p := range projects {
		if err := writef(writer, "  %s  %s  %s  %s\n",
			ui.Dim.Render("Project"),
			ui.Label.Render(p.Name),
			ui.Dim.Render(p.Pattern),
			strings.Join(p.Languages, ", "),
		); err != nil {
			return err
		}
	}
	return nil
}
