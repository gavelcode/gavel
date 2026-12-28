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
	deps := make(map[string]bool)
	if err := collect(workspace, rootModule, deps, make(map[string]bool)); err != nil {
		return nil, err
	}
	return deps, nil
}

func collect(workspace, relative string, deps, visited map[string]bool) error {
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
			deps[match[1]] = true
		}
	}
	for _, include := range includeRe.FindAllStringSubmatch(content, -1) {
		if err := collect(workspace, filepath.Join(include[1], include[2]), deps, visited); err != nil {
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
