package listfindings

import (
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Criteria struct {
	ProjectID   string
	CaseFileID  string
	Tool        string
	Severity    string
	Status      string
	FilePath    string
	Fingerprint string
	Gavelspace  string
}

type Filters struct {
	ProjectID   projectvo.ProjectID
	CaseFileID  casefilevo.CaseFileID
	Tool        string
	Severity    finding.Severity
	Status      changes.Status
	FilePath    string
	Fingerprint string
	Gavelspace  string
	ProjectIDs  []projectvo.ProjectID
	Followed    []ProjectBranch
}

type ProjectBranch struct {
	ProjectID projectvo.ProjectID
	Branch    casefilevo.Branch
	Former    []casefilevo.Branch
}
