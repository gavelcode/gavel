package moduledeps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

const rootModule = "MODULE.bazel"

var (
	bazelDepRe = regexp.MustCompile(`\bbazel_dep\s*\(`)
	nameRe     = regexp.MustCompile(`\bname\s*=\s*(?:"([^"]+)"|'([^']+)')`)
	includeRe  = regexp.MustCompile(`\binclude\s*\(`)
	includeArg = regexp.MustCompile(`^\s*(?:"//([^":]*):?([^"]*)"|'//([^':]*):?([^']*)')`)
)

type Dep struct {
	Name  string
	Start int
	End   int
	Code  string
}

func Locate(source string) []Dep {
	code, structure := scan(source)
	var deps []Dep
	for _, found := range bazelDepRe.FindAllStringIndex(structure, -1) {
		end := closing(structure, found[1])
		if end < 0 {
			continue
		}
		name := nameRe.FindStringSubmatch(code[found[1]:end])
		if name == nil {
			continue
		}
		deps = append(deps, Dep{Name: name[1] + name[2], Start: found[0], End: end + 1, Code: code[found[0] : end+1]})
	}
	return deps
}

func includes(source string) [][2]string {
	code, structure := scan(source)
	var found [][2]string
	for _, call := range includeRe.FindAllStringIndex(structure, -1) {
		end := closing(structure, call[1])
		if end < 0 {
			continue
		}
		if match := includeArg.FindStringSubmatch(code[call[1]:end]); match != nil {
			found = append(found, [2]string{match[1] + match[3], match[2] + match[4]})
		}
	}
	return found
}

func closing(structure string, from int) int {
	depth := 1
	for index := from; index < len(structure); index++ {
		switch structure[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func Detect(workspace string) (map[string]bool, error) {
	declarations, err := Declarations(workspace)
	if err != nil {
		return nil, err
	}
	deps := make(map[string]bool, len(declarations))
	for module := range declarations {
		deps[module] = true
	}
	return deps, nil
}

func Declarations(workspace string) (map[string][]string, error) {
	declarations := make(map[string][]string)
	if err := collect(workspace, rootModule, declarations, make(map[string]bool)); err != nil {
		return nil, err
	}
	return declarations, nil
}

func collect(workspace, relative string, declarations map[string][]string, visited map[string]bool) error {
	if visited[relative] {
		return nil
	}
	visited[relative] = true

	data, err := os.ReadFile(filepath.Join(workspace, relative))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the module file %s to know the declared dependencies: %w", relative, err)
	}
	source := string(data)

	for _, dep := range Locate(source) {
		declarations[dep.Name] = append(declarations[dep.Name], filepath.ToSlash(relative))
	}
	for _, include := range includes(source) {
		if err := collect(workspace, filepath.Join(include[0], include[1]), declarations, visited); err != nil {
			return err
		}
	}
	return nil
}

func scan(source string) (string, string) {
	code := []byte(source)
	structure := []byte(source)
	var quote byte
	inComment := false
	for index := 0; index < len(source); index++ {
		char := source[index]
		switch {
		case inComment:
			if char == '\n' {
				inComment = false
				continue
			}
			code[index] = ' '
			structure[index] = ' '
		case quote != 0 && char == '\\':
			structure[index] = ' '
			if index+1 < len(source) {
				index++
				structure[index] = ' '
			}
		case quote != 0 && char == quote:
			quote = 0
		case quote != 0:
			structure[index] = ' '
		case char == '"' || char == '\'':
			quote = char
		case char == '#':
			inComment = true
			code[index] = ' '
			structure[index] = ' '
		}
	}
	return string(code), string(structure)
}
