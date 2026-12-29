package installer

import "strings"

const gavelBazelrcImport = "%workspace%/.gavel/gavel.bazelrc"

func bazelrcCommands(content string) [][]string {
	var commands [][]string
	for _, line := range strings.Split(joinContinuedLines(content), "\n") {
		if comment := strings.Index(line, "#"); comment >= 0 {
			line = line[:comment]
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			commands = append(commands, fields)
		}
	}
	return commands
}

func importedFile(command []string) (string, bool) {
	if len(command) < 2 || (command[0] != "import" && command[0] != "try-import") {
		return "", false
	}
	return strings.Trim(command[1], `"'`), true
}

func importsGavelBazelrc(content string) bool {
	for _, command := range bazelrcCommands(content) {
		if file, found := importedFile(command); found && file == gavelBazelrcImport {
			return true
		}
	}
	return false
}
