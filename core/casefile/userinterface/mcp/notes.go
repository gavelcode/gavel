package mcp

import (
	"fmt"
	"slices"
	"strings"
)

type judgeNote struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

func writeNotes(builder *strings.Builder, project string, notes []judgeNote) {
	if len(notes) == 0 {
		return
	}
	fmt.Fprintf(builder, "Notes on %s:\n", project)
	for _, note := range notes {
		fmt.Fprintf(builder, "  - %s\n", note.Text)
	}
	builder.WriteString("\n")
}

type projectNotes struct {
	project    string
	notes      []judgeNote
	incomplete bool
	against    string
}

func notesBlock(projects []projectNotes) string {
	var builder strings.Builder
	for _, each := range projects {
		writeNotes(&builder, each.project, each.notes)
	}
	return builder.String()
}

func againstBlock(projects []projectNotes) string {
	var lines []string
	for _, each := range projects {
		if each.against != "" {
			lines = append(lines, each.project+": "+each.against)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	same := true
	for _, each := range projects {
		same = same && each.against == projects[0].against
	}
	if same {
		return projects[0].against + "\n"
	}
	return strings.Join(lines, "\n") + "\n"
}

func notesAndAgainst(projects []projectNotes) string {
	return notesBlock(projects) + againstBlock(projects)
}

func notesOfLint(resp lintResponse) []projectNotes {
	projects := make([]projectNotes, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectNotes{project: project.Name, notes: project.Notes, incomplete: project.AnalysisIncomplete, against: judgedAgainst(project.judgement)})
	}
	return projects
}

func notesOfJudge(resp judgeResponse) []projectNotes {
	projects := make([]projectNotes, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectNotes{project: project.Name, notes: project.Notes, incomplete: project.AnalysisIncomplete, against: judgedAgainst(project.judgement)})
	}
	return projects
}

func incompleteIn(projects []projectNotes) bool {
	return slices.ContainsFunc(projects, func(each projectNotes) bool { return each.incomplete })
}

func byThePartThatRan(incomplete bool) string {
	if incomplete {
		return " by the part of the analysis that ran"
	}
	return ""
}

type skippedProject struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func saySkipped(skipped []skippedProject, looked bool, answer string) string {
	if len(skipped) == 0 {
		return answer
	}
	parts := make([]string, 0, len(skipped))
	for _, each := range skipped {
		parts = append(parts, each.Name+" ("+each.Reason+")")
	}
	block := "Not looked at: " + strings.Join(parts, "; ") + ".\n\n"
	if !looked {
		return block + "Nothing was looked at.\n"
	}
	return block + answer
}
