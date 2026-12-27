package list

import "time"

type PleadingSummary struct {
	ID           string
	ProjectID    string
	ProjectKey   string
	Number       int
	Title        string
	Petitioner   string
	SourceBranch string
	TargetBranch string
	CommitSHA    string
	RunBranch    string
	CaseFileID   string
	GateResult   *GateResult
	FiledAt      time.Time
	AmendedAt    time.Time
}
