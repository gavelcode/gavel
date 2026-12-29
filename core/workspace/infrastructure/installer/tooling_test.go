package installer_test

import "github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"

func allOf(languages ...string) map[string][]string {
	selection := make(map[string][]string, len(languages))
	for _, language := range languages {
		selection[language] = catalog.ToolNamesForLanguage(language)
	}
	return selection
}
