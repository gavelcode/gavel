package latestverdicts

type ProjectCommit struct {
	ProjectID string
	CommitSHA string
}

type Ruling struct {
	Subtype string
	Passed  bool
	Detail  string
}

type Verdict struct {
	Outcome string
	Rulings []Ruling
}

type Result struct {
	Verdicts map[ProjectCommit]Verdict
}
