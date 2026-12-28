package list

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Criteria struct {
	ProjectID  string
	ProjectKey projectvo.Key
	Gavelspace string
	Branch     string
	OnlyState  bool
}

type Filters struct {
	ProjectID  projectvo.ProjectID
	Branch     casefilevo.Branch
	InProjects []projectvo.ProjectID
	OnlyState  bool
}
