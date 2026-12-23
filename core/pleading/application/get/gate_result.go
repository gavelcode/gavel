package get

type GateCondition struct {
	Label     string
	Operator  string
	Value     string
	Threshold string
	Passed    bool
}

type GateResult struct {
	Passed     bool
	Conditions []GateCondition
}
