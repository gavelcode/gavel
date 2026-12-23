package mcp

import (
	"fmt"
	"strings"
)

type projectToolFailures struct {
	project  string
	failures []judgeToolFailure
}

func incompleteAnalysisNotice(projects []projectToolFailures) string {
	var builder strings.Builder
	for _, project := range projects {
		if len(project.failures) == 0 {
			continue
		}
		if builder.Len() == 0 {
			builder.WriteString("Analysis incomplete — what follows may be missing results, so an absence of findings does not mean the code is clean.\n")
		}
		fmt.Fprintf(&builder, "  %s:\n", project.project)
		for _, failed := range project.failures {
			builder.WriteString("  ")
			writeToolFailure(&builder, failed)
		}
	}
	if builder.Len() == 0 {
		return ""
	}
	builder.WriteString("\n")
	return builder.String()
}

func lintToolFailures(resp lintResponse) []projectToolFailures {
	projects := make([]projectToolFailures, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectToolFailures{project: project.Name, failures: project.ToolFailures})
	}
	return projects
}

func judgeToolFailures(resp judgeResponse) []projectToolFailures {
	projects := make([]projectToolFailures, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectToolFailures{project: project.Name, failures: project.ToolFailures})
	}
	return projects
}
