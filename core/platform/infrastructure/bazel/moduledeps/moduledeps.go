package moduledeps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const rootModule = "MODULE.bazel"

var (
	bazelDepRe = regexp.MustCompile(`\bbazel_dep\s*\(([^)]*)\)`)
	nameRe     = regexp.MustCompile(`\bname\s*=\s*"([^"]+)"`)
	includeRe  = regexp.MustCompile(`\binclude\s*\(\s*"//([^":]*):?([^"]*)"`)
)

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
	content := stripComments(string(data))

	for _, call := range bazelDepRe.FindAllStringSubmatch(content, -1) {
		if match := nameRe.FindStringSubmatch(call[1]); match != nil {
			declarations[match[1]] = append(declarations[match[1]], filepath.ToSlash(relative))
		}
	}
	for _, include := range includeRe.FindAllStringSubmatch(content, -1) {
		if err := collect(workspace, filepath.Join(include[1], include[2]), declarations, visited); err != nil {
			return err
		}
	}
	return nil
}

func stripComments(source string) string {
	var out strings.Builder
	inString := false
	inComment := false
	for _, char := range source {
		switch {
		case inComment:
			if char == '\n' {
				inComment = false
				out.WriteRune(char)
			}
		case char == '"':
			inString = !inString
			out.WriteRune(char)
		case char == '#' && !inString:
			inComment = true
		default:
			out.WriteRune(char)
		}
	}
	return out.String()
}
