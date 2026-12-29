package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const lintConfigTarget = "gavel_lint_config"

var lintConfigNameRe = regexp.MustCompile(`\bname\s*=\s*["']` + lintConfigTarget + `["']`)

func lintConfigDeclared(root string) (bool, error) {
	path := rootBuildFile(root)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	return lintConfigNameRe.MatchString(withoutComments(string(data))), nil
}

func withoutComments(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if before, _, found := strings.Cut(line, "#"); found {
			lines[i] = before
		}
	}
	return strings.Join(lines, "\n")
}

func lintConfigIssue(root string) []string {
	declared, err := lintConfigDeclared(root)
	if err != nil {
		return []string{err.Error()}
	}
	if declared {
		return nil
	}
	return []string{fmt.Sprintf("%s does not declare the target %s, which every lint aspect needs (gavel init adds it)", filepath.Base(rootBuildFile(root)), lintConfigTarget)}
}
