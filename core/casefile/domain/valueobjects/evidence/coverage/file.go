package coverage

import (
	"maps"
	"slices"
)

var unknownLanguage = NewLanguage("other")

type File struct {
	path         string
	language     Language
	lines        map[int]int
	totalLines   int
	coveredLines int
}

func NewFile(path string, language Language, hitsByLine map[int]int) File {
	return File{path: path, language: language, lines: countableLines(hitsByLine)}
}

func countableLines(hitsByLine map[int]int) map[int]int {
	lines := maps.Clone(hitsByLine)
	maps.DeleteFunc(lines, func(line, _ int) bool { return line < 1 })
	return lines
}

func NewSummarizedFile(path string, language Language, totalLines, coveredLines int) File {
	return File{path: path, language: language, totalLines: totalLines, coveredLines: coveredLines}
}

func (f File) Path() string { return f.path }

func (f File) Language() Language {
	if f.path == "" {
		return Language{}
	}
	if f.language.IsZero() {
		return unknownLanguage
	}
	return f.language
}

func (f File) HasLines() bool {
	return len(f.lines) > 0 || f.totalLines > 0
}

func (f File) TotalLines() int {
	if len(f.lines) > 0 {
		return len(f.lines)
	}
	return f.totalLines
}

func (f File) CoveredLines() int {
	if len(f.lines) == 0 {
		return f.coveredLines
	}
	covered := 0
	for _, hits := range f.lines {
		if hits > 0 {
			covered++
		}
	}
	return covered
}

func (f File) NotRunByAnyTest() bool {
	return f.path != "" && f.TotalLines() > 0 && f.CoveredLines() == 0
}

func (f File) Lines() map[int]int {
	return maps.Clone(f.lines)
}

func (f File) CoveredLineNumbers() []int {
	return f.lineNumbers(func(hits int) bool { return hits > 0 })
}

func (f File) UncoveredLineNumbers() []int {
	return f.lineNumbers(func(hits int) bool { return hits <= 0 })
}

func (f File) lineNumbers(wanted func(hits int) bool) []int {
	numbers := make([]int, 0, len(f.lines))
	for line, hits := range f.lines {
		if wanted(hits) {
			numbers = append(numbers, line)
		}
	}
	slices.Sort(numbers)
	return numbers
}

func (f File) WithoutCoverage(executableLines []int) File {
	lines := make(map[int]int, len(executableLines))
	for _, line := range executableLines {
		lines[line] = 0
	}
	return File{path: f.path, language: f.language, lines: countableLines(lines)}
}

func (f File) WithoutLines(dropped []int) File {
	if len(f.lines) == 0 {
		return f
	}
	lines := maps.Clone(f.lines)
	for _, line := range dropped {
		delete(lines, line)
	}
	return File{path: f.path, language: f.language, lines: lines}
}
