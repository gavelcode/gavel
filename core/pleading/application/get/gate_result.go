package get

type GateCondition struct {
	Label     string
	Operator  string
	Value     string
	Threshold string
	State     string
}

type GateResult struct {
	Passed     bool
	CaseFileID string
	Conditions []GateCondition
}
