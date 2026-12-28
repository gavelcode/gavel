package latestverdicts

import (
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectCommit struct {
	ProjectID projectvo.ProjectID
	CommitSHA string
	Branch    casefilevo.Branch
}

type Condition struct {
	Name         string
	Operator     string
	Measured     float64
	MeasuredText string
	Limit        float64
	LimitText    string
	Unit         string
	Passed       bool
}

type Ruling struct {
	Subtype    string
	State      string
	Detail     string
	Conditions []Condition
}

type Verdict struct {
	CaseFileID   string
	StartedAt    time.Time
	CommitSeenAt time.Time
	Outcome      string
	Rulings      []Ruling
}

type Result struct {
	Verdicts map[ProjectCommit]Verdict
}

func (r Result) Of(projectID projectvo.ProjectID, commitSHA, branch string) (Verdict, bool) {
	parsed, err := casefilevo.NewBranch(branch)
	if err != nil {
		return Verdict{}, false
	}
	verdict, found := r.Verdicts[ProjectCommit{ProjectID: projectID, CommitSHA: commitSHA, Branch: parsed}]
	return verdict, found
}
