package getbaseline

type Result struct {
	Branch                string
	Fingerprints          []string
	FingerprintsBySubtype map[string][]string
	ArchIDs               []string
	ArchKnown             bool
	FindingsKnown         bool
	CoveragePercent       *float64
	CoverageScope         *CoverageScope
	CoverageHasFiles      bool
	HasPrevious           bool
	FindingOrigins        map[string]Origin
	ViolationOrigins      map[string]Origin
}

type Origin struct {
	Source string
	Place  string
}

type CoverageScope struct {
	Pattern  string
	Excludes []string
}
