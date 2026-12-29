package showprojects

import (
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

type Counts struct {
	Findings        int
	Violations      int
	Known           bool
	FindingsKnown   bool
	ViolationsKnown bool
}

type Baseline struct {
	Counts     Counts
	Unreadable string
}

type Project struct {
	Project  loaddeclaration.ProjectView
	Baseline Baseline
}

type Result struct {
	View     loaddeclaration.WorkspaceView
	Projects []Project
}

func (r Result) UnreadableBaselines() []string {
	var unreadable []string
	for _, project := range r.Projects {
		if project.Baseline.Unreadable != "" {
			unreadable = append(unreadable, project.Project.Name+": "+project.Baseline.Unreadable)
		}
	}
	return unreadable
}
