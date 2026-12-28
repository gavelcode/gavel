package declaration

import (
	"slices"
	"strconv"
	"strings"
)

type ArchitectureNeed struct {
	tools     []string
	projects  []string
	languages []string
}

func (n ArchitectureNeed) IsEmpty() bool { return len(n.tools) == 0 }

func (n ArchitectureNeed) Tools() []string { return slices.Clone(n.tools) }

func (n ArchitectureNeed) Projects() []string { return slices.Clone(n.projects) }

func (n ArchitectureNeed) Languages() []string { return slices.Clone(n.languages) }

func (n ArchitectureNeed) Sentence() string {
	quoted := make([]string, 0, len(n.projects))
	for _, name := range n.projects {
		quoted = append(quoted, strconv.Quote(name))
	}
	noun, verb := "project", "selects"
	if len(n.projects) > 1 {
		noun, verb = "projects", "select"
	}
	return noun + " " + strings.Join(quoted, ", ") + " " + verb + " " + n.joinedTools()
}

func (n ArchitectureNeed) TakeOut() string {
	whose := "its"
	if len(n.projects) > 1 {
		whose = "their"
	}
	return "take " + n.joinedTools() + " out of " + whose + " tooling"
}

func (n ArchitectureNeed) joinedTools() string { return strings.Join(n.tools, " and ") }
