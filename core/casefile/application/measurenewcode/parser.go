package measurenewcode

type PerLineParser interface {
	ParsePerLine(data []byte) (map[string]map[int]int, error)
}

type SourceCode interface {
	LanguageOf(file string) string
	ExecutableLines(workspace, file string, lines []int) []int
}
