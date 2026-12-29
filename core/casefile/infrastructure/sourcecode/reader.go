package sourcecode

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Reader struct{}

func NewReader() *Reader { return &Reader{} }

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

func (Reader) HoldsFile(workspace, file string) bool {
	if workspace == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(file)))
	return err == nil && info.Mode().IsRegular()
}

func (Reader) DeclaresItselfGenerated(workspace, file string) bool {
	if coverage.NewFilePath(file).Language().String() != "go" {
		return false
	}
	content, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return false
	}
	return goGenerated(file, content)
}

func (Reader) executable(workspace, file string) map[int]bool {
	content, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return nil
	}
	switch coverage.NewFilePath(file).Language().String() {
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
