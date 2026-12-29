package latestanalyses

type Analysis struct {
	Verdict        string
	TotalFindings  *int
	SeverityCounts map[string]int
}

type Result struct {
	Analyses map[string]Analysis
}
