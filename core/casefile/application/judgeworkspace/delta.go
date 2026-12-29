package judgeworkspace

func (d Delta) FindingsChange() *int {
	if d.WhyFixedUnknown != "" {
		return nil
	}
	return &d.FindingsDelta
}

func (d Delta) ViolationsChange() *int {
	if d.WhyFixedUnknown != "" {
		return nil
	}
	return &d.ViolationsDelta
}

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
