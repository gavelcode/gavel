package finalize

type Counters struct {
	FindingsCount   int
	ViolationsCount int
	CoveragePercent *float64
	NewCount        int
	ExistingCount   int
	ResolvedCount   int
	HasTracking     bool
}
