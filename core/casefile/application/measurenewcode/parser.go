package measurenewcode

type SourceCode interface {
	PackageOf(workspace, file string) (string, bool)
	ExecutableLines(workspace, file string, lines []int) ([]int, error)
}
