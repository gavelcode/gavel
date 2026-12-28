package initworkspace

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func (h *Handler) propose(command Command, plan architecturePlan) (declaration.Declaration, []ProjectSummary, error) {
	projects := declaredproject.Projects{}
	summaries := make([]ProjectSummary, 0, len(command.projects))
	for index, answer := range command.projects {
		project, err := h.declare(answer, plan)
		if err != nil {
			return declaration.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		projects, err = projects.Add(project)
		if err != nil {
			return declaration.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		if _, err := h.deps.Rules.Preview(tenant.LocalTenantID, project); err != nil {
			return declaration.Declaration{}, nil, fmt.Errorf("%w: projects[%d] %q: %w", ErrRefusedProject, index, answer.Name, err)
		}
		summaries = append(summaries, ProjectSummary{Name: answer.Name, Pattern: answer.Pattern, Languages: slices.Clone(answer.Languages)})
	}
	declared, err := workspace.New(valueobjects.ServerConfig{}, nil)
	if err != nil {
		return declaration.Declaration{}, nil, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	proposed, err := declaration.New(command.name, projects, declared)
	if err != nil {
		return declaration.Declaration{}, nil, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	return proposed, summaries, nil
}

func (h *Handler) declare(answer ProjectAnswer, plan architecturePlan) (declaredproject.Project, error) {
	pattern, err := projectvo.NewTargetPattern(answer.Pattern)
	if err != nil {
		return declaredproject.Project{}, fmt.Errorf("pattern: %w", err)
	}
	selection := make(map[string][]string, len(answer.Languages))
	for _, language := range answer.Languages {
		tools := declaredproject.ToolCandidates(h.deps.Catalog.ToolsForLanguage(language)).ForStarter(plan.archtestFor(language))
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

func summariesOf(view loadgavelspace.WorkspaceView) []ProjectSummary {
	summaries := make([]ProjectSummary, 0, len(view.Projects))
	for _, project := range view.Projects {
		languages := make([]string, 0, len(project.ToolSelection))
		for language := range project.ToolSelection {
			languages = append(languages, language)
		}
		slices.Sort(languages)
		summaries = append(summaries, ProjectSummary{Name: project.Name, Pattern: project.TargetPattern, Languages: languages})
	}
	return summaries
}

func bridgesOf(view loadgavelspace.WorkspaceView) []loadgavelspace.BridgeView {
	var bridges []loadgavelspace.BridgeView
	for _, project := range view.Projects {
		bridges = append(bridges, project.Bridges...)
	}
	return bridges
}
