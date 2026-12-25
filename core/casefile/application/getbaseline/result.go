package getbaseline

type Result struct {
	Fingerprints          []string
	FingerprintsBySubtype map[string][]string
	ArchIDs               []string
	ArchKnown             bool
	CoveragePercent       *float64
	HasPrevious           bool
}
