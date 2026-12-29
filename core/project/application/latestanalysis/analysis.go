package latestanalysis

type Analysis struct {
	Verdict        string
	TotalFindings  *int
	SeverityCounts map[string]int
}
