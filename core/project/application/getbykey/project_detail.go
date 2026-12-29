package getbykey

import "time"

type ProjectDetail struct {
	ID                 string
	Key                string
	Name               string
	DefaultBranch      string
	AnalysedBranch     string
	LatestVerdict      string
	JudgedByGate       bool
	TotalFindings      *int
	CreatedAt          time.Time
	TargetPattern      string
	Languages          []string
	QualityGateRules   []QualityGateRuleView
	QualityGateDecided bool
	SeverityCounts     map[string]int
}
