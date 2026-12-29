package installer

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	gavelRegistryURL = "https://raw.githubusercontent.com/gavelcode/registry/main/"
	bcrRegistryURL   = "https://bcr.bazel.build"
)

var registryCommands = []string{"always", "common", "build"}

func registryDeclared(root, url string) bool {
	return registryIn(root, filepath.Join(root, ".bazelrc"), url, map[string]bool{})
}

func registryIn(root, path, url string, visited map[string]bool) bool {
	if visited[path] {
		return false
	}
	visited[path] = true
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(joinContinuedLines(string(data)), "\n") {
		fields := strings.Fields(line)
		if comment := indexOfComment(fields); comment >= 0 {
			fields = fields[:comment]
		}
		if len(fields) < 2 {
			continue
		}
		switch {
		case fields[0] == "import" || fields[0] == "try-import":
			imported := strings.ReplaceAll(fields[1], "%workspace%", root)
			if registryIn(root, imported, url, visited) {
				return true
			}
		case isRegistryCommand(fields[0]) && registryFlagIn(fields[1:], url):
			return true
		}
	}
	return false
}

func indexOfComment(fields []string) int {
	for index, field := range fields {
		if strings.HasPrefix(field, "#") {
			return index
		}
	}
	return -1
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
