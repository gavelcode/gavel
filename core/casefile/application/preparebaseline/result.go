package preparebaseline

type ProjectBaseline struct {
	ProjectName      string
	FingerprintCount int
	ArchIDs          []string
	HasPrevious      bool
	Source           string
	Branch           string
}

type Result struct {
	Baselines []ProjectBaseline
}
