package list

import "time"

type ProjectSummary struct {
	ID             string
	Key            string
	Name           string
	DefaultBranch  string
	AnalysedBranch string
	LatestVerdict  string
	JudgedByGate   bool
	TotalFindings  *int
	CreatedAt      time.Time
}
