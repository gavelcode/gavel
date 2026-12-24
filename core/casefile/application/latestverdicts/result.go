package latestverdicts

import projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"

type ProjectCommit struct {
	ProjectID projectvo.ProjectID
	CommitSHA string
}

type Condition struct {
	Name     string
	Operator string
	Measured float64
	Limit    float64
	Unit     string
	Passed   bool
}

type Ruling struct {
	Subtype    string
	Passed     bool
	Detail     string
	Conditions []Condition
}

type Verdict struct {
	Outcome string
	Rulings []Ruling
}

type Result struct {
	Verdicts map[ProjectCommit]Verdict
}
