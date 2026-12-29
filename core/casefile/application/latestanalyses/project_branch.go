package latestanalyses

import (
	"slices"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectBranch struct {
	projectID projectvo.ProjectID
	branch    casefilevo.Branch
	former    []casefilevo.Branch
}

func NewProjectBranch(projectID projectvo.ProjectID, branch casefilevo.Branch) ProjectBranch {
	return ProjectBranch{projectID: projectID, branch: branch}
}

func (p ProjectBranch) ProjectID() projectvo.ProjectID { return p.projectID }

func (p ProjectBranch) Branch() casefilevo.Branch { return p.branch }

func (p ProjectBranch) WithFormer(former []casefilevo.Branch) ProjectBranch {
	p.former = slices.Clone(former)
	return p
}

func (p ProjectBranch) Former() []casefilevo.Branch { return slices.Clone(p.former) }
