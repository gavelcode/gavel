package latestverdicts

import (
	"time"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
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
	JudgedByGate bool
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

func (v Verdict) Judged() bool { return v.Outcome != "" }

func (v Verdict) Approves() bool {
	outcome, err := verdict.NewOutcome(v.Outcome)
	return err == nil && outcome.Approves()
}

func (r Ruling) StateOf(condition Condition) string {
	if r.State != verdict.StateFailed.String() {
		return r.State
	}
	if condition.Passed {
		return verdict.StatePassed.String()
	}
	return verdict.StateFailed.String()
}
