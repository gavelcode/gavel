package latestanalyses

type Analysis struct {
	Verdict        string
	JudgedByGate   bool
	TotalFindings  *int
	SeverityCounts map[string]int
}

type Result struct {
	Analyses map[string]Analysis
}
