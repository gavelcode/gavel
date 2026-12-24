package sourcecode

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
)

type Reader struct{}

func NewReader() *Reader { return &Reader{} }

func (Reader) LanguageOf(file string) string {
	language, _ := lcov.LanguageOf(file)
	return language
}

func (reader Reader) ExecutableLines(workspace, file string, lines []int) []int {
	if len(lines) == 0 {
		return nil
	}
	executable := reader.executable(workspace, file)
	var kept []int
	for _, line := range lines {
		if executable[line] {
			kept = append(kept, line)
		}
	}
	return kept
}

func (reader Reader) ExecutableLinesOf(workspace, file string) []int {
	executable := reader.executable(workspace, file)
	all := make([]int, 0, len(executable))
	for line := range executable {
		all = append(all, line)
	}
	sort.Ints(all)
	return all
}

func (reader Reader) CountsAsSource(workspace, file string) bool {
	if isTestOrGenerated(file) {
		return false
	}
	if reader.LanguageOf(file) != "go" {
		return true
	}
	content, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return true
	}
	return !goGenerated(file, content)
}

func (reader Reader) executable(workspace, file string) map[int]bool {
	if isTestOrGenerated(file) {
		return nil
	}
	content, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return nil
	}
	switch reader.LanguageOf(file) {
	case "go":
		if executable := goExecutableLines(file, content); executable != nil {
			return executable
		}
		return nonBlankLines(content)
	case "java":
		return approximateExecutableLines(javaProfile, content)
	case "python":
		return approximateExecutableLines(pythonProfile, content)
	case "typescript", "javascript":
		return approximateExecutableLines(scriptProfile, content)
	case "rust":
		return approximateExecutableLines(rustProfile, content)
	}
	return nonBlankLines(content)
}

var testOrGeneratedPaths = []*regexp.Regexp{
	regexp.MustCompile(`_test\.go$`),
	regexp.MustCompile(`(^|/)testdata/`),
	regexp.MustCompile(`\.gen\.(go|ts|tsx)$`),
	regexp.MustCompile(`\.pb\.go$`),
	regexp.MustCompile(`_gen\.go$`),
	regexp.MustCompile(`(^|/)test_[^/]*\.py$`),
	regexp.MustCompile(`_test\.py$`),
	regexp.MustCompile(`(^|/)conftest\.py$`),
	regexp.MustCompile(`_pb2(_grpc)?\.py$`),
	regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$`),
	regexp.MustCompile(`(^|/)__tests__/`),
	regexp.MustCompile(`\.d\.ts$`),
	regexp.MustCompile(`(^|/)src/test/`),
	regexp.MustCompile(`(Test|Tests|IT)\.(java|kt)$`),
	regexp.MustCompile(`(^|/)tests/[^/]*\.rs$`),
	regexp.MustCompile(`_test\.rs$`),
}

func isTestOrGenerated(file string) bool {
	slashed := strings.ReplaceAll(file, `\`, "/")
	for _, pattern := range testOrGeneratedPaths {
		if pattern.MatchString(slashed) {
			return true
		}
	}
	return false
}

func (Reader) PackageOf(workspace, file string) (string, bool) {
	dir := filepath.ToSlash(filepath.Dir(file))
	for {
		for _, name := range []string{"BUILD.bazel", "BUILD"} {
			if info, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(dir), name)); err == nil && !info.IsDir() {
				if dir == "." {
					return "", true
				}
				return dir, true
			}
		}
		if dir == "." || dir == "/" || dir == "" {
			return "", false
		}
		dir = filepath.ToSlash(filepath.Dir(dir))
	}
}

func nonBlankLines(content []byte) map[int]bool {
	lines := make(map[int]bool)
	for index, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) != "" {
			lines[index+1] = true
		}
	}
	return lines
}
