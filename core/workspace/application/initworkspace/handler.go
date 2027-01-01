package initworkspace

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
)

type Handler struct {
	deps Dependencies
}

func NewHandler(deps Dependencies) *Handler {
	switch {
	case deps.Files == nil:
		panic("initworkspace: declaration file must not be nil")
	case deps.Loader == nil:
		panic("initworkspace: loader must not be nil")
	case deps.Rules == nil:
		panic("initworkspace: project rules must not be nil")
	case deps.Architecture == nil:
		panic("initworkspace: architecture file must not be nil")
	case deps.Folders == nil:
		panic("initworkspace: workspace folders must not be nil")
	case deps.Installer == nil:
		panic("initworkspace: installer must not be nil")
	case deps.Catalog == nil:
		panic("initworkspace: tool catalog must not be nil")
	}
	return &Handler{deps: deps}
}

type Placement struct {
	Declared   bool
	DeclaredAt string
	WrittenTo  string
}

func (h *Handler) Declaration(workspace, configPath string) Placement {
	path, exists := h.deps.Files.Locate(workspace, configPath)
	return Placement{
		Declared:   exists,
		DeclaredAt: shown(workspace, path),
		WrittenTo:  shown(workspace, h.target(workspace, configPath)),
	}
}

func (h *Handler) Execute(ctx context.Context, command Command) (Result, error) {
	if command.reapplies() {
		return h.reapply(ctx, command)
	}
	return h.start(command)
}

func (h *Handler) start(command Command) (Result, error) {
	placement := h.Declaration(command.workspace, command.configPath)
	if placement.Declared && !command.overwriting {
		return Result{AlreadyDeclared: true, ConfigPath: placement.DeclaredAt, WrittenWithForce: placement.WrittenTo, Name: command.name.String()}, nil
	}
	path := h.target(command.workspace, command.configPath)
	if err := h.refuseToReplaceWhatIsNotADeclaration(command.workspace, path); err != nil {
		return Result{}, err
	}

	languages := answeredLanguages(command.projects)
	plan, err := h.architectureFor(command.workspace, h.languagesWithArchitectureTools(languages))
	if err != nil {
		return Result{}, err
	}
	proposed, summaries, err := h.propose(command, plan)
	if err != nil {
		return Result{}, err
	}

	selection := proposed.Selection()
	modified, modules, byHand, err := h.install(command.workspace, selection, nil)
	if err != nil {
		return Result{}, err
	}
	if err := h.writeStarter(command.workspace, plan); err != nil {
		return Result{}, err
	}
	if err := h.deps.Files.Write(path, proposed); err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrWriteDeclaration, shown(command.workspace, path), err)
	}
	return h.report(command.workspace, path, command.name.String(), summaries, selection, modified, modules, byHand, plan, true), nil
}

func (h *Handler) reapply(ctx context.Context, command Command) (Result, error) {
	if command.keeping {
		return h.reapplyKeeping(ctx, command)
	}
	loaded, err := h.load(ctx, command.workspace, command.source, command.source)
	if err != nil {
		return Result{}, err
	}
	path := h.target(command.workspace, command.configPath)
	if err := h.refuseToReplaceWhatIsNotADeclaration(command.workspace, path); err != nil {
		return Result{}, err
	}
	return h.installFor(command.workspace, loaded, path, func() error {
		return h.deps.Files.Copy(command.source, path)
	})
}

func (h *Handler) Rehearse(ctx context.Context, workspace, declared string) error {
	var options []Option
	if declared != declaration.DefaultPath {
		options = append(options, WithGivenConfigPath(declared))
	}
	command, err := NewReapplyCommand(workspace, declared, options...)
	if err != nil {
		return err
	}
	loaded, err := h.load(ctx, workspace, command.source, command.source)
	if err != nil {
		return err
	}
	path := h.target(workspace, command.configPath)
	if err := h.refuseToReplaceWhatIsNotADeclaration(workspace, path); err != nil {
		return err
	}
	if _, err := h.planArchitecture(workspace, loaded); err != nil {
		return err
	}
	if err := h.deps.Installer.Check(workspace, loaded.Declaration.Selection(), bridgesOf(loaded.View)...); err != nil {
		return fmt.Errorf("%w: %w", ErrInstallBazelFiles, err)
	}
	return nil
}

func (h *Handler) planArchitecture(workspace string, loaded loaddeclaration.Result) (architecturePlan, error) {
	need := loaded.Declaration.NeedingArchitecture()
	plan, err := h.architectureFor(workspace, need.Languages())
	if err != nil {
		return architecturePlan{}, err
	}
	if !need.IsEmpty() && len(plan.covered) == 0 {
		return architecturePlan{}, missingArchitecture(need, plan)
	}
	return plan, nil
}

func (h *Handler) installFor(workspace string, loaded loaddeclaration.Result, path string, writeDeclaration func() error) (Result, error) {
	plan, err := h.planArchitecture(workspace, loaded)
	if err != nil {
		return Result{}, err
	}

	selection := loaded.Declaration.Selection()
	modified, modules, byHand, err := h.install(workspace, selection, bridgesOf(loaded.View))
	if err != nil {
		return Result{}, err
	}
	if err := h.writeStarter(workspace, plan); err != nil {
		return Result{}, err
	}
	if err := writeDeclaration(); err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrWriteDeclaration, shown(workspace, path), err)
	}
	return h.report(workspace, path, loaded.View.DeclarationName, summariesOf(loaded.View), selection, modified, modules, byHand, plan, false), nil
}

func (h *Handler) load(ctx context.Context, workspace, from, named string) (loaddeclaration.Result, error) {
	query, err := loaddeclaration.NewQuery(workspace, loaddeclaration.WithConfigPath(from))
	if err != nil {
		return loaddeclaration.Result{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	loaded, err := h.deps.Loader.Execute(ctx, query)
	if err != nil {
		return loaddeclaration.Result{}, fmt.Errorf("%w: %s: %w", ErrUnreadableSource, named, err)
	}
	return loaded, nil
}

func (h *Handler) install(workspace string, selection map[string][]string, bridges []loaddeclaration.BridgeView) (map[string]bool, []string, []string, error) {
	modified, err := h.deps.Installer.Install(workspace, selection, bridges...)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: %w", ErrInstallBazelFiles, err)
	}
	modules, err := h.deps.Installer.ModulesFor(workspace, selection)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: the modules written: %w", ErrInstallBazelFiles, err)
	}
	byHand, err := h.deps.Installer.ModulesAtAnotherVersion(workspace)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: the modules declared by hand: %w", ErrInstallBazelFiles, err)
	}
	return modified, modules, byHand, nil
}

func (h *Handler) report(workspace, path, name string, projects []ProjectSummary, selection map[string][]string, modified map[string]bool, modules []string, byHand []string, plan architecturePlan, leavingOut bool) Result {
	aspects := h.deps.Catalog.Catalog(selection)
	without, leftOut := h.unchecked(plan, leavingOut)
	return Result{
		ConfigPath:          shown(workspace, path),
		Name:                name,
		Projects:            projects,
		Aspects:             aspects,
		Modules:             modules,
		ByHand:              byHand,
		Modified:            modified,
		Architecture:        plan.state(),
		WithoutArchitecture: without,
		ToolsLeftOut:        leftOut,
	}
}

func (h *Handler) target(workspace, configPath string) string {
	if configPath == "" {
		return filepath.Join(workspace, filepath.FromSlash(declaration.DefaultPath))
	}
	path, _ := h.deps.Files.Locate(workspace, configPath)
	return path
}
