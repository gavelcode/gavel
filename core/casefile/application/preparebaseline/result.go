package preparebaseline

type ProjectBaseline struct {
	ProjectName      string
	FingerprintCount int
	ArchIDs          []string
	FindingsKnown    bool
	ViolationsKnown  bool
	HasPrevious      bool
	Source           string
	Branch           string
	Refused          string
}

type Result struct {
	Baselines []ProjectBaseline
}
