package loaddeclaration

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	projectlanguage "github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type KnownTools interface {
	ToolsForLanguage(language string) []string
}

func RequireKnownTools(known KnownTools, selection map[string][]string) error {
	languages := make([]string, 0, len(selection))
	for language := range selection {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	for _, language := range languages {
		if err := requireKnownToolsOf(known, language, selection[language]); err != nil {
			return fmt.Errorf("tooling: %w", err)
		}
	}
	return nil
}

func requireKnownToolsOf(known KnownTools, language string, tools []string) error {
	if blankLanguage(language) {
		return nil
	}
	available := known.ToolsForLanguage(language)
	for _, tool := range tools {
		if slices.Contains(available, tool) {
			continue
		}
		if len(available) == 0 {
			if lowercase := strings.ToLower(strings.TrimSpace(language)); len(known.ToolsForLanguage(lowercase)) > 0 {
				return fmt.Errorf("language %q: unknown tool %q (languages are written in lowercase: %q)", language, tool, lowercase)
			}
			return fmt.Errorf("language %q: unknown tool %q (no tools are known for this language)", language, tool)
		}
		return fmt.Errorf("language %q: unknown tool %q (known: %s)", language, tool, strings.Join(available, ", "))
	}
	return nil
}

func blankLanguage(language string) bool {
	_, err := projectlanguage.NewLanguage(language)
	return err != nil
}
