package sourcecode

import (
	"sort"
	"strings"
)

func rustTestLines(workspace, file string, content []byte) []int {
	lines, _ := rustTestLinesWithComments(workspace, file, content)
	return lines
}

func rustTestLinesWithComments(workspace, file string, content []byte) ([]int, map[int]int) {
	crate := newRustCrate(workspace)
	crate.withContent(file, content)
	source, _ := crate.parse(file)
	if crate.isWholeTestFile(file, make(map[string]bool)) {
		return linesFrom(1, countLines(string(content))), nil
	}
	lines := make([]int, 0, len(source.testLines))
	for line := range source.testLines {
		lines = append(lines, line)
	}
	sort.Ints(lines)
	return lines, source.comments
}

func linesFrom(first, last int) []int {
	lines := make([]int, 0, last-first+1)
	for line := first; line <= last; line++ {
		lines = append(lines, line)
	}
	return lines
}

func withoutRustTestCode(workspace, file string, content []byte) []byte {
	test, comments := rustTestLinesWithComments(workspace, file, content)
	if len(test) == 0 {
		return content
	}
	isTest := make(map[int]bool, len(test))
	for _, line := range test {
		isTest[line] = true
	}
	source := strings.Split(string(content), "\n")
	for _, line := range test {
		if line > len(source) {
			continue
		}
		source[line-1] = ""
		if end, opens := comments[line]; opens && !isTest[end] {
			source[line-1] = "/*"
		}
	}
	return []byte(strings.Join(source, "\n"))
}
