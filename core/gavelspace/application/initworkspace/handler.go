package initworkspace

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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

const defaultDeclaration = ".gavel/gavel.yaml"

func (h *Handler) IsDeclared(workspace, configPath string) (string, bool) {
	path, exists := h.deps.Files.Locate(workspace, inWorkspace(workspace, configPath))
	return shown(workspace, path), exists
}

func target(workspace, configPath string) string {
	if configPath != "" {
		return inWorkspace(workspace, configPath)
	}
	return filepath.Join(workspace, filepath.FromSlash(defaultDeclaration))
}

func (h *Handler) Execute(ctx context.Context, command Command) (Result, error) {
	if command.reapplies() {
		return h.reapply(ctx, command)
	}
	return h.start(command)
}

func (h *Handler) start(command Command) (Result, error) {
	declaredAt, exists := h.IsDeclared(command.workspace, command.configPath)
	if exists && !command.overwriting {
		return Result{AlreadyDeclared: true, ConfigPath: declaredAt, Name: command.name.String()}, nil
	}
	path := target(command.workspace, command.configPath)
	display := shown(command.workspace, path)

	languages := answeredLanguages(command.projects)
	plan, err := h.architectureFor(command.workspace, h.withArchtest(languages))
	if err != nil {
		return Result{}, err
	}

	declaration, summaries, err := h.proposal(command, plan)
	if err != nil {
		return Result{}, err
	}
	declaration.ConfigPath = path

	modified, err := h.deps.Installer.Install(command.workspace, languages)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInstallBazelFiles, err)
	}
	if err := h.writeStarter(command.workspace, plan); err != nil {
		return Result{}, err
	}
	if err := h.deps.Files.Write(path, declaration); err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrWriteDeclaration, display, err)
	}
	aspects, binaries := h.deps.Catalog.Catalog(languages)
	without, leftOut := h.unchecked(plan, true)
	return Result{
		ConfigPath:          display,
		Name:                command.name.String(),
		Projects:            summaries,
		Aspects:             aspects,
		Binaries:            binaries,
		Modified:            modified,
		Architecture:        plan.state(),
		WithoutArchitecture: without,
		ToolsLeftOut:        leftOut,
	}, nil
}

func (h *Handler) reapply(ctx context.Context, command Command) (Result, error) {
	query, err := loadgavelspace.NewQuery(command.workspace, loadgavelspace.WithConfigPath(command.source))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	loaded, err := h.deps.Loader.Execute(ctx, query)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrUnreadableSource, command.source, err)
	}

	path := target(command.workspace, command.configPath)
	display := shown(command.workspace, path)
	view := loaded.View

	selecting := map[string][]selection{}
	var tooling []string
	var bridges []loadgavelspace.BridgeView
	summaries := make([]ProjectSummary, 0, len(view.Projects))
	for _, project := range view.Projects {
		languages := sortedKeys(project.ToolSelection)
		summaries = append(summaries, ProjectSummary{Name: project.Name, Pattern: project.TargetPattern, Languages: languages})
		for _, language := range languages {
			if !slices.Contains(tooling, language) {
				tooling = append(tooling, language)
			}
			if reading := toolsReadingTheFile(project.ToolSelection[language]); len(reading) > 0 {
				selecting[language] = append(selecting[language], selection{project: project.Name, tools: reading})
			}
		}
		bridges = append(bridges, project.Bridges...)
	}

	needing := sortedKeys(selecting)
	plan, err := h.architectureFor(command.workspace, needing)
	if err != nil {
		return Result{}, err
	}
	if len(needing) > 0 && len(plan.covered) == 0 {
		return Result{}, missingArchitecture(selecting)
	}

	modified, err := h.deps.Installer.Install(command.workspace, tooling, bridges...)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInstallBazelFiles, err)
	}
	if err := h.writeStarter(command.workspace, plan); err != nil {
		return Result{}, err
	}
	if err := h.deps.Files.Copy(command.source, path); err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrWriteDeclaration, display, err)
	}
	aspects, binaries := h.deps.Catalog.Catalog(tooling)
	without, leftOut := h.unchecked(plan, false)
	return Result{
		ConfigPath:          display,
		Name:                view.GavelspaceName,
		Projects:            summaries,
		Aspects:             aspects,
		Binaries:            binaries,
		Modified:            modified,
		Architecture:        plan.state(),
		WithoutArchitecture: without,
		ToolsLeftOut:        leftOut,
	}, nil
}

type architecturePlan struct {
	needing []string
	kept    bool
	starter *archpolicy.Starter
	covered []string
}

func (p architecturePlan) state() ArchitectureState {
	switch {
	case p.kept:
		return ArchitectureKept
	case p.starter != nil:
		return ArchitectureCreated
	default:
		return ArchitectureAbsent
	}
}

func (p architecturePlan) archtestFor(language string) bool {
	return slices.Contains(p.covered, language)
}

func (h *Handler) architectureFor(workspace string, needing []string) (architecturePlan, error) {
	plan := architecturePlan{needing: needing}
	_, err := h.deps.Architecture.LoadPolicy(workspace)
	switch {
	case err == nil:
		plan.kept = true
		plan.covered = slices.Clone(needing)
		return plan, nil
	case !errors.Is(err, loadgavelspace.ErrNoArchPolicy):
		return architecturePlan{}, fmt.Errorf("%w: %w", ErrUnusableArchitecture, err)
	}

	if len(needing) == 0 {
		return plan, nil
	}
	walk := h.deps.Folders.Walk(workspace)
	starter, found := archpolicy.NewStarter(needing, walk.Folders())
	if found {
		plan.starter = &starter
		for _, language := range needing {
			if starter.Covers(language) {
				plan.covered = append(plan.covered, language)
			}
		}
	}
	if walkErr := walk.Err(); walkErr != nil && len(plan.covered) < len(needing) {
		return architecturePlan{}, fmt.Errorf("%w: a folder of the repository could not be read, so the layers may exist: %w", ErrMissingArchitecture, walkErr)
	}
	return plan, nil
}

func (h *Handler) writeStarter(workspace string, plan architecturePlan) error {
	if plan.starter == nil {
		return nil
	}
	if err := h.deps.Architecture.Write(workspace, plan.starter.Policy()); err != nil {
		return fmt.Errorf("%w: .gavel/architecture.yml: %w", ErrWriteDeclaration, err)
	}
	return nil
}

func (h *Handler) unchecked(plan architecturePlan, leavingOut bool) ([]UncheckedLanguage, []string) {
	if plan.kept {
		return nil, nil
	}
	var languages []UncheckedLanguage
	var all []string
	for _, language := range plan.needing {
		if plan.archtestFor(language) {
			continue
		}
		var tools []string
		if leavingOut {
			tools = toolsReadingTheFile(h.deps.Catalog.ToolsForLanguage(language))
		}
		languages = append(languages, UncheckedLanguage{Language: language, Folders: archpolicy.ConventionOf(language).Folders(), Tools: tools})
		for _, tool := range tools {
			if !slices.Contains(all, tool) {
				all = append(all, tool)
			}
		}
	}
	slices.Sort(all)
	return languages, all
}

type selection struct {
	project string
	tools   []string
}

func toolsReadingTheFile(tools []string) []string {
	var reading []string
	for _, tool := range tools {
		if analysisplan.Tool(tool).ReadsArchitectureFile() && !slices.Contains(reading, tool) {
			reading = append(reading, tool)
		}
	}
	slices.Sort(reading)
	return reading
}

func (h *Handler) withArchtest(languages []string) []string {
	var needing []string
	for _, language := range languages {
		if len(toolsReadingTheFile(h.deps.Catalog.ToolsForLanguage(language))) > 0 {
			needing = append(needing, language)
		}
	}
	return needing
}

func (h *Handler) proposal(command Command, plan architecturePlan) (loadgavelspace.Declaration, []ProjectSummary, error) {
	projects := declaredproject.Projects{}
	summaries := make([]ProjectSummary, 0, len(command.projects))
	for index, answer := range command.projects {
		project, err := h.declare(answer, plan)
		if err != nil {
			return loadgavelspace.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		projects, err = projects.Add(project)
		if err != nil {
			return loadgavelspace.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		if _, err := h.deps.Rules.Preview(tenant.LocalTenantID, project); err != nil {
			return loadgavelspace.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		summaries = append(summaries, ProjectSummary{Name: answer.Name, Pattern: answer.Pattern, Languages: slices.Clone(answer.Languages)})
	}
	declared, err := workspace.New(valueobjects.ServerConfig{}, nil)
	if err != nil {
		return loadgavelspace.Declaration{}, nil, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	return loadgavelspace.Declaration{TenantID: tenant.LocalTenantID, Name: command.name, Projects: projects, Workspace: declared}, summaries, nil
}

func (h *Handler) declare(answer ProjectAnswer, plan architecturePlan) (declaredproject.Project, error) {
	pattern, err := projectvo.NewTargetPattern(answer.Pattern)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("pattern: %w", err)
	}
	selection := make(map[string][]string, len(answer.Languages))
	for _, language := range answer.Languages {
		tools := h.toolsFor(language, plan)
		if len(tools) == 0 {
			return declaredproject.Project{}, fmt.Errorf("language %q has no tool to run", language)
		}
		selection[language] = tools
	}
	scope, err := projectvo.NewScope(pattern, nil)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("scope: %w", err)
	}
	analysis, err := analysisplan.NewPlan(scope, selection, nil, analysisplan.CoverageOptions{})
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("analysis plan: %w", err)
	}
	project, err := declaredproject.New(answer.Name, pattern, answer.Languages, declaredproject.StarterGate(selection), analysis)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("project: %w", err)
	}
	return project, nil
}

func (h *Handler) toolsFor(language string, plan architecturePlan) []string {
	var tools []string
	for _, tool := range h.deps.Catalog.ToolsForLanguage(language) {
		if analysisplan.Tool(tool).ReadsArchitectureFile() && !plan.archtestFor(language) {
			continue
		}
		tools = append(tools, tool)
	}
	return tools
}

func missingArchitecture(selecting map[string][]selection) error {
	var names, tools []string
	looked := make([]string, 0, len(selecting))
	for _, language := range sortedKeys(selecting) {
		for _, chosen := range selecting[language] {
			if quoted := fmt.Sprintf("%q", chosen.project); !slices.Contains(names, quoted) {
				names = append(names, quoted)
			}
			for _, tool := range chosen.tools {
				if !slices.Contains(tools, tool) {
					tools = append(tools, tool)
				}
			}
		}
		looked = append(looked, fmt.Sprintf("%s: %s", language, strings.Join(archpolicy.ConventionOf(language).Folders(), ", ")))
	}
	slices.Sort(tools)
	noun, verb := "project", "selects"
	if len(names) > 1 {
		noun, verb = "projects", "select"
	}
	joined := strings.Join(tools, " and ")
	return fmt.Errorf("%w: %s %s %s %s and there is no .gavel/architecture.yml, nor any folder gavel knows to propose one (%s): write .gavel/architecture.yml, or take %s out of its tooling",
		ErrMissingArchitecture, noun, strings.Join(names, ", "), verb, joined, strings.Join(looked, "; "), joined)
}

func answeredLanguages(projects []ProjectAnswer) []string {
	var languages []string
	for _, project := range projects {
		for _, language := range project.Languages {
			if !slices.Contains(languages, language) {
				languages = append(languages, language)
			}
		}
	}
	return languages
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func inWorkspace(workspace, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(workspace, path)
}

func shown(workspace, path string) string {
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}
