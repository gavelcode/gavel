package getpolicy

type Result struct {
	ProjectID             string
	Name                  string
	DefaultBranch         string
	FormerDefaultBranches []string
	GateRules             []GateRule
}

type GateRule struct {
	Subtype     string
	Strategy    string
	Thresholds  map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}
