package sourcecode

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

type Reader struct{}

func NewReader() *Reader { return &Reader{} }

func (reader Reader) ExecutableLines(workspace, file string, lines []int) ([]int, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	executable, err := reader.executable(workspace, file)
	if err != nil {
		return nil, err
	}
	var kept []int
	for _, line := range lines {
		if executable[line] {
			kept = append(kept, line)
		}
	}
	return kept, nil
}

func (reader Reader) ExecutableLinesOf(workspace, file string) ([]int, error) {
	executable, err := reader.executable(workspace, file)
	if err != nil {
		return nil, err
	}
	all := make([]int, 0, len(executable))
	for line := range executable {
		all = append(all, line)
	}
	sort.Ints(all)
	return all, nil
}

func (Reader) HoldsFile(workspace, file string) bool {
	if workspace == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(file)))
	return err == nil && info.Mode().IsRegular()
}

func (Reader) DeclaresItselfGenerated(workspace, file string) (bool, error) {
	if coverage.NewFilePath(file).Language().String() != "go" {
		return false, nil
	}
	content, err := readSource(workspace, file)
	if err != nil {
		return false, err
	}
	return goGenerated(file, content), nil
}

func (Reader) TestLinesOf(workspace, file string) ([]int, error) {
	if coverage.NewFilePath(file).Language().String() != "rust" {
		return nil, nil
	}
	content, err := readSource(workspace, file)
	if err != nil {
		return nil, err
	}
	return rustTestLines(workspace, file, content), nil
}

func (Reader) executable(workspace, file string) (map[int]bool, error) {
	content, err := readSource(workspace, file)
	if err != nil {
		return nil, err
	}
	switch coverage.NewFilePath(file).Language().String() {
	case "go":
		if executable := goExecutableLines(file, content); executable != nil {
			return executable, nil
		}
		return nonBlankLines(content), nil
	case "java":
		return approximateExecutableLines(javaProfile, content), nil
	case "python":
		return approximateExecutableLines(pythonProfile, content), nil
	case "typescript", "javascript":
		return approximateExecutableLines(scriptProfile, content), nil
	case "rust":
		return approximateExecutableLines(rustProfile, withoutRustTestCode(workspace, file, content)), nil
	}
	return nonBlankLines(content), nil
}

func readSource(workspace, file string) ([]byte, error) {
	path := filepath.Join(workspace, filepath.FromSlash(file))
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return nil, fmt.Errorf("%w: %s", services.ErrSourceNotThere, file)
	}
	if err != nil {
		return nil, fmt.Errorf("look for the source %s: %w", file, err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the source %s: %w", file, err)
	}
	return content, nil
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
