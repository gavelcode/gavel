package promises

func checkList(repository string) (state, []string) {
	return load(diskFiles{root: repository})
}

func CheckList(repository string) []string {
	_, problems := checkList(repository)
	return problems
}
