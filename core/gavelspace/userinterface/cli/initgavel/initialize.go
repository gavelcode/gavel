package initgavel

import (
	"fmt"
	"io"
	"path/filepath"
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
	writer := cmd.OutOrStdout()
	if _, err := fmt.Fprint(writer, ui.Header("INIT")); err != nil {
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
		if !opts.Force && handler.IsDeclared(workspace, opts.Config) {
			if err := printConfigPhase(writer); err != nil {
				return err
			}
			_, err := fmt.Fprint(writer, ui.ExistingConfig(configPath))
			return err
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
		if _, wErr := fmt.Fprint(writer, ui.PhaseItem(configPath, "FAILED", false)); wErr != nil {
			return wErr
		}
		return err
	}
	if result.AlreadyDeclared {
		_, err := fmt.Fprint(writer, ui.ExistingConfig(result.ConfigPath))
		return err
	}
	return printResult(writer, result)
}

func reapplying(workspace string, opts Options) (initworkspace.Command, error) {
	var options []initworkspace.Option
	if opts.Config != "" {
		options = append(options, initworkspace.WithConfigPath(opts.Config))
	}
	return initworkspace.NewReapplyCommand(workspace, opts.From, options...)
}

func asking(workspace string, opts Options, questions Questions) (initworkspace.Command, error) {
	defaultName := filepath.Base(workspace)
	if defaultName == "." || defaultName == string(filepath.Separator) {
		defaultName = defaultProjectLabel
	}
	name, err := questions.ProjectName(defaultName)
	if err != nil {
		return initworkspace.Command{}, err
	}
	projects, err := questions.Projects()
	if err != nil {
		return initworkspace.Command{}, err
	}
	var options []initworkspace.Option
	if opts.Config != "" {
		options = append(options, initworkspace.WithConfigPath(opts.Config))
	}
	if opts.Force {
		options = append(options, initworkspace.Overwriting())
	}
	return initworkspace.NewStartCommand(workspace, name, projects, options...)
}

func printConfigPhase(writer io.Writer) error {
	if _, err := fmt.Fprint(writer, ui.PhaseHeader(1, totalPhases, "CONFIG", "Writing project configuration")); err != nil {
		return err
	}
	_, err := fmt.Fprintf(writer, "  %s\n", ui.Dim.Render("Defines project name, Bazel targets, and language settings."))
	return err
}

func printResult(writer io.Writer, result initworkspace.Result) error {
	if _, err := fmt.Fprint(writer, ui.PhaseItem(result.ConfigPath, "CREATED", true)); err != nil {
		return err
	}
	if err := printArchitecture(writer, result); err != nil {
		return err
	}

	const phaseBazel = 2
	if _, err := fmt.Fprint(writer, ui.PhaseHeader(phaseBazel, totalPhases, "BAZEL", "Registering analysis aspects")); err != nil {
		return err
	}
	if _, err := fmt.Fprint(writer, ui.PhaseItem(gavelBazelrc, "CREATED", true)); err != nil {
		return err
	}
	if _, err := fmt.Fprint(writer, ui.PhaseItem(".bazelrc", fileStatus(result.Modified, ".bazelrc", "UPDATED"), true)); err != nil {
		return err
	}
	for _, aspect := range result.Aspects {
		if _, err := fmt.Fprint(writer, ui.PhaseItem(aspect, "ADDED", true)); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprint(writer, ui.PhaseHeader(totalPhases, totalPhases, "MODULE", "Installing tool dependencies")); err != nil {
		return err
	}
	if _, err := fmt.Fprint(writer, ui.PhaseItem(gavelModule, "CREATED", true)); err != nil {
		return err
	}
	if _, err := fmt.Fprint(writer, ui.PhaseItem("MODULE.bazel", fileStatus(result.Modified, "MODULE.bazel", "UPDATED"), true)); err != nil {
		return err
	}
	for _, binary := range result.Binaries {
		if _, err := fmt.Fprint(writer, ui.PhaseItem(binary, "ADDED", true)); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(writer, "\n"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "  %s  %s\n", ui.Dim.Render("Project"), ui.Label.Render(result.Name)); err != nil {
		return err
	}
	if err := printProjectSummary(writer, result.Projects); err != nil {
		return err
	}
	_, err := fmt.Fprint(writer, ui.Verdict(result.ConfigPath))
	return err
}

func printArchitecture(writer io.Writer, result initworkspace.Result) error {
	switch result.Architecture {
	case initworkspace.ArchitectureCreated:
		if _, err := fmt.Fprint(writer, ui.PhaseItem(architectureFile, "CREATED", true)); err != nil {
			return err
		}
	case initworkspace.ArchitectureKept:
		if _, err := fmt.Fprint(writer, ui.PhaseItem(architectureFile, "KEPT", true)); err != nil {
			return err
		}
	}
	for _, unchecked := range result.WithoutArchitecture {
		line := fmt.Sprintf("Architecture is not checked for %s: none of the folders gavel knows is there (%s).", unchecked.Language, strings.Join(unchecked.Folders, ", "))
		if _, err := fmt.Fprintf(writer, "  %s\n", ui.Dim.Render(line)); err != nil {
			return err
		}
	}
	if len(result.WithoutArchitecture) > 0 {
		advice := "Describe your layers in " + architectureFile + " and add archtest to the tooling of gavel.yaml."
		if _, err := fmt.Fprintf(writer, "  %s\n", ui.Dim.Render(advice)); err != nil {
			return err
		}
	}
	return nil
}

func fileStatus(modified map[string]bool, name, defaultStatus string) string {
	if modified[name] {
		return defaultStatus
	}
	return "UNCHANGED"
}

func printProjectSummary(writer io.Writer, projects []initworkspace.ProjectSummary) error {
	for _, p := range projects {
		if _, err := fmt.Fprintf(writer, "  %s  %s  %s  %s\n",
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
