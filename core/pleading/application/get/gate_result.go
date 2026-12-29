package get

type GateCondition struct {
	Subject      string
	Name         string
	Operator     string
	MeasuredText string
	LimitText    string
	Detail       string
	State        string
}

type GateResult struct {
	Passed       bool
	JudgedByGate bool
	CaseFileID   string
	Conditions   []GateCondition
}
