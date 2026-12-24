package list

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Criteria struct {
	ProjectID  string
	Gavelspace string
	Branch     string
}

type Filters struct {
	ProjectID  projectvo.ProjectID
	Branch     casefilevo.Branch
	InProjects []projectvo.ProjectID
}
