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

const (
	noteToolFailed     = "tool_failed"
	noteToolIncomplete = "tool_incomplete"
)

func (note judgeNote) stopsTheAnalysis() bool {
	return note.Code == noteToolFailed || note.Code == noteToolIncomplete
}

func anyAnalysisIncomplete(notes ...[]judgeNote) bool {
	return slices.ContainsFunc(slices.Concat(notes...), judgeNote.stopsTheAnalysis)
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
	project string
	notes   []judgeNote
}

func notesBlock(projects []projectNotes) string {
	var builder strings.Builder
	for _, each := range projects {
		writeNotes(&builder, each.project, each.notes)
	}
	return builder.String()
}

func notesOfLint(resp lintResponse) []projectNotes {
	projects := make([]projectNotes, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectNotes{project: project.Name, notes: project.Notes})
	}
	return projects
}

func notesOfJudge(resp judgeResponse) []projectNotes {
	projects := make([]projectNotes, 0, len(resp.Projects))
	for _, project := range resp.Projects {
		projects = append(projects, projectNotes{project: project.Name, notes: project.Notes})
	}
	return projects
}

func incompleteIn(projects []projectNotes) bool {
	return slices.ContainsFunc(projects, func(each projectNotes) bool { return anyAnalysisIncomplete(each.notes) })
}
