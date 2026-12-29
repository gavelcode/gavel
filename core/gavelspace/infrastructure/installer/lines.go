package installer

import "strings"

func includesLine(text string) func(string) bool {
	return func(content string) bool { return hasLine(content, text) }
}

func hasLine(content, text string) bool {
	for _, line := range strings.Split(strings.ReplaceAll(content, "'", "\""), "\n") {
		rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), text)
		if !found {
			continue
		}
		rest = strings.TrimLeft(rest, " \t\r")
		if rest == "" || strings.HasPrefix(rest, "#") {
			return true
		}
	}
	return false
}
