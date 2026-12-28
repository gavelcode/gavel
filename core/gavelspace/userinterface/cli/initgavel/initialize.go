package initgavel

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/gavelspace/application/initworkspace"
	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

type WorkspaceResolver func() (string, error)

const (
	gavelBazelrc        = ".gavel/gavel.bazelrc"
	gavelModule         = ".gavel/gavel.MODULE.bazel"
	architectureFile    = ".gavel/architecture.yml"
	defaultConfigPath   = ".gavel/gavel.yaml"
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
Use --from to re-apply an existing gavel.yaml non-interactively (CI, scripting).`,
		Example: `  gavel init
  gavel init --from=gavel.yaml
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
	writer := cmd.OutOrStdout()
	if err := write(writer, ui.Header("INIT")); err != nil {
		return err
	}

	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}
	configPath := opts.Config
	if configPath == "" {
		configPath = defaultConfigPath
	}

	var command initworkspace.Command
	if opts.From != "" {
		command, err = reapplying(workspace, opts)
	} else {
		if declaredAt, declared := handler.IsDeclared(workspace, opts.Config); declared && !opts.Force {
			if err := printConfigPhase(writer); err != nil {
				return err
			}
			return write(writer, ui.ExistingConfig(declaredAt, writtenByForce(declaredAt, opts.Config)))
		}
		command, err = asking(workspace, opts, questions)
	}
	if err != nil {
		return err
	}

	if err := printConfigPhase(writer); err != nil {
		return err
	}
	result, err := handler.Execute(cmd.Context(), command)
	if err != nil {
		if wErr := write(writer, ui.PhaseItem(configPath, "FAILED", false)); wErr != nil {
			return wErr
		}
		return err
	}
	if result.AlreadyDeclared {
		return write(writer, ui.ExistingConfig(result.ConfigPath, writtenByForce(result.ConfigPath, opts.Config)))
	}
	return printResult(writer, result)
}

func writtenByForce(declaredAt, explicit string) string {
	if explicit != "" {
		return declaredAt
	}
	return defaultConfigPath
}

func reapplying(workspace string, opts Options) (initworkspace.Command, error) {
	var options []initworkspace.Option
	if opts.Config != "" {
		options = append(options, initworkspace.WithConfigPath(opts.Config))
	}
	command, err := initworkspace.NewReapplyCommand(workspace, opts.From, options...)
	if err != nil {
		return initworkspace.Command{}, fmt.Errorf("reapply %s: %w", opts.From, err)
	}
	return command, nil
}

func asking(workspace string, opts Options, questions Questions) (initworkspace.Command, error) {
	defaultName := filepath.Base(workspace)
	if defaultName == "." || defaultName == string(filepath.Separator) {
		defaultName = defaultProjectLabel
	}
	name, err := questions.ProjectName(defaultName)
	if err != nil {
		return initworkspace.Command{}, fmt.Errorf("ask the project name: %w", err)
	}
	projects, err := questions.Projects()
	if err != nil {
		return initworkspace.Command{}, fmt.Errorf("ask the projects: %w", err)
	}
	var options []initworkspace.Option
	if opts.Config != "" {
		options = append(options, initworkspace.WithConfigPath(opts.Config))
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

func printConfigPhase(writer io.Writer) error {
	if err := write(writer, ui.PhaseHeader(1, totalPhases, "CONFIG", "Writing project configuration")); err != nil {
		return err
	}
	return writef(writer, "  %s\n", ui.Dim.Render("Defines project name, Bazel targets, and language settings."))
}

func printResult(writer io.Writer, result initworkspace.Result) error {
	if err := write(writer, ui.PhaseItem(result.ConfigPath, "CREATED", true)); err != nil {
		return err
	}
	if err := printArchitecture(writer, result); err != nil {
		return err
	}

	const phaseBazel = 2
	if err := write(writer, ui.PhaseHeader(phaseBazel, totalPhases, "BAZEL", "Registering analysis aspects")); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem(gavelBazelrc, "CREATED", true)); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem(".bazelrc", fileStatus(result.Modified, ".bazelrc", "UPDATED"), true)); err != nil {
		return err
	}
	for _, name := range otherFilesChanged(result.Modified) {
		if err := write(writer, ui.PhaseItem(name, "UPDATED", true)); err != nil {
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
	if err := write(writer, ui.PhaseItem(gavelModule, "CREATED", true)); err != nil {
		return err
	}
	if err := write(writer, ui.PhaseItem("MODULE.bazel", fileStatus(result.Modified, "MODULE.bazel", "UPDATED"), true)); err != nil {
		return err
	}
	for _, binary := range result.Binaries {
		if err := write(writer, ui.PhaseItem(binary, "ADDED", true)); err != nil {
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
		if err := write(writer, ui.PhaseItem(architectureFile, "CREATED", true)); err != nil {
			return err
		}
	case initworkspace.ArchitectureKept:
		if err := write(writer, ui.PhaseItem(architectureFile, "KEPT", true)); err != nil {
			return err
		}
	}
	for _, unchecked := range result.WithoutArchitecture {
		line := fmt.Sprintf("Architecture is not checked for %s: none of the folders gavel knows is there (%s).", unchecked.Language, strings.Join(unchecked.Folders, ", "))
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
