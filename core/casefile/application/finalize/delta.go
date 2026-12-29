package finalize

import "github.com/usegavel/gavel/core/casefile/application/evidencedto"

type Delta struct {
	NewCount            int
	FixedCount          int
	WhyFixedUnknown     string
	ExistingCount       int
	NewFingerprints     map[string]bool
	HasPrevious         bool
	HasPreviousFindings bool

	PreviousCoveragePercent *float64
	CoverageChange          *float64
	WhyNoCoverageChange     string
	PreviousFileCoverage    []evidencedto.FileCoverage
	BaselineHasFiles        bool

	NewViolationsCount      int
	FixedViolationsCount    int
	ExistingViolationsCount int
	NewViolationIDs         map[string]bool
	HasArchPrevious         bool
}
