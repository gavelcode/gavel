package storedverdicts

import (
	"fmt"
	"strings"
)

const namedFilesAtMost = 5

func NamedFiles(files []string) string {
	if len(files) <= namedFilesAtMost {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(files[:namedFilesAtMost], ", "), len(files)-namedFilesAtMost)
}
