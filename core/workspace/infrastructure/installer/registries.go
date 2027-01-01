package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	gavelRegistryURL = "https://raw.githubusercontent.com/gavelcode/registry/main/"
	bcrRegistryURL   = "https://bcr.bazel.build"
)

var registryCommands = []string{"always", "common", "build"}

func registryDeclared(root, url string) (bool, error) {
	return registryIn(root, filepath.Join(root, ".bazelrc"), url, map[string]bool{})
}

func registryIn(root, path, url string, visited map[string]bool) (bool, error) {
	if visited[path] {
		return false, nil
	}
	visited[path] = true
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", relativeTo(root, path), err)
	}
	found := false
	for _, fields := range bazelrcCommands(string(data)) {
		if imported, isImport := importedFile(fields); isImport {
			declared, err := registryIn(root, strings.ReplaceAll(imported, "%workspace%", root), url, visited)
			if err != nil {
				return false, err
			}
			found = found || declared
			continue
		}
		if len(fields) >= 2 && isRegistryCommand(fields[0]) && registryFlagIn(fields[1:], url) {
			found = true
		}
	}
	return found, nil
}

func relativeTo(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(relative)
}

func isRegistryCommand(command string) bool {
	for _, candidate := range registryCommands {
		if command == candidate {
			return true
		}
	}
	return false
}

func registryFlagIn(flags []string, url string) bool {
	wanted := strings.TrimRight(url, "/")
	for index, flag := range flags {
		value, found := strings.CutPrefix(flag, "--registry=")
		if !found && flag == "--registry" && index+1 < len(flags) {
			value, found = flags[index+1], true
		}
		if found && strings.TrimRight(value, "/") == wanted {
			return true
		}
	}
	return false
}

func joinContinuedLines(content string) string {
	return strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(content)
}
