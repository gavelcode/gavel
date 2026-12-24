package latestanalyses

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectBranch struct {
	projectID projectvo.ProjectID
	branch    casefilevo.Branch
}

func NewProjectBranch(projectID projectvo.ProjectID, branch casefilevo.Branch) ProjectBranch {
	return ProjectBranch{projectID: projectID, branch: branch}
}

func (p ProjectBranch) ProjectID() projectvo.ProjectID { return p.projectID }

func (p ProjectBranch) Branch() casefilevo.Branch { return p.branch }
