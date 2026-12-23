package valueobjects

import (
	"fmt"
	"slices"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Tooling struct {
	languages []language.Language
	selection map[string][]string
	bridges   []Bridge
}

func NewTooling(languages []language.Language, selection map[string][]string, bridges []Bridge) (Tooling, error) {
	selectedTools := make(map[string]bool)
	for _, tools := range selection {
		for _, tool := range tools {
			selectedTools[tool] = true
		}
	}
	seen := make(map[string]bool, len(bridges))
	for _, bridge := range bridges {
		if seen[bridge.Name()] {
			return Tooling{}, fmt.Errorf("%w: duplicate bridge name %q", ErrInvalidBridge, bridge.Name())
		}
		seen[bridge.Name()] = true
		if selectedTools[bridge.Name()] {
			return Tooling{}, fmt.Errorf("%w: bridge name %q clashes with the catalog tool of the same name in this project's tooling", ErrInvalidBridge, bridge.Name())
		}
	}
	return Tooling{
		languages: distinctLanguages(languages),
		selection: copySelection(selection),
		bridges:   slices.Clone(bridges),
	}, nil
}

func (tooling Tooling) ForLanguages(languages []language.Language) Tooling {
	return Tooling{
		languages: distinctLanguages(languages),
		selection: copySelection(tooling.selection),
		bridges:   slices.Clone(tooling.bridges),
	}
}

func (tooling Tooling) Languages() []language.Language {
	copied := make([]language.Language, len(tooling.languages))
	copy(copied, tooling.languages)
	return copied
}

func (tooling Tooling) Selection() map[string][]string { return copySelection(tooling.selection) }

func (tooling Tooling) Bridges() []Bridge { return append([]Bridge(nil), tooling.bridges...) }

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

func distinctLanguages(languages []language.Language) []language.Language {
	distinct := make([]language.Language, 0, len(languages))
	for _, candidate := range languages {
		if !slices.ContainsFunc(distinct, candidate.Equal) {
			distinct = append(distinct, candidate)
		}
	}
	return distinct
}
