package judgeworkspace

type Delta struct {
	NewCount            int
	FixedCount          int
	WhyFixedUnknown     string
	ExistingCount       int
	NewFingerprints     map[string]bool
	FindingsDelta       int
	CoverageDelta       *float64
	CoverageNotCompared string
	ViolationsDelta     int
	HasPrevious         bool
	HasPreviousFindings bool

	NewViolationsCount      int
	FixedViolationsCount    int
	ExistingViolationsCount int
	NewViolationIDs         map[string]bool
	HasArchPrevious         bool
}
