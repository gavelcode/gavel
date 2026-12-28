package catalog

import "strings"

const archtestAspectSuffix = "_archtest_submission_aspect"

type Aspect struct {
	Name        string
	Path        string
	SARIFSuffix string
	BuildFlags  []string
	Module      string
}

func IsArchtestAspect(name string) bool {
	return strings.HasSuffix(name, archtestAspectSuffix)
}

func AllAspectsForLanguages(languages []string, deps Deps) []Aspect {
	return active().aspects(languages, deps, func(Tool) bool { return true })
}

func LintAspectsForLanguages(languages []string, deps Deps) []Aspect {
	return active().aspects(languages, deps, func(tool Tool) bool { return !IsArchtestAspect(tool.Aspect) })
}

func ArchtestAspectsForLanguages(languages []string, deps Deps) []Aspect {
	return active().aspects(languages, deps, func(tool Tool) bool { return IsArchtestAspect(tool.Aspect) })
}

func AspectPaths(aspects []Aspect) string {
	paths := make([]string, len(aspects))
	for i, aspect := range aspects {
		paths[i] = aspect.Path
	}
	return strings.Join(paths, ",")
}

func AspectNames(languages []string) []string {
	return active().aspectNames(languages)
}

func SelectedAspects(selection map[string][]string, deps Deps) ([]Aspect, error) {
	return active().selectedAspects(selection, deps)
}

func AspectFor(language, tool string, deps Deps) (Aspect, bool) {
	return active().aspectForTool(language, tool, deps)
}

func ToolNameOfAspect(aspect string) (string, bool) {
	return active().toolNameOfAspect(aspect)
}

func ToolNamesForLanguage(language string) []string {
	return active().toolNames(language)
}

func Languages() []string {
	return active().languageNames()
}
