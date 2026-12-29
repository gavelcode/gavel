package latestanalysis

type Analysis struct {
	Branch         string
	StandsIn       bool
	Verdict        string
	JudgedByGate   bool
	TotalFindings  *int
	SeverityCounts map[string]int
}

func (a Analysis) OtherBranch() string {
	if !a.StandsIn {
		return ""
	}
	return a.Branch
}
