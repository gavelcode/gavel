package measurenewcode

type PerLineParser interface {
	ParsePerLine(data []byte) (map[string]map[int]int, error)
}

type SourceCode interface {
	LanguageOf(file string) string
	PackageOf(workspace, file string) (string, bool)
	ExecutableLines(workspace, file string, lines []int) []int
}
