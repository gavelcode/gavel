package latestanalysis

type Analysis struct {
	Verdict        string
	JudgedByGate   bool
	TotalFindings  *int
	SeverityCounts map[string]int
}
