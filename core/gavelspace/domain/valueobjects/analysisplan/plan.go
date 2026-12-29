package analysisplan

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const ArchitectureTool = "archtest"

var toolsReadingTheArchitectureFile = []string{ArchitectureTool, "dddcheck"}

type Tool string

func (tool Tool) ReadsArchitectureFile() bool {
	return slices.Contains(toolsReadingTheArchitectureFile, string(tool))
}

type Plan struct {
	scope     valueobjects.Scope
	selection map[string][]string
	bridges   []Bridge
	coverage  CoverageOptions
}

func NewPlan(scope valueobjects.Scope, selection map[string][]string, bridges []Bridge, coverage CoverageOptions) (Plan, error) {
	languages := make([]string, 0, len(selection))
	for language := range selection {
		languages = append(languages, language)
	}
	slices.Sort(languages)
	for _, language := range languages {
		if len(selection[language]) == 0 {
			return Plan{}, LanguageWithoutToolsError{language: language}
		}
		listed := make(map[string]bool, len(selection[language]))
		for _, tool := range selection[language] {
			if listed[tool] {
				return Plan{}, fmt.Errorf("%w: language %q lists the tool %q more than once, and Bazel refuses an aspect added more than once", ErrInvalidPlan, language, tool)
			}
			listed[tool] = true
		}
	}
	selectedTools := make(map[string]bool)
	for _, tools := range selection {
		for _, tool := range tools {
			selectedTools[tool] = true
		}
	}
	seen := make(map[string]bool, len(bridges))
	for _, bridge := range bridges {
		if seen[bridge.Name()] {
			return Plan{}, fmt.Errorf("%w: duplicate bridge name %q", ErrInvalidBridge, bridge.Name())
		}
		seen[bridge.Name()] = true
		if selectedTools[bridge.Name()] {
			return Plan{}, fmt.Errorf("%w: bridge name %q clashes with the catalog tool of the same name in this project's tooling", ErrInvalidBridge, bridge.Name())
		}
	}
	return Plan{
		scope:     scope,
		selection: copySelection(selection),
		bridges:   slices.Clone(bridges),
		coverage:  coverage,
	}, nil
}

func (plan Plan) Scope() valueobjects.Scope { return plan.scope }

func (plan Plan) Selection() map[string][]string { return copySelection(plan.selection) }

func (plan Plan) ToolsNeedingArchitectureFile() []string {
	var selected []string
	for _, tools := range plan.selection {
		selected = append(selected, tools...)
	}
	return Tools(selected).ReadingArchitectureFile()
}

type Tools []string

func (tools Tools) ReadingArchitectureFile() []string {
	var reading []string
	for _, tool := range tools {
		if Tool(tool).ReadsArchitectureFile() && !slices.Contains(reading, tool) {
			reading = append(reading, tool)
		}
	}
	slices.Sort(reading)
	return reading
}

func (plan Plan) Bridges() []Bridge { return append([]Bridge(nil), plan.bridges...) }

func (plan Plan) CoverageOptions() CoverageOptions { return plan.coverage }

func copySelection(selection map[string][]string) map[string][]string {
	if selection == nil {
		return nil
	}
	copied := make(map[string][]string, len(selection))
	for languageName, tools := range selection {
		copied[languageName] = slices.Clone(tools)
	}
	return copied
}
