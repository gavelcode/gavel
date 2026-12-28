package gavelspacetest

type Tools map[string][]string

func (tools Tools) ToolsForLanguage(language string) []string {
	return tools[language]
}
